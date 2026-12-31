package main

// Provider cookie renewal for scraping / stock probes.
//
// Some storefronts gate pages behind a session / clearance cookie. The
// admin can configure, per provider host: which exit to use, a refresh
// URL to visit on an interval (default daily), the User-Agent the
// cookie was issued to, and optionally paste a Cookie header obtained
// from their own normal browser visit through that exit. A scheduler
// periodically visits the refresh URL through the configured exit with
// the stored cookie, merges any Set-Cookie back into storage, and the
// stock probe / fetcher attaches the stored cookie (only on the
// configured exit, since clearance cookies are bound to the exit IP
// and UA) when fetching that host.
//
// This is plain session renewal: it does not solve CAPTCHAs or
// Cloudflare JS challenges. If the refresh visit lands on a challenge
// page the status is recorded as "challenge" and no cookie is invented
// (verified for DMIT via the Hong Kong exit: plain HTTP gets
// cf-mitigated: challenge and no cf_clearance is issued).

import (
	"fmt"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type providerCookie struct {
	ID              int64  `json:"id"`
	Host            string `json:"host"`
	ExitID          int64  `json:"exit_id"` // 0 = direct
	RefreshURL      string `json:"refresh_url"`
	IntervalHours   int    `json:"interval_hours"`
	UserAgent       string `json:"user_agent"`
	CookieNames     string `json:"cookie_names"` // names only, values never leave the server
	HasCookie       bool   `json:"has_cookie"`
	Enabled         bool   `json:"enabled"`
	LastStatus      string `json:"last_status"` // ok | challenge | fail | ""
	LastError       string `json:"last_error"`
	LastRefreshedAt string `json:"last_refreshed_at"`
	cookieHeader    string
}

const providerCookieCols = `id, COALESCE(host,''), COALESCE(exit_id,0), COALESCE(refresh_url,''),
	COALESCE(interval_hours,24), COALESCE(user_agent,''), COALESCE(cookie_header,''),
	COALESCE(enabled,1), COALESCE(last_status,''), COALESCE(last_error,''),
	COALESCE(last_refreshed_at,'')`

func scanProviderCookie(scan func(...any) error) (*providerCookie, error) {
	var c providerCookie
	var enabled int
	if err := scan(&c.ID, &c.Host, &c.ExitID, &c.RefreshURL, &c.IntervalHours,
		&c.UserAgent, &c.cookieHeader, &enabled, &c.LastStatus, &c.LastError,
		&c.LastRefreshedAt); err != nil {
		return nil, err
	}
	c.Enabled = enabled != 0
	c.HasCookie = strings.TrimSpace(c.cookieHeader) != ""
	c.CookieNames = strings.Join(cookieHeaderNames(c.cookieHeader), ", ")
	return &c, nil
}

func listProviderCookies() []*providerCookie {
	if db == nil {
		return nil
	}
	rows, err := db.Query(`SELECT ` + providerCookieCols + ` FROM provider_cookies ORDER BY host, id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*providerCookie
	for rows.Next() {
		if c, err := scanProviderCookie(rows.Scan); err == nil {
			out = append(out, c)
		}
	}
	return out
}

func getProviderCookie(id int64) (*providerCookie, error) {
	return scanProviderCookie(db.QueryRow(`SELECT `+providerCookieCols+` FROM provider_cookies WHERE id = ?`, id).Scan)
}

// cookieConfigForHost returns the enabled config matching a fetch URL's
// host (exact or parent-domain match), or nil.
func cookieConfigForHost(rawURL string) *providerCookie {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" || db == nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	for _, c := range listProviderCookies() {
		if !c.Enabled {
			continue
		}
		h := strings.ToLower(strings.TrimPrefix(c.Host, "."))
		if host == h || strings.HasSuffix(host, "."+h) {
			return c
		}
	}
	return nil
}

// cookieHostMatches: refresh/final URL host must be the configured
// host or a subdomain of it, otherwise stored cookies could be sent
// to (or harvested from) a third-party site.
func cookieHostMatches(configHost, rawURL string) bool {
	h := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(configHost), "."))
	u, err := url.Parse(rawURL)
	if err != nil || h == "" || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == h || strings.HasSuffix(host, "."+h)
}

func validateCookieConfig(c *providerCookie) error {
	if c == nil || strings.TrimSpace(c.Host) == "" {
		return fmt.Errorf("cookie config host empty")
	}
	if _, err := validateFetchURL(c.RefreshURL); err != nil {
		return err
	}
	if !cookieHostMatches(c.Host, c.RefreshURL) {
		return fmt.Errorf("refresh_url host does not match configured host %s", c.Host)
	}
	return nil
}

// parseCookieHeader parses "a=1; b=2" into cookies (values kept verbatim).
func parseCookieHeader(header string) []*http.Cookie {
	var out []*http.Cookie
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, value, ok := strings.Cut(part, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		out = append(out, &http.Cookie{Name: name, Value: strings.TrimSpace(value)})
	}
	return out
}

func cookieHeaderNames(header string) []string {
	var names []string
	for _, c := range parseCookieHeader(header) {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	return names
}

func serializeCookies(cookies []*http.Cookie) string {
	seen := map[string]string{}
	var order []string
	for _, c := range cookies {
		if _, ok := seen[c.Name]; !ok {
			order = append(order, c.Name)
		}
		seen[c.Name] = c.Value
	}
	sort.Strings(order)
	parts := make([]string, 0, len(order))
	for _, n := range order {
		parts = append(parts, n+"="+seen[n])
	}
	return strings.Join(parts, "; ")
}

// mergeCookieHeaders: fresh Set-Cookie values win over stored ones.
func mergeCookieHeaders(stored string, fresh []*http.Cookie) string {
	all := parseCookieHeader(stored)
	all = append(all, fresh...)
	return serializeCookies(all)
}

type uaTransport struct {
	base http.RoundTripper
	ua   string
}

func (t uaTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.ua != "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", t.ua)
	}
	base := t.base
	if base == nil {
		base = sharedSafeTransport
	}
	return base.RoundTrip(req)
}

// clientForCookieConfig builds a client on the configured exit (or
// direct) with a jar seeded from the stored cookie and the configured
// UA, so clearance cookies stay bound to the IP/UA they were issued to.
func clientForCookieConfig(c *providerCookie) (*http.Client, *cookiejar.Jar, error) {
	if err := validateCookieConfig(c); err != nil {
		return nil, nil, err
	}
	var tr http.RoundTripper = sharedSafeTransport // direct: SSRF-safe dialer, reused
	if c.ExitID > 0 {
		e, err := getExitProxy(c.ExitID)
		if err != nil {
			return nil, nil, fmt.Errorf("exit %d not found", c.ExitID)
		}
		et, err := transportForExit(e.URL)
		if err != nil {
			return nil, nil, err
		}
		tr = et
	}
	if c.UserAgent != "" {
		tr = uaTransport{base: tr, ua: c.UserAgent}
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, nil, err
	}
	if c.cookieHeader != "" {
		if u, err := url.Parse(c.RefreshURL); err == nil && u.Host != "" {
			jar.SetCookies(u, parseCookieHeader(c.cookieHeader))
		}
	}
	return &http.Client{Transport: tr, Jar: jar}, jar, nil
}

// cookieAttempt returns a preferred egress attempt carrying the stored
// cookie for this URL's host, or nil when no config matches.
func cookieAttempt(rawURL string) *egressAttempt {
	c := cookieConfigForHost(rawURL)
	if c == nil || c.cookieHeader == "" {
		return nil
	}
	client, _, err := clientForCookieConfig(c)
	if err != nil {
		return nil
	}
	return &egressAttempt{name: "cookie:" + c.Host, proxyID: c.ExitID, proxied: c.ExitID > 0, client: client}
}

// refreshProviderCookie visits the refresh URL through the configured
// exit with the stored cookie and merges Set-Cookie back. A Cloudflare
// challenge is recorded as such; nothing is solved or fabricated.
func refreshProviderCookie(c *providerCookie) *providerCookie {
	client, jar, err := clientForCookieConfig(c)
	if err != nil {
		c.LastStatus, c.LastError = "fail", err.Error()
		recordCookieRefresh(c)
		return c
	}
	body, finalURL, status, header, err := fetchRawMode(client, c.RefreshURL, 25*time.Second, c.ExitID > 0)
	c.LastRefreshedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
	switch {
	case err != nil:
		c.LastStatus, c.LastError = "fail", err.Error()
	case isBlockedResponse(status, header, body, nil):
		c.LastStatus = "challenge"
		c.LastError = fmt.Sprintf("HTTP %d challenge page; cookie not renewed (needs a normal browser visit through this exit, then paste the cookie)", status)
	default:
		c.LastStatus, c.LastError = "ok", ""
		if u, perr := url.Parse(finalURL); perr == nil && cookieHostMatches(c.Host, finalURL) {
			if fresh := jar.Cookies(u); len(fresh) > 0 {
				c.cookieHeader = mergeCookieHeaders(c.cookieHeader, fresh)
			}
		}
	}
	recordCookieRefresh(c)
	log.Printf("[cookie] refresh %s via exit %d: %s", c.Host, c.ExitID, c.LastStatus)
	return c
}

func recordCookieRefresh(c *providerCookie) {
	if c.LastRefreshedAt == "" {
		c.LastRefreshedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
	}
	c.HasCookie = strings.TrimSpace(c.cookieHeader) != ""
	c.CookieNames = strings.Join(cookieHeaderNames(c.cookieHeader), ", ")
	if db == nil || c.ID <= 0 {
		return
	}
	_, _ = db.Exec(`UPDATE provider_cookies SET cookie_header = ?, last_status = ?,
		last_error = ?, last_refreshed_at = ?, updated_at = datetime('now') WHERE id = ?`,
		c.cookieHeader, c.LastStatus, c.LastError, c.LastRefreshedAt, c.ID)
}

func cookieRefreshDue(c *providerCookie, now time.Time) bool {
	if !c.Enabled {
		return false
	}
	if c.LastRefreshedAt == "" {
		return true
	}
	last, err := time.Parse("2006-01-02 15:04:05", c.LastRefreshedAt)
	if err != nil {
		return true
	}
	hours := c.IntervalHours
	if hours <= 0 {
		hours = 24
	}
	return now.UTC().After(last.Add(time.Duration(hours) * time.Hour))
}

// cookieRefreshLoop checks every 10 minutes and renews due configs
// (daily by default).
func cookieRefreshLoop() {
	for {
		for _, c := range listProviderCookies() {
			if cookieRefreshDue(c, time.Now()) {
				refreshProviderCookie(c)
			}
		}
		time.Sleep(10 * time.Minute)
	}
}

// ---- admin API ----

func handleAdminCookiesList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	items := listProviderCookies()
	if items == nil {
		items = []*providerCookie{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func handleAdminCookieCreate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	host := strings.ToLower(strings.TrimSpace(bodyStr(b, "host")))
	refreshURL := strings.TrimSpace(bodyStr(b, "refresh_url"))
	if host == "" {
		if u, perr := url.Parse(refreshURL); perr == nil {
			host = strings.ToLower(u.Hostname())
		}
	}
	if err := validateCookieConfig(&providerCookie{Host: host, RefreshURL: refreshURL}); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_cookie_config")
		return
	}
	exitID, _ := bodyInt(b, "exit_id")
	hours := 24
	if v, ok := bodyInt(b, "interval_hours"); ok && v > 0 {
		hours = int(v)
	}
	enabled := 1
	if v, ok := bodyBool(b, "enabled"); ok && !v {
		enabled = 0
	}
	res, err := db.Exec(`INSERT INTO provider_cookies(host, exit_id, refresh_url, interval_hours,
		user_agent, cookie_header, enabled) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		host, exitID, refreshURL, hours,
		strings.TrimSpace(bodyStr(b, "user_agent")),
		strings.TrimSpace(bodyStr(b, "cookie")), enabled)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	c, _ := getProviderCookie(id)
	writeJSON(w, http.StatusCreated, map[string]any{"item": c})
}

func handleAdminCookieByID(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/cookies/"), "/")
	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid_id")
		return
	}
	c, err := getProviderCookie(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "cookie_not_found")
		return
	}
	if len(parts) == 2 && parts[1] == "refresh" && r.Method == http.MethodPost {
		writeJSON(w, http.StatusOK, map[string]any{"item": refreshProviderCookie(c)})
		return
	}
	switch r.Method {
	case http.MethodPut:
		b := decodeBody(r)
		if _, ok := b["host"]; ok {
			c.Host = strings.ToLower(strings.TrimSpace(bodyStr(b, "host")))
		}
		if _, ok := b["refresh_url"]; ok {
			c.RefreshURL = strings.TrimSpace(bodyStr(b, "refresh_url"))
		}
		if v, ok := bodyInt(b, "exit_id"); ok {
			c.ExitID = v
		}
		if v, ok := bodyInt(b, "interval_hours"); ok && v > 0 {
			c.IntervalHours = int(v)
		}
		if _, ok := b["user_agent"]; ok {
			c.UserAgent = strings.TrimSpace(bodyStr(b, "user_agent"))
		}
		// Empty cookie field keeps the stored one (values are never
		// sent back to the browser to round-trip).
		if v := strings.TrimSpace(bodyStr(b, "cookie")); v != "" {
			c.cookieHeader = v
		}
		enabled := 0
		if c.Enabled {
			enabled = 1
		}
		if v, ok := bodyBool(b, "enabled"); ok {
			if v {
				enabled = 1
			} else {
				enabled = 0
			}
		}
		if err := validateCookieConfig(c); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_cookie_config")
			return
		}
		if _, err := db.Exec(`UPDATE provider_cookies SET host = ?, exit_id = ?, refresh_url = ?,
			interval_hours = ?, user_agent = ?, cookie_header = ?, enabled = ?,
			updated_at = datetime('now') WHERE id = ?`,
			c.Host, c.ExitID, c.RefreshURL, c.IntervalHours, c.UserAgent, c.cookieHeader, enabled, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		updated, _ := getProviderCookie(id)
		writeJSON(w, http.StatusOK, map[string]any{"item": updated})
	case http.MethodDelete:
		if _, err := db.Exec(`DELETE FROM provider_cookies WHERE id = ?`, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}
