package main

// Persistent browser-session probe for Cloudflare-gated storefronts.
//
// Generic per-host config: exit, login URL, probe URL. A headless
// Chromium with a persistent profile directory (data/browser/<id>)
// visits the product/cart URL through the configured exit; the
// rendered DOM decides stock with the same markers as the HTTP probe.
// Login is manual only: the admin opens a noVNC window (Xvfb +
// headed Chromium + x11vnc + websockify, proxied behind admin auth)
// and types credentials themselves. No password is stored or filled,
// no CAPTCHA/JS challenge is solved programmatically. When the DOM
// shows a login page or challenge, status becomes need_login and
// admins are reminded (throttled) to log in again.

import (
	"context"
	"fmt"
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
)

type browserSession struct {
	ID           int64  `json:"id"`
	Host         string `json:"host"`
	ExitID       int64  `json:"exit_id"`
	LoginURL     string `json:"login_url"`
	ProbeURL     string `json:"probe_url"`
	Enabled      bool   `json:"enabled"`
	LastStatus   string `json:"last_status"` // ok|need_login|fail|""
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

func browserSessionForHost(rawURL string) *browserSession {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	for _, s := range listBrowserSessions() {
		if !s.Enabled {
			continue
		}
		h := strings.ToLower(strings.TrimPrefix(s.Host, "."))
		if host == h || strings.HasSuffix(host, "."+h) {
			return s
		}
	}
	return nil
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
	if exitID <= 0 {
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

var browserProbeMu sync.Mutex

// classifyBrowserDOM: stock verdict + status from rendered DOM.
func classifyBrowserDOM(dom string) (stock, status string, locs []string) {
	if cloudflareChallengeRe.MatchString(dom) {
		return "", "need_login", nil
	}
	lower := strings.ToLower(dom)
	loginMarkers := []string{`type="password"`, "type='password'", "clientarea.php?login", "/login", "sign in", "登录"}
	// A cart/config page wins over stray login links in the header.
	if strings.Contains(lower, "confproduct") || strings.Contains(lower, "configure product") ||
		strings.Contains(lower, "order summary") || strings.Contains(dom, "配置产品") {
		if doc, err := goquery.NewDocumentFromReader(strings.NewReader(dom)); err == nil {
			locs = extractWHMCSConfigLocations(doc)
		}
		return "in", "ok", locs
	}
	if outWordsRe.MatchString(dom) || soldOutControlRe.MatchString(dom) {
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

func probeBrowserSessionStatus(s *browserSession, overrideURL string) (string, []string, string) {
	browserProbeMu.Lock()
	defer browserProbeMu.Unlock()
	target := overrideURL
	if target == "" {
		target = s.ProbeURL
	}
	record := func(stock, status, errMsg string) {
		s.LastStock, s.LastStatus, s.LastError = stock, status, errMsg
		s.LastProbedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
		if db != nil && s.ID > 0 {
			_, _ = db.Exec(`UPDATE browser_sessions SET last_stock=?, last_status=?, last_error=?,
				last_probed_at=?, updated_at=datetime('now') WHERE id=?`,
				stock, status, errMsg, s.LastProbedAt, s.ID)
		}
		if status == "need_login" {
			notifyBrowserNeedLogin(s)
		}
	}
	bin := chromiumBin()
	if bin == "" {
		record("", "fail", "chromium not installed in image")
		return "", nil, "fail"
	}
	if browserLoginRunning(s.ID) {
		// Do not record: the automatic stock cycle probes every
		// ~30s, and clobbering last_status with "login window open"
		// while the admin is mid-login hides the real state.
		return "", nil, s.LastStatus
	}
	profile := browserProfileDir(s.ID)
	_ = os.MkdirAll(profile, 0o700)
	clearStaleSingleton(profile)
	args := append(chromiumArgs(bin, profile, s.ExitID, false),
		"--headless=new", "--disable-gpu",
		"--virtual-time-budget=20000", "--timeout=45000",
		"--dump-dom", target)
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), browserEnv(profile)...)
	out, err := cmd.Output()
	dom := string(out)
	if err != nil && len(dom) < 200 {
		record("", "fail", fmt.Sprintf("chromium: %v", err))
		return "", nil, "fail"
	}
	stock, status, locs := classifyBrowserDOM(dom)
	errMsg := ""
	if status == "need_login" {
		errMsg = "session expired or challenge; admin must log in again via 后台→出口管理→浏览器会话→登录窗口"
	} else if status == "fail" {
		errMsg = "could not determine stock from rendered page"
	}
	record(stock, status, errMsg)
	log.Printf("[browser] probe %s %s -> stock=%q status=%s", s.Host, target, stock, status)
	return stock, locs, status
}

// probeViaBrowserSession is called from probeStockEx for WHMCS links
// whose host has an enabled browser session.
func probeViaBrowserSession(buyURL string) (string, []string) {
	stock, locs, _ := probeViaBrowserSessionStatus(buyURL)
	return stock, locs
}

func probeViaBrowserSessionStatus(buyURL string) (string, []string, string) {
	s := browserSessionForHost(buyURL)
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
	text := fmt.Sprintf("⚠️ NodeAtlas 浏览器会话过期：%s 需要站长重新登录\n后台 → 出口管理 → 商家浏览器会话 → 登录窗口，手动登录后点「结束登录」。\n登录页：%s", s.Host, s.LoginURL)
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
			_ = sendEmail(a.email, "NodeAtlas browser session needs login: "+s.Host, text)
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

func browserLoginSignature(s *browserSession) string {
	loginURL := s.LoginURL
	if loginURL == "" {
		loginURL = "https://" + s.Host + "/"
	}
	return proxyArg(s.ExitID) + "\n" + loginURL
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
// Callers hold browserProbeMu and have confirmed no login window is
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
	loginURL := p.session.LoginURL
	if loginURL == "" {
		loginURL = "https://" + p.session.Host + "/"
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
	browserProbeMu.Lock()
	defer browserProbeMu.Unlock()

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
	log.Printf("[browser] login window %s started (exit_id=%d proxy=%q chromium_alive=%v)",
		s.Host, s.ExitID, proxyArg(s.ExitID), p.chromiumAlive())
	return nil
}

func stopBrowserLogin(id int64) {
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
	p.mu.Unlock()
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
	host := strings.ToLower(strings.TrimSpace(bodyStr(b, "host")))
	if host == "" {
		for _, raw := range []string{probeURL, loginURL} {
			if u, err := url.Parse(raw); err == nil && u.Hostname() != "" {
				host = strings.ToLower(u.Hostname())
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
			s.Host = strings.ToLower(strings.TrimSpace(bodyStr(b, "host")))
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
		if _, err := db.Exec(`UPDATE browser_sessions SET host=?, exit_id=?, login_url=?, probe_url=?,
			enabled=?, updated_at=datetime('now') WHERE id=?`,
			s.Host, s.ExitID, s.LoginURL, s.ProbeURL, enabled, id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		// An open login window still holds the old exit/URL; close
		// it so the next login-start applies the new config.
		stopBrowserLogin(id)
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
