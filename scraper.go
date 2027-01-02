// Provider/product scraper (goquery + net/http).
// Heuristic extraction, same rules as the Node version: results are always
// shown to the admin for review/edit before they are saved.
package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
)

// scraperUA is a desktop Chrome UA. Provider storefronts (e.g. RackNerd's
// my.racknerd.com WHMCS store) sit behind Cloudflare, which returns 403 to
// bot UAs — even a Chrome UA fails there on TLS fingerprint, so the crawl
// must start at the provider's public site (www.racknerd.com), never the
// WHMCS store host.
const scraperUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

var knownCities = []string{"Los Angeles", "New York", "San Jose", "Seattle", "Chicago", "Dallas",
	"Miami", "Portland", "Salt Lake", "Tampa", "Detroit", "Ashburn", "Atlanta", "Buffalo", "Phoenix",
	"Hong Kong", "Tokyo", "Singapore", "Sydney", "Seoul", "Osaka", "Taipei", "Mumbai",
	"London", "Frankfurt", "Amsterdam", "Paris", "Dusseldorf", "Sofia", "Moscow",
	"Toronto", "Montreal", "Vancouver", "Melbourne", "Auckland", "Johannesburg",
	"Worcestershire", "Roubaix", "Falkenstein", "Helsinki", "Stockholm", "Zurich", "Vienna", "Aydin", "Istanbul", "Karachi", "Dublin", "Beauharnois",
	"Denver", "Las Vegas", "Houston", "San Francisco", "San Diego", "Sacramento", "Fremont", "Boston", "Washington", "Philadelphia", "Pittsburgh", "Charlotte", "Raleigh", "Nashville", "Memphis", "Kansas City", "St Louis", "Minneapolis", "Milwaukee", "Cleveland", "Columbus", "Cincinnati", "Indianapolis", "Tucson", "Albuquerque", "Salt Lake City", "Boise", "Reno", "Honolulu", "Anchorage", "Jacksonville", "Orlando", "New Orleans", "Oklahoma City", "Austin", "San Antonio", "El Paso", "Bend", "Spokane", "Calgary", "Edmonton", "Ottawa", "Winnipeg", "Quebec City", "Mexico City", "Sao Paulo", "Santiago", "Buenos Aires", "Bogota", "Lima", "Manchester", "Maidenhead", "Birmingham", "Edinburgh", "Glasgow", "Cardiff", "Berlin", "Munich", "Hamburg", "Nuremberg", "Stuttgart", "Cologne", "Dortmund", "Rotterdam", "Brussels", "Luxembourg", "Marseille", "Lyon", "Strasbourg", "Gravelines", "Madrid", "Barcelona", "Lisbon", "Milan", "Rome", "Warsaw", "Krakow", "Prague", "Budapest", "Bucharest", "Athens", "Copenhagen", "Oslo", "Reykjavik", "Tallinn", "Riga", "Vilnius", "Kyiv", "Kiev", "Chisinau", "Belgrade", "Zagreb", "Ljubljana", "Bratislava", "Saint Petersburg", "Novosibirsk", "Ankara", "Izmir", "Bursa", "Dubai", "Doha", "Riyadh", "Tel Aviv", "Cairo", "Lagos", "Nairobi", "Cape Town", "Delhi", "Bangalore", "Chennai", "Hyderabad", "Pune", "Kolkata", "Lahore", "Dhaka", "Bangkok", "Kuala Lumpur", "Jakarta", "Manila", "Ho Chi Minh", "Hanoi", "Shanghai", "Beijing", "Shenzhen", "Guangzhou", "Chengdu", "Wuhan", "Nanjing", "Hangzhou", "Macau", "Taichung", "Kaohsiung", "Busan", "Nagoya", "Fukuoka", "Perth", "Brisbane", "Adelaide", "Canberra", "Wellington", "Christchurch", "Almaty", "Tbilisi", "Yerevan", "Baku", "Tashkent", "Colombo", "Kathmandu", "Ulaanbaatar"}

// locCodes maps datacenter/airport codes to the city name in knownCities.
// Provider pages often encode the location as a code, never as a full city
// name: DMIT plan names ("LAX.AN5.Pro.MINI") and plan-group attributes
// (data-loc="lax"). The code list mirrors knownCities so every code has
// a city the storefront already displays.
var locCodes = []struct{ code, city string }{
	{"lax", "Los Angeles"}, {"nyc", "New York"}, {"sjc", "San Jose"}, {"sea", "Seattle"},
	{"chi", "Chicago"}, {"dal", "Dallas"}, {"mia", "Miami"}, {"pdx", "Portland"},
	{"slc", "Salt Lake"}, {"tpa", "Tampa"}, {"dtw", "Detroit"}, {"ash", "Ashburn"},
	{"atl", "Atlanta"}, {"buf", "Buffalo"}, {"phx", "Phoenix"}, {"hkg", "Hong Kong"}, {"tyo", "Tokyo"},
	{"sin", "Singapore"}, {"syd", "Sydney"}, {"seo", "Seoul"}, {"osa", "Osaka"},
	{"tpe", "Taipei"}, {"bom", "Mumbai"}, {"lon", "London"}, {"fra", "Frankfurt"},
	{"ams", "Amsterdam"}, {"par", "Paris"}, {"dus", "Dusseldorf"}, {"sof", "Sofia"},
	{"mow", "Moscow"}, {"tor", "Toronto"}, {"mtl", "Montreal"}, {"van", "Vancouver"},
	{"mel", "Melbourne"}, {"akl", "Auckland"}, {"jnb", "Johannesburg"},
	{"hel", "Helsinki"}, {"sto", "Stockholm"}, {"zrh", "Zurich"}, {"vie", "Vienna"},
	{"fks", "Falkenstein"},
	{"den", "Denver"}, {"las", "Las Vegas"}, {"hou", "Houston"}, {"sfo", "San Francisco"}, {"san", "San Diego"}, {"smf", "Sacramento"}, {"bos", "Boston"}, {"iad", "Washington"}, {"phl", "Philadelphia"}, {"pit", "Pittsburgh"}, {"clt", "Charlotte"}, {"rdu", "Raleigh"}, {"bna", "Nashville"}, {"mem", "Memphis"}, {"mci", "Kansas City"}, {"stl", "St Louis"}, {"msp", "Minneapolis"}, {"mke", "Milwaukee"}, {"cle", "Cleveland"}, {"cmh", "Columbus"}, {"cvg", "Cincinnati"}, {"ind", "Indianapolis"}, {"tus", "Tucson"}, {"abq", "Albuquerque"}, {"boi", "Boise"}, {"rno", "Reno"}, {"hnl", "Honolulu"}, {"anc", "Anchorage"}, {"jax", "Jacksonville"}, {"mco", "Orlando"}, {"msy", "New Orleans"}, {"okc", "Oklahoma City"}, {"aus", "Austin"}, {"sat", "San Antonio"}, {"elp", "El Paso"}, {"geg", "Spokane"}, {"yyc", "Calgary"}, {"yeg", "Edmonton"}, {"yow", "Ottawa"}, {"ywg", "Winnipeg"}, {"yqb", "Quebec City"}, {"mex", "Mexico City"}, {"gru", "Sao Paulo"}, {"scl", "Santiago"}, {"eze", "Buenos Aires"}, {"bog", "Bogota"}, {"lim", "Lima"}, {"man", "Manchester"}, {"bhx", "Birmingham"}, {"edi", "Edinburgh"}, {"gla", "Glasgow"}, {"cwl", "Cardiff"}, {"ber", "Berlin"}, {"muc", "Munich"}, {"ham", "Hamburg"}, {"nue", "Nuremberg"}, {"str", "Stuttgart"}, {"cgn", "Cologne"}, {"dtm", "Dortmund"}, {"rtm", "Rotterdam"}, {"bru", "Brussels"}, {"lux", "Luxembourg"}, {"mrs", "Marseille"}, {"lys", "Lyon"}, {"sxb", "Strasbourg"}, {"mad", "Madrid"}, {"bcn", "Barcelona"}, {"lis", "Lisbon"}, {"mxp", "Milan"}, {"fco", "Rome"}, {"waw", "Warsaw"}, {"krk", "Krakow"}, {"prg", "Prague"}, {"bud", "Budapest"}, {"otp", "Bucharest"}, {"ath", "Athens"}, {"cph", "Copenhagen"}, {"osl", "Oslo"}, {"kef", "Reykjavik"}, {"tll", "Tallinn"}, {"rix", "Riga"}, {"vno", "Vilnius"}, {"kbp", "Kyiv"}, {"kiv", "Chisinau"}, {"beg", "Belgrade"}, {"zag", "Zagreb"}, {"lju", "Ljubljana"}, {"bts", "Bratislava"}, {"led", "Saint Petersburg"}, {"ovb", "Novosibirsk"}, {"esb", "Ankara"}, {"adb", "Izmir"}, {"dxb", "Dubai"}, {"doh", "Doha"}, {"ruh", "Riyadh"}, {"tlv", "Tel Aviv"}, {"cai", "Cairo"}, {"los", "Lagos"}, {"nbo", "Nairobi"}, {"cpt", "Cape Town"}, {"del", "Delhi"}, {"blr", "Bangalore"}, {"maa", "Chennai"}, {"hyd", "Hyderabad"}, {"pnq", "Pune"}, {"ccu", "Kolkata"}, {"lhe", "Lahore"}, {"dac", "Dhaka"}, {"bkk", "Bangkok"}, {"kul", "Kuala Lumpur"}, {"cgk", "Jakarta"}, {"mnl", "Manila"}, {"sgn", "Ho Chi Minh"}, {"han", "Hanoi"}, {"sha", "Shanghai"}, {"pek", "Beijing"}, {"szx", "Shenzhen"}, {"can", "Guangzhou"}, {"ctu", "Chengdu"}, {"wuh", "Wuhan"}, {"nkg", "Nanjing"}, {"hgh", "Hangzhou"}, {"mfm", "Macau"}, {"rmq", "Taichung"}, {"khh", "Kaohsiung"}, {"pus", "Busan"}, {"ngo", "Nagoya"}, {"fuk", "Fukuoka"}, {"per", "Perth"}, {"bne", "Brisbane"}, {"adl", "Adelaide"}, {"cbr", "Canberra"}, {"wlg", "Wellington"}, {"chc", "Christchurch"}, {"ala", "Almaty"}, {"tbs", "Tbilisi"}, {"evn", "Yerevan"}, {"gyd", "Baku"}, {"tas", "Tashkent"}, {"cmb", "Colombo"}, {"ktm", "Kathmandu"}, {"ubn", "Ulaanbaatar"},
}

var locCodeToCity = func() map[string]string {
	m := make(map[string]string, len(locCodes))
	for _, lc := range locCodes {
		m[lc.code] = lc.city
	}
	return m
}()

// visibleText returns a selection's text with non-product chrome removed:
// <script>/<style>/<noscript> (invisible code), page navigation and
// chrome (<nav>/<header>/<footer>, .breadcrumb, .navbar), hidden
// elements and display:none nodes. goquery's .Text() includes all of
// it, so a city named only in page chrome — a "Seoul" in a footer link
// list, a "Los Angeles" in the header nav, an <option> in a hidden
// form — would otherwise be matched as a location of every plan on
// the page. The clone is cleaned, the original selection untouched.
func visibleText(s *goquery.Selection) string {
	if s == nil || s.Length() == 0 {
		return ""
	}
	clone := s.Clone()
	clone.Find("script, style, noscript, nav, header, footer, .breadcrumb, .navbar, [hidden]").Remove()
	clone.Find("[style]").Each(func(_ int, el *goquery.Selection) {
		if st, ok := el.Attr("style"); ok && strings.Contains(strings.ToLower(st), "display:none") {
			el.Remove()
		}
	})
	return wsRe.ReplaceAllString(strings.TrimSpace(clone.Text()), " ")
}

// inChrome reports whether el sits inside page chrome (nav/header/
// footer/breadcrumb/navbar): headings there name the page, not a
// product — a WHMCS store page's breadcrumb ("Index.php") must never
// become a product name.
func inChrome(el *goquery.Selection) bool {
	chrome := false
	el.Parents().EachWithBreak(func(_ int, anc *goquery.Selection) bool {
		switch goquery.NodeName(anc) {
		case "nav", "header", "footer":
			chrome = true
			return false
		}
		if cls, ok := anc.Attr("class"); ok {
			lc := strings.ToLower(cls)
			if strings.Contains(lc, "breadcrumb") || strings.Contains(lc, "navbar") ||
				strings.Contains(lc, "site-header") || strings.Contains(lc, "site-footer") {
				chrome = true
				return false
			}
		}
		return true
	})
	return chrome
}

// groupLocCode reads a plan group's data-loc attribute from the closest
// ancestor that carries it (DMIT pricing groups:
// <div class="plan-group" data-loc="lax" ...>). Unlike groupLabel it
// returns only the raw location code, so the caller can map it to a city
// without the series/network tokens. "" when the block has no group.
func groupLocCode(el *goquery.Selection) string {
	loc := ""
	el.Parents().EachWithBreak(func(_ int, anc *goquery.Selection) bool {
		if v, ok := anc.Attr("data-loc"); ok && strings.TrimSpace(v) != "" {
			loc = strings.ToLower(strings.TrimSpace(v))
			return false
		}
		return true
	})
	return loc
}

// extractLocations finds the cities a plan sells in. Sources, in order:
// full city names in the plan text, datacenter codes in the plan name or
// text (LAX/HKG/TYO, word-boundary matched so "LAX.AN5.Pro.MINI" hits),
// and extra codes handed in by the caller (e.g. the plan-group data-loc
// the block itself never mentions). Unknown codes are skipped, never
// guessed: a code with no city mapping contributes nothing.
func extractLocations(text, name string, extraCodes []string) []string {
	locations := []string{}
	add := func(city string) {
		for _, c := range locations {
			if c == city {
				return
			}
		}
		locations = append(locations, city)
	}
	// Spans of full city names in each string: a datacenter code that
	// is merely a word inside a city name must not add its own city —
	// uppercase "LOS ANGELES" (RackNerd WHMCS location options) is Los
	// Angeles, not Lagos (LOS); "SAN JOSE" is not San Diego (SAN).
	citySpans := func(s string) [][2]int {
		var spans [][2]int
		for _, c := range knownCities {
			re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(c) + `\b`)
			for _, m := range re.FindAllStringIndex(s, -1) {
				spans = append(spans, [2]int{m[0], m[1]})
			}
		}
		return spans
	}
	textSpans, nameSpans := citySpans(text), citySpans(name)
	for _, c := range knownCities {
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(c) + `\b`)
		if re.MatchString(text) {
			add(c)
		}
	}
	codeHit := func(re *regexp.Regexp, s string, spans [][2]int) bool {
		for _, m := range re.FindAllStringIndex(s, -1) {
			inside := false
			for _, sp := range spans {
				if m[0] >= sp[0] && m[1] <= sp[1] {
					inside = true
					break
				}
			}
			if !inside {
				return true
			}
		}
		return false
	}
	for _, lc := range locCodes {
		// Codes match uppercase only: case-insensitive "los"/"san"/"can"
		// would hit ordinary words ("Los Angeles" -> Lagos).
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(strings.ToUpper(lc.code)) + `\b`)
		if codeHit(re, name, nameSpans) || codeHit(re, text, textSpans) {
			add(lc.city)
		}
	}
	for _, code := range extraCodes {
		if city, ok := locCodeToCity[strings.ToLower(strings.TrimSpace(code))]; ok {
			add(city)
		}
	}
	return locations
}

// Stock lexicon for the generic lane, 30 languages:
// en zh tr de fr ru es pt it nl ja ko ar hi pl cs sv no da fi el hu
// ro uk vi th id ms fil he. Whole-page matching stays dangerous on
// shared order pages (see probeRabisuStock) — this only helps
// per-plan blocks and product-specific buy pages. Out words are
// always checked before in words: several in-stock phrases are
// substrings of the sold-out phrase (в наличии ⊂ нет в наличии,
// available ⊂ unavailable, stokta ⊂ stokta yok).
var outWordsRe = regexp.MustCompile(`(?i)out of stock|sold out|no longer available|unavailable` +
	`|缺货|缺貨|已售罄|售罄|无货|沒貨` +
	`|stokta yok|stok yok|tükendi|tukendi` +
	`|ausverkauft|nicht verfügbar|nicht verfugbar` +
	`|rupture de stock|en rupture|épuisé` +
	`|нет в наличии|нет на складе|распродано` +
	`|agotado|\bsin stock\b|fuera de stock` +
	`|esgotado|sem estoque` +
	`|esaurito|non disponibile` +
	`|uitverkocht|niet beschikbaar` +
	`|在庫なし|品切れ|売り切れ` +
	`|품절|재고 없음` +
	`|غير متوفر|نفدت الكمية|نفد المخزون` +
	`|स्टॉक में नहीं|उपलब्ध नहीं` +
	`|brak w magazynie|wyprzedane|niedostępny` +
	`|vyprodáno|skladem není` +
	`|slut i lager|utsålt` +
	`|utsolgt|ikke på lager` +
	`|udsolgt` +
	`|loppuunmyyty|ei varastossa` +
	`|εξαντλήθηκε|μη διαθέσιμο` +
	`|elfogyott|nincs készleten` +
	`|stoc epuizat|epuizat|indisponibil` +
	`|немає в наявності|розпродано` +
	`|hết hàng` +
	`|สินค้าหมด|หมดสต็อก` +
	`|stok habis|kehabisan stok` +
	`|tiada stok` +
	`|wala sa stock|ubos na` +
	`|אזל מהמלאי|לא במלאי`)

var inWordsRe = regexp.MustCompile(`(?i)in stock|available now` +
	`|有货|有貨|现货|現貨|库存充足` +
	`|stokta var` +
	`|auf lager|verfügbar` +
	`|en stock|disponible` +
	`|есть в наличии|в наличии` +
	`|em estoque|disponível` +
	`|in magazzino|disponibile` +
	`|op voorraad|beschikbaar` +
	`|在庫あり|在庫有り` +
	`|재고 있음|구매 가능` +
	`|متوفر|في المخزون` +
	`|स्टॉक में है|उपलब्ध है` +
	`|w magazynie|dostępny` +
	`|skladem|dostupné` +
	`|i lager|tillgänglig` +
	`|på lager|tilgjengelig|tilgængelig` +
	`|varastossa|saatavilla` +
	`|σε απόθεμα|διαθέσιμο` +
	`|készleten|elérhető` +
	`|în stoc|disponibil` +
	`|є в наявності|в наявності` +
	`|còn hàng|có sẵn` +
	`|มีสินค้า|พร้อมส่ง` +
	`|stok tersedia|dalam stok|tersedia` +
	`|may stock` +
	`|במלאי|זמין`)

var (
	priceMoRe1 = regexp.MustCompile(`(?i)\$ ?([\d,]+(?:\.\d{1,2})?)\s*/\s*(mo|month)`)
	priceMoRe2 = regexp.MustCompile(`(?i)([\d,]+(?:\.\d{1,2})?)\s*(USD|EUR|CNY|GBP)\s*/\s*(mo|month)`)
	priceYrRe  = regexp.MustCompile(`(?i)\$ ?([\d,]+(?:\.\d{1,2})?)\s*/\s*(yr|year|annually|annual)`)
	priceYr2Re = regexp.MustCompile(`(?i)\$ ?([\d,]+(?:\.\d{1,2})?)\s*/\s*(yr|year|annually|annual)`)
	// priceMonthlyLabelRe / priceYearlyLabelRe / priceQuarterlyLabelRe:
	// labelled bare prices ("Monthly: $2.50", "Yearly: $15.00") — no
	// "/mo" or "/yr" suffix. Common on Elementor/WordPress pricing
	// pages; the plain $X/mo patterns above never match them.
	priceMonthlyLabelRe   = regexp.MustCompile(`(?i)\bmonthly:?\s*\$ ?([\d,]+(?:\.\d{1,2})?)`)
	priceQuarterlyLabelRe = regexp.MustCompile(`(?i)\bquarterly:?\s*\$ ?([\d,]+(?:\.\d{1,2})?)`)
	priceYearlyLabelRe    = regexp.MustCompile(`(?i)\b(?:yearly|annually|annual):?\s*\$ ?([\d,]+(?:\.\d{1,2})?)`)
	cpuRe                 = regexp.MustCompile(`(?i)(\d+)\s*(?:vCPU|Virtual Cores?|vCores?|CPU|Cores?)\b`)
	ramRe                 = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(GB|G|MB)\b\s*(?:RAM|Memory|DDR\d?)`)
	storageRe             = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s*(TB|T|GB|G)\b\s*(?:PURE\s*)?(?:RAID-?\d*\s*)?(?:SSD|NVMe|HDD|Disk|Storage)`)
	trafficRe1            = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s*(TB|GB)\s*(?:Monthly\s*)?(?:Premium\s*)?(?:Traffic|Bandwidth|Transfer)`)
	trafficRe2            = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*@`)
	// trafficRe3: "1000GB Max" — a bare cap with no Traffic/Bandwidth
	// word (DMIT pricing cards). Only used when the two patterns above
	// did not match, so a storage figure is never mistaken for traffic.
	trafficRe3 = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*Max\b`)
	// trafficOnRe: "50TB on 10GB" — transfer on a port speed, the usual
	// dedicated-server phrasing. Group 3 is the port in Gbps. Only used
	// when trafficRe1/2/3 did not match, and the port only when portRe
	// did not match either.
	trafficOnRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s+on\s+(\d+(?:\.\d+)?)\s*GB\b`)
	// multRe: the "Nx" multiplier directly before a storage figure
	// ("2x 4TB SSD" is 8TB total, not 4TB).
	multRe      = regexp.MustCompile(`(?i)(\d+)\s*x\s*$`)
	unlimitedRe = regexp.MustCompile(`(?i)unlimited\s*(traffic|bandwidth|transfer)`)
	ipv4Re      = regexp.MustCompile(`(?i)(\d+)\s*IPv4`)
	ipv4FreeRe  = regexp.MustCompile(`(?i)(\d+)\s*Free IP`)
	ipv6Re      = regexp.MustCompile(`(?i)(\d+)\s*IPv6`)
	virtRe      = regexp.MustCompile(`(?i)\b(KVM|OpenVZ|LXC|Xen|Hyper-V|VMware)\b`)
	cpuModelRe  = regexp.MustCompile(`(?i)\b(AMD EPYC|AMD Ryzen(?: \d+)?|Intel Xeon(?: [A-Z0-9-]+)?|Xeon(?: [A-Z0-9]+){1,2}|Intel(?: Core)? i\d)\b`)
	// archARMRe / archX86Re: CPU architecture tokens in spec text.
	// ARM first: "Ampere" (Ampere Altra) and bare "ARM" both mean ARM64
	// servers; x86_64 covers the usual x86 spellings. Anything else
	// (e.g. a bare "64-bit") is not treated as an architecture signal.
	archARMRe  = regexp.MustCompile(`(?i)\b(ARM64|AArch64|ARM|Ampere)\b`)
	archX86Re  = regexp.MustCompile(`(?i)\b(x86_64|AMD64|x64)\b`)
	diskRe     = regexp.MustCompile(`(?i)\b(NVMe SSD|NVMe|SSD|HDD)\b`)
	portRe     = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(Gbps|Mbps)\b`)
	currencyRe = regexp.MustCompile(`(?i)\b(USD|EUR|CNY|GBP)\b`)
	wsRe       = regexp.MustCompile(`\s+`)
	rakBuyRe   = regexp.MustCompile(`jumpShopPriceCalculatorSample\(\s*'(\d+)'\s*,\s*'([A-Za-z0-9_]+)'`)
)

// ScrapedProduct is one recognized plan from a provider page.
type ScrapedProduct struct {
	Name             string   `json:"name"`
	CPU              *int64   `json:"cpu"`
	RAMMB            *int64   `json:"ram_mb"`
	StorageGB        *float64 `json:"storage_gb"`
	TrafficGB        *float64 `json:"traffic_gb"`
	TrafficUnlimited int      `json:"traffic_unlimited"`
	IPv4             int64    `json:"ipv4"`
	IPv6             int64    `json:"ipv6"`
	Locations        []string `json:"locations"`
	PriceMonth       *float64 `json:"price_month"`
	PriceYear        *float64 `json:"price_year"`
	Currency         string   `json:"currency"`
	Stock            string   `json:"stock"`
	Virtualization   *string  `json:"virtualization"`
	CPUModel         *string  `json:"cpu_model"`
	Arch             *string  `json:"arch"`
	DiskType         *string  `json:"disk_type"`
	PortSpeed        *string  `json:"port_speed"`
	BuyURL           *string  `json:"buy_url"`
	SourceURL        string   `json:"source_url"`
	Tags             []string `json:"tags"`
	// Category is the product line the plan was found on (e.g. "KVM VPS").
	// It is part of the identity: two lines can sell a same-named plan at
	// the same price (RackNerd KVM vs Ryzen "512 MB RAM VPS", $26.99/yr).
	Category string `json:"category"`
	// Source is "live" for the provider site, "archive" for a
	// web.archive.org snapshot of an older page.
	Source string `json:"source"`
	// SnapshotDate is the web.archive.org capture date ("2006-01-02")
	// for archive-sourced plans; empty for live plans. It is what
	// tells the admin (and the storefront) that the price is a
	// snapshot-time price, not a current one.
	SnapshotDate string `json:"snapshot_date"`
	// Delisted marks a plan that no longer appears on the live site
	// (historical snapshot, or a plan that vanished from a full scrape).
	Delisted bool `json:"delisted"`
}

type scrapedProvider struct {
	Name        string  `json:"name"`
	Website     string  `json:"website"`
	LogoURL     *string `json:"logo_url"`
	Description string  `json:"description"`
}

type scrapeResult struct {
	Provider  scrapedProvider  `json:"provider"`
	Products  []ScrapedProduct `json:"products"`
	FetchedAt string           `json:"fetched_at"`
	Note      string           `json:"note"`
	// Full is true when the crawl started at the provider homepage and
	// covered the whole site (sitemap + link discovery). Only a full
	// crawl may mark absent products delisted on apply: a scrape of one
	// category page must not delist the other categories.
	Full bool `json:"full"`
	// Single is true when the scrape covered one page only (no sitemap
	// discovery, no link following, no archive history). A single-page
	// scrape must never delist on apply, so Full is always false with it.
	Single bool `json:"single,omitempty"`
	// RuleResults is the per-rule breakdown (test-scrape): how many
	// products each rule recognized, and which rules did not run.
	RuleResults []scrapeRuleResult `json:"rule_results,omitempty"`
	// ConfigApplied is true when a provider crawl config was used.
	ConfigApplied bool `json:"config_applied,omitempty"`
	// PageChecks is the per-link 4-item verdict (test-scrape): for each
	// crawled page, whether it was judged a product page and which of
	// CPU/RAM/disk/IP hit.
	PageChecks []scrapePageCheck `json:"page_checks,omitempty"`
	// Review is the weak-signal list (test-scrape): candidate blocks
	// missing one of the 4 items, or with all 4 but no parseable price.
	// They are NOT imported; an admin confirms them by hand.
	Review []scrapeReviewItem `json:"review,omitempty"`
	// ArchiveStatus reports the archive-history phase clearly
	// ("archive: 35 history, 18 pages ok, 2 no snapshots, 1 unreachable"
	// or "archive: off (rule disabled)").
	ArchiveStatus string `json:"archive_status,omitempty"`
}

// whmcsGenericTitleParts are page-title segments that name the page,
// not the merchant: WHMCS store titles read "Shopping Cart - RackNerd"
// or "Client Area - RackNerd", and the first segment ("Shopping Cart")
// must never become the provider name.
var whmcsGenericTitleParts = []string{
	"shopping cart", "cart", "checkout", "client area", "store",
	"login", "sign in", "register", "support", "knowledgebase",
	"announcements", "affiliates",
}

// providerNameFromTitle derives a provider name from a page title: the
// first title segment (split on - | – —) that is not a generic page
// word. "RackNerd - Cheap VPS" -> "RackNerd"; "Shopping Cart -
// RackNerd" -> "RackNerd". "" when no segment qualifies — the caller
// falls back to the hostname.
func providerNameFromTitle(title string) string {
	for _, part := range regexp.MustCompile(`[-|–—]`).Split(title, -1) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		generic := false
		for _, g := range whmcsGenericTitleParts {
			if strings.EqualFold(part, g) {
				generic = true
				break
			}
		}
		if !generic {
			return part
		}
	}
	return ""
}

// extractProviderLogo finds a provider's logo on its homepage, best
// signal first: og:image, twitter:image, the favicon link, then the first
// image whose URL mentions "logo" (DMIT's logo is only that last one:
// <img src="/templates/dmit_theme_2020/dmit/assets/images/
// dmit_logo_with_text.svg">, no og:image anywhere). The live crawl and
// the archive fallback share this helper — the archive path used to
// check og:image only, which is why DMIT's logo was never captured
// (its live site 403s, so every DMIT scrape goes through the archive).
func extractProviderLogo(doc *goquery.Document, base string) *string {
	if v, ok := doc.Find(`meta[property="og:image"]`).First().Attr("content"); ok && strings.TrimSpace(v) != "" {
		return absURL(base, strings.TrimSpace(v))
	}
	if v, ok := doc.Find(`meta[name="twitter:image"]`).First().Attr("content"); ok && strings.TrimSpace(v) != "" {
		return absURL(base, strings.TrimSpace(v))
	}
	if v, ok := doc.Find(`link[rel="apple-touch-icon"], link[rel="apple-touch-icon-precomposed"]`).First().Attr("href"); ok && strings.TrimSpace(v) != "" {
		return absURL(base, strings.TrimSpace(v))
	}
	if v, ok := doc.Find(`link[rel="icon"], link[rel="shortcut icon"]`).First().Attr("href"); ok && strings.TrimSpace(v) != "" {
		return absURL(base, strings.TrimSpace(v))
	}
	var logo *string
	doc.Find("img").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		if src, ok := img.Attr("src"); ok && strings.Contains(strings.ToLower(src), "logo") {
			logo = absURL(base, src)
			return false
		}
		return true
	})
	return logo
}

func absURL(base, href string) *string {
	if href == "" {
		return nil
	}
	u, err := url.Parse(href)
	if err != nil {
		return nil
	}
	b, err := url.Parse(base)
	if err != nil {
		return nil
	}
	s := b.ResolveReference(u).String()
	return &s
}

func parseNum(m []string) *float64 {
	if m == nil {
		return nil
	}
	s := strings.ReplaceAll(m[1], ",", "")
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil
	}
	return &f
}

// parseArch extracts the CPU architecture from spec text, normalized to
// "ARM64" or "x86_64". Returns nil when the text carries no architecture
// signal — never guess: a plan without an arch token stays blank.
func parseArch(text string) *string {
	if archARMRe.MatchString(text) {
		v := "ARM64"
		return &v
	}
	if archX86Re.MatchString(text) {
		v := "x86_64"
		return &v
	}
	return nil
}

func toGB(v *float64, unit string) *float64 {
	if v == nil {
		return nil
	}
	if u := strings.ToUpper(unit); u == "TB" || u == "T" {
		f := *v * 1024
		return &f
	}
	return v
}

func parseBlock(s *goquery.Selection, base string) *ScrapedProduct {
	return parseBlockWithOpts(s, base, nil)
}

// parseBlockWithOpts is parseBlock with rule-level options: sub-selectors
// for name/price/spec/buy (their text is prepended so it wins first-match),
// label-first price parsing, and icon-spec hints gated on the icon_specs
// rule. opts == nil keeps today's behaviour (hints on, label prices last).
func parseBlockWithOpts(s *goquery.Selection, base string, opts *ruleParseOpts) *ScrapedProduct {
	// Only the product's own visible text: script/style/nav/header/
	// footer words are page chrome, not this plan's specs or locations
	// (a "Seoul" hiding in a footer link list is not a datacenter).
	text := visibleText(s)
	if len(text) < 20 || len(text) > 4000 {
		return nil
	}
	name := ""
	if opts != nil && opts.nameSel != "" {
		if h := s.Find(opts.nameSel).First(); h.Length() > 0 {
			name = wsRe.ReplaceAllString(strings.TrimSpace(h.Text()), " ")
		}
	}
	if name == "" {
		// First heading that names the product, not the page: skip
		// headings inside nav/header/footer/breadcrumb, and anything
		// that is really a URL fragment ("Index.php Actions" from a
		// WHMCS store breadcrumb). A rule's explicit name selector
		// above wins over this filter.
		s.Find("h1,h2,h3,h4,.plan-name,.plan-title,.package-name,.product-name,.plan-card-name,.title,.name").EachWithBreak(func(_ int, h *goquery.Selection) bool {
			cand := wsRe.ReplaceAllString(strings.TrimSpace(h.Text()), " ")
			if cand == "" || utf8.RuneCountInString(cand) > 80 || inChrome(h) ||
				strings.Contains(strings.ToLower(cand), ".php") {
				return true
			}
			name = cand
			return false
		})
	}
	tagName := ""
	if n := s.Get(0); n != nil {
		tagName = strings.ToLower(n.Data)
	}
	if (name == "" || utf8.RuneCountInString(name) > 80) && tagName == "tr" {
		firstCell := wsRe.ReplaceAllString(strings.TrimSpace(s.Find("td").First().Text()), " ")
		if firstCell != "" && utf8.RuneCountInString(firstCell) <= 40 {
			name = firstCell + " VPS"
		}
	}
	if name == "" || utf8.RuneCountInString(name) > 80 {
		idx := strings.IndexAny(text, "$€¥")
		if idx >= 0 {
			name = strings.TrimSpace(text[:idx])
		} else {
			name = text
		}
		name = truncateRunes(name, 60)
		if name == "" {
			name = "Unnamed plan"
		}
	}
	var buyURL *string
	if opts != nil && opts.buySel != "" {
		if a := s.Find(opts.buySel).First(); a.Length() > 0 {
			if href, ok := a.Attr("href"); ok {
				buyURL = absURL(base, href)
			}
		}
	}
	if buyURL == nil {
		if a := s.Find("a[href]").Last(); a.Length() > 0 {
			if href, ok := a.Attr("href"); ok {
				buyURL = absURL(base, href)
			}
		}
	}
	if buyURL == nil {
		// RakSmart cards buy via a JS calculator call, not a link:
		// jumpShopPriceCalculatorSample('1889', 'psam_...', ...)
		if html, err := goquery.OuterHtml(s); err == nil {
			if m := rakBuyRe.FindStringSubmatch(html); m != nil {
				u := "https://billing.raksmart.com/ec/price?pid=" + m[1] + "&sample_id=" + m[2] + "&lang=en"
				buyURL = &u
			}
		}
	}
	var hints *iconHints
	if opts == nil || opts.iconSpecs {
		hints = collectIconHints(s)
	}
	if opts != nil && (opts.specSel != "" || opts.priceSel != "") {
		// Sub-selector text goes first so it wins first-match.
		extra := ""
		if opts.specSel != "" {
			if el := s.Find(opts.specSel).First(); el.Length() > 0 {
				extra += " " + wsRe.ReplaceAllString(strings.TrimSpace(el.Text()), " ")
			}
		}
		if opts.priceSel != "" {
			if el := s.Find(opts.priceSel).First(); el.Length() > 0 {
				extra += " " + wsRe.ReplaceAllString(strings.TrimSpace(el.Text()), " ")
			}
		}
		if extra != "" {
			text = strings.TrimSpace(extra) + " " + text
		}
	}
	labelFirst := opts != nil && opts.labelFirst
	// Location inheritance: the plan block itself rarely names its city
	// (DMIT groups carry data-loc="lax" on the ancestor, RackNerd KVM
	// rows carry none at all), so the group's code is handed in as an
	// extra location source. The page-title fallback in
	// applyPageFallbacks covers what is still empty after this.
	extraLocs := []string{}
	if loc := groupLocCode(s); loc != "" {
		extraLocs = []string{loc}
	}
	p := parseProductTextWithOpts(text, name, buyURL, hints, labelFirst, extraLocs)
	if p != nil && blockSoldOut(s) {
		// Explicit page feedback wins over the text match: a disabled
		// buy button ("Out of Stock", "Notify me") means the plan is
		// out of stock even when the block text says nothing about it.
		p.Stock = "out"
	}
	return p
}

// soldOutControlRe matches buy-control labels that mean "cannot buy
// right now": a waitlist/notify-me button is the same signal as a
// sold-out one, just phrased as a queue.
var soldOutControlRe = regexp.MustCompile(`(?i)notify(\s+me)?|waitlist|join\s+the\s+waitlist|haber ver|benachrichtigen|prévenez|prevenez|сообщить|avísame|avisame|通知して|알림`)

// blockSoldOut reports whether a plan block's own buy control says the
// plan cannot be bought: a disabled order button, or a button whose
// label is a sold-out / notify-me / waitlist text. It only looks at the
// block's buttons and links — a disabled control elsewhere on the page
// (pagination, filters) must not flip this plan.
func blockSoldOut(s *goquery.Selection) bool {
	soldOut := false
	s.Find("button, a, input").EachWithBreak(func(_ int, el *goquery.Selection) bool {
		disabled := false
		if _, ok := el.Attr("disabled"); ok {
			disabled = true
		}
		if cls, ok := el.Attr("class"); ok && strings.Contains(strings.ToLower(cls), "disabled") {
			disabled = true
		}
		label := strings.TrimSpace(el.Text())
		if label == "" {
			if v, ok := el.Attr("value"); ok {
				label = strings.TrimSpace(v)
			}
		}
		if soldOutControlRe.MatchString(label) {
			soldOut = true
			return false
		}
		// A disabled buy/order button is the same signal with no words
		// at all: the plan cannot be bought right now.
		if disabled && buyLinkRe.MatchString(label) {
			soldOut = true
			return false
		}
		return true
	})
	return soldOut
}

// strongBuyRe: a buy control label that is real orderable evidence.
// Bare "order"/"buy" in nav or footer links is not.
var strongBuyRe = regexp.MustCompile(`(?i)order\s+now|buy\s+now|add\s+to\s+cart|checkout|deploy\s+now|purchase\s+now|立即购买|加入购物车|立即订购|现在购买|购买|订购|下单`)

// blockBuyable reports real purchase evidence inside a scope: an
// enabled buy control, a cart/checkout link, or a config/cart form.
// Absence of sold-out words alone never proves 有货.
func blockBuyable(s *goquery.Selection) bool {
	buyable := false
	s.Find("button, a, input").EachWithBreak(func(_ int, el *goquery.Selection) bool {
		if _, ok := el.Attr("disabled"); ok {
			return true
		}
		if cls, ok := el.Attr("class"); ok && strings.Contains(strings.ToLower(cls), "disabled") {
			return true
		}
		label := strings.TrimSpace(el.Text())
		if label == "" {
			if v, ok := el.Attr("value"); ok {
				label = strings.TrimSpace(v)
			}
		}
		if strongBuyRe.MatchString(label) {
			buyable = true
			return false
		}
		if href, ok := el.Attr("href"); ok {
			h := strings.ToLower(href)
			if strings.Contains(h, "cart.php?a=add") ||
				strings.Contains(h, "/checkout") || strings.Contains(h, "checkout.php") {
				buyable = true
				return false
			}
		}
		return true
	})
	if buyable {
		return true
	}
	s.Find("form").EachWithBreak(func(_ int, f *goquery.Selection) bool {
		action, _ := f.Attr("action")
		a := strings.ToLower(action)
		if strings.Contains(a, "confproduct") || strings.Contains(a, "checkout") ||
			strings.Contains(a, "cart.php") {
			buyable = true
			return false
		}
		return true
	})
	return buyable
}

// iconHints carries spec values read from icon-labelled spec items
// (.plan-spec divs with FontAwesome icons, e.g. DMIT pricing cards).
// They are only used for fields the block text itself did not provide,
// so a hint never overwrites a text match.
type iconHints struct {
	cpu, ram, storage, traffic, port []string
}

func collectIconHints(s *goquery.Selection) *iconHints {
	h := &iconHints{}
	numUnit := regexp.MustCompile(`(\d+(?:\.\d+)?)\s*(GB|MB|TB)`)
	s.Find(".plan-spec").Each(func(_ int, sp *goquery.Selection) {
		icon, _ := sp.Find("i").First().Attr("class")
		val := strings.TrimSpace(sp.Text())
		if val == "" {
			return
		}
		switch {
		case strings.Contains(icon, "fa-memory"):
			if h.ram == nil {
				h.ram = numUnit.FindStringSubmatch(val)
			}
		case strings.Contains(icon, "fa-microchip"), strings.Contains(icon, "fa-cpu"):
			if h.cpu == nil {
				h.cpu = regexp.MustCompile(`(\d+)`).FindStringSubmatch(val)
			}
		case strings.Contains(icon, "fa-hdd"), strings.Contains(icon, "fa-database"), strings.Contains(icon, "fa-hard-drive"):
			if h.storage == nil {
				h.storage = storageRe.FindStringSubmatch(val)
			}
		case strings.Contains(icon, "fa-exchange-alt"), strings.Contains(icon, "fa-arrows-alt-h"):
			if h.traffic == nil {
				h.traffic = numUnit.FindStringSubmatch(val)
			}
		case strings.Contains(icon, "fa-bolt"), strings.Contains(icon, "fa-gauge"), strings.Contains(icon, "fa-tachometer-alt"):
			if h.port == nil {
				h.port = portRe.FindStringSubmatch(val)
			}
		}
	})
	return h
}

// parseProductText parses one plan from plain text: a price (suffixed
// "$X/mo" or labelled "Monthly: $X"), CPU/RAM/storage/traffic and the
// rest of the spec signals. name is the plan name found by the caller
// (a heading inside a card block, or a product heading on the page);
// buyURL is the purchase link found by the caller, if any. hints, when
// non-nil, fills spec fields the text itself did not provide. Returns
// nil when the text has no price or no spec signal — it is not a plan.
func parseProductText(text, name string, buyURL *string, hints *iconHints) *ScrapedProduct {
	return parseProductTextWithOpts(text, name, buyURL, hints, false, nil)
}

// parseProductTextWithOpts is parseProductText with label-first price
// parsing: when the label_prices rule applies (the page writes prices as
// labels, "Monthly: $2.50", with no /mo suffix), label prices are tried
// before suffixed ones; otherwise the original order stands.
// extraLocs carries location codes from outside the block text (the
// plan-group data-loc); see extractLocations.
func parseProductTextWithOpts(text, name string, buyURL *string, hints *iconHints, labelFirst bool, extraLocs []string) *ScrapedProduct {
	var priceM []string
	isMonth := false
	isQuarterly := false
	if labelFirst {
		if m := priceMonthlyLabelRe.FindStringSubmatch(text); m != nil {
			priceM, isMonth = m, true
		} else if m := priceYearlyLabelRe.FindStringSubmatch(text); m != nil {
			priceM = m
		} else if m := priceQuarterlyLabelRe.FindStringSubmatch(text); m != nil {
			// Quarterly only: monthly equivalent is a third of it.
			priceM, isMonth, isQuarterly = m, true, true
		}
	}
	if priceM == nil {
		if m := priceMoRe1.FindStringSubmatch(text); m != nil {
			priceM, isMonth = m, true
		} else if m := priceMoRe2.FindStringSubmatch(text); m != nil {
			priceM, isMonth = m, true
		} else if m := priceYrRe.FindStringSubmatch(text); m != nil {
			priceM = m
		} else if m := priceMonthlyLabelRe.FindStringSubmatch(text); m != nil {
			priceM, isMonth = m, true
		} else if m := priceYearlyLabelRe.FindStringSubmatch(text); m != nil {
			priceM = m
		} else if m := priceQuarterlyLabelRe.FindStringSubmatch(text); m != nil {
			// Quarterly only: monthly equivalent is a third of it.
			priceM, isMonth, isQuarterly = m, true, true
		}
	}
	if priceM == nil {
		return nil
	}
	cpuM := cpuRe.FindStringSubmatch(text)
	ramM := ramRe.FindStringSubmatch(text)
	storageM := storageRe.FindStringSubmatch(text)
	trafficM := trafficRe1.FindStringSubmatch(text)
	if trafficM == nil {
		trafficM = trafficRe2.FindStringSubmatch(text)
	}
	if trafficM == nil {
		trafficM = trafficRe3.FindStringSubmatch(text)
	}
	var trafficOnM []string
	if trafficM == nil {
		trafficOnM = trafficOnRe.FindStringSubmatch(text)
		if trafficOnM != nil {
			trafficM = trafficOnM
		}
	}
	// A block is a plan when it has a price and at least one spec signal.
	// VPS/dedicated blocks carry CPU/RAM; hosting/colocation blocks do
	// not — they carry storage ("30 GB SSD") or transfer ("10TB Monthly
	// Transfer") instead, and must not be dropped for lacking CPU/RAM.
	if cpuM == nil && ramM == nil && storageM == nil && trafficM == nil {
		return nil
	}
	// Final normalization: collapse any remaining inner whitespace and
	// cap the length, whatever path produced the name.
	name = wsRe.ReplaceAllString(strings.TrimSpace(name), " ")
	name = truncateRunes(name, 60)
	if name == "" {
		name = "Unnamed plan"
	}
	unlimited := unlimitedRe.MatchString(text)
	ipv4M := ipv4Re.FindStringSubmatch(text)
	if ipv4M == nil {
		ipv4M = ipv4FreeRe.FindStringSubmatch(text)
	}
	ipv6M := ipv6Re.FindStringSubmatch(text)
	virtM := virtRe.FindStringSubmatch(text)
	cpuModelM := cpuModelRe.FindStringSubmatch(text)
	arch := parseArch(text)
	diskM := diskRe.FindStringSubmatch(text)
	portM := portRe.FindStringSubmatch(text)
	if portM == nil && trafficOnM != nil {
		// "50TB on 10GB": the "10GB" is the port speed in Gbps.
		portM = []string{trafficOnM[0], trafficOnM[3], "Gbps"}
	}

	// Icon-labelled spec items (e.g. DMIT pricing cards: one .plan-spec
	// div per spec with a FontAwesome icon). The block text alone does
	// not label bare figures ("2GB", "1000GB"), so fill only the fields
	// the text regexes above could not find — never overwrite them.
	if hints != nil && (cpuM == nil || ramM == nil || storageM == nil || trafficM == nil || portM == nil) {
		if cpuM == nil && hints.cpu != nil {
			cpuM = hints.cpu
		}
		if ramM == nil && hints.ram != nil {
			ramM = hints.ram
		}
		if storageM == nil && hints.storage != nil {
			storageM = hints.storage
		}
		if trafficM == nil && hints.traffic != nil {
			trafficM = hints.traffic
		}
		if portM == nil && hints.port != nil {
			portM = hints.port
		}
	}

	locations := extractLocations(text, name, extraLocs)

	var ramMB *int64
	if ramM != nil {
		v, _ := strconv.ParseFloat(ramM[1], 64)
		if u := strings.ToUpper(ramM[2]); u == "GB" || u == "G" {
			v *= 1024
		}
		ramMB = intPtr(int64(v))
	}

	// "2x 4TB SSD" is 8TB total: multiply the storage figure by the Nx
	// prefix directly before it, when there is one.
	storageGB := toGB(parseNum(storageM), storageUnit(storageM))
	if storageM != nil && storageGB != nil {
		if loc := storageRe.FindStringIndex(text); loc != nil {
			if m := multRe.FindStringSubmatch(text[:loc[0]]); m != nil {
				if n, err := strconv.ParseFloat(m[1], 64); err == nil && n > 1 && n <= 32 {
					v := *storageGB * n
					storageGB = &v
				}
			}
		}
	}

	currency := "USD"
	if m := currencyRe.FindStringSubmatch(text); m != nil {
		currency = strings.ToUpper(m[1])
	}
	var priceMonth, priceYear *float64
	if isMonth {
		priceMonth = parseNum(priceM)
		if isQuarterly && priceMonth != nil {
			q := *priceMonth / 3
			priceMonth = &q
		}
		if y := priceYr2Re.FindStringSubmatch(text); y != nil {
			priceYear = parseNum(y)
		} else if y := priceYearlyLabelRe.FindStringSubmatch(text); y != nil {
			priceYear = parseNum(y)
		}
	} else {
		priceYear = parseNum(priceM)
	}

	var cpu *int64
	if cpuM != nil {
		v, _ := strconv.ParseInt(cpuM[1], 10, 64)
		cpu = &v
	}
	ipv4 := int64(1)
	if ipv4M != nil {
		v, _ := strconv.ParseInt(ipv4M[1], 10, 64)
		ipv4 = v
	}
	ipv6 := int64(0)
	if ipv6M != nil {
		v, _ := strconv.ParseInt(ipv6M[1], 10, 64)
		ipv6 = v
	}
	var virt, cpuModel, disk, port *string
	if virtM != nil {
		virt = &virtM[1]
	}
	if cpuModelM != nil {
		cpuModel = &cpuModelM[1]
	}
	if diskM != nil {
		disk = &diskM[1]
	}
	if portM != nil {
		p := portM[1] + portM[2]
		port = &p
	}
	var trafficGB *float64
	trafficUnlimited := 0
	if unlimited {
		trafficUnlimited = 1
	} else if trafficM != nil {
		trafficGB = toGB(parseNum(trafficM), trafficM[2])
	}
	stock := "in"
	if outWordsRe.MatchString(text) {
		stock = "out"
	}
	return &ScrapedProduct{
		Name: name, CPU: cpu, RAMMB: ramMB,
		StorageGB:        storageGB,
		TrafficGB:        trafficGB,
		TrafficUnlimited: trafficUnlimited,
		IPv4:             ipv4, IPv6: ipv6, Locations: locations,
		PriceMonth: priceMonth, PriceYear: priceYear, Currency: currency,
		Stock: stock, Virtualization: virt, CPUModel: cpuModel, Arch: arch, DiskType: disk,
		PortSpeed: port, BuyURL: buyURL, Tags: []string{},
	}
}

func storageUnit(m []string) string {
	if m == nil {
		return ""
	}
	return m[2]
}

// archiveBase / archiveAvailabilityBase are variables (not constants)
// so tests can point them at a local test server. In production they
// are web.archive.org (CDX index + snapshots) and archive.org
// (availability API).
var archiveBase = "https://web.archive.org"
var archiveAvailabilityBase = "https://archive.org"

func fetchHTML(urlStr string, timeout time.Duration) (string, string, error) {
	return fetchHTMLViaEgress(urlStr, timeout)
}

// fetchHTMLNoBrowser: egress rotation only, no browser-session
// fallback (logos and other cosmetic fetches).
func fetchHTMLNoBrowser(urlStr string, timeout time.Duration) (string, string, error) {
	return fetchHTMLViaEgressMode(urlStr, timeout, false)
}

// fetchHTMLWithClient is fetchHTML on an explicit client: the WHMCS
// add-to-cart flow needs a cookie jar (the cart sets a session cookie
// on cart.php?a=add, and the confproduct page needs it back), while
// the normal crawl stays on the shared jar-less client so a cart
// session can never leak into it.
func fetchHTMLWithClient(client *http.Client, urlStr string, timeout time.Duration) (string, string, error) {
	body, finalURL, status, _, err := fetchRaw(client, urlStr, timeout)
	if err != nil {
		return "", "", err
	}
	if status < 200 || status >= 300 {
		return "", "", errors.New(redactErrorText(fmt.Errorf("HTTP %d fetching %s", status, urlStr)))
	}
	return body, finalURL, nil
}

// ---- WHMCS configurable options ("Server Location") ----
//
// WHMCS is the standard storefront for most VPS merchants, and its
// configurable-options form is the only authoritative source for a
// plan's FULL location list: the "Server Location" dropdown lists
// every datacenter the plan can be deployed in, while the product
// page itself usually names at most one city (page title) or none.
// The parsing below is WHMCS-wide, not tied to any one merchant:
// any WHMCS store's location dropdown is read the same way.

// whmcsLocLabelRe matches the label of a location-choosing select:
// "Server Location", "Location", "Datacenter", "Data Center/Centre".
var whmcsLocLabelRe = regexp.MustCompile(`(?i)\b(server\s+location|datacenter|data\s*cent(er|re)|location)\b`)

// whmcsPlaceholderOptionRe matches dropdown placeholder options that
// are not a location ("Select...", "Choose...", "Please select").
var whmcsPlaceholderOptionRe = regexp.MustCompile(`(?i)^\s*(select|choose|please|—|-|none)\b`)

// isWHMCSLocationSelect reports whether a <select> chooses the
// datacenter. The label is the signal: WHMCS renders each config
// option as label + select (label[for=id], or a label in the same
// form group), and the select's own name/id/aria-label as backup.
func isWHMCSLocationSelect(sel *goquery.Selection) bool {
	if id, ok := sel.Attr("id"); ok && id != "" {
		if lab := sel.Closest("form").Find(`label[for="` + id + `"]`).First(); lab.Length() > 0 {
			if whmcsLocLabelRe.MatchString(lab.Text()) {
				return true
			}
		}
	}
	// Label in the same form group / row / panel as the select.
	found := false
	sel.Parents().EachWithBreak(func(_ int, anc *goquery.Selection) bool {
		if cls, ok := anc.Attr("class"); ok {
			lc := strings.ToLower(cls)
			if strings.Contains(lc, "form-group") || strings.Contains(lc, "form-row") ||
				strings.Contains(lc, "configoption") || strings.Contains(lc, "panel") {
				if lab := anc.Find("label").First(); lab.Length() > 0 && whmcsLocLabelRe.MatchString(lab.Text()) {
					found = true
					return false
				}
			}
		}
		return true
	})
	if found {
		return true
	}
	// The select's own attributes name the option ("Server Location").
	for _, attr := range []string{"name", "id", "aria-label"} {
		if v, ok := sel.Attr(attr); ok && whmcsLocLabelRe.MatchString(v) {
			return true
		}
	}
	return false
}

// extractWHMCSConfigLocations reads a WHMCS configurable-options form:
// the <select> labelled "Server Location" lists every datacenter the
// product sells in. Each <option> text (and its value, which may carry
// a datacenter code) is run through the city/code map; placeholders
// and unmapped values are skipped, never guessed. nil when the page
// has no such select.
func extractWHMCSConfigLocations(doc *goquery.Document) []string {
	var locs []string
	add := func(city string) {
		for _, c := range locs {
			if c == city {
				return
			}
		}
		locs = append(locs, city)
	}
	doc.Find("select").Each(func(_ int, sel *goquery.Selection) {
		if !isWHMCSLocationSelect(sel) {
			return
		}
		sel.Find("option").Each(func(_ int, opt *goquery.Selection) {
			text := strings.TrimSpace(opt.Text())
			val, _ := opt.Attr("value")
			if text == "" || whmcsPlaceholderOptionRe.MatchString(text) {
				return
			}
			for _, city := range extractLocations(text+" "+val, text, nil) {
				add(city)
			}
		})
	})
	if len(locs) == 0 {
		return nil
	}
	return locs
}

// maxWHMCSConfigFetches caps the config-page enrichment per crawl, and
// whmcsConfigDeadline caps its total time: each product costs an
// add-to-cart request plus a config-page request against a storefront
// that may be behind Cloudflare, so the pass must stay bounded and
// never fail the crawl.
const maxWHMCSConfigFetches = 15

var whmcsConfigDeadline = 60 * time.Second

// fetchWHMCSConfigLocations fetches a WHMCS product's config page and
// returns its "Server Location" option cities. buyURL is the product's
// add-to-cart link (cart.php?a=add&pid=N). The flow is the standard
// WHMCS one: add the product to a fresh cart — a new cookie jar per
// product, so the cart holds only this product and confproduct i=0 is
// it — then open cart.php?a=confproduct&i=0 and read the location
// select. Any failure returns nil: the caller keeps the locations it
// already has (block text / page title). Cloudflare or a missing
// session therefore degrades to the old behaviour, never an error.
func fetchWHMCSConfigLocations(buyURL string) []string {
	u, err := url.Parse(buyURL)
	if err != nil || u == nil {
		return nil
	}
	if !strings.Contains(strings.ToLower(u.Path), "cart.php") {
		return nil
	}
	q := u.Query()
	if q.Get("a") != "add" || q.Get("pid") == "" {
		return nil
	}
	// Whole cart flow on one exit; rotate when blocked (Cloudflare).
	for _, at := range egressAttempts(true) {
		if _, _, err := fetchHTMLWithClient(at.client, buyURL, 10*time.Second); err != nil {
			continue
		}
		confURL := *u
		confQ := url.Values{}
		confQ.Set("a", "confproduct")
		confQ.Set("i", "0")
		confURL.RawQuery = confQ.Encode()
		html, _, err := fetchHTMLWithClient(at.client, confURL.String(), 10*time.Second)
		if err != nil || cloudflareChallengeRe.MatchString(html) {
			continue
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
		if err != nil {
			return nil
		}
		return extractWHMCSConfigLocations(doc)
	}
	return nil
}

// mergeConfigLocations unions a config-page location list with the
// locations a plan already has: the dropdown is authoritative and
// keeps its page order first, existing cities not in it are appended
// (a dropdown parse that missed one must not lose a correct city).
func mergeConfigLocations(config, existing []string) []string {
	out := append([]string{}, config...)
	for _, c := range existing {
		found := false
		for _, o := range out {
			if o == c {
				found = true
				break
			}
		}
		if !found {
			out = append(out, c)
		}
	}
	return out
}

// enrichWHMCSConfigLocations fills product locations from WHMCS config
// pages: for products whose buy link is a WHMCS add-to-cart URL, the
// "Server Location" dropdown is the full location list. Products with
// no locations go first (they need it most), then the rest, until the
// fetch cap or the overall deadline. Failures are silent — a product
// keeps whatever locations it already had.
func enrichWHMCSConfigLocations(products *[]ScrapedProduct) {
	if products == nil || len(*products) == 0 {
		return
	}
	deadline := time.Now().Add(whmcsConfigDeadline)
	ordered := make([]int, 0, len(*products))
	for i := range *products {
		if len((*products)[i].Locations) == 0 {
			ordered = append(ordered, i)
		}
	}
	for i := range *products {
		if len((*products)[i].Locations) > 0 {
			ordered = append(ordered, i)
		}
	}
	fetched := 0
	for _, i := range ordered {
		if fetched >= maxWHMCSConfigFetches || time.Now().After(deadline) {
			return
		}
		p := &(*products)[i]
		if p.BuyURL == nil || *p.BuyURL == "" {
			continue
		}
		// The cap counts attempts, not just successes: a storefront
		// that 403s every config fetch must not trigger an unbounded
		// run of fast-failing requests up to the deadline.
		fetched++
		locs := fetchWHMCSConfigLocations(*p.BuyURL)
		if len(locs) == 0 {
			continue
		}
		p.Locations = mergeConfigLocations(locs, p.Locations)
	}
}

// productLinkKeywords scores a link as a likely product/plans page.
// Matched against the link URL path and its visible text.
var productLinkKeywords = []string{
	"vps", "dedicated", "bare-metal", "baremetal", "cloud-server", "cloudserver",
	"server", "hosting", "plan", "pricing", "price", "configure", "deploy",
	"ryzen", "epyc", "xeon", "kvm", "storage-vps", "storage",
	// DMIT-style product pages: /pages/cloud-instance, /pages/baremetal-instance.
	"instance", "cloud",
}

var nonProductLinkKeywords = []string{
	"login", "sign-in", "signin", "signup", "sign-up", "register", "cart",
	"checkout", "contact", "support", "ticket", "blog", "news", "about",
	"terms", "privacy", "legal", "affiliate", "reseller", "partner",
	"datacenter", "datacenters", "status", "sla", "faq", "knowledge",
	"announcement", "black-friday", "blackfriday", "promo", "coupon",
}

// extractProductLinks returns same-domain links from the page that look like
// product/plans pages, best first, deduplicated. Used to auto-discover
// sub-pages when the given URL itself has no pricing table.
func extractProductLinks(doc *goquery.Document, base string) []string {
	baseURL, err := url.Parse(base)
	if err != nil {
		return nil
	}
	type cand struct {
		u     string
		score int
	}
	best := map[string]int{}
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, ok := a.Attr("href")
		if !ok || href == "" {
			return
		}
		abs := absURL(base, href)
		if abs == nil {
			return
		}
		u, err := url.Parse(*abs)
		if err != nil || u.Hostname() != baseURL.Hostname() {
			return
		}
		// Same page / anchor only.
		if u.Path == baseURL.Path && u.RawQuery == baseURL.RawQuery {
			return
		}
		path := strings.ToLower(u.Path)
		text := strings.ToLower(strings.TrimSpace(a.Text()))
		for _, bad := range nonProductLinkKeywords {
			if strings.Contains(path, bad) {
				return
			}
		}
		score := 0
		for _, kw := range productLinkKeywords {
			if strings.Contains(path, kw) {
				score += 3
				// This is a VPS directory: a VPS plans page is worth more
				// than a dedicated-servers page.
				if kw == "vps" {
					score += 4
				}
			}
			if strings.Contains(text, kw) {
				score += 1
			}
		}
		if score == 0 {
			return
		}
		if score > best[*abs] {
			best[*abs] = score
		}
	})
	cands := make([]cand, 0, len(best))
	for u, s := range best {
		cands = append(cands, cand{u, s})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].u < cands[j].u
	})
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		out = append(out, c.u)
	}
	return out
}

// categoryLabel turns a product-line URL path into a display label
// ("kvm-vps" -> "KVM VPS"). Only the last path segment is used, so a
// nested page such as /pages/pricing labels as "Pricing", not
// "Pages/pricing". Unknown slugs are title-cased generically.
func categoryLabel(path string) string {
	slug := strings.Trim(path, "/")
	if slug == "" {
		return ""
	}
	segs := strings.Split(slug, "/")
	slug = segs[len(segs)-1]
	for _, ext := range []string{".html", ".htm", ".php"} {
		slug = strings.TrimSuffix(slug, ext)
	}
	// Generic page names name the page, not the product line:
	// /vps/introduction.html is the VPS line, /gpu/index.html the GPU line.
	if (slug == "introduction" || slug == "index") && len(segs) > 1 {
		slug = segs[len(segs)-2]
	}
	if slug == "" {
		return ""
	}
	if l, ok := map[string]string{
		"kvm-vps": "KVM VPS", "ryzen-vps": "Ryzen VPS", "windows-vps": "Windows VPS",
		"ai-vps": "AI VPS", "ddos-protected-vps": "DDoS VPS", "forex-vps": "Forex VPS",
		"storage-vps": "Storage VPS", "dedicated-servers": "Dedicated Servers",
		"amd-ryzen-dedicated-servers":   "AMD Ryzen Dedicated",
		"hybrid-dedicated-servers":      "Hybrid Dedicated",
		"seo-dedicated-servers":         "SEO Dedicated",
		"gpu-dedicated-servers":         "GPU Dedicated",
		"los-angeles-dedicated-servers": "Los Angeles Dedicated",
		"europe-dedicated-servers":      "Europe Dedicated",
		"asia-dedicated-servers":        "Asia Dedicated",
		"10gbps-unmetered-servers":      "10Gbps Unmetered",
		"20gbps-unmetered-servers":      "20Gbps Unmetered",
		"40gbps-unmetered-servers":      "40Gbps Unmetered",
		"shared-hosting":                "Shared Hosting",
		"reseller-hosting":              "Reseller Hosting",
		"colocation":                    "Colocation",
		"specials":                      "Specials",
	}[slug]; ok {
		return l
	}
	parts := strings.Split(slug, "-")
	for i, p := range parts {
		switch strings.ToLower(p) {
		case "vps", "kvm", "gpu", "seo", "ai", "amd", "ddos", "gbps":
			parts[i] = strings.ToUpper(p)
		default:
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// categoryPrefix is the short label prepended to a plan name so plans from
// different lines stay distinct. When the name already says "VPS", the
// trailing " VPS" is dropped from the prefix ("KVM 512 MB RAM VPS" instead
// of "KVM VPS 512 MB RAM VPS"). Names already containing the prefix are
// left alone.
func categoryPrefix(label, name string) string {
	if label == "" {
		return ""
	}
	// A dotted product code ("LAX.AN5.Pro.STARTER") is already fully
	// qualified: prefixing a line label onto it only adds noise.
	if strings.Count(name, ".") >= 2 {
		return ""
	}
	short := label
	if strings.Contains(strings.ToLower(name), "vps") {
		short = strings.TrimSuffix(label, " VPS")
	}
	if short == "" {
		return ""
	}
	lname := strings.ToLower(name)
	if strings.Contains(lname, strings.ToLower(short)) {
		return ""
	}
	// The name already says the line's first word ("Reseller - 40 GB"
	// on Reseller Hosting, "Shared - 30 GB" on Shared Hosting,
	// "Single Server Colocation" on Colocation): no prefix needed.
	if first := strings.Fields(strings.ToLower(short)); len(first) > 0 && strings.Contains(lname, first[0]) {
		return ""
	}
	return short
}

// groupLabel reads a plan group's data attributes from the closest
// ancestor that carries any of them (DMIT pricing groups:
// <div class="plan-group" data-loc="lax" data-hw="an5"
// data-net="premium">). Plans that share a name across groups (e.g.
// "MINI" at three locations) stay distinct once the group is part of
// the name. Pages without grouped cards return "".
func groupLabel(el *goquery.Selection) string {
	label := ""
	el.Parents().EachWithBreak(func(_ int, anc *goquery.Selection) bool {
		loc, hasLoc := anc.Attr("data-loc")
		net, hasNet := anc.Attr("data-net")
		hw, hasHw := anc.Attr("data-hw")
		if !hasLoc && !hasNet && !hasHw {
			return true
		}
		parts := []string{}
		for _, v := range []string{loc, net, hw} {
			if v == "" {
				continue
			}
			parts = append(parts, groupToken(v))
		}
		label = strings.Join(parts, " ")
		return false
	})
	return label
}

// groupToken formats one data-attribute value for display: short codes
// upper-case ("lax" -> "LAX", "as3" -> "AS3"), "tier1" -> "Tier 1",
// anything else title-cased ("hong-kong" -> "Hong Kong").
func groupToken(v string) string {
	if m := regexp.MustCompile(`^tier(\d+)$`).FindStringSubmatch(strings.ToLower(v)); m != nil {
		return "Tier " + m[1]
	}
	if len(v) <= 5 && regexp.MustCompile(`^[a-z0-9]+$`).MatchString(strings.ToLower(v)) {
		return strings.ToUpper(v)
	}
	parts := strings.FieldsFunc(v, func(r rune) bool { return r == '-' || r == '_' })
	for i, p := range parts {
		parts[i] = strings.ToUpper(p[:1]) + p[1:]
	}
	return strings.Join(parts, " ")
}

// ---- Nuxt __NUXT_DATA__ plans (vmrack.net) ----
//
// VMRack is a Nuxt SPA: its pricing page renders no plan text in static
// HTML — the plans live in the <script id="__NUXT_DATA__"> payload as a
// devalue array (values reference each other by index). The payload is
// static HTML, so the scraper can read it without a browser: resolve the
// references, then take every dict shaped like a plan
// (name/cpu/mem/sys_disk_capacity/price/traffic/region_name).
// Prices are integers in 1/10000 USD (56600 -> $5.66; the page's JSON-LD
// AggregateOffer lowPrice/highPrice 5.66/49.99 confirms the scale).
// region_name is a {"zh-CN": ..., "en": ...} JSON string — the English
// city is the location, same format as everywhere else.

var nuxtDataRe = regexp.MustCompile(`(?s)<script[^>]+id="__NUXT_DATA__"[^>]*>(.*?)</script>`)

// scrapeNuxtDataProducts extracts plans from a page's __NUXT_DATA__
// payload. It returns nothing when the page has no such payload.
func scrapeNuxtDataProducts(html, base, category string, seen map[string]bool) []ScrapedProduct {
	m := nuxtDataRe.FindStringSubmatch(html)
	if m == nil {
		return nil
	}
	var arr []any
	if err := json.Unmarshal([]byte(strings.TrimSpace(m[1])), &arr); err != nil || len(arr) == 0 {
		return nil
	}
	products := []ScrapedProduct{}
	for i, v := range arr {
		d, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if _, hasName := d["name"]; !hasName {
			continue
		}
		if _, hasPrice := d["price"]; !hasPrice {
			continue
		}
		if _, hasCPU := d["cpu"]; !hasCPU {
			continue
		}
		resolved := resolveNuxtRef(i, arr, 0)
		dm, ok := resolved.(map[string]any)
		if !ok {
			continue
		}
		p := nuxtPlanToProduct(dm, base, category)
		if p == nil {
			continue
		}
		key := scrapeDedupKey(category, p)
		if seen[key] {
			continue
		}
		seen[key] = true
		products = append(products, *p)
	}
	return products
}

// resolveNuxtRef resolves one devalue reference: index i into the payload
// array. A number stored AS an array element is a literal value (the
// number 2 lives at some index as the JSON number 2); a number stored as
// a map value or list item is an index into the array. The two cases are
// kept apart: resolveNuxtRef fetches by index, resolveNuxtValue walks a
// fetched value and only interprets numbers found inside maps/lists as
// further references. Depth is capped so a malformed payload cannot
// recurse forever.
func resolveNuxtRef(idx int, arr []any, depth int) any {
	if depth > 10 || idx < 0 || idx >= len(arr) {
		return nil
	}
	return resolveNuxtValue(arr[idx], arr, depth+1)
}

func resolveNuxtValue(v any, arr []any, depth int) any {
	if depth > 10 {
		return nil
	}
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = resolveNuxtChild(x, arr, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = resolveNuxtChild(x, arr, depth+1)
		}
		return out
	default:
		return v
	}
}

// resolveNuxtChild resolves a value found inside a map or list: a whole
// JSON number there is a devalue index, anything else is walked as a value.
func resolveNuxtChild(v any, arr []any, depth int) any {
	if f, ok := v.(float64); ok {
		i := int(f)
		if f == float64(i) {
			return resolveNuxtRef(i, arr, depth)
		}
		return f
	}
	return resolveNuxtValue(v, arr, depth)
}

func nuxtStr(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func nuxtFloat(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	switch t := v.(type) {
	case float64:
		return t, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	case int:
		return float64(t), true
	}
	return 0, false
}

// nuxtLocalized reads a {"zh-CN": ..., "en": ...} JSON string and returns
// the English value (falling back to zh-CN, then the raw string).
func nuxtLocalized(s string) string {
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err == nil {
		if v := strings.TrimSpace(m["en"]); v != "" {
			return v
		}
		if v := strings.TrimSpace(m["zh-CN"]); v != "" {
			return v
		}
	}
	return strings.TrimSpace(s)
}

// nuxtPlanToProduct maps one resolved Nuxt plan dict to a ScrapedProduct.
// The plan code ("L2.VPS.DC2.2C2G.Base") is line/specs/tier; the display
// name is built from the product line + line + spec + tier
// ("LAX-DC2 L2 2C2G Base") so two lines at the same spec stay distinct.
// Traffic unit 1 is GB, unit 2 is TB; bandwidth is Mbps. Stock stays
// "unknown": the payload's stock_status codes were not verified.
func nuxtPlanToProduct(m map[string]any, base, category string) *ScrapedProduct {
	nameCode := nuxtStr(m, "name")
	if nameCode == "" {
		return nil
	}
	priceRaw, ok := nuxtFloat(m, "price")
	if !ok || priceRaw <= 0 {
		return nil
	}
	priceMonth := priceRaw / 10000
	cpuF, ok := nuxtFloat(m, "cpu")
	if !ok || cpuF <= 0 {
		return nil
	}
	cpu := int64(cpuF)
	memF, ok := nuxtFloat(m, "mem")
	if !ok || memF <= 0 {
		return nil
	}
	ramMB := int64(memF * 1024)
	storageF, ok := nuxtFloat(m, "sys_disk_capacity")
	if !ok || storageF <= 0 {
		return nil
	}
	storageGB := storageF
	if dd, ok := m["data_disk"].([]any); ok {
		for _, d := range dd {
			if f, ok := d.(float64); ok {
				storageGB += f
			}
		}
	}
	trafficGB := float64(0)
	if tm, ok := m["traffic"].(map[string]any); ok {
		if tf, ok := nuxtFloat(tm, "traffic"); ok {
			unit, _ := nuxtFloat(tm, "unit")
			if unit == 2 {
				trafficGB = tf * 1024
			} else {
				trafficGB = tf
			}
		}
	}
	var port *string
	if bwF, ok := nuxtFloat(m, "bandwidth"); ok && bwF > 0 {
		var ps string
		if bwF >= 1000 && math.Mod(bwF, 1000) == 0 {
			ps = strconv.FormatFloat(bwF/1000, 'f', -1, 64) + "Gbps"
		} else {
			ps = strconv.FormatFloat(bwF, 'f', -1, 64) + "Mbps"
		}
		port = &ps
	}
	ipv4 := int64(1)
	if ipF, ok := nuxtFloat(m, "ip_num"); ok && ipF > 0 {
		ipv4 = int64(ipF)
	}
	product := nuxtLocalized(nuxtStr(m, "product"))
	cat := category
	if product != "" {
		cat = product
	}
	// Display name: "LAX-DC2 L2 2C2G Base". The code is line/spec/tier
	// with an optional datacenter segment ("L2.VPS.DC2.2C2G.Base" vs
	// "L3.VPS.2C2G.Base"), so spec/tier are always the last two parts.
	// Fall back to the raw code when it does not split the expected way.
	name := nameCode
	if parts := strings.Split(nameCode, "."); len(parts) >= 4 {
		spec, tier := parts[len(parts)-2], parts[len(parts)-1]
		if product != "" {
			name = product + " " + parts[0] + " " + spec + " " + tier
		} else {
			name = parts[0] + " " + spec + " " + tier
		}
	}
	locations := []string{}
	if city := nuxtLocalized(nuxtStr(m, "region_name")); city != "" {
		locations = []string{city}
	}
	return &ScrapedProduct{
		Name: name, CPU: &cpu, RAMMB: &ramMB, StorageGB: &storageGB,
		TrafficGB: &trafficGB, IPv4: ipv4, Locations: locations,
		PriceMonth: &priceMonth, Currency: "USD", Stock: "unknown",
		PortSpeed: port, SourceURL: base, Category: cat, Source: "live",
		Tags: []string{},
	}
}

// scrapeDedupKey identifies a plan across live and archive crawls:
// category + name + prices. Two configs sharing a name at different
// prices are different products; the same plan at an old price is a
// different (historical) product.
func scrapeDedupKey(category string, p *ScrapedProduct) string {
	return fmt.Sprintf("%s|%s|%v|%v", category, p.Name, ptrFloat(p.PriceMonth), ptrFloat(p.PriceYear))
}

// planIdentityKey identifies a plan by name and price only, ignoring
// which product line it was found on. It is the apply identity
// (provider + name + price): two copies of the same plan on different
// lines are the same row once imported.
func planIdentityKey(p *ScrapedProduct) string {
	return fmt.Sprintf("%s|%v|%v", p.Name, ptrFloat(p.PriceMonth), ptrFloat(p.PriceYear))
}

// dropLandingPageCopies removes plans that only appear on pages with no
// purchase path when the same plan (same name and price) also appears
// on a page that links to a store. A provider's marketing landing page
// repeats another line's plans with copy that is not backed by a store
// page — soutarmc /vps-hosting/ lists the same six VPS plans at the
// same prices as /vps/, but its buy buttons are dead links and its
// disk figures are 3x the store's — while the real line links each plan
// to the WHMCS store. Without this, the two copies collide on the
// apply identity and whichever page is processed last wins the specs,
// so storage flips between scrapes. Plans with no buy-URL twin
// anywhere are untouched: a page whose plans have no purchase path at
// all is a real product line, not a landing page, when nothing else
// sells the same plans (DMIT's 91 pricing plans and soutarmc dedicated
// all lack buy URLs and must survive). It also returns the URLs of
// pages whose plans were all dropped, so the caller can skip those
// pages in the archive phase too.
func dropLandingPageCopies(products []ScrapedProduct) ([]ScrapedProduct, map[string]bool) {
	withBuy := map[string]bool{}
	for _, p := range products {
		if p.BuyURL != nil && *p.BuyURL != "" {
			withBuy[planIdentityKey(&p)] = true
		}
	}
	kept := make([]ScrapedProduct, 0, len(products))
	pageTotal := map[string]int{}
	pageDropped := map[string]int{}
	for _, p := range products {
		pageTotal[p.SourceURL]++
		if (p.BuyURL == nil || *p.BuyURL == "") && withBuy[planIdentityKey(&p)] {
			pageDropped[p.SourceURL]++
			continue
		}
		kept = append(kept, p)
	}
	droppedPages := map[string]bool{}
	for u, total := range pageTotal {
		if total > 0 && pageDropped[u] == total {
			droppedPages[u] = true
		}
	}
	return kept, droppedPages
}

// scrapePageProducts extracts products from one fetched HTML document.
// category is the product line the page belongs to; it is baked into the
// plan names and the dedup key so the same plan on two lines stays two
// products. It runs the shared rule library (see scrape_rules.go): every
// applicable rule contributes, results merge and dedup.
func scrapePageProducts(doc *goquery.Document, base string, seen map[string]bool, category string) []ScrapedProduct {
	return scrapePageProductsWithRules(doc, base, seen, category, defaultSeedRules()).Products
}

// scrapePageProductsWithRules is scrapePageProducts with an explicit rule
// list. It returns the full rule-run output (products, per-rule results,
// page 4-item check, review items).
func scrapePageProductsWithRules(doc *goquery.Document, base string, seen map[string]bool, category string, rules []scrapeRule) ruleRunOutput {
	// WHMCS store group pages have authoritative product cards
	// (div.product#product{pid}); generic rules misread their sidebar
	// chrome as products, so the store parser wins outright.
	if products := scrapeWHMCSStoreProducts(doc, base, category, seen); len(products) > 0 {
		return ruleRunOutput{Products: products,
			PageCheck: scrapePageCheck{URL: base, Checked: true, IsProduct: true, Products: len(products)}}
	}
	html, _ := doc.Html()
	return runScrapeRules(doc, html, base, category, rules, seen)
}

// buyLinkRe scores an anchor as a purchase link ("Buy Now", "Order",
// "Deploy") when choosing a plan's buy URL.
var buyLinkRe = regexp.MustCompile(`(?i)buy|order|deploy|checkout|purchase|get started` +
	`|购买|購買|订购|訂購|下单|下單` +
	`|sipariş ver|siparis ver|satın al|satin al` +
	`|bestellen|kaufen` +
	`|commander|acheter` +
	`|заказать|купить` +
	`|comprar|pedir ahora` +
	`|encomendar` +
	`|ordina|acquista` +
	`|kopen` +
	`|注文|購入` +
	`|주문|구매` +
	`|اطلب|اشتري|شراء` +
	`|ऑर्डर करें|खरीदें` +
	`|zamów|kup teraz` +
	`|objednat|koupit` +
	`|beställ|köp` +
	`|bestill|kjøp` +
	`|bestil|køb` +
	`|tilaa|osta` +
	`|παραγγελία|αγορά` +
	`|rendelés|vásárlás` +
	`|comandă|cumpără` +
	`|замовити|купити` +
	`|đặt hàng|mua ngay` +
	`|สั่งซื้อ|ซื้อเลย` +
	`|pesan sekarang|beli` +
	`|bilhin` +
	`|הזמן|קנה`)

// scrapeHeadingProducts parses plans from h2/h3 headings: each heading
// is a product name, and the text after it — up to the next heading —
// is that product's spec/price text. It handles pages where the name,
// specs, prices and buy button are sibling widgets with no shared card
// wrapper, so no CSS selector can isolate one plan. Headings whose
// segment has no price or no spec signal (page titles, section titles,
// "Need Something More?") are skipped by parseProductText.
func scrapeHeadingProducts(doc *goquery.Document, base string, seen map[string]bool, category string) []ScrapedProduct {
	return scrapeHeadingProductsWithOpts(doc, base, seen, category, []string{"h2", "h3"}, false)
}

// scrapeHeadingProductsWithOpts is scrapeHeadingProducts with configurable
// heading tags and label-first price parsing.
func scrapeHeadingProductsWithOpts(doc *goquery.Document, base string, seen map[string]bool, category string, tags []string, labelFirst bool) []ScrapedProduct {
	tagSet := map[string]bool{}
	for _, tg := range tags {
		tagSet[strings.ToLower(tg)] = true
	}
	all := doc.Find("body *")
	headIdx := []int{}
	for i := range all.Nodes {
		if tagSet[goquery.NodeName(all.Eq(i))] {
			headIdx = append(headIdx, i)
		}
	}
	products := []ScrapedProduct{}
	for hi, idx := range headIdx {
		end := len(all.Nodes)
		if hi+1 < len(headIdx) {
			end = headIdx[hi+1]
		}
		name := wsRe.ReplaceAllString(strings.TrimSpace(all.Eq(idx).Text()), " ")
		if name == "" || utf8.RuneCountInString(name) > 80 {
			continue
		}
		// Segment text: the direct text nodes of every element from
		// this heading up to (not including) the next heading. Direct
		// text only — a parent's text would duplicate its children's,
		// and the next product's wrapper (which precedes its heading)
		// contributes only whitespace. Script/style text is skipped:
		// footer scripts after the last product would otherwise flood
		// the segment and trip the length cap.
		var sb strings.Builder
		var buyURL *string
		for j := idx; j < end; j++ {
			el := all.Eq(j)
			if tag := goquery.NodeName(el); tag == "script" || tag == "style" || tag == "noscript" ||
				tag == "nav" || tag == "header" || tag == "footer" {
				continue
			}
			if cls, ok := el.Attr("class"); ok {
				lc := strings.ToLower(cls)
				if strings.Contains(lc, "breadcrumb") || strings.Contains(lc, "navbar") {
					continue
				}
			}
			el.Contents().Each(func(_ int, c *goquery.Selection) {
				if goquery.NodeName(c) == "#text" {
					sb.WriteString(c.Text())
					sb.WriteString(" ")
				}
			})
			// Buy URL: only a link whose anchor text says buy/order/
			// deploy. The first link of a trailing segment is often
			// a footer credit ("Designed by ..."), not a purchase
			// link — a missing buy URL is honest, a wrong one is not.
			if buyURL == nil {
				// RakSmart buy buttons are JS calculator calls.
				for _, attr := range []string{"onclick", "data-click"} {
					if v, ok := el.Attr(attr); ok {
						if m := rakBuyRe.FindStringSubmatch(v); m != nil {
							u := "https://billing.raksmart.com/ec/price?pid=" + m[1] + "&sample_id=" + m[2] + "&lang=en"
							buyURL = &u
						}
					}
				}
			}
			if goquery.NodeName(el) == "a" && buyURL == nil {
				if href, ok := el.Attr("href"); ok && href != "" && !strings.HasPrefix(href, "#") {
					if buyLinkRe.MatchString(el.Text()) {
						buyURL = absURL(base, href)
					}
				}
			}
		}
		text := wsRe.ReplaceAllString(strings.TrimSpace(sb.String()), " ")
		if len(text) < 20 || len(text) > 4000 {
			continue
		}
		p := parseProductTextWithOpts(text, name, buyURL, nil, labelFirst, nil)
		if p == nil {
			continue
		}
		cat := category
		if pre := categoryPrefix(cat, p.Name); pre != "" {
			p.Name = pre + " " + p.Name
		}
		key := scrapeDedupKey(cat, p)
		if seen[key] {
			continue
		}
		seen[key] = true
		p.SourceURL = base
		p.Category = cat
		p.Source = "live"
		products = append(products, *p)
	}
	return products
}

// applyPageFallbacks fills virtualization/architecture from the page text
// for plans whose own block did not name them (e.g. an "ARM VPS" category),
// and locations from the page title for plans whose block named no city
// (e.g. RackNerd KVM rows: the page is "KVM VPS Los Angeles ...", the
// rows themselves carry no location). Only empty locations are filled —
// a plan that already has a location keeps it.
func applyPageFallbacks(doc *goquery.Document, products []ScrapedProduct) {
	if len(products) == 0 {
		return
	}
	body := doc.Find("body").Text()
	if m := virtRe.FindStringSubmatch(body); m != nil {
		for i := range products {
			if products[i].Virtualization == nil {
				v := m[1]
				products[i].Virtualization = &v
			}
		}
	}
	if a := parseArch(body); a != nil {
		for i := range products {
			if products[i].Arch == nil {
				v := *a
				products[i].Arch = &v
			}
		}
	}
	title := strings.TrimSpace(doc.Find("title").First().Text())
	if title != "" {
		if cities := extractLocations(title, "", nil); len(cities) > 0 {
			for i := range products {
				if len(products[i].Locations) == 0 {
					products[i].Locations = cities
				}
			}
		}
	}
}

// scrapeProvider fetches a provider website and heuristically extracts the
// provider name, logo, description and product plans. A crawl starting at
// the provider homepage covers the whole site: product lines are discovered
// from sitemap.xml plus same-domain product links, and (best effort) two
// archived snapshots per line are pulled from web.archive.org so plans that
// no longer sell are kept as delisted history.
func scrapeProvider(rawURL string) (*scrapeResult, error) {
	return scrapeProviderWithConfig(rawURL, nil, defaultSeedRules())
}

// scrapeProviderWithConfig is scrapeProvider with a provider crawl config
// (nil = defaults) and an explicit rule list. Rules come from the rule
// library (shared + provider-specific, with the provider's overrides
// applied); when rules is nil the in-memory seed library is used.
func scrapeProviderWithConfig(rawURL string, pc *scrapeConfig, rules []scrapeRule) (*scrapeResult, error) {
	return scrapeProviderWithConfigMode(rawURL, pc, rules, false)
}

// scrapeSinglePageWithConfig scrapes one page only: no sitemap discovery,
// no link following, no archive history. It reuses the same parsing,
// rule engine, preview shape and apply path as the full crawl, so the
// preview and Apply button behave identically; the result is marked
// Single so the apply step never delists products missing from it.
func scrapeSinglePageWithConfig(rawURL string, pc *scrapeConfig, rules []scrapeRule) (*scrapeResult, error) {
	return scrapeProviderWithConfigMode(rawURL, pc, rules, true)
}

func scrapeProviderWithConfigMode(rawURL string, pc *scrapeConfig, rules []scrapeRule, single bool) (*scrapeResult, error) {
	if rules == nil {
		rules = defaultSeedRules()
	}
	// cart.php is a cart page, not a product page: without a cart
	// session it shows no product and no config form (a bare GET lands
	// on the store homepage), so scraping it can only produce garbage
	// (wrong names, phantom locations). Refuse it outright and point
	// the admin at a real entry: the provider homepage or a product
	// page. The WHMCS config page itself is reached per product by
	// the add-to-cart flow in enrichWHMCSConfigLocations, never by
	// crawling cart.php.
	if u, err := url.Parse(rawURL); err == nil && u != nil &&
		strings.Contains(strings.ToLower(u.Path), "cart.php") {
		return nil, fmt.Errorf("cart.php 是购物车配置页（需要购物车会话），不是商品页，不能直接抓取；请用商家首页或商品页作为抓取入口（例如商家官网首页）")
	}
	// Whole-site crawling is removed: it produced garbage names,
	// phantom locations and duplicates. Scraping is now adapter
	// import (provider-specific, structured) or single-page only.
	// Adapter first; failure/empty falls back to the single page.
	if ad := adapterForURL(rawURL); ad != nil {
		if res, err := ad(rawURL, rules); err == nil && len(res.Products) > 0 {
			return res, nil
		}
	}
	single = true
	agg := newRuleResultsAgg()
	var pageChecks []scrapePageCheck
	var review []scrapeReviewItem
	html, base, err := fetchHTML(rawURL, 20*time.Second)
	if err != nil {
		// Cloudflare-blocked storefront (HTTP 403 even with a desktop
		// Chrome UA — TLS fingerprint, not the UA): fall back to the
		// newest web.archive.org snapshots of the same pages, when the
		// archive_fallback rule is enabled. The fallback is generic —
		// any provider whose live site blocks automated fetching gets
		// archive data instead of a bare 403.
		if strings.Contains(err.Error(), "HTTP 403") && archiveFallbackEnabled(rules) {
			if arch, aerr := scrapeProviderArchiveWithConfigMode(rawURL, rules, single); aerr == nil && len(arch.Products) > 0 {
				return arch, nil
			}
			return nil, fmt.Errorf("对方网站拦截了自动抓取（Cloudflare，HTTP 403），归档快照也无可用数据：%s。请手动录入商品，或稍后再试。", rawURL)
		}
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	title := ""
	if v, ok := doc.Find(`meta[property="og:site_name"]`).First().Attr("content"); ok {
		title = strings.TrimSpace(v)
	}
	if title == "" {
		title = strings.TrimSpace(doc.Find("title").First().Text())
	}
	// The name comes from the title's first non-generic segment: a
	// WHMCS store page is titled "Shopping Cart - RackNerd", and the
	// page word must never become the provider name.
	name := providerNameFromTitle(title)
	if name == "" {
		if u, err := url.Parse(base); err == nil {
			name = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	logo := extractProviderLogo(doc, base)
	description := ""
	if v, ok := doc.Find(`meta[name="description"]`).First().Attr("content"); ok {
		description = strings.TrimSpace(v)
	}
	if description == "" {
		if v, ok := doc.Find(`meta[property="og:description"]`).First().Attr("content"); ok {
			description = strings.TrimSpace(v)
		}
	}

	entryURL, _ := url.Parse(base)
	full := entryURL != nil && strings.Trim(entryURL.Path, "/") == ""
	if single {
		// A single-page scrape covers one page only, so it is never a
		// full crawl — even when the URL is a homepage. Keeping Full
		// false is what stops the apply step from delisting products
		// that simply were not on this one page.
		full = false
	}
	seen := map[string]bool{}
	category := ""
	if entryURL != nil {
		category = categoryLabel(entryURL.Path)
	}
	out := scrapePageProductsWithRules(doc, base, seen, category, rules)
	agg.merge(out.Results)
	if out.PageCheck.Checked {
		pageChecks = append(pageChecks, out.PageCheck)
	}
	review = append(review, out.Review...)
	products := out.Products
	applyPageFallbacks(doc, products)

	// Discover sub-pages: sitemap first (full crawls), then same-domain
	// product links from the entry page. The provider config can turn
	// either off and can include/exclude paths (e.g. soutarmc skips
	// /vps-hosting/, a landing-page copy of /vps/). Single-page mode
	// skips discovery entirely: only the given URL is fetched.
	discovered := []string{}
	if !single {
		seenURL := map[string]bool{base: true}
		addLink := func(u string) {
			if u == "" || seenURL[u] {
				return
			}
			seenURL[u] = true
			if !pc.urlAllowed(u) {
				return
			}
			discovered = append(discovered, u)
		}
		if full && pc.useSitemap() {
			for _, u := range fetchSitemapURLs(base) {
				addLink(u)
			}
		}
		if pc.followLinks() {
			for _, link := range extractProductLinks(doc, base) {
				addLink(link)
			}
		}
	}
	// Crawl every discovered line (caps only as a safety net).
	maxPages := pc.maxPages()
	maxProducts := pc.maxProducts()
	crawledCats := []struct{ url, cat string }{}
	if category != "" {
		crawledCats = append(crawledCats, struct{ url, cat string }{base, category})
	}
	tried := 0
	for _, link := range discovered {
		if tried >= maxPages || len(products) >= maxProducts {
			break
		}
		tried++
		subHTML, subBase, err := fetchHTML(link, 20*time.Second)
		if err != nil {
			continue
		}
		subDoc, err := goquery.NewDocumentFromReader(strings.NewReader(subHTML))
		if err != nil {
			continue
		}
		subCat := ""
		if u, err := url.Parse(subBase); err == nil {
			subCat = categoryLabel(u.Path)
		}
		subResults := scrapePageProductsWithRules(subDoc, subBase, seen, subCat, rules)
		agg.merge(subResults.Results)
		if subResults.PageCheck.Checked {
			pageChecks = append(pageChecks, subResults.PageCheck)
		}
		review = append(review, subResults.Review...)
		sub := subResults.Products
		applyPageFallbacks(subDoc, sub)
		products = append(products, sub...)
		if subCat != "" {
			crawledCats = append(crawledCats, struct{ url, cat string }{subBase, subCat})
		}
	}
	// Landing-page copies (see dropLandingPageCopies): drop them before
	// the archive phase, and keep those pages out of it too — their
	// snapshots would reintroduce the same conflicting copies as
	// delisted rows, which collide with the live row on the apply
	// identity just like the live copies do. Gated on the twin_dedup
	// rule: disabling the rule keeps all copies.
	if twinDedupEnabled(rules) {
		var dropped map[string]bool
		products, dropped = dropLandingPageCopies(products)
		if len(dropped) > 0 {
			keptCats := crawledCats[:0]
			for _, cc := range crawledCats {
				if !dropped[cc.url] {
					keptCats = append(keptCats, cc)
				}
			}
			crawledCats = keptCats
		}
	}
	// WHMCS config pages: the "Server Location" dropdown is the
	// authoritative full location list for a plan. Runs on the live
	// products only, before the archive phase merges in history
	// (a snapshot's locations are historical and must not be
	// overwritten with today's config page).
	enrichWHMCSConfigLocations(&products)
	// Archived snapshots: two old captures per crawled line, best effort.
	// A missed archive (no captures, timeout, non-200) never fails the
	// live crawl; the whole phase is bounded by one deadline. Archive
	// fetches run in parallel (4 workers): web.archive.org answers
	// slowly, and a sequential pass starves the last lines — the
	// Windows VPS history was lost that way. Each line dedups against
	// its own seen map; the merge below dedups against the live crawl.
	// Gated on the archive_history rule: disabling the rule skips the
	// phase entirely (live-only crawl). Archive is best-effort: a failed
	// page never fails the live crawl, and the status below says so.
	archiveStatus := ""
	histAdded := 0
	if single {
		// Single-page mode fetches only the given URL: no archive
		// snapshots of other pages.
		archiveStatus = "archive: off (single page)"
	} else if !archiveHistoryEnabled(rules) {
		archiveStatus = "archive: off (rule disabled)"
	} else {
		deadline := time.Now().Add(90 * time.Second)
		type archOut struct {
			products []ScrapedProduct
			status   string
		}
		archCh := make(chan archOut, len(crawledCats))
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for _, cc := range crawledCats {
			if time.Now().After(deadline) || len(products) >= maxProducts {
				break
			}
			wg.Add(1)
			go func(cc struct{ url, cat string }) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				prods, status := fetchArchiveSnapshots(cc.url, cc.cat, deadline, rules)
				archCh <- archOut{products: prods, status: status}
			}(cc)
		}
		wg.Wait()
		close(archCh)
		okPages, nonePages, errPages := 0, 0, 0
		for o := range archCh {
			switch o.status {
			case "ok":
				okPages++
			case "none":
				nonePages++
			default:
				errPages++
			}
			for _, p := range o.products {
				if len(products) >= maxProducts {
					break
				}
				key := scrapeDedupKey(p.Category, &p)
				if seen[key] {
					continue
				}
				seen[key] = true
				products = append(products, p)
				histAdded++
			}
		}
		agg.addFound("归档历史", histAdded)
		archiveStatus = fmt.Sprintf("archive: %d history, %d pages ok, %d no snapshots, %d unreachable",
			histAdded, okPages, nonePages, errPages)
	}
	// Same rule for archive copies: a snapshot twin of a live plan
	// that has no purchase path adds nothing (the live plan is the
	// current record); a twin at a different price is history and is kept.
	if twinDedupEnabled(rules) {
		products, _ = dropLandingPageCopies(products)
	}
	note := ""
	if len(products) == 0 {
		note = "No product plans were recognized on this page. The layout may not use pricing tables/cards; add products manually in Admin."
	} else {
		note = fmt.Sprintf("%d plan(s) recognized. Review and edit before saving.", len(products))
	}
	return &scrapeResult{
		Provider:      scrapedProvider{Name: name, Website: base, LogoURL: logo, Description: description},
		Products:      products,
		FetchedAt:     time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		Note:          note,
		Full:          full,
		Single:        single,
		RuleResults:   agg.list(),
		ConfigApplied: pc != nil,
		PageChecks:    pageChecks,
		Review:        review,
		ArchiveStatus: archiveStatus,
	}, nil
}

// ---- sitemap discovery ----

var sitemapKeep = []string{"vps", "dedicated", "hosting", "server", "colocation", "specials", "gpu"}

var sitemapExclude = []string{"datacenter", "about", "contact", "terms", "privacy",
	"service-level", "affiliate", "reseller-program", "ctrl-control-panel", "raid",
	"login", "cart", "blog", "support", "faq", "knowledge", "announcement",
	"black-friday", "promo", "coupon"}

// isProductSitemapPath reports whether a sitemap path looks like a product
// line (not a company page, datacenter page, or legal page).
func isProductSitemapPath(path string) bool {
	p := strings.ToLower(strings.Trim(path, "/"))
	if p == "" || strings.Contains(p, "/") {
		return false
	}
	for _, bad := range sitemapExclude {
		if strings.Contains(p, bad) {
			return false
		}
	}
	for _, kw := range sitemapKeep {
		if strings.Contains(p, kw) {
			return true
		}
	}
	return false
}

type sitemapXML struct {
	URLs []struct {
		Loc string `xml:"loc"`
	} `xml:"url"`
	Sitemaps []struct {
		Loc string `xml:"loc"`
	} `xml:"sitemap"`
}

// parseSitemapXML splits a sitemap (or sitemap index) body into page URLs
// and nested sitemap URLs.
func parseSitemapXML(body string) (urls, sitemaps []string) {
	var sm sitemapXML
	if err := xml.Unmarshal([]byte(body), &sm); err != nil {
		return nil, nil
	}
	for _, e := range sm.URLs {
		if e.Loc != "" {
			urls = append(urls, e.Loc)
		}
	}
	for _, s := range sm.Sitemaps {
		if s.Loc != "" {
			sitemaps = append(sitemaps, s.Loc)
		}
	}
	return urls, sitemaps
}

// fetchSitemapURLs returns the provider's product-line URLs from
// sitemap.xml. Any failure returns an empty list: the crawl still works
// from the page's own links.
func fetchSitemapURLs(base string) []string {
	u, err := url.Parse(base)
	if err != nil {
		return nil
	}
	smURL := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/sitemap.xml"}).String()
	out := []string{}
	seen := map[string]bool{}
	var walk func(sitemapURL string, depth int)
	walk = func(sitemapURL string, depth int) {
		if depth > 1 {
			return
		}
		b, _, err := fetchHTML(sitemapURL, 15*time.Second)
		if err != nil {
			return
		}
		urls, nested := parseSitemapXML(b)
		for _, s := range nested {
			if !seen[s] {
				seen[s] = true
				walk(s, depth+1)
			}
		}
		for _, loc := range urls {
			if loc == "" || seen[loc] {
				continue
			}
			seen[loc] = true
			lu, err := url.Parse(loc)
			if err != nil || lu.Hostname() != u.Hostname() {
				continue
			}
			if isProductSitemapPath(lu.Path) {
				out = append(out, loc)
			}
		}
	}
	walk(smURL, 0)
	sort.Strings(out)
	return out
}

// ---- archive fallback (Cloudflare-blocked storefronts) ----

// fetchArchiveLatest returns the newest web.archive.org snapshot of a
// page (raw "id_" HTML) plus its capture date ("2006-01-02"). Any
// failure (no captures, timeout, non-200) is an error; the caller
// decides whether to fall back further. web.archive.org throttles
// bursts and fails transiently, so both requests retry (availability
// twice, snapshot three times with 2s/5s backoff) before giving up.
func fetchArchiveLatest(pageURL string, deadline time.Time) (string, string, error) {
	if time.Now().After(deadline) {
		return "", "", fmt.Errorf("archive deadline exceeded")
	}
	avail := fmt.Sprintf("%s/wayback/available?url=%s", archiveAvailabilityBase, url.QueryEscape(pageURL))
	var body string
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		body, _, err = fetchHTML(avail, 15*time.Second)
		if err == nil {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		return "", "", err
	}
	var av struct {
		ArchivedSnapshots struct {
			Closest struct {
				Available bool   `json:"available"`
				URL       string `json:"url"`
				Timestamp string `json:"timestamp"`
			} `json:"closest"`
		} `json:"archived_snapshots"`
	}
	if err := json.Unmarshal([]byte(body), &av); err != nil {
		return "", "", err
	}
	c := av.ArchivedSnapshots.Closest
	if !c.Available || c.URL == "" || len(c.Timestamp) < 8 {
		return "", "", fmt.Errorf("no archive snapshot for %s", pageURL)
	}
	// Raw snapshot HTML ("id_" variant): no Wayback toolbar rewrite.
	snapURL := c.URL
	if i := strings.Index(snapURL, "/web/"); i >= 0 {
		rest := snapURL[i+len("/web/"):]
		if j := strings.Index(rest, "/"); j > 0 {
			snapURL = snapURL[:i] + "/web/" + rest[:j] + "id_" + rest[j:]
		}
	}
	html := ""
	for attempt := 0; attempt < 3; attempt++ {
		html, _, err = fetchHTML(snapURL, 20*time.Second)
		if err == nil {
			break
		}
		if attempt < 2 {
			time.Sleep(time.Duration(2+3*attempt) * time.Second)
		}
	}
	if err != nil {
		return "", "", err
	}
	date := c.Timestamp[:4] + "-" + c.Timestamp[4:6] + "-" + c.Timestamp[6:8]
	return html, date, nil
}

// scrapeArchiveDoc parses one archived page the same way the live crawl
// parses a page, then marks every plan as archive data: source
// "archive" with its capture date, delisted (it is snapshot-time data,
// not a verified live offer), and stock "unknown" — an old snapshot
// cannot prove a plan is still in stock.
func scrapeArchiveDoc(doc *goquery.Document, pageURL, category, snapDate string, seen map[string]bool) []ScrapedProduct {
	return scrapeArchiveDocWithRules(doc, pageURL, category, snapDate, seen, defaultSeedRules()).Products
}

// scrapeArchiveDocWithRules is scrapeArchiveDoc with an explicit rule list.
// A fallback snapshot is the current catalog as best known (the live site
// is unreachable), so its plans are NOT delisted and their stock is the
// stock the page itself shows: a plan the snapshot marks "Out of Stock"
// is stock='out', not delisted. Delisted is reserved for plans that are
// actually gone — the apply pass marks those (absent from a full crawl),
// and the archive-history phase marks old-snapshot plans (see
// fetchArchiveSnapshots). Source + snapshot date still mark the rows as
// snapshot data, so the storefront can show the capture date.
func scrapeArchiveDocWithRules(doc *goquery.Document, pageURL, category, snapDate string, seen map[string]bool, rules []scrapeRule) ruleRunOutput {
	out := scrapePageProductsWithRules(doc, pageURL, seen, category, rules)
	applyPageFallbacks(doc, out.Products)
	for i := range out.Products {
		out.Products[i].Source = "archive"
		out.Products[i].SnapshotDate = snapDate
	}
	return out
}

// scrapeProviderArchive replays the live crawl against the newest
// web.archive.org snapshots: the entry page, then the product pages its
// own links point to. It is the fallback when the live site answers
// 403 (Cloudflare). Snapshot fetches are slow, so the whole phase is
// bounded by one deadline and capped at 20 pages.
func scrapeProviderArchive(entryURL string) (*scrapeResult, error) {
	return scrapeProviderArchiveWithConfig(entryURL, defaultSeedRules())
}

// scrapeProviderArchiveWithConfig is scrapeProviderArchive with an
// explicit rule list.
func scrapeProviderArchiveWithConfig(entryURL string, rules []scrapeRule) (*scrapeResult, error) {
	return scrapeProviderArchiveWithConfigMode(entryURL, rules, false)
}

// scrapeProviderArchiveWithConfigMode is the archive fallback with a
// single-page flag: in single mode only the entry URL's snapshot is
// parsed, no linked pages are followed.
func scrapeProviderArchiveWithConfigMode(entryURL string, rules []scrapeRule, single bool) (*scrapeResult, error) {
	deadline := time.Now().Add(120 * time.Second)
	entryHTML, snapDate, err := fetchArchiveLatest(entryURL, deadline)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(entryHTML))
	if err != nil {
		return nil, err
	}
	title := ""
	if v, ok := doc.Find(`meta[property="og:site_name"]`).First().Attr("content"); ok {
		title = strings.TrimSpace(v)
	}
	if title == "" {
		title = strings.TrimSpace(doc.Find("title").First().Text())
	}
	name := ""
	if title != "" {
		parts := regexp.MustCompile(`[-|–—]`).Split(title, -1)
		name = strings.TrimSpace(parts[0])
	}
	if name == "" {
		if u, err := url.Parse(entryURL); err == nil {
			name = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	logo := extractProviderLogo(doc, entryURL)
	description := ""
	if v, ok := doc.Find(`meta[name="description"]`).First().Attr("content"); ok {
		description = strings.TrimSpace(v)
	}
	entryParsed, _ := url.Parse(entryURL)
	full := entryParsed != nil && strings.Trim(entryParsed.Path, "/") == ""
	if single {
		full = false
	}
	category := ""
	if entryParsed != nil {
		category = categoryLabel(entryParsed.Path)
	}
	seen := map[string]bool{}
	agg := newRuleResultsAgg()
	var pageChecks []scrapePageCheck
	var review []scrapeReviewItem
	out := scrapeArchiveDocWithRules(doc, entryURL, category, snapDate, seen, rules)
	agg.merge(out.Results)
	if out.PageCheck.Checked {
		pageChecks = append(pageChecks, out.PageCheck)
	}
	review = append(review, out.Review...)
	products := out.Products
	const maxArchivePages = 20
	const maxProducts = 500
	tried := 0
	// Single-page mode parses only the entry URL's snapshot: linked
	// pages are not followed, even from the archive.
	if !single {
		for _, link := range extractProductLinks(doc, entryURL) {
			if tried >= maxArchivePages || len(products) >= maxProducts || time.Now().After(deadline) {
				break
			}
			tried++
			subHTML, subDate, err := fetchArchiveLatest(link, deadline)
			if err != nil {
				continue
			}
			subDoc, err := goquery.NewDocumentFromReader(strings.NewReader(subHTML))
			if err != nil {
				continue
			}
			subCat := ""
			if u, err := url.Parse(link); err == nil {
				subCat = categoryLabel(u.Path)
			}
			subOut := scrapeArchiveDocWithRules(subDoc, link, subCat, subDate, seen, rules)
			agg.merge(subOut.Results)
			if subOut.PageCheck.Checked {
				pageChecks = append(pageChecks, subOut.PageCheck)
			}
			review = append(review, subOut.Review...)
			products = append(products, subOut.Products...)
		}
	}
	// Same landing-page rule as the live crawl: a snapshot twin of a
	// plan that is also sold from a store-backed snapshot adds nothing.
	// Gated on the twin_dedup rule.
	if twinDedupEnabled(rules) {
		products, _ = dropLandingPageCopies(products)
	}
	note := fmt.Sprintf("官网直连被 Cloudflare 拦截（HTTP 403），以下为 web.archive.org 快照数据（首页快照 %s），价格、库存为快照时数据，入库前请核对。", snapDate)
	return &scrapeResult{
		Provider:      scrapedProvider{Name: name, Website: entryURL, LogoURL: logo, Description: description},
		Products:      products,
		FetchedAt:     time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		Note:          note,
		Full:          full,
		Single:        single,
		RuleResults:   agg.list(),
		PageChecks:    pageChecks,
		Review:        review,
		ArchiveStatus: fmt.Sprintf("archive: %d snapshot products", len(products)),
	}, nil
}

// ---- archived snapshots (history / delisted plans) ----

// fetchArchiveSnapshots pulls up to two old captures of a product-line page
// from web.archive.org's CDX index and parses the plans in them. Every
// returned plan is marked delisted + source "archive": it is history, not a
// live offer. Any failure (no captures, timeout, bad snapshot) returns
// nothing and never affects the live crawl. Dedup uses a fresh per-call
// seen map; the caller merges against the live crawl's seen map.
// The status reports the outcome so the caller can say so clearly:
// "ok" (found products), "none" (no usable captures / nothing parsed),
// "error" (CDX or snapshot fetch failed).
func fetchArchiveSnapshots(pageURL, category string, deadline time.Time, rules []scrapeRule) ([]ScrapedProduct, string) {
	seen := map[string]bool{}
	if time.Now().After(deadline) {
		return nil, "error"
	}
	u, err := url.Parse(pageURL)
	if err != nil {
		return nil, "error"
	}
	hostPath := u.Hostname() + u.Path
	cdx := fmt.Sprintf("%s/cdx/search/cdx?url=%s&output=json&fl=timestamp,original,statuscode&filter=statuscode:200&collapse=digest&from=2020&to=2025&limit=2",
		archiveBase, url.QueryEscape(hostPath))
	body, _, err := fetchHTML(cdx, 15*time.Second)
	if err != nil {
		return nil, "error"
	}
	var rows [][]string
	if err := json.Unmarshal([]byte(body), &rows); err != nil || len(rows) < 2 {
		return nil, "none"
	}
	out := []ScrapedProduct{}
	fetchedAny := false
	for _, r := range rows[1:] {
		if time.Now().After(deadline) {
			break
		}
		if len(r) < 3 || r[2] != "200" {
			continue
		}
		snap := fmt.Sprintf("https://web.archive.org/web/%sid_/%s", r[0], r[1])
		snapHTML, _, err := fetchHTML(snap, 15*time.Second)
		if err != nil {
			// web.archive.org throttles bursts (parallel category
			// fetches); one retry after a short pause usually lands.
			time.Sleep(2 * time.Second)
			snapHTML, _, err = fetchHTML(snap, 15*time.Second)
			if err != nil {
				continue
			}
		}
		fetchedAny = true
		snapDoc, err := goquery.NewDocumentFromReader(strings.NewReader(snapHTML))
		if err != nil {
			continue
		}
		// Parse against the live page URL so source/buy links stay usable.
		snapDate := ""
		if len(r[0]) >= 8 {
			snapDate = r[0][:4] + "-" + r[0][4:6] + "-" + r[0][6:8]
		}
		prods := scrapePageProductsWithRules(snapDoc, pageURL, seen, category, rules)
		for _, p := range prods.Products {
			p.Delisted = true
			p.Source = "archive"
			p.SnapshotDate = snapDate
			out = append(out, p)
		}
	}
	if len(out) > 0 {
		return out, "ok"
	}
	if fetchedAny {
		return nil, "none"
	}
	return nil, "error"
}

func ptrFloat(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'f', -1, 64)
}

// probeStock judges a product's stock from the webpage's own feedback.
// Returns "in", "out", or "" (cannot determine — never guess).
//
// The buy page is product-specific, so its whole text is the product's
// feedback: any out-of-stock marker there means this product is out.
// The source page is usually a shared category page, so whole-page
// matching would blame this product for a sibling's "Out of Stock" —
// instead the verdict is read from the window around this product's own
// name on that page, and "" when the name is not found there at all.
// A disabled buy button ("Out of Stock" / "Notify me") counts the same
// as the words: it is the page saying the plan cannot be bought.
func probeStock(name, sourceURL, buyURL string) string {
	if buyURL != "" {
		html, _, err := fetchHTML(buyURL, 15*time.Second)
		if err != nil {
			return ""
		}
		// Same verdict order as WHMCS/browser (classifyStockPage):
		// challenge -> definitive out -> real buyable -> weak out
		// -> password wall -> unknown. Sentinels pass through.
		stock, status, _ := classifyStockPage(html, false)
		if status == "need_verify" || status == "need_login" {
			return status
		}
		return stock
	}
	if sourceURL == "" {
		return ""
	}
	html, _, err := fetchHTML(sourceURL, 15*time.Second)
	if err != nil {
		return ""
	}
	if cloudflareChallengeRe.MatchString(html) {
		return "need_verify"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	// Attribute the verdict to this product's own block: the smallest
	// element containing the name (its heading/label) plus its parent
	// (the plan card or table row, which holds the buy button). A whole
	// page, or a window spanning neighbours, would blame this product
	// for a sibling's "Out of Stock".
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return ""
	}
	lower := strings.ToLower(name)
	var target *goquery.Selection
	targetLen := 0
	doc.Find("body *").Each(func(_ int, el *goquery.Selection) {
		txt := el.Text()
		if len(txt) > 4000 || !strings.Contains(strings.ToLower(txt), lower) {
			return
		}
		if target == nil || len(txt) < targetLen {
			target = el
			targetLen = len(txt)
		}
	})
	if target == nil {
		return ""
	}
	scopes := []*goquery.Selection{target}
	if parent := target.Parent(); parent.Length() > 0 && len(parent.Text()) <= 4000 {
		scopes = append(scopes, parent)
	}
	for _, sc := range scopes {
		// Same order, scoped to this plan's block: definitive out
		// (strong words / sold-out control) -> real buyable evidence
		// -> weak out words -> unknown.
		if whmcsStrongOutRe.MatchString(sc.Text()) || soldOutControlRe.MatchString(sc.Text()) || blockSoldOut(sc) {
			return "out"
		}
		if inWordsRe.MatchString(sc.Text()) || blockBuyable(sc) {
			return "in"
		}
		if outWordsRe.MatchString(sc.Text()) {
			return "out"
		}
	}
	return ""
}
