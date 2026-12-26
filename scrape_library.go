package main

import "net/http"

// 抓取库：通用模板 + 商家适配器 + 城市/logo 库的统一清单。
// 新增商家适配器时在 providerAdapters 注册并在此补一条说明。

type adapterInfo struct {
	Host string `json:"host"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Desc string `json:"desc"`
}

var adapterLibrary = []adapterInfo{
	{"raksmart.com", "RakSmart", "产品线页+billing Ajax", "官网 5 个产品线页套餐卡 + billing 商品列表 Ajax 表格"},
	{"bandwagonhost.com", "BandwagonHost", "catalog.json", "官网结构化目录，按 product_id 合并机房"},
	{"rabisu.com", "Rabisu", "内嵌 JSON", "订购页内嵌商品 JSON + 页面全部机房城市"},
}

var templateLibrary = []adapterInfo{
	{"", "WHMCS 商店", "whmcs_store", "商店卡片 div.product + 购物车探库存/地区，含无规格可配置套餐"},
	{"", "结构化目录", "catalog_json", "catalog.json / JSON-LD / __NEXT_DATA__ / 内嵌 JSON 套餐"},
	{"", "营销卡片", "marketing_cards", "官网套餐卡 + 规则库 18 条共享规则认规格价格"},
	{"", "表格定价", "table_pricing", "表格行定价解析"},
}

func handleAdminScrapeLibrary(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"adapters":  adapterLibrary,
		"templates": templateLibrary,
		"cities":    len(knownCities),
		"logoRule":  "og:image → twitter:image → favicon → img[src*=logo]，适配器可指定官网 logo",
	})
}
