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
