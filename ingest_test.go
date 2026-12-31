package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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

func resetIngestAuthFails() {
	ingestAuthFails.Lock()
	ingestAuthFails.byIP = map[string][]time.Time{}
	ingestAuthFails.Unlock()
}

func TestIngestSourceIsolationAndValidation(t *testing.T) {
	openTestDB(t)
	resetIngestAuthFails()
	defer resetIngestAuthFails()
	// Per-source tokens: strict, shared token stops working.
	t.Setenv("LET_INGEST_TOKEN", "shared-token")
	t.Setenv("LET_INGEST_TOKENS", `{"LowEndTalk":"let-token","ExampleSite":"site-token"}`)
	if rec := letPost(t, "shared-token", letSample); rec.Code != http.StatusUnauthorized {
		t.Fatalf("shared token in per-source mode = %d, want 401", rec.Code)
	}
	if rec := letPost(t, "site-token", letSample); rec.Code != http.StatusUnauthorized {
		t.Fatalf("other source token on LET = %d, want 401", rec.Code)
	}
	if rec := letPost(t, "let-token", letSample); rec.Code != http.StatusOK {
		t.Fatalf("LET own token = %d %s", rec.Code, rec.Body.String())
	}
	// LET endpoint rejects payloads claiming another source.
	claim := strings.Replace(letSample, `"source_id"`, `"source":"ExampleSite","source_id"`, 1)
	claim = strings.Replace(claim, "let-12345", "let-99999", 1)
	if rec := letPost(t, "let-token", claim); rec.Code != http.StatusForbidden {
		t.Fatalf("source claim mismatch = %d, want 403", rec.Code)
	}
	// Oversized field rejected before write.
	long := strings.Replace(letSample, `"RackNerd"`, `"`+strings.Repeat("x", 201)+`"`, 1)
	long = strings.Replace(long, "let-12345", "let-88888", 1)
	if rec := letPost(t, "let-token", long); rec.Code != http.StatusBadRequest {
		t.Fatalf("oversized merchant = %d, want 400", rec.Code)
	}
}

func TestIngestMerchantDomainAndProductScope(t *testing.T) {
	openTestDB(t)
	resetIngestAuthFails()
	defer resetIngestAuthFails()
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	t.Setenv("LET_INGEST_TOKENS", "")
	if rec := letPost(t, "test-token", letSample); rec.Code != http.StatusOK {
		t.Fatalf("seed ingest = %d %s", rec.Code, rec.Body.String())
	}
	// Same merchant name, buy link on an unrelated domain: conflict,
	// not silently attached to RackNerd.
	bad := strings.Replace(letSample, "let-12345", "let-20001", 1)
	bad = strings.Replace(bad, "https://my.racknerd.com/cart.php?a=add&pid=999",
		"https://evil.example.com/cart.php?a=add&pid=1", 1)
	if rec := letPost(t, "test-token", bad); rec.Code != http.StatusConflict {
		t.Fatalf("merchant domain mismatch = %d %s, want 409", rec.Code, rec.Body.String())
	}
	// Another merchant reusing RackNerd's source_url must not rewrite
	// RackNerd's product: it gets its own product under its provider.
	other := strings.Replace(letSample, "let-12345", "let-20002", 1)
	other = strings.Replace(other, `"merchant":"RackNerd"`, `"merchant":"OtherHost"`, 1)
	other = strings.Replace(other, "https://my.racknerd.com/cart.php?a=add&pid=999",
		"https://otherhost.example.com/order", 1)
	other = strings.Replace(other, `"product_name":"2GB KVM VPS Special"`,
		`"product_name":"Hijack Attempt"`, 1)
	rec := letPost(t, "test-token", other)
	if rec.Code != http.StatusOK {
		t.Fatalf("other merchant ingest = %d %s", rec.Code, rec.Body.String())
	}
	out := upgradeJSON(t, rec.Body.Bytes())
	if out["product_created"] != true {
		t.Fatalf("other merchant reused product: %v", out)
	}
	var name string
	if err := db.QueryRow(`SELECT name FROM products WHERE source_url LIKE '%lowendtalk%' AND name='2GB KVM VPS Special'`).Scan(&name); err != nil {
		t.Fatalf("original product rewritten or gone: %v", err)
	}
}

func TestIngestQuotaAndAuthRateLimit(t *testing.T) {
	openTestDB(t)
	resetIngestAuthFails()
	defer resetIngestAuthFails()
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	t.Setenv("LET_INGEST_TOKENS", "")
	t.Setenv("INGEST_MAX_PER_HOUR", "1")
	if rec := letPost(t, "test-token", letSample); rec.Code != http.StatusOK {
		t.Fatalf("first ingest = %d", rec.Code)
	}
	second := strings.Replace(letSample, "let-12345", "let-30001", 1)
	if rec := letPost(t, "test-token", second); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("quota second ingest = %d, want 429", rec.Code)
	}
	// Replay of the same id is free even at quota.
	if rec := letPost(t, "test-token", letSample); rec.Code != http.StatusOK {
		t.Fatalf("quota replay = %d, want 200", rec.Code)
	}
	// Auth failures rate-limit the IP.
	for i := 0; i < ingestAuthFailLimit; i++ {
		letPost(t, "wrong", letSample)
	}
	if rec := letPost(t, "test-token", letSample); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("after auth failures = %d, want 429", rec.Code)
	}
}
