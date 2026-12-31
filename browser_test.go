package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClassifyBrowserDOM(t *testing.T) {
	if stock, status, _ := classifyBrowserDOM(`<html>Just a moment...</html>`); stock != "" || status != "need_verify" {
		t.Fatalf("challenge: %q %q", stock, status)
	}
	if stock, status, _ := classifyBrowserDOM(`<form><input type="password"></form>`); stock != "" || status != "need_login" {
		t.Fatalf("login: %q %q", stock, status)
	}
	if stock, status, _ := classifyBrowserDOM(`<h1>Configure Product</h1><form action="cart.php?a=confproduct"><select name="configoption[1]"><option>Los Angeles</option></select><button>Continue</button></form><h2>Order Summary</h2>`); stock != "in" || status != "ok" {
		t.Fatalf("in: %q %q", stock, status)
	}
	if stock, status, _ := classifyBrowserDOM(`<h1>Out of Stock</h1>`); stock != "out" || status != "ok" {
		t.Fatalf("out: %q %q", stock, status)
	}
	// Regression (DMIT pid188): sold-out plan still renders the full
	// config page — Out of Stock must win over confproduct markers.
	if stock, status, _ := classifyBrowserDOM(`<h1>Configure Product</h1><div class="alert">Out of Stock</div><form action="cart.php?a=confproduct"><select name="configoption[1]"><option>Los Angeles</option></select></form><h2>Order Summary</h2>`); stock != "out" || status != "ok" {
		t.Fatalf("config+out: %q %q, want out ok", stock, status)
	}
	// A stray confproduct link is not in-stock evidence.
	if stock, status, _ := classifyBrowserDOM(`<nav><a href="cart.php?a=confproduct">Cart</a></nav><h1>Store</h1>`); stock != "" || status != "fail" {
		t.Fatalf("link only: %q %q, want undetermined", stock, status)
	}
	// i18n/script strings must not flip an orderable config page.
	if stock, status, _ := classifyBrowserDOM(`<script>var lang={out:"Out of Stock"}</script><h1>Configure Product</h1><form action="cart.php?a=confproduct"><button>Continue</button></form>`); stock != "in" || status != "ok" {
		t.Fatalf("script out words: %q %q, want in ok", stock, status)
	}
}

func TestChromiumArgsSharedBrowserIdentity(t *testing.T) {
	headed := strings.Join(chromiumArgs("/bin/true", "/tmp/profile", 0, true), " ")
	probe := strings.Join(chromiumArgs("/bin/true", "/tmp/profile", 0, false), " ")
	for _, want := range []string{
		"--user-data-dir=/tmp/profile",
		"--window-size=1440,900",
		"--lang=zh-CN",
		"--accept-lang=zh-CN,zh;q=0.9,en;q=0.8",
		"--user-agent=Mozilla/5.0 (X11; Linux x86_64)",
		"Chrome/",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
	} {
		if !strings.Contains(headed, want) || !strings.Contains(probe, want) {
			t.Fatalf("both modes must contain %q\nheaded: %s\nprobe: %s", want, headed, probe)
		}
	}
	if strings.Contains(headed, "HeadlessChrome") || strings.Contains(probe, "HeadlessChrome") {
		t.Fatalf("UA must not differ between login and probe: %s / %s", headed, probe)
	}
	if !strings.Contains(headed, "--test-type") || !strings.Contains(headed, "--start-maximized") {
		t.Fatalf("headed login window should hide the no-sandbox infobar and maximize: %s", headed)
	}
	if strings.Contains(probe, "--test-type") {
		t.Fatalf("probe should not carry headed-only flags: %s", probe)
	}
	if strings.Contains(headed, "--proxy-server") {
		t.Fatalf("no exit configured, no proxy arg expected: %s", headed)
	}
	env := strings.Join(browserEnv(t.TempDir()), " ")
	if !strings.Contains(env, "TZ=Asia/Hong_Kong") || !strings.Contains(env, "LANG=zh_CN.UTF-8") {
		t.Fatalf("browser env should match exit locale/timezone: %s", env)
	}
}

func TestClearStaleSingleton(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie", "Preferences"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	clearStaleSingleton(dir)
	for _, name := range []string{"SingletonLock", "SingletonSocket", "SingletonCookie"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s should be removed", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "Preferences")); err != nil {
		t.Fatalf("profile files must survive: %v", err)
	}
}

// Unknown stock on a host whose browser session needs login must
// surface as need_login (public 需登录), never plain unknown; a known
// out verdict must not be overwritten by the session state.
func TestNeedLoginDerivedStock(t *testing.T) {
	openTestDB(t)
	res, err := db.Exec(`INSERT INTO providers(name, slug) VALUES ('DMIT', 'dmit-test')`)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO browser_sessions(host, login_url, probe_url, enabled, last_status)
		VALUES ('dmit.io', 'https://www.dmit.io/cart.php?a=add&pid=186', 'https://www.dmit.io/cart.php?a=add&pid=186', 1, 'need_verify')`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ slug, stock, buy, want string }{
		{"dmit-unknown", "unknown", "https://www.dmit.io/cart.php?a=add&pid=186", "need_verify"},
		{"dmit-out", "out", "https://www.dmit.io/cart.php?a=add&pid=188", "out"},
		{"other-unknown", "unknown", "https://example.com/cart.php?a=add&pid=1", "unknown"},
	} {
		if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, stock, buy_url) VALUES (?, ?, ?, ?, ?)`,
			pid, tc.slug, tc.slug, tc.stock, tc.buy); err != nil {
			t.Fatal(err)
		}
		rows, err := db.Query(`SELECT `+productCols+` FROM products p WHERE p.slug = ?`, tc.slug)
		if err != nil {
			t.Fatal(err)
		}
		if !rows.Next() {
			rows.Close()
			t.Fatalf("%s: no row", tc.slug)
		}
		p, err := scanProductRow(rows)
		rows.Close()
		if err != nil {
			t.Fatal(err)
		}
		if p.stockVal() != tc.want {
			t.Errorf("%s stock = %q, want %q", tc.slug, p.stockVal(), tc.want)
		}
	}
}

// A Cloudflare-blocked domain gets exactly one auto-created session,
// shared by www/bare/subdomain URLs; a disabled session is respected.
func TestEnsureBrowserSessionSameDomain(t *testing.T) {
	openTestDB(t)
	s1 := ensureBrowserSessionForURL("https://www.dmit.io/cart.php?a=add&pid=186")
	if s1 == nil || s1.Host != "dmit.io" || s1.LastStatus != "need_verify" {
		t.Fatalf("auto-create: %+v", s1)
	}
	for _, u := range []string{
		"https://dmit.io/cart.php?a=add&pid=188",
		"https://my.dmit.io/clientarea.php",
		"https://www.dmit.io/",
	} {
		if s := ensureBrowserSessionForURL(u); s == nil || s.ID != s1.ID {
			t.Fatalf("%s should reuse session %d, got %+v", u, s1.ID, s)
		}
	}
	if n := len(listBrowserSessions()); n != 1 {
		t.Fatalf("sessions = %d, want 1", n)
	}
	if _, err := db.Exec(`UPDATE browser_sessions SET enabled=0 WHERE id=?`, s1.ID); err != nil {
		t.Fatal(err)
	}
	if s := ensureBrowserSessionForURL("https://www.dmit.io/cart.php?a=add&pid=186"); s != nil {
		t.Fatalf("disabled session must be respected, got %+v", s)
	}
	if n := len(listBrowserSessions()); n != 1 {
		t.Fatalf("disabled domain must not spawn a duplicate, sessions = %d", n)
	}
}

// Pre-integration www/bare duplicate rows merge into one domain row.
func TestDedupeBrowserSessions(t *testing.T) {
	openTestDB(t)
	// Drop the unique index openDB created so duplicates can be seeded.
	if _, err := db.Exec(`DROP INDEX IF EXISTS idx_browser_sessions_host`); err != nil {
		t.Fatal(err)
	}
	for _, row := range [][2]string{
		{"www.example.com", "need_verify"},
		{"example.com", "ok"},
		{"my.example.com", ""},
	} {
		if _, err := db.Exec(`INSERT INTO browser_sessions(host, login_url, probe_url, enabled, last_status)
			VALUES (?, 'https://example.com/', 'https://example.com/', 1, ?)`, row[0], row[1]); err != nil {
			t.Fatal(err)
		}
	}
	if err := dedupeBrowserSessions(); err != nil {
		t.Fatal(err)
	}
	items := listBrowserSessions()
	if len(items) != 1 || items[0].Host != "example.com" || items[0].LastStatus != "ok" {
		t.Fatalf("merged sessions: %+v", items)
	}
}

func TestBrowserDOMNeedsLogin(t *testing.T) {
	// Homepage with a header login modal: verified session is fine.
	if browserDOMNeedsLogin(`<title>DMIT</title><h1>Plans</h1><form><input type="password"></form>`, "https://www.dmit.io/") {
		t.Fatal("login modal must not count as account wall")
	}
	if !browserDOMNeedsLogin(`<title>Client Area - DMIT</title><form><input type="password"></form>`, "https://www.dmit.io/clientarea.php") {
		t.Fatal("client area password page is an account wall")
	}
	if browserDOMNeedsLogin(`<h1>Out of Stock</h1><input type="password">`, "https://www.dmit.io/cart.php?a=add&pid=186") {
		t.Fatal("stock verdict wins over stray password field")
	}
}

func TestNormalizeBrowserHost(t *testing.T) {
	for in, want := range map[string]string{
		"www.dmit.io": "dmit.io", "dmit.io": "dmit.io",
		"my.racknerd.com": "racknerd.com", "billing.example.com": "example.com",
		"example.co.uk": "example.co.uk",
	} {
		if got := normalizeBrowserHost(in); got != want {
			t.Errorf("normalizeBrowserHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBrowserProxyFailureNeverDirect(t *testing.T) {
	openTestDB(t)
	if _, err := chromiumArgsE("/bin/true", "/tmp/profile", 42, false, "", ""); err == nil {
		t.Fatal("configured exit without resolved proxy must fail, not go direct")
	}
	if _, _, err := resolveBrowserProxy(4242); err == nil {
		t.Fatal("missing exit must fail, not go direct")
	}
	for _, e := range browserEnv(t.TempDir()) {
		if strings.HasPrefix(e, "ADMIN_") || strings.Contains(e, "SECRET") || strings.Contains(e, "TOKEN") {
			t.Fatalf("browser env leaks container vars: %s", e)
		}
	}
}

func TestBrowserDOMCacheCaps(t *testing.T) {
	browserDOMCacheMu.Lock()
	browserDOMCache = map[string]browserDOMCacheEntry{}
	browserDOMBytes = 0
	browserDOMCacheMu.Unlock()
	big := strings.Repeat("x", browserDOMCacheMaxEntry+1)
	putBrowserDOMCache("1|big", big, "ok")
	if _, ok := getBrowserDOMCache("1|big"); ok {
		t.Fatal("oversized DOM must not be cached")
	}
	for i := 0; i < browserDOMCacheMaxEntries+10; i++ {
		putBrowserDOMCache("1|"+strings.Repeat("a", i+1), "dom", "ok")
	}
	browserDOMCacheMu.Lock()
	n := len(browserDOMCache)
	browserDOMCacheMu.Unlock()
	if n > browserDOMCacheMaxEntries {
		t.Fatalf("cache entries = %d, cap %d", n, browserDOMCacheMaxEntries)
	}
}
