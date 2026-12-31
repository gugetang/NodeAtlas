package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// ---- helpers ----

var upgradeSeq int

func upgradeInsertProvider(t *testing.T, name, slug string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO providers(name, slug, website) VALUES (?, ?, ?)`,
		name, slug, "https://example.com")
	if err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	id, _ := res.LastInsertId()
	return id
}

func upgradeInsertProduct(t *testing.T, providerID int64, name, stock, tags string,
	priceMonth, priceYear any) int64 {
	t.Helper()
	upgradeSeq++
	res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, cpu, ram_mb,
		storage_gb, disk_type, locations, price_month, price_year, currency, stock,
		buy_url, tags) VALUES (?, ?, ?, 2, 2048, 40, 'NVMe', '["Los Angeles"]', ?, ?, 'USD', ?, ?, ?)`,
		providerID, name, fmt.Sprintf("%s-%d", slugify(name), upgradeSeq),
		priceMonth, priceYear, stock, "https://example.com/cart.php?a=add&pid=1", tags)
	if err != nil {
		t.Fatalf("insert product %q: %v", name, err)
	}
	id, _ := res.LastInsertId()
	return id
}

func upgradeJSON(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("bad json %q: %v", string(body), err)
	}
	return out
}

func upgradeItemNames(t *testing.T, body []byte) []string {
	t.Helper()
	out := upgradeJSON(t, body)
	items, _ := out["items"].([]any)
	names := []string{}
	for _, it := range items {
		m, _ := it.(map[string]any)
		names = append(names, fmt.Sprint(m["name"]))
	}
	return names
}

// ---- stock events ----

func TestStockEventsRecordDedupAndList(t *testing.T) {
	openTestDB(t)
	providerID := upgradeInsertProvider(t, "RackNerd", "racknerd")
	productID := upgradeInsertProduct(t, providerID, "1GB Special", "out", `[]`, nil, 21.99)
	p := &productJSON{ID: productID, ProviderID: providerID, Name: "1GB Special",
		Locations: []string{"Los Angeles"}}

	// out -> in records restock; an immediate repeat is deduplicated.
	if n := recordProbeEvents(p, "out", "in", []string{"Los Angeles"},
		[]string{"Los Angeles", "Chicago"}); n != 1 {
		t.Fatalf("restock recorded %d events, want 1", n)
	}
	if n := recordProbeEvents(p, "out", "in", []string{"Los Angeles"},
		[]string{"Los Angeles", "Chicago"}); n != 0 {
		t.Fatalf("duplicate restock recorded %d, want 0 (60s dedup)", n)
	}
	// in -> out records soldout with qty dropping to 0.
	if n := recordProbeEvents(p, "in", "out", []string{"Los Angeles", "Chicago"}, nil); n != 1 {
		t.Fatalf("soldout recorded %d, want 1", n)
	}
	// in -> in with a new location records location + qty.
	if n := recordProbeEvents(p, "in", "in", []string{"Los Angeles"},
		[]string{"Los Angeles", "Dallas"}); n != 2 {
		t.Fatalf("location+qty recorded %d, want 2", n)
	}
	// Location count drop without additions records qty only.
	if n := recordProbeEvents(p, "in", "in", []string{"Los Angeles", "Dallas", "Miami"},
		[]string{"Los Angeles"}); n != 1 {
		t.Fatalf("qty drop recorded %d, want 1", n)
	}
	// unknown -> in is a first determination, not a restock.
	if n := recordProbeEvents(p, "unknown", "in", nil, []string{"Los Angeles"}); n != 0 {
		t.Fatalf("unknown->in recorded %d, want 0", n)
	}
	// No change, no event.
	if n := recordProbeEvents(p, "in", "in", []string{"Los Angeles"}, []string{"Los Angeles"}); n != 0 {
		t.Fatalf("unchanged recorded %d, want 0", n)
	}

	events := listStockEvents(20)
	if len(events) != 5 {
		t.Fatalf("listStockEvents = %d, want 5: %+v", len(events), events)
	}
	// Newest first, joined names/price/buy_url present.
	if events[0].EventType != "qty" || events[0].PrevQty != 3 || events[0].NewQty != 1 {
		t.Fatalf("newest event = %+v, want qty 3->1", events[0])
	}
	var restock *stockEventJSON
	for i := range events {
		if events[i].EventType == "restock" {
			restock = &events[i]
		}
	}
	if restock == nil || restock.ProviderName != "RackNerd" ||
		restock.ProductName != "1GB Special" || restock.BuyURL == nil ||
		restock.PriceYear == nil || *restock.PriceYear != 21.99 ||
		restock.PrevStock != "out" || restock.NewStock != "in" || restock.NewQty != 2 {
		t.Fatalf("restock event wrong: %+v", restock)
	}

	// Handler: limit honored and capped at 100.
	for i := 0; i < 105; i++ {
		recordStockEvent(stockEventInput{ProductID: productID, ProviderID: providerID,
			EventType: "new", NewStock: "in", Detail: fmt.Sprintf("pid=%d", 1000+i)})
	}
	rec := callAdmin(t, handleStockEvents, http.MethodGet, "/api/stock-events?limit=2", "", "")
	if got := len(upgradeJSON(t, rec.Body.Bytes())["items"].([]any)); got != 2 {
		t.Fatalf("limit=2 returned %d items", got)
	}
	rec = callAdmin(t, handleStockEvents, http.MethodGet, "/api/stock-events?limit=500", "", "")
	if got := len(upgradeJSON(t, rec.Body.Bytes())["items"].([]any)); got != 100 {
		t.Fatalf("limit=500 returned %d items, want cap 100", got)
	}

	// Home carries the recent events.
	rec = callAdmin(t, handleHome, http.MethodGet, "/api/home", "", "")
	home := upgradeJSON(t, rec.Body.Bytes())
	evs, _ := home["events"].([]any)
	if len(evs) == 0 || len(evs) > 20 {
		t.Fatalf("home events = %d, want 1..20", len(evs))
	}
}

func TestStockEventsSchemaIdempotent(t *testing.T) {
	openTestDB(t)
	// Re-running the schema (what openDB does on every start against an
	// existing database) must be a no-op, not an error.
	if _, err := db.Exec(schemaSQL); err != nil {
		t.Fatalf("schema re-run: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master
		WHERE type='index' AND name LIKE 'idx_stock_events%'`).Scan(&n); err != nil || n < 3 {
		t.Fatalf("stock_events indexes = %d, err %v", n, err)
	}
}

// ---- quick filters ----

func TestQuickFilters(t *testing.T) {
	openTestDB(t)
	providerID := upgradeInsertProvider(t, "TestHost", "testhost")
	upgradeInsertProduct(t, providerID, "CN2 GIA Pro", "in", `["CN2 GIA"]`, 9.0, nil)
	upgradeInsertProduct(t, providerID, "CN2 Basic", "out", `["CN2"]`, 8.0, nil)
	upgradeInsertProduct(t, providerID, "9929 Line VPS", "in", `["9929"]`, 8.0, nil)
	upgradeInsertProduct(t, providerID, "Cheap Yearly", "in", `[]`, 5.0, 18.0)
	upgradeInsertProduct(t, providerID, "Cheap Monthly", "in", `[]`, 1.5, nil)
	upgradeInsertProduct(t, providerID, "Pricey Plain", "in", `[]`, 30.0, 300.0)

	names := func(path string) []string {
		rec := callAdmin(t, handleProducts, http.MethodGet, path, "", "")
		return upgradeItemNames(t, rec.Body.Bytes())
	}

	if got := names("/api/products?quick=cn2"); len(got) != 2 {
		t.Fatalf("quick=cn2 = %v, want 2 CN2 products", got)
	}
	if got := names("/api/products?quick=9929"); len(got) != 1 || got[0] != "9929 Line VPS" {
		t.Fatalf("quick=9929 = %v", got)
	}
	// cheap: year<=20 (Cheap Yearly) or month<=2 (Cheap Monthly).
	if got := names("/api/products?quick=cheap"); len(got) != 2 {
		t.Fatalf("quick=cheap = %v, want 2", got)
	}
	if got := names("/api/products?quick=in"); len(got) != 5 {
		t.Fatalf("quick=in = %v, want 5 in-stock", got)
	}
	if got := names("/api/products?quick=in,cn2"); len(got) != 1 || got[0] != "CN2 GIA Pro" {
		t.Fatalf("quick=in,cn2 = %v", got)
	}
	// No score fields in product JSON anymore.
	rec := callAdmin(t, handleProducts, http.MethodGet, "/api/products", "", "")
	if strings.Contains(rec.Body.String(), `"score"`) || strings.Contains(rec.Body.String(), `"score_parts"`) {
		t.Fatalf("product JSON still carries score: %s", rec.Body.String())
	}
}

// ---- provider templates ----

func TestProviderTemplatesAndFromTemplate(t *testing.T) {
	openTestDB(t)
	token := makeAdminToken(t)

	// Admin-only.
	rec := callAdmin(t, handleAdminProviderTemplates, http.MethodGet,
		"/api/admin/provider-templates", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("templates without admin: %d", rec.Code)
	}
	rec = callAdmin(t, handleAdminProviderTemplates, http.MethodGet,
		"/api/admin/provider-templates", token, "")
	items := upgradeJSON(t, rec.Body.Bytes())["items"].([]any)
	if len(items) != 7 {
		t.Fatalf("templates = %d, want 7", len(items))
	}
	slugs := map[string]bool{}
	for _, it := range items {
		m := it.(map[string]any)
		slugs[fmt.Sprint(m["slug"])] = true
		for _, k := range []string{"name", "website", "whmcs_base", "scrape_url", "description"} {
			if fmt.Sprint(m[k]) == "" || m[k] == nil {
				t.Fatalf("template %v missing %s", m["slug"], k)
			}
		}
	}
	for _, want := range []string{"bandwagonhost", "dmit", "greencloud", "racknerd",
		"buyvm", "rabisu", "raksmart"} {
		if !slugs[want] {
			t.Fatalf("missing template %q in %v", want, slugs)
		}
	}

	// Create, then re-create: same id, existed=true, one row.
	rec = callAdmin(t, handleAdminProviderFromTemplate, http.MethodPost,
		"/api/admin/providers/from-template", token, `{"template":"racknerd"}`)
	out := upgradeJSON(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || out["created"] != true {
		t.Fatalf("from-template create: %d %s", rec.Code, rec.Body.String())
	}
	id1 := out["id"].(float64)
	rec = callAdmin(t, handleAdminProviderFromTemplate, http.MethodPost,
		"/api/admin/providers/from-template", token, `{"template":"RackNerd"}`)
	out = upgradeJSON(t, rec.Body.Bytes())
	if out["existed"] != true || out["id"].(float64) != id1 {
		t.Fatalf("from-template again: %s", rec.Body.String())
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM providers WHERE slug='racknerd'`).Scan(&n)
	if n != 1 {
		t.Fatalf("racknerd providers = %d, want 1", n)
	}
	// Chinese name resolves to BandwagonHost.
	rec = callAdmin(t, handleAdminProviderFromTemplate, http.MethodPost,
		"/api/admin/providers/from-template", token, `{"template":"搬瓦工"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("from-template 搬瓦工: %d %s", rec.Code, rec.Body.String())
	}
	// Unknown template 404s; no token 401s.
	rec = callAdmin(t, handleAdminProviderFromTemplate, http.MethodPost,
		"/api/admin/providers/from-template", token, `{"template":"nope"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown template: %d", rec.Code)
	}
	rec = callAdmin(t, handleAdminProviderFromTemplate, http.MethodPost,
		"/api/admin/providers/from-template", "", `{"template":"dmit"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("from-template without admin: %d", rec.Code)
	}
}

// ---- pid parsing / product from URL ----

func TestParseProductURL(t *testing.T) {
	cases := []struct {
		in, pid, buy string
		whmcs        bool
	}{
		{"https://my.racknerd.com/cart.php?a=add&pid=952", "952",
			"https://my.racknerd.com/cart.php?a=add&pid=952", true},
		{"https://my.racknerd.com/cart.php?pid=952&a=add&utm_source=x#frag", "952",
			"https://my.racknerd.com/cart.php?a=add&pid=952", true},
		{"https://greencloudvps.com/billing/cart.php?a=add&pid=77&billingcycle=annually", "77",
			"https://greencloudvps.com/billing/cart.php?a=add&pid=77", true},
		{"https://billing.raksmart.com/ec/price?pid=123", "123",
			"https://billing.raksmart.com/ec/price?pid=123", false},
		{"https://example.com/vps/plan-a", "",
			"https://example.com/vps/plan-a", false},
		{"https://example.com/cart.php?a=add&pid=abc", "",
			"https://example.com/cart.php?a=add&pid=abc", false},
		{"not a url", "", "", false},
		{"ftp://example.com/cart.php?a=add&pid=1", "", "", false},
	}
	for _, c := range cases {
		pid, buy, whmcs := parseProductURL(c.in)
		if pid != c.pid || buy != c.buy || whmcs != c.whmcs {
			t.Errorf("parseProductURL(%q) = %q,%q,%v want %q,%q,%v",
				c.in, pid, buy, whmcs, c.pid, c.buy, c.whmcs)
		}
	}
}

func TestAdminProductFromURL(t *testing.T) {
	openTestDB(t)
	token := makeAdminToken(t)
	providerID := upgradeInsertProvider(t, "RackNerd", "racknerd")

	body := fmt.Sprintf(`{"provider_id":%d,"url":"https://my.racknerd.com/cart.php?a=add&pid=952&utm=x"}`, providerID)
	rec := callAdmin(t, handleAdminProductFromURL, http.MethodPost,
		"/api/admin/products/from-url", token, body)
	out := upgradeJSON(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || out["created"] != true || out["pid"] != "952" ||
		out["buy_url"] != "https://my.racknerd.com/cart.php?a=add&pid=952" {
		t.Fatalf("from-url create: %d %s", rec.Code, rec.Body.String())
	}
	id1 := out["id"].(float64)

	// Same provider + same pid (different tracking params): existing.
	body = fmt.Sprintf(`{"provider_id":%d,"url":"https://my.racknerd.com/cart.php?pid=952&a=add"}`, providerID)
	rec = callAdmin(t, handleAdminProductFromURL, http.MethodPost,
		"/api/admin/products/from-url", token, body)
	out = upgradeJSON(t, rec.Body.Bytes())
	if out["existed"] != true || out["id"].(float64) != id1 {
		t.Fatalf("from-url dedup: %s", rec.Body.String())
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM products WHERE provider_id=?`, providerID).Scan(&n)
	if n != 1 {
		t.Fatalf("products = %d, want 1 after dedup", n)
	}
	// A new event was recorded for the created product.
	_ = db.QueryRow(`SELECT COUNT(*) FROM stock_events WHERE product_id=? AND event_type='new'`,
		int64(id1)).Scan(&n)
	if n != 1 {
		t.Fatalf("new events = %d, want 1", n)
	}

	// Non-WHMCS link: stored as source_url too, named from the body.
	body = fmt.Sprintf(`{"provider_id":%d,"url":"https://example.com/vps/plan-a","name":"Plan A"}`, providerID)
	rec = callAdmin(t, handleAdminProductFromURL, http.MethodPost,
		"/api/admin/products/from-url", token, body)
	out = upgradeJSON(t, rec.Body.Bytes())
	if out["created"] != true || out["pid"] != "" {
		t.Fatalf("from-url non-whmcs: %s", rec.Body.String())
	}
	var src, buy string
	_ = db.QueryRow(`SELECT COALESCE(source_url,''), COALESCE(buy_url,'') FROM products WHERE id=?`,
		int64(out["id"].(float64))).Scan(&src, &buy)
	if src != "https://example.com/vps/plan-a" || buy != src {
		t.Fatalf("non-whmcs source/buy = %q/%q", src, buy)
	}

	// Bad provider / bad URL / no admin.
	rec = callAdmin(t, handleAdminProductFromURL, http.MethodPost,
		"/api/admin/products/from-url", token,
		`{"provider_id":99999,"url":"https://example.com/x"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bad provider: %d", rec.Code)
	}
	rec = callAdmin(t, handleAdminProductFromURL, http.MethodPost,
		"/api/admin/products/from-url", token,
		fmt.Sprintf(`{"provider_id":%d,"url":":::"}`, providerID))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad url: %d %s", rec.Code, rec.Body.String())
	}
	rec = callAdmin(t, handleAdminProductFromURL, http.MethodPost,
		"/api/admin/products/from-url", "", body)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("from-url without admin: %d", rec.Code)
	}
}

func TestUpgradeRoutesRegistered(t *testing.T) {
	openTestDB(t)
	mux := http.NewServeMux()
	registerRoutes(mux)
	// Exact routes must win over /api/admin/providers/ and
	// /api/admin/products/ subtree handlers: unauthenticated calls
	// reach requireAdmin (401), not the subtree method switch (405).
	for _, path := range []string{
		"/api/admin/providers/from-template",
		"/api/admin/products/from-url",
	} {
		rec := callAdmin(t, mux.ServeHTTP, http.MethodPost, path, "",
			`{"template":"racknerd"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST %s unauthenticated: %d, want 401", path, rec.Code)
		}
	}
	rec := callAdmin(t, mux.ServeHTTP, http.MethodGet, "/api/stock-events", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stock-events: %d %s", rec.Code, rec.Body.String())
	}
	rec = callAdmin(t, mux.ServeHTTP, http.MethodGet, "/api/admin/provider-templates", "", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET provider-templates unauthenticated: %d", rec.Code)
	}
}

func TestStockEventSanitizesURLs(t *testing.T) {
	openTestDB(t)
	providerID := upgradeInsertProvider(t, "SecretHost", "secrethost")
	productID := upgradeInsertProduct(t, providerID, "Secret Plan", "in", `[]`, 1.0, nil)
	if _, err := db.Exec(`UPDATE products SET buy_url=?, source_url=? WHERE id=?`,
		"https://secrethost.example.com/cart.php?a=add&pid=5&token=TOPSECRET",
		"https://secrethost.example.com/deal?api_key=TOPSECRET", productID); err != nil {
		t.Fatal(err)
	}
	recordStockEvent(stockEventInput{ProductID: productID, ProviderID: providerID,
		EventType: "new", NewStock: "unknown",
		Detail: "https://secrethost.example.com/cart.php?a=add&pid=5&token=TOPSECRET"})
	events := listStockEvents(5)
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	ev := events[0]
	if strings.Contains(ev.Detail, "TOPSECRET") || strings.Contains(ev.Detail, "?") {
		t.Fatalf("detail leaks URL query: %q", ev.Detail)
	}
	if ev.BuyURL == nil || strings.Contains(*ev.BuyURL, "TOPSECRET") ||
		!strings.Contains(*ev.BuyURL, "pid=5") {
		t.Fatalf("buy_url not sanitized/kept: %v", ev.BuyURL)
	}
	if got := sanitizeEventDetail("see https://x.example.com/a?token=1 now"); strings.Contains(got, "token") {
		t.Fatalf("embedded URL not sanitized: %q", got)
	}
}

func TestStockEventConcurrentDedup(t *testing.T) {
	openTestDB(t)
	providerID := upgradeInsertProvider(t, "RaceHost", "racehost")
	productID := upgradeInsertProduct(t, providerID, "Race Plan", "in", `[]`, 1.0, nil)
	var wg sync.WaitGroup
	recorded := make(chan bool, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recorded <- recordStockEvent(stockEventInput{
				ProductID: productID, ProviderID: providerID,
				EventType: "restock", PrevStock: "out", NewStock: "in",
				Detail: "Los Angeles"})
		}()
	}
	wg.Wait()
	close(recorded)
	n := 0
	for ok := range recorded {
		if ok {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("concurrent dedup recorded %d, want exactly 1", n)
	}
}
