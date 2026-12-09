package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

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

// ---- DMIT (dmit.io) ----
// Fixtures are web.archive.org snapshots (pricing 2026-11-17, cloud
// instance 2026-04-29, homepage 2025-09-12); the live site answers 403
// to automated fetching (Cloudflare TLS fingerprint), so the archive is
// the scrape source. No test hits the real dmit.io.

// The pricing page is 91 plan cards in data-loc/data-net/data-hw
// groups; names repeat across groups and must stay distinct.
func TestScrapeDMITPricingPage(t *testing.T) {
	doc := loadFixtureDoc(t, "dmit-pricing.html")
	products := scrapePageProducts(doc, "https://www.dmit.io/pages/pricing", map[string]bool{}, "Pricing")
	if len(products) != 91 {
		t.Fatalf("expected 91 plans on pricing snapshot, got %d", len(products))
	}
	byName := map[string]ScrapedProduct{}
	for _, p := range products {
		byName[p.Name] = p
		if strings.Contains(p.Name, "vCore") || strings.Contains(p.Name, "GB SSD") {
			t.Errorf("plan name looks like raw spec text: %q", p.Name)
		}
		if p.PriceMonth == nil && p.PriceYear == nil {
			t.Errorf("plan %q has no price", p.Name)
		}
	}
	mini, ok := byName["LAX Premium AN5 MINI"]
	if !ok {
		t.Fatalf("missing LAX Premium AN5 MINI (got %d names)", len(byName))
	}
	if got := intVal(t, mini.CPU); got != 4 {
		t.Errorf("MINI cpu = %v, want 4", got)
	}
	if got := intVal(t, mini.RAMMB); got != 4096 {
		t.Errorf("MINI ram_mb = %v, want 4096", got)
	}
	if got := floatVal(t, mini.StorageGB); got != 80 {
		t.Errorf("MINI storage_gb = %v, want 80", got)
	}
	if got := floatVal(t, mini.TrafficGB); got != 5000 {
		t.Errorf("MINI traffic_gb = %v, want 5000", got)
	}
	if got := floatVal(t, mini.PriceMonth); got != 79.90 {
		t.Errorf("MINI price_month = %v, want 79.90", got)
	}
	wee, ok := byName["LAX Tier 1 AS3 WEE"]
	if !ok {
		t.Fatalf("missing LAX Tier 1 AS3 WEE")
	}
	if wee.PriceMonth != nil {
		t.Errorf("WEE price_month = %v, want nil (annual-only)", *wee.PriceMonth)
	}
	if got := floatVal(t, wee.PriceYear); got != 36.90 {
		t.Errorf("WEE price_year = %v, want 36.90", got)
	}
	outs, annuals := 0, 0
	for _, p := range products {
		if p.Stock == "out" {
			outs++
		}
		if p.PriceYear != nil {
			annuals++
		}
	}
	if outs != 10 {
		t.Errorf("out-of-stock plans = %d, want 10", outs)
	}
	if annuals != 3 {
		t.Errorf("annual plans = %d, want 3", annuals)
	}
}

// The cloud-instance page is WHMCS .product-item rows whose names are
// dotted codes (LAX.AN5.Pro.STARTER) — self-identifying, no prefix.
func TestScrapeDMITCloudInstancePage(t *testing.T) {
	doc := loadFixtureDoc(t, "dmit-cloud-instance.html")
	products := scrapePageProducts(doc, "https://www.dmit.io/pages/cloud-instance", map[string]bool{}, "Cloud Instance")
	if len(products) != 27 {
		t.Fatalf("expected 27 plans on cloud-instance snapshot, got %d", len(products))
	}
	byName := map[string]ScrapedProduct{}
	for _, p := range products {
		byName[p.Name] = p
	}
	starter, ok := byName["LAX.AN5.Pro.STARTER"]
	if !ok {
		t.Fatalf("missing LAX.AN5.Pro.STARTER")
	}
	if got := intVal(t, starter.CPU); got != 2 {
		t.Errorf("STARTER cpu = %v, want 2", got)
	}
	if got := intVal(t, starter.RAMMB); got != 2048 {
		t.Errorf("STARTER ram_mb = %v, want 2048", got)
	}
	if got := floatVal(t, starter.StorageGB); got != 80 {
		t.Errorf("STARTER storage_gb = %v, want 80", got)
	}
	if got := floatVal(t, starter.TrafficGB); got != 3000 {
		t.Errorf("STARTER traffic_gb = %v, want 3000", got)
	}
	if got := floatVal(t, starter.PriceMonth); got != 38.90 {
		t.Errorf("STARTER price_month = %v, want 38.90", got)
	}
	if starter.PortSpeed == nil || *starter.PortSpeed != "10Gbps" {
		t.Errorf("STARTER port = %v, want 10Gbps", starter.PortSpeed)
	}
	if starter.IPv4 != 1 || starter.IPv6 != 1 {
		t.Errorf("STARTER ipv4/ipv6 = %v/%v, want 1/1", starter.IPv4, starter.IPv6)
	}
}

func intVal(t *testing.T, v *int64) int64 {
	t.Helper()
	if v == nil {
		t.Fatal("expected an int value, got nil")
	}
	return *v
}

// Nested pages label by their last segment only.
func TestCategoryLabelNestedPath(t *testing.T) {
	if got := categoryLabel("/pages/pricing"); got != "Pricing" {
		t.Errorf("categoryLabel(/pages/pricing) = %q, want Pricing", got)
	}
	if got := categoryLabel("/pages/cloud-instance"); got != "Cloud Instance" {
		t.Errorf("categoryLabel(/pages/cloud-instance) = %q, want Cloud Instance", got)
	}
}

// Plan groups carry location/series/network in data attributes.
func TestGroupLabel(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<div class="plan-group" data-loc="lax" data-hw="an5" data-net="premium"><div class="plan-card"><div class="plan-card-name">MINI</div></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	card := doc.Find(".plan-card").First()
	if got := groupLabel(card); got != "LAX Premium AN5" {
		t.Errorf("groupLabel = %q, want LAX Premium AN5", got)
	}
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(
		`<div class="plan-group" data-loc="hkg" data-hw="as3" data-net="tier1"><div class="plan-card"></div></div>`))
	if got := groupLabel(doc2.Find(".plan-card").First()); got != "HKG Tier 1 AS3" {
		t.Errorf("groupLabel = %q, want HKG Tier 1 AS3", got)
	}
}

// Locations come from the plan group (data-loc), the plan name code,
// and the page title — not only from city names inside the plan block:
// DMIT pricing groups carry data-loc="lax"/"hkg"/"tyo" on the ancestor,
// and the 26 RackNerd plans that had locations were the only ones whose
// block text literally named a city.
func TestLocationsGroupCode(t *testing.T) {
	doc := loadFixtureDoc(t, "dmit-pricing.html")
	products := scrapePageProducts(doc, "https://www.dmit.io/pages/pricing", map[string]bool{}, "Pricing")
	byName := map[string]ScrapedProduct{}
	for _, p := range products {
		byName[p.Name] = p
	}
	mini, ok := byName["LAX Premium AN5 MINI"]
	if !ok {
		t.Fatalf("missing LAX Premium AN5 MINI")
	}
	if got := mini.Locations; len(got) != 1 || got[0] != "Los Angeles" {
		t.Errorf("MINI locations = %v, want [Los Angeles]", got)
	}
	hkg := ""
	tyo := ""
	for name := range byName {
		if strings.HasPrefix(name, "HKG ") && hkg == "" {
			hkg = name
		}
		if strings.HasPrefix(name, "TYO ") && tyo == "" {
			tyo = name
		}
	}
	if hkg == "" || tyo == "" {
		t.Fatalf("no HKG/TYO plans found (hkg=%q tyo=%q)", hkg, tyo)
	}
	if got := byName[hkg].Locations; len(got) != 1 || got[0] != "Hong Kong" {
		t.Errorf("%q locations = %v, want [Hong Kong]", hkg, got)
	}
	if got := byName[tyo].Locations; len(got) != 1 || got[0] != "Tokyo" {
		t.Errorf("%q locations = %v, want [Tokyo]", tyo, got)
	}
}

// A dotted plan name carries its location as a code: LAX.AN5.Pro.MINI
// is Los Angeles even though no group ancestor exists on this page.
func TestLocationsCodedName(t *testing.T) {
	doc := loadFixtureDoc(t, "dmit-cloud-instance.html")
	products := scrapePageProducts(doc, "https://www.dmit.io/pages/cloud-instance", map[string]bool{}, "Cloud Instance")
	for _, p := range products {
		if p.Name == "LAX.AN5.Pro.STARTER" {
			if got := p.Locations; len(got) != 1 || got[0] != "Los Angeles" {
				t.Errorf("STARTER locations = %v, want [Los Angeles]", got)
			}
			return
		}
	}
	t.Fatalf("missing LAX.AN5.Pro.STARTER")
}

// RackNerd KVM rows name no city; the page title does ("KVM VPS Los
// Angeles ..."), so the title fallback fills them.
func TestLocationsPageTitleFallback(t *testing.T) {
	doc := loadFixtureDoc(t, "racknerd-kvm.html")
	products := scrapePageProducts(doc, "https://racknerd.com/kvm-vps", map[string]bool{}, "KVM VPS")
	applyPageFallbacks(doc, products)
	if len(products) == 0 {
		t.Fatal("no KVM plans parsed")
	}
	for _, p := range products {
		if got := p.Locations; len(got) != 1 || got[0] != "Los Angeles" {
			t.Errorf("plan %q locations = %v, want [Los Angeles]", p.Name, got)
		}
	}
}

// A disabled buy button is explicit page feedback that the plan is out
// of stock, even with no "Out of Stock" words in the block text.
func TestBlockSoldOutButton(t *testing.T) {
	p := parseBlockCard(t, `<div class="plan-card"><div class="plan-card-name">Test VPS</div>
		<div>2 vCPU 4GB RAM 80GB SSD $10/mo</div><button disabled>Order Now</button></div>`)
	if p.Stock != "out" {
		t.Errorf("disabled buy button: stock = %q, want out", p.Stock)
	}
	q := parseBlockCard(t, `<div class="plan-card"><div class="plan-card-name">Test VPS</div>
		<div>2 vCPU 4GB RAM 80GB SSD $10/mo</div><button>Order Now</button></div>`)
	if q.Stock != "in" {
		t.Errorf("enabled buy button: stock = %q, want in", q.Stock)
	}
}

// The logo comes from og:image first, then twitter:image / favicon / an
// img whose src mentions "logo" — DMIT has only the last one, and its
// live site 403s, so the archive path must use the same fallback chain.
func TestExtractProviderLogo(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<html><head><title>DMIT</title></head><body>` +
			`<img src="/templates/dmit_theme_2020/dmit/assets/images/dmit_logo_with_text.svg">` +
			`</body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	logo := extractProviderLogo(doc, "https://www.dmit.io/")
	if logo == nil || *logo != "https://www.dmit.io/templates/dmit_theme_2020/dmit/assets/images/dmit_logo_with_text.svg" {
		t.Errorf("logo = %v, want the DMIT svg", logo)
	}
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(
		`<html><head><meta property="og:image" content="https://example.com/og.png">` +
			`<link rel="icon" href="/favicon.ico"></head><body>` +
			`<img src="/logo.svg"></body></html>`))
	if logo := extractProviderLogo(doc2, "https://example.com/"); logo == nil || *logo != "https://example.com/og.png" {
		t.Errorf("og:image should win, got %v", logo)
	}
	doc3, _ := goquery.NewDocumentFromReader(strings.NewReader(`<html><head></head><body>no logo here</body></html>`))
	if logo := extractProviderLogo(doc3, "https://example.com/"); logo != nil {
		t.Errorf("no logo signals: got %v, want nil", *logo)
	}
}

// VMRack's pricing page is a Nuxt SPA: no plan text in static HTML,
// all 15 plans in the __NUXT_DATA__ payload. The fixture is the real
// payload from vmrack.net/zh-CN/vps (prices in 1/10000 USD).
func TestScrapeNuxtDataProducts(t *testing.T) {
	doc := loadFixtureDoc(t, "vmrack-vps.html")
	products := scrapePageProducts(doc, "https://www.vmrack.net/zh-CN/vps", map[string]bool{}, "")
	if len(products) != 15 {
		t.Fatalf("expected 15 Nuxt plans, got %d", len(products))
	}
	byName := map[string]ScrapedProduct{}
	for _, p := range products {
		byName[p.Name] = p
	}
	base, ok := byName["LAX-DC2 L2 2C2G Base"]
	if !ok {
		t.Fatalf("missing LAX-DC2 L2 2C2G Base (got %d names)", len(byName))
	}
	if got := intVal(t, base.CPU); got != 2 {
		t.Errorf("Base cpu = %v, want 2", got)
	}
	if got := intVal(t, base.RAMMB); got != 2048 {
		t.Errorf("Base ram_mb = %v, want 2048", got)
	}
	if got := floatVal(t, base.StorageGB); got != 30 {
		t.Errorf("Base storage_gb = %v, want 30", got)
	}
	if got := floatVal(t, base.TrafficGB); got != 3072 {
		t.Errorf("Base traffic_gb = %v, want 3072 (3TB)", got)
	}
	if got := floatVal(t, base.PriceMonth); got != 7.88 {
		t.Errorf("Base price_month = %v, want 7.88", got)
	}
	if base.PortSpeed == nil || *base.PortSpeed != "5Gbps" {
		t.Errorf("Base port = %v, want 5Gbps", base.PortSpeed)
	}
	if got := base.Locations; len(got) != 1 || got[0] != "Los Angeles" {
		t.Errorf("Base locations = %v, want [Los Angeles]", got)
	}
	if base.Category != "LAX-DC2" {
		t.Errorf("Base category = %q, want LAX-DC2", base.Category)
	}
	l3, ok := byName["LAX-DC1 L3 2C2G Base"]
	if !ok {
		t.Fatalf("missing LAX-DC1 L3 2C2G Base")
	}
	if got := floatVal(t, l3.PriceMonth); got != 13.99 {
		t.Errorf("L3 price_month = %v, want 13.99", got)
	}
	if got := floatVal(t, l3.TrafficGB); got != 1500 {
		t.Errorf("L3 traffic_gb = %v, want 1500", got)
	}
	if l3.PortSpeed == nil || *l3.PortSpeed != "500Mbps" {
		t.Errorf("L3 port = %v, want 500Mbps", l3.PortSpeed)
	}
}

// probeStock reads the product's own feedback: the buy page when there
// is one (it is product-specific), otherwise the window around the
// product's name on the shared source page — never the whole category
// page, where a sibling's "Out of Stock" would flip every plan.
func TestProbeStock(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/category", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body>
			<div class="plan"><h3>Alpha VPS</h3><p>2 vCPU 4GB RAM $10/mo</p><button disabled>Out of Stock</button></div>
			<div class="plan"><h3>Beta VPS</h3><p>4 vCPU 8GB RAM $20/mo</p><button>Order Now</button></div>
			</body></html>`)
	})
	mux.HandleFunc("/buy-alpha", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Alpha VPS</h1><button>Order Now</button></body></html>`)
	})
	mux.HandleFunc("/buy-beta", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><body><h1>Beta VPS</h1><button disabled>Sold Out</button></body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	cat := srv.URL + "/category"
	if got := probeStock("Alpha VPS", cat, ""); got != "out" {
		t.Errorf("Alpha on category page = %q, want out", got)
	}
	if got := probeStock("Beta VPS", cat, ""); got != "in" {
		t.Errorf("Beta on category page = %q, want in", got)
	}
	if got := probeStock("Gamma VPS", cat, ""); got != "" {
		t.Errorf("unknown name on category page = %q, want empty", got)
	}
	// The buy page wins over the category page: Alpha's buy page has no
	// out marker (its category row does), Beta's buy page says Sold Out.
	if got := probeStock("Alpha VPS", cat, srv.URL+"/buy-alpha"); got != "in" {
		t.Errorf("Alpha via buy page = %q, want in", got)
	}
	if got := probeStock("Beta VPS", cat, srv.URL+"/buy-beta"); got != "out" {
		t.Errorf("Beta via buy page = %q, want out", got)
	}
	if got := probeStock("Alpha VPS", "", ""); got != "" {
		t.Errorf("no URL = %q, want empty", got)
	}
}

// parseBlock on a minimal card: "2 Virtual Cores", "$x/Annually",
// "1000GB Max" traffic.
func parseBlockCard(t *testing.T, html string) *ScrapedProduct {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	p := parseBlock(doc.Find(".plan-card").First(), "https://example.com/pricing")
	if p == nil {
		t.Fatal("parseBlock returned nil")
	}
	return p
}

func TestParseVirtualCores(t *testing.T) {
	p := parseBlockCard(t, `<div class="plan-card"><div class="plan-card-name">X</div>
		<div>2 Virtual Cores</div> <div>2GB RAM</div> <div>$10.00/mo</div></div>`)
	if got := intVal(t, p.CPU); got != 2 {
		t.Errorf("cpu = %v, want 2", got)
	}
}

func TestParseAnnualPrice(t *testing.T) {
	p := parseBlockCard(t, `<div class="plan-card"><div class="plan-card-name">WEE</div>
		<div>1 vCore</div><div>$36.90<span>/Annually</span></div></div>`)
	if p.PriceMonth != nil {
		t.Errorf("price_month = %v, want nil", *p.PriceMonth)
	}
	if got := floatVal(t, p.PriceYear); got != 36.90 {
		t.Errorf("price_year = %v, want 36.90", got)
	}
}

func TestParseTrafficMax(t *testing.T) {
	p := parseBlockCard(t, `<div class="plan-card"><div class="plan-card-name">X</div>
		<div>1 vCore</div><div>1000GB Max</div><div>$10.00/mo</div></div>`)
	if got := floatVal(t, p.TrafficGB); got != 1000 {
		t.Errorf("traffic_gb = %v, want 1000", got)
	}
	if p.StorageGB != nil {
		t.Errorf("storage_gb = %v, want nil (bare cap is traffic, not disk)", *p.StorageGB)
	}
}

// Archive fallback end to end, fully offline: the live entry answers
// 403 and both archive endpoints are served by the test server.
func TestScrapeDMITArchiveFallback(t *testing.T) {
	fixtures := map[string]struct {
		file string
		ts   string
	}{
		"pricing":        {"dmit-pricing.html", "20261117042350"},
		"cloud-instance": {"dmit-cloud-instance.html", "20260429065328"},
		"home":           {"dmit-home.html", "20260128115745"},
	}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/wayback/available" {
			reqURL := r.URL.Query().Get("url")
			key := "home"
			if strings.Contains(reqURL, "cloud-instance") {
				key = "cloud-instance"
			} else if strings.Contains(reqURL, "pricing") {
				key = "pricing"
			}
			fx := fixtures[key]
			closest := srv.URL + "/web/" + fx.ts + reqURL[strings.Index(reqURL, "://")+3:]
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"archived_snapshots": map[string]any{"closest": map[string]any{
				"status": "200", "available": true, "url": closest, "timestamp": fx.ts,
			}}})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/web/") {
			key := "home"
			if strings.Contains(r.URL.Path, "cloud-instance") {
				key = "cloud-instance"
			} else if strings.Contains(r.URL.Path, "pricing") {
				key = "pricing"
			}
			b, err := os.ReadFile("testdata/" + fixtures[key].file)
			if err != nil {
				t.Errorf("read fixture: %v", err)
				http.NotFound(w, r)
				return
			}
			w.Write(b)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	oldBase, oldAvail := archiveBase, archiveAvailabilityBase
	archiveBase, archiveAvailabilityBase = srv.URL, srv.URL
	defer func() { archiveBase, archiveAvailabilityBase = oldBase, oldAvail }()

	res, err := scrapeProvider(srv.URL + "/")
	if err != nil {
		t.Fatalf("scrapeProvider with 403 entry: %v", err)
	}
	if len(res.Products) != 118 {
		t.Fatalf("expected 118 archive products (91 pricing + 27 cloud-instance), got %d", len(res.Products))
	}
	if !strings.Contains(res.Note, "Cloudflare") || !strings.Contains(res.Note, "快照") {
		t.Errorf("note should explain the Cloudflare block and the snapshot source, got %q", res.Note)
	}
	byName := map[string]ScrapedProduct{}
	outs := 0
	for _, p := range res.Products {
		byName[p.Name] = p
		// A fallback snapshot is the current catalog as best known, not
		// history: its plans are source=archive with a snapshot date,
		// but NOT delisted, and their stock is the stock the page itself
		// shows (a plan the snapshot marks "Out of Stock" is out, not
		// delisted). Only the archive-history phase marks plans delisted.
		if p.Source != "archive" || p.SnapshotDate == "" || p.Delisted {
			t.Errorf("plan %q not marked as archive data: source=%q date=%q delisted=%v stock=%q",
				p.Name, p.Source, p.SnapshotDate, p.Delisted, p.Stock)
			break
		}
		if p.Stock == "out" {
			outs++
		}
	}
	// The pricing snapshot marks 10 plans "Out of Stock" (disabled
	// buttons); they must stay visible as out-of-stock, not delisted.
	if outs != 10 {
		t.Errorf("out-of-stock plans = %d, want 10", outs)
	}
	if mini, ok := byName["LAX Premium AN5 MINI"]; !ok || mini.SnapshotDate != "2026-11-17" {
		t.Errorf("MINI snapshot_date = %v, want 2026-11-17", mini.SnapshotDate)
	}
	if st, ok := byName["LAX.AN5.Pro.STARTER"]; !ok || st.SnapshotDate != "2026-04-29" {
		t.Errorf("STARTER snapshot_date = %v, want 2026-04-29", st.SnapshotDate)
	}
}

// Live 403 + no archive snapshots: the error must say Cloudflare, not
// a bare HTTP 403.
func TestScrapeDMITArchiveFallbackEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wayback/available" {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"archived_snapshots":{}}`))
			return
		}
		http.Error(w, "Forbidden", http.StatusForbidden)
	}))
	defer srv.Close()
	oldBase, oldAvail := archiveBase, archiveAvailabilityBase
	archiveBase, archiveAvailabilityBase = srv.URL, srv.URL
	defer func() { archiveBase, archiveAvailabilityBase = oldBase, oldAvail }()

	_, err := scrapeProvider(srv.URL + "/")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !strings.Contains(err.Error(), "Cloudflare") || !strings.Contains(err.Error(), "403") {
		t.Errorf("error = %q, want it to mention Cloudflare and 403", err.Error())
	}
}

// Archive rows persist source + snapshot_date, and re-applying the same
// archive data is a skip (not an update); re-scraping the same plan live
// clears the snapshot date.
func TestApplyArchiveSourcePersisted(t *testing.T) {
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
	_, err := db.Exec(`INSERT INTO providers(id, name, slug, website, verified) VALUES (1, 'DMIT', 'dmit', 'https://www.dmit.io/', 1)`)
	if err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	arch := `{"provider":{"name":"DMIT","website":"https://www.dmit.io/"},"full":false,"products":[
		{"name":"LAX Premium AN5 MINI","price_month":79.90,"currency":"USD","stock":"unknown","source":"archive","snapshot_date":"2026-11-17","delisted":true,"source_url":"https://www.dmit.io/pages/pricing"}
	]}`
	out := call(arch)
	if out["inserted"] != float64(1) {
		t.Fatalf("first archive apply: %v, want inserted 1", out)
	}
	var srcVal, snapVal *string
	var del int
	if err := db.QueryRow(`SELECT source, snapshot_date, delisted FROM products WHERE name = 'LAX Premium AN5 MINI'`).Scan(&srcVal, &snapVal, &del); err != nil {
		t.Fatalf("read row: %v", err)
	}
	if srcVal == nil || *srcVal != "archive" {
		t.Errorf("source = %v, want archive", srcVal)
	}
	if snapVal == nil || *snapVal != "2026-11-17" {
		t.Errorf("snapshot_date = %v, want 2026-11-17", snapVal)
	}
	if del != 1 {
		t.Errorf("delisted = %d, want 1 (archive data)", del)
	}
	out = call(arch)
	if out["skipped"] != float64(1) || out["updated"] != float64(0) {
		t.Fatalf("re-apply same archive data: %v, want skipped 1 updated 0", out)
	}
	live := `{"provider":{"name":"DMIT","website":"https://www.dmit.io/"},"full":false,"products":[
		{"name":"LAX Premium AN5 MINI","price_month":79.90,"currency":"USD","stock":"in","source":"live","source_url":"https://www.dmit.io/pages/pricing"}
	]}`
	out = call(live)
	if out["updated"] != float64(1) {
		t.Fatalf("live re-scrape: %v, want updated 1", out)
	}
	if err := db.QueryRow(`SELECT source, snapshot_date FROM products WHERE name = 'LAX Premium AN5 MINI'`).Scan(&srcVal, &snapVal); err != nil {
		t.Fatalf("read row after live: %v", err)
	}
	if srcVal == nil || *srcVal != "live" {
		t.Errorf("source after live = %v, want live", srcVal)
	}
	if snapVal != nil {
		t.Errorf("snapshot_date after live = %v, want NULL", *snapVal)
	}
}

// Soutarmc (SMC Server Solutions) is an Elementor/WordPress site whose
// plans have no pricing table or card wrapper: the name (h2/h3), the
// spec block, the price headings ("Monthly: $2.50") and the buy button
// are sibling widgets inside one section. The heading-led pass must
// find them; the labelled bare prices must parse as monthly/yearly.
func TestScrapeSoutarmcVPSPage(t *testing.T) {
	doc := loadFixtureDoc(t, "soutarmc-vps.html")
	products := scrapePageProducts(doc, "https://soutarmc.com/vps/", map[string]bool{}, "VPS")
	if len(products) != 6 {
		t.Fatalf("expected 6 VPS plans, got %d", len(products))
	}
	byName := map[string]ScrapedProduct{}
	for _, p := range products {
		byName[p.Name] = p
		if p.PriceMonth == nil && p.PriceYear == nil {
			t.Errorf("plan %q has no price", p.Name)
		}
		if p.BuyURL == nil || !strings.Contains(*p.BuyURL, "store.soutarmc.com") {
			t.Errorf("plan %q buy URL = %v, want the WHMCS store link", p.Name, p.BuyURL)
		}
	}
	knight, ok := byName["Knight VPS"]
	if !ok {
		t.Fatalf("missing Knight VPS (got %d names)", len(byName))
	}
	if got := intVal(t, knight.CPU); got != 1 {
		t.Errorf("Knight cpu = %v, want 1", got)
	}
	if got := intVal(t, knight.RAMMB); got != 1024 {
		t.Errorf("Knight ram_mb = %v, want 1024", got)
	}
	if got := floatVal(t, knight.StorageGB); got != 10 {
		t.Errorf("Knight storage_gb = %v, want 10", got)
	}
	if got := floatVal(t, knight.TrafficGB); got != 1024 {
		t.Errorf("Knight traffic_gb = %v, want 1024", got)
	}
	if got := floatVal(t, knight.PriceMonth); got != 2.50 {
		t.Errorf("Knight price_month = %v, want 2.50", got)
	}
	if got := floatVal(t, knight.PriceYear); got != 15 {
		t.Errorf("Knight price_year = %v, want 15", got)
	}
	emperor, ok := byName["Emperor VPS"]
	if !ok {
		t.Fatalf("missing Emperor VPS")
	}
	if got := intVal(t, emperor.CPU); got != 4 {
		t.Errorf("Emperor cpu = %v, want 4", got)
	}
	if got := intVal(t, emperor.RAMMB); got != 8192 {
		t.Errorf("Emperor ram_mb = %v, want 8192", got)
	}
	if got := floatVal(t, emperor.PriceMonth); got != 15 {
		t.Errorf("Emperor price_month = %v, want 15", got)
	}
	if got := floatVal(t, emperor.PriceYear); got != 90 {
		t.Errorf("Emperor price_year = %v, want 90", got)
	}
}

// The dedicated page is h3 + spec paragraph per plan ("$195/month",
// "50TB on 10GB", "2x 4TB SSD").
func TestScrapeSoutarmcDedicatedPage(t *testing.T) {
	doc := loadFixtureDoc(t, "soutarmc-dedicated.html")
	products := scrapePageProducts(doc, "https://soutarmc.com/dedicated/", map[string]bool{}, "Dedicated")
	if len(products) != 4 {
		t.Fatalf("expected 4 dedicated plans, got %d", len(products))
	}
	byName := map[string]ScrapedProduct{}
	for _, p := range products {
		byName[p.Name] = p
	}
	small, ok := byName["Dedicated BM1.Small"]
	if !ok {
		t.Fatalf("missing Dedicated BM1.Small (got %d names)", len(byName))
	}
	if got := intVal(t, small.CPU); got != 4 {
		t.Errorf("BM1.Small cpu = %v, want 4", got)
	}
	if got := intVal(t, small.RAMMB); got != 262144 {
		t.Errorf("BM1.Small ram_mb = %v, want 262144", got)
	}
	if got := floatVal(t, small.StorageGB); got != 8192 {
		t.Errorf("BM1.Small storage_gb = %v, want 8192 (2x 4TB SSD)", got)
	}
	if got := floatVal(t, small.TrafficGB); got != 51200 {
		t.Errorf("BM1.Small traffic_gb = %v, want 51200 (50TB on 10GB)", got)
	}
	if small.PortSpeed == nil || *small.PortSpeed != "10Gbps" {
		t.Errorf("BM1.Small port_speed = %v, want 10Gbps", small.PortSpeed)
	}
	if small.CPUModel == nil || *small.CPUModel != "Xeon Gold 6152" {
		t.Errorf("BM1.Small cpu_model = %v, want Xeon Gold 6152", small.CPUModel)
	}
	if got := floatVal(t, small.PriceMonth); got != 195 {
		t.Errorf("BM1.Small price_month = %v, want 195", got)
	}
	if small.IPv4 != 1 || small.IPv6 != 56 {
		t.Errorf("BM1.Small ipv4/ipv6 = %d/%d, want 1/56", small.IPv4, small.IPv6)
	}
	xl, ok := byName["Dedicated BM1.XL"]
	if !ok {
		t.Fatalf("missing Dedicated BM1.XL")
	}
	if got := floatVal(t, xl.StorageGB); got != 6144 {
		t.Errorf("BM1.XL storage_gb = %v, want 6144 (6x 1TB SSD)", got)
	}
	if got := floatVal(t, xl.PriceMonth); got != 349 {
		t.Errorf("BM1.XL price_month = %v, want 349", got)
	}
}

// The homepage itself has no plans, but its product links must be
// discovered so the crawl reaches /vps/ and /dedicated/.
func TestScrapeSoutarmcHomepage(t *testing.T) {
	doc := loadFixtureDoc(t, "soutarmc-home.html")
	products := scrapePageProducts(doc, "https://soutarmc.com/", map[string]bool{}, "")
	if len(products) != 0 {
		t.Fatalf("expected 0 plans on the homepage, got %d", len(products))
	}
	links := extractProductLinks(doc, "https://soutarmc.com/")
	want := map[string]bool{"https://soutarmc.com/vps/": true, "https://soutarmc.com/dedicated/": true}
	for _, l := range links {
		delete(want, l)
	}
	if len(want) != 0 {
		t.Errorf("homepage product links missing %v (got %v)", want, links)
	}
}

// A landing page that repeats another line's plans without a purchase
// path contributes nothing when the same plans are sold from a
// store-backed page (soutarmc /vps-hosting/ vs /vps/); plans with no
// store-backed twin anywhere (DMIT, soutarmc dedicated) survive.
func TestDropLandingPageCopies(t *testing.T) {
	all := []ScrapedProduct{}
	for _, c := range []struct {
		file, base, cat string
	}{
		{"soutarmc-vps.html", "https://soutarmc.com/vps/", "VPS"},
		{"soutarmc-vps-hosting.html", "https://soutarmc.com/vps-hosting/", "VPS Hosting"},
		{"soutarmc-dedicated.html", "https://soutarmc.com/dedicated/", "Dedicated"},
		{"dmit-pricing.html", "https://www.dmit.io/pages/pricing", "Pricing"},
	} {
		doc := loadFixtureDoc(t, c.file)
		all = append(all, scrapePageProducts(doc, c.base, map[string]bool{}, c.cat)...)
	}
	if len(all) != 107 {
		t.Fatalf("expected 107 plans before the rule, got %d", len(all))
	}
	kept, dropped := dropLandingPageCopies(all)
	if len(kept) != 101 {
		t.Fatalf("expected 101 plans after the rule, got %d", len(kept))
	}
	for _, p := range kept {
		if p.SourceURL == "https://soutarmc.com/vps-hosting/" {
			t.Errorf("kept a plan from the landing page: %q", p.Name)
		}
	}
	if !dropped["https://soutarmc.com/vps-hosting/"] {
		t.Errorf("vps-hosting/ not reported as a dropped page: %v", dropped)
	}
	for _, u := range []string{"https://soutarmc.com/vps/", "https://soutarmc.com/dedicated/", "https://www.dmit.io/pages/pricing"} {
		if dropped[u] {
			t.Errorf("page %s wrongly reported as dropped", u)
		}
	}
	knights := 0
	for _, p := range kept {
		if p.Name == "Knight VPS" {
			knights++
			if got := floatVal(t, p.StorageGB); got != 10 {
				t.Errorf("Knight storage = %v, want 10 (the /vps/ value)", got)
			}
			if p.BuyURL == nil || !strings.Contains(*p.BuyURL, "store.soutarmc.com") {
				t.Errorf("Knight buy URL = %v, want the WHMCS store link", p.BuyURL)
			}
		}
	}
	if knights != 1 {
		t.Errorf("Knight VPS appears %d times, want 1", knights)
	}
	// Dedicated and DMIT plans have no buy URL and no store-backed twin:
	// all of them must survive.
	dedicated, dmit := 0, 0
	for _, p := range kept {
		if p.SourceURL == "https://soutarmc.com/dedicated/" {
			dedicated++
		}
		if p.SourceURL == "https://www.dmit.io/pages/pricing" {
			dmit++
		}
	}
	if dedicated != 4 {
		t.Errorf("dedicated plans kept = %d, want 4", dedicated)
	}
	if dmit != 91 {
		t.Errorf("DMIT plans kept = %d, want 91", dmit)
	}
}

// The rule only fires when a store-backed twin exists: a landing page
// on its own is still a product source, not dropped wholesale.
func TestDropLandingPageCopiesKeepsOrphans(t *testing.T) {
	doc := loadFixtureDoc(t, "soutarmc-vps-hosting.html")
	products := scrapePageProducts(doc, "https://soutarmc.com/vps-hosting/", map[string]bool{}, "VPS Hosting")
	if len(products) != 6 {
		t.Fatalf("expected 6 plans on the landing page, got %d", len(products))
	}
	kept, dropped := dropLandingPageCopies(products)
	if len(kept) != 6 {
		t.Errorf("expected all 6 plans kept without a twin, got %d", len(kept))
	}
	if len(dropped) != 0 {
		t.Errorf("no page should be reported dropped, got %v", dropped)
	}
}

// Labelled bare prices and the "Nx" storage multiplier, parsed from
// plain text without any DOM.
func TestParseLabelledPrices(t *testing.T) {
	p := parseProductText("Knight VPS 1 vCore 1gb Ram 10gb Storage 1tb Bandwidth Monthly: $2.50 Quarterly: $5.00 Yearly: $15.00 Buy Now", "Knight VPS", nil, nil)
	if p == nil {
		t.Fatal("expected a plan, got nil")
	}
	if got := floatVal(t, p.PriceMonth); got != 2.50 {
		t.Errorf("price_month = %v, want 2.50", got)
	}
	if got := floatVal(t, p.PriceYear); got != 15 {
		t.Errorf("price_year = %v, want 15", got)
	}
	// Quarterly only: monthly equivalent is a third.
	q := parseProductText("Starter 1 vCore 1gb Ram 10gb Storage Quarterly: $9.00", "Starter", nil, nil)
	if q == nil {
		t.Fatal("expected a quarterly-only plan, got nil")
	}
	if got := floatVal(t, q.PriceMonth); got != 3 {
		t.Errorf("quarterly-only price_month = %v, want 3", got)
	}
	// "50TB on 10GB" is 50TB of transfer on a 10Gbps port.
	d := parseProductText("BM1.Small 1x Xeon Gold 6152 @3.7Ghz 4 core / 8 Thread 256gb DDR4 2x 4Tb SSD 50tb on 10gb (1 ipv4 & /56 ipv6) $195/month", "BM1.Small", nil, nil)
	if d == nil {
		t.Fatal("expected a dedicated plan, got nil")
	}
	if got := floatVal(t, d.TrafficGB); got != 51200 {
		t.Errorf("traffic_gb = %v, want 51200", got)
	}
	if d.PortSpeed == nil || *d.PortSpeed != "10Gbps" {
		t.Errorf("port_speed = %v, want 10Gbps", d.PortSpeed)
	}
	if got := floatVal(t, d.StorageGB); got != 8192 {
		t.Errorf("storage_gb = %v, want 8192", got)
	}
	if d.CPUModel == nil || *d.CPUModel != "Xeon Gold 6152" {
		t.Errorf("cpu_model = %v, want Xeon Gold 6152", d.CPUModel)
	}
}

// Single-page scrape: a two-page fake site. The entry page has one plan
// and links to a second page with another plan. Single mode must return
// only the entry page's plan (no sitemap, no link following, no archive
// history); the full crawl must return both.
func TestScrapeSinglePage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/vps", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>Test VPS Plans</title></head><body>
<h2>Basic VPS</h2>
<p>1 vCPU, 1 GB RAM, 20 GB SSD, 1 TB Traffic, $5.00/mo</p>
<a href="/dedicated">Dedicated Servers</a>
</body></html>`)
	})
	mux.HandleFunc("/dedicated", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>Test Dedicated Plans</title></head><body>
<h2>Basic Dedicated</h2>
<p>4 vCPU, 8 GB RAM, 100 GB SSD, 10 TB Traffic, $50.00/mo</p>
</body></html>`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Drop archive_history: the archive phase would reach out to
	// web.archive.org; a single-page scrape has no archive phase anyway.
	rules := []scrapeRule{}
	for _, r := range defaultSeedRules() {
		if r.Kind == ruleKindArchiveHist {
			continue
		}
		rules = append(rules, r)
	}

	single, err := scrapeSinglePageWithConfig(srv.URL+"/vps", nil, rules)
	if err != nil {
		t.Fatalf("single scrape: %v", err)
	}
	if !single.Single {
		t.Errorf("single result.Single = false, want true")
	}
	if single.Full {
		t.Errorf("single result.Full = true, want false (must never delist on apply)")
	}
	if len(single.Products) != 1 {
		t.Fatalf("single scrape: got %d products, want 1 (entry page only)", len(single.Products))
	}
	if single.Products[0].Name != "Basic VPS" {
		t.Errorf("single product name = %q, want %q", single.Products[0].Name, "Basic VPS")
	}

	full, err := scrapeProviderWithConfig(srv.URL+"/vps", nil, rules)
	if err != nil {
		t.Fatalf("full scrape: %v", err)
	}
	if full.Single {
		t.Errorf("full result.Single = true, want false")
	}
	if len(full.Products) != 2 {
		t.Fatalf("full scrape: got %d products, want 2 (entry + linked page)", len(full.Products))
	}
	names := map[string]bool{}
	for _, p := range full.Products {
		names[p.Name] = true
	}
	if !names["Basic VPS"] || !names["Basic Dedicated"] {
		t.Errorf("full scrape product names = %v, want Basic VPS + Basic Dedicated", names)
	}
}

// Single-page scrape of a page with no products: an empty result, not
// an error, so the admin sees the same "no products found" preview as
// the full scrape.
func TestScrapeSinglePageNoProducts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<html><head><title>About Us</title></head><body>
<p>We are a hosting company. Contact us for details.</p>
</body></html>`)
	}))
	defer srv.Close()

	rules := []scrapeRule{}
	for _, r := range defaultSeedRules() {
		if r.Kind == ruleKindArchiveHist {
			continue
		}
		rules = append(rules, r)
	}
	res, err := scrapeSinglePageWithConfig(srv.URL+"/about", nil, rules)
	if err != nil {
		t.Fatalf("single scrape of a product-less page: unexpected error %v", err)
	}
	if !res.Single {
		t.Errorf("result.Single = false, want true")
	}
	if len(res.Products) != 0 {
		t.Errorf("got %d products, want 0", len(res.Products))
	}
}

// ---------------------------------------------------------------------------
// WHMCS "Server Location" config options (PR: whmcs-location-select)
// ---------------------------------------------------------------------------

// whmcsConfigPageHTML is a WHMCS cart config page: a "Server Location"
// dropdown lists every datacenter the product sells in, next to an
// unrelated "Operating System" dropdown whose options must be ignored.
const whmcsConfigPageHTML = `<html><head><title>Configure - KVM VPS</title></head><body>
<form action="/cart.php" method="post">
<div class="form-group">
<label class="control-label" for="inputConfigOption1">Server Location</label>
<select name="configoption[1]" id="inputConfigOption1" class="form-control">
<option value="">Please select</option>
<option value="1">Los Angeles</option>
<option value="2">New York</option>
<option value="3">Dallas, TX</option>
<option value="4">Singapore</option>
<option value="lax">LAX DC-02</option>
</select>
</div>
<div class="form-group">
<label class="control-label" for="inputConfigOption2">Operating System</label>
<select name="configoption[2]" id="inputConfigOption2" class="form-control">
<option value="1">Ubuntu 22.04</option>
<option value="2">Debian 12</option>
</select>
</div>
</form>
</body></html>`

// whmcsTestServer is a fake WHMCS store: add-to-cart sets a session
// cookie, and the confproduct page requires it back (403 without).
func whmcsTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/cart.php", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("a") {
		case "add":
			http.SetCookie(w, &http.Cookie{Name: "WHMCSSESSION", Value: "test-session", Path: "/"})
			fmt.Fprint(w, `<html><body>Added to cart</body></html>`)
		case "confproduct":
			c, err := r.Cookie("WHMCSSESSION")
			if err != nil || c.Value != "test-session" {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			fmt.Fprint(w, whmcsConfigPageHTML)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// The "Server Location" dropdown is the product's full location list:
// every option city is extracted, the placeholder is skipped, the
// "Operating System" dropdown is ignored, and a code in the option
// value (lax) maps to its city.
func TestWHMCSConfigLocations(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(whmcsConfigPageHTML))
	if err != nil {
		t.Fatal(err)
	}
	got := extractWHMCSConfigLocations(doc)
	want := []string{"Los Angeles", "New York", "Dallas", "Singapore"}
	if !strSliceEq(got, want) {
		t.Errorf("config locations = %v, want %v", got, want)
	}
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(
		`<html><body><form><label>Operating System</label><select name="configoption[2]">
		<option>Ubuntu 22.04</option></select></form></body></html>`))
	if got := extractWHMCSConfigLocations(doc2); got != nil {
		t.Errorf("no location select: got %v, want nil", got)
	}
}

// The add-to-cart flow: the config page 403s without the session
// cookie, and fetchWHMCSConfigLocations establishes it (add, then
// confproduct with the jar) and returns the dropdown cities. A
// non-cart buy URL and a cart URL without a product id return nil.
func TestFetchWHMCSConfigLocations(t *testing.T) {
	srv := whmcsTestServer(t)
	if _, _, err := fetchHTML(srv.URL+"/cart.php?a=confproduct&i=0", 10*time.Second); err == nil {
		t.Errorf("confproduct without a session should fail, got no error")
	}
	buy := srv.URL + "/cart.php?a=add&pid=5"
	got := fetchWHMCSConfigLocations(buy)
	want := []string{"Los Angeles", "New York", "Dallas", "Singapore"}
	if !strSliceEq(got, want) {
		t.Errorf("config locations via cart flow = %v, want %v", got, want)
	}
	if got := fetchWHMCSConfigLocations("https://example.com/buy/5"); got != nil {
		t.Errorf("non-cart buy URL: got %v, want nil", got)
	}
	if got := fetchWHMCSConfigLocations(srv.URL + "/cart.php?a=add"); got != nil {
		t.Errorf("cart URL without pid: got %v, want nil", got)
	}
}

// A city named only in invisible content — a <script>, a <nav>, a
// display:none node — is page chrome, not a location of the plan.
// The same city in the plan's own visible spec text still counts.
func TestLocationsInvisibleContentIgnored(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<html><body><div class="plan-card">
		<script>var dc = "Seoul"; var note = "Los Angeles";</script>
		<nav class="main-nav"><a href="/seoul">Seoul</a><a href="/la">Los Angeles</a></nav>
		<div style="display:none">Seoul datacenter</div>
		<h3 class="plan-card-name">Test VPS</h3>
		<div>2 vCPU 4GB RAM 80GB SSD $10/mo</div>
		</div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseBlock(doc.Find(".plan-card").First(), "https://example.com/pricing")
	if p == nil {
		t.Fatal("parseBlock returned nil")
	}
	if len(p.Locations) != 0 {
		t.Errorf("invisible-only cities: locations = %v, want []", p.Locations)
	}
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(
		`<html><body><div class="plan-card">
		<h3 class="plan-card-name">Test VPS</h3>
		<div>2 vCPU 4GB RAM 80GB SSD $10/mo Seoul datacenter</div>
		</div></body></html>`))
	q := parseBlock(doc2.Find(".plan-card").First(), "https://example.com/pricing")
	if q == nil {
		t.Fatal("parseBlock returned nil")
	}
	if got := q.Locations; len(got) != 1 || got[0] != "Seoul" {
		t.Errorf("visible city: locations = %v, want [Seoul]", got)
	}
}

// A WHMCS store page's breadcrumb ("Index.php Actions") is page
// chrome: the product name is the plan heading, never the breadcrumb.
// Without a heading, the name fallback uses the cleaned block text,
// so the breadcrumb words cannot leak into it either.
func TestWHMCSStorePageName(t *testing.T) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<html><body><div class="product-item">
		<nav class="breadcrumb"><a href="index.php">Index.php</a><span>Actions</span></nav>
		<h3>512 MB RAM VPS</h3>
		<div>1 vCPU 512MB RAM 10GB SSD $10/mo</div>
		<a href="/cart.php?a=add&amp;pid=1">Order Now</a>
		</div></body></html>`))
	if err != nil {
		t.Fatal(err)
	}
	p := parseBlock(doc.Find(".product-item").First(), "https://my.racknerd.com/store/kvm-vps")
	if p == nil {
		t.Fatal("parseBlock returned nil")
	}
	if p.Name != "512 MB RAM VPS" {
		t.Errorf("product name = %q, want %q", p.Name, "512 MB RAM VPS")
	}
	doc2, _ := goquery.NewDocumentFromReader(strings.NewReader(
		`<html><body><div class="product-item">
		<nav class="breadcrumb"><a href="index.php">Index.php</a><span>Actions</span></nav>
		<div>512 MB RAM VPS 1 vCPU 512MB RAM 10GB SSD $10/mo</div>
		<a href="/cart.php?a=add&amp;pid=1">Order Now</a>
		</div></body></html>`))
	q := parseBlock(doc2.Find(".product-item").First(), "https://my.racknerd.com/store/kvm-vps")
	if q == nil {
		t.Fatal("parseBlock returned nil")
	}
	if strings.Contains(q.Name, "Index.php") || strings.Contains(q.Name, "Actions") {
		t.Errorf("name fallback leaked breadcrumb: name = %q", q.Name)
	}
}

// cart.php is a cart page, not a product page: the scraper refuses it
// outright instead of producing garbage (wrong names, phantom
// locations) from the store homepage it redirects to.
func TestCartEntryRejected(t *testing.T) {
	_, err := scrapeProviderWithConfig("https://my.racknerd.com/cart.php?a=confproduct&i=0", nil, defaultSeedRules())
	if err == nil {
		t.Fatal("cart.php entry should be rejected, got no error")
	}
	if !strings.Contains(err.Error(), "cart.php") {
		t.Errorf("cart.php error = %q, want it to name cart.php", err.Error())
	}
}

// The provider name comes from the title's first non-generic segment:
// a WHMCS store page titled "Shopping Cart - RackNerd" names the
// merchant RackNerd, never "Shopping Cart".
func TestProviderNameFromTitle(t *testing.T) {
	cases := []struct{ title, want string }{
		{"Shopping Cart - RackNerd", "RackNerd"},
		{"Client Area - RackNerd", "RackNerd"},
		{"RackNerd - Cheap VPS Hosting", "RackNerd"},
		{"DMIT - Premium Cloud", "DMIT"},
		{"Shopping Cart", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := providerNameFromTitle(c.title); got != c.want {
			t.Errorf("providerNameFromTitle(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

// Applying a scrape must not rename an existing provider with the
// scraped page title: a WHMCS store scrape reports "Shopping Cart",
// the stored record stays "RackNerd".
func TestApplyKeepsStoredProviderName(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	if _, err := db.Exec(`INSERT INTO providers(id, name, slug, website, verified) VALUES (1, 'RackNerd', 'racknerd', 'https://www.racknerd.com/', 1)`); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	body := `{"provider":{"name":"Shopping Cart","website":"https://www.racknerd.com/"},"full":false,"products":[
		{"name":"KVM 512 MB RAM VPS","price_year":26.99,"currency":"USD","stock":"in","source_url":"https://www.racknerd.com/kvm-vps"}
	]}`
	req := httptest.NewRequest(http.MethodPost, "/api/admin/scrape/apply", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handleAdminScrapeApply(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply status %d: %s", rec.Code, rec.Body.String())
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM providers WHERE id=1`).Scan(&name); err != nil {
		t.Fatalf("read provider: %v", err)
	}
	if name != "RackNerd" {
		t.Errorf("provider name after apply = %q, want stored RackNerd", name)
	}
}

// The enrichment fills locations from WHMCS config pages (products
// with no locations first), leaves non-WHMCS buy URLs alone, and
// keeps existing locations when the config page cannot be reached.
func TestEnrichWHMCSConfigLocations(t *testing.T) {
	srv := whmcsTestServer(t)
	buy := srv.URL + "/cart.php?a=add&pid=5"
	other := "https://example.com/buy"
	products := []ScrapedProduct{
		{Name: "KVM 512 MB RAM VPS", BuyURL: &buy},
		{Name: "Tokyo VPS", Locations: []string{"Tokyo"}, BuyURL: &other},
		{Name: "Unreachable VPS", BuyURL: strPtr("http://127.0.0.1:1/cart.php?a=add&pid=1")},
	}
	enrichWHMCSConfigLocations(&products)
	want := []string{"Los Angeles", "New York", "Dallas", "Singapore"}
	if !strSliceEq(products[0].Locations, want) {
		t.Errorf("enriched locations = %v, want %v", products[0].Locations, want)
	}
	if got := products[1].Locations; len(got) != 1 || got[0] != "Tokyo" {
		t.Errorf("non-WHMCS product locations = %v, want [Tokyo]", got)
	}
	if len(products[2].Locations) != 0 {
		t.Errorf("unreachable config page: locations = %v, want []", products[2].Locations)
	}
}
