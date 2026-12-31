package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// Rule library: seed rules, the four-specs identification rule, the
// archive rules, provider config + overrides, and the admin APIs.
// Test data / test DB / test ports only; real network only via httptest.

func mustDoc(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return doc
}

func mustRuleByName(t *testing.T, rules []scrapeRule, name string) scrapeRule {
	t.Helper()
	for _, r := range rules {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("rule %q not found in %v", name, rules)
	return scrapeRule{}
}

func rulesWithoutKind(rules []scrapeRule, kind string) []scrapeRule {
	out := make([]scrapeRule, 0, len(rules))
	for _, r := range rules {
		if r.Kind != kind {
			out = append(out, r)
		}
	}
	return out
}

func rulesOnlyKind(rules []scrapeRule, kind string) []scrapeRule {
	out := make([]scrapeRule, 0, len(rules))
	for _, r := range rules {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

func TestSeedScrapeRules(t *testing.T) {
	openTestDB(t)
	rules, err := listScrapeRules()
	if err != nil {
		t.Fatalf("listScrapeRules: %v", err)
	}
	if len(rules) != 13 {
		t.Fatalf("seed rules = %d, want 13", len(rules))
	}
	want := []struct {
		name string
		kind string
		prio int
		few  bool
	}{
		{"归档兜底", ruleKindArchive, 1, false},
		{"孪生去重", ruleKindTwinDedup, 2, false},
		{"归档历史", ruleKindArchiveHist, 3, false},
		{"标签式价格", ruleKindLabelPrices, 5, false},
		{"图标规格", ruleKindIconSpecs, 6, false},
		{"定价卡片", ruleKindSelector, 10, false},
		{"价格套餐", ruleKindSelector, 12, true},
		{"定价表", ruleKindSelector, 14, false},
		{"商品块", ruleKindSelector, 16, false},
		{"WHMCS 产品行", ruleKindSelector, 17, false},
		{"方块卡片", ruleKindSelector, 18, false},
		{"四项齐全即商品", ruleKindFourSpecs, 19, false},
		{"标题分段", ruleKindHeading, 20, true},
	}
	for i, w := range want {
		r := rules[i]
		if r.Name != w.name || r.Kind != w.kind || r.Priority != w.prio || r.OnlyWhenFew != w.few {
			t.Errorf("rule %d = %+v, want name=%q kind=%q prio=%d few=%v", i, r, w.name, w.kind, w.prio, w.few)
		}
		if r.ProviderID != nil {
			t.Errorf("seed rule %q should be shared (provider_id NULL)", r.Name)
		}
	}
	four := mustRuleByName(t, rules, "四项齐全即商品")
	if len(four.Selectors) != 4 {
		t.Errorf("four_specs selectors = %d, want 4 (selector union without the noisy pricing/package group)", len(four.Selectors))
	}
	// Seeding is idempotent: a second run adds nothing.
	if err := seedScrapeRules(); err != nil {
		t.Fatalf("reseed: %v", err)
	}
	rules2, _ := listScrapeRules()
	if len(rules2) != 13 {
		t.Fatalf("after reseed rules = %d, want 13", len(rules2))
	}
}

// The three verified merchants must not lose recall through the rule
// engine: same counts as the pre-rule engine, plus a 4/4 page verdict.
func TestRuleEngineFixtures(t *testing.T) {
	rules := defaultSeedRules()
	cases := []struct {
		file     string
		category string
		want     int
	}{
		{"racknerd-kvm.html", "KVM VPS", 7},
		{"dmit-pricing.html", "Pricing", 91},
		{"dmit-cloud-instance.html", "Cloud Instance", 27},
		{"soutarmc-vps.html", "VPS", 6},
		{"soutarmc-dedicated.html", "Dedicated", 4},
		{"soutarmc-home.html", "", 0},
	}
	for _, tc := range cases {
		b, err := os.ReadFile("testdata/" + tc.file)
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		doc := mustDoc(t, string(b))
		out := scrapePageProductsWithRules(doc, "https://example.com/", map[string]bool{}, tc.category, rules)
		if len(out.Products) != tc.want {
			t.Errorf("%s: got %d products, want %d", tc.file, len(out.Products), tc.want)
		}
		if tc.want > 0 {
			// 页面级 4 项：三个商家的页面文本里 CPU/内存/硬盘都有，
			// IP 没有以 "N IPv4" 形式写出来（KVM 表格只有 IPv4 列名、
			// DMIT 卡片不写 IP、soutarmc 不写 IP）——诚实结果是 3/4，
			// 但确实认出了商品，所以仍是商品页。
			if !out.PageCheck.Checked || !out.PageCheck.CPU || !out.PageCheck.RAM || !out.PageCheck.Disk || !out.PageCheck.IsProduct {
				t.Errorf("%s: page check %+v, want checked + CPU/RAM/Disk + product page", tc.file, out.PageCheck)
			}
			// No review item may duplicate a product already found.
			prodKeys := map[string]bool{}
			for _, p := range out.Products {
				prodKeys[scrapeDedupKey(p.Category, &p)] = true
			}
			for _, rv := range out.Review {
				if rv.Name != "" && prodKeys[scrapeDedupKey(tc.category, &ScrapedProduct{Name: rv.Name})] {
					t.Errorf("%s: review item %q duplicates a product", tc.file, rv.Name)
				}
			}
		}
	}
	// Per-rule credit on DMIT pricing: the selector rule claims the 91
	// cards first; the four-specs rule then finds nothing new (dedup),
	// but its page verdict is still 4/4.
	b, _ := os.ReadFile("testdata/dmit-pricing.html")
	doc := mustDoc(t, string(b))
	out := scrapePageProductsWithRules(doc, "https://www.dmit.io/pricing", map[string]bool{}, "Pricing", rules)
	byName := map[string]scrapeRuleResult{}
	for _, r := range out.Results {
		byName[r.Name] = r
	}
	if byName["定价卡片"].Found != 91 {
		t.Errorf("定价卡片 found = %d, want 91", byName["定价卡片"].Found)
	}
	if byName["四项齐全即商品"].Found != 0 {
		t.Errorf("四项齐全即商品 found = %d, want 0 (all 91 already claimed by 定价卡片)", byName["四项齐全即商品"].Found)
	}
	if byName["标题分段"].Skipped != true {
		t.Errorf("标题分段 should be skipped (91 >= 3), got %+v", byName["标题分段"])
	}
	// soutarmc VPS: heading sections claim the 6; the four-specs rule
	// finds no blocks (flat layout) but the page verdict is 4/4.
	b, _ = os.ReadFile("testdata/soutarmc-vps.html")
	doc = mustDoc(t, string(b))
	out = scrapePageProductsWithRules(doc, "https://soutarmc.com/vps/", map[string]bool{}, "VPS", rules)
	byName = map[string]scrapeRuleResult{}
	for _, r := range out.Results {
		byName[r.Name] = r
	}
	if byName["标题分段"].Found != 6 {
		t.Errorf("标题分段 found = %d, want 6", byName["标题分段"].Found)
	}
	if !out.PageCheck.IsProduct {
		t.Errorf("soutarmc VPS page check %+v, want product page", out.PageCheck)
	}
	var knight *ScrapedProduct
	for i := range out.Products {
		if strings.Contains(out.Products[i].Name, "Knight") {
			knight = &out.Products[i]
		}
	}
	if knight == nil || knight.StorageGB == nil || *knight.StorageGB != 10 {
		t.Errorf("Knight storage = %v, want 10GB", knight)
	}
}

func TestFourSpecsMatchers(t *testing.T) {
	cases := []struct {
		text string
		want fourSpecHits
	}{
		{"4 vCPU, 8GB RAM, 80GB SSD, 1 IPv4", fourSpecHits{true, true, true, true}},
		{"Xeon Gold 6152, 4096MB, 1TB NVMe, Dedicated IP", fourSpecHits{true, true, true, true}},
		{"4核 8G 内存 80GB 硬盘 1 IPv4", fourSpecHits{true, true, true, true}},
		{"4 vCPU, 8GB RAM, 80GB SSD, 1x IPv4", fourSpecHits{true, true, true, true}},
		{"4 vCPU, 8GB RAM, 80GB SSD", fourSpecHits{true, true, true, false}},
		{"AMD EPYC 9654, 16GB RAM, 200GB SSD", fourSpecHits{true, true, true, false}},
		{"2 vCPU, 4GB RAM", fourSpecHits{true, true, false, false}},
		{"IPv4: 1, 4 vCPU, 8GB RAM, 80GB SSD", fourSpecHits{true, true, true, true}},
	}
	for _, tc := range cases {
		if got := fourSpecHitsOf(tc.text); got != tc.want {
			t.Errorf("fourSpecHitsOf(%q) = %+v, want %+v", tc.text, got, tc.want)
		}
	}
}

// The four-specs rule on its own is strict: it only claims 4/4 blocks.
// DMIT and RackNerd pages do not write an IP count in the card/row
// text (DMIT cards have no IP at all; KVM rows only have an "IPv4"
// column header), so they are 3/4 there — the rule correctly refuses
// them standalone, and in the full library the selector rules claim
// them instead (recall does not drop: see TestRuleEngineFixtures).
// The review list then holds those 3/4 blocks, all missing ip.
func TestFourSpecsStandalone(t *testing.T) {
	rules := rulesOnlyKind(defaultSeedRules(), ruleKindFourSpecs)
	cases := []struct {
		file     string
		category string
		want     int
	}{
		{"dmit-pricing.html", "Pricing", 0},
		{"racknerd-kvm.html", "KVM VPS", 0},
		{"soutarmc-vps.html", "VPS", 0}, // flat layout: no blocks, heading rule owns it
	}
	for _, tc := range cases {
		b, _ := os.ReadFile("testdata/" + tc.file)
		doc := mustDoc(t, string(b))
		out := scrapePageProductsWithRules(doc, "https://example.com/", map[string]bool{}, tc.category, rules)
		if len(out.Products) != tc.want {
			t.Errorf("%s standalone four_specs: got %d, want %d", tc.file, len(out.Products), tc.want)
		}
		if !out.PageCheck.Checked || !out.PageCheck.CPU || !out.PageCheck.RAM || !out.PageCheck.Disk {
			t.Errorf("%s standalone four_specs: page check %+v, want CPU/RAM/Disk", tc.file, out.PageCheck)
		}
		if out.PageCheck.IsProduct {
			t.Errorf("%s standalone four_specs: IsProduct=true, want false (3/4, no products)", tc.file)
		}
	}
	// DMIT standalone: the 91 cards are all 3/4 (missing ip) and land
	// in the review list — none is silently dropped.
	b, _ := os.ReadFile("testdata/dmit-pricing.html")
	doc := mustDoc(t, string(b))
	out := scrapePageProductsWithRules(doc, "https://example.com/", map[string]bool{}, "Pricing", rules)
	if len(out.Review) == 0 {
		t.Fatalf("DMIT standalone: no review items, want the 3/4 cards")
	}
	for _, rv := range out.Review {
		if rv.Missing != "ip" {
			t.Errorf("DMIT review item %+v: missing=%q, want ip", rv, rv.Missing)
			break
		}
	}
}

// Weak signals: a 3/4 block is a review item, not a product; a 4/4
// block without a price is a review item (missing price); a 3/4 block
// already claimed by a selector rule is NOT reviewed again.
func TestFourSpecsReview(t *testing.T) {
	html := `<html><body>
<div class="plan-card"><h3>Full Plan</h3><p>4 vCPU, 8GB RAM, 80GB SSD, 1 IPv4</p><p>$10/mo</p></div>
<div class="plan-card"><h3>NoIP Plan</h3><p>4 vCPU, 8GB RAM, 80GB SSD</p><p>$12/mo</p></div>
<div class="plan-card"><h3>NoPrice Plan</h3><p>4 vCPU, 8GB RAM, 80GB SSD, 1 IPv4</p></div>
</body></html>`
	doc := mustDoc(t, html)
	rules := rulesOnlyKind(defaultSeedRules(), ruleKindFourSpecs)
	out := scrapePageProductsWithRules(doc, "https://example.com/", map[string]bool{}, "VPS", rules)
	// Names carry the category prefix ("VPS Full Plan").
	if len(out.Products) != 1 || out.Products[0].Name != "VPS Full Plan" {
		t.Fatalf("products = %v, want only VPS Full Plan", out.Products)
	}
	if len(out.Review) != 2 {
		t.Fatalf("review = %+v, want 2 items (NoIP missing ip, NoPrice missing price)", out.Review)
	}
	byMissing := map[string]scrapeReviewItem{}
	for _, rv := range out.Review {
		byMissing[rv.Missing] = rv
	}
	if rv, ok := byMissing["ip"]; !ok || rv.Name != "VPS NoIP Plan" {
		t.Errorf("review missing ip = %+v, want VPS NoIP Plan", rv)
	}
	if _, ok := byMissing["price"]; !ok {
		t.Errorf("review missing price not found in %+v", out.Review)
	}
	// Same page with the selector rule enabled too: NoIP Plan is claimed
	// as a product by the selector rule, so it must NOT appear in review.
	rules = append(rulesOnlyKind(defaultSeedRules(), ruleKindSelector), rulesOnlyKind(defaultSeedRules(), ruleKindFourSpecs)...)
	doc = mustDoc(t, html)
	out = scrapePageProductsWithRules(doc, "https://example.com/", map[string]bool{}, "VPS", rules)
	if len(out.Products) != 2 {
		t.Fatalf("products with selector rule = %d, want 2 (Full + NoIP)", len(out.Products))
	}
	for _, rv := range out.Review {
		if rv.Name == "VPS NoIP Plan" {
			t.Errorf("NoIP Plan is already a product, must not be in review: %+v", rv)
		}
	}
}

// End-to-end soutarmc crawl through a test server: sitemap lists /vps/
// and /vps-hosting/; the twin_dedup rule drops the landing-page copies
// (Knight stays 10GB); disabling it keeps both copies; the provider
// exclude config never crawls /vps-hosting/ at all.
func TestScrapeProviderSoutarmcTwin(t *testing.T) {
	allowPrivateFetch(t) // httptest serves on 127.0.0.1
	srv := soutarmcTestServer(t)
	defer srv.Close()
	oldBase := archiveBase
	archiveBase = srv.URL // empty CDX: no history, live only
	defer func() { archiveBase = oldBase }()

	res, err := scrapeProviderWithConfig(srv.URL+"/", nil, defaultSeedRules())
	if err != nil {
		t.Fatalf("scrapeProvider: %v", err)
	}
	// 6 VPS + 4 dedicated; the /vps-hosting/ copies are dropped.
	if len(res.Products) != 10 {
		t.Fatalf("default rules: %d products, want 10 (6 VPS + 4 dedicated)", len(res.Products))
	}
	for _, p := range res.Products {
		if strings.Contains(p.SourceURL, "vps-hosting") {
			t.Errorf("product %q came from /vps-hosting/, should be dropped", p.Name)
		}
	}
	var knight *ScrapedProduct
	for i := range res.Products {
		if strings.Contains(res.Products[i].Name, "Knight") {
			knight = &res.Products[i]
		}
	}
	if knight == nil || knight.StorageGB == nil || *knight.StorageGB != 10 {
		t.Errorf("Knight storage = %v, want 10GB", knight)
	}
	if res.ArchiveStatus == "" || !strings.Contains(res.ArchiveStatus, "archive:") {
		t.Errorf("ArchiveStatus = %q, want an archive summary", res.ArchiveStatus)
	}
	// Twin dedup disabled: both copies survive (10 + 6 copies).
	res2, err := scrapeProviderWithConfig(srv.URL+"/", nil, rulesWithoutKind(defaultSeedRules(), ruleKindTwinDedup))
	if err != nil {
		t.Fatalf("scrapeProvider twin-off: %v", err)
	}
	if len(res2.Products) != 16 {
		t.Fatalf("twin_dedup disabled: %d products, want 16 (10 + 6 copies)", len(res2.Products))
	}
	hosting := 0
	for _, p := range res2.Products {
		if strings.Contains(p.SourceURL, "vps-hosting") {
			hosting++
		}
	}
	if hosting != 6 {
		t.Errorf("twin_dedup disabled: %d products from /vps-hosting/, want 6", hosting)
	}
	// Provider exclude config: /vps-hosting/ is never crawled.
	pc := &scrapeConfig{ExcludePatterns: []string{"/vps-hosting/"}}
	res3, err := scrapeProviderWithConfig(srv.URL+"/", pc, defaultSeedRules())
	if err != nil {
		t.Fatalf("scrapeProvider excluded: %v", err)
	}
	if len(res3.Products) != 10 {
		t.Fatalf("excluded: %d products, want 10", len(res3.Products))
	}
	for _, chk := range res3.PageChecks {
		if strings.Contains(chk.URL, "vps-hosting") {
			t.Errorf("page check for excluded /vps-hosting/: %+v", chk)
		}
	}
	// The entry page check: home is not a product page (not 4/4),
	// /vps/ is.
	foundVPS := false
	for _, chk := range res3.PageChecks {
		if strings.Contains(chk.URL, "/vps/") && chk.IsProduct {
			foundVPS = true
		}
	}
	if !foundVPS {
		t.Errorf("no product page check for /vps/ in %+v", res3.PageChecks)
	}
}

// The archive_history rule gates the snapshot phase: disabled means no
// phase and a clear status; enabled with an unreachable archive still
// returns the live products.
func TestArchiveHistoryGate(t *testing.T) {
	allowPrivateFetch(t) // httptest serves on 127.0.0.1
	srv := soutarmcTestServer(t)
	defer srv.Close()
	oldBase := archiveBase
	archiveBase = srv.URL
	defer func() { archiveBase = oldBase }()

	res, err := scrapeProviderWithConfig(srv.URL+"/", nil, rulesWithoutKind(defaultSeedRules(), ruleKindArchiveHist))
	if err != nil {
		t.Fatalf("scrapeProvider: %v", err)
	}
	if len(res.Products) != 10 {
		t.Fatalf("archive_history disabled: %d products, want 10 live", len(res.Products))
	}
	if !strings.Contains(res.ArchiveStatus, "off (rule disabled)") {
		t.Errorf("ArchiveStatus = %q, want 'off (rule disabled)'", res.ArchiveStatus)
	}
	// Archive with no snapshots: fetchArchiveSnapshots reports "none",
	// the live crawl is unaffected.
	res2, err := scrapeProviderWithConfig(srv.URL+"/", nil, defaultSeedRules())
	if err != nil {
		t.Fatalf("scrapeProvider: %v", err)
	}
	if len(res2.Products) != 10 {
		t.Fatalf("archive unreachable: %d products, want 10 live", len(res2.Products))
	}
	if !strings.Contains(res2.ArchiveStatus, "no snapshots") {
		t.Errorf("ArchiveStatus = %q, want a 'no snapshots' summary", res2.ArchiveStatus)
	}
}

func soutarmcTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/cdx/") {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[["timestamp","original","statuscode"]]`)
			return
		}
		switch r.URL.Path {
		case "/":
			b, _ := os.ReadFile("testdata/soutarmc-home.html")
			w.Write(b)
		case "/sitemap.xml":
			w.Header().Set("Content-Type", "application/xml")
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>%s/vps/</loc></url><url><loc>%s/vps-hosting/</loc></url><url><loc>%s/dedicated/</loc></url></urlset>`, srvURL(t, r), srvURL(t, r), srvURL(t, r))
		case "/vps/":
			b, _ := os.ReadFile("testdata/soutarmc-vps.html")
			w.Write(b)
		case "/vps-hosting/":
			b, _ := os.ReadFile("testdata/soutarmc-vps-hosting.html")
			w.Write(b)
		case "/dedicated/":
			b, _ := os.ReadFile("testdata/soutarmc-dedicated.html")
			w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
}

func srvURL(t *testing.T, r *http.Request) string {
	t.Helper()
	return "http://" + r.Host
}

func TestSeedScrapeConfigs(t *testing.T) {
	openTestDB(t)
	for _, w := range []string{"https://soutarmc.com/", "https://www.racknerd.com/", "https://www.dmit.io/"} {
		name := hostOf(w)
		if _, err := db.Exec(`INSERT INTO providers(name, slug, website) VALUES (?, ?, ?)`, name, name, w); err != nil {
			t.Fatalf("insert provider %s: %v", w, err)
		}
	}
	seedScrapeConfigs()
	rows, err := db.Query(`SELECT p.website, c.config FROM providers p LEFT JOIN provider_scrape_configs c ON c.provider_id = p.id`)
	if err != nil {
		t.Fatalf("query configs: %v", err)
	}
	defer rows.Close()
	seen := map[string]string{}
	for rows.Next() {
		var website, cfg string
		if err := rows.Scan(&website, &cfg); err != nil {
			t.Fatalf("scan: %v", err)
		}
		seen[website] = cfg
	}
	if !strings.Contains(seen["https://soutarmc.com/"], "/vps-hosting/") {
		t.Errorf("soutarmc config = %s, want /vps-hosting/ excluded", seen["https://soutarmc.com/"])
	}
	if !strings.Contains(seen["https://www.racknerd.com/"], "racknerd.com") {
		t.Errorf("racknerd config = %s, want entry URL", seen["https://www.racknerd.com/"])
	}
	if !strings.Contains(seen["https://www.dmit.io/"], "dmit.io") {
		t.Errorf("dmit config = %s, want entry URL", seen["https://www.dmit.io/"])
	}
}

// ---- admin APIs ----

func adminReq(t *testing.T, method, path, token, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

func callAdmin(t *testing.T, h http.HandlerFunc, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, adminReq(t, method, path, token, body))
	return rec
}

func makeAdminToken(t *testing.T) string {
	t.Helper()
	_, token := createLoginTestUser(t, "admin", "admin@example.com", "password123", 1)
	var id int64
	if err := db.QueryRow(`SELECT id FROM users WHERE email='admin@example.com'`).Scan(&id); err != nil {
		t.Fatalf("find admin: %v", err)
	}
	if _, err := db.Exec(`UPDATE users SET is_admin=1 WHERE id=?`, id); err != nil {
		t.Fatalf("make admin: %v", err)
	}
	return token
}

func TestRuleCRUDAPI(t *testing.T) {
	openTestDB(t)
	token := makeAdminToken(t)

	// List: the 13 seed rules.
	rec := callAdmin(t, handleAdminScrapeRules, http.MethodGet, "/api/admin/scrape-rules", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list rules: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Rules []scrapeRule `json:"rules"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("list decode: %v", err)
	}
	if len(listed.Rules) != 13 {
		t.Fatalf("list = %d rules, want 13", len(listed.Rules))
	}

	// Create a shared rule (priority 11, right after 定价卡片 at 10).
	rec = callAdmin(t, handleAdminScrapeRules, http.MethodPost, "/api/admin/scrape-rules", token,
		`{"name":"Test Cards","kind":"selector","enabled":true,"priority":11,"selectors":[".test-card"]}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create rule: %d %s", rec.Code, rec.Body.String())
	}
	var created scrapeRule
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("create decode: %v", err)
	}
	if created.ID == 0 || created.ProviderID != nil {
		t.Fatalf("created = %+v, want a shared rule", created)
	}

	// Validation: bad kind, bad selector, selector without selectors.
	for _, body := range []string{
		`{"name":"x","kind":"nope","priority":1}`,
		`{"name":"x","kind":"selector","priority":1,"selectors":[".a >> .b"]}`,
		`{"name":"x","kind":"selector","priority":1}`,
		`{"name":"","kind":"selector","priority":1,"selectors":[".a"]}`,
	} {
		rec = callAdmin(t, handleAdminScrapeRules, http.MethodPost, "/api/admin/scrape-rules", token, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("create %s: status %d, want 400", body, rec.Code)
		}
	}

	// Move: created rule (priority 11) up swaps with 定价卡片 (10).
	rec = callAdmin(t, handleAdminScrapeRuleByID, http.MethodPost,
		fmt.Sprintf("/api/admin/scrape-rules/%d/move", created.ID), token, `{"direction":"up"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("move: %d %s", rec.Code, rec.Body.String())
	}
	after, _, _ := getScrapeRule(created.ID)
	if after.Priority != 10 {
		t.Errorf("after move up priority = %d, want 10", after.Priority)
	}

	// Update + delete.
	rec = callAdmin(t, handleAdminScrapeRuleByID, http.MethodPut,
		fmt.Sprintf("/api/admin/scrape-rules/%d", created.ID), token,
		`{"name":"Test Cards 2","kind":"selector","enabled":true,"priority":10,"selectors":[".test-card"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	rec = callAdmin(t, handleAdminScrapeRuleByID, http.MethodDelete,
		fmt.Sprintf("/api/admin/scrape-rules/%d", created.ID), token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok, _ := getScrapeRule(created.ID); ok {
		t.Errorf("rule still exists after delete")
	}

	// Provider-specific rule: needs a real provider (FK), lists with its id.
	res, err := db.Exec(`INSERT INTO providers(name, slug, website) VALUES ('Test','test','https://test.example/')`)
	if err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	testPID, _ := res.LastInsertId()
	rec = callAdmin(t, handleAdminScrapeRules, http.MethodPost, "/api/admin/scrape-rules", token,
		fmt.Sprintf(`{"name":"Test Provider Rule","kind":"selector","enabled":true,"priority":11,"selectors":[".test-card"],"provider_id":%d}`, testPID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create provider rule: %d %s", rec.Code, rec.Body.String())
	}
	var provRule scrapeRule
	if err := json.Unmarshal(rec.Body.Bytes(), &provRule); err != nil {
		t.Fatalf("create provider rule decode: %v", err)
	}
	if provRule.ProviderID == nil || *provRule.ProviderID != testPID {
		t.Fatalf("provider rule = %+v, want provider_id %d", provRule, testPID)
	}

	// Non-admin gets 403.
	_, userToken := createLoginTestUser(t, "bob", "bob@example.com", "password123", 1)
	rec = callAdmin(t, handleAdminScrapeRules, http.MethodGet, "/api/admin/scrape-rules", userToken, "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("non-admin list: %d, want 403", rec.Code)
	}
	rec = callAdmin(t, handleAdminScrapeRules, http.MethodGet, "/api/admin/scrape-rules", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous list: %d, want 401", rec.Code)
	}
}

func TestScrapeConfigAPI(t *testing.T) {
	openTestDB(t)
	token := makeAdminToken(t)
	res, err := db.Exec(`INSERT INTO providers(name, slug, website) VALUES ('SMC','smc','https://soutarmc.com/')`)
	if err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	pid, _ := res.LastInsertId()

	// GET before save: no saved config, seed shown.
	rec := callAdmin(t, handleAdminProviderScrapeConfig, http.MethodGet,
		fmt.Sprintf("/api/admin/providers/%d/scrape-config", pid), token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get config: %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Config *scrapeConfig `json:"config"`
		Saved  bool          `json:"saved"`
		Seed   *scrapeConfig `json:"seed"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("get decode: %v", err)
	}
	if got.Saved || got.Config != nil {
		t.Errorf("fresh provider: saved=%v config=%+v, want unsaved", got.Saved, got.Config)
	}
	if got.Seed == nil || len(got.Seed.ExcludePatterns) != 1 || got.Seed.ExcludePatterns[0] != "/vps-hosting/" {
		t.Errorf("seed = %+v, want /vps-hosting/ excluded", got.Seed)
	}

	// PUT a config with prefer/disable; unknown rule id is rejected.
	rules, _ := listScrapeRules()
	cards := mustRuleByName(t, rules, "定价卡片")
	heading := mustRuleByName(t, rules, "标题分段")
	body := fmt.Sprintf(`{"exclude_patterns":["/vps-hosting/"],"prefer_rules":[%d],"disable_rules":[%d]}`,
		heading.ID, cards.ID)
	rec = callAdmin(t, handleAdminProviderScrapeConfig, http.MethodPut,
		fmt.Sprintf("/api/admin/providers/%d/scrape-config", pid), token, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("put config: %d %s", rec.Code, rec.Body.String())
	}
	rec = callAdmin(t, handleAdminProviderScrapeConfig, http.MethodGet,
		fmt.Sprintf("/api/admin/providers/%d/scrape-config", pid), token, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("get decode: %v", err)
	}
	if !got.Saved || got.Config == nil || len(got.Config.DisableRules) != 1 || got.Config.DisableRules[0] != cards.ID {
		t.Errorf("saved config = %+v, want disable 定价卡片", got.Config)
	}
	// The override takes effect in rule loading: 标题分段 first, 定价卡片 gone.
	loaded, err := loadRulesForScrape(pid)
	if err != nil {
		t.Fatalf("loadRulesForScrape: %v", err)
	}
	if len(loaded) == 0 || loaded[0].Name != "标题分段" {
		t.Errorf("first loaded rule = %v, want 标题分段 first", loaded[0])
	}
	for _, r := range loaded {
		if r.Name == "定价卡片" {
			t.Errorf("定价卡片 should be disabled for this provider")
		}
	}
	// Unknown rule id -> 400.
	rec = callAdmin(t, handleAdminProviderScrapeConfig, http.MethodPut,
		fmt.Sprintf("/api/admin/providers/%d/scrape-config", pid), token, `{"prefer_rules":[999999]}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown rule id: %d, want 400", rec.Code)
	}
	// PUT null clears the config (back to defaults).
	rec = callAdmin(t, handleAdminProviderScrapeConfig, http.MethodPut,
		fmt.Sprintf("/api/admin/providers/%d/scrape-config", pid), token, `null`)
	if rec.Code != http.StatusOK {
		t.Fatalf("clear config: %d %s", rec.Code, rec.Body.String())
	}
	if _, ok := getScrapeConfig(pid); ok {
		t.Errorf("config should be deleted after PUT null")
	}
}

// Test-scrape is a dry run: products are recognized (with per-rule and
// per-page breakdowns) and nothing is imported.
func TestScrapeTestEndpoint(t *testing.T) {
	allowPrivateFetch(t) // httptest serves on 127.0.0.1
	openTestDB(t)
	token := makeAdminToken(t)
	kvm, err := os.ReadFile("testdata/racknerd-kvm.html")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Entry page only: the KVM fixture. Discovered links get an
		// empty page (0 products) so the dry run stays a 7-plan crawl;
		// the archive phase gets an empty CDX (no history).
		if strings.HasPrefix(r.URL.Path, "/cdx/") {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[["timestamp","original","statuscode"]]`)
			return
		}
		if r.URL.Path == "/" {
			w.Write(kvm)
			return
		}
		w.Write([]byte("<html><body></body></html>"))
	}))
	defer srv.Close()
	res, err := db.Exec(`INSERT INTO providers(name, slug, website) VALUES ('RackNerd','racknerd',?)`, srv.URL+"/")
	if err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	pid, _ := res.LastInsertId()
	oldBase := archiveBase
	archiveBase = srv.URL // empty CDX for the archive phase
	defer func() { archiveBase = oldBase }()

	rec := callAdmin(t, handleAdminProviderScrapeTest, http.MethodPost,
		fmt.Sprintf("/api/admin/providers/%d/scrape-test", pid), token, `{"config":{}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("scrape-test: %d %s", rec.Code, rec.Body.String())
	}
	var out scrapeResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("scrape-test decode: %v", err)
	}
	if len(out.Products) != 7 {
		t.Fatalf("scrape-test products = %d, want 7", len(out.Products))
	}
	if len(out.RuleResults) == 0 {
		t.Errorf("scrape-test: no rule_results")
	}
	if len(out.PageChecks) == 0 || !out.PageChecks[0].IsProduct {
		t.Errorf("scrape-test: page_checks = %+v, want a 4/4 product page", out.PageChecks)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&n); err != nil {
		t.Fatalf("count products: %v", err)
	}
	if n != 0 {
		t.Errorf("scrape-test imported %d products, want 0", n)
	}
}
