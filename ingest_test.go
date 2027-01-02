package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func letPost(t *testing.T, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/ingest/let", strings.NewReader(body))
	if token != "" {
		req.Header.Set("X-Ingest-Token", token)
	}
	rec := httptest.NewRecorder()
	handleIngestLET(rec, req)
	return rec
}

const letSample = `{"source_id":"let-12345","title":"RackNerd New Year Special","merchant":"RackNerd","product_name":"2GB KVM VPS Special","cpu":"2 vCPU","memory":"2 GB RAM","disk":"40 GB NVMe","bandwidth":"1 Gbps","traffic":"3 TB","location":"Los Angeles","price":"$21.99","price_period":"year","currency":"USD","coupon":"LET2026","buy_url":"https://my.racknerd.com/cart.php?a=add&pid=999","source_url":"https://lowendtalk.com/discussion/12345/example","virtualization":"KVM","raw_text":"2 vCPU 2GB RAM","published_at":"2026-12-31T08:00:00Z"}`

func TestIngestLETAuthAndIdempotent(t *testing.T) {
	openTestDB(t)
	// No token configured: everything rejected.
	t.Setenv("LET_INGEST_TOKEN", "")
	if rec := letPost(t, "anything", letSample); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unconfigured ingest = %d, want 401", rec.Code)
	}
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	if rec := letPost(t, "", letSample); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", rec.Code)
	}
	if rec := letPost(t, "wrong", letSample); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d, want 401", rec.Code)
	}

	rec := letPost(t, "test-token", letSample)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest = %d body %s", rec.Code, rec.Body.String())
	}
	out := upgradeJSON(t, rec.Body.Bytes())
	if out["duplicate"] != false || out["product_created"] != true || out["provider_created"] != true {
		t.Fatalf("first ingest = %v", out)
	}
	productID := int64(out["product_id"].(float64))

	p, err := getProductRowByID(productID)
	if err != nil {
		t.Fatalf("product: %v", err)
	}
	if p.CPU == nil || *p.CPU != 2 || p.RAMMB == nil || *p.RAMMB != 2048 ||
		p.StorageGB == nil || *p.StorageGB != 40 || p.TrafficGB == nil || *p.TrafficGB != 3072 {
		t.Fatalf("specs cpu=%v ram=%v disk=%v traffic=%v", p.CPU, p.RAMMB, p.StorageGB, p.TrafficGB)
	}
	if p.PriceYear == nil || *p.PriceYear != 21.99 || p.PriceMonth != nil {
		t.Fatalf("price month=%v year=%v, want year only", p.PriceMonth, p.PriceYear)
	}
	if p.Stock == nil || *p.Stock != "in" || p.PromoCode == nil || *p.PromoCode != "LET2026" {
		t.Fatalf("stock=%v promo=%v", p.Stock, p.PromoCode)
	}
	if len(p.Locations) != 1 || p.Locations[0] != "Los Angeles" {
		t.Fatalf("locations=%v", p.Locations)
	}

	events := listStockEvents(10)
	if len(events) != 1 || events[0].EventType != "let_offer" || events[0].Source != "LowEndTalk" {
		t.Fatalf("events=%+v", events)
	}
	if events[0].SourceURL == nil || !strings.Contains(*events[0].SourceURL, "lowendtalk.com") {
		t.Fatalf("event source_url=%v", events[0].SourceURL)
	}

	// Same source_id again: duplicate, no second event/product.
	rec = letPost(t, "test-token", letSample)
	out = upgradeJSON(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || out["duplicate"] != true ||
		int64(out["product_id"].(float64)) != productID {
		t.Fatalf("repeat ingest = %d %v", rec.Code, out)
	}
	if n := len(listStockEvents(10)); n != 1 {
		t.Fatalf("events after repeat = %d, want 1", n)
	}
	var products int
	_ = db.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&products)
	if products != 1 {
		t.Fatalf("products = %d, want 1", products)
	}

	// New source_id, same source_url: same product, new event.
	again := strings.Replace(letSample, "let-12345", "let-12346", 1)
	rec = letPost(t, "test-token", again)
	out = upgradeJSON(t, rec.Body.Bytes())
	if out["duplicate"] != false || out["product_created"] != false ||
		int64(out["product_id"].(float64)) != productID {
		t.Fatalf("same source_url ingest = %v", out)
	}
	if n := len(listStockEvents(10)); n != 2 {
		t.Fatalf("events after new post = %d, want 2", n)
	}
}

func TestIngestLETSettingTokenAndQuarterly(t *testing.T) {
	openTestDB(t)
	t.Setenv("LET_INGEST_TOKEN", "")
	setSetting("let_ingest_token", "setting-token")
	body := `{"source_id":777,"merchant":"ExampleHost","product_name":"Starter","cpu":1,"memory":"512 MB","disk":"10 GB SSD","traffic":"unlimited","price":9,"price_period":"quarterly","buy_url":"https://examplehost.com/order","source_url":"https://lowendtalk.com/discussion/777/x"}`
	rec := letPost(t, "setting-token", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("setting-token ingest = %d %s", rec.Code, rec.Body.String())
	}
	out := upgradeJSON(t, rec.Body.Bytes())
	p, err := getProductRowByID(int64(out["product_id"].(float64)))
	if err != nil {
		t.Fatal(err)
	}
	if p.PriceMonth == nil || *p.PriceMonth != 3 || p.PriceYear != nil {
		t.Fatalf("quarterly price month=%v year=%v, want 3/nil", p.PriceMonth, p.PriceYear)
	}
	if p.OriginalPrice == nil || *p.OriginalPrice != 9 ||
		p.OriginalPeriod == nil || *p.OriginalPeriod != "quarter" {
		t.Fatalf("original price=%v period=%v", p.OriginalPrice, p.OriginalPeriod)
	}
	if !p.TrafficUnlimited || p.RAMMB == nil || *p.RAMMB != 512 {
		t.Fatalf("traffic_unlimited=%v ram=%v", p.TrafficUnlimited, p.RAMMB)
	}
	// Validation.
	if rec := letPost(t, "setting-token", `{"merchant":"X","product_name":"Y"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing source_id = %d, want 400", rec.Code)
	}
}

func TestStockEventsMigrationAddsLetOffer(t *testing.T) {
	openTestDB(t)
	// Simulate a pre-let_offer database, then re-run openDB's migration.
	if _, err := db.Exec(`DROP TABLE let_ingests`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DROP TABLE stock_events`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE stock_events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		product_id INTEGER NOT NULL, provider_id INTEGER NOT NULL,
		event_type TEXT NOT NULL CHECK (event_type IN ('restock','soldout','location','qty','new')),
		prev_stock TEXT DEFAULT '', new_stock TEXT DEFAULT '',
		prev_qty INTEGER DEFAULT 0, new_qty INTEGER DEFAULT 0,
		locations TEXT DEFAULT '[]', detail TEXT DEFAULT '',
		created_at TEXT DEFAULT (datetime('now')))`); err != nil {
		t.Fatal(err)
	}
	providerID := upgradeInsertProvider(t, "MigHost", "mighost")
	productID := upgradeInsertProduct(t, providerID, "Mig Plan", "in", `[]`, 1.0, nil)
	if _, err := db.Exec(`INSERT INTO stock_events(product_id, provider_id, event_type, detail)
		VALUES (?, ?, 'restock', 'Los Angeles')`, productID, providerID); err != nil {
		t.Fatal(err)
	}
	if err := migrateStockEventsLetOffer(); err != nil {
		t.Fatalf("migration: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO stock_events(product_id, provider_id, event_type, detail)
		VALUES (?, ?, 'let_offer', 'LET post')`, productID, providerID); err != nil {
		t.Fatalf("let_offer insert after migration: %v", err)
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM stock_events`).Scan(&n)
	if n != 2 {
		t.Fatalf("events after migration = %d, want 2 (old row preserved)", n)
	}
}

func TestIngestWebhookGenericSource(t *testing.T) {
	openTestDB(t)
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	body := `{"source":"ExampleSite","source_id":"42","merchant":"ExampleHost","product_name":"Starter","price":9,"price_period":"year","buy_url":"https://examplehost.com/order","source_url":"https://example.com/deal/42"}`
	post := func(auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/ingest/webhook", strings.NewReader(body))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		rec := httptest.NewRecorder()
		handleIngestWebhook(rec, req)
		return rec
	}
	if rec := post("Bearer wrong"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong bearer = %d, want 401", rec.Code)
	}
	rec := post("Bearer test-token")
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook ingest = %d body %s", rec.Code, rec.Body.String())
	}
	if out := upgradeJSON(t, rec.Body.Bytes()); out["source"] != "ExampleSite" || out["duplicate"] != false {
		t.Fatalf("webhook ingest = %v", out)
	}
	// Same source + source_id again: duplicate, no second event.
	if rec := post("Bearer test-token"); rec.Code != http.StatusOK {
		t.Fatalf("webhook repeat = %d", rec.Code)
	} else if out := upgradeJSON(t, rec.Body.Bytes()); out["duplicate"] != true {
		t.Fatalf("webhook repeat = %v, want duplicate", out)
	}
	events := listStockEvents(10)
	if len(events) != 1 || events[0].Source != "ExampleSite" {
		t.Fatalf("events = %+v, want one ExampleSite event", events)
	}
}

func TestStreamLETOffers(t *testing.T) {
	openTestDB(t)
	var gotToken, gotSince, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("X-Ingest-Token")
		gotSince = r.URL.Query().Get("since")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		_, _ = w.Write([]byte(": connected\n\n"))
		fl.Flush()
		_, _ = w.Write([]byte("id: 5\nevent: offer\ndata: {\"source\":\"LowEndTalk\",\"source_id\":\"777\",\"merchant\":\"ExampleHost\",\"product_name\":\"Starter\",\"price\":\"9\",\"price_period\":\"year\",\"buy_url\":\"https://examplehost.com/order\",\"source_url\":\"https://lowendtalk.com/discussion/777/x\",\"seq\":5}\n\n"))
		fl.Flush()
	}))
	defer srv.Close()
	t.Setenv("LET_INGEST_TOKEN", "")
	setSetting("let_domain", srv.URL)
	setSetting("let_ingest_token", "stream-token")
	n, err := streamLETOffersOnce(context.Background(), srv.Client())
	if err != nil || n != 1 {
		t.Fatalf("stream = %d, %v", n, err)
	}
	if gotToken != "stream-token" || gotSince != "0" || gotPath != "/api/offers/stream" {
		t.Fatalf("stream request token/since/path = %q/%q/%q", gotToken, gotSince, gotPath)
	}
	if v, _ := getSettingString("let_pull_cursor"); v != srv.URL+"|5" {
		t.Fatalf("cursor = %q", v)
	}
	events := listStockEvents(10)
	if len(events) != 1 || events[0].Source != "LowEndTalk" {
		t.Fatalf("events = %+v", events)
	}
	// Reconnect sends the stored cursor so missed offers replay.
	if _, err := streamLETOffersOnce(context.Background(), srv.Client()); err != nil {
		t.Fatal(err)
	}
	if gotSince != "5" {
		t.Fatalf("reconnect since = %q, want 5", gotSince)
	}
}

// LET offers start in stock even without a buy link; without a buy
// link they are not probed (the LET post is never probed).
func TestLETOfferNoBuyLinkStaysInUnprobed(t *testing.T) {
	openTestDB(t)
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	// No buy_url at all.
	body := `{"source_id":"let-nobuy","merchant":"ExampleHost","product_name":"Deal","price":"$9","price_period":"year","source_url":"https://lowendtalk.com/discussion/999/x"}`
	rec := letPost(t, "test-token", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest = %d %s", rec.Code, rec.Body.String())
	}
	out := upgradeJSON(t, rec.Body.Bytes())
	id := int64(out["product_id"].(float64))
	p, err := getProductRowByID(id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Stock == nil || *p.Stock != "in" {
		t.Fatalf("LET offer without buy link stock=%v, want in", p.Stock)
	}
	if !isLETOfferProduct(p) {
		t.Fatalf("LET offer not tagged LET: %v", p.Tags)
	}
	// No buy link: probe is a no-op, stock stays in.
	before := ""
	_ = db.QueryRow(`SELECT updated_at FROM products WHERE id=?`, id).Scan(&before)
	if c, n := applyStockProbe(p); c != 0 || n != 0 {
		t.Fatalf("applyStockProbe(LET) = %d,%d want 0,0", c, n)
	}
	p2, _ := getProductRowByID(id)
	if p2.Stock == nil || *p2.Stock != "in" {
		t.Fatalf("stock after probe = %v, want in", p2.Stock)
	}
	// A monitored (non-LET) product is not classified as LET.
	if isLETOfferProduct(&productJSON{Tags: []string{"CN2"}}) {
		t.Fatal("non-LET product classified as LET")
	}
}

// No startup correction: a LET offer the probe judged out stays
// out across restarts (it is re-probed, not blanket-reset).
func TestLETOfferOutSurvivesReopen(t *testing.T) {
	openTestDB(t)
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	rec := letPost(t, "test-token", letSample)
	out := upgradeJSON(t, rec.Body.Bytes())
	letID := int64(out["product_id"].(float64))
	// Simulate the old probe flipping it out, plus a monitored
	// plan that is genuinely out.
	_, _ = db.Exec(`UPDATE products SET stock='out' WHERE id=?`, letID)
	res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, stock, tags)
		VALUES (?, 'Monitored', 'monitored', 'out', '[]')`, int64(out["provider_id"].(float64)))
	if err != nil {
		t.Fatal(err)
	}
	monID, _ := res.LastInsertId()
	if err := openDB(dbFilePath); err != nil {
		t.Fatal(err)
	}
	var letStock, monStock string
	_ = db.QueryRow(`SELECT stock FROM products WHERE id=?`, letID).Scan(&letStock)
	_ = db.QueryRow(`SELECT stock FROM products WHERE id=?`, monID).Scan(&monStock)
	if letStock != "out" {
		t.Fatalf("LET stock after reopen = %q, want out (probe re-judges)", letStock)
	}
	if monStock != "out" {
		t.Fatalf("monitored stock after reopen = %q, want out (untouched)", monStock)
	}
}

// Strict LET verdict: only definitive sold-out evidence flips out;
// weak words / shared-page ambiguity / blocked keep current stock.
func TestClassifyLETOfferPageStrict(t *testing.T) {
	cases := []struct {
		name           string
		html           string
		conf, specific bool
		wantStock      string
		wantStatus     string
	}{
		{"shared page sold-out sibling + buyable plans stays unknown",
			`<html><body><div>Plan A Out of Stock</div><div>Plan B <a href="/cart.php?a=add&pid=2">Order Now</a></div></body></html>`,
			false, false, "", "fail"},
		{"shared page definitive out, nothing buyable",
			`<html><body><h1>Special</h1><p>Out of Stock</p></body></html>`,
			false, false, "out", "ok"},
		{"weak unavailable only keeps stock",
			`<html><body><p>Some locations unavailable</p><footer>unavailable</footer></body></html>`,
			false, false, "", "fail"},
		{"aff landing generic page no signal keeps stock",
			`<html><body><h1>Welcome</h1><p>Cloud servers worldwide</p></body></html>`,
			false, false, "", "fail"},
		{"buyable evidence is in",
			`<html><body><a href="/checkout">Order Now</a></body></html>`,
			false, false, "in", "ok"},
		{"notify-me control, nothing buyable, is out",
			`<html><body><button>Notify Me</button></body></html>`,
			false, false, "out", "ok"},
		{"challenge is need_verify",
			`<html><body>Just a moment... _cf_chl_opt</body></html>`,
			false, false, "", "need_verify"},
		{"WHMCS product page definitive out wins over config form",
			`<html><body><p>Out of Stock</p><form action="cart.php?a=confproduct"><select name="configoption[1]"></select></form><p>Configure Product</p></body></html>`,
			false, true, "out", "ok"},
		{"WHMCS confproduct redirect is in",
			`<html><body><p>Configure Product</p></body></html>`,
			true, true, "in", "ok"},
		{"WHMCS weak unavailable only keeps stock",
			`<html><body><p>Location unavailable</p></body></html>`,
			false, true, "", "fail"},
	}
	for _, c := range cases {
		stock, status, _ := classifyLETOfferPage(c.html, c.conf, c.specific)
		if stock != c.wantStock || status != c.wantStatus {
			t.Errorf("%s: got %q/%q want %q/%q", c.name, stock, status, c.wantStock, c.wantStatus)
		}
	}
	// No buy link: never probed.
	if stock, _ := probeLETOfferStock("Deal", ""); stock != "" {
		t.Errorf("probeLETOfferStock no buy link = %q, want unknown", stock)
	}
}

// Disabled provider: products hidden storefront-wide + probe skipped,
// delisted flag untouched; re-enabling restores (delisted stays hidden
// from in-stock counts as before).
func TestDisabledProviderHidesProductsAndStopsProbe(t *testing.T) {
	openTestDB(t)
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	rec := letPost(t, "test-token", letSample)
	out := upgradeJSON(t, rec.Body.Bytes())
	providerID := int64(out["provider_id"].(float64))
	productID := int64(out["product_id"].(float64))
	// A delisted sibling under the same provider.
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, stock, delisted, tags)
		VALUES (?, 'Delisted Plan', 'delisted-plan', 'in', 1, '[]')`, providerID); err != nil {
		t.Fatal(err)
	}
	productTotal := func() float64 {
		req := httptest.NewRequest(http.MethodGet, "/api/products?limit=100", nil)
		r := httptest.NewRecorder()
		handleProducts(r, req)
		return upgradeJSON(t, r.Body.Bytes())["total"].(float64)
	}
	if got := productTotal(); got != 2 {
		t.Fatalf("enabled total = %v, want 2", got)
	}
	if _, err := db.Exec(`UPDATE providers SET enabled = 0 WHERE id = ?`, providerID); err != nil {
		t.Fatal(err)
	}
	if got := productTotal(); got != 0 {
		t.Fatalf("disabled total = %v, want 0", got)
	}
	// Stats exclude disabled provider products.
	req := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	r := httptest.NewRecorder()
	handleStats(r, req)
	stats := upgradeJSON(t, r.Body.Bytes())
	if stats["totalProducts"].(float64) != 0 || stats["inStock"].(float64) != 0 {
		t.Fatalf("disabled stats = %v, want 0/0", stats)
	}
	// Detail 404, events hidden, probe no-op (stock/check untouched).
	req = httptest.NewRequest(http.MethodGet, "/api/products/"+strconv.FormatInt(productID, 10), nil)
	r = httptest.NewRecorder()
	handleProductDetail(r, req)
	if r.Code != http.StatusNotFound {
		t.Fatalf("disabled detail = %d, want 404", r.Code)
	}
	if evs := listStockEvents(20); len(evs) != 0 {
		t.Fatalf("disabled events = %d, want 0", len(evs))
	}
	p, _ := getProductRowByID(productID)
	before := ""
	_ = db.QueryRow(`SELECT updated_at FROM products WHERE id=?`, productID).Scan(&before)
	if c, n := applyStockProbe(p); c != 0 || n != 0 {
		t.Fatalf("probe disabled provider = %d,%d want 0,0", c, n)
	}
	after := ""
	_ = db.QueryRow(`SELECT updated_at FROM products WHERE id=?`, productID).Scan(&after)
	if after != before {
		t.Fatal("probe touched check time of disabled provider product")
	}
	// LET push while disabled: stored, provider stays disabled, hidden.
	body := `{"source_id":"let-while-disabled","merchant":"RackNerd","product_name":"New Deal","price":"$9","price_period":"year","source_url":"https://lowendtalk.com/discussion/1/x"}`
	if rec := letPost(t, "test-token", body); rec.Code != http.StatusOK {
		t.Fatalf("ingest while disabled = %d", rec.Code)
	}
	var enabled int
	_ = db.QueryRow(`SELECT enabled FROM providers WHERE id=?`, providerID).Scan(&enabled)
	if enabled != 0 {
		t.Fatal("ingest re-enabled disabled provider")
	}
	if got := productTotal(); got != 0 {
		t.Fatalf("disabled total after ingest = %v, want 0", got)
	}
	// Re-enable: everything restored, delisted sibling still delisted.
	if _, err := db.Exec(`UPDATE providers SET enabled = 1 WHERE id = ?`, providerID); err != nil {
		t.Fatal(err)
	}
	if got := productTotal(); got != 3 {
		t.Fatalf("re-enabled total = %v, want 3", got)
	}
	var delisted int
	_ = db.QueryRow(`SELECT delisted FROM products WHERE slug='delisted-plan'`).Scan(&delisted)
	if delisted != 1 {
		t.Fatal("delisted flag changed by provider toggle")
	}
}

func TestIngestLETIPCounts(t *testing.T) {
	openTestDB(t)
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	body := strings.Replace(letSample, `"source_id":"let-12345"`, `"source_id":"let-ip-1","ipv4":1,"ipv6":1`, 1)
	rec := letPost(t, "test-token", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("ingest = %d %s", rec.Code, rec.Body.String())
	}
	pid := int64(upgradeJSON(t, rec.Body.Bytes())["product_id"].(float64))
	p, _ := getProductRowByID(pid)
	if p.IPv4 == nil || *p.IPv4 != 1 || p.IPv6 == nil || *p.IPv6 != 1 {
		t.Fatalf("ip counts v4=%v v6=%v", p.IPv4, p.IPv6)
	}
	// Absent fields must not overwrite; explicit 0 clears.
	rec = letPost(t, "test-token", strings.Replace(letSample, `"source_id":"let-12345"`, `"source_id":"let-ip-1"`, 1))
	if rec.Code != http.StatusOK {
		t.Fatalf("re-ingest = %d", rec.Code)
	}
	p, _ = getProductRowByID(pid)
	if p.IPv6 == nil || *p.IPv6 != 1 {
		t.Fatalf("absent ipv6 overwrote: %v", p.IPv6)
	}
	rec = letPost(t, "test-token", strings.Replace(letSample, `"source_id":"let-12345"`, `"source_id":"let-ip-1","ipv6":0`, 1))
	if rec.Code != http.StatusOK {
		t.Fatalf("zero ingest = %d", rec.Code)
	}
	p, _ = getProductRowByID(pid)
	if p.IPv6 == nil || *p.IPv6 != 0 {
		t.Fatalf("explicit 0 not applied: %v", p.IPv6)
	}
}
