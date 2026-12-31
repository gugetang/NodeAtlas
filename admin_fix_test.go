package main

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Regression tests for the admin/notify hardening pass: transactional
// scrape apply with empty-value preservation, notification
// dedup/cooldown/retry, price/name validation, product pagination,
// backup/restore guards and stock-check rotation. Test data only.

func applyCall(t *testing.T, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	return callTagsHandler(t, handleAdminScrapeApply, http.MethodPost, "/api/admin/scrape/apply", token, body)
}

func seedProvider(t *testing.T, id int64, name, slug, website string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO providers(id, name, slug, website, verified) VALUES (?, ?, ?, ?, 1)`,
		id, name, slug, website); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
}

// A scrape that omits tags/locations, reports ipv4/ipv6 as 0 and has no
// currency must not wipe curated values; invalid stock normalizes to
// unknown; a negative price is rejected; a non-full apply delists
// nothing; the same product twice in one payload stays one row.
func TestApplyPreservesManualValues(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	seedProvider(t, 1, "Acme", "acme", "https://acme.example/")
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, currency, stock,
		ipv4, ipv6, tags, locations, source_url)
		VALUES (1, 'Plan A', 'plan-a', 10, 'EUR', 'out', 2, 1, '["manual"]', '["Tokyo"]', 'https://acme.example/a')`); err != nil {
		t.Fatalf("seed product: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, currency, stock)
		VALUES (1, 'Plan B', 'plan-b', 20, 'USD', 'in')`); err != nil {
		t.Fatalf("seed product B: %v", err)
	}

	body := `{"provider":{"name":"Acme","website":"https://acme.example/"},"full":false,"products":[
		{"name":"Plan A","price_month":10,"stock":"weird","source_url":"https://acme.example/a"},
		{"name":"Plan A","price_month":10,"stock":"weird","source_url":"https://acme.example/a"},
		{"name":"Plan Neg","price_month":-5,"currency":"USD","stock":"in"},
		{"name":"Plan C","price_month":30,"stock":"","source_url":"https://acme.example/c"}
	]}`
	rec := applyCall(t, token, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply status %d: %s", rec.Code, rec.Body.String())
	}
	out := tagsJSON(t, rec)
	if out["inserted"] != float64(1) || out["skipped"] != float64(2) || out["delisted"] != float64(0) {
		t.Fatalf("counts = %v, want inserted 1 skipped 2 (dup + negative) delisted 0", out)
	}

	var currency, stock, tags, locations string
	var ipv4, ipv6 int64
	var delisted int
	if err := db.QueryRow(`SELECT currency, stock, tags, locations, ipv4, ipv6, delisted
		FROM products WHERE name = 'Plan A'`).Scan(&currency, &stock, &tags, &locations, &ipv4, &ipv6, &delisted); err != nil {
		t.Fatalf("read Plan A: %v", err)
	}
	if currency != "EUR" || tags != `["manual"]` || locations != `["Tokyo"]` || ipv4 != 2 || ipv6 != 1 {
		t.Errorf("manual values overwritten: currency=%q tags=%s locations=%s ipv4=%d ipv6=%d",
			currency, tags, locations, ipv4, ipv6)
	}
	if stock != "unknown" {
		t.Errorf("invalid stock = %q, want unknown", stock)
	}
	if err := db.QueryRow(`SELECT delisted FROM products WHERE name = 'Plan B'`).Scan(&delisted); err != nil || delisted != 0 {
		t.Errorf("non-full apply delisted Plan B: delisted=%d err=%v", delisted, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM products WHERE name IN ('Plan A', 'Plan Neg')`).Scan(&n); err != nil || n != 1 {
		t.Errorf("Plan A/Neg rows = %d (err %v), want exactly 1 (no dup, negative rejected)", n, err)
	}
	var cStock, cCurrency string
	if err := db.QueryRow(`SELECT stock, currency FROM products WHERE name = 'Plan C'`).Scan(&cStock, &cCurrency); err != nil {
		t.Fatalf("read Plan C: %v", err)
	}
	if cStock != "unknown" || cCurrency != "USD" {
		t.Errorf("Plan C stock/currency = %q/%q, want unknown/USD", cStock, cCurrency)
	}
}

// One failing row rolls the whole apply back: neither the provider nor
// the earlier good product may survive.
func TestApplyRollsBackOnError(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	if _, err := db.Exec(`CREATE TRIGGER fail_boom BEFORE INSERT ON products
		WHEN NEW.name = 'Boom' BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	body := `{"provider":{"name":"NewCo","website":"https://newco.example/"},"full":true,"products":[
		{"name":"Good","price_month":5,"currency":"USD","stock":"in"},
		{"name":"Boom","price_month":6,"currency":"USD","stock":"in"}
	]}`
	rec := applyCall(t, token, body)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("apply status %d, want 500: %s", rec.Code, rec.Body.String())
	}
	var providers, products int
	if err := db.QueryRow(`SELECT COUNT(*) FROM providers WHERE slug = 'newco'`).Scan(&providers); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM products`).Scan(&products); err != nil {
		t.Fatal(err)
	}
	if providers != 0 || products != 0 {
		t.Errorf("rollback failed: providers=%d products=%d, want 0/0", providers, products)
	}
}

// Notification dedup: pending_config is recorded once, a recent "sent"
// suppresses re-sends (duplicate), failed sends respect backoff and
// are retried once it expires.
func TestNotifyDedupCooldownAndRetry(t *testing.T) {
	openTestDB(t)
	t.Setenv("SMTP_HOST", "")
	t.Setenv("TG_BOT_TOKEN", "")
	seedProvider(t, 1, "Acme", "acme", "https://acme.example/")
	res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, currency, stock)
		VALUES (1, 'Plan A', 'plan-a', 10, 'USD', 'in')`)
	if err != nil {
		t.Fatal(err)
	}
	productID, _ := res.LastInsertId()
	res, err = db.Exec(`INSERT INTO users(email, password_hash, name, email_verified)
		VALUES ('sub@test.local', 'x', 'Sub', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, _ := res.LastInsertId()
	user, err := getUserByID(userID)
	if err != nil {
		t.Fatal(err)
	}
	product, err := loadProductForNotify(productID)
	if err != nil {
		t.Fatal(err)
	}

	// No SMTP configured: pending_config, recorded exactly once.
	for i := 0; i < 2; i++ {
		outs := notifySubscriber(user, product)
		if len(outs) != 1 || outs[0].Status != "pending_config" {
			t.Fatalf("notify %d = %+v, want one pending_config", i, outs)
		}
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND channel = 'email'`,
		userID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("notification rows = %d (err %v), want 1", rows, err)
	}

	// Configure an unreachable SMTP server: retry attempts and fails.
	setSetting("smtp_host", "127.0.0.1")
	setSetting("smtp_port", "1")
	if sent := retryPendingNotifications(); sent != 0 {
		t.Fatalf("retry sent %d, want 0 (SMTP unreachable)", sent)
	}
	var status string
	var attempts int
	if err := db.QueryRow(`SELECT status, attempts FROM notification_dedup WHERE user_id = ?`,
		userID).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || attempts != 1 {
		t.Fatalf("dedup after failed retry = %s/%d, want failed/1", status, attempts)
	}
	// Backoff: an immediate retry must not attempt again.
	_ = retryPendingNotifications()
	if err := db.QueryRow(`SELECT attempts FROM notification_dedup WHERE user_id = ?`,
		userID).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatalf("attempts after backoff retry = %d (err %v), want 1", attempts, err)
	}
	// After backoff expires the retry runs again.
	if _, err := db.Exec(`UPDATE notification_dedup
		SET last_attempt_at = datetime('now', '-11 minutes') WHERE user_id = ?`, userID); err != nil {
		t.Fatal(err)
	}
	_ = retryPendingNotifications()
	if err := db.QueryRow(`SELECT attempts FROM notification_dedup WHERE user_id = ?`,
		userID).Scan(&attempts); err != nil || attempts != 2 {
		t.Fatalf("attempts after expired-backoff retry = %d (err %v), want 2", attempts, err)
	}

	// Cooldown: a recent successful send suppresses the next notify
	// even though SMTP would now be attempted (and fail).
	if _, err := db.Exec(`UPDATE notification_dedup
		SET status = 'sent', updated_at = datetime('now') WHERE user_id = ?`, userID); err != nil {
		t.Fatal(err)
	}
	outs := notifySubscriber(user, product)
	if len(outs) != 1 || outs[0].Status != "duplicate" {
		t.Fatalf("notify inside cooldown = %+v, want duplicate", outs)
	}
}

// Manual product create/update validation: negative/Inf prices and an
// empty name are rejected; invalid stock normalizes instead of
// tripping the CHECK constraint.
func TestAdminProductValidation(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	seedProvider(t, 1, "Acme", "acme", "https://acme.example/")

	for _, body := range []string{
		`{"provider_id":1,"name":"Neg","price_month":"-5"}`,
		`{"provider_id":1,"name":"Inf","price_month":"Inf"}`,
		`{"provider_id":1,"name":"NaN","price_year":"NaN"}`,
		`{"provider_id":1,"name":"  ","price_month":5}`,
	} {
		rec := callTagsHandler(t, handleAdminProductCreate, http.MethodPost, "/api/admin/products", token, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("create %s: status %d, want 400: %s", body, rec.Code, rec.Body.String())
		}
	}
	rec := callTagsHandler(t, handleAdminProductCreate, http.MethodPost, "/api/admin/products", token,
		`{"provider_id":1,"name":"Good","price_month":5,"stock":"bogus"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("create good: status %d: %s", rec.Code, rec.Body.String())
	}
	id := int64(tagsJSON(t, rec)["id"].(float64))
	var stock string
	if err := db.QueryRow(`SELECT stock FROM products WHERE id = ?`, id).Scan(&stock); err != nil || stock != "unknown" {
		t.Errorf("stock = %q (err %v), want unknown", stock, err)
	}

	path := "/api/admin/products/" + strconv.FormatInt(id, 10)
	for _, body := range []string{
		`{"name":""}`,
		`{"name":"   "}`,
		`{"price_month":-1}`,
		`{"original_price":"Inf"}`,
	} {
		rec := callTagsHandler(t, handleAdminProductUpdate, http.MethodPut, path, token, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("update %s: status %d, want 400: %s", body, rec.Code, rec.Body.String())
		}
	}
	// Deleting a missing product/provider is a 404, not a silent ok.
	rec = callTagsHandler(t, handleAdminProductDelete, http.MethodDelete, "/api/admin/products/99999", token, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("delete missing product: status %d, want 404", rec.Code)
	}
	rec = callTagsHandler(t, handleAdminProviderDelete, http.MethodDelete, "/api/admin/providers/99999", token, "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("delete missing provider: status %d, want 404", rec.Code)
	}
}

// Admin product list pagination keeps items and adds total/page.
func TestAdminProductsPagination(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	seedProvider(t, 1, "Acme", "acme", "https://acme.example/")
	for i := 0; i < 5; i++ {
		if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month)
			VALUES (1, ?, ?, 5)`, "Plan "+strconv.Itoa(i), "plan-"+strconv.Itoa(i)); err != nil {
			t.Fatal(err)
		}
	}
	rec := callTagsHandler(t, handleAdminProductsList, http.MethodGet,
		"/api/admin/products?page=2&page_size=2", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list status %d: %s", rec.Code, rec.Body.String())
	}
	out := tagsJSON(t, rec)
	items, _ := out["items"].([]any)
	if len(items) != 2 || out["total"] != float64(5) || out["page"] != float64(2) || out["page_size"] != float64(2) {
		t.Fatalf("page 2 = items %d total %v page %v size %v, want 2/5/2/2",
			len(items), out["total"], out["page"], out["page_size"])
	}
	rec = callTagsHandler(t, handleAdminProductsList, http.MethodGet, "/api/admin/products", token, "")
	out = tagsJSON(t, rec)
	items, _ = out["items"].([]any)
	if len(items) != 5 || out["total"] != float64(5) {
		t.Fatalf("default list = items %d total %v, want 5/5", len(items), out["total"])
	}
	rec = callTagsHandler(t, handleAdminProductsList, http.MethodGet,
		"/api/admin/products?page=99&page_size=2", token, "")
	out = tagsJSON(t, rec)
	items, _ = out["items"].([]any)
	if len(items) != 0 || out["total"] != float64(5) {
		t.Fatalf("page 99 = items %d total %v, want 0/5", len(items), out["total"])
	}
}

// Backup downloads a valid DB snapshot and leaves no temp files;
// restore rejects a non-DB upload without touching the live DB.
func TestAdminBackupRestoreGuards(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	seedProvider(t, 1, "Acme", "acme", "https://acme.example/")

	before, _ := filepath.Glob(filepath.Join(os.TempDir(), "sd-backup-*"))
	rec := callTagsHandler(t, handleAdminBackup, http.MethodGet, "/api/admin/backup", token, "")
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("backup status %d, %d bytes", rec.Code, rec.Body.Len())
	}
	snap := filepath.Join(t.TempDir(), "snap.db")
	if err := os.WriteFile(snap, rec.Body.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateBackupDB(snap); err != nil {
		t.Fatalf("downloaded backup does not validate: %v", err)
	}
	after, _ := filepath.Glob(filepath.Join(os.TempDir(), "sd-backup-*"))
	if len(after) != len(before) {
		t.Errorf("backup temp dirs leaked: before %d after %d", len(before), len(after))
	}

	// Invalid restore upload: 400, live DB untouched, no staging left.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("backup", "backup.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("this is not a sqlite database")); err != nil {
		t.Fatal(err)
	}
	mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/admin/restore", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rrec := httptest.NewRecorder()
	handleAdminRestore(rrec, req)
	if rrec.Code != http.StatusBadRequest {
		t.Fatalf("restore invalid: status %d, want 400: %s", rrec.Code, rrec.Body.String())
	}
	if _, err := os.Stat(dbFilePath + ".restore"); !os.IsNotExist(err) {
		t.Errorf("staging file left behind after rejected restore")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM providers`).Scan(&n); err != nil || n != 1 {
		t.Errorf("providers after rejected restore = %d (err %v), want 1", n, err)
	}
	if maxRestoreBytes != 200<<20 {
		t.Errorf("maxRestoreBytes = %d, want 200MB", maxRestoreBytes)
	}
}

// Manual stock checks rotate through all products (cursor advances)
// and unknown -> in notifies subscribers.
func TestStockCheckRotatesAndNotifiesUnknownToIn(t *testing.T) {
	openTestDB(t)
	t.Setenv("SMTP_HOST", "")
	t.Setenv("TG_BOT_TOKEN", "")
	old := allowPrivateFetchForTest
	allowPrivateFetchForTest = true
	t.Cleanup(func() { allowPrivateFetchForTest = old })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><h1>Plan</h1><p>In stock</p><a href="/cart">Buy now</a></body></html>`))
	}))
	defer srv.Close()

	seedProvider(t, 1, "Acme", "acme", "https://acme.example/")
	ids := make([]int64, 0, 20)
	for i := 0; i < 20; i++ {
		res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, stock, buy_url)
			VALUES (1, ?, ?, 5, 'unknown', ?)`,
			"Plan "+strconv.Itoa(i), "plan-"+strconv.Itoa(i), srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := res.LastInsertId()
		ids = append(ids, id)
	}
	res, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified)
		VALUES ('sub@test.local', 'x', 'Sub', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	userID, _ := res.LastInsertId()
	// Subscribe to a product in the second batch (index 17).
	if _, err := db.Exec(`INSERT INTO subscriptions(user_id, product_id) VALUES (?, ?)`,
		userID, ids[17]); err != nil {
		t.Fatal(err)
	}

	probeMu.Lock()
	probeCursor = 0
	probeMu.Unlock()

	checked, changed, _ := stockCycle()
	if checked != stockBatchSize || changed != stockBatchSize {
		t.Fatalf("first cycle checked/changed = %d/%d, want %d/%d", checked, changed, stockBatchSize, stockBatchSize)
	}
	var stock string
	if err := db.QueryRow(`SELECT stock FROM products WHERE id = ?`, ids[17]).Scan(&stock); err != nil {
		t.Fatal(err)
	}
	if stock != "unknown" {
		t.Fatalf("second-batch product probed in first cycle: stock = %q", stock)
	}

	// Rotate through the remaining batches until index 17 is covered.
	for i := 0; i < 3; i++ {
		checked, changed, _ = stockCycle()
		if checked != stockBatchSize {
			t.Fatalf("rotation cycle %d checked = %d, want %d", i, checked, stockBatchSize)
		}
	}
	if err := db.QueryRow(`SELECT stock FROM products WHERE id = ?`, ids[17]).Scan(&stock); err != nil {
		t.Fatal(err)
	}
	if stock != "in" {
		t.Fatalf("second-batch product stock = %q after rotation, want in", stock)
	}
	// unknown -> in notified the subscriber (parked: no SMTP config).
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notifications
		WHERE user_id = ? AND product_id = ? AND status = 'pending_config'`,
		userID, ids[17]).Scan(&n); err != nil || n != 1 {
		t.Errorf("unknown->in notifications = %d (err %v), want 1 pending_config", n, err)
	}
	_ = changed
}

// Legacy duplicates must not break apply: the unique index simply is
// not created, and the in-transaction recheck still prevents new
// duplicates from being inserted.
func TestApplyToleratesExistingDuplicates(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	seedProvider(t, 1, "Acme", "acme", "https://acme.example/")
	for _, slug := range []string{"plan-a-1", "plan-a-2"} {
		if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, price_month, currency, stock)
			VALUES (1, 'Plan A', ?, 10, 'USD', 'in')`, slug); err != nil {
			t.Fatal(err)
		}
	}
	rec := applyCall(t, token, `{"provider":{"name":"Acme","website":"https://acme.example/"},"full":false,"products":[
		{"name":"Plan A","price_month":10,"currency":"USD","stock":"in"}
	]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("apply with existing duplicates: status %d: %s", rec.Code, rec.Body.String())
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM products WHERE name = 'Plan A'`).Scan(&n); err != nil || n != 2 {
		t.Errorf("Plan A rows = %d (err %v), want 2 (no new duplicate)", n, err)
	}
}
