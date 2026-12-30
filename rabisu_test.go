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

// Each plan keeps its own cycle prices: x4 $2.99/mo, x32 $20.99/mo.
func TestRabisuParsePricesPerProduct(t *testing.T) {
	html := `<script>var data = {\"products\":[{\"name\":\"Aydın VPS x4\",\"features\":[\"2 Core CPU\",\"4GB RAM\"],\"cycles\":[{\"cycle\":\"monthly\",\"price\":{\"amount\":\"2.99\"}},{\"cycle\":\"annually\",\"price\":{\"amount\":\"28.70\"}}],\"stock\":{\"status\":\"in_stock\"},\"group\":{\"name\":\"VPS\"}},{\"name\":\"Aydın VPS x32\",\"features\":[\"6 Core CPU\",\"32GB RAM\"],\"cycles\":[{\"cycle\":\"monthly\",\"price\":{\"amount\":\"20.99\"}},{\"cycle\":\"annually\",\"price\":{\"amount\":\"201.50\"}}],\"stock\":{\"status\":\"in_stock\"},\"group\":{\"name\":\"VPS\"}}]};</script>`
	res, err := parseRabisuHTML(html, "https://www.rabisu.com/client/siparis?kat=vps")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]float64{"Aydın VPS x4": {2.99, 28.70}, "Aydın VPS x32": {20.99, 201.50}}
	if len(res.Products) != len(want) {
		t.Fatalf("got %d products, want %d", len(res.Products), len(want))
	}
	for _, p := range res.Products {
		w, ok := want[p.Name]
		if !ok {
			t.Fatalf("unexpected product %q", p.Name)
		}
		if p.PriceMonth == nil || *p.PriceMonth != w[0] || p.PriceYear == nil || *p.PriceYear != w[1] {
			t.Errorf("%s price = %v/%v, want %.2f/%.2f", p.Name, p.PriceMonth, p.PriceYear, w[0], w[1])
		}
	}
}
