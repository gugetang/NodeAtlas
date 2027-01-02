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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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
	"golang.org/x/net/websocket"
)

type browserSession struct {
	ID               int64  `json:"id"`
	Host             string `json:"host"`
	ExitID           int64  `json:"exit_id"`
	LoginURL         string `json:"login_url"`
	ProbeURL         string `json:"probe_url"`
	Enabled          bool   `json:"enabled"`
	LastStatus       string `json:"last_status"` // ok|need_verify|need_login|fail|""
	LastStock        string `json:"last_stock"`
	LastError        string `json:"last_error"`
	LastProbedAt     string `json:"last_probed_at"`
	ManualVerifiedAt string `json:"manual_verified_at"`
	LoginRunning     bool   `json:"login_running"`
}

const browserSessionCols = `id, COALESCE(host,''), COALESCE(exit_id,0), COALESCE(login_url,''),
	COALESCE(probe_url,''), COALESCE(enabled,1), COALESCE(last_status,''),
	COALESCE(last_stock,''), COALESCE(last_error,''), COALESCE(last_probed_at,''),
	COALESCE(last_notified_at,''), COALESCE(manual_verified_at,'')`

func scanBrowserSession(scan func(...any) error) (*browserSession, string, error) {
	var s browserSession
	var enabled int
	var notified string
	err := scan(&s.ID, &s.Host, &s.ExitID, &s.LoginURL, &s.ProbeURL, &enabled,
		&s.LastStatus, &s.LastStock, &s.LastError, &s.LastProbedAt, &notified, &s.ManualVerifiedAt)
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

// resolveBrowserSessionExit binds the session to the first enabled
// exit when it has none (or its exit was disabled/deleted), so a
// verification window / probe never silently falls back to the
// server's direct IP — Cloudflare loops forever on that IP and the
// cf_clearance in the profile is bound to the exit IP anyway.
// When exits are configured but none is usable (all disabled, or
// the master switch is off) it returns an explicit error instead
// of browsing direct. No exits configured at all = direct is the
// admin's only route, allowed.
func resolveBrowserSessionExit(s *browserSession) error {
	if s == nil || db == nil {
		return nil
	}
	all := listExitProxies(false)
	if len(all) == 0 {
		s.ExitID = 0
		return nil
	}
	if !exitEnabled() {
		return fmt.Errorf("出口总开关已关闭：验证窗口/探针不会改走服务器直连 IP（会被 Cloudflare 循环拦截），请先在出口管理打开总开关")
	}
	enabled := listExitProxies(true)
	if len(enabled) == 0 {
		return fmt.Errorf("已配置出口但全部被禁用：验证窗口/探针不会改走服务器直连 IP（会被 Cloudflare 循环拦截），请先启用一个出口")
	}
	for _, e := range enabled {
		if e.ID == s.ExitID {
			return nil
		}
	}
	s.ExitID = enabled[0].ID
	if s.ID > 0 {
		_, _ = db.Exec(`UPDATE browser_sessions SET exit_id=?, updated_at=datetime('now') WHERE id=?`, s.ExitID, s.ID)
	}
	log.Printf("[browser] session %s auto-bound to first enabled exit_id=%d", s.Host, s.ExitID)
	return nil
}

func stopAllBrowserLogins() {
	loginMu.Lock()
	procs := make([]*loginProc, 0, len(loginProcs))
	for id, p := range loginProcs {
		procs = append(procs, p)
		delete(loginProcs, id)
	}
	loginMu.Unlock()
	for _, p := range procs {
		stopLoginProc(p)
	}
}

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
	if isNonOrderURL(rawURL) {
		return nil // BGP/LG 类域名不建商家会话
	}
	if s := anyBrowserSessionForHost(rawURL); s != nil {
		if !s.Enabled {
			return nil
		}
		_ = resolveBrowserSessionExit(s)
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
	if exitEnabled() {
		if exits := listExitProxies(true); len(exits) > 0 {
			exitID = exits[0].ID
		}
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

// browserEnv gives Chromium a real HOME inside the profile tree plus
// language/timezone matching the exit, instead of inheriting the
// container's root HOME and defaults.
func browserEnv(profile string) []string {
	home := filepath.Join(profile, "home")
	_ = os.MkdirAll(filepath.Join(home, ".config"), 0o700)
	_ = os.MkdirAll(filepath.Join(home, ".cache"), 0o700)
	return []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"TZ=" + browserTimezone,
		"LANG=zh_CN.UTF-8",
		"LANGUAGE=zh_CN:zh",
	}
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
func chromiumArgs(bin, profile string, exitID int64, headed bool) []string {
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
		// Same fingerprint in verification window and probe:
		// navigator.webdriver must not differ between them, or
		// Cloudflare re-challenges the probe despite cf_clearance.
		"--disable-blink-features=AutomationControlled",
		// Private Network Access: public pages must not reach
		// private-network subresources from inside Chromium.
		// (Top-level target is pre-validated in fetchBrowserDOM /
		// startBrowserLogin; in-page redirects/rebinding remain a
		// documented downgrade — use an exit proxy for full control.)
		"--enable-features=BlockInsecurePrivateNetworkRequests",
	}
	if p := proxyArg(exitID); p != "" {
		args = append(args, "--proxy-server="+p, "--proxy-bypass-list=<-loopback>")
	}
	if headed {
		args = append(args, "--test-type", "--start-maximized")
	}
	return args
}

// proxyArg converts an exit URL to Chromium --proxy-server value.
// Credentials in proxy URL are supported by Chromium for http proxies;
// socks5 with auth is not, so it is passed without (documented limit).
func proxyArg(exitID int64) string {
	if exitID <= 0 || !exitEnabled() {
		return ""
	}
	e, err := getExitProxy(exitID)
	if err != nil {
		return ""
	}
	u, err := url.Parse(e.URL)
	if err != nil {
		return ""
	}
	scheme := u.Scheme
	if scheme == "socks5h" {
		scheme = "socks5"
	}
	if u.User != nil && (scheme == "http" || scheme == "https") {
		return scheme + "://" + u.User.String() + "@" + u.Host
	}
	return scheme + "://" + u.Host
}

// Per-session probe locks: one merchant's slow render must not
// queue every other merchant behind a single global mutex. The
// profile singleton only requires serializing the same session.
var browserProbeMus sync.Map // sessionID -> *sync.Mutex

func browserProbeMuFor(id int64) *sync.Mutex {
	m, _ := browserProbeMus.LoadOrStore(id, &sync.Mutex{})
	return m.(*sync.Mutex)
}

// classifyBrowserDOM: same shared verdict order as every lane
// (see classifyStockPage). A bare password field in the rendered
// DOM is a login wall here because the browser session target is
// the merchant page itself, not a marketing page with a header
// login modal — but only after challenge/sold-out/buyable checks.
func classifyBrowserDOM(dom string) (stock, status string, locs []string) {
	stock, status, locs = classifyStockPage(dom, false)
	if status == "fail" {
		lower := strings.ToLower(dom)
		for _, m := range []string{`type="password"`, "type='password'"} {
			if strings.Contains(lower, m) {
				return "", "need_login", nil
			}
		}
	}
	return stock, status, locs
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

var (
	browserDOMCacheMu sync.Mutex
	browserDOMCache   = map[string]browserDOMCacheEntry{}
)

func clearBrowserDOMCache(sessionID int64) {
	browserDOMCacheMu.Lock()
	defer browserDOMCacheMu.Unlock()
	prefix := strconv.FormatInt(sessionID, 10) + "|"
	for k := range browserDOMCache {
		if strings.HasPrefix(k, prefix) {
			delete(browserDOMCache, k)
		}
	}
}

func browserSessionRecentlyBlocked(s *browserSession) bool {
	if s.LastStatus != "need_verify" && s.LastStatus != "need_login" && s.LastStatus != "grace" {
		return false
	}
	t, err := time.Parse("2006-01-02 15:04:05", s.LastProbedAt)
	return err == nil && time.Since(t) < 60*time.Second
}

// renderBrowserDOM tries headless --dump-dom first, headed CDP as
// fallback. Measured live on DMIT (2027-01-01): with a valid
// cf_clearance in the profile, headless dump-dom rendered the full
// homepage, while the headed CDP probe (remote-debugging, tab via
// /json/new, Runtime.evaluate polling, no window manager) was
// re-challenged on the same URL/profile/exit/UA — the automation
// surface, not the clearance, was the difference. Headless is also
// faster, which the 30s fast lane needs. A challenged headless
// render still falls through to the headed browser, and a page
// that challenges both returns need_verify for manual passing.
func renderBrowserDOM(s *browserSession, bin, profile, target string) (string, error) {
	dom, err := renderHeadlessDOM(s, bin, profile, target)
	if err == nil && len(dom) > 500 && !cloudflareChallengeRe.MatchString(dom) {
		return dom, nil
	}
	headed, herr := renderHeadedCDP(s, bin, profile, target)
	if herr != nil && len(headed) < 200 {
		if len(dom) >= 200 {
			return dom, nil
		}
		return headed, herr
	}
	return headed, nil
}

// renderHeadedCDP renders target in HEADED Chromium under Xvfb —
// the exact same browser the admin used in the verification window
// (same profile, UA, exit, fingerprint flags). Headless Chromium
// was re-challenged by Cloudflare despite a valid cf_clearance
// from the headed window (headless fingerprint differs), leaving
// sessions stuck in "grace". CDP (remote debugging on localhost)
// navigates and reads the DOM; if a challenge page appears we only
// wait for normal page load, never solve it — a still-challenged
// page returns as need_verify for the admin to pass by hand.
// Falls back to headless --dump-dom when Xvfb is unavailable.
func renderHeadedCDP(s *browserSession, bin, profile, target string) (string, error) {
	xvfb, err := exec.LookPath("Xvfb")
	if err != nil {
		return renderHeadlessDOM(s, bin, profile, target)
	}
	display := fmt.Sprintf(":%d", 100+int(s.ID%50))
	port := 19200 + int(s.ID%100)
	screen := fmt.Sprintf("%dx%dx24", browserWindowWidth, browserWindowHeight)
	xcmd := exec.Command(xvfb, display, "-screen", "0", screen, "-nolisten", "tcp")
	xcmd.Env = append(os.Environ(), browserEnv(profile)...)
	xcmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := xcmd.Start(); err != nil {
		return renderHeadlessDOM(s, bin, profile, target)
	}
	defer func() {
		_ = syscall.Kill(-xcmd.Process.Pid, syscall.SIGTERM)
		_, _ = xcmd.Process.Wait()
	}()
	time.Sleep(600 * time.Millisecond)
	clearStaleSingleton(profile)
	args := append(chromiumArgs(bin, profile, s.ExitID, true),
		"--remote-debugging-address=127.0.0.1",
		"--remote-allow-origins=*",
		fmt.Sprintf("--remote-debugging-port=%d", port),
		"about:blank")
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), append(browserEnv(profile), "DISPLAY="+display)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	defer func() {
		// SIGTERM first so Chromium flushes cookies (cf_clearance
		// renewal) to the persistent profile.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		done := make(chan struct{})
		go func() { _, _ = cmd.Process.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	}()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 5 * time.Second}
	deadline := time.Now().Add(15 * time.Second)
	for {
		resp, err := client.Get(base + "/json/version")
		if err == nil && resp.StatusCode == 200 {
			resp.Body.Close()
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("chromium devtools did not start")
		}
		time.Sleep(300 * time.Millisecond)
	}
	req, _ := http.NewRequest(http.MethodPut, base+"/json/new?"+url.QueryEscape(target), nil)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	var tab struct {
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &tab); err != nil || tab.WebSocketDebuggerURL == "" {
		return "", fmt.Errorf("chromium devtools tab: %s", strings.TrimSpace(string(body)))
	}
	ws, err := websocket.Dial(tab.WebSocketDebuggerURL, "", "http://127.0.0.1/")
	if err != nil {
		return "", err
	}
	defer ws.Close()
	_ = ws.SetDeadline(time.Now().Add(60 * time.Second))
	id := 0
	call := func(method string, params map[string]any) (json.RawMessage, error) {
		id++
		msg, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		if err := websocket.Message.Send(ws, string(msg)); err != nil {
			return nil, err
		}
		for {
			var raw string
			if err := websocket.Message.Receive(ws, &raw); err != nil {
				return nil, err
			}
			var reply struct {
				ID     int             `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal([]byte(raw), &reply); err != nil || reply.ID != id {
				continue // event, not our reply
			}
			if len(reply.Error) > 0 {
				return nil, fmt.Errorf("cdp %s: %s", method, reply.Error)
			}
			return reply.Result, nil
		}
	}
	if _, err := call("Page.enable", nil); err != nil {
		return "", err
	}
	if _, err := call("Page.navigate", map[string]any{"url": target}); err != nil {
		return "", err
	}
	// Poll the DOM until it settles on a real page or the deadline:
	// a Cloudflare interstitial that clears via cf_clearance turns
	// into the merchant page within seconds; one that does not is
	// returned as-is and classified need_verify.
	var dom string
	pollDeadline := time.Now().Add(20 * time.Second)
	for {
		time.Sleep(2 * time.Second)
		res, err := call("Runtime.evaluate", map[string]any{
			"expression":    "document.documentElement ? document.documentElement.outerHTML : ''",
			"returnByValue": true,
		})
		if err != nil {
			return dom, err
		}
		var eval struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		if err := json.Unmarshal(res, &eval); err == nil && eval.Result.Value != "" {
			dom = eval.Result.Value
		}
		if dom != "" && !cloudflareChallengeRe.MatchString(dom) && len(dom) > 500 {
			// Give late JS (config form / stock banner) a beat,
			// then take the final DOM.
			time.Sleep(1500 * time.Millisecond)
			if res, err := call("Runtime.evaluate", map[string]any{
				"expression":    "document.documentElement ? document.documentElement.outerHTML : ''",
				"returnByValue": true,
			}); err == nil {
				var eval2 struct {
					Result struct {
						Value string `json:"value"`
					} `json:"result"`
				}
				if err := json.Unmarshal(res, &eval2); err == nil && eval2.Result.Value != "" {
					dom = eval2.Result.Value
				}
			}
			return dom, nil
		}
		if time.Now().After(pollDeadline) {
			return dom, nil
		}
	}
}

func renderHeadlessDOM(s *browserSession, bin, profile, target string) (string, error) {
	clearStaleSingleton(profile)
	args := append(chromiumArgs(bin, profile, s.ExitID, false),
		"--headless=new", "--disable-gpu",
		"--timeout=45000", "--virtual-time-budget=20000",
		"--dump-dom", target)
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), browserEnv(profile)...)
	out, err := cmd.Output()
	if err != nil && len(out) < 200 {
		return "", fmt.Errorf("chromium: %v", err)
	}
	return string(out), nil
}

// fetchBrowserDOM renders target in headed Chromium (Xvfb) with the
// session's persistent profile (cf_clearance from the admin's manual
// verification rides along; no account login is involved unless the
// page itself demands one). Returns DOM + status:
// ok | need_verify (Cloudflare challenge) | need_login (password
// wall) | fail. Session status is recorded; stock is left to callers.
func fetchBrowserDOM(s *browserSession, target string) (string, string) {
	if err := resolveBrowserSessionExit(s); err != nil {
		log.Printf("[browser] %s probe not run direct: %v", s.Host, err)
		s.LastStatus, s.LastError = "fail", err.Error()
		if db != nil && s.ID > 0 {
			_, _ = db.Exec(`UPDATE browser_sessions SET last_status='fail', last_error=?, updated_at=datetime('now') WHERE id=?`, err.Error(), s.ID)
		}
		return "", "fail"
	}
	if target == "" {
		target = s.ProbeURL
	}
	// SSRF pre-check: Chromium itself cannot be dial-guarded, so the
	// top-level target must pass the same validation as HTTP fetches
	// before any navigation happens.
	{
		mode := fetchResolveRequired
		if s.ExitID > 0 {
			mode = fetchProxied
		}
		if err := validateFetchURL(target, mode); err != nil {
			return "", "fail"
		}
	}
	key := strconv.FormatInt(s.ID, 10) + "|" + target
	browserDOMCacheMu.Lock()
	if e, ok := browserDOMCache[key]; ok {
		ttl := 60 * time.Second
		if time.Since(e.at) < ttl {
			browserDOMCacheMu.Unlock()
			return e.dom, e.status
		}
	}
	browserDOMCacheMu.Unlock()

	probeMu := browserProbeMuFor(s.ID)
	probeMu.Lock()
	defer probeMu.Unlock()
	record := func(status, errMsg string) {
		// Manual verification grace is its own status, never "ok":
		// the probe is still challenged, only the admin's
		// manual pass is recent. True ok requires a clean render.
		if status == "need_verify" || status == "need_login" {
			if t, err := time.Parse("2006-01-02 15:04:05", s.ManualVerifiedAt); err == nil && time.Since(t) < 24*time.Hour {
				status = "grace"
				errMsg = "manual verification grace: probe still challenged (" + errMsg + ")"
			}
		}
		s.LastStatus, s.LastError = status, errMsg
		s.LastProbedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
		if db != nil && s.ID > 0 {
			if status == "ok" && s.ManualVerifiedAt != "" {
				_, _ = db.Exec(`UPDATE browser_sessions SET last_status=?, last_error=?,
					last_probed_at=?, manual_verified_at=datetime('now'), updated_at=datetime('now') WHERE id=?`,
					status, errMsg, s.LastProbedAt, s.ID)
			} else {
				_, _ = db.Exec(`UPDATE browser_sessions SET last_status=?, last_error=?,
					last_probed_at=?, updated_at=datetime('now') WHERE id=?`,
					status, errMsg, s.LastProbedAt, s.ID)
			}
		}
		if status == "need_verify" || status == "need_login" {
			notifyBrowserNeedLogin(s)
		}
	}
	finish := func(dom, status, errMsg string) (string, string) {
		if status == "need_verify" || status == "need_login" {
			if t, err := time.Parse("2006-01-02 15:04:05", s.ManualVerifiedAt); err == nil && time.Since(t) < 24*time.Hour {
				status = "grace"
				errMsg = "manual verification grace: probe still challenged (" + errMsg + ")"
			}
		}
		record(status, errMsg)
		browserDOMCacheMu.Lock()
		browserDOMCache[key] = browserDOMCacheEntry{dom: dom, status: status, at: time.Now()}
		browserDOMCacheMu.Unlock()
		log.Printf("[browser] render %s %s -> status=%s", s.Host, redactErrorText(errors.New(target)), status)
		return dom, status
	}
	if browserLoginRunning(s.ID) {
		// Verification window holds the profile; do not record over
		// its state mid-verification.
		if s.LastStatus == "need_verify" || s.LastStatus == "need_login" || s.LastStatus == "grace" {
			if s.LastStatus == "grace" {
				return "", "need_verify"
			}
			return "", s.LastStatus
		}
		return "", "need_verify"
	}
	if browserSessionRecentlyBlocked(s) {
		if s.LastStatus == "grace" {
			return "", "need_verify"
		}
		return "", s.LastStatus
	}
	bin := chromiumBin()
	if bin == "" {
		return finish("", "fail", "chromium not installed in image")
	}
	profile := browserProfileDir(s.ID)
	_ = os.MkdirAll(profile, 0o700)
	dom, err := renderBrowserDOM(s, bin, profile, target)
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
	case "need_verify", "grace":
		return "", errBrowserNeedVerify
	case "need_login":
		return "", errBrowserNeedLogin
	default:
		return "", fmt.Errorf("browser render failed for %s", redactErrorText(errors.New(rawURL)))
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
	log.Printf("[browser] probe %s %s -> stock=%q status=%s", s.Host, redactErrorText(errors.New(target)), stock, cstatus)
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
	if db == nil || isNonOrderURL(s.LoginURL) || isNonOrderURL("https://"+s.Host+"/") {
		return
	}
	// Host maps to an enabled merchant: the dedicated
	// per-merchant reminder (merchant/product context, same 24h
	// throttle) fires from applyStockProbe; stay silent here so
	// the admin gets one message, not two. Unmapped domains
	// (scrape-only) keep this generic reminder.
	if providerOwnsHost(s.Host) {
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
	chromium  *exec.Cmd
	stopped   bool
	restarts  int
}

// sessionVerificationURL is the page the admin must pass human
// verification on: a product buy/cart URL on the session domain
// when one exists, else the configured probe/login URL. Passing
// on the marketing homepage is not enough — DMIT's homepage
// cleared while every WHMCS path (cart.php, clientarea.php)
// still challenged, so a homepage verification left the stock
// probe stuck in grace. Generic for every merchant.
func sessionVerificationURL(s *browserSession) string {
	if db != nil {
		rows, err := db.Query(`SELECT COALESCE(buy_url,''), COALESCE(source_url,'')
			FROM products WHERE COALESCE(delisted,0)=0 ORDER BY id`)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var buy, src string
				if rows.Scan(&buy, &src) != nil {
					continue
				}
				for _, u := range []string{buy, src} {
					if u != "" && browserHostMatches(hostOf(u), s.Host) {
						return u
					}
				}
			}
		}
	}
	if s.ProbeURL != "" {
		return s.ProbeURL
	}
	if s.LoginURL != "" {
		return s.LoginURL
	}
	return "https://" + s.Host + "/"
}

func browserLoginSignature(s *browserSession) string {
	return proxyArg(s.ExitID) + "\n" + sessionVerificationURL(s)
}

var (
	loginMu    sync.Mutex
	loginProcs = map[int64]*loginProc{}
)

func browserLoginRunning(id int64) bool {
	loginMu.Lock()
	defer loginMu.Unlock()
	_, ok := loginProcs[id]
	return ok
}

// clearStaleSingleton removes Chromium's profile singleton files.
// Callers hold the per-session probe lock and have confirmed no login window is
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
			cmd.Env = append(os.Environ(), "DISPLAY="+display)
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
	loginURL := sessionVerificationURL(p.session)
	mode := fetchResolveRequired
	if p.session.ExitID > 0 {
		mode = fetchProxied
	}
	if err := validateFetchURL(loginURL, mode); err != nil {
		return err
	}
	args := append(chromiumArgs(bin, p.profile, p.session.ExitID, true), loginURL)
	c := exec.Command(bin, args...)
	c.Env = append(os.Environ(), append(browserEnv(p.profile), "DISPLAY="+p.display)...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// Capture stderr so a dying window leaves a reason behind
	// instead of a silent blank desktop.
	if lf, err := os.OpenFile(filepath.Join(p.profile, "login-window.log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
		fmt.Fprintf(lf, "--- chromium start %s ---\n", time.Now().Format(time.RFC3339))
		c.Stderr = lf
		defer lf.Close()
	}
	if err := c.Start(); err != nil {
		return err
	}
	p.mu.Lock()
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
	if err := resolveBrowserSessionExit(s); err != nil {
		return err
	}
	if v := sessionVerificationURL(s); v != "" && (v != s.LoginURL || v != s.ProbeURL) {
		s.LoginURL, s.ProbeURL = v, v
		if db != nil && s.ID > 0 {
			_, _ = db.Exec(`UPDATE browser_sessions SET login_url=?, probe_url=?,
				updated_at=datetime('now') WHERE id=?`, v, v, s.ID)
		}
	}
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
	p := &loginProc{
		signature: signature, exitID: s.ExitID, session: s,
		profile: profile, display: ":99",
	}
	// Reserve the slot BEFORE starting anything: the automatic
	// probe checks browserLoginRunning and must not grab the
	// profile while the window is coming up. A headless probe
	// holding the profile makes the headed Chromium exit on the
	// singleton lock, leaving a blank desktop.
	loginProcs[s.ID] = p
	loginMu.Unlock()

	// Wait for any in-flight headless probe to release the profile.
	probeMu := browserProbeMuFor(s.ID)
	probeMu.Lock()
	defer probeMu.Unlock()

	p.mu.Lock()
	stopped := p.stopped
	p.mu.Unlock()
	if stopped {
		return fmt.Errorf("login window closed while starting")
	}

	var cmds []*exec.Cmd
	start := func(name string, args []string, env []string) error {
		c := exec.Command(name, args...)
		c.Env = append(os.Environ(), env...)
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
	if err := start("x11vnc", []string{"-display", p.display, "-localhost", "-nopw", "-forever", "-shared", "-rfbport", "5900"}, nil); err != nil {
		return cleanup(err)
	}
	webRoot := "/usr/share/novnc"
	if _, err := os.Stat(webRoot); err != nil {
		webRoot = "/usr/share/webapps/novnc"
	}
	if err := start("websockify", []string{"--web=" + webRoot, "127.0.0.1:6080", "127.0.0.1:5900"}, nil); err != nil {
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
	// Mask the proxy password: proxyArg carries credentials for
	// Chromium, they must not land in the log (audit #3/#30).
	log.Printf("[browser] login window %s started (exit_id=%d proxy=%q chromium_alive=%v)",
		s.Host, s.ExitID, maskExitURL(proxyArg(s.ExitID)), p.chromiumAlive())
	return nil
}

func stopBrowserLogin(id int64) {
	loginMu.Lock()
	p := loginProcs[id]
	loginMu.Unlock()
	// Keep the map entry while stopping: probes check
	// browserLoginRunning and must not grab the profile (and
	// delete its singleton lock) while the window Chromium is
	// still flushing cf_clearance to disk. Removing the entry
	// first raced the immediate re-probe against the dying
	// window and recorded a bogus fail.
	stopLoginProc(p)
	loginMu.Lock()
	if loginProcs[id] == p {
		delete(loginProcs, id)
	}
	loginMu.Unlock()
}

// stopBrowserLoginsForExit closes login windows using an exit that
// was just edited/deleted, so they cannot keep browsing through the
// stale proxy configuration.
func stopBrowserLoginsForExit(exitID int64) {
	loginMu.Lock()
	var procs []*loginProc
	for _, p := range loginProcs {
		if p.exitID == exitID {
			procs = append(procs, p)
		}
	}
	loginMu.Unlock()
	for _, p := range procs {
		stopBrowserLogin(p.session.ID)
	}
}

func stopLoginProc(p *loginProc) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.stopped = true
	cmds := append([]*exec.Cmd(nil), p.cmds...)
	chromium := p.chromium
	p.mu.Unlock()
	// Chromium FIRST, alone, and wait for it to actually exit:
	// SIGTERM to the whole stack at once (Xvfb/fluxbox included)
	// plus SIGKILL after 2s could kill Chromium before it flushed
	// the cf_clearance cookie the admin just earned to the
	// profile. Only after Chromium is gone do the rest stop.
	if chromium != nil && chromium.Process != nil {
		_ = syscall.Kill(-chromium.Process.Pid, syscall.SIGTERM)
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			if chromium.ProcessState != nil {
				break
			}
			if err := syscall.Kill(chromium.Process.Pid, 0); err != nil {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	for i := len(cmds) - 1; i >= 0; i-- {
		if cmds[i].Process != nil && cmds[i] != chromium {
			_ = syscall.Kill(-cmds[i].Process.Pid, syscall.SIGTERM)
		}
	}
	time.Sleep(1 * time.Second)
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
	for _, s := range items {
		if err := resolveBrowserSessionExit(s); err != nil {
			s.LastError = err.Error()
		}
	}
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
	{
		tmp := &browserSession{Host: host, ExitID: exitID}
		_ = resolveBrowserSessionExit(tmp)
		exitID = tmp.ExitID
	}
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
			// Not "ok" yet: only a clean headless render earns ok
			// (or grace if still challenged). Clear product backoff
			// and re-probe this domain's products immediately.
			_, _ = db.Exec(`UPDATE browser_sessions SET last_status='', last_error='',
				last_probed_at='', manual_verified_at=datetime('now') WHERE id=?`, id)
			if fresh, _, err := getBrowserSession(id); err == nil && fresh.Enabled {
				go reprobeProductsForSession(fresh)
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			return
		case "vnc":
			// Admin-authenticated reverse proxy to local noVNC.
			target, _ := url.Parse("http://127.0.0.1:6080")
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
		_ = resolveBrowserSessionExit(s)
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

// reprobeProductsForSession clears probe backoff for every product
// on the session's domain and re-probes them immediately, so a
// manual verification pass refreshes stock + check time at once
// instead of waiting out the failure backoff (DMIT sat 30min).
func reprobeProductsForSession(s *browserSession) int {
	if db == nil || s == nil {
		return 0
	}
	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p WHERE COALESCE(p.delisted,0) = 0 ORDER BY p.id`)
	if err != nil {
		return 0
	}
	var targets []*productJSON
	for rows.Next() {
		p, err := scanProductRow(rows)
		if err != nil {
			continue
		}
		for _, u := range []string{strVal(p.BuyURL), strVal(p.SourceURL)} {
			if u != "" && browserHostMatches(hostOf(u), s.Host) {
				targets = append(targets, p)
				break
			}
		}
	}
	rows.Close()
	for _, p := range targets {
		clearProbeBackoff(p.ID)
		applyStockProbe(p)
	}
	if len(targets) == 0 && s.Enabled {
		probeBrowserSession(s, "")
	}
	return len(targets)
}

func strVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// browserSessionRenewLoop renews manually verified sessions every 15 minutes.
func browserSessionRenewLoop() {
	for {
		time.Sleep(15 * time.Minute)
		for _, s := range listBrowserSessions() {
			if s.ManualVerifiedAt != "" && (s.LastStatus == "ok" || s.LastStatus == "grace") {
				probeBrowserSession(s, "")
			}
		}
	}
}
