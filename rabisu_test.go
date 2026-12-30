package main

import "testing"

// Regression: the shared Rabisu order page embeds every category's
// products, including sold-out ones. The generic whole-page probe
// flipped orderable VPS plans to 没货; the verdict must come from the
// product's own embedded stock status.
func TestRabisuParseStockByProduct(t *testing.T) {
	html := `<script>var data = {\"products\":[{\"name\":\"Aydın VPS x4\",\"features\":[\"2 Core CPU\",\"4GB RAM\"],\"cycles\":[{\"cycle\":\"monthly\",\"price\":{\"amount\":\"2.99\"}}],\"stock\":{\"status\":\"in_stock\"},\"group\":{\"name\":\"VPS\"}},{\"name\":\"Old Plan\",\"features\":[\"1 Core CPU\"],\"cycles\":[{\"cycle\":\"monthly\",\"price\":{\"amount\":\"1.99\"}}],\"stock\":{\"status\":\"out_of_stock\"},\"group\":{\"name\":\"VPS\"}}]}; var i18n = "unavailable out of stock";</script>`
	res, err := parseRabisuHTML(html, "https://www.rabisu.com/client/siparis?kat=vps")
	if err != nil {
		t.Fatal(err)
	}
	if got := rabisuStockForName(res, "Aydın VPS x4"); got != "in" {
		t.Errorf("Aydın VPS x4 stock = %q, want in", got)
	}
	if got := rabisuStockForName(res, "Old Plan"); got != "out" {
		t.Errorf("Old Plan stock = %q, want out", got)
	}
	if got := rabisuStockForName(res, "Missing"); got != "" {
		t.Errorf("Missing stock = %q, want empty", got)
	}
}

func TestRabisuStockVerdict(t *testing.T) {
	for status, want := range map[string]string{
		"in_stock": "in", "low_stock": "in", "": "in",
		"out_of_stock": "out", "sold_out": "out", "unavailable": "out",
	} {
		if got := rabisuStockVerdict(status); got != want {
			t.Errorf("rabisuStockVerdict(%q) = %q, want %q", status, got, want)
		}
	}
}
