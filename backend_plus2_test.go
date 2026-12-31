package main

import "testing"

func TestBuyIdentity(t *testing.T) {
	a := buyIdentity(1, "https://my.racknerd.com/cart.php?a=add&pid=952")
	b := buyIdentity(1, "https://www.racknerd.com/cart.php?a=add&pid=952")
	if a != b {
		t.Errorf("pid identity should ignore www/my subdomain: %q vs %q", a, b)
	}
	if buyIdentity(1, "") != "" {
		t.Error("empty buy url must have no identity")
	}
}

// Regression: Rabisu plans share one order-page buy URL with no pid,
// so buyIdentity is "" for all of them. Empty identities must never
// match, or rescrape writes every plan's price onto the first row
// (Aydın VPS x4 showed x32's $20.99 instead of $2.99).
func TestSameBuyIdentitySharedOrderPage(t *testing.T) {
	shared := "https://www.rabisu.com/client/siparis"
	if sameBuyIdentity(18, shared, shared) {
		t.Error("shared order-page URL must not identify a plan")
	}
	if sameBuyIdentity(18, shared, "") || sameBuyIdentity(18, "", shared) {
		t.Error("empty buy URL must not match")
	}
	if !sameBuyIdentity(1, "https://my.racknerd.com/cart.php?a=add&pid=952",
		"https://www.racknerd.com/cart.php?a=add&pid=952") {
		t.Error("same pid should match across subdomains")
	}
	if sameBuyIdentity(1, "https://my.racknerd.com/cart.php?a=add&pid=952",
		"https://my.racknerd.com/cart.php?a=add&pid=953") {
		t.Error("different pid must not match")
	}
}

func TestParseAmountFormats(t *testing.T) {
	for in, want := range map[string]float64{
		"2.99": 2.99, "$1,299.00": 1299, "1.299,00": 1299, "2,99": 2.99, "1,299": 1299,
	} {
		got, err := parseAmount(in)
		if err != nil || got != want {
			t.Errorf("parseAmount(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parseAmount("junk"); err == nil {
		t.Error("junk amount should error")
	}
}
