package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Loose order/cart/configure words must not guess 有货.
func TestClassifyBrowserDOMNoLooseFallback(t *testing.T) {
	for _, dom := range []string{
		`<html><body><nav>Order</nav><a href="cart.php">Cart</a><p>Configure your plan</p></body></html>`,
		`<html><body><h1>Store</h1><footer>order configure cart.php</footer></body></html>`,
	} {
		if stock, status, _ := classifyBrowserDOM(dom); stock != "" || status != "fail" {
			t.Fatalf("loose fallback guessed: %q %q for %s", stock, status, dom)
		}
	}
}

// Generic probe: no sold-out words alone is unknown; a real buy
// control is in; in-stock words are in.
func TestProbeStockNoGuessIn(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/plain", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Alpha VPS</h1><p>2 vCPU $10/mo</p><nav>Order</nav></body></html>`)
	})
	mux.HandleFunc("/buyable", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Alpha VPS</h1><button>Order Now</button></body></html>`)
	})
	mux.HandleFunc("/words", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Alpha VPS</h1><p>In stock</p></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	if got := probeStock("Alpha VPS", "", srv.URL+"/plain"); got != "" {
		t.Errorf("plain buy page = %q, want unknown", got)
	}
	if got := probeStock("Alpha VPS", "", srv.URL+"/buyable"); got != "in" {
		t.Errorf("buyable = %q, want in", got)
	}
	if got := probeStock("Alpha VPS", "", srv.URL+"/words"); got != "in" {
		t.Errorf("in-stock words = %q, want in", got)
	}
}

// Master switch off: no exit attempts. Multiple enabled exits: all
// tried in order before direct.
func TestEgressAttemptsMasterSwitchAndRotation(t *testing.T) {
	openTestDB(t)
	for i := 1; i <= 2; i++ {
		if _, err := db.Exec(`INSERT INTO exit_proxies(name, url, enabled, sort_order) VALUES (?, ?, 1, ?)`,
			fmt.Sprintf("exit-%d", i), fmt.Sprintf("http://127.0.0.1:%d", 18080+i), i); err != nil {
			t.Fatal(err)
		}
	}
	setSetting("exit_enabled", "1")
	attempts := egressAttempts(false)
	if len(attempts) != 3 || attempts[0].proxyID == 0 || attempts[1].proxyID == 0 || attempts[2].name != "direct" {
		t.Fatalf("rotation attempts = %+v, want 2 exits + direct", attempts)
	}
	setSetting("exit_enabled", "0")
	attempts = egressAttempts(false)
	if len(attempts) != 1 || attempts[0].name != "direct" {
		t.Fatalf("master off attempts = %+v, want direct only", attempts)
	}
}

// Enabling an exit must not disable the others.
func TestAdminExitEnableKeepsOthers(t *testing.T) {
	openTestDB(t)
	token := makeAdminToken(t)
	for _, name := range []string{"a", "b"} {
		rec := callAdmin(t, handleAdminExitCreate, http.MethodPost, "/api/admin/exits", token,
			fmt.Sprintf(`{"name":%q,"url":"socks5://127.0.0.1:1080","enabled":true}`, name))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if n := len(listExitProxies(true)); n != 2 {
		t.Fatalf("enabled exits = %d, want 2", n)
	}
}

// Session with no/disabled exit auto-binds first enabled; all exits
// disabled or master off is an explicit error, never silent direct.
func TestResolveBrowserSessionExit(t *testing.T) {
	openTestDB(t)
	if _, err := db.Exec(`INSERT INTO exit_proxies(name, url, enabled, sort_order) VALUES ('hk','socks5://127.0.0.1:1080',1,1)`); err != nil {
		t.Fatal(err)
	}
	setSetting("exit_enabled", "1")
	s := &browserSession{Host: "dmit.io"}
	if err := resolveBrowserSessionExit(s); err != nil || s.ExitID != 1 {
		t.Fatalf("auto-bind: exit=%d err=%v", s.ExitID, err)
	}
	if _, err := db.Exec(`UPDATE exit_proxies SET enabled=0`); err != nil {
		t.Fatal(err)
	}
	s2 := &browserSession{Host: "dmit.io"}
	if err := resolveBrowserSessionExit(s2); err == nil || !strings.Contains(err.Error(), "全部被禁用") {
		t.Fatalf("all disabled should error, got %v", err)
	}
	if _, err := db.Exec(`UPDATE exit_proxies SET enabled=1`); err != nil {
		t.Fatal(err)
	}
	setSetting("exit_enabled", "0")
	if err := resolveBrowserSessionExit(s2); err == nil || !strings.Contains(err.Error(), "总开关") {
		t.Fatalf("master off should error, got %v", err)
	}
}

// Known stock stays, probe_status exposes need_verify alongside.
func TestProbeStatusAlongsideKnownStock(t *testing.T) {
	openTestDB(t)
	res, _ := db.Exec(`INSERT INTO providers(name, slug) VALUES ('DMIT','dmit2')`)
	pid, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO browser_sessions(host, login_url, probe_url, enabled, last_status)
		VALUES ('dmit.io','https://www.dmit.io/','https://www.dmit.io/',1,'need_verify')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(provider_id,name,slug,stock,buy_url) VALUES (?,?,?,?,?)`,
		pid, "WEE", "wee", "out", "https://www.dmit.io/cart.php?a=add&pid=188"); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p WHERE p.slug='wee'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("no row")
	}
	p, err := scanProductRow(rows)
	if err != nil {
		t.Fatal(err)
	}
	if p.stockVal() != "out" || p.ProbeStatus == nil || *p.ProbeStatus != "need_verify" {
		t.Fatalf("stock=%q probe_status=%v, want out + need_verify", p.stockVal(), p.ProbeStatus)
	}
}

// Clearing backoff makes a product due immediately.
func TestClearProbeBackoff(t *testing.T) {
	openTestDB(t)
	res, _ := db.Exec(`INSERT INTO providers(name, slug) VALUES ('X','x1')`)
	pid, _ := res.LastInsertId()
	res, _ = db.Exec(`INSERT INTO products(provider_id,name,slug,stock) VALUES (?,?,?,'out')`, pid, "P", "p1")
	prodID, _ := res.LastInsertId()
	recordProbe(prodID, "", nil, time.Second)
	if probeDue(prodID) {
		t.Fatal("failed probe should back off")
	}
	clearProbeBackoff(prodID)
	if !probeDue(prodID) {
		t.Fatal("cleared backoff should be due")
	}
}

// One verdict order, every merchant/lane: challenge -> definitive
// out -> real buyable -> weak out -> password wall -> unknown.
func TestClassifyStockPageOrderAllShapes(t *testing.T) {
	cases := []struct {
		name, html, wantStock, wantStatus string
		confRedirect                      bool
	}{
		{"challenge beats out+buy", `<title>Just a moment...</title>Out of Stock<button>Order Now</button>`, "", "need_verify", false},
		{"strong out beats config form", `<h1>Configure Product</h1>Out of Stock<form action="cart.php?a=confproduct"><select name="configoption[1]"></select></form>`, "out", "ok", false},
		{"strong out beats conf redirect", `<h1>Configure Product</h1>Out of Stock`, "out", "ok", true},
		{"config form in", `<h1>Configure Product</h1><form action="cart.php?a=confproduct"><select name="configoption[1]"><option>Los Angeles</option></select></form><h2>Order Summary</h2>`, "in", "ok", false},
		{"conf redirect in", `<h1>Cart</h1>`, "in", "ok", true},
		{"buy control in", `<h1>Plan</h1><button>立即购买</button>`, "in", "ok", false},
		{"buyable beats weak unavailable", `<h1>Plan</h1><p>Some locations unavailable</p><button>Order Now</button>`, "in", "ok", false},
		{"weak out alone", `<h1>Plan</h1><p>Currently unavailable in your region</p>`, "out", "ok", false},
		{"notify me out", `<h1>Plan</h1><button>Notify me</button>`, "out", "ok", false},
		{"password wall", `<title>Client Area</title><form><input type="password"></form>`, "", "need_login", false},
		{"header password modal unknown", `<title>Store</title><h1>Plans</h1><form><input type="password"></form>`, "", "fail", false},
		{"plain page unknown", `<h1>Plan</h1><p>2 vCPU $10/mo</p><nav>Order</nav>`, "", "fail", false},
		{"script out words ignored", `<script>var x="Out of Stock"</script><h1>Plan</h1><button>Order Now</button>`, "in", "ok", false},
		{"disabled buy not buyable", `<h1>Plan</h1><button disabled>Order Now</button>`, "out", "ok", false},
	}
	for _, tc := range cases {
		stock, status, _ := classifyStockPage(tc.html, tc.confRedirect)
		if stock != tc.wantStock || status != tc.wantStatus {
			t.Errorf("%s: %q/%q, want %q/%q", tc.name, stock, status, tc.wantStock, tc.wantStatus)
		}
	}
	// Browser lane: bare password field after all other checks.
	if stock, status, _ := classifyBrowserDOM(`<form><input type="password"></form>`); stock != "" || status != "need_login" {
		t.Errorf("browser password: %q/%q", stock, status)
	}
	if stock, status, _ := classifyBrowserDOM(`<h1>Plan</h1><nav>order cart.php configure</nav>`); stock != "" || status != "fail" {
		t.Errorf("browser loose words: %q/%q", stock, status)
	}
}

func TestProbeBackoffWithinFastLane(t *testing.T) {
	for streak := 1; streak <= 60; streak++ {
		if d := probeBackoffDelay(streak); d <= 0 || d >= 30*time.Second {
			t.Fatalf("streak %d delay %s must stay under the 30s fast lane", streak, d)
		}
	}
}

// Passed pages carry the Cloudflare precursor script; only the
// interstitial itself is a challenge. DMIT homepage with valid
// cf_clearance was marked need_verify forever by the bare
// "challenge-platform" match.
func TestCloudflareChallengePrecursorNotChallenge(t *testing.T) {
	passed := `<html><head><title>DMIT</title><script src="https://www.dmit.io/cdn-cgi/challenge-platform/scripts/precursor/main.js?ray=x"></script></head><body>Powerful Cloud Instance</body></html>`
	if cloudflareChallengeRe.MatchString(passed) {
		t.Fatal("precursor script on passed page matched as challenge")
	}
	if cloudflareBodyRe.MatchString(passed) {
		t.Fatal("precursor script matched as blocked body")
	}
	interstitial := `<html><head><title>请稍候…</title><script src="/cdn-cgi/challenge-platform/h/g/orchestrate/chl_page/v1?ray=x"></script></head><body>正在进行安全验证</body></html>`
	if !cloudflareChallengeRe.MatchString(interstitial) {
		t.Fatal("real interstitial not matched as challenge")
	}
}

// Verification window must open a product/cart URL on the domain,
// not the marketing homepage that clears while WHMCS paths still
// challenge.
func TestSessionVerificationURLPrefersProduct(t *testing.T) {
	openTestDB(t)
	if _, err := db.Exec(`INSERT INTO providers(name, slug) VALUES ('DMIT','dmit')`); err != nil {
		t.Fatal(err)
	}
	var pid int64
	if err := db.QueryRow(`SELECT id FROM providers WHERE slug='dmit'`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, buy_url)
		VALUES (?, 'Plan', 'plan', 'https://www.dmit.io/cart.php?a=add&pid=186')`, pid); err != nil {
		t.Fatal(err)
	}
	s := &browserSession{Host: "dmit.io", LoginURL: "https://www.dmit.io/", ProbeURL: "https://www.dmit.io/"}
	if got := sessionVerificationURL(s); got != "https://www.dmit.io/cart.php?a=add&pid=186" {
		t.Fatalf("verification URL = %q, want product cart URL", got)
	}
	other := &browserSession{Host: "example.com", ProbeURL: "https://example.com/cart"}
	if got := sessionVerificationURL(other); got != "https://example.com/cart" {
		t.Fatalf("no-product verification URL = %q, want probe URL", got)
	}
}
