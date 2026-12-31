package main

import (
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func TestScrapeWHMCSStoreProducts(t *testing.T) {
	html := `<html><body>
	<div class="panel"><h3 class="panel-title">Actions</h3></div>
	<div class="products" id="products">
	<div class="product clearfix" id="product952">
	  <header><span id="product952-name">1 GB KVM VPS Special</span></header>
	  <div class="product-desc"><p id="product952-description">
	    1 vCPU Core<br/>20 GB PURE SSD RAID-10 Storage<br/>1 GB RAM<br/>3000GB Monthly Premium Bandwidth<br/>1 IPv4
	  </p></div>
	  <footer><div class="product-pricing" id="product952-price">
	    Starting from <br/><span class="price">$21.99 USD</span><br/>Annually
	  </div>
	  <a href="/index.php?rp=/store/special-promos/1-gb-kvm-vps-special" class="btn btn-success btn-sm btn-order-now" id="product952-order-button">Order Now</a>
	  </footer>
	</div>
	<div class="product clearfix" id="product999">
	  <header><span id="product999-name">Sold Out Plan</span></header>
	  <div class="product-desc"><p>2 vCPU<br/>2 GB RAM<br/>40 GB SSD</p></div>
	  <footer><div class="product-pricing"><span class="price">$35.99 USD</span><br/>Annually</div>
	  <a href="/index.php?rp=/store/x/sold-out" class="btn btn-order-now disabled" id="product999-order-button">Order Now</a>
	  </footer>
	</div>
	</div></body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	products := scrapeWHMCSStoreProducts(doc, "https://my.racknerd.com/index.php?rp=/store/special-promos", "", map[string]bool{})
	if len(products) != 2 {
		t.Fatalf("got %d products, want 2: %+v", len(products), products)
	}
	p := products[0]
	if p.Name != "1 GB KVM VPS Special" {
		t.Fatalf("name = %q", p.Name)
	}
	if p.BuyURL == nil || *p.BuyURL != "https://my.racknerd.com/cart.php?a=add&pid=952" {
		t.Fatalf("buy_url = %v", p.BuyURL)
	}
	if p.PriceYear == nil || *p.PriceYear != 21.99 {
		t.Fatalf("price_year = %v", p.PriceYear)
	}
	if p.RAMMB == nil || *p.RAMMB != 1024 {
		t.Fatalf("ram_mb = %v", p.RAMMB)
	}
	if p.StorageGB == nil || *p.StorageGB != 20 {
		t.Fatalf("storage_gb = %v", p.StorageGB)
	}
	if p.TrafficGB == nil || *p.TrafficGB != 3000 {
		t.Fatalf("traffic_gb = %v", p.TrafficGB)
	}
	if p.Stock != "in" || products[1].Stock != "out" {
		t.Fatalf("stock = %q / %q, want in/out", p.Stock, products[1].Stock)
	}
}

func TestProbeBackoffDelay(t *testing.T) {
	if probeBackoffDelay(0) != 0 || probeBackoffDelay(1) != time.Minute ||
		probeBackoffDelay(3) != 4*time.Minute || probeBackoffDelay(20) != 30*time.Minute {
		t.Fatal("backoff delays wrong")
	}
}

func TestRuleMatchesProduct(t *testing.T) {
	ram := int64(2048)
	price := 21.99
	p := &productJSON{ProviderID: 10, Name: "1 GB KVM VPS Special", RAMMB: &ram,
		PriceYear: &price, Locations: []string{"Los Angeles", "Chicago"}}
	maxYear := 30.0
	minRAM := int64(1024)
	r := &ruleSubscription{Location: "los angeles", MaxPriceYear: &maxYear, MinRAMMB: &minRAM, Keyword: "kvm"}
	if !ruleMatchesProduct(r, p) {
		t.Fatal("rule should match")
	}
	r.Location = "Tokyo"
	if ruleMatchesProduct(r, p) {
		t.Fatal("wrong location should not match")
	}
	r.Location = ""
	maxYear = 10
	if ruleMatchesProduct(r, p) {
		t.Fatal("price cap should not match")
	}
}

func TestNameFromStoreURL(t *testing.T) {
	got := nameFromStoreURL("https://my.racknerd.com/index.php?rp=/store/special-promos/1-gb-kvm-vps-special")
	if got != "1 GB KVM VPS Special" {
		t.Fatalf("got %q", got)
	}
	if got := nameFromStoreURL("https://example.com/index.php"); got != "" {
		t.Fatalf("php slug should give empty, got %q", got)
	}
}

func TestWHMCSPricingPeriodsAndCurrency(t *testing.T) {
	cases := []struct {
		in       string
		amount   float64
		isYear   bool
		currency string
	}{
		{"$1,299.00 USD Annually", 1299, true, "USD"},
		{"$90.00 USD Quarterly", 30, false, "USD"},
		{"€60 EUR Semi-Annually", 10, false, "EUR"},
		{"£120 GBP Biennially", 60, true, "GBP"},
		{"$9.99 USD Monthly", 9.99, false, "USD"},
		{"¥299 CNY Annually", 299, true, "CNY"},
	}
	for _, c := range cases {
		amt, isYear, cur, ok := whmcsPricing(c.in)
		if !ok || amt != c.amount || isYear != c.isYear || cur != c.currency {
			t.Errorf("whmcsPricing(%q) = %v,%v,%q,%v want %v,%v,%q", c.in, amt, isYear, cur, ok, c.amount, c.isYear, c.currency)
		}
	}
	if _, _, _, ok := whmcsPricing("Free"); ok {
		t.Error("no price should not parse")
	}
}
