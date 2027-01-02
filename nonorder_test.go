package main

import "testing"

func TestIsNonOrderURL(t *testing.T) {
	for _, u := range []string{
		"https://bgp.tools/as/25846",
		"https://bgp.he.net/AS25846",
		"https://lg.example.com/",
		"https://example.com/looking-glass",
		"https://speedtest.example.com/",
		"https://status.example.com/",
		"https://whois.com/whois/example.com",
	} {
		if !isNonOrderURL(u) {
			t.Errorf("应判非订购链接: %s", u)
		}
	}
	for _, u := range []string{
		"https://example.com/cart.php?a=add&pid=188",
		"https://billing.example.com/order/123",
		"https://status.example.com/cart.php?a=add&pid=1",
		"",
	} {
		if isNonOrderURL(u) {
			t.Errorf("不应判非订购链接: %s", u)
		}
	}
}

// A blocked merchant auto-appears in the browser-session list;
// a BGP/LG buy link never creates a session or a reminder, and
// ingest stores it as no buy link at all.
func TestNonOrderNoSessionNoNotifyAndBlockedMerchantListed(t *testing.T) {
	openTestDB(t)
	var sent []string
	old := letBlockNotifySend
	letBlockNotifySend = func(subject, text string) { sent = append(sent, text) }
	t.Cleanup(func() { letBlockNotifySend = old })
	t.Setenv("LET_INGEST_TOKEN", "test-token")

	// Cloudnium shape: buy_url is an ASN lookup page.
	body := `{"source_id":"let-bgp-1","title":"Cloudnium Deal","merchant":"Cloudnium","product_name":"2GB KVM","price":"$12","price_period":"year","buy_url":"https://bgp.tools/as/25846","source_url":"https://lowendtalk.com/discussion/9/x"}`
	rec := letPost(t, "test-token", body)
	if rec.Code != 200 {
		t.Fatalf("ingest = %d %s", rec.Code, rec.Body.String())
	}
	out := upgradeJSON(t, rec.Body.Bytes())
	productID := int64(out["product_id"].(float64))
	p, err := getProductRowByID(productID)
	if err != nil {
		t.Fatal(err)
	}
	if p.BuyURL != nil && *p.BuyURL != "" {
		t.Fatalf("bgp buy_url stored: %q", *p.BuyURL)
	}
	if s := ensureBrowserSessionForURL("https://bgp.tools/as/25846"); s != nil {
		t.Fatalf("session created for bgp.tools: %+v", s)
	}
	if maybeNotifyProviderBlocked(p, "https://bgp.tools/as/25846", "need_verify", true) {
		t.Fatal("bgp buy link notified")
	}
	if len(sent) != 0 {
		t.Fatalf("sent = %v", sent)
	}

	// Real merchant blocked: session auto-created and listed,
	// reminder fires once, second block does not duplicate.
	body = `{"source_id":"let-real-1","title":"RealHost Deal","merchant":"RealHost","product_name":"2GB KVM","price":"$12","price_period":"year","buy_url":"https://billing.realhost.example/cart.php?a=add&pid=7","source_url":"https://lowendtalk.com/discussion/10/x"}`
	rec = letPost(t, "test-token", body)
	if rec.Code != 200 {
		t.Fatalf("ingest = %d %s", rec.Code, rec.Body.String())
	}
	out = upgradeJSON(t, rec.Body.Bytes())
	p, err = getProductRowByID(int64(out["product_id"].(float64)))
	if err != nil {
		t.Fatal(err)
	}
	if !maybeNotifyProviderBlocked(p, "https://billing.realhost.example/cart.php?a=add&pid=7", "need_verify", true) {
		t.Fatal("blocked merchant did not notify")
	}
	found := 0
	for _, s := range listBrowserSessions() {
		if s.Host == "realhost.example" {
			found++
			if s.LoginURL != "https://billing.realhost.example/cart.php?a=add&pid=7" {
				t.Fatalf("session login_url = %q", s.LoginURL)
			}
		}
	}
	if found != 1 {
		t.Fatalf("session list has %d realhost sessions, want 1", found)
	}
	// Admin-disabled session is not recreated.
	if _, err := db.Exec(`UPDATE browser_sessions SET enabled = 0 WHERE host = 'realhost.example'`); err != nil {
		t.Fatal(err)
	}
	clearProviderBlockMark(p.ProviderID)
	if s := ensureBrowserSessionForURL("https://billing.realhost.example/cart.php?a=add&pid=7"); s != nil {
		t.Fatalf("disabled session recreated: %+v", s)
	}
}

// Startup cleanup clears stored non-order buy links and deletes
// their sessions, leaving real merchants untouched.
func TestCleanupNonOrderLinks(t *testing.T) {
	openTestDB(t)
	res, err := db.Exec(`INSERT INTO providers(name, slug, website) VALUES ('Cloudnium', 'cloudnium', 'https://bgp.tools')`)
	if err != nil {
		t.Fatal(err)
	}
	providerID, _ := res.LastInsertId()
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, buy_url, stock) VALUES (?, '2GB', 'c1', 'https://bgp.tools/as/25846', 'in')`, providerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, buy_url, stock) VALUES (?, '4GB', 'c2', 'https://cloudnium.example/order/1', 'in')`, providerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO browser_sessions(host, login_url, probe_url, enabled) VALUES ('bgp.tools', 'https://bgp.tools/as/25846', 'https://bgp.tools/as/25846', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO browser_sessions(host, login_url, probe_url, enabled) VALUES ('cloudnium.example', 'https://cloudnium.example/order/1', 'https://cloudnium.example/order/1', 1)`); err != nil {
		t.Fatal(err)
	}
	cleared, deleted := cleanupNonOrderLinks()
	if cleared != 1 || deleted != 1 {
		t.Fatalf("cleared=%d deleted=%d, want 1/1", cleared, deleted)
	}
	var buy *string
	if err := db.QueryRow(`SELECT buy_url FROM products WHERE slug='c1'`).Scan(&buy); err != nil || buy != nil {
		t.Fatalf("c1 buy_url = %v err=%v", buy, err)
	}
	if err := db.QueryRow(`SELECT buy_url FROM products WHERE slug='c2'`).Scan(&buy); err != nil || buy == nil || *buy == "" {
		t.Fatalf("c2 buy_url cleared wrongly: %v err=%v", buy, err)
	}
}
