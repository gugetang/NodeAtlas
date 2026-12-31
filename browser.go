package main

// Persistent browser-session probe for Cloudflare-gated storefronts.
//
// One session per domain (www/bare/subdomains share it). Scraping and
// stock probes that hit a Cloudflare human-verification challenge
// automatically fall back to this session, auto-creating it for the
// domain when none exists. A headless Chromium with a persistent
// profile directory (data/browser/<id>) visits the URL through the
// configured exit; the rendered DOM decides stock / feeds the scraper.
//
// No merchant account is required: the admin opens the noVNC
// verification window (Xvfb + headed Chromium, behind admin auth),
// passes the human verification once by hand, and the resulting
// cf_clearance cookie in the persistent profile lets later headless
// probes through. Only pages that themselves demand an account
// (password wall) need a manual login in that same window. No
// password is stored or filled, no challenge is solved
// programmatically. Challenge => status need_verify, password wall
// => need_login; admins are reminded (throttled) either way.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type browserSession struct {
	ID           int64  `json:"id"`
	Host         string `json:"host"`
	ExitID       int64  `json:"exit_id"`
	LoginURL     string `json:"login_url"`
	ProbeURL     string `json:"probe_url"`
	Enabled      bool   `json:"enabled"`
	LastStatus   string `json:"last_status"` // ok|need_verify|need_login|fail|""
	LastStock    string `json:"last_stock"`
	LastError    string `json:"last_error"`
	LastProbedAt string `json:"last_probed_at"`
	LoginRunning bool   `json:"login_running"`
}

const browserSessionCols = `id, COALESCE(host,''), COALESCE(exit_id,0), COALESCE(login_url,''),
	COALESCE(probe_url,''), COALESCE(enabled,1), COALESCE(last_status,''),
	COALESCE(last_stock,''), COALESCE(last_error,''), COALESCE(last_probed_at,''),
	COALESCE(last_notified_at,'')`

func scanBrowserSession(scan func(...any) error) (*browserSession, string, error) {
	var s browserSession
	var enabled int
	var notified string
	err := scan(&s.ID, &s.Host, &s.ExitID, &s.LoginURL, &s.ProbeURL, &enabled,
		&s.LastStatus, &s.LastStock, &s.LastError, &s.LastProbedAt, &notified)
	s.Enabled = enabled != 0
	s.LoginRunning = browserLoginRunning(s.ID)
	return &s, notified, err
}

func listBrowserSessions() []*browserSession {
	if db == nil {
		return nil
	}
	rows, err := db.Query(`SELECT ` + browserSessionCols + ` FROM browser_sessions ORDER BY host, id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*browserSession
	for rows.Next() {
		if s, _, err := scanBrowserSession(rows.Scan); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func getBrowserSession(id int64) (*browserSession, string, error) {
	return scanBrowserSession(db.QueryRow(`SELECT `+browserSessionCols+` FROM browser_sessions WHERE id=?`, id).Scan)
}

// normalizeBrowserHost folds www/bare variants into one domain key so
// every product/page of a merchant shares a single browser session
// (one cf_clearance, one manual verification).
func normalizeBrowserHost(host string) string {
	host = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(host, ".")))
	host = strings.TrimSuffix(host, ".")
	// Storefront subdomains share the merchant domain session:
	// www.dmit.io, my.racknerd.com, billing.* all fold to the parent.
	for _, prefix := range []string{"www.", "my.", "client.", "clients.", "billing.", "portal.", "store.", "shop.", "order.", "account.", "accounts."} {
		if strings.HasPrefix(host, prefix) && strings.Count(host, ".") >= 2 {
			return strings.TrimPrefix(host, prefix)
		}
	}
	return host
}

func browserHostMatches(host, sessionHost string) bool {
	h := normalizeBrowserHost(host)
	sh := normalizeBrowserHost(sessionHost)
	return h != "" && sh != "" && (h == sh || strings.HasSuffix(h, "."+sh) || strings.HasSuffix(sh, "."+h))
}

// browserSessionForHost returns the enabled session covering rawURL's
// domain, or nil.
func browserSessionForHost(rawURL string) *browserSession {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	for _, s := range listBrowserSessions() {
		if s.Enabled && browserHostMatches(u.Hostname(), s.Host) {
			return s
		}
	}
	return nil
}

func anyBrowserSessionForHost(rawURL string) *browserSession {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	for _, s := range listBrowserSessions() {
		if browserHostMatches(u.Hostname(), s.Host) {
			return s
		}
	}
	return nil
}

// ensureBrowserSessionForURL returns the domain's session, auto-creating
// one (first enabled exit, verification window opens the blocked URL
// itself so the manual check clears that exact path) when a scrape /
// probe first hits a Cloudflare challenge on a new domain. A session
// the admin disabled is respected: no duplicate, no re-enable.
func ensureBrowserSessionForURL(rawURL string) *browserSession {
	if s := anyBrowserSessionForHost(rawURL); s != nil {
		if !s.Enabled {
			return nil
		}
		if u, err := url.Parse(rawURL); err == nil {
			if h := normalizeBrowserHost(u.Hostname()); len(h) < len(normalizeBrowserHost(s.Host)) &&
				browserHostMatches(h, s.Host) && db != nil {
				_, _ = db.Exec(`UPDATE browser_sessions SET host=? WHERE id=?`, h, s.ID)
				s.Host = h
			}
		}
		return s
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" || db == nil {
		return nil
	}
	var exitID int64
	if exits := listExitProxies(true); len(exits) > 0 {
		exitID = exits[0].ID
	}
	host := normalizeBrowserHost(u.Hostname())
	res, err := db.Exec(`INSERT INTO browser_sessions(host, exit_id, login_url, probe_url, enabled, last_status, last_error)
		VALUES (?, ?, ?, ?, 1, 'need_verify', ?)`, host, exitID, rawURL, rawURL,
		"auto-created after Cloudflare challenge; open 验证窗口 and pass the human verification once (no account needed)")
	if err != nil {
		// Lost a race with a concurrent probe: reuse the winner.
		return browserSessionForHost(rawURL)
	}
	id, _ := res.LastInsertId()
	log.Printf("[browser] auto-created session for %s (exit_id=%d) after Cloudflare challenge on %s", host, exitID, rawURL)
	s, _, err := getBrowserSession(id)
	if err != nil {
		return nil
	}
	return s
}

// dedupeBrowserSessions merges same-domain rows (www vs bare vs
// subdomain configs created before domain integration), keeping the
// enabled / verified one, normalizes hosts, and adds a unique index.
func dedupeBrowserSessions() error {
	if db == nil {
		return nil
	}
	sessions := listBrowserSessions()
	type group struct {
		key  string
		best *browserSession
	}
	score := func(s *browserSession) int {
		n := 0
		if s.Enabled {
			n += 4
		}
		if s.LastStatus == "ok" {
			n += 2
		}
		return n
	}
	var groups []*group
	for _, s := range sessions {
		host := normalizeBrowserHost(s.Host)
		var g *group
		for _, cand := range groups {
			if browserHostMatches(host, cand.key) {
				g = cand
				break
			}
		}
		if g == nil {
			g = &group{key: host, best: s}
			groups = append(groups, g)
			continue
		}
		if len(host) < len(g.key) {
			g.key = host
		}
		if score(s) > score(g.best) {
			g.best = s
		}
	}
	kept := map[int64]bool{}
	for _, g := range groups {
		kept[g.best.ID] = true
		if g.best.Host != g.key {
			_, _ = db.Exec(`UPDATE browser_sessions SET host=? WHERE id=?`, g.key, g.best.ID)
		}
	}
	for _, s := range sessions {
		if !kept[s.ID] {
			log.Printf("[browser] merging duplicate session #%d (%s) into domain session", s.ID, s.Host)
			_, _ = db.Exec(`DELETE FROM browser_sessions WHERE id=?`, s.ID)
		}
	}
	_, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_browser_sessions_host ON browser_sessions(host)`)
	return err
}

func browserProfileDir(id int64) string {
	base := os.Getenv("BROWSER_DATA_DIR")
	if base == "" {
		if dbFilePath != "" {
			base = filepath.Join(filepath.Dir(dbFilePath), "browser")
		} else {
			base = filepath.Join("data", "browser")
		}
	}
	return filepath.Join(base, strconv.FormatInt(id, 10))
}

func chromiumBin() string {
	for _, c := range []string{os.Getenv("CHROMIUM_BIN"), "chromium", "chromium-browser", "google-chrome", "google-chrome-stable"} {
		if c == "" {
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			// Alpine's /usr/bin/chromium is a shell wrapper that, when
			// run as root, prepends its own --user-data-dir under
			// $HOME/.config. Prefer the real binary so the persistent
			// profile is the only user-data-dir Chromium sees.
			if real := filepath.Join(filepath.Dir(p), "..", "lib", "chromium", "chromium"); real != p {
				if st, err := os.Stat(real); err == nil && !st.IsDir() {
					if abs, err := filepath.Abs(real); err == nil {
						return abs
					}
					return real
				}
			}
			return p
		}
	}
	return ""
}

const (
	browserWindowWidth  = 1440
	browserWindowHeight = 900
	// The configured exit is in Hong Kong; keep the browser clock and
	// language consistent with it instead of the container defaults
	// (en-US / UTC-ish), which made the manual login window look
	// nothing like a normal desktop browser.
	browserTimezone = "Asia/Hong_Kong"
	browserLang     = "zh-CN"
)

var chromiumVersionRe = regexp.MustCompile(`(\d+)\.\d+\.\d+\.\d+`)

// browserUserAgent is the standard reduced desktop UA for the
// installed Chromium major version. Login window and headless probe
// MUST share it: Cloudflare clearance cookies are bound to IP + UA,
// so a HeadlessChrome probe UA would invalidate the manual login.
func browserUserAgent(bin string) string {
	major := "131"
	if out, err := exec.Command(bin, "--version").Output(); err == nil {
		if m := chromiumVersionRe.FindStringSubmatch(string(out)); m != nil {
			major = m[1]
		}
	}
	return fmt.Sprintf("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36", major)
}

// browserEnv is the ONLY environment Chromium/Xvfb helpers get: a
// whitelist (HOME inside the profile, locale/timezone, PATH for
// helper lookup). The container environment — which carries secrets
// — is never inherited.
func browserEnv(profile string) []string {
	home := filepath.Join(profile, "home")
	_ = os.MkdirAll(filepath.Join(home, ".config"), 0o700)
	_ = os.MkdirAll(filepath.Join(home, ".cache"), 0o700)
	env := []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"TZ=" + browserTimezone,
		"LANG=zh_CN.UTF-8",
		"LANGUAGE=zh_CN:zh",
	}
	if path := os.Getenv("PATH"); path != "" {
		env = append(env, "PATH="+path)
	}
	return env
}

// chromiumArgs is shared by the manual login window (headed, Xvfb)
// and the stock probe (headless) so both present the same browser:
// same profile, UA, language, timezone, window size and exit proxy.
//
// --no-sandbox is unavoidable in this container: Docker's default
// seccomp profile blocks the user-namespace clone Chromium's sandbox
// needs, and the setuid sandbox fails the same way (verified live:
// "Failed to move to new namespace ... Operation not permitted",
// "No usable sandbox!"). Removing it would need SYS_ADMIN /
// seccomp=unconfined on the whole container, which is worse. The
// headed window therefore also passes --test-type purely to hide
// the "unsupported command-line flag: --no-sandbox" infobar from
// the admin; it does not change page-visible behaviour.
//
// proxyServer is a pre-resolved --proxy-server value WITHOUT
// credentials (see resolveBrowserProxy); pinHost/pinIP optionally
// pin the target host's DNS answer to the validated public IP so a
// rebinding second resolution inside Chromium cannot reach private
// addresses. Private-network requests from public pages are blocked
// via PNA feature flags as a second layer.
func chromiumArgs(bin, profile string, exitID int64, headed bool) []string {
	args, _ := chromiumArgsE(bin, profile, exitID, headed, "", "")
	return args
}

func chromiumArgsE(bin, profile string, exitID int64, headed bool, proxyServer, pinRule string) ([]string, error) {
	if exitID > 0 && proxyServer == "" {
		// An exit is configured but no proxy was resolved: fail
		// loudly instead of silently browsing direct (real-IP leak
		// + cf_clearance bound to the wrong IP).
		return nil, fmt.Errorf("exit %d configured but proxy not resolved; refusing direct browser", exitID)
	}
	args := []string{
		"--user-data-dir=" + profile,
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--no-first-run",
		"--no-default-browser-check",
		fmt.Sprintf("--window-size=%d,%d", browserWindowWidth, browserWindowHeight),
		"--window-position=0,0",
		"--force-device-scale-factor=1",
		"--lang=" + browserLang,
		"--accept-lang=zh-CN,zh;q=0.9,en;q=0.8",
		"--user-agent=" + browserUserAgent(bin),
		// Never let WebRTC UDP bypass the configured exit and leak
		// the container's real IP next to the exit IP.
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--enable-features=BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights",
	}
	if pinRule != "" {
		args = append(args, "--host-resolver-rules="+pinRule)
	}
	if proxyServer != "" {
		args = append(args, "--proxy-server="+proxyServer, "--proxy-bypass-list=<-loopback>")
	}
	if headed {
		args = append(args, "--test-type", "--start-maximized")
	}
	return args, nil
}

// resolveBrowserProxy returns a credential-free --proxy-server value
// for the session's exit plus a cleanup func. HTTP(S) exits with
// auth go through a throwaway loopback forwarding proxy that adds
// Proxy-Authorization upstream, so the password never appears in
// Chromium's command line (visible in ps) or logs. SOCKS5 with auth
// cannot be expressed to Chromium: that is an error, never a silent
// unauthenticated/direct fallback.
func resolveBrowserProxy(exitID int64) (string, func(), error) {
	noop := func() {}
	if exitID <= 0 {
		return "", noop, nil
	}
	e, err := getExitProxy(exitID)
	if err != nil {
		return "", noop, fmt.Errorf("exit %d not found; refusing direct browser", exitID)
	}
	u, err := url.Parse(e.URL)
	if err != nil || u.Host == "" {
		return "", noop, fmt.Errorf("exit %d url invalid; refusing direct browser", exitID)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme == "socks5h" {
		scheme = "socks5"
	}
	switch scheme {
	case "socks5":
		if u.User != nil {
			if _, has := u.User.Password(); has {
				return "", noop, fmt.Errorf("exit %d is socks5 with auth, unsupported by Chromium; refusing direct browser", exitID)
			}
		}
		return "socks5://" + u.Host, noop, nil
	case "http", "https":
		if u.User == nil {
			return scheme + "://" + u.Host, noop, nil
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", noop, err
		}
		upstream := *u
		go serveProxyForwarder(ln, &upstream)
		return "http://" + ln.Addr().String(), func() { _ = ln.Close() }, nil
	default:
		return "", noop, fmt.Errorf("exit %d scheme %q unsupported; refusing direct browser", exitID, scheme)
	}
}

// serveProxyForwarder is a minimal loopback HTTP proxy that forwards
// CONNECT and plain requests to the authenticated upstream exit,
// injecting Proxy-Authorization so Chromium never sees the password.
func serveProxyForwarder(ln net.Listener, upstream *url.URL) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go handleProxyForward(conn, upstream)
	}
}

func handleProxyForward(client net.Conn, upstream *url.URL) {
	defer client.Close()
	_ = client.SetDeadline(time.Now().Add(90 * time.Second))
	br := bufio.NewReader(client)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	up, err := net.DialTimeout("tcp", upstream.Host, 15*time.Second)
	if err != nil {
		_, _ = io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer up.Close()
	_ = up.SetDeadline(time.Now().Add(90 * time.Second))
	if pw, has := upstream.User.Password(); has {
		cred := upstream.User.Username() + ":" + pw
		req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(cred)))
	}
	if req.Method == http.MethodConnect {
		// Ask upstream for the tunnel, relay its response, then pipe.
		var b strings.Builder
		fmt.Fprintf(&b, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", req.Host, req.Host)
		if v := req.Header.Get("Proxy-Authorization"); v != "" {
			fmt.Fprintf(&b, "Proxy-Authorization: %s\r\n", v)
		}
		b.WriteString("\r\n")
		if _, err := io.WriteString(up, b.String()); err != nil {
			return
		}
		ubr := bufio.NewReader(up)
		resp, err := http.ReadResponse(ubr, req)
		if err != nil {
			return
		}
		_ = resp.Write(client)
		if resp.StatusCode != http.StatusOK {
			return
		}
		go func() { _, _ = io.Copy(up, br) }()
		_, _ = io.Copy(client, ubr)
		return
	}
	req.RequestURI = req.URL.String()
	if err := req.Write(up); err != nil {
		return
	}
	go func() { _, _ = io.Copy(up, br) }()
	_, _ = io.Copy(client, up)
}

// Per-session render locks (one profile = one Chromium at a time)
// plus a global semaphore capping concurrent renders at 2, so one
// slow domain no longer blocks every other session and renders
// cannot saturate CPU.
var (
	browserSessionLocksMu sync.Mutex
	browserSessionLocks   = map[int64]*sync.Mutex{}
	browserRenderSem      = make(chan struct{}, 2)
)

func browserSessionLock(id int64) *sync.Mutex {
	browserSessionLocksMu.Lock()
	defer browserSessionLocksMu.Unlock()
	m, ok := browserSessionLocks[id]
	if !ok {
		m = &sync.Mutex{}
		browserSessionLocks[id] = m
	}
	return m
}

// classifyBrowserDOM: stock verdict + status from rendered DOM.
func classifyBrowserDOM(dom string) (stock, status string, locs []string) {
	if cloudflareChallengeRe.MatchString(dom) {
		return "", "need_verify", nil
	}
	lower := strings.ToLower(dom)
	loginMarkers := []string{`type="password"`, "type='password'", "clientarea.php?login"}
	// Sold-out wording wins over config-page markers: some WHMCS
	// themes (DMIT) still render the full Configure Product / Order
	// Summary page for a sold-out plan, with "Out of Stock" on it.
	// Checking confproduct first flipped DMIT pid188 to 有货.
	if whmcsPageOut(dom) {
		return "out", "ok", nil
	}
	// A real config form (not a stray confproduct link/script in the
	// header) is the in-stock evidence.
	if whmcsPageIn(dom) {
		if doc, err := goquery.NewDocumentFromReader(strings.NewReader(dom)); err == nil {
			locs = extractWHMCSConfigLocations(doc)
		}
		return "in", "ok", locs
	}
	if visible := visiblePageText(dom); outWordsRe.MatchString(visible) || soldOutControlRe.MatchString(visible) {
		return "out", "ok", nil
	}
	for _, m := range loginMarkers {
		if strings.Contains(lower, m) {
			return "", "need_login", nil
		}
	}
	return "", "fail", nil
}

// probeBrowserSession renders probeURL (or override) in headless
// Chromium with the persistent profile and records the result.
func probeBrowserSession(s *browserSession, overrideURL string) (string, []string) {
	stock, locs, _ := probeBrowserSessionStatus(s, overrideURL)
	return stock, locs
}

// errBrowserNeedVerify / errBrowserNeedLogin let fetch callers tell a
// manual-verification wall from a plain fetch failure.
var (
	errBrowserNeedVerify = errors.New("browser session needs manual human verification")
	errBrowserNeedLogin  = errors.New("browser session needs manual login")
)

// Rendered-DOM cache: one scrape round often asks for several pages of
// the same domain; a challenge verdict is also cached briefly so the
// 30s stock lane does not hammer Cloudflare while waiting for the
// admin to verify. Ending the verification window clears the cache.
type browserDOMCacheEntry struct {
	dom    string
	status string
	at     time.Time
}

const (
	browserDOMCacheMaxEntries = 32
	browserDOMCacheMaxBytes   = 16 << 20
	browserDOMCacheMaxEntry   = 2 << 20
)

var (
	browserDOMCacheMu sync.Mutex
	browserDOMCache   = map[string]browserDOMCacheEntry{}
	browserDOMBytes   int
	browserInflight   = map[string]chan struct{}{}
)

func clearBrowserDOMCache(sessionID int64) {
	browserDOMCacheMu.Lock()
	defer browserDOMCacheMu.Unlock()
	prefix := strconv.FormatInt(sessionID, 10) + "|"
	for k, e := range browserDOMCache {
		if strings.HasPrefix(k, prefix) {
			browserDOMBytes -= len(e.dom)
			delete(browserDOMCache, k)
		}
	}
}

// putBrowserDOMCache stores an entry under entry/byte caps, evicting
// oldest first. Oversized DOMs are returned to the caller but never
// cached.
func putBrowserDOMCache(key, dom, status string) {
	if len(dom) > browserDOMCacheMaxEntry {
		return
	}
	browserDOMCacheMu.Lock()
	defer browserDOMCacheMu.Unlock()
	if old, ok := browserDOMCache[key]; ok {
		browserDOMBytes -= len(old.dom)
	}
	browserDOMCache[key] = browserDOMCacheEntry{dom: dom, status: status, at: time.Now()}
	browserDOMBytes += len(dom)
	for len(browserDOMCache) > browserDOMCacheMaxEntries || browserDOMBytes > browserDOMCacheMaxBytes {
		oldestKey, varOldest := "", time.Time{}
		for k, e := range browserDOMCache {
			if k == key {
				continue
			}
			if oldestKey == "" || e.at.Before(varOldest) {
				oldestKey, varOldest = k, e.at
			}
		}
		if oldestKey == "" {
			break
		}
		browserDOMBytes -= len(browserDOMCache[oldestKey].dom)
		delete(browserDOMCache, oldestKey)
	}
}

func getBrowserDOMCache(key string) (browserDOMCacheEntry, bool) {
	browserDOMCacheMu.Lock()
	defer browserDOMCacheMu.Unlock()
	e, ok := browserDOMCache[key]
	if !ok {
		return e, false
	}
	ttl := 60 * time.Second
	if e.status != "ok" {
		ttl = 5 * time.Minute
	}
	if time.Since(e.at) >= ttl {
		return e, false
	}
	return e, true
}

func browserSessionRecentlyBlocked(s *browserSession) bool {
	if s.LastStatus != "need_verify" && s.LastStatus != "need_login" {
		return false
	}
	t, err := time.Parse("2006-01-02 15:04:05", s.LastProbedAt)
	return err == nil && time.Since(t) < 5*time.Minute
}

// fetchBrowserDOM renders target in headless Chromium with the
// session's persistent profile (cf_clearance from the admin's manual
// verification rides along; no account login is involved unless the
// page itself demands one). Returns DOM + status:
// ok | need_verify (Cloudflare challenge) | need_login (password
// wall) | fail. Session status is recorded; stock is left to callers.
func fetchBrowserDOM(s *browserSession, target string) (string, string) {
	if target == "" {
		target = s.ProbeURL
	}
	key := strconv.FormatInt(s.ID, 10) + "|" + target
	// Singleflight: concurrent requests for the same URL share one
	// render instead of queueing up identical 70s Chromium runs.
	for {
		if e, ok := getBrowserDOMCache(key); ok {
			return e.dom, e.status
		}
		browserDOMCacheMu.Lock()
		if done, flying := browserInflight[key]; flying {
			browserDOMCacheMu.Unlock()
			<-done
			continue
		}
		done := make(chan struct{})
		browserInflight[key] = done
		browserDOMCacheMu.Unlock()
		defer func() {
			browserDOMCacheMu.Lock()
			delete(browserInflight, key)
			browserDOMCacheMu.Unlock()
			close(done)
		}()
		break
	}
	return fetchBrowserDOMRender(s, target, key)
}

func fetchBrowserDOMRender(s *browserSession, target, key string) (string, string) {
	lock := browserSessionLock(s.ID)
	lock.Lock()
	defer lock.Unlock()
	record := func(status, errMsg string) {
		s.LastStatus, s.LastError = status, errMsg
		s.LastProbedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
		if db != nil && s.ID > 0 {
			_, _ = db.Exec(`UPDATE browser_sessions SET last_status=?, last_error=?,
				last_probed_at=?, updated_at=datetime('now') WHERE id=?`,
				status, errMsg, s.LastProbedAt, s.ID)
		}
		if status == "need_verify" || status == "need_login" {
			notifyBrowserNeedLogin(s)
		}
	}
	finish := func(dom, status, errMsg string) (string, string) {
		record(status, errMsg)
		putBrowserDOMCache(key, dom, status)
		log.Printf("[browser] render %s %s -> status=%s", s.Host, target, status)
		return dom, status
	}
	if browserLoginRunning(s.ID) {
		if s.LastStatus == "need_verify" || s.LastStatus == "need_login" {
			return "", s.LastStatus
		}
		return "", "need_verify"
	}
	if browserSessionRecentlyBlocked(s) {
		return "", s.LastStatus
	}
	// SSRF: target must be a public URL on this session's own domain
	// (the persistent profile's cookies must never be carried to a
	// third-party or private address), and its DNS answer is pinned
	// into Chromium so rebinding cannot swap in a private IP.
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	u, ips, err := validatePublicFetchURL(ctx, target)
	if err != nil {
		return finish("", "fail", "render target rejected: "+err.Error())
	}
	if !browserHostMatches(u.Hostname(), s.Host) {
		return finish("", "fail", "render target host does not match session domain")
	}
	pinRule := ""
	if len(ips) > 0 && net.ParseIP(u.Hostname()) == nil {
		pinRule = "MAP " + u.Hostname() + " " + ips[0].String()
	}
	bin := chromiumBin()
	if bin == "" {
		return finish("", "fail", "chromium not installed in image")
	}
	proxyServer, cleanupProxy, err := resolveBrowserProxy(s.ExitID)
	if err != nil {
		return finish("", "fail", err.Error())
	}
	defer cleanupProxy()
	profile := browserProfileDir(s.ID)
	_ = os.MkdirAll(profile, 0o700)
	clearStaleSingleton(profile)
	baseArgs, err := chromiumArgsE(bin, profile, s.ExitID, false, proxyServer, pinRule)
	if err != nil {
		return finish("", "fail", err.Error())
	}
	args := append(baseArgs,
		"--headless=new", "--disable-gpu",
		"--virtual-time-budget=20000", "--timeout=45000",
		"--dump-dom", target)
	// Cap concurrent renders; waiters share via singleflight above.
	select {
	case browserRenderSem <- struct{}{}:
		defer func() { <-browserRenderSem }()
	case <-ctx.Done():
		return finish("", "fail", "render queue timeout")
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = browserEnv(profile)
	// Kill the whole process group on timeout: Chromium's renderer/
	// GPU children otherwise survive and keep eating CPU.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process != nil {
			return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return nil
	}
	cmd.WaitDelay = 5 * time.Second
	var outBuf bytes.Buffer
	cmd.Stdout = &limitedWriter{buf: &outBuf, max: maxFetchBody}
	err = cmd.Run()
	dom := outBuf.String()
	if err != nil && len(dom) < 200 {
		return finish("", "fail", fmt.Sprintf("chromium: %v", err))
	}
	if cloudflareChallengeRe.MatchString(dom) {
		return finish(dom, "need_verify",
			"Cloudflare human verification required; open 后台→出口管理→商家浏览器会话→验证窗口, pass it once by hand (no account needed), then 结束验证")
	}
	if browserDOMNeedsLogin(dom, target) {
		return finish(dom, "need_login",
			"page requires an account login; open 后台→出口管理→商家浏览器会话→验证窗口 and log in manually")
	}
	return finish(dom, "ok", "")
}

// limitedWriter caps captured DOM size so a huge page cannot balloon
// memory; excess is discarded, not an error.
type limitedWriter struct {
	buf *bytes.Buffer
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if room := w.max - w.buf.Len(); room > 0 {
		if len(p) > room {
			w.buf.Write(p[:room])
		} else {
			w.buf.Write(p)
		}
	}
	return len(p), nil
}

// browserDOMNeedsLogin: a real account wall, not a header login modal
// (DMIT's homepage carries a password field yet renders fine after
// manual verification). Password field plus a login-ish URL/title.
func browserDOMNeedsLogin(dom, target string) bool {
	lower := strings.ToLower(dom)
	if !strings.Contains(lower, `type="password"`) && !strings.Contains(lower, "type='password'") {
		return false
	}
	if strings.Contains(lower, "confproduct") || strings.Contains(lower, "configure product") ||
		strings.Contains(lower, "out of stock") {
		return false
	}
	if u, err := url.Parse(target); err == nil {
		path := strings.ToLower(u.Path)
		if strings.Contains(path, "login") || strings.Contains(path, "clientarea") ||
			strings.Contains(path, "signin") || strings.Contains(path, "sign-in") {
			return true
		}
	}
	if doc, err := goquery.NewDocumentFromReader(strings.NewReader(dom)); err == nil {
		title := strings.ToLower(doc.Find("title").First().Text())
		h1 := strings.ToLower(doc.Find("h1").First().Text())
		for _, m := range []string{"login", "sign in", "client area", "登录", "客戶中心", "客户中心"} {
			if strings.Contains(title, m) || strings.Contains(h1, m) {
				return true
			}
		}
	}
	return false
}

// fetchViaBrowserSession is the scrape/probe fallback when HTTP hits a
// Cloudflare challenge: ensure the domain session exists, render the
// URL through it, and hand back the DOM. need_verify/need_login come
// back as sentinel errors so callers can surface 需验证/需登录.
func fetchViaBrowserSession(rawURL string) (string, error) {
	s := ensureBrowserSessionForURL(rawURL)
	if s == nil {
		return "", errors.New("browser session disabled for this domain")
	}
	dom, status := fetchBrowserDOM(s, rawURL)
	switch status {
	case "ok":
		return dom, nil
	case "need_verify":
		return "", errBrowserNeedVerify
	case "need_login":
		return "", errBrowserNeedLogin
	default:
		return "", fmt.Errorf("browser render failed for %s", rawURL)
	}
}

func probeBrowserSessionStatus(s *browserSession, overrideURL string) (string, []string, string) {
	target := overrideURL
	if target == "" {
		target = s.ProbeURL
	}
	dom, status := fetchBrowserDOM(s, target)
	if status != "ok" {
		return "", nil, status
	}
	stock, cstatus, locs := classifyBrowserDOM(dom)
	if cstatus == "ok" && db != nil && s.ID > 0 {
		s.LastStock = stock
		_, _ = db.Exec(`UPDATE browser_sessions SET last_stock=? WHERE id=?`, stock, s.ID)
	}
	log.Printf("[browser] probe %s %s -> stock=%q status=%s", s.Host, target, stock, cstatus)
	return stock, locs, cstatus
}

// probeViaBrowserSession is called from probeStockEx for WHMCS links
// whose host has an enabled browser session.
func probeViaBrowserSession(buyURL string) (string, []string) {
	stock, locs, _ := probeViaBrowserSessionStatus(buyURL)
	return stock, locs
}

func probeViaBrowserSessionStatus(buyURL string) (string, []string, string) {
	s := ensureBrowserSessionForURL(buyURL)
	if s == nil {
		return "", nil, ""
	}
	return probeBrowserSessionStatus(s, buyURL)
}

func notifyBrowserNeedLogin(s *browserSession) {
	if db == nil {
		return
	}
	_, notified, err := getBrowserSession(s.ID)
	if err == nil && notified != "" {
		if t, perr := time.Parse("2006-01-02 15:04:05", notified); perr == nil &&
			time.Since(t) < 24*time.Hour {
			return
		}
	}
	_, _ = db.Exec(`UPDATE browser_sessions SET last_notified_at=datetime('now') WHERE id=?`, s.ID)
	what := "手动过一次人机验证（不需要商家账号密码）"
	if s.LastStatus == "need_login" {
		what = "手动登录一次（该页面要求账号）"
	}
	text := fmt.Sprintf("⚠️ NodeAtlas 商家浏览器会话待处理：%s 需要站长%s\n后台 → 出口管理 → 商家浏览器会话 → 验证窗口，完成后点「结束验证」，探针会自动恢复。\n验证页：%s", s.Host, what, s.LoginURL)
	rows, err := db.Query(`SELECT email, telegram_username, tg_chat_id FROM users WHERE is_admin=1`)
	if err != nil {
		return
	}
	type admin struct{ email, tg, chat string }
	var admins []admin
	for rows.Next() {
		var a admin
		var tg, chat *string
		if err := rows.Scan(&a.email, &tg, &chat); err == nil {
			if tg != nil {
				a.tg = *tg
			}
			if chat != nil {
				a.chat = *chat
			}
			admins = append(admins, a)
		}
	}
	rows.Close()
	for _, a := range admins {
		if a.tg != "" && tgToken() != "" {
			chatID := a.chat
			if chatID == "" {
				chatID = resolveTgChatID(a.tg)
			}
			if chatID != "" {
				_ = sendTelegram(chatID, text)
			}
		}
		if a.email != "" && smtpConfig() != nil {
			_ = sendEmail(a.email, "NodeAtlas browser session needs verification: "+s.Host, text)
		}
	}
}

// ---- manual login window (Xvfb + Chromium + x11vnc + noVNC) ----

type loginProc struct {
	mu   sync.Mutex
	cmds []*exec.Cmd
	// signature captures the config the window was started with
	// (exit proxy + login URL). If the admin changes either while
	// the window is open, the next login-start must restart the
	// window instead of silently keeping the old exit — that is
	// exactly how the DMIT window ended up browsing direct from
	// Los Angeles (no --proxy-server at all) and looping on the
	// Cloudflare challenge.
	signature string
	exitID    int64
	session   *browserSession
	profile   string
	display   string
	rfbPort   int
	wsPort    int
	chromium  *exec.Cmd
	proxyStop func()
	stopped   bool
	restarts  int
}

func browserLoginSignature(s *browserSession) string {
	loginURL := s.LoginURL
	if loginURL == "" {
		loginURL = "https://" + s.Host + "/"
	}
	// Masked exit identity only — never the proxy password. Exit
	// edits/deletes stop open windows, so a password-only change
	// cannot leave a stale window behind.
	exitDesc := "direct"
	if s.ExitID > 0 {
		exitDesc = fmt.Sprintf("exit-%d", s.ExitID)
		if e, err := getExitProxy(s.ExitID); err == nil {
			exitDesc += ":" + maskExitURL(e.URL)
		}
	}
	return exitDesc + "\n" + loginURL
}

var (
	loginMu    sync.Mutex
	loginProcs = map[int64]*loginProc{}
	// loginOpMu serializes whole start/stop operations so a stop
	// racing a start cannot leave orphan Xvfb/Chromium/VNC stacks
	// behind (previously start released loginMu mid-startup).
	loginOpMu sync.Mutex
)

// allocLoginDisplayLocked picks an unused display/RFB/WS port set so
// concurrent login windows never share a desktop (admin typing a
// password into the wrong merchant profile). Caller holds loginMu.
func allocLoginDisplayLocked() (string, int, int, error) {
	used := map[string]bool{}
	for _, p := range loginProcs {
		used[p.display] = true
	}
	for n := 99; n < 149; n++ {
		display := fmt.Sprintf(":%d", n)
		if !used[display] {
			return display, 5900 + (n - 99), 6080 + (n - 99), nil
		}
	}
	return "", 0, 0, fmt.Errorf("too many login windows open")
}

func loginWSPort(id int64) int {
	loginMu.Lock()
	defer loginMu.Unlock()
	if p, ok := loginProcs[id]; ok {
		return p.wsPort
	}
	return 0
}

func browserLoginRunning(id int64) bool {
	loginMu.Lock()
	defer loginMu.Unlock()
	_, ok := loginProcs[id]
	return ok
}

// clearStaleSingleton removes Chromium's profile singleton files.
// Callers hold the session lock and have confirmed no login window is
// using the profile, so any lock left is from a dead process; a
// stale lock makes the next Chromium hand off to a dead socket and
// exit immediately, leaving a blank desktop in noVNC.
func clearStaleSingleton(profile string) {
	for _, name := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		_ = os.Remove(filepath.Join(profile, name))
	}
}

func (p *loginProc) chromiumAlive() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.chromium != nil && p.chromium.Process != nil &&
		p.chromium.ProcessState == nil
}

// raiseLoginWindow brings the Chromium window to the front,
// maximized, on the first workspace. Best effort via xdotool.
func raiseLoginWindow(display string) {
	xd, err := exec.LookPath("xdotool")
	if err != nil {
		return
	}
	go func() {
		for i := 0; i < 20; i++ {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			cmd := exec.CommandContext(ctx, xd, "search", "--onlyvisible", "--class", "chromium",
				"windowactivate", "--sync", "windowraise", "windowmove", "0", "0",
				"windowsize", "100%", "100%")
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "DISPLAY=" + display}
			err := cmd.Run()
			cancel()
			if err == nil {
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
	}()
}

// launchChromium starts (or relaunches) the headed Chromium for a
// login window and arms the watchdog that relaunches it if it dies.
// Without the watchdog a crashed Chromium left a zombie process and
// a blank fluxbox desktop, and login-start returned success without
// restarting anything because the signature still matched.
func launchChromium(p *loginProc) error {
	bin := chromiumBin()
	if bin == "" {
		return fmt.Errorf("chromium not installed in image")
	}
	clearStaleSingleton(p.profile)
	loginURL := p.session.LoginURL
	if loginURL == "" {
		loginURL = "https://" + p.session.Host + "/"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	u, ips, err := validatePublicFetchURL(ctx, loginURL)
	cancel()
	if err != nil {
		return fmt.Errorf("login url rejected: %w", err)
	}
	if !browserHostMatches(u.Hostname(), p.session.Host) {
		return fmt.Errorf("login url host does not match session domain")
	}
	pinRule := ""
	if len(ips) > 0 && net.ParseIP(u.Hostname()) == nil {
		pinRule = "MAP " + u.Hostname() + " " + ips[0].String()
	}
	proxyServer, cleanupProxy, err := resolveBrowserProxy(p.session.ExitID)
	if err != nil {
		return err
	}
	baseArgs, err := chromiumArgsE(bin, p.profile, p.session.ExitID, true, proxyServer, pinRule)
	if err != nil {
		cleanupProxy()
		return err
	}
	args := append(baseArgs, loginURL)
	c := exec.Command(bin, args...)
	c.Env = append(browserEnv(p.profile), "DISPLAY="+p.display)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if lf, err := os.OpenFile(filepath.Join(p.profile, "login-window.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintf(lf, "--- chromium start %s ---\n", time.Now().Format(time.RFC3339))
		c.Stderr = lf
		defer lf.Close()
	}
	if err := c.Start(); err != nil {
		cleanupProxy()
		return err
	}
	p.mu.Lock()
	if p.proxyStop != nil {
		p.proxyStop()
	}
	p.proxyStop = cleanupProxy
	p.chromium = c
	p.cmds = append(p.cmds, c)
	p.mu.Unlock()
	raiseLoginWindow(p.display)
	go watchChromium(p, c)
	return nil
}

func watchChromium(p *loginProc, c *exec.Cmd) {
	err := c.Wait() // also reaps the zombie
	p.mu.Lock()
	stopped := p.stopped
	p.mu.Unlock()
	loginMu.Lock()
	current := loginProcs[p.session.ID] == p
	loginMu.Unlock()
	if stopped || !current {
		return
	}
	log.Printf("[browser] login window %s chromium exited (%v), relaunching", p.session.Host, err)
	for attempt := 0; attempt < 5; attempt++ {
		time.Sleep(2 * time.Second)
		p.mu.Lock()
		stopped = p.stopped
		p.restarts++
		p.mu.Unlock()
		if stopped {
			return
		}
		loginMu.Lock()
		current = loginProcs[p.session.ID] == p
		loginMu.Unlock()
		if !current {
			return
		}
		if err := launchChromium(p); err == nil {
			return
		} else {
			log.Printf("[browser] login window %s relaunch failed: %v", p.session.Host, err)
		}
	}
	// Give up: tear the whole stack down and unregister so the
	// next login-start builds a fresh window instead of returning
	// success over a blank desktop.
	log.Printf("[browser] login window %s chromium keeps dying, closing window", p.session.Host)
	stopBrowserLogin(p.session.ID)
}

func startBrowserLogin(s *browserSession) error {
	loginOpMu.Lock()
	defer loginOpMu.Unlock()
	signature := browserLoginSignature(s)
	loginMu.Lock()
	if p, ok := loginProcs[s.ID]; ok {
		if p.signature == signature && p.chromiumAlive() {
			display := p.display
			loginMu.Unlock()
			raiseLoginWindow(display)
			return nil
		}
		// Config changed, or Chromium died under an open window:
		// restart the whole stack.
		delete(loginProcs, s.ID)
		loginMu.Unlock()
		stopLoginProc(p)
		loginMu.Lock()
	}
	bin := chromiumBin()
	if bin == "" {
		loginMu.Unlock()
		return fmt.Errorf("chromium not installed in image")
	}
	for _, tool := range []string{"Xvfb", "x11vnc", "websockify"} {
		if _, err := exec.LookPath(tool); err != nil {
			loginMu.Unlock()
			return fmt.Errorf("%s not installed in image", tool)
		}
	}
	profile := browserProfileDir(s.ID)
	_ = os.MkdirAll(profile, 0o700)
	display, rfbPort, wsPort, err := allocLoginDisplayLocked()
	if err != nil {
		loginMu.Unlock()
		return err
	}
	p := &loginProc{
		signature: signature, exitID: s.ExitID, session: s,
		profile: profile, display: display, rfbPort: rfbPort, wsPort: wsPort,
	}
	// Reserve the slot BEFORE starting anything: the automatic
	// probe checks browserLoginRunning and must not grab the
	// profile while the window is coming up. A headless probe
	// holding the profile makes the headed Chromium exit on the
	// singleton lock, leaving a blank desktop.
	loginProcs[s.ID] = p
	loginMu.Unlock()

	// Wait for any in-flight headless probe to release the profile.
	profileLock := browserSessionLock(s.ID)
	profileLock.Lock()
	defer profileLock.Unlock()

	p.mu.Lock()
	stopped := p.stopped
	p.mu.Unlock()
	if stopped {
		return fmt.Errorf("login window closed while starting")
	}

	var cmds []*exec.Cmd
	start := func(name string, args []string, env []string) error {
		c := exec.Command(name, args...)
		if env == nil {
			env = browserEnv(profile)
		}
		c.Env = env
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := c.Start(); err != nil {
			return err
		}
		cmds = append(cmds, c)
		return nil
	}
	cleanup := func(err error) error {
		loginMu.Lock()
		if loginProcs[s.ID] == p {
			delete(loginProcs, s.ID)
		}
		loginMu.Unlock()
		p.mu.Lock()
		p.stopped = true
		p.cmds = append(p.cmds, cmds...)
		p.mu.Unlock()
		stopLoginProc(p)
		return err
	}
	screen := fmt.Sprintf("%dx%dx24", browserWindowWidth, browserWindowHeight)
	if err := start("Xvfb", []string{p.display, "-screen", "0", screen, "-nolisten", "tcp"}, browserEnv(profile)); err != nil {
		return cleanup(err)
	}
	time.Sleep(800 * time.Millisecond)
	// A window manager gives Chromium a normal desktop work area
	// and maximized window instead of the bare-Xvfb 800x600 work
	// area the profile recorded before. The fluxbox apps file
	// pins Chromium maximized on workspace 1 so it can never open
	// hidden on another workspace. Optional: skip if absent.
	if wm, err := exec.LookPath("fluxbox"); err == nil {
		fluxDir := filepath.Join(profile, "home", ".fluxbox")
		_ = os.MkdirAll(fluxDir, 0o700)
		_ = os.WriteFile(filepath.Join(fluxDir, "apps"), []byte(
			"[app] (class=Chromium)\n  [Workspace] {0}\n  [Maximized] {yes}\n  [Layer] {2}\n[end]\n"+
				"[app] (class=chromium)\n  [Workspace] {0}\n  [Maximized] {yes}\n  [Layer] {2}\n[end]\n"), 0o600)
		_ = start(wm, nil, append(browserEnv(profile), "DISPLAY="+p.display))
		time.Sleep(500 * time.Millisecond)
	}
	p.mu.Lock()
	p.cmds = append(p.cmds, cmds...)
	p.mu.Unlock()
	if err := launchChromium(p); err != nil {
		return cleanup(err)
	}
	cmds = nil
	if err := start("x11vnc", []string{"-display", p.display, "-localhost", "-nopw", "-forever", "-shared", "-rfbport", strconv.Itoa(p.rfbPort)}, nil); err != nil {
		return cleanup(err)
	}
	webRoot := "/usr/share/novnc"
	if _, err := os.Stat(webRoot); err != nil {
		webRoot = "/usr/share/webapps/novnc"
	}
	if err := start("websockify", []string{"--web=" + webRoot,
		"127.0.0.1:" + strconv.Itoa(p.wsPort), "127.0.0.1:" + strconv.Itoa(p.rfbPort)}, nil); err != nil {
		return cleanup(err)
	}
	p.mu.Lock()
	p.cmds = append(p.cmds, cmds...)
	p.mu.Unlock()
	// Give Chromium a moment and confirm it survived startup; if
	// it died instantly the watchdog relaunches it, but surface a
	// hard failure instead of opening noVNC on a blank desktop.
	time.Sleep(1500 * time.Millisecond)
	if !p.chromiumAlive() {
		time.Sleep(3 * time.Second)
	}
	log.Printf("[browser] login window %s started (exit_id=%d display=%s chromium_alive=%v)",
		s.Host, s.ExitID, p.display, p.chromiumAlive())
	return nil
}

func stopBrowserLogin(id int64) {
	loginOpMu.Lock()
	defer loginOpMu.Unlock()
	loginMu.Lock()
	p := loginProcs[id]
	delete(loginProcs, id)
	loginMu.Unlock()
	stopLoginProc(p)
}

// stopBrowserLoginsForExit closes login windows using an exit that
// was just edited/deleted, so they cannot keep browsing through the
// stale proxy configuration.
func stopBrowserLoginsForExit(exitID int64) {
	loginOpMu.Lock()
	defer loginOpMu.Unlock()
	loginMu.Lock()
	var procs []*loginProc
	for id, p := range loginProcs {
		if p.exitID == exitID {
			procs = append(procs, p)
			delete(loginProcs, id)
		}
	}
	loginMu.Unlock()
	for _, p := range procs {
		stopLoginProc(p)
	}
}

func stopLoginProc(p *loginProc) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.stopped = true
	cmds := append([]*exec.Cmd(nil), p.cmds...)
	proxyStop := p.proxyStop
	p.proxyStop = nil
	p.mu.Unlock()
	if proxyStop != nil {
		defer proxyStop()
	}
	// Reverse order: websockify, x11vnc, chromium, fluxbox, Xvfb.
	// SIGTERM lets Chromium flush cookies to the persistent
	// profile. The watchdog reaps Chromium via Wait; waiting here
	// again is harmless (returns an error).
	for i := len(cmds) - 1; i >= 0; i-- {
		if cmds[i].Process != nil {
			_ = syscall.Kill(-cmds[i].Process.Pid, syscall.SIGTERM)
		}
	}
	time.Sleep(2 * time.Second)
	for _, c := range cmds {
		if c.Process != nil {
			_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
			_, _ = c.Process.Wait()
		}
	}
}

// ---- admin API ----

func handleAdminBrowserSessionsList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	items := listBrowserSessions()
	if items == nil {
		items = []*browserSession{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "chromium": chromiumBin() != ""})
}

func validHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func handleAdminBrowserSessionCreate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	loginURL := strings.TrimSpace(bodyStr(b, "login_url"))
	probeURL := strings.TrimSpace(bodyStr(b, "probe_url"))
	host := normalizeBrowserHost(bodyStr(b, "host"))
	if host == "" {
		for _, raw := range []string{probeURL, loginURL} {
			if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
				host = normalizeBrowserHost(u.Hostname())
				break
			}
		}
	}
	if host == "" || !validHTTPURL(loginURL) || !validHTTPURL(probeURL) {
		writeErr(w, http.StatusBadRequest, "invalid_browser_session")
		return
	}
	exitID, _ := bodyInt(b, "exit_id")
	enabled := 1
	if v, ok := bodyBool(b, "enabled"); ok && !v {
		enabled = 0
	}
	// One session per domain: adding www/bare/subdomain again merges
	// into the existing row instead of creating a second profile.
	if existing := anyBrowserSessionForHost("https://" + host + "/"); existing != nil {
		if _, err := db.Exec(`UPDATE browser_sessions SET host=?, exit_id=?, login_url=?, probe_url=?,
			enabled=?, updated_at=datetime('now') WHERE id=?`,
			host, exitID, loginURL, probeURL, enabled, existing.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		stopBrowserLogin(existing.ID)
		clearBrowserDOMCache(existing.ID)
		updated, _, _ := getBrowserSession(existing.ID)
		writeJSON(w, http.StatusOK, map[string]any{"item": updated, "merged": true})
		return
	}
	res, err := db.Exec(`INSERT INTO browser_sessions(host, exit_id, login_url, probe_url, enabled)
		VALUES (?, ?, ?, ?, ?)`, host, exitID, loginURL, probeURL, enabled)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	s, _, _ := getBrowserSession(id)
	writeJSON(w, http.StatusCreated, map[string]any{"item": s})
}

func handleAdminBrowserSessionByID(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/browser-sessions/"), "/")
	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid_id")
		return
	}
	s, _, err := getBrowserSession(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "browser_session_not_found")
		return
	}
	if len(parts) >= 2 {
		switch parts[1] {
		case "probe":
			if r.Method != http.MethodPost {
				break
			}
			stock, locs := probeBrowserSession(s, "")
			updated, _, _ := getBrowserSession(id)
			writeJSON(w, http.StatusOK, map[string]any{"item": updated, "stock": stock, "locations": locs})
			return
		case "login-start":
			if r.Method != http.MethodPost {
				break
			}
			if err := startBrowserLogin(s); err != nil {
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "vnc_path": fmt.Sprintf("/api/admin/browser-sessions/%d/vnc/vnc.html?autoconnect=true&resize=scale", id)})
			return
		case "login-stop":
			if r.Method != http.MethodPost {
				break
			}
			stopBrowserLogin(id)
			// Verification/login just finished by hand: forget the
			// blocked verdict and re-probe immediately so cf_clearance
			// is exercised while it is fresh.
			clearBrowserDOMCache(id)
			_, _ = db.Exec(`UPDATE browser_sessions SET last_status='', last_error='',
				last_probed_at='' WHERE id=?`, id)
			if fresh, _, err := getBrowserSession(id); err == nil && fresh.Enabled {
				go probeBrowserSession(fresh, "")
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		case "vnc":
			// Admin-authenticated reverse proxy to THIS session's
			// noVNC port; no window => 409, never another session's
			// desktop.
			wsPort := loginWSPort(id)
			if wsPort == 0 {
				writeErr(w, http.StatusConflict, "login_window_not_running")
				return
			}
			target, _ := url.Parse("http://127.0.0.1:" + strconv.Itoa(wsPort))
			proxy := httputil.NewSingleHostReverseProxy(target)
			prefix := fmt.Sprintf("/api/admin/browser-sessions/%d/vnc", id)
			r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
			if r.URL.Path == "" {
				r.URL.Path = "/"
			}
			proxy.ServeHTTP(w, r)
			return
		}
	}
	switch r.Method {
	case http.MethodPut:
		b := decodeBody(r)
		if _, ok := b["host"]; ok {
			s.Host = normalizeBrowserHost(bodyStr(b, "host"))
		}
		if _, ok := b["login_url"]; ok {
			s.LoginURL = strings.TrimSpace(bodyStr(b, "login_url"))
		}
		if _, ok := b["probe_url"]; ok {
			s.ProbeURL = strings.TrimSpace(bodyStr(b, "probe_url"))
		}
		if v, ok := bodyInt(b, "exit_id"); ok {
			s.ExitID = v
		}
		enabled := 0
		if s.Enabled {
			enabled = 1
		}
		if v, ok := bodyBool(b, "enabled"); ok {
			if v {
				enabled = 1
			} else {
				enabled = 0
			}
		}
		if s.Host == "" || !validHTTPURL(s.LoginURL) || !validHTTPURL(s.ProbeURL) {
			writeErr(w, http.StatusBadRequest, "invalid_browser_session")
			return
		}
		if other := anyBrowserSessionForHost("https://" + s.Host + "/"); other != nil && other.ID != id {
			writeErr(w, http.StatusConflict, "browser_session_domain_exists")
			return
		}
		if _, err := db.Exec(`UPDATE browser_sessions SET host=?, exit_id=?, login_url=?, probe_url=?,
			enabled=?, updated_at=datetime('now') WHERE id=?`,
			s.Host, s.ExitID, s.LoginURL, s.ProbeURL, enabled, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		// An open login window still holds the old exit/URL; close
		// it so the next login-start applies the new config.
		stopBrowserLogin(id)
		clearBrowserDOMCache(id)
		updated, _, _ := getBrowserSession(id)
		writeJSON(w, http.StatusOK, map[string]any{"item": updated})
	case http.MethodDelete:
		stopBrowserLogin(id)
		if _, err := db.Exec(`DELETE FROM browser_sessions WHERE id=?`, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}
