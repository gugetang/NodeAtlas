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
	if !maybeNotifyLETNewProviderBlocked(p, "https://billing.newhost.example/cart.php?a=add&pid=7", "need_verify") {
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
	if maybeNotifyLETNewProviderBlocked(p, "https://billing.newhost.example/cart.php?a=add&pid=8", "need_verify") {
		t.Fatal("second blocked probe re-notified within 24h")
	}
	if len(sent) != 1 {
		t.Fatalf("sent = %d, want 1", len(sent))
	}
	// Not blocked -> no reminder.
	if maybeNotifyLETNewProviderBlocked(p, "https://billing.newhost.example/", "") {
		t.Fatal("unblocked status notified")
	}

	// Successful verdict clears the mark; later blocks are the
	// generic session reminder's job, not this one.
	clearLETNewMark(providerID)
	if maybeNotifyLETNewProviderBlocked(p, "https://billing.newhost.example/cart.php?a=add&pid=7", "need_verify") {
		t.Fatal("established merchant took LET-new reminder path")
	}
	if len(sent) != 1 {
		t.Fatalf("sent = %d, want still 1", len(sent))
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
	clearLETNewMark(providerID)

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
	if letNewProviderPendingForHost("oldhost.example") {
		t.Fatal("established merchant host reported LET-new pending")
	}
}
