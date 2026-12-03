// Provider/product scraper (goquery + net/http).
// Heuristic extraction, same rules as the Node version: results are always
// shown to the admin for review/edit before they are saved.
package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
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
	"Miami", "Portland", "Salt Lake", "Tampa", "Detroit", "Ashburn", "Atlanta", "Buffalo",
	"Hong Kong", "Tokyo", "Singapore", "Sydney", "Seoul", "Osaka", "Taipei", "Mumbai",
	"London", "Frankfurt", "Amsterdam", "Paris", "Dusseldorf", "Sofia", "Moscow",
	"Toronto", "Montreal", "Vancouver", "Melbourne", "Auckland", "Johannesburg",
	"Worcestershire", "Roubaix", "Falkenstein", "Helsinki", "Stockholm", "Zurich", "Vienna"}

var outWordsRe = regexp.MustCompile(`(?i)out of stock|sold out|缺货|已售罄|no longer available|unavailable`)

var (
	priceMoRe1  = regexp.MustCompile(`(?i)\$ ?([\d,]+(?:\.\d{1,2})?)\s*/\s*(mo|month)`)
	priceMoRe2  = regexp.MustCompile(`(?i)([\d,]+(?:\.\d{1,2})?)\s*(USD|EUR|CNY|GBP)\s*/\s*(mo|month)`)
	priceYrRe   = regexp.MustCompile(`(?i)\$ ?([\d,]+(?:\.\d{1,2})?)\s*/\s*(yr|year)`)
	priceYr2Re  = regexp.MustCompile(`(?i)\$ ?([\d,]+(?:\.\d{1,2})?)\s*/\s*(yr|year)`)
	cpuRe       = regexp.MustCompile(`(?i)(\d+)\s*(?:vCPU|vCores?|CPU|Cores?)\b`)
	ramRe       = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(GB|MB)\s*(?:RAM|Memory|DDR\d?)`)
	storageRe   = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*(?:RAID-?\d*\s*)?(?:SSD|NVMe|HDD|Disk|Storage)`)
	trafficRe1  = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*(?:Monthly\s*)?(?:Traffic|Bandwidth|Transfer)`)
	trafficRe2  = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*@`)
	unlimitedRe = regexp.MustCompile(`(?i)unlimited\s*(traffic|bandwidth|transfer)`)
	ipv4Re      = regexp.MustCompile(`(?i)(\d+)\s*IPv4`)
	ipv4FreeRe  = regexp.MustCompile(`(?i)(\d+)\s*Free IP`)
	ipv6Re      = regexp.MustCompile(`(?i)(\d+)\s*IPv6`)
	virtRe      = regexp.MustCompile(`(?i)\b(KVM|OpenVZ|LXC|Xen|Hyper-V|VMware)\b`)
	cpuModelRe  = regexp.MustCompile(`(?i)\b(AMD EPYC|AMD Ryzen(?: \d+)?|Intel Xeon(?: [A-Z0-9-]+)?|Intel(?: Core)? i\d)\b`)
	// archARMRe / archX86Re: CPU architecture tokens in spec text.
	// ARM first: "Ampere" (Ampere Altra) and bare "ARM" both mean ARM64
	// servers; x86_64 covers the usual x86 spellings. Anything else
	// (e.g. a bare "64-bit") is not treated as an architecture signal.
	archARMRe  = regexp.MustCompile(`(?i)\b(ARM64|AArch64|ARM|Ampere)\b`)
	archX86Re  = regexp.MustCompile(`(?i)\b(x86_64|AMD64|x64)\b`)
	diskRe     = regexp.MustCompile(`(?i)\b(NVMe SSD|NVMe|SSD|HDD)\b`)
	portRe     = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(Gbps|Mbps)\b`)
	currencyRe = regexp.MustCompile(`(?i)\b(USD|EUR|CNY|GBP)\b`)
	monthRe    = regexp.MustCompile(`(?i)/\s*(mo|month)`)
	wsRe       = regexp.MustCompile(`\s+`)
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
	if strings.ToUpper(unit) == "TB" {
		f := *v * 1024
		return &f
	}
	return v
}

func parseBlock(s *goquery.Selection, base string) *ScrapedProduct {
	text := wsRe.ReplaceAllString(strings.TrimSpace(s.Text()), " ")
	if len(text) < 20 || len(text) > 4000 {
		return nil
	}
	var priceM []string
	if m := priceMoRe1.FindStringSubmatch(text); m != nil {
		priceM = m
	} else if m := priceMoRe2.FindStringSubmatch(text); m != nil {
		priceM = m
	} else if m := priceYrRe.FindStringSubmatch(text); m != nil {
		priceM = m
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
	// A block is a plan when it has a price and at least one spec signal.
	// VPS/dedicated blocks carry CPU/RAM; hosting/colocation blocks do
	// not — they carry storage ("30 GB SSD") or transfer ("10TB Monthly
	// Transfer") instead, and must not be dropped for lacking CPU/RAM.
	if cpuM == nil && ramM == nil && storageM == nil && trafficM == nil {
		return nil
	}

	name := ""
	if h := s.Find("h1,h2,h3,h4,.plan-name,.plan-title,.package-name,.title,.name").First(); h.Length() > 0 {
		// Titles may contain newlines/tabs ("Single Server\n\tColocation").
		name = wsRe.ReplaceAllString(strings.TrimSpace(h.Text()), " ")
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

	locations := []string{}
	for _, c := range knownCities {
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(c) + `\b`)
		if re.MatchString(text) {
			locations = append(locations, c)
		}
	}

	var ramMB *int64
	if ramM != nil {
		v, _ := strconv.ParseFloat(ramM[1], 64)
		if strings.ToUpper(ramM[2]) == "GB" {
			v *= 1024
		}
		ramMB = intPtr(int64(v))
	}

	currency := "USD"
	if m := currencyRe.FindStringSubmatch(text); m != nil {
		currency = strings.ToUpper(m[1])
	}
	var priceMonth, priceYear *float64
	if monthRe.MatchString(priceM[0]) {
		priceMonth = parseNum(priceM)
		if y := priceYr2Re.FindStringSubmatch(text); y != nil {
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
	var buyURL *string
	if a := s.Find("a[href]").Last(); a.Length() > 0 {
		if href, ok := a.Attr("href"); ok {
			buyURL = absURL(base, href)
		}
	}
	return &ScrapedProduct{
		Name: name, CPU: cpu, RAMMB: ramMB,
		StorageGB:        toGB(parseNum(storageM), storageUnit(storageM)),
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

func fetchHTML(urlStr string, timeout time.Duration) (string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", scraperUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, urlStr)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", "", err
	}
	finalURL := urlStr
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return string(body), finalURL, nil
}

// productLinkKeywords scores a link as a likely product/plans page.
// Matched against the link URL path and its visible text.
var productLinkKeywords = []string{
	"vps", "dedicated", "bare-metal", "baremetal", "cloud-server", "cloudserver",
	"server", "hosting", "plan", "pricing", "price", "configure", "deploy",
	"ryzen", "epyc", "xeon", "kvm", "storage-vps", "storage",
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
// ("kvm-vps" -> "KVM VPS"). Unknown slugs are title-cased generically.
func categoryLabel(path string) string {
	slug := strings.Trim(path, "/")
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

// scrapeDedupKey identifies a plan across live and archive crawls:
// category + name + prices. Two configs sharing a name at different
// prices are different products; the same plan at an old price is a
// different (historical) product.
func scrapeDedupKey(category string, p *ScrapedProduct) string {
	return fmt.Sprintf("%s|%s|%v|%v", category, p.Name, ptrFloat(p.PriceMonth), ptrFloat(p.PriceYear))
}

// scrapePageProducts extracts products from one fetched HTML document.
// category is the product line the page belongs to; it is baked into the
// plan names and the dedup key so the same plan on two lines stays two
// products.
func scrapePageProducts(doc *goquery.Document, base string, seen map[string]bool, category string) []ScrapedProduct {
	products := []ScrapedProduct{}
	selectors := []string{
		".pricing-table .plan, .pricing .plan, .pricing-card, .plan-card",
		`[class*="pricing"] [class*="plan"], [class*="package"], [class*="product-card"]`,
		"table.pricing tr, table.plans tr, table.plan-list tr, table[class*=\"plan\"] tr, .server-list tr",
		".plan, .package, .pricing-item",
		// RackNerd hosting/colocation plans are plain .box cards
		// (".box.shared", ".box.colo") with a .title and a price.
		".box",
	}
	for _, sel := range selectors {
		doc.Find(sel).Each(func(_ int, el *goquery.Selection) {
			p := parseBlock(el, base)
			if p == nil {
				return
			}
			if pre := categoryPrefix(category, p.Name); pre != "" {
				p.Name = pre + " " + p.Name
			}
			key := scrapeDedupKey(category, p)
			if seen[key] {
				return
			}
			seen[key] = true
			p.SourceURL = base
			p.Category = category
			p.Source = "live"
			products = append(products, *p)
		})
		if len(products) >= 3 {
			break
		}
	}
	return products
}

// applyPageFallbacks fills virtualization/architecture from the page text
// for plans whose own block did not name them (e.g. an "ARM VPS" category).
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
}

// scrapeProvider fetches a provider website and heuristically extracts the
// provider name, logo, description and product plans. A crawl starting at
// the provider homepage covers the whole site: product lines are discovered
// from sitemap.xml plus same-domain product links, and (best effort) two
// archived snapshots per line are pulled from web.archive.org so plans that
// no longer sell are kept as delisted history.
func scrapeProvider(rawURL string) (*scrapeResult, error) {
	html, base, err := fetchHTML(rawURL, 20*time.Second)
	if err != nil {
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
	name := ""
	if title != "" {
		parts := regexp.MustCompile(`[-|–—]`).Split(title, -1)
		name = strings.TrimSpace(parts[0])
	}
	if name == "" {
		if u, err := url.Parse(base); err == nil {
			name = strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	var logo *string
	if v, ok := doc.Find(`meta[property="og:image"]`).First().Attr("content"); ok && v != "" {
		logo = absURL(base, v)
	} else if v, ok := doc.Find(`meta[name="twitter:image"]`).First().Attr("content"); ok && v != "" {
		logo = absURL(base, v)
	} else if v, ok := doc.Find(`link[rel="icon"], link[rel="shortcut icon"]`).First().Attr("href"); ok && v != "" {
		logo = absURL(base, v)
	} else {
		doc.Find("img").EachWithBreak(func(_ int, img *goquery.Selection) bool {
			if src, ok := img.Attr("src"); ok && strings.Contains(strings.ToLower(src), "logo") {
				logo = absURL(base, src)
				return false
			}
			return true
		})
	}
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
	seen := map[string]bool{}
	category := ""
	if entryURL != nil {
		category = categoryLabel(entryURL.Path)
	}
	products := scrapePageProducts(doc, base, seen, category)
	applyPageFallbacks(doc, products)

	// Discover sub-pages: sitemap first (full crawls), then same-domain
	// product links from the entry page.
	discovered := []string{}
	seenURL := map[string]bool{base: true}
	addLink := func(u string) {
		if u == "" || seenURL[u] {
			return
		}
		seenURL[u] = true
		discovered = append(discovered, u)
	}
	if full {
		for _, u := range fetchSitemapURLs(base) {
			addLink(u)
		}
	}
	for _, link := range extractProductLinks(doc, base) {
		addLink(link)
	}
	// Crawl every discovered line (caps only as a safety net).
	const maxPages = 60
	const maxProducts = 500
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
		sub := scrapePageProducts(subDoc, subBase, seen, subCat)
		applyPageFallbacks(subDoc, sub)
		products = append(products, sub...)
		if subCat != "" {
			crawledCats = append(crawledCats, struct{ url, cat string }{subBase, subCat})
		}
	}
	// Archived snapshots: two old captures per crawled line, best effort.
	// A missed archive (no captures, timeout, non-200) never fails the
	// live crawl; the whole phase is bounded by one deadline. Archive
	// fetches run in parallel (4 workers): web.archive.org answers
	// slowly, and a sequential pass starves the last lines — the
	// Windows VPS history was lost that way. Each line dedups against
	// its own seen map; the merge below dedups against the live crawl.
	deadline := time.Now().Add(90 * time.Second)
	type archOut struct {
		products []ScrapedProduct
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
			archCh <- archOut{fetchArchiveSnapshots(cc.url, cc.cat, deadline)}
		}(cc)
	}
	wg.Wait()
	close(archCh)
	for o := range archCh {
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
		}
	}
	note := ""
	if len(products) == 0 {
		note = "No product plans were recognized on this page. The layout may not use pricing tables/cards; add products manually in Admin."
	} else {
		note = fmt.Sprintf("%d plan(s) recognized. Review and edit before saving.", len(products))
	}
	return &scrapeResult{
		Provider:  scrapedProvider{Name: name, Website: base, LogoURL: logo, Description: description},
		Products:  products,
		FetchedAt: time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		Note:      note,
		Full:      full,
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

// ---- archived snapshots (history / delisted plans) ----

// fetchArchiveSnapshots pulls up to two old captures of a product-line page
// from web.archive.org's CDX index and parses the plans in them. Every
// returned plan is marked delisted + source "archive": it is history, not a
// live offer. Any failure (no captures, timeout, bad snapshot) returns
// nothing and never affects the live crawl. Dedup uses a fresh per-call
// seen map; the caller merges against the live crawl's seen map.
func fetchArchiveSnapshots(pageURL, category string, deadline time.Time) []ScrapedProduct {
	seen := map[string]bool{}
	if time.Now().After(deadline) {
		return nil
	}
	u, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	hostPath := u.Hostname() + u.Path
	cdx := fmt.Sprintf("https://web.archive.org/cdx/search/cdx?url=%s&output=json&fl=timestamp,original,statuscode&filter=statuscode:200&collapse=digest&from=2020&to=2025&limit=2",
		url.QueryEscape(hostPath))
	body, _, err := fetchHTML(cdx, 15*time.Second)
	if err != nil {
		return nil
	}
	var rows [][]string
	if err := json.Unmarshal([]byte(body), &rows); err != nil || len(rows) < 2 {
		return nil
	}
	out := []ScrapedProduct{}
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
		snapDoc, err := goquery.NewDocumentFromReader(strings.NewReader(snapHTML))
		if err != nil {
			continue
		}
		// Parse against the live page URL so source/buy links stay usable.
		for _, p := range scrapePageProducts(snapDoc, pageURL, seen, category) {
			p.Delisted = true
			p.Source = "archive"
			out = append(out, p)
		}
	}
	return out
}

func ptrFloat(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'f', -1, 64)
}

// probeStock fetches a product source page and looks for out-of-stock
// markers. Returns "in", "out", or "" (cannot determine).
func probeStock(sourceURL, buyURL string) string {
	u := sourceURL
	if u == "" {
		u = buyURL
	}
	if u == "" {
		return ""
	}
	html, _, err := fetchHTML(u, 15*time.Second)
	if err != nil {
		return ""
	}
	if outWordsRe.MatchString(html) {
		return "out"
	}
	return "in"
}
