package main

import (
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
	"raksmart.com": scrapeRakSmart,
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
