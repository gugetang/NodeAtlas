package main

import (
	"encoding/json"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// ---------------------------------------------------------------------------
// 商家专属抓取适配器
//
// 不是每个商家都能用同一套通用规则抓：
//   - WHMCS 商店（RackNerd 等）：商店卡片 + 购物车探库存，已有专用解析；
//   - RakSmart：billing 商店对自动抓取返回空页，套餐卡只在官网产品线
//     页面上，购买是 JS 计算器调用 —— 走本适配器定点抓产品线页；
//   - 其余商家：通用规则（sitemap + 链接发现 + 共享规则库）。
//
// 新增商家适配器：在 providerAdapters 注册 host -> 策略函数即可，
// 通用流程、落库、通知都不用动。适配器返回 0 个商品时回退通用抓取。
// ---------------------------------------------------------------------------

type scrapeAdapter func(rawURL string, rules []scrapeRule) (*scrapeResult, error)

var providerAdapters = map[string]scrapeAdapter{
	"raksmart.com":      scrapeRakSmart,
	"bandwagonhost.com": scrapeBandwagonHost,
	"rabisu.com":        scrapeRabisu,
}

func adapterForURL(rawURL string) scrapeAdapter {
	return providerAdapters[hostOf(rawURL)]
}

// scrapeWithAdapters is the scrape entry point that actually wires
// the provider adapters and the structured parsers in:
//   - a registered adapter (RakSmart/BandwagonHost/Rabisu) runs first;
//     on error or zero products it falls back to the generic crawl;
//   - otherwise the generic crawl runs, then the entry page is
//     re-read once for the WHMCS store parser and the JSON rule
//     parsers (JSON-LD / __NEXT_DATA__ / embedded JSON), merging in
//     plans the generic rules missed (deduped by scrape key and by
//     WHMCS pid identity).
//
// Used by the daily rescrape; the admin scrape handler still calls
// the generic crawl directly (admin.go is outside this change).
func scrapeWithAdapters(rawURL string, pc *scrapeConfig, rules []scrapeRule) (*scrapeResult, error) {
	if ad := adapterForURL(rawURL); ad != nil {
		res, err := ad(rawURL, rules)
		if err == nil && res != nil && len(res.Products) > 0 {
			return res, nil
		}
		log.Printf("[adapter] %s adapter failed (%v), falling back to generic crawl", rawURL, err)
	}
	res, err := scrapeProviderWithConfig(rawURL, pc, rules)
	if err != nil || res == nil {
		return res, err
	}
	html, base, ferr := fetchHTML(rawURL, 20*time.Second)
	if ferr != nil {
		return res, nil
	}
	seen := map[string]bool{}
	knownPID := map[string]bool{}
	for i := range res.Products {
		seen[scrapeDedupKey(res.Products[i].Category, &res.Products[i])] = true
		if res.Products[i].BuyURL != nil {
			if pid := whmcsPID(*res.Products[i].BuyURL); pid != "" {
				knownPID[pid] = true
			}
		}
	}
	var extra []ScrapedProduct
	if doc, derr := goquery.NewDocumentFromReader(strings.NewReader(html)); derr == nil {
		extra = append(extra, scrapeWHMCSStoreProducts(doc, base, "", seen)...)
	}
	for _, kind := range []string{ruleKindJSONLD, ruleKindNextData, ruleKindEmbeddedJSON} {
		extra = append(extra, scrapeJSONRuleProducts(html, base, "", kind, seen)...)
	}
	for _, p := range extra {
		if p.BuyURL != nil {
			if pid := whmcsPID(*p.BuyURL); pid != "" && knownPID[pid] {
				continue
			}
		}
		if p.Source == "" {
			p.Source = "live"
		}
		res.Products = append(res.Products, p)
	}
	return res, nil
}

// RakSmart 产品线页：套餐卡（名称/价格/规格/Buy Now JS 调用）都在
// 这些页面上。billing.raksmart.com 商店页对自动抓取返回 200 空 body，
// 抓它只会得到 0 个商品。
var rakSmartLinePages = []string{
	"https://www.raksmart.com/vps/introduction.html",
	"https://www.raksmart.com/cloud/index.html",
	"https://www.raksmart.com/dedicated/index.html",
	"https://www.raksmart.com/bare/index.html",
	"https://www.raksmart.com/gpu/index.html",
}

func scrapeRakSmart(rawURL string, rules []scrapeRule) (*scrapeResult, error) {
	// Billing product-list page: plans load via productsAjax.php
	// (same query), returning a table the generic rules cannot read
	// (bare "$59.00 USD" prices, no billing-period suffix).
	if strings.Contains(rawURL, "billing.raksmart.com") && strings.Contains(rawURL, "products.php") {
		return scrapeRakSmartBilling(rawURL)
	}
	seen := map[string]bool{}
	products := []ScrapedProduct{}
	var pageChecks []scrapePageCheck
	var incomplete []string
	for _, page := range rakSmartLinePages {
		html, base, err := fetchHTML(page, 20*time.Second)
		if err != nil {
			incomplete = append(incomplete, "subpage_fetch_failed: "+page)
			continue
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			incomplete = append(incomplete, "subpage_parse_failed: "+page)
			continue
		}
		cat := categoryLabel(strings.TrimPrefix(base, "https://www.raksmart.com"))
		out := scrapePageProductsWithRules(doc, base, seen, cat, rules)
		applyPageFallbacks(doc, out.Products)
		products = append(products, out.Products...)
		if out.PageCheck.Checked {
			pageChecks = append(pageChecks, out.PageCheck)
		}
	}
	if len(products) == 0 {
		return nil, fmt.Errorf("RakSmart 产品线页面未识别到套餐")
	}
	enrichWHMCSConfigLocations(&products)
	return &scrapeResult{
		Provider: scrapedProvider{
			Name:    "RakSmart",
			Website: "https://www.raksmart.com/",
			LogoURL: strPtr("https://www.raksmart.com/static/images/logo3.png"),
		},
		Products:  products,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Note:      fmt.Sprintf("%d plan(s) recognized via RakSmart adapter. Review and edit before saving.", len(products)),
		// Full only when every product-line page was read: a partial
		// crawl must never let apply mass-delist the missing lines.
		Full:              len(incomplete) == 0,
		IncompleteReason:  strings.Join(incomplete, "; "),
		IncompleteReasons: incomplete,
		PageChecks:        pageChecks,
	}, nil
}

// BandwagonHost publishes a structured catalog at /order/catalog.json
// (one offer per product x datacenter x billing period, prices in USD
// cents). Its marketing pages carry no plan cards, so the generic
// crawl finds nothing; the catalog is the authoritative source.
func scrapeBandwagonHost(rawURL string, rules []scrapeRule) (*scrapeResult, error) {
	body, _, err := fetchHTML("https://bandwagonhost.com/order/catalog.json", 30*time.Second)
	if err != nil {
		return nil, err
	}
	var catalog struct {
		Offers []struct {
			ProductID int    `json:"product_id"`
			Name      string `json:"name"`
			Location  struct {
				City string `json:"city"`
			} `json:"location"`
			Specifications struct {
				StorageGB          float64 `json:"storage_gb"`
				RAMMB              int64   `json:"ram_mb"`
				VCPUCount          int64   `json:"vcpu_count"`
				TransferGBPerMonth float64 `json:"transfer_gb_per_month"`
				PortSpeedMbps      int64   `json:"port_speed_mbps"`
			} `json:"specifications"`
			Price struct {
				AmountCents   int64  `json:"amount_cents"`
				BillingPeriod string `json:"billing_period"`
			} `json:"price"`
			Available bool   `json:"available"`
			CartURL   string `json:"cart_url"`
		} `json:"offers"`
	}
	if err := json.Unmarshal([]byte(body), &catalog); err != nil {
		return nil, err
	}
	// One catalog offer = product x location x period. The stored
	// row carries the minimum price, so its locations/buy URL must
	// be the ones actually offering that minimum — pairing the
	// cheapest price with every datacenter advertises locations
	// where the plan costs more (or is sold out).
	type offer struct {
		city      string
		period    string
		price     float64
		available bool
		cartURL   string
	}
	type agg struct {
		product ScrapedProduct
		offers  []offer
	}
	byID := map[int]*agg{}
	order := []int{}
	for _, o := range catalog.Offers {
		a, ok := byID[o.ProductID]
		if !ok {
			cpu := o.Specifications.VCPUCount
			ram := o.Specifications.RAMMB
			storage := o.Specifications.StorageGB
			traffic := o.Specifications.TransferGBPerMonth
			p := ScrapedProduct{
				Name: o.Name, CPU: &cpu, RAMMB: &ram, StorageGB: &storage,
				TrafficGB: &traffic, IPv4: 1, Locations: []string{},
				Currency: "USD", Stock: "out", Tags: []string{},
				SourceURL: "https://bandwagonhost.com/order/catalog.json",
				Category:  "VPS", Source: "live",
			}
			if strings.Contains(strings.ToUpper(o.Name), "KVM") {
				p.Virtualization = strPtr("KVM")
			}
			if o.Specifications.PortSpeedMbps >= 1000 {
				p.PortSpeed = strPtr(fmt.Sprintf("%dGbps", o.Specifications.PortSpeedMbps/1000))
			} else if o.Specifications.PortSpeedMbps > 0 {
				p.PortSpeed = strPtr(fmt.Sprintf("%dMbps", o.Specifications.PortSpeedMbps))
			}
			a = &agg{product: p}
			byID[o.ProductID] = a
			order = append(order, o.ProductID)
		}
		price := float64(o.Price.AmountCents) / 100
		if price <= 0 {
			continue
		}
		switch o.Price.BillingPeriod {
		case "monthly":
			if a.product.PriceMonth == nil || price < *a.product.PriceMonth {
				v := price
				a.product.PriceMonth = &v
			}
		case "annually":
			if a.product.PriceYear == nil || price < *a.product.PriceYear {
				v := price
				a.product.PriceYear = &v
			}
		default:
			continue
		}
		a.offers = append(a.offers, offer{city: o.Location.City,
			period: o.Price.BillingPeriod, price: price,
			available: o.Available, cartURL: o.CartURL})
	}
	for _, id := range order {
		a := byID[id]
		// Reference price: monthly minimum when present, else yearly.
		period, ref := "monthly", a.product.PriceMonth
		if ref == nil {
			period, ref = "annually", a.product.PriceYear
		}
		if ref == nil {
			continue
		}
		seenCity := map[string]bool{}
		for _, o := range a.offers {
			if o.period != period || o.price != *ref || !o.available {
				continue
			}
			a.product.Stock = "in"
			if o.city != "" && !seenCity[o.city] {
				seenCity[o.city] = true
				a.product.Locations = append(a.product.Locations, o.city)
			}
			if a.product.BuyURL == nil && o.cartURL != "" {
				u := o.cartURL
				a.product.BuyURL = &u
			}
		}
	}
	products := []ScrapedProduct{}
	for _, id := range order {
		p := byID[id].product
		if p.PriceMonth == nil && p.PriceYear == nil {
			continue
		}
		products = append(products, p)
	}
	if len(products) == 0 {
		return nil, fmt.Errorf("BandwagonHost catalog 未识别到套餐")
	}
	return &scrapeResult{
		Provider: scrapedProvider{
			Name:    "BandwagonHost",
			Website: "https://bandwagonhost.com/",
			LogoURL: strPtr("https://bandwagonhost.com/templates/organicbandwagon/images/logo4.png"),
		},
		Products:  products,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Note:      fmt.Sprintf("%d plan(s) recognized via BandwagonHost catalog adapter. Review and edit before saving.", len(products)),
		Full:      true,
	}, nil
}

func scrapeRakSmartBilling(rawURL string) (*scrapeResult, error) {
	ajaxURL := strings.Replace(rawURL, "products.php", "productsAjax.php", 1)
	html, _, err := fetchHTML(ajaxURL, 20*time.Second)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	products := []ScrapedProduct{}
	doc.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
		tds := tr.Find("td")
		if tds.Length() < 8 {
			return
		}
		name := strings.TrimSpace(tds.Eq(0).Text())
		if name == "" {
			return
		}
		specText := ""
		tds.Each(func(_ int, td *goquery.Selection) {
			specText += " " + strings.TrimSpace(td.Text())
		})
		// Discount price is the last price cell; dedicated/bare-metal
		// list prices are monthly.
		priceText := strings.TrimSpace(tds.Eq(tds.Length() - 2).Text())
		buyURL := ""
		if a := tr.Find("a[href]").First(); a.Length() > 0 {
			if href, ok := a.Attr("href"); ok {
				if abs := absURL("https://billing.raksmart.com/whmcs/", href); abs != nil {
					buyURL = *abs
				}
			}
		}
		var buy *string
		if buyURL != "" {
			buy = &buyURL
		}
		p := parseProductText(specText+" $"+strings.TrimPrefix(priceText, "$")+"/mo", name, buy, nil)
		if p == nil {
			return
		}
		p.SourceURL = rawURL
		p.Category = "Dedicated"
		p.Source = "live"
		products = append(products, *p)
	})
	if len(products) == 0 {
		return nil, fmt.Errorf("RakSmart billing 列表未识别到套餐")
	}
	return &scrapeResult{
		Provider: scrapedProvider{
			Name:    "RakSmart",
			Website: "https://www.raksmart.com/",
			LogoURL: strPtr("https://www.raksmart.com/static/images/logo3.png"),
		},
		Products:  products,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Note:      fmt.Sprintf("%d plan(s) recognized via RakSmart billing adapter. Review and edit before saving.", len(products)),
		Full:      false,
	}, nil
}

// Rabisu's order page embeds the full product list as JSON in the
// page (escaped quotes inside a script payload); the visible cards
// are rendered from it. Generic rules only see one merged block, so
// the adapter reads the embedded JSON directly.
func scrapeRabisu(rawURL string, rules []scrapeRule) (*scrapeResult, error) {
	page := rawURL
	if !strings.Contains(page, "/client/siparis") {
		page = "https://www.rabisu.com/client/siparis"
	}
	html, _, err := fetchHTML(page, 25*time.Second)
	if err != nil {
		return nil, err
	}
	return parseRabisuHTML(html, page)
}

// rabisuStockVerdict maps the embedded stock status to in/out. Only
// known sold-out values count as out: an unfamiliar status (low_stock,
// preorder, ...) must not flip an orderable plan to 没货.
func rabisuStockVerdict(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "out_of_stock", "outofstock", "sold_out", "soldout", "unavailable", "out", "stok_yok", "tukendi", "tükendi":
		return "out"
	default:
		return "in"
	}
}

func parseRabisuHTML(html, page string) (*scrapeResult, error) {
	unescaped := strings.ReplaceAll(html, `\"`, `"`)
	idx := strings.Index(unescaped, `"products":[{`)
	if idx < 0 {
		return nil, fmt.Errorf("Rabisu 页面未找到内嵌商品数据")
	}
	start := strings.Index(unescaped[idx:], "[") + idx
	depth := 0
	end := -1
	inStr := false
	esc := false
	for i := start; i < len(unescaped); i++ {
		c := unescaped[i]
		if esc {
			esc = false
			continue
		}
		if c == '\\' && inStr {
			esc = true
			continue
		}
		if c == '"' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		if c == '[' {
			depth++
		} else if c == ']' {
			depth--
			if depth == 0 {
				end = i
				break
			}
		}
	}
	if end < 0 {
		return nil, fmt.Errorf("Rabisu 内嵌商品数据不完整")
	}
	var items []struct {
		Name     string   `json:"name"`
		Features []string `json:"features"`
		Cycles   []struct {
			Cycle string `json:"cycle"`
			Price struct {
				Amount string `json:"amount"`
			} `json:"price"`
		} `json:"cycles"`
		Stock *struct {
			Status string `json:"status"`
		} `json:"stock"`
		Group struct {
			Name string `json:"name"`
		} `json:"group"`
	}
	if err := json.Unmarshal([]byte(unescaped[start:end+1]), &items); err != nil {
		return nil, err
	}
	products := []ScrapedProduct{}
	for _, it := range items {
		var priceMonth, priceYear *float64
		for _, cy := range it.Cycles {
			v, err := parseAmount(cy.Price.Amount)
			if err != nil {
				continue
			}
			switch cy.Cycle {
			case "monthly":
				priceMonth = &v
			case "annually":
				priceYear = &v
			}
		}
		if priceMonth == nil && priceYear == nil {
			continue
		}
		text := strings.Join(it.Features, " ")
		if priceMonth != nil {
			text += fmt.Sprintf(" $%.2f/mo", *priceMonth)
		}
		buy := page
		p := parseProductText(text, it.Name, &buy, nil)
		if p == nil {
			p = &ScrapedProduct{Name: it.Name, BuyURL: &buy, Currency: "USD",
				Locations: []string{}, Tags: []string{}, IPv4: 1}
		}
		p.PriceMonth = priceMonth
		p.PriceYear = priceYear
		p.Stock = "in"
		if it.Stock != nil {
			p.Stock = rabisuStockVerdict(it.Stock.Status)
		}
		p.SourceURL = page
		p.Category = it.Group.Name
		if len(p.Locations) == 0 {
			// Only assign page cities this plan actually mentions
			// (features/group/name); stamping every city on every
			// plan claims locations it cannot be ordered in. A
			// single-city page is unambiguous.
			cities := rabisuLocations(html)
			if len(cities) == 1 {
				p.Locations = cities
			} else {
				hay := strings.ToLower(it.Name + " " + it.Group.Name + " " + text)
				for _, c := range cities {
					if strings.Contains(hay, strings.ToLower(c)) {
						p.Locations = append(p.Locations, c)
					}
				}
			}
		}
		p.Source = "live"
		products = append(products, *p)
	}
	if len(products) == 0 {
		return nil, fmt.Errorf("Rabisu 未识别到套餐")
	}
	return &scrapeResult{
		Provider: scrapedProvider{
			Name:    "Rabisu",
			Website: "https://www.rabisu.com/",
			LogoURL: strPtr("https://www.rabisu.com/images/logo.webp"),
		},
		Products:  products,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Note:      fmt.Sprintf("%d plan(s) recognized via Rabisu adapter. Review and edit before saving.", len(products)),
		Full:      false,
	}, nil
}

var rabisuCityRe = regexp.MustCompile(`<span class="city">([^<]+)</span>`)

func rabisuLocations(html string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range rabisuCityRe.FindAllStringSubmatch(html, -1) {
		city := strings.TrimSpace(m[1])
		if city == "Aydın" {
			city = "Aydin"
		}
		if city != "" && !seen[city] {
			seen[city] = true
			out = append(out, city)
		}
	}
	return out
}

// parseAmount parses catalog amounts: "2.99", "$1,299.00",
// "1.299,00" (European) and "1299" all work; junk errors.
func parseAmount(s string) (float64, error) {
	t := strings.TrimSpace(s)
	t = strings.NewReplacer("$", "", "€", "", "£", "", "¥", "", " ", "", "\u00a0", "").Replace(t)
	if strings.Contains(t, ",") && strings.Contains(t, ".") {
		if strings.LastIndex(t, ",") > strings.LastIndex(t, ".") {
			// 1.299,00 -> 1299.00
			t = strings.ReplaceAll(strings.ReplaceAll(t, ".", ""), ",", ".")
		} else {
			// 1,299.00 -> 1299.00
			t = strings.ReplaceAll(t, ",", "")
		}
	} else if strings.Contains(t, ",") {
		parts := strings.Split(t, ",")
		if len(parts) == 2 && len(parts[1]) != 3 {
			t = strings.Replace(t, ",", ".", 1) // 2,99 -> 2.99
		} else {
			t = strings.ReplaceAll(t, ",", "") // 1,299 -> 1299
		}
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return 0, err
	}
	if v < 0 {
		return 0, fmt.Errorf("negative amount %q", s)
	}
	return v, nil
}
