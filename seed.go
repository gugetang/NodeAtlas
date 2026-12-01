// Seed catalog: real providers and products read from nodecompass.com
// on 2026-11-30 (same data as the Node version's src/seed.js).
package main

import (
	"encoding/json"
	"fmt"
)

type seedProvider struct {
	Name, Slug  string
	Website     *string
	LogoURL     *string
	Description string
	Company     *string
	Founded     *int64
	Rating      float64
	Premium     bool
	Verified    bool
}

type seedProduct struct {
	Name, ProviderSlug string
	CPU, RAMMB         int64
	StorageGB          float64
	TrafficGB          *float64
	IPv4, IPv6         int64
	Locations          []string
	PriceMonth         *float64
	PriceYear          *float64
	Currency           string
	OrigPrice          *float64
	OrigCurrency       *string
	OrigPeriod         *string
	Stock              string
	Virt               *string
	CPUModel           *string
	DiskType           *string
	PortSpeed          *string
	SourceURL          *string
	Tags               []string
	Featured           bool
	HotScore           int64
	DaysAgo            int
}

var seedProviders = []seedProvider{
	{"DediRock", "dedirock", strPtr("https://dedirock.com"), strPtr("https://nodecompass.com/uploads/logos/2026/05/69f68bff4ae13.png"), "IDC, a U.S.-based company. Known for very low prices and frequent promos.", strPtr("Atlas Cloud LLC"), intPtr(2024), 0, true, true},
	{"RackNerd", "racknerd", strPtr("https://racknerd.com"), strPtr("https://nodecompass.com/uploads/logos/2026/05/69f6b0a7d5532.png"), "美国行业前五新势力老牌商家，低端行业排名第一，无论是价格优惠还是稳定性速度，综合性最好的一个商家。", strPtr("RackNerd"), intPtr(2012), 3.8, true, true},
	{"AlphaVPS", "alphavps", strPtr("https://alphavps.com"), strPtr("https://nodecompass.com/uploads/logos/2026/09/f876e4ab14bc6e9504ac9efee2ace368.png"), "A well-established business with a great reputation that has been in operation for many years.", strPtr("DA International Group Ltd"), intPtr(2013), 0, false, true},
	{"ChicagoVPS", "chicagovps", strPtr("https://chicagovps.net"), strPtr("https://nodecompass.com/uploads/logos/2026/09/3ef20d22c7b8dd3936f9cdb5c7ce7d49.png"), "", strPtr("HostPapa Inc"), intPtr(2009), 0, false, true},
	{"CloudCone", "cloudcone", strPtr("https://cloudcone.com"), strPtr("https://nodecompass.com/uploads/logos/2026/05/69f68c113caf8.png"), "一家老牌美国企业，主要销售美国 MC 机房产品，由于 VPS 线路混合 CN，所以到达国内速度十分不错。使用十分稳定可靠，支持使用支付宝充值余额后购买套餐。", strPtr("CloudCone LLC"), intPtr(2014), 3.8, false, true},
	{"Colocrossing", "colocrossing", strPtr("https://colocrossing.com"), strPtr("https://nodecompass.com/uploads/logos/2026/05/69f6a80820278.png"), "美国最大最廉价机房服务商，超级老牌！但是产品性能不太好，价格目前市场最便宜。", strPtr("HostPapa"), intPtr(2003), 3.8, false, true},
	{"Datalix", "datalix", strPtr("https://datalix.com"), strPtr("https://nodecompass.com/uploads/logos/2026/07/6a65caa636ad9.png"), "", nil, intPtr(2022), 0, false, true},
	{"DediOne", "dedione", strPtr("https://dedione.com"), strPtr("https://nodecompass.com/uploads/logos/2026/08/6a73efc417a30.png"), "", nil, intPtr(2017), 0, false, true},
	{"DesiVPS", "desivps", strPtr("https://desivps.com"), strPtr("https://nodecompass.com/uploads/logos/2026/05/6a0af26667838.png"), "A company based in India offering highly cost-effective VPS and server solutions.", strPtr("DesiVPS LLC"), intPtr(2019), 4.0, false, true},
	{"FlipperHost", "flipperhost", strPtr("https://flipperhost.com"), strPtr("https://nodecompass.com/uploads/logos/2026/11/bc654402aeb2e59606f0ca7fdf2b7cbd.png"), "", strPtr("Invest Lion Company"), intPtr(2009), 0, false, true},
	{"GoMami", "gomami", strPtr("https://gomami.com"), strPtr("https://nodecompass.com/uploads/logos/2026/11/75e17c332b4c9290b5c08f16b2bb19d6.png"), "All data center VPS features: Premium routes for China's three major networks — China Telecom CN2 GIA, China Unicom and China Mobile.", strPtr("GoMami Networks LLC"), intPtr(2026), 0, false, true},
	{"HostCram", "hostcram", strPtr("https://hostcram.com"), strPtr("https://nodecompass.com/uploads/logos/2026/05/6a06c1feb67b2.png"), "Established brand with a stellar reputation in the industry. Fast, stable, and high-performance!", strPtr("HostCram LLC"), intPtr(2015), 4.5, false, true},
	{"SmartHost", "smarthost", strPtr("https://smarthost.com"), strPtr("https://nodecompass.com/uploads/logos/2026/08/6a7301a9c47c5.png"), "SmartHost LLC is a privately owned company based in Henderson Nevada, United States. Formed in 1998.", strPtr("SmartHost LLC"), intPtr(1998), 0, false, true},
	{"SmokyHosts", "smokyhosts", strPtr("https://smokyhosts.com"), strPtr("https://nodecompass.com/uploads/logos/2026/11/a2f7a6e6bdf5b4dbf511f2a28c1a1ab9.png"), "", strPtr("Nish Knowledge Factory Initiated (OPC)"), intPtr(2004), 0, false, true},
	{"野草云", "yecaoyun", strPtr("https://yecaoyun.com"), strPtr("https://nodecompass.com/uploads/logos/2026/09/51f8293e7f6e4f2cb114ba680ef87bc5.png"), "", nil, nil, 0, false, true},
	{"Soutarmc", "soutarmc", strPtr("https://soutarmc.com"), nil, "", nil, nil, 0, false, true},
	{"RealtoxMedia", "realtoxmedia", strPtr("https://realtoxmedia.com"), nil, "", nil, nil, 0, false, true},
	{"Others", "others", nil, nil, "Some uncategorized packages are listed here.", nil, nil, 0, false, true},
}

var seedProducts = []seedProduct{
	{"Special A4", "dedirock", 1, 2048, 30, floatPtr(2048), 1, 1, []string{"Los Angeles"}, floatPtr(1.07), floatPtr(12.88), "USD", nil, nil, nil, "unknown", nil, nil, nil, strPtr("1Gbps"), nil, []string{"High Value"}, true, 950, 30},
	{"Yearly Promo Economy", "dedirock", 1, 2048, 20, floatPtr(2048), 1, 0, []string{"Los Angeles", "New York"}, floatPtr(1.49), floatPtr(17.88), "USD", nil, nil, nil, "unknown", nil, nil, nil, strPtr("1Gbps"), nil, []string{}, true, 100, 32},
	{"High-RAM VPS NY A1", "dedirock", 1, 8192, 20, floatPtr(2048), 1, 0, []string{"New York"}, floatPtr(2.07), floatPtr(24.88), "USD", nil, nil, nil, "unknown", nil, nil, nil, strPtr("1Gbps"), nil, []string{"High Value"}, true, 350, 31},
	{"2GB KVM Special", "racknerd", 2, 2048, 35, floatPtr(5120), 1, 0, []string{"Chicago", "Los Angeles", "New York", "San Jose", "Seattle"}, floatPtr(3.00), floatPtr(35.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, true, 900, 40},
	{"4GB KVM Special", "racknerd", 3, 4096, 60, floatPtr(7168), 1, 0, []string{"Chicago", "Los Angeles", "New York", "San Jose", "Seattle"}, floatPtr(5.00), floatPtr(59.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 600, 41},
	{"1GB KVM Special", "racknerd", 1, 1024, 20, floatPtr(3072), 1, 0, []string{"Chicago", "Los Angeles", "New York", "San Jose", "Seattle"}, floatPtr(1.83), floatPtr(21.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 200, 42},
	{"HK-Intel-MF-2C4G", "yecaoyun", 2, 4096, 50, floatPtr(700), 1, 1, []string{"Hong Kong"}, floatPtr(3.10), floatPtr(37.15), "USD", floatPtr(248), strPtr("CNY"), strPtr("year"), "in", nil, strPtr("Intel"), nil, strPtr("200Mbps"), nil, []string{}, true, 850, 35},
	{"HK-Intel-MF-4C8G", "yecaoyun", 4, 8192, 90, floatPtr(800), 1, 1, []string{"Hong Kong"}, floatPtr(4.84), floatPtr(58.13), "USD", floatPtr(388), strPtr("CNY"), strPtr("year"), "in", nil, strPtr("Intel"), nil, strPtr("200Mbps"), nil, []string{}, true, 550, 36},
	{"HK-Intel-MF-2C1G", "yecaoyun", 2, 1024, 10, floatPtr(500), 1, 1, []string{"Hong Kong"}, floatPtr(1.47), floatPtr(17.68), "USD", floatPtr(118), strPtr("CNY"), strPtr("year"), "in", nil, strPtr("Intel"), nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/76"), []string{}, false, 150, 37},
	{"HK-Intel-MF-2C2G", "yecaoyun", 2, 2048, 30, floatPtr(600), 1, 1, []string{"Hong Kong"}, floatPtr(1.72), floatPtr(20.67), "USD", floatPtr(138), strPtr("CNY"), strPtr("year"), "in", nil, strPtr("Intel"), nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/77"), []string{}, false, 120, 38},
	{"Flipper KVM8GB", "flipperhost", 7, 8192, 150, floatPtr(20480), 1, 0, []string{"Los Angeles", "New York"}, floatPtr(8.33), floatPtr(99.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 90, 2},
	{"Flipper KVM6GB", "flipperhost", 5, 6144, 100, floatPtr(12288), 1, 0, []string{"Los Angeles", "New York"}, floatPtr(6.67), floatPtr(79.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 85, 3},
	{"Flipper KVM5GB", "flipperhost", 4, 5120, 75, floatPtr(10240), 1, 0, []string{"Los Angeles", "New York"}, floatPtr(5.83), floatPtr(69.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 80, 4},
	{"Flipper KVM4GB", "flipperhost", 3, 4096, 60, floatPtr(8192), 1, 0, []string{"Los Angeles", "New York"}, floatPtr(5.00), floatPtr(59.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 75, 5},
	{"Flipper KVM3GB", "flipperhost", 2, 3072, 45, floatPtr(7168), 1, 0, []string{"Los Angeles", "New York"}, floatPtr(3.33), floatPtr(39.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 70, 6},
	{"Flipper KVM2GB", "flipperhost", 2, 2048, 35, floatPtr(5120), 1, 0, []string{"Los Angeles", "New York"}, floatPtr(2.49), floatPtr(29.90), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{}, false, 65, 7},
	{"Standard storage VPS", "smokyhosts", 1, 1024, 1024, floatPtr(10240), 1, 0, []string{"New York"}, floatPtr(3.00), floatPtr(35.95), "USD", nil, nil, nil, "in", nil, nil, nil, nil, nil, []string{"Storage VPS"}, false, 60, 8},
	{"5020 VPS", "smokyhosts", 4, 8192, 80, floatPtr(2048), 1, 0, []string{"Los Angeles"}, floatPtr(4.18), floatPtr(50.20), "USD", nil, nil, nil, "in", nil, nil, nil, nil, nil, []string{}, false, 55, 9},
	{"4020 VPS", "smokyhosts", 2, 4096, 40, floatPtr(1024), 1, 0, []string{"Los Angeles"}, floatPtr(3.35), floatPtr(40.20), "USD", nil, nil, nil, "in", nil, nil, nil, nil, nil, []string{}, false, 50, 10},
	{"2020 VPS", "smokyhosts", 1, 1024, 10, floatPtr(1024), 1, 0, []string{"Los Angeles"}, floatPtr(1.68), floatPtr(20.20), "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/116"), []string{}, false, 45, 11},
	{"768MB Black Friday KVM VPS", "chicagovps", 1, 768, 15, floatPtr(20480), 1, 0, []string{"New York"}, floatPtr(0.75), floatPtr(9.00), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), strPtr("https://nodecompass.com/product/71"), []string{}, false, 750, 45},
	{"2GB Black Friday KVM VPS", "chicagovps", 1, 2048, 30, floatPtr(20480), 1, 0, []string{"New York"}, floatPtr(1.08), floatPtr(13.00), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), strPtr("https://nodecompass.com/product/72"), []string{"Windows"}, false, 450, 46},
	{"4GB Black Friday KVM VPS", "chicagovps", 3, 4096, 80, floatPtr(20480), 1, 0, []string{"New York"}, floatPtr(2.17), floatPtr(26.00), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, strPtr("1Gbps"), nil, []string{"Windows"}, false, 100, 47},
	{"Xmas-1GB", "desivps", 1, 1024, 15, floatPtr(3072), 1, 0, []string{"San Jose"}, floatPtr(0.97), floatPtr(11.60), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("10Gbps"), strPtr("https://nodecompass.com/product/19"), []string{}, false, 500, 48},
	{"Ryzen 765 MB", "desivps", 1, 765, 8, floatPtr(1024), 1, 0, []string{"San Jose"}, floatPtr(0.99), floatPtr(11.90), "USD", nil, nil, nil, "in", nil, strPtr("AMD Ryzen"), nil, nil, strPtr("https://nodecompass.com/product/14"), []string{}, false, 95, 49},
	{"Ryzen 1.5 GB", "desivps", 1, 1536, 15, floatPtr(2048), 1, 0, []string{"San Jose"}, floatPtr(1.58), floatPtr(18.90), "USD", nil, nil, nil, "in", nil, strPtr("AMD Ryzen"), nil, nil, strPtr("https://nodecompass.com/product/15"), []string{}, false, 90, 50},
	{"Storage-128G-y", "alphavps", 1, 512, 128, floatPtr(500), 1, 1, []string{"Sofia"}, floatPtr(1.37), floatPtr(16.42), "USD", floatPtr(15), strPtr("EUR"), strPtr("year"), "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/53"), []string{"Storage VPS"}, false, 110, 51},
	{"2H2G", "alphavps", 2, 2048, 15, floatPtr(1024), 1, 1, []string{"Los Angeles", "Sofia"}, floatPtr(1.82), floatPtr(21.78), "USD", floatPtr(19.90), strPtr("EUR"), strPtr("year"), "in", nil, nil, nil, nil, nil, []string{}, false, 105, 52},
	{"Black Friday 2025", "smarthost", 1, 1024, 10, floatPtr(1024), 1, 1, []string{"Amsterdam", "Frankfurt", "New York", "Singapore", "Sydney", "Tokyo", "Worcestershire"}, floatPtr(1.58), floatPtr(19.00), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("1Gbps"), strPtr("https://nodecompass.com/product/81"), []string{}, false, 800, 53},
	{"CMIN2/9929-1C1G-Annual", "dedione", 1, 1024, 10, floatPtr(500), 1, 2, []string{"Los Angeles"}, floatPtr(2.50), floatPtr(29.99), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/64"), []string{"9929 CMIN2"}, false, 650, 54},
	{"Premium CN 1C1G-Annual", "dedione", 1, 1024, 10, floatPtr(500), 1, 2, []string{"Los Angeles"}, floatPtr(4.92), floatPtr(59.00), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/61"), []string{"Premium CN"}, false, 130, 55},
	{"CMIN2/9929-2C2G-Annual", "dedione", 2, 2048, 20, floatPtr(2048), 1, 2, []string{"Los Angeles"}, floatPtr(5.00), floatPtr(59.99), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/65"), []string{"9929 CMIN2"}, false, 125, 56},
	{"CMIN2/9929-3C3G-Annual", "dedione", 3, 3072, 30, floatPtr(1536), 1, 2, []string{"Los Angeles"}, floatPtr(7.50), floatPtr(89.99), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/66"), []string{"9929 CMIN2"}, false, 120, 57},
	{"Premium CN 2C2G-Annual", "dedione", 2, 2048, 20, floatPtr(1024), 1, 2, []string{"Los Angeles"}, floatPtr(9.83), floatPtr(118.00), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/62"), []string{"Premium CN"}, false, 115, 58},
	{"Premium CN 3C3G-Annual", "dedione", 3, 3072, 30, floatPtr(1536), 1, 2, []string{"Los Angeles"}, floatPtr(14.75), floatPtr(177.00), "USD", nil, nil, nil, "in", nil, nil, nil, strPtr("200Mbps"), strPtr("https://nodecompass.com/product/63"), []string{"Premium CN"}, false, 110, 59},
	{"FRA.Pulse.Nano", "gomami", 2, 2048, 40, floatPtr(1024), 1, 0, []string{"Frankfurt"}, floatPtr(29.00), nil, "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/114"), []string{"Premium CN"}, false, 60, 12},
	{"LAX.Pulse.Nano", "gomami", 2, 2048, 40, floatPtr(1024), 1, 0, []string{"Los Angeles"}, floatPtr(29.00), nil, "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/105"), []string{"Premium CN"}, false, 58, 13},
	{"HKG.Pulse.Nano", "gomami", 2, 2048, 40, floatPtr(500), 1, 0, []string{"Hong Kong"}, floatPtr(49.00), nil, "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/112"), []string{"Premium CN"}, false, 56, 14},
	{"FRA.Pulse.Mini", "gomami", 2, 4096, 60, floatPtr(2048), 1, 0, []string{"Frankfurt"}, floatPtr(59.00), nil, "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/115"), []string{"Premium CN"}, false, 54, 15},
	{"HKG.Pulse.Mini", "gomami", 2, 4096, 60, floatPtr(1024), 1, 0, []string{"Hong Kong"}, floatPtr(59.00), nil, "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/113"), []string{"Premium CN"}, false, 52, 16},
	{"LAX.Pulse.Mini", "gomami", 2, 4096, 60, floatPtr(2048), 1, 0, []string{"Los Angeles"}, floatPtr(59.00), nil, "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/106"), []string{"Premium CN"}, false, 50, 17},
	{"LAX.Pulse.Air", "gomami", 4, 8192, 80, floatPtr(1024), 1, 0, []string{"Los Angeles"}, floatPtr(129.00), nil, "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/107"), []string{"Premium CN"}, false, 48, 18},
	{"JPN.Pulse.Nano", "gomami", 2, 2048, 40, floatPtr(500), 1, 0, []string{"Tokyo"}, floatPtr(29.00), nil, "USD", nil, nil, nil, "out", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/110"), []string{"Premium CN"}, false, 40, 19},
	{"SIN.Pulse.Nano", "gomami", 2, 2048, 40, floatPtr(500), 1, 0, []string{"Singapore"}, floatPtr(29.00), nil, "USD", nil, nil, nil, "out", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/108"), []string{"Premium CN"}, false, 38, 20},
	{"JPN.Pulse.Mini", "gomami", 2, 4096, 60, floatPtr(1024), 1, 0, []string{"Tokyo"}, floatPtr(49.00), nil, "USD", nil, nil, nil, "out", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/111"), []string{"Premium CN"}, false, 36, 21},
	{"SIN.Pulse.Mini", "gomami", 2, 4096, 60, floatPtr(1024), 1, 0, []string{"Singapore"}, floatPtr(49.00), nil, "USD", nil, nil, nil, "out", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/109"), []string{"Premium CN"}, false, 34, 22},
	{"SYD Knight VPS", "soutarmc", 1, 1024, 10, floatPtr(1024), 1, 0, []string{"Sydney"}, floatPtr(1.25), floatPtr(15.00), "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/102"), []string{}, false, 40, 60},
	{"Knight VPS", "soutarmc", 1, 1024, 0, floatPtr(1024), 1, 0, []string{"New York"}, floatPtr(1.25), floatPtr(15.00), "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/99"), []string{}, false, 38, 61},
	{"SYD Baron VPS", "soutarmc", 1, 2048, 15, floatPtr(1024), 1, 0, []string{"Sydney"}, floatPtr(1.75), floatPtr(21.00), "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/103"), []string{}, false, 36, 62},
	{"Baron VPS", "soutarmc", 1, 2048, 15, floatPtr(1024), 1, 0, []string{"New York"}, floatPtr(1.75), floatPtr(21.00), "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/100"), []string{}, false, 34, 63},
	{"SYD Earl VPS", "soutarmc", 2, 2048, 20, floatPtr(1024), 1, 0, []string{"Sydney"}, floatPtr(2.50), floatPtr(30.00), "USD", nil, nil, nil, "in", nil, nil, nil, nil, nil, []string{}, false, 32, 64},
	{"Earl VPS", "soutarmc", 2, 2048, 20, floatPtr(2048), 1, 0, []string{"New York"}, floatPtr(2.50), floatPtr(30.00), "USD", nil, nil, nil, "in", nil, nil, nil, nil, nil, []string{}, false, 30, 65},
	{"Special 1", "realtoxmedia", 1, 1024, 25, floatPtr(2048), 1, 1, []string{"Dusseldorf"}, floatPtr(0.91), floatPtr(10.95), "USD", floatPtr(10), strPtr("EUR"), strPtr("year"), "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/93"), []string{}, false, 100, 66},
	{"Special 2", "realtoxmedia", 1, 6144, 50, floatPtr(10240), 1, 1, []string{"Dusseldorf"}, floatPtr(2.74), floatPtr(32.84), "USD", floatPtr(30), strPtr("EUR"), strPtr("year"), "in", nil, nil, nil, nil, nil, []string{}, false, 90, 67},
	{"LayerOne Nano", "others", 1, 1024, 20, floatPtr(1024), 1, 1, []string{"Tampa"}, floatPtr(1.13), floatPtr(13.61), "USD", nil, nil, nil, "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/46"), []string{}, false, 88, 68},
	{"MSK-0", "others", 1, 768, 10, floatPtr(5120), 1, 0, []string{"Moscow"}, floatPtr(1.14), nil, "USD", floatPtr(94), strPtr("RUB"), strPtr("month"), "in", nil, nil, nil, nil, strPtr("https://nodecompass.com/product/98"), []string{}, false, 86, 69},
	{"1GB Value VPS BF Special", "others", 1, 1024, 15, floatPtr(1024), 1, 1, []string{"Detroit"}, floatPtr(1.42), floatPtr(17.00), "USD", nil, nil, nil, "in", nil, strPtr("AMD EPYC"), nil, nil, strPtr("https://nodecompass.com/product/83"), []string{"AMD EPYC"}, false, 84, 70},
	{"Virtual-1", "others", 1, 4096, 25, floatPtr(1024), 1, 1, []string{"Frankfurt"}, floatPtr(1.67), floatPtr(20.00), "USD", nil, nil, nil, "in", nil, strPtr("AMD EPYC"), nil, nil, strPtr("https://nodecompass.com/product/60"), []string{"AMD EPYC", "Caution"}, false, 82, 71},
	{"Gigabit KVM VPS1", "others", 1, 1024, 10, floatPtr(1024), 1, 1, []string{"Dallas", "Los Angeles", "Miami", "New York", "Portland", "Salt Lake"}, floatPtr(1.75), floatPtr(21.00), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, nil, strPtr("https://nodecompass.com/product/75"), []string{}, false, 80, 72},
	{"1GB Ryzen 7950X VPS BF Special", "others", 1, 1024, 15, floatPtr(1024), 1, 1, []string{"Detroit"}, floatPtr(2.83), floatPtr(34.00), "USD", nil, nil, nil, "in", nil, strPtr("AMD Ryzen 7950X"), nil, nil, nil, []string{"AMD EPYC"}, false, 78, 73},
	{"LNX-YEARLY-PRO-KVM", "others", 4, 4096, 80, nil, 1, 1, []string{"Amsterdam"}, floatPtr(2.92), floatPtr(34.99), "USD", nil, nil, nil, "in", strPtr("KVM"), nil, nil, nil, nil, []string{"Unlimited"}, false, 76, 74},
}

// seed inserts the catalog when the providers table is empty.
// Returns (providers, products, skipped).
func seed() (int, int, bool) {
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM providers`).Scan(&count); err != nil {
		panic(err)
	}
	if count > 0 {
		return 0, 0, true
	}
	pids := map[string]int64{}
	for _, p := range seedProviders {
		prem, ver := 0, 0
		if p.Premium {
			prem = 1
		}
		if p.Verified {
			ver = 1
		}
		res, err := db.Exec(`INSERT INTO providers
			(name, slug, website, logo_url, description, company, founded, rating, premium, verified, telegram, region, is_default)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.Name, p.Slug, p.Website, p.LogoURL, p.Description, p.Company, p.Founded, p.Rating, prem, ver, nil, nil, 1)
		if err != nil {
			panic(err)
		}
		id, _ := res.LastInsertId()
		pids[p.Slug] = id
	}
	n := 0
	for i, row := range seedProducts {
		locs, _ := json.Marshal(row.Locations)
		tags, _ := json.Marshal(row.Tags)
		trafficUnlimited := 0
		if row.TrafficGB == nil {
			trafficUnlimited = 1
		}
		slug := slugifyProduct(row.Name) + "-" + fmt.Sprint(i+1)
		createdAt := fmt.Sprintf("-%d days", row.DaysAgo)
		feat := 0
		if row.Featured {
			feat = 1
		}
		_, err := db.Exec(`INSERT INTO products
			(provider_id, name, slug, cpu, ram_mb, storage_gb, traffic_gb, traffic_unlimited,
			 ipv4, ipv6, locations, price_month, price_year, currency,
			 original_price, original_currency, original_period, stock,
			 virtualization, cpu_model, disk_type, port_speed, source_url, tags,
			 featured, hot_score, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, datetime('now', ?))`,
			pids[row.ProviderSlug], row.Name, slug, row.CPU, row.RAMMB, row.StorageGB,
			row.TrafficGB, trafficUnlimited, row.IPv4, row.IPv6, string(locs),
			row.PriceMonth, row.PriceYear, row.Currency,
			row.OrigPrice, row.OrigCurrency, row.OrigPeriod, row.Stock,
			row.Virt, row.CPUModel, row.DiskType, row.PortSpeed, row.SourceURL,
			string(tags), feat, row.HotScore, createdAt)
		if err != nil {
			panic(err)
		}
		n++
	}
	return len(seedProviders), n, false
}
