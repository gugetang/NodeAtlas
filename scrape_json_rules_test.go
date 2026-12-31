package main

import "testing"

func TestJSONLDRule(t *testing.T) {
	html := `<script type="application/ld+json">{"@type":"Product","name":"KVM 2GB","description":"2 vCPU 4GB RAM 40GB NVMe 1 IPv4","offers":{"@type":"Offer","price":"2.99","priceCurrency":"USD","url":"https://example.com/order"}}</script>`
	seen := map[string]bool{}
	got := scrapeJSONRuleProducts(html, "https://example.com/", "", ruleKindJSONLD, seen)
	if len(got) != 1 || got[0].Name != "KVM 2GB" || got[0].PriceMonth == nil || *got[0].PriceMonth != 2.99 {
		t.Fatalf("json-ld = %+v", got)
	}
}

func TestNextDataRule(t *testing.T) {
	html := `<script id="__NEXT_DATA__" type="application/json">{"props":{"pageProps":{"plans":[{"name":"VPS Pro","price_month":5.5,"cpu":"4 vCPU","ram":"8GB RAM","disk":"80GB SSD"}]}}}</script>`
	seen := map[string]bool{}
	got := scrapeJSONRuleProducts(html, "https://example.com/", "", ruleKindNextData, seen)
	if len(got) != 1 || got[0].Name != "VPS Pro" {
		t.Fatalf("next data = %+v", got)
	}
}

func TestEmbeddedJSONRule(t *testing.T) {
	html := `<script>[{"name":"Aydin x4","price":2.99,"specs":"2 vCPU 4GB 40GB"}]</script>`
	seen := map[string]bool{}
	got := scrapeJSONRuleProducts(html, "https://example.com/", "", ruleKindEmbeddedJSON, seen)
	if len(got) != 1 {
		t.Fatalf("embedded = %+v", got)
	}
}
