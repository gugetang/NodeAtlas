package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// RackNerd scraper tests. Fixtures are saved snapshots of the live site
// (testdata/racknerd-*.html, fetched 2026-12-03); no test hits the network.
// Test data only, never production.

func loadFixtureDoc(t *testing.T, name string) *goquery.Document {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(b)))
	if err != nil {
		t.Fatalf("parse fixture %s: %v", name, err)
	}
	return doc
}

func floatVal(t *testing.T, f *float64) float64 {
	t.Helper()
	if f == nil {
		t.Fatal("expected a price/value, got nil")
	}
	return *f
}

// The live KVM page is one pricing table with 7 tiers; the first is
// yearly, the rest monthly.
func TestScrapeKVMPage(t *testing.T) {
	doc := loadFixtureDoc(t, "racknerd-kvm.html")
	seen := map[string]bool{}
	products := scrapePageProducts(doc, "https://www.racknerd.com/kvm-vps", seen, "KVM VPS")
	if len(products) != 7 {
		t.Fatalf("expected 7 KVM plans, got %d", len(products))
	}
	first := products[0]
	if first.Name != "KVM 512 MB RAM VPS" {
		t.Errorf("first plan name = %q", first.Name)
	}
	if first.Category != "KVM VPS" || first.Source != "live" || first.Delisted {
		t.Errorf("first plan meta = category %q source %q delisted %v", first.Category, first.Source, first.Delisted)
	}
	if got := floatVal(t, first.PriceYear); got != 26.99 {
		t.Errorf("first plan price_year = %v, want 26.99", got)
	}
	if first.PriceMonth != nil {
		t.Errorf("first plan price_month = %v, want nil (yearly plan)", *first.PriceMonth)
	}
	if first.CPU == nil || *first.CPU != 1 {
		t.Errorf("first plan cpu = %v, want 1", first.CPU)
	}
	if first.RAMMB == nil || *first.RAMMB != 512 {
		t.Errorf("first plan ram_mb = %v, want 512", first.RAMMB)
	}
	if got := floatVal(t, first.StorageGB); got != 30 {
		t.Errorf("first plan storage_gb = %v, want 30", got)
	}
	second := products[1]
	if got := floatVal(t, second.PriceMonth); got != 17.99 {
		t.Errorf("second plan price_month = %v, want 17.99", got)
	}
	last := products[6]
	if last.CPU == nil || *last.CPU != 7 {
		t.Errorf("last plan cpu = %v, want 7", last.CPU)
	}
	if last.RAMMB == nil || *last.RAMMB != 12288 {
		t.Errorf("last plan ram_mb = %v, want 12288", last.RAMMB)
	}
}

// KVM and Ryzen sell a same-named plan at the same price; the category
// prefix must keep them two products instead of one.
func TestScrapeCategoryDedup(t *testing.T) {
	seen := map[string]bool{}
	kvm := scrapePageProducts(loadFixtureDoc(t, "racknerd-kvm.html"), "https://www.racknerd.com/kvm-vps", seen, "KVM VPS")
	ryzen := scrapePageProducts(loadFixtureDoc(t, "racknerd-ryzen.html"), "https://www.racknerd.com/ryzen-vps", seen, "Ryzen VPS")
	if len(kvm) != 7 || len(ryzen) != 7 {
		t.Fatalf("kvm=%d ryzen=%d, want 7 each", len(kvm), len(ryzen))
	}
	names := map[string]bool{}
	for _, p := range append(append([]ScrapedProduct{}, kvm...), ryzen...) {
		if names[p.Name] {
			t.Fatalf("duplicate plan name after category prefix: %q", p.Name)
		}
		names[p.Name] = true
	}
	if !names["KVM 512 MB RAM VPS"] || !names["Ryzen 512 MB RAM VPS"] {
		t.Errorf("512M plans not kept apart: %v", names)
	}
	if kvm[0].PriceYear == nil || ryzen[0].PriceYear == nil || *kvm[0].PriceYear != *ryzen[0].PriceYear {
		t.Errorf("expected same price on both 512M plans")
	}
}

// The sitemap fixture lists 20 product lines; company/legal/datacenter
// pages must be filtered out.
func TestSitemapProductURLs(t *testing.T) {
	b, err := os.ReadFile("testdata/racknerd-sitemap.xml")
	if err != nil {
		t.Fatalf("read sitemap: %v", err)
	}
	urls, nested := parseSitemapXML(string(b))
	if len(nested) != 0 {
		t.Errorf("unexpected nested sitemaps: %v", nested)
	}
	kept := []string{}
	for _, u := range urls {
		if strings.HasPrefix(u, "https://www.racknerd.com/") {
			path := strings.TrimPrefix(u, "https://www.racknerd.com")
			if isProductSitemapPath(path) {
				kept = append(kept, u)
			}
		}
	}
	if len(kept) != 21 {
		t.Fatalf("expected 21 product lines, got %d: %v", len(kept), kept)
	}
	for _, want := range []string{"kvm-vps", "ryzen-vps", "windows-vps", "ai-vps",
		"ddos-protected-vps", "forex-vps", "dedicated-servers", "gpu-dedicated-servers",
		"10gbps-unmetered-servers", "40gbps-unmetered-servers", "shared-hosting",
		"reseller-hosting", "colocation", "specials"} {
		found := false
		for _, u := range kept {
			if strings.HasSuffix(u, "/"+want) {
				found = true
			}
		}
		if !found {
			t.Errorf("missing product line %s", want)
		}
	}
}

func TestCategoryLabel(t *testing.T) {
	cases := map[string]string{
		"/kvm-vps": "KVM VPS", "/ryzen-vps": "Ryzen VPS",
		"/10gbps-unmetered-servers":      "10Gbps Unmetered",
		"/los-angeles-dedicated-servers": "Los Angeles Dedicated",
		"/shared-hosting":                "Shared Hosting", "/": "",
		"/storage-vps": "Storage VPS",
	}
	for path, want := range cases {
		if got := categoryLabel(path); got != want {
			t.Errorf("categoryLabel(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestCategoryPrefix(t *testing.T) {
	if got := categoryPrefix("KVM VPS", "512 MB RAM VPS"); got != "KVM" {
		t.Errorf("prefix = %q, want KVM", got)
	}
	if got := categoryPrefix("KVM VPS", "KVM 512 MB RAM VPS"); got != "" {
		t.Errorf("already-prefixed name should get no prefix, got %q", got)
	}
	if got := categoryPrefix("Dedicated Servers", "Intel Xeon E3-1270"); got != "Dedicated Servers" {
		t.Errorf("prefix = %q, want Dedicated Servers", got)
	}
	if got := categoryPrefix("", "512 MB RAM VPS"); got != "" {
		t.Errorf("empty category should get no prefix, got %q", got)
	}
}

// A 2024 archived KVM snapshot parses with the old specs: the 512M tier
// was 15GB / $22.99 per year (now 30GB / $26.99).
func TestArchiveSnapshotParse(t *testing.T) {
	doc := loadFixtureDoc(t, "racknerd-kvm-2024.html")
	seen := map[string]bool{}
	products := scrapePageProducts(doc, "https://www.racknerd.com/kvm-vps", seen, "KVM VPS")
	if len(products) != 7 {
		t.Fatalf("expected 7 plans in 2024 snapshot, got %d", len(products))
	}
	first := products[0]
	if got := floatVal(t, first.StorageGB); got != 15 {
		t.Errorf("2024 first plan storage_gb = %v, want 15", got)
	}
	if got := floatVal(t, first.PriceYear); got != 22.99 {
		t.Errorf("2024 first plan price_year = %v, want 22.99", got)
	}
}

// The homepage has no pricing table of its own but links to the lines.
func TestHomepageProductLinks(t *testing.T) {
	doc := loadFixtureDoc(t, "racknerd-home.html")
	links := extractProductLinks(doc, "https://www.racknerd.com/")
	found := map[string]bool{}
	for _, l := range links {
		found[l] = true
	}
	for _, want := range []string{
		"https://www.racknerd.com/kvm-vps",
		"https://www.racknerd.com/ryzen-vps",
		"https://www.racknerd.com/dedicated-servers",
	} {
		if !found[want] {
			t.Errorf("homepage links missing %s (got %d links)", want, len(links))
		}
	}
}

// Apply upsert: an unchanged plan is skipped, a new plan is inserted,
// and on a full crawl a plan missing from the apply is marked delisted
// instead of deleted. A repriced plan is a NEW row (identity is provider
// + name + price) and its old-price row is marked delisted — the old
// price is history, never overwritten. A non-full apply must not
// delist anything.
func TestApplyUpsertDelisted(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	call := func(body string) map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/admin/scrape/apply", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handleAdminScrapeApply(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("apply status %d: %s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("bad json: %v", err)
		}
		return out
	}
	seed := func(name string, pm, py any) {
		t.Helper()
		_, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, price_year, currency, stock, source_url)
			VALUES (1, ?, ?, ?, ?, 'USD', 'in', 'https://www.racknerd.com/kvm-vps')`, name, name+"-slug", pm, py)
		if err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}
	_, err := db.Exec(`INSERT INTO providers(id, name, slug, website, verified) VALUES (1, 'RackNerd', 'racknerd', 'https://www.racknerd.com/', 1)`)
	if err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	seed("KVM 512 MB RAM VPS", nil, 26.99) // repriced in apply -> new row, old row delisted
	seed("KVM 1 GB RAM VPS", 17.99, nil)   // unchanged -> skipped
	seed("KVM 2 GB RAM VPS", 20.59, nil)   // absent from apply -> delisted
	apply := `{"provider":{"name":"RackNerd","website":"https://www.racknerd.com/"},"full":true,"products":[
		{"name":"KVM 512 MB RAM VPS","price_year":29.99,"currency":"USD","stock":"in","source_url":"https://www.racknerd.com/kvm-vps"},
		{"name":"KVM 1 GB RAM VPS","price_month":17.99,"currency":"USD","stock":"in","source_url":"https://www.racknerd.com/kvm-vps"},
		{"name":"KVM 4 GB RAM VPS","price_month":24.59,"currency":"USD","stock":"in","source_url":"https://www.racknerd.com/kvm-vps"}
	]}`
	out := call(apply)
	if out["inserted"] != float64(2) || out["updated"] != float64(0) ||
		out["skipped"] != float64(1) || out["delisted"] != float64(2) {
		t.Fatalf("counts = %v, want inserted 2 updated 0 skipped 1 delisted 2", out)
	}
	var price float64
	var del int
	if err := db.QueryRow(`SELECT price_year, delisted FROM products WHERE name = 'KVM 512 MB RAM VPS' AND price_year = 26.99`).Scan(&price, &del); err != nil || del != 1 {
		t.Errorf("old-price row should be delisted=1, got price=%v delisted=%v err=%v", price, del, err)
	}
	if err := db.QueryRow(`SELECT price_year, delisted FROM products WHERE name = 'KVM 512 MB RAM VPS' AND price_year = 29.99`).Scan(&price, &del); err != nil || price != 29.99 || del != 0 {
		t.Errorf("new-price row: price_year=%v delisted=%v err=%v", price, del, err)
	}
	if err := db.QueryRow(`SELECT delisted FROM products WHERE name = 'KVM 2 GB RAM VPS'`).Scan(&del); err != nil || del != 1 {
		t.Errorf("missing plan should be delisted=1, got %v err=%v", del, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&n); err != nil || n != 5 {
		t.Errorf("total products = %v, want 5 (nothing deleted)", n)
	}
	// Non-full apply: a second provider's plan must not be delisted.
	_, err = db.Exec(`INSERT INTO providers(id, name, slug, website, verified) VALUES (2, 'Other', 'other', 'https://example.com/', 1)`)
	if err != nil {
		t.Fatalf("seed provider 2: %v", err)
	}
	seed2 := func() {
		_, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, currency, stock) VALUES (2, 'Other Plan', 'other-plan', 5, 'USD', 'in')`)
		if err != nil {
			t.Fatalf("seed other plan: %v", err)
		}
	}
	seed2()
	out2 := call(`{"provider":{"name":"Other","website":"https://example.com/"},"full":false,"products":[
		{"name":"Other Plan 2","price_month":6,"currency":"USD","stock":"in","source_url":"https://example.com/"}
	]}`)
	if out2["delisted"] != float64(0) {
		t.Fatalf("non-full apply delisted = %v, want 0", out2["delisted"])
	}
	if err := db.QueryRow(`SELECT delisted FROM products WHERE name = 'Other Plan'`).Scan(&del); err != nil || del != 0 {
		t.Errorf("non-full apply must not delist, got %v err=%v", del, err)
	}
}

// Hosting/colocation plan cards are plain .box divs with a .title and a
// price; they carry storage/transfer specs but no CPU/RAM, and must still
// parse as plans.
func TestScrapeHostingPages(t *testing.T) {
	shared := scrapePageProducts(loadFixtureDoc(t, "racknerd-shared.html"),
		"https://www.racknerd.com/shared-hosting", map[string]bool{}, "Shared Hosting")
	if len(shared) != 3 {
		t.Fatalf("shared hosting: got %d plans, want 3", len(shared))
	}
	if shared[0].Name != "Shared - 30 GB" {
		t.Errorf("shared first plan name = %q", shared[0].Name)
	}
	if got := floatVal(t, shared[0].PriceMonth); got != 5.59 {
		t.Errorf("shared first plan price_month = %v, want 5.59", got)
	}
	if got := floatVal(t, shared[0].StorageGB); got != 30 {
		t.Errorf("shared first plan storage_gb = %v, want 30", got)
	}
	reseller := scrapePageProducts(loadFixtureDoc(t, "racknerd-reseller.html"),
		"https://www.racknerd.com/reseller-hosting", map[string]bool{}, "Reseller Hosting")
	if len(reseller) != 3 {
		t.Fatalf("reseller hosting: got %d plans, want 3", len(reseller))
	}
	if got := floatVal(t, reseller[0].PriceMonth); got != 14.59 {
		t.Errorf("reseller first plan price_month = %v, want 14.59", got)
	}
	colo := scrapePageProducts(loadFixtureDoc(t, "racknerd-colocation.html"),
		"https://www.racknerd.com/colocation", map[string]bool{}, "Colocation")
	if len(colo) != 3 {
		t.Fatalf("colocation: got %d plans, want 3", len(colo))
	}
	if got := floatVal(t, colo[0].PriceMonth); got != 179 {
		t.Errorf("colocation first plan price_month = %v, want 179", got)
	}
	if got := floatVal(t, colo[0].TrafficGB); got != 10240 {
		t.Errorf("colocation first plan traffic_gb = %v, want 10240 (10TB)", got)
	}
}

// Two live configs can share a name at different prices; both must be
// stored as separate rows, not collapsed by the upsert.
func TestApplySameNameDifferentPrice(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	_, err := db.Exec(`INSERT INTO providers(id, name, slug, website, verified) VALUES (1, 'RackNerd', 'racknerd', 'https://www.racknerd.com/', 1)`)
	if err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	body := `{"provider":{"name":"RackNerd","website":"https://www.racknerd.com/"},"full":false,"products":[
		{"name":"Dedicated Servers Dual Intel Xeon E5-2650 v2 VPS","price_month":199,"ram_mb":65536,"currency":"USD","stock":"in","source_url":"https://www.racknerd.com/dedicated-servers"},
		{"name":"Dedicated Servers Dual Intel Xeon E5-2650 v2 VPS","price_month":245,"ram_mb":131072,"currency":"USD","stock":"in","source_url":"https://www.racknerd.com/dedicated-servers"}
	]}`
	req := httptest.NewRequest(http.MethodPost, "/api/admin/scrape/apply", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handleAdminScrapeApply(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply status %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	if out["inserted"] != float64(2) {
		t.Fatalf("inserted = %v, want 2", out["inserted"])
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM products WHERE name = 'Dedicated Servers Dual Intel Xeon E5-2650 v2 VPS'`).Scan(&n); err != nil || n != 2 {
		t.Errorf("same-name rows = %v, want 2", n)
	}
}

// A delisted plan keeps its row but is skipped by the stock recheck query.
func TestStockCycleSkipsDelisted(t *testing.T) {
	openTestDB(t)
	_, err := db.Exec(`INSERT INTO providers(id, name, slug, website, verified) VALUES (1, 'RackNerd', 'racknerd', 'https://www.racknerd.com/', 1)`)
	if err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	_, err = db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, currency, stock, delisted, source_url)
		VALUES (1, 'Old Plan', 'old-plan', 5, 'USD', 'out', 1, 'https://www.racknerd.com/kvm-vps')`)
	if err != nil {
		t.Fatalf("seed delisted: %v", err)
	}
	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p
		WHERE (source_url IS NOT NULL OR buy_url IS NOT NULL) AND COALESCE(p.delisted, 0) = 0 ORDER BY id`)
	if err != nil {
		t.Fatalf("stock query: %v", err)
	}
	n := 0
	for rows.Next() {
		n++
	}
	rows.Close()
	if n != 0 {
		t.Errorf("stock recheck query returned %d delisted rows, want 0", n)
	}
}
