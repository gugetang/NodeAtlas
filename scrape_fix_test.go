package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// allowPrivateFetch lets a test fetch from its httptest server
// (127.0.0.1). Production default stays false.
func allowPrivateFetch(t *testing.T) {
	t.Helper()
	old := allowPrivateFetchForTest
	allowPrivateFetchForTest = true
	t.Cleanup(func() { allowPrivateFetchForTest = old })
}

func forbidPrivateFetch(t *testing.T) {
	t.Helper()
	old := allowPrivateFetchForTest
	allowPrivateFetchForTest = false
	t.Cleanup(func() { allowPrivateFetchForTest = old })
}

const fixSpec = "2 vCPU, 4GB RAM, 80GB SSD, 1 IPv4"

func TestStockProductLevelSignals(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"Plan " + fixSpec + " $5/mo", "unknown"}, // no signal: not assumed in
		{"Plan " + fixSpec + " $5/mo In stock", "in"},
		{"Plan " + fixSpec + " $5/mo Buy Now", "in"},
		{"Plan " + fixSpec + " $5/mo 有货", "in"},
		{"Plan " + fixSpec + " $5/mo Out of stock", "out"},
		{"Plan " + fixSpec + " $5/mo Sold out Buy Now", "out"}, // out wins
		{"Plan " + fixSpec + " $5/mo 缺货", "out"},
	}
	for _, tc := range cases {
		p := parseProductText(tc.text, "Plan", nil, nil)
		if p == nil {
			t.Fatalf("parseProductText(%q) = nil", tc.text)
		}
		if p.Stock != tc.want {
			t.Errorf("stock(%q) = %q, want %q", tc.text, p.Stock, tc.want)
		}
	}
	// Block level: an arbitrary link is not a buy signal; a buy/order
	// link or enabled button is; a disabled button is not.
	block := func(inner string) *ScrapedProduct {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(
			`<div class="plan-card"><h3>Plan</h3><p>` + fixSpec + `</p><p>$5/mo</p>` + inner + `</div>`))
		if err != nil {
			t.Fatal(err)
		}
		return parseBlock(doc.Find(".plan-card").First(), "https://example.com/vps")
	}
	if p := block(`<a href="/details">Details</a>`); p == nil || p.Stock != "unknown" {
		t.Errorf("arbitrary link stock = %+v, want unknown", p)
	}
	if p := block(`<a href="/cart.php?a=add&pid=1">Order</a>`); p == nil || p.Stock != "in" {
		t.Errorf("order link stock = %+v, want in", p)
	}
	if p := block(`<button disabled>Buy Now</button>`); p == nil || p.Stock != "unknown" {
		t.Errorf("disabled button stock = %+v, want unknown", p)
	}
	if p := block(`<p>Out of stock</p><a href="/order">Order</a>`); p == nil || p.Stock != "out" {
		t.Errorf("out+order stock = %+v, want out", p)
	}
}

func TestPriceParsingFixes(t *testing.T) {
	parse := func(text string) *ScrapedProduct {
		return parseProductText("Plan "+fixSpec+" "+text, "Plan", nil, nil)
	}
	if p := parse("$0/mo"); p != nil {
		t.Errorf("$0/mo parsed as %+v, want nil (zero price rejected)", p)
	}
	if p := parse("$0.00/yr"); p != nil {
		t.Errorf("$0.00/yr parsed as %+v, want nil", p)
	}
	if p := parse("$0/mo then $5/mo"); p == nil || p.PriceMonth == nil || *p.PriceMonth != 5 {
		t.Errorf("$0 then $5: %+v, want price_month 5", p)
	}
	if p := parse("$1,299/mo"); p == nil || p.PriceMonth == nil || *p.PriceMonth != 1299 {
		t.Errorf("$1,299/mo: %+v, want 1299", p)
	}
	if p := parse("$1,299.99/mo"); p == nil || p.PriceMonth == nil || *p.PriceMonth != 1299.99 {
		t.Errorf("$1,299.99/mo: %+v, want 1299.99", p)
	}
	// Dot-grouped thousands must not truncate to 1.29.
	if p := parse("$1.299/mo"); p == nil || p.PriceMonth == nil || *p.PriceMonth != 1299 {
		t.Errorf("$1.299/mo: %+v, want 1299 (not 1.29)", p)
	}
	if p := parse("Monthly: $1.299"); p == nil || p.PriceMonth == nil || *p.PriceMonth != 1299 {
		t.Errorf("Monthly $1.299: %+v, want 1299 (not 1.29)", p)
	}
	// Malformed grouping is rejected, not read as 129.
	if p := parse("$1,29/mo"); p != nil {
		t.Errorf("$1,29/mo parsed as %+v, want nil", p)
	}
	if p := parse("$0.50/mo"); p == nil || p.PriceMonth == nil || *p.PriceMonth != 0.5 {
		t.Errorf("$0.50/mo: %+v, want 0.5", p)
	}
}

func TestCategoryLabelEmptySegments(t *testing.T) {
	cases := map[string]string{
		"/kvm--vps": "KVM VPS",
		"/-vps":     "VPS",
		"/vps-":     "VPS",
		"/--":       "",
		"/-":        "",
		"/a--b--":   "A B",
		"/":         "",
	}
	for path, want := range cases {
		if got := categoryLabel(path); got != want {
			t.Errorf("categoryLabel(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestFetchSSRFBlocked(t *testing.T) {
	forbidPrivateFetch(t)
	for _, u := range []string{
		"file:///etc/passwd",
		"ftp://example.com/x",
		"gopher://example.com/x",
		"http://127.0.0.1:9999/admin",
		"http://[::1]/admin",
		"http://10.0.0.1/admin",
		"http://172.16.0.1/admin",
		"http://192.168.1.1/admin",
		"http://169.254.169.254/latest/meta-data/",
		"http://0.0.0.0/admin",
		"http://[fe80::1]/admin",
		"http://[fd00::1]/admin",
		"https://user:pass@example.com/",
		"http:///no-host",
	} {
		if _, _, err := fetchHTML(u, 2*time.Second); err == nil {
			t.Errorf("fetchHTML(%q) succeeded, want SSRF rejection", u)
		}
	}
	// DNS name resolving to loopback is rejected in the dialer.
	if _, _, err := fetchHTML("http://localhost:9999/admin", 2*time.Second); err == nil ||
		!strings.Contains(err.Error(), "non-public") {
		t.Errorf("fetchHTML(localhost) err = %v, want non-public rejection", err)
	}
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		if isBlockedFetchIP(netip.MustParseAddr(ip)) {
			t.Errorf("isBlockedFetchIP(%s) = true, want public", ip)
		}
	}
	for _, ip := range []string{"100.64.0.1", "198.18.0.1", "224.0.0.1", "255.255.255.255", "::ffff:127.0.0.1"} {
		if !isBlockedFetchIP(netip.MustParseAddr(ip)) {
			t.Errorf("isBlockedFetchIP(%s) = false, want blocked", ip)
		}
	}
}

func TestFetchRedirectAndTruncation(t *testing.T) {
	allowPrivateFetch(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	mux.HandleFunc("/to-file", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Repeat("x", maxFetchBody+100))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if _, _, err := fetchHTML(srv.URL+"/loop", 5*time.Second); err == nil ||
		!strings.Contains(err.Error(), "too many redirects") {
		t.Errorf("redirect loop err = %v, want too many redirects", err)
	}
	if _, _, err := fetchHTML(srv.URL+"/to-file", 5*time.Second); err == nil ||
		!strings.Contains(err.Error(), "not allowed") {
		t.Errorf("redirect to file:// err = %v, want scheme rejection", err)
	}
	res, err := fetchHTMLFull(srv.URL+"/big", 5*time.Second)
	if err != nil {
		t.Fatalf("fetch big: %v", err)
	}
	if !res.truncated || len(res.body) != maxFetchBody {
		t.Errorf("big body truncated=%v len=%d, want true/%d", res.truncated, len(res.body), maxFetchBody)
	}
}

func TestProbeStock(t *testing.T) {
	allowPrivateFetch(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/buy-in", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Plan</h1><button>Add to cart</button></body></html>`)
	})
	mux.HandleFunc("/buy-out", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Plan</h1><p>Out of stock</p></body></html>`)
	})
	mux.HandleFunc("/buy-none", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Plan</h1><p>Details here.</p></body></html>`)
	})
	mux.HandleFunc("/listing", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>
			<div class="plan"><h3>A</h3><p>$5/mo</p><p>Out of stock</p><a href="/buy-out">Order</a></div>
			<div class="plan"><h3>B</h3><p>$6/mo</p><a href="/buy-none">Order now</a></div>
			</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cases := []struct {
		name, source, buy, want string
	}{
		{"buy page in, source out ignored", srv.URL + "/buy-out", srv.URL + "/buy-in", "in"},
		{"buy page out", srv.URL + "/listing", srv.URL + "/buy-out", "out"},
		// Buy page has no signal; listing block B (located by buy link)
		// has an order link, and block A's out-of-stock must not leak.
		{"listing block located", srv.URL + "/listing", srv.URL + "/buy-none", "in"},
		// No buy URL: page-level out-of-stock cannot be attributed.
		{"listing without buy url", srv.URL + "/listing", "", "unknown"},
		{"no urls", "", "", "unknown"},
		{"fetch failure", srv.URL + "/missing", srv.URL + "/also-missing", "unknown"},
		{"no signal anywhere", "", srv.URL + "/buy-none", "unknown"},
	}
	for _, tc := range cases {
		if got := probeStock(tc.source, tc.buy); got != tc.want {
			t.Errorf("%s: probeStock(%q,%q) = %q, want %q", tc.name, tc.source, tc.buy, got, tc.want)
		}
	}
}

// completenessServer serves a root page linking to /vps/ and
// /dedicated/, a sitemap listing both, and product pages.
func completenessServer(t *testing.T, dedicatedStatus int) *httptest.Server {
	t.Helper()
	productPage := func(name string) string {
		return `<html><body><div class="plan-card"><h3>` + name + `</h3><p>` + fixSpec +
			`</p><p>$5/mo</p><a href="/order">Order now</a></div></body></html>`
	}
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<html><body><a href="/vps/">VPS</a> <a href="/dedicated/">Dedicated</a></body></html>`)
		case "/sitemap.xml":
			fmt.Fprintf(w, `<?xml version="1.0"?><urlset><url><loc>%s/vps/</loc></url><url><loc>%s/dedicated/</loc></url></urlset>`, srv.URL, srv.URL)
		case "/vps/":
			fmt.Fprint(w, productPage("VPS Plan"))
		case "/dedicated/":
			if dedicatedStatus != 0 && dedicatedStatus != 200 {
				http.Error(w, "gone", dedicatedStatus)
				return
			}
			fmt.Fprint(w, productPage("Dedicated Plan"))
		default:
			http.NotFound(w, r)
		}
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestScrapeCompleteness(t *testing.T) {
	allowPrivateFetch(t)
	rules := rulesWithoutKind(defaultSeedRules(), ruleKindArchiveHist)
	boolPtr := func(b bool) *bool { return &b }

	srv := completenessServer(t, 200)
	res, err := scrapeProviderWithConfig(srv.URL+"/", nil, rules)
	if err != nil {
		t.Fatalf("full crawl: %v", err)
	}
	if !res.Full || res.IncompleteReason != "" {
		t.Errorf("root+sitemap+links crawl Full=%v reason=%q, want true/empty", res.Full, res.IncompleteReason)
	}

	res, err = scrapeProviderWithConfig(srv.URL+"/vps/", nil, rules)
	if err != nil {
		t.Fatalf("entry crawl: %v", err)
	}
	if res.Full || !strings.Contains(res.IncompleteReason, "entry_not_root") {
		t.Errorf("non-root entry Full=%v reason=%q, want entry_not_root", res.Full, res.IncompleteReason)
	}

	res, err = scrapeProviderWithConfig(srv.URL+"/", &scrapeConfig{UseSitemap: boolPtr(false)}, rules)
	if err != nil {
		t.Fatalf("no-sitemap crawl: %v", err)
	}
	if res.Full || !strings.Contains(res.IncompleteReason, "sitemap_disabled") {
		t.Errorf("sitemap off Full=%v reason=%q, want sitemap_disabled", res.Full, res.IncompleteReason)
	}

	res, err = scrapeProviderWithConfig(srv.URL+"/", &scrapeConfig{MaxPages: 1}, rules)
	if err != nil {
		t.Fatalf("max-pages crawl: %v", err)
	}
	if res.Full || !strings.Contains(res.IncompleteReason, "max_pages_truncated") {
		t.Errorf("maxPages Full=%v reason=%q, want max_pages_truncated", res.Full, res.IncompleteReason)
	}

	res, err = scrapeProviderWithConfig(srv.URL+"/", &scrapeConfig{MaxProducts: 1}, rules)
	if err != nil {
		t.Fatalf("max-products crawl: %v", err)
	}
	if res.Full || !strings.Contains(res.IncompleteReason, "max_products_truncated") {
		t.Errorf("maxProducts Full=%v reason=%q, want max_products_truncated", res.Full, res.IncompleteReason)
	}
	if len(res.Products) > 1 {
		t.Errorf("maxProducts=1 returned %d products", len(res.Products))
	}

	broken := completenessServer(t, 404)
	res, err = scrapeProviderWithConfig(broken.URL+"/", nil, rules)
	if err != nil {
		t.Fatalf("broken subpage crawl: %v", err)
	}
	if res.Full || !strings.Contains(res.IncompleteReason, "subpage_fetch_failed") {
		t.Errorf("subpage 404 Full=%v reason=%q, want subpage_fetch_failed", res.Full, res.IncompleteReason)
	}
}

func TestSitemapNestedSameHostOnly(t *testing.T) {
	allowPrivateFetch(t)
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/sitemap.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<?xml version="1.0"?><sitemapindex>
			<sitemap><loc>%s/nested.xml</loc></sitemap>
			<sitemap><loc>http://example.com/evil.xml</loc></sitemap>
			</sitemapindex>`, srv.URL)
	})
	mux.HandleFunc("/nested.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<?xml version="1.0"?><urlset><url><loc>%s/vps/</loc></url><url><loc>http://example.com/vps/</loc></url></urlset>`, srv.URL)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	urls, reason := fetchSitemapURLs(srv.URL + "/")
	if reason != "sitemap_cross_host_skipped" {
		t.Errorf("sitemap reason = %q, want sitemap_cross_host_skipped", reason)
	}
	if len(urls) != 1 || urls[0] != srv.URL+"/vps/" {
		t.Errorf("sitemap urls = %v, want only same-host /vps/", urls)
	}

	// Missing sitemap is an incompleteness reason, not silent success.
	missing := httptest.NewServer(http.NotFoundHandler())
	defer missing.Close()
	if _, reason := fetchSitemapURLs(missing.URL + "/"); reason != "sitemap_fetch_failed" {
		t.Errorf("missing sitemap reason = %q, want sitemap_fetch_failed", reason)
	}
}

func TestArchiveSnapshotsStockUnknownAndHostCheck(t *testing.T) {
	allowPrivateFetch(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/cdx/search/cdx", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[["timestamp","original","statuscode"],["20240101000000","https://example.com/vps/","200"]]`)
	})
	mux.HandleFunc("/web/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><div class="plan-card"><h3>Old Plan</h3><p>`+fixSpec+
			`</p><p>$5/mo In stock</p><a href="/order">Buy Now</a></div></body></html>`)
	})
	mux.HandleFunc("/wayback/available", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"archived_snapshots":{"closest":{"available":true,"url":"http://evil.example/web/20240101000000/https://example.com/","timestamp":"20240101000000"}}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	oldBase, oldAvail := archiveBase, archiveAvailabilityBase
	archiveBase, archiveAvailabilityBase = srv.URL, srv.URL
	defer func() { archiveBase, archiveAvailabilityBase = oldBase, oldAvail }()

	prods, status, _ := fetchArchiveSnapshots("https://example.com/vps/", "VPS",
		time.Now().Add(time.Minute), defaultSeedRules())
	if status != "ok" || len(prods) != 1 {
		t.Fatalf("fetchArchiveSnapshots = %v/%q, want 1 product ok", prods, status)
	}
	if prods[0].Stock != "unknown" || !prods[0].Delisted || prods[0].Source != "archive" {
		t.Errorf("archive product stock=%q delisted=%v source=%q, want unknown/true/archive",
			prods[0].Stock, prods[0].Delisted, prods[0].Source)
	}

	// Availability API pointing at a non-archive host is refused.
	if _, _, _, err := fetchArchiveLatest("https://example.com/", time.Now().Add(time.Minute)); err == nil ||
		!strings.Contains(err.Error(), "not allowed") {
		t.Errorf("fetchArchiveLatest evil host err = %v, want host rejection", err)
	}
	if err := validateArchiveURL("https://web.archive.org/web/2024/https://example.com/"); err != nil {
		// Bases are overridden to the test server, so the production
		// host is not in the allowed set here; either outcome is
		// acceptable as long as evil hosts are rejected above.
		t.Logf("validateArchiveURL with test bases: %v", err)
	}
}

func TestSeedRulesDeletedStayDeleted(t *testing.T) {
	openTestDB(t)
	rules, err := listScrapeRules()
	if err != nil || len(rules) != 13 {
		t.Fatalf("seeded rules = %d, err %v; want 13", len(rules), err)
	}
	if _, err := db.Exec(`DELETE FROM scrape_rules WHERE id = ?`, rules[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := seedScrapeRules(); err != nil {
		t.Fatal(err)
	}
	rules, _ = listScrapeRules()
	if len(rules) != 12 {
		t.Errorf("after delete+reseed rules = %d, want 12 (no resurrection)", len(rules))
	}
	if _, err := db.Exec(`DELETE FROM scrape_rules`); err != nil {
		t.Fatal(err)
	}
	if err := seedScrapeRules(); err != nil {
		t.Fatal(err)
	}
	rules, _ = listScrapeRules()
	if len(rules) != 0 {
		t.Errorf("after delete-all+reseed rules = %d, want 0", len(rules))
	}
}

func TestSeedConfigsDeletedStayDeleted(t *testing.T) {
	openTestDB(t)
	res, err := db.Exec(`INSERT INTO providers(name, slug, website) VALUES ('SoutarMC','soutarmc','https://soutarmc.com/')`)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := res.LastInsertId()
	seedScrapeConfigs()
	if _, ok := getScrapeConfig(pid); !ok {
		t.Fatal("seed config not written on first seed")
	}
	if err := putScrapeConfig(pid, nil); err != nil {
		t.Fatal(err)
	}
	seedScrapeConfigs()
	if _, ok := getScrapeConfig(pid); ok {
		t.Errorf("deleted seed config resurrected on reseed")
	}
}
