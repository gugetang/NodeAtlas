// Provider/product scraper (goquery + net/http).
// Heuristic extraction, same rules as the Node version: results are always
// shown to the admin for review/edit before they are saved.
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"
)

const scraperUA = "Mozilla/5.0 (compatible; ServerNavigationBot/1.0)"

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
	trafficRe1  = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*(?:Traffic|Bandwidth|Transfer)`)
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
	if cpuM == nil && ramM == nil {
		return nil
	}

	name := ""
	if h := s.Find("h1,h2,h3,h4,.plan-name,.plan-title,.package-name,.title,.name").First(); h.Length() > 0 {
		name = strings.TrimSpace(h.Text())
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
	storageM := storageRe.FindStringSubmatch(text)
	trafficM := trafficRe1.FindStringSubmatch(text)
	if trafficM == nil {
		trafficM = trafficRe2.FindStringSubmatch(text)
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

// scrapePageProducts extracts products from one fetched HTML document.
func scrapePageProducts(doc *goquery.Document, base string, seen map[string]bool) []ScrapedProduct {
	products := []ScrapedProduct{}
	selectors := []string{
		".pricing-table .plan, .pricing .plan, .pricing-card, .plan-card",
		`[class*="pricing"] [class*="plan"], [class*="package"], [class*="product-card"]`,
		"table.pricing tr, table.plans tr, table.plan-list tr, table[class*=\"plan\"] tr, .server-list tr",
		".plan, .package, .pricing-item",
	}
	for _, sel := range selectors {
		doc.Find(sel).Each(func(_ int, el *goquery.Selection) {
			p := parseBlock(el, base)
			if p == nil {
				return
			}
			key := fmt.Sprintf("%s|%v|%v", p.Name, ptrFloat(p.PriceMonth), ptrFloat(p.PriceYear))
			if seen[key] {
				return
			}
			seen[key] = true
			p.SourceURL = base
			products = append(products, *p)
		})
		if len(products) >= 3 {
			break
		}
	}
	return products
}

// scrapeProvider fetches a provider website and heuristically extracts the
// provider name, logo, description and VPS product plans.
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

	seen := map[string]bool{}
	products := scrapePageProducts(doc, base, seen)
	// If the given page has no (or almost no) pricing table — e.g. a
	// homepage — follow same-domain links that look like product/plans
	// pages and scrape those too.
	if len(products) < 3 {
		// Try up to 5 sub-pages (not just until a product count is hit),
		// so a VPS plans page still gets tried even if a dedicated-servers
		// page already yielded many products.
		tried := 0
		for _, link := range extractProductLinks(doc, base) {
			if tried >= 5 || len(products) >= 30 {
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
			products = append(products, scrapePageProducts(subDoc, subBase, seen)...)
		}
	}
	if len(products) > 0 {
		if m := virtRe.FindStringSubmatch(doc.Find("body").Text()); m != nil {
			for i := range products {
				if products[i].Virtualization == nil {
					v := m[1]
					products[i].Virtualization = &v
				}
			}
		}
		// Same page-level fallback for architecture: a plan block may not
		// name the arch while the page does (e.g. an "ARM VPS" category).
		if a := parseArch(doc.Find("body").Text()); a != nil {
			for i := range products {
				if products[i].Arch == nil {
					v := *a
					products[i].Arch = &v
				}
			}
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
	}, nil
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
