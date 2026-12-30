package main

import "testing"

// Footer promotion links: sorted by Sort, disabled entries hidden from
// the public list, entries without a name or an http(s) URL dropped.
func TestPromoLinks(t *testing.T) {
	openTestDB(t)
	setSetting("promo_links", []map[string]any{
		{"name": "B", "url": "https://b.example.com", "sort": 2, "enabled": true},
		{"name": "A", "url": "https://a.example.com", "sort": 1, "enabled": true},
		{"name": "Off", "url": "https://off.example.com", "sort": 0, "enabled": false},
		{"name": "", "url": "https://noname.example.com", "sort": 0, "enabled": true},
		{"name": "Bad", "url": "javascript:alert(1)", "sort": 0, "enabled": true},
	})
	all := promoLinks()
	if len(all) != 3 || all[0].Name != "Off" || all[1].Name != "A" || all[2].Name != "B" {
		t.Fatalf("promoLinks() = %+v, want [Off A B]", all)
	}
	pub := publicPromoLinks()
	if len(pub) != 2 || pub[0].Name != "A" || pub[1].Name != "B" {
		t.Fatalf("publicPromoLinks() = %+v, want [A B]", pub)
	}
}
