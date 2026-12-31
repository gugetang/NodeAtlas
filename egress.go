package main

// Egress (exit proxy) support for scraping / stock probes.
//
// Some storefronts (DMIT being the classic case) sit behind Cloudflare
// and 403 the server's own IP, so a WHMCS add-to-cart link like
// https://www.dmit.io/cart.php?a=add&pid=186 cannot be probed directly.
// The admin can configure multiple HTTP/HTTPS/SOCKS5 exits; fetchHTML
// and the WHMCS probe flow try the configured strategy:
//
//   - direct_first (default): direct first, and only when the response
//     looks blocked (Cloudflare challenge / 403 / 429 / 503 / network
//     error) rotate through the enabled exits one by one.
//   - proxy_first: rotate through the enabled exits first, direct last.
//
// Exits are stored in exit_proxies (url may carry credentials; the API
// only ever returns it with the password masked). Health checks query
// an IP-echo service through the exit and record exit IP + latency.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/proxy"
)

type exitProxy struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"` // remark / 备注
	URL           string `json:"url"`  // masked when returned by the API
	Enabled       bool   `json:"enabled"`
	Sort          int    `json:"sort"`
	LastIP        string `json:"last_ip"`
	LastLatencyMS int64  `json:"last_latency_ms"`
	LastStatus    string `json:"last_status"` // ok | fail | blocked | ""
	LastError     string `json:"last_error"`
	LastCheckedAt string `json:"last_checked_at"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"`
}

const exitProxyCols = `id, COALESCE(name,''), COALESCE(url,''), COALESCE(enabled,1), COALESCE(sort_order,0),
	COALESCE(last_ip,''), COALESCE(last_latency_ms,0), COALESCE(last_status,''), COALESCE(last_error,''),
	COALESCE(last_checked_at,''), COALESCE(created_at,''), COALESCE(updated_at,'')`

func scanExitProxy(scan func(...any) error) (*exitProxy, error) {
	var e exitProxy
	var enabled int
	if err := scan(&e.ID, &e.Name, &e.URL, &enabled, &e.Sort, &e.LastIP, &e.LastLatencyMS,
		&e.LastStatus, &e.LastError, &e.LastCheckedAt, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, err
	}
	e.Enabled = enabled != 0
	return &e, nil
}

func listExitProxies(enabledOnly bool) []*exitProxy {
	if db == nil {
		return nil
	}
	q := `SELECT ` + exitProxyCols + ` FROM exit_proxies`
	if enabledOnly {
		q += ` WHERE COALESCE(enabled,1) = 1`
	}
	q += ` ORDER BY sort_order, id`
	rows, err := db.Query(q)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*exitProxy
	for rows.Next() {
		if e, err := scanExitProxy(rows.Scan); err == nil {
			out = append(out, e)
		}
	}
	return out
}

func getExitProxy(id int64) (*exitProxy, error) {
	return scanExitProxy(db.QueryRow(`SELECT `+exitProxyCols+` FROM exit_proxies WHERE id = ?`, id).Scan)
}

// validateExitURL parses an exit URL: http/https/socks5/socks5h with a
// host; a missing port gets the scheme default. Returns the normalized
// URL string.
func validateExitURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty exit url")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid exit url")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return "", fmt.Errorf("unsupported exit scheme %q", u.Scheme)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Port() == "" {
		port := map[string]string{"http": "80", "https": "443", "socks5": "1080", "socks5h": "1080"}[u.Scheme]
		u.Host = net.JoinHostPort(u.Hostname(), port)
	}
	u.Path = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// maskExitURL hides the password (if any) for API responses / logs.
func maskExitURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return raw
	}
	if _, has := u.User.Password(); !has {
		return raw
	}
	// Build by hand: url.UserPassword would percent-encode the stars.
	user := u.User.Username()
	u.User = nil
	rest := strings.TrimPrefix(u.String(), u.Scheme+"://")
	return u.Scheme + "://" + user + ":****@" + rest
}

// mergeMaskedExitURL: when the admin saves a row whose URL still carries
// the masked password, keep the stored password instead of saving "****".
func mergeMaskedExitURL(newURL, oldURL string) string {
	nu, err := url.Parse(newURL)
	if err != nil || nu.User == nil {
		return newURL
	}
	if pw, has := nu.User.Password(); !has || pw != "****" {
		return newURL
	}
	ou, err := url.Parse(oldURL)
	if err != nil || ou.User == nil {
		return newURL
	}
	if pw, has := ou.User.Password(); has {
		nu.User = url.UserPassword(nu.User.Username(), pw)
		return nu.String()
	}
	return newURL
}

// exitTransports caches one Transport per exit URL so repeated
// fetches reuse idle connections instead of leaking a fresh
// Transport (and its FDs/TLS sessions) per attempt. Edited/deleted
// exits are evicted and their idle conns closed.
var (
	exitTransportMu    sync.Mutex
	exitTransportCache = map[string]*http.Transport{}
)

func evictExitTransport(raw string) {
	exitTransportMu.Lock()
	tr := exitTransportCache[raw]
	delete(exitTransportCache, raw)
	exitTransportMu.Unlock()
	if tr != nil {
		tr.CloseIdleConnections()
	}
}

// transportForExit builds (or reuses) an http.Transport that egresses
// via one exit.
func transportForExit(raw string) (*http.Transport, error) {
	exitTransportMu.Lock()
	if tr, ok := exitTransportCache[raw]; ok {
		exitTransportMu.Unlock()
		return tr, nil
	}
	exitTransportMu.Unlock()
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConns:          10,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       60 * time.Second,
	}
	switch u.Scheme {
	case "http", "https":
		// Target host is validated (literal private IPs rejected)
		// before the request and on every redirect; the proxy
		// resolves hostnames remotely.
		tr.Proxy = http.ProxyURL(u)
	case "socks5", "socks5h":
		var auth *proxy.Auth
		if u.User != nil {
			pw, _ := u.User.Password()
			auth = &proxy.Auth{User: u.User.Username(), Password: pw}
		}
		d, err := proxy.SOCKS5("tcp", u.Host, auth, dialer)
		if err != nil {
			return nil, err
		}
		// The SOCKS dialer sees the real target: refuse private
		// literal targets here too (defense in depth behind the
		// URL/redirect validation).
		guard := func(addr string) error {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return err
			}
			if ip, err := netip.ParseAddr(host); err == nil && !allowPrivateFetchForTest && isBlockedFetchIP(ip) {
				return fmt.Errorf("socks target %s is a non-public IP", host)
			}
			return nil
		}
		if cd, ok := d.(proxy.ContextDialer); ok {
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				if err := guard(addr); err != nil {
					return nil, err
				}
				return cd.DialContext(ctx, network, addr)
			}
		} else {
			tr.DialContext = func(_ context.Context, network, addr string) (net.Conn, error) {
				if err := guard(addr); err != nil {
					return nil, err
				}
				return d.Dial(network, addr)
			}
		}
	default:
		return nil, fmt.Errorf("unsupported exit scheme %q", u.Scheme)
	}
	exitTransportMu.Lock()
	if existing, ok := exitTransportCache[raw]; ok {
		exitTransportMu.Unlock()
		tr.CloseIdleConnections()
		return existing, nil
	}
	exitTransportCache[raw] = tr
	exitTransportMu.Unlock()
	return tr, nil
}

// ---- settings ----

func exitEnabled() bool {
	if v := os.Getenv("EXIT_ENABLED"); v != "" {
		return v != "0" && !strings.EqualFold(v, "false")
	}
	if db == nil {
		return true
	}
	if v, ok := getSettingRaw("exit_enabled"); ok && v != "" {
		return v != "0" && !strings.EqualFold(v, "false")
	}
	return true
}

func exitStrategy() string {
	if v := os.Getenv("EXIT_STRATEGY"); v == "proxy_first" || v == "direct_first" {
		return v
	}
	if db != nil {
		if v, ok := getSettingRaw("exit_strategy"); ok && (v == "proxy_first" || v == "direct_first") {
			return v
		}
	}
	return "direct_first"
}

// seedExitProxiesFromEnv imports EXIT_PROXIES (comma-separated URLs) once,
// when the table is still empty — a fresh deploy can preconfigure exits
// without opening the admin UI.
func seedExitProxiesFromEnv() {
	raw := strings.TrimSpace(os.Getenv("EXIT_PROXIES"))
	if raw == "" || db == nil {
		return
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM exit_proxies`).Scan(&n); err != nil || n > 0 {
		return
	}
	sort := 0
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		normalized, err := validateExitURL(part)
		if err != nil {
			log.Printf("[egress] skip invalid EXIT_PROXIES entry: %v", err)
			continue
		}
		sort++
		if _, err := db.Exec(`INSERT INTO exit_proxies(name, url, enabled, sort_order) VALUES (?, ?, 1, ?)`,
			fmt.Sprintf("exit-%d", sort), normalized, sort); err == nil {
			log.Printf("[egress] seeded exit %s", maskExitURL(normalized))
		}
	}
}

// ---- attempt rotation ----

type egressAttempt struct {
	name    string // "direct" or the exit remark
	proxyID int64  // 0 = direct
	proxied bool   // remote resolution: literal-IP checks only
	client  *http.Client
}

var egressCounter atomic.Uint64

// exitCooldown: an exit that just got blocked (403/429/503/CF/network)
// is skipped for 10 minutes instead of being retried (and re-blocked)
// on every probe cycle — the Hong Kong exit 403ing every round was
// pure CPU/bandwidth waste. In-memory only; a restart retries it.
const exitCooldownTTL = 10 * time.Minute

var (
	exitCooldownMu    sync.Mutex
	exitCooldownUntil = map[int64]time.Time{}
)

func markExitBlocked(proxyID int64, name string) {
	if proxyID <= 0 {
		return // direct has nowhere to rotate to; never cool it down
	}
	exitCooldownMu.Lock()
	until, already := exitCooldownUntil[proxyID]
	exitCooldownUntil[proxyID] = time.Now().Add(exitCooldownTTL)
	exitCooldownMu.Unlock()
	if !already || time.Until(until) <= 0 {
		log.Printf("[egress] exit %s blocked, cooling down %s", name, exitCooldownTTL)
	}
}

func clearExitCooldown(proxyID int64) {
	if proxyID <= 0 {
		return
	}
	exitCooldownMu.Lock()
	delete(exitCooldownUntil, proxyID)
	exitCooldownMu.Unlock()
}

func exitInCooldown(proxyID int64) bool {
	exitCooldownMu.Lock()
	defer exitCooldownMu.Unlock()
	until, ok := exitCooldownUntil[proxyID]
	if !ok {
		return false
	}
	if time.Until(until) <= 0 {
		delete(exitCooldownUntil, proxyID)
		return false
	}
	return true
}

func resetExitCooldowns() {
	exitCooldownMu.Lock()
	exitCooldownUntil = map[int64]time.Time{}
	exitCooldownMu.Unlock()
}

// egressAttempts returns the ordered clients to try for one fetch.
// jar=true gives every attempt its own cookie jar (WHMCS cart flow:
// the session must stay on one exit, and must not leak across exits).
func egressAttempts(jar bool) []egressAttempt {
	direct := egressAttempt{name: "direct"}
	// Direct attempts use the SSRF-safe dialer (blocks private IPs at
	// dial time, incl. DNS rebinding); proxy attempts resolve remotely
	// through the admin-configured exit.
	direct.client = safeHTTPClient() // shared transport, SSRF-safe dialer
	if jar {
		if j, err := cookiejar.New(nil); err == nil {
			direct.client.Jar = j
		}
	}
	if !exitEnabled() {
		return []egressAttempt{direct}
	}
	exits := listExitProxies(true)
	// Skip exits in blocked-cooldown; if all are cooling down, direct
	// alone is tried rather than re-hammering a known-blocked exit.
	live := exits[:0]
	for _, e := range exits {
		if !exitInCooldown(e.ID) {
			live = append(live, e)
		}
	}
	exits = live
	if len(exits) == 0 {
		return []egressAttempt{direct}
	}
	// Rotate the starting exit so consecutive fetches spread across exits.
	start := int(egressCounter.Add(1)-1) % len(exits)
	ordered := append(append([]*exitProxy{}, exits[start:]...), exits[:start]...)
	var proxies []egressAttempt
	for _, e := range ordered {
		tr, err := transportForExit(e.URL)
		if err != nil {
			continue
		}
		c := &http.Client{Transport: tr}
		if jar {
			if j, err := cookiejar.New(nil); err == nil {
				c.Jar = j
			}
		}
		name := e.Name
		if name == "" {
			name = maskExitURL(e.URL)
		}
		proxies = append(proxies, egressAttempt{name: name, proxyID: e.ID, proxied: true, client: c})
	}
	if len(proxies) == 0 {
		return []egressAttempt{direct}
	}
	if exitStrategy() == "proxy_first" {
		return append(proxies, direct)
	}
	return append([]egressAttempt{direct}, proxies...)
}

// egressBypassHost: archive.org snapshots are public and large; never
// spend exit bandwidth on them.
func egressBypassHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return h == "web.archive.org" || h == "archive.org"
}

var cloudflareBodyRe = regexp.MustCompile(`(?i)just a moment|attention required|cf-challenge|challenge-platform|cloudflare.*(blocked|challenge|ray id)`)

// isBlockedResponse decides whether a fetch result looks like an
// egress-IP block (Cloudflare & friends) worth rotating exits for, as
// opposed to a genuine answer (404 etc.) that every exit would repeat.
func isBlockedResponse(status int, header http.Header, body string, err error) bool {
	if err != nil {
		return true // network / proxy failure: another exit may work
	}
	if cloudflareBodyRe.MatchString(body) {
		return true
	}
	switch status {
	case http.StatusForbidden, http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return true
	}
	if status >= 400 && header != nil {
		if strings.Contains(strings.ToLower(header.Get("Server")), "cloudflare") || header.Get("Cf-Ray") != "" {
			return true
		}
	}
	return false
}

// fetchRaw performs one GET and returns body/finalURL/status/headers
// even for non-2xx (the caller needs the body to spot a CF challenge).
// The initial URL and every redirect hop are SSRF-validated: literal
// private IPs always, DNS answers too when direct (proxied fetches
// resolve remotely, so only the literal check applies there — the
// SOCKS dialer additionally guards literal targets).
func fetchRaw(client *http.Client, urlStr string, timeout time.Duration) (string, string, int, http.Header, error) {
	return fetchRawMode(client, urlStr, timeout, true)
}

func fetchRawMode(client *http.Client, urlStr string, timeout time.Duration, proxied bool) (string, string, int, http.Header, error) {
	if _, err := validateFetchURL(urlStr); err != nil {
		return "", "", 0, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if !proxied {
		if _, _, err := validatePublicFetchURL(ctx, urlStr); err != nil {
			return "", "", 0, nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return "", "", 0, nil, err
	}
	req.Header.Set("User-Agent", scraperUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	c := *client
	prevRedirect := c.CheckRedirect
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= maxFetchRedirects {
			return fmt.Errorf("too many redirects fetching %s", urlStr)
		}
		if _, err := validateFetchURL(r.URL.String()); err != nil {
			return err
		}
		if !proxied {
			if _, _, err := validatePublicFetchURL(r.Context(), r.URL.String()); err != nil {
				return err
			}
		}
		if prevRedirect != nil {
			return prevRedirect(r, via)
		}
		return nil
	}
	resp, err := c.Do(req)
	if err != nil {
		return "", "", 0, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchBody))
	if err != nil {
		return "", "", resp.StatusCode, resp.Header, err
	}
	finalURL := urlStr
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return string(body), finalURL, resp.StatusCode, resp.Header, nil
}

// fetchHTMLViaEgress is fetchHTML with exit rotation: blocked results
// move on to the next exit; a genuine HTTP answer stops the rotation.
func fetchHTMLViaEgress(urlStr string, timeout time.Duration) (string, string, error) {
	return fetchHTMLViaEgressMode(urlStr, timeout, true)
}

// allowBrowser=false for cosmetic fetches (provider logos): a
// Cloudflare-blocked logo must not auto-create a browser session or
// overwrite a merchant session's verification state.
func fetchHTMLViaEgressMode(urlStr string, timeout time.Duration, allowBrowser bool) (string, string, error) {
	if egressBypassHost(urlStr) {
		// nil client => shared safe-dialer client (archive.org
		// redirects are validated like any other fetch).
		return fetchHTMLWithClient(nil, urlStr, timeout)
	}
	attempts := egressAttempts(false)
	if ca := cookieAttempt(urlStr); ca != nil && !exitInCooldown(ca.proxyID) {
		attempts = append([]egressAttempt{*ca}, attempts...)
	}
	var lastErr error
	sawChallenge := false
	// Total deadline across all attempts: each exit used to get a
	// full timeout, so one fetch could drag (N+2)x timeout and the
	// next stock cycle immediately hammered the site again.
	total := 3 * timeout
	if total > 120*time.Second {
		total = 120 * time.Second
	}
	if total < timeout {
		total = timeout
	}
	deadline := time.Now().Add(total)
	for i, at := range attempts {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			if lastErr == nil {
				lastErr = fmt.Errorf("fetch %s: total deadline exceeded", urlStr)
			}
			break
		}
		attemptTimeout := timeout
		if remaining < attemptTimeout {
			attemptTimeout = remaining
		}
		body, finalURL, status, header, err := fetchRawMode(at.client, urlStr, attemptTimeout, at.proxied || at.proxyID > 0)
		if err == nil && status >= 200 && status < 300 && !cloudflareBodyRe.MatchString(body) {
			clearExitCooldown(at.proxyID)
			if i > 0 {
				log.Printf("[egress] %s ok via %s after %d blocked attempt(s)", urlStr, at.name, i)
			}
			return body, finalURL, nil
		}
		if cloudflareBodyRe.MatchString(body) ||
			(header != nil && strings.Contains(strings.ToLower(header.Get("Cf-Mitigated")), "challenge")) {
			sawChallenge = true
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = fmt.Errorf("HTTP %d fetching %s", status, urlStr)
		}
		if isSSRFError(err) {
			// Blocked private target: never retry via a proxy.
			return "", "", err
		}
		if !isBlockedResponse(status, header, body, err) {
			return "", "", lastErr
		}
		markExitBlocked(at.proxyID, at.name)
		if i < len(attempts)-1 {
			log.Printf("[egress] %s blocked via %s (%v), rotating exit", urlStr, at.name, lastErr)
		}
	}
	// Every exit hit a Cloudflare human-verification challenge: fall
	// back to the domain's persistent browser session (auto-created
	// on first sight). After the admin passes verification once by
	// hand, cf_clearance in that profile lets this render through —
	// no merchant account needed. Until then the sentinel error
	// surfaces as 需验证 instead of a generic fetch failure.
	if sawChallenge && allowBrowser {
		dom, berr := fetchViaBrowserSession(urlStr)
		if berr == nil {
			log.Printf("[browser] %s served via browser session after Cloudflare challenge", urlStr)
			return dom, urlStr, nil
		}
		log.Printf("[browser] %s browser-session fallback: %v", urlStr, berr)
		return "", "", berr
	}
	return "", "", lastErr
}

// ---- health check ----

var exitIPCheckURLs = []string{
	"https://api.ipify.org?format=json",
	"https://ifconfig.me/ip",
}

// checkExitHealth queries an IP-echo service through one exit (proxyID
// 0 = direct) and records IP + latency on the row.
func checkExitHealth(e *exitProxy) *exitProxy {
	client := safeHTTPClient()
	if e != nil && e.ID > 0 {
		tr, err := transportForExit(e.URL)
		if err != nil {
			e.LastStatus, e.LastError = "fail", err.Error()
			recordExitHealth(e)
			return e
		}
		client = &http.Client{Transport: tr}
	}
	var lastErr error
	for _, u := range exitIPCheckURLs {
		start := time.Now()
		body, _, status, _, err := fetchRawMode(client, u, 12*time.Second, e != nil && e.ID > 0)
		latency := time.Since(start).Milliseconds()
		if err != nil || status < 200 || status >= 300 {
			if err != nil {
				lastErr = err
			} else {
				lastErr = fmt.Errorf("HTTP %d", status)
			}
			continue
		}
		ip := parseExitIP(body)
		if ip == "" {
			lastErr = fmt.Errorf("no IP in response")
			continue
		}
		if e == nil {
			e = &exitProxy{Name: "direct"}
		}
		e.LastIP, e.LastLatencyMS, e.LastStatus, e.LastError = ip, latency, "ok", ""
		clearExitCooldown(e.ID)
		recordExitHealth(e)
		return e
	}
	if e == nil {
		e = &exitProxy{Name: "direct"}
	}
	e.LastStatus = "fail"
	if lastErr != nil {
		e.LastError = lastErr.Error()
	}
	recordExitHealth(e)
	return e
}

func parseExitIP(body string) string {
	body = strings.TrimSpace(body)
	var obj struct {
		IP string `json:"ip"`
	}
	if err := json.Unmarshal([]byte(body), &obj); err == nil && net.ParseIP(obj.IP) != nil {
		return obj.IP
	}
	if net.ParseIP(body) != nil {
		return body
	}
	return ""
}

func recordExitHealth(e *exitProxy) {
	e.LastCheckedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
	if e.ID <= 0 || db == nil {
		return
	}
	_, _ = db.Exec(`UPDATE exit_proxies SET last_ip = ?, last_latency_ms = ?, last_status = ?,
		last_error = ?, last_checked_at = ?, updated_at = datetime('now') WHERE id = ?`,
		e.LastIP, e.LastLatencyMS, e.LastStatus, e.LastError, e.LastCheckedAt, e.ID)
}

// ---- admin API ----

func exitProxyPublic(e *exitProxy) *exitProxy {
	cp := *e
	cp.URL = maskExitURL(cp.URL)
	return &cp
}

func handleAdminExitsList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	items := []*exitProxy{}
	for _, e := range listExitProxies(false) {
		items = append(items, exitProxyPublic(e))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "enabled": exitEnabled(), "strategy": exitStrategy(),
	})
}

func handleAdminExitCreate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	normalized, err := validateExitURL(bodyStr(b, "url"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_exit_url")
		return
	}
	enabled := 1
	if v, ok := bodyBool(b, "enabled"); ok && !v {
		enabled = 0
	}
	var maxSort int
	_ = db.QueryRow(`SELECT COALESCE(MAX(sort_order),0) FROM exit_proxies`).Scan(&maxSort)
	res, err := db.Exec(`INSERT INTO exit_proxies(name, url, enabled, sort_order) VALUES (?, ?, ?, ?)`,
		strings.TrimSpace(bodyStr(b, "name")), normalized, enabled, maxSort+1)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	e, _ := getExitProxy(id)
	writeJSON(w, http.StatusCreated, map[string]any{"item": exitProxyPublic(e)})
}

// handleAdminExitByID: PUT/DELETE /api/admin/exits/{id},
// POST /api/admin/exits/{id}/check, POST /api/admin/exits/check-all,
// PUT /api/admin/exits/settings.
func handleAdminExitByID(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/exits/"), "/")
	if rest == "settings" && r.Method == http.MethodPut {
		b := decodeBody(r)
		if v, ok := bodyBool(b, "enabled"); ok {
			if v {
				setSetting("exit_enabled", "1")
			} else {
				setSetting("exit_enabled", "0")
			}
		}
		if s := bodyStr(b, "strategy"); s == "direct_first" || s == "proxy_first" {
			setSetting("exit_strategy", s)
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled": exitEnabled(), "strategy": exitStrategy()})
		return
	}
	if rest == "check-all" && r.Method == http.MethodPost {
		items := []*exitProxy{}
		for _, e := range listExitProxies(false) {
			items = append(items, exitProxyPublic(checkExitHealth(e)))
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
		return
	}
	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid_id")
		return
	}
	e, err := getExitProxy(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "exit_not_found")
		return
	}
	if len(parts) == 2 && parts[1] == "check" && r.Method == http.MethodPost {
		writeJSON(w, http.StatusOK, map[string]any{"item": exitProxyPublic(checkExitHealth(e))})
		return
	}
	switch r.Method {
	case http.MethodPut:
		b := decodeBody(r)
		name := e.Name
		if _, ok := b["name"]; ok {
			name = strings.TrimSpace(bodyStr(b, "name"))
		}
		rawURL := e.URL
		if _, ok := b["url"]; ok {
			rawURL = mergeMaskedExitURL(strings.TrimSpace(bodyStr(b, "url")), e.URL)
			normalized, err := validateExitURL(rawURL)
			if err != nil {
				writeErr(w, http.StatusBadRequest, "invalid_exit_url")
				return
			}
			rawURL = normalized
		}
		enabled := 0
		if e.Enabled {
			enabled = 1
		}
		if v, ok := bodyBool(b, "enabled"); ok {
			if v {
				enabled = 1
			} else {
				enabled = 0
			}
		}
		sortOrder := e.Sort
		if v, ok := bodyInt(b, "sort"); ok {
			sortOrder = int(v)
		}
		if _, err := db.Exec(`UPDATE exit_proxies SET name = ?, url = ?, enabled = ?, sort_order = ?,
			updated_at = datetime('now') WHERE id = ?`, name, rawURL, enabled, sortOrder, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		evictExitTransport(e.URL)
		stopBrowserLoginsForExit(id)
		updated, _ := getExitProxy(id)
		writeJSON(w, http.StatusOK, map[string]any{"item": exitProxyPublic(updated)})
	case http.MethodDelete:
		if _, err := db.Exec(`DELETE FROM exit_proxies WHERE id = ?`, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		evictExitTransport(e.URL)
		stopBrowserLoginsForExit(id)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}
