package main

import (
	"encoding/json"
	"fmt"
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
}

func adapterForURL(rawURL string) scrapeAdapter {
	return providerAdapters[hostOf(rawURL)]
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
	for _, page := range rakSmartLinePages {
		html, base, err := fetchHTML(page, 20*time.Second)
		if err != nil {
			continue
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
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
		Products:   products,
		FetchedAt:  time.Now().UTC().Format(time.RFC3339),
		Note:       fmt.Sprintf("%d plan(s) recognized via RakSmart adapter. Review and edit before saving.", len(products)),
		Full:       true,
		PageChecks: pageChecks,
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
	type agg struct {
		product   ScrapedProduct
		locations map[string]bool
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
			a = &agg{product: p, locations: map[string]bool{}}
			byID[o.ProductID] = a
			order = append(order, o.ProductID)
		}
		if o.Location.City != "" && !a.locations[o.Location.City] {
			a.locations[o.Location.City] = true
			a.product.Locations = append(a.product.Locations, o.Location.City)
		}
		price := float64(o.Price.AmountCents) / 100
		switch o.Price.BillingPeriod {
		case "monthly":
			if a.product.PriceMonth == nil || price < *a.product.PriceMonth {
				a.product.PriceMonth = &price
			}
		case "annually":
			if a.product.PriceYear == nil || price < *a.product.PriceYear {
				a.product.PriceYear = &price
			}
		}
		if o.Available {
			a.product.Stock = "in"
			if a.product.BuyURL == nil && o.CartURL != "" {
				u := o.CartURL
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
