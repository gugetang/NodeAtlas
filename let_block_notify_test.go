package main

import (
	"strings"
	"testing"
)

// LET-new merchant blocked probe -> one dedicated admin reminder;
// repeat blocked probes within 24h do not re-send; established
// merchants never take this path; a successful verdict clears
// the LET-new mark.
func TestLETNewProviderBlockedNotify(t *testing.T) {
	openTestDB(t)
	var sent []string
	old := letBlockNotifySend
	letBlockNotifySend = func(subject, text string) { sent = append(sent, subject+"\n"+text) }
	t.Cleanup(func() { letBlockNotifySend = old })

	// Ingest a brand-new merchant: provider + first product.
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	body := `{"source_id":"let-new-1","title":"NewHost BF Deal","merchant":"NewHost","product_name":"2GB KVM","price":"$12","price_period":"year","buy_url":"https://billing.newhost.example/cart.php?a=add&pid=7","source_url":"https://lowendtalk.com/discussion/1/x"}`
	rec := letPost(t, "test-token", body)
	if rec.Code != 200 {
		t.Fatalf("ingest = %d %s", rec.Code, rec.Body.String())
	}
	out := upgradeJSON(t, rec.Body.Bytes())
	productID := int64(out["product_id"].(float64))
	providerID := int64(out["provider_id"].(float64))
	var letNewAt string
	if err := db.QueryRow(`SELECT COALESCE(let_new_at,'') FROM providers WHERE id=?`, providerID).Scan(&letNewAt); err != nil || letNewAt == "" {
		t.Fatalf("let_new_at = %q err=%v, want marked", letNewAt, err)
	}
	p, err := getProductRowByID(productID)
	if err != nil {
		t.Fatalf("product: %v", err)
	}

	// Blocked probe -> exactly one reminder with context.
	if !maybeNotifyProviderBlocked(p, "https://billing.newhost.example/cart.php?a=add&pid=7", "need_verify", true) {
		t.Fatal("first blocked probe did not notify")
	}
	if len(sent) != 1 || !strings.Contains(sent[0], "NewHost") ||
		!strings.Contains(sent[0], "2GB KVM") ||
		!strings.Contains(sent[0], "newhost.example") ||
		!strings.Contains(sent[0], "不需要商家账号密码") {
		t.Fatalf("reminder = %v", sent)
	}
	// Same merchant blocked again (another product / re-push):
	// throttled, no second message.
	if maybeNotifyProviderBlocked(p, "https://billing.newhost.example/cart.php?a=add&pid=8", "need_verify", true) {
		t.Fatal("second blocked probe re-notified within 24h")
	}
	if len(sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(sent))
	}
	// Not blocked -> no reminder.
	if maybeNotifyProviderBlocked(p, "https://billing.newhost.example/", "", true) {
		t.Fatal("unblocked status notified")
	}

	if !strings.Contains(sent[0], "LET新商家") {
		t.Fatalf("first reminder should name LET新商家: %v", sent)
	}
	// Successful verdict clears mark + throttle; a later re-block
	// reminds again immediately, now worded as an existing
	// merchant (all merchants remind, Lang 2027-01-02).
	clearProviderBlockMark(providerID)
	if !maybeNotifyProviderBlocked(p, "https://billing.newhost.example/cart.php?a=add&pid=7", "need_verify", true) {
		t.Fatal("re-block after successful verdict did not remind")
	}
	if len(sent) != 2 || !strings.Contains(sent[1], "LET商家") {
		t.Fatalf("sent = %v, want second LET商家 reminder", sent)
	}
}

// A second LET push for an existing merchant with products does
// not re-mark it LET-new; the generic reminder stays in charge.
func TestLETExistingProviderNotMarkedNew(t *testing.T) {
	openTestDB(t)
	t.Setenv("LET_INGEST_TOKEN", "test-token")
	first := `{"source_id":"let-old-1","title":"OldHost Deal","merchant":"OldHost","product_name":"1GB KVM","price":"$10","price_period":"year","buy_url":"https://oldhost.example/order/1","source_url":"https://lowendtalk.com/discussion/2/x"}`
	rec := letPost(t, "test-token", first)
	if rec.Code != 200 {
		t.Fatalf("first ingest = %d %s", rec.Code, rec.Body.String())
	}
	out := upgradeJSON(t, rec.Body.Bytes())
	providerID := int64(out["provider_id"].(float64))
	// Simulate established: first probe succeeded earlier.
	clearProviderBlockMark(providerID)

	second := `{"source_id":"let-old-2","title":"OldHost Deal 2","merchant":"OldHost","product_name":"2GB KVM","price":"$15","price_period":"year","buy_url":"https://oldhost.example/order/2","source_url":"https://lowendtalk.com/discussion/3/x"}`
	rec = letPost(t, "test-token", second)
	if rec.Code != 200 {
		t.Fatalf("second ingest = %d %s", rec.Code, rec.Body.String())
	}
	var letNewAt string
	if err := db.QueryRow(`SELECT COALESCE(let_new_at,'') FROM providers WHERE id=?`, providerID).Scan(&letNewAt); err != nil {
		t.Fatal(err)
	}
	if letNewAt != "" {
		t.Fatalf("existing merchant re-marked LET-new: %q", letNewAt)
	}
	if !providerOwnsHost("oldhost.example") {
		t.Fatal("existing merchant host not owned by provider")
	}
}

// A normal monitored (non-LET) merchant blocked probe also
// reminds, worded 已有商家, throttled the same way.
func TestExistingMerchantBlockedNotify(t *testing.T) {
	openTestDB(t)
	var sent []string
	old := letBlockNotifySend
	letBlockNotifySend = func(subject, text string) { sent = append(sent, text) }
	t.Cleanup(func() { letBlockNotifySend = old })
	res, err := db.Exec(`INSERT INTO providers(name, slug) VALUES ('MonitoredHost', 'monitoredhost')`)
	if err != nil {
		t.Fatal(err)
	}
	providerID, _ := res.LastInsertId()
	res, err = db.Exec(`INSERT INTO products(provider_id, name, slug, stock, buy_url)
		VALUES (?, '4GB Plan', '4gb-plan', 'in', 'https://monitored.example/cart.php?a=add&pid=3')`, providerID)
	if err != nil {
		t.Fatal(err)
	}
	productID, _ := res.LastInsertId()
	p, err := getProductRowByID(productID)
	if err != nil {
		t.Fatal(err)
	}
	if !maybeNotifyProviderBlocked(p, "https://monitored.example/cart.php?a=add&pid=3", "need_login", false) {
		t.Fatal("existing merchant blocked probe did not notify")
	}
	if len(sent) != 1 || !strings.Contains(sent[0], "已有商家 MonitoredHost") ||
		!strings.Contains(sent[0], "需登录") {
		t.Fatalf("reminder = %v", sent)
	}
	if maybeNotifyProviderBlocked(p, "https://monitored.example/cart.php?a=add&pid=3", "need_login", false) {
		t.Fatal("second blocked probe re-notified within 24h")
	}
}
