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
	"net"
	"net/http"
	"net/netip"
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

var outWordsRe = regexp.MustCompile(`(?i)out of stock|sold out|缺货|已售罄|售罄|无货|没货|没有货|暂无库存|库存不足|no longer available|unavailable|not available|stokta yok|ausverkauft|rupture de stock|нет в наличии|agotado|esgotado|esaurito|uitverkocht|在庫なし|품절|غير متوفر|स्टॉक में नहीं|brak w magazynie|vyprodáno|slut i lager|utsolgt|udsolgt|loppuunmyyty|εξαντλήθηκε|elfogyott|stoc epuizat|немає в наявності|hết hàng|สินค้าหมด|stok habis|kehabisan stok|wala sa stock|אזל מהמלאי`)

// inWordsRe is an explicit in-stock signal. A plan with neither this
// (nor a buy/order link or button in its own block) nor an out-of-stock
// marker is "unknown" — never assumed in stock.
var inWordsRe = regexp.MustCompile(`(?i)\bin[ -]?stock\b|available now|有货|现货|库存充足|stokta var|auf lager|en stock|в наличии|em estoque|disponibile|op voorraad|在庫あり|재고 있음|متوفر|स्टॉक में है|w magazynie|skladem|i lager|på lager|varastossa|σε απόθεμα|készleten|în stoc|в наявності|còn hàng|มีสินค้า|stok tersedia|dalam stok|may stock|במלאי`)

// buySignalRe matches buy/order call-to-action text inside a product
// block (link or button label). It is deliberately narrower than
// buyLinkRe: "get started" marketing copy is not a purchase signal.
var buySignalRe = regexp.MustCompile(`(?i)buy now|order now|add to cart|checkout|deploy now|configure now|立即购买|立即订购|加入购物车|下单|订购|购买`)

// stockFromSignals decides stock from product-level signals only:
// out-of-stock words win, then an explicit in-stock phrase or a
// buy/order link/button in the block, otherwise unknown.
func stockFromSignals(text string, buySignal bool) string {
	if outWordsRe.MatchString(text) {
		return "out"
	}
	if buySignal || inWordsRe.MatchString(text) {
		return "in"
	}
	return "unknown"
}

var (
	// Price token: the full digit run with ,/. separators. Validation
	// (thousands grouping, decimal places, > 0) happens in
	// parsePriceValue; the regex must not truncate a malformed token
	// into a plausible-looking smaller price.
	priceToken            = `(\d[\d.,]*\d|\d)`
	priceMoRe1            = regexp.MustCompile(`(?i)\$ ?` + priceToken + `\s*/\s*(mo|month)`)
	priceMoRe2            = regexp.MustCompile(`(?i)` + priceToken + `\s*(USD|EUR|CNY|GBP)\s*/\s*(mo|month)`)
	priceYrRe             = regexp.MustCompile(`(?i)\$ ?` + priceToken + `\s*/\s*(yr|year|annually|annual)`)
	priceYr2Re            = priceYrRe
	priceMonthlyLabelRe   = regexp.MustCompile(`(?i)\bmonthly:?\s*\$ ?` + priceToken)
	priceQuarterlyLabelRe = regexp.MustCompile(`(?i)\bquarterly:?\s*\$ ?` + priceToken)
	priceYearlyLabelRe    = regexp.MustCompile(`(?i)\b(?:yearly|annually|annual):?\s*\$ ?` + priceToken)
	cpuRe                 = regexp.MustCompile(`(?i)(\d+)\s*(?:vCPU|Virtual Cores?|vCores?|CPU|Cores?)\b`)
	ramRe                 = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(GB|MB)\s*(?:RAM|Memory|DDR\d?)`)
	storageRe             = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*(?:(?:PURE|RAID-?\d*|protected|Enterprise|Gen\d)\s+){0,3}?(?:SSD|NVMe|HDD|Disk|Storage)\b`)
	trafficRe1            = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(TB|GB)\s*(?:[A-Za-z]+\s+){0,2}?(?:Traffic|Bandwidth|Transfer)`)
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
	// IncompleteReason / IncompleteReasons explain why Full is false
	// (entry_not_root, sitemap_disabled, max_pages_truncated,
	// max_products_truncated, subpage_fetch_failed, response_truncated,
	// ...). Empty when Full is true.
	IncompleteReason  string   `json:"incomplete_reason,omitempty"`
	IncompleteReasons []string `json:"incomplete_reasons,omitempty"`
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

// crawlCompleteness accumulates the reasons a crawl is not provably
// complete. Full may only be true with zero reasons: only then may an
// apply mark absent products delisted.
type crawlCompleteness struct {
	reasons []string
	seen    map[string]bool
}

func (c *crawlCompleteness) add(reason string) {
	if reason == "" {
		return
	}
	if c.seen == nil {
		c.seen = map[string]bool{}
	}
	if c.seen[reason] {
		return
	}
	c.seen[reason] = true
	c.reasons = append(c.reasons, reason)
}

func (c *crawlCompleteness) full() bool { return len(c.reasons) == 0 }
func (c *crawlCompleteness) reason() string {
	return strings.Join(c.reasons, "; ")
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

var (
	pricePlainRe        = regexp.MustCompile(`^(\d{1,3}(,\d{3})+|\d+)(\.\d{1,2})?$`)
	priceDotThousandsRe = regexp.MustCompile(`^\d{1,3}(\.\d{3})+$`)
)

// parsePriceValue validates one captured price token. It rejects $0
// (and $0.00), malformed thousands grouping ("$1,29" is not 129), and
// over-precise decimals. A dot-grouped thousands token ("$1.299") is
// read as 1299, never truncated to 1.29. Returns nil when invalid.
func parsePriceValue(tok string) *float64 {
	tok = strings.TrimSpace(tok)
	var cleaned string
	switch {
	case priceDotThousandsRe.MatchString(tok):
		cleaned = strings.ReplaceAll(tok, ".", "")
	case pricePlainRe.MatchString(tok):
		cleaned = strings.ReplaceAll(tok, ",", "")
	default:
		return nil
	}
	f, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || f <= 0 {
		return nil
	}
	return &f
}

// parsePriceNum is parseNum for prices: invalid or zero prices are nil.
func parsePriceNum(m []string) *float64 {
	if m == nil || len(m) < 2 {
		return nil
	}
	return parsePriceValue(m[1])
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

var buyHrefRe = regexp.MustCompile(`(?i)(^|[^a-z])(cart|checkout|order|buy|deploy|configure)([^a-z0-9]|$)|a=add`)

var buyLabelRe = regexp.MustCompile(`(?i)^(buy|order|deploy|checkout|purchase|add to cart|buy now|order now|deploy now|立即购买|立即订购|购买|订购|下单)\b`)

// blockBuySignal reports whether a product block carries an explicit
// purchase affordance: a buy/order link or an enabled buy/order
// button. An arbitrary last link in the block (the fallback buyURL)
// is not a stock signal.
func blockBuySignal(s *goquery.Selection) bool {
	found := false
	s.Find("a[href], button, input[type=submit], input[type=button]").EachWithBreak(func(_ int, el *goquery.Selection) bool {
		if _, disabled := el.Attr("disabled"); disabled {
			return true
		}
		if cls, _ := el.Attr("class"); strings.Contains(strings.ToLower(cls), "disabled") {
			return true
		}
		label := strings.TrimSpace(el.Text())
		if v, ok := el.Attr("value"); ok {
			label += " " + v
		}
		if buySignalRe.MatchString(label) || buyLabelRe.MatchString(label) {
			found = true
			return false
		}
		if href, ok := el.Attr("href"); ok && href != "" && !strings.HasPrefix(href, "#") && buyHrefRe.MatchString(href) {
			found = true
			return false
		}
		return true
	})
	return found
}

func parseBlock(s *goquery.Selection, base string) *ScrapedProduct {
	return parseBlockWithOpts(s, base, nil)
}

// parseBlockWithOpts is parseBlock with rule-level options: sub-selectors
// for name/price/spec/buy (their text is prepended so it wins first-match),
// label-first price parsing, and icon-spec hints gated on the icon_specs
// rule. opts == nil keeps today's behaviour (hints on, label prices last).
func parseBlockWithOpts(s *goquery.Selection, base string, opts *ruleParseOpts) *ScrapedProduct {
	text := wsRe.ReplaceAllString(strings.TrimSpace(s.Text()), " ")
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
		if h := s.Find("h1,h2,h3,h4,.plan-name,.plan-title,.package-name,.product-name,.plan-card-name,.title,.name").First(); h.Length() > 0 {
			// Titles may contain newlines/tabs ("Single Server\n\tColocation").
			name = wsRe.ReplaceAllString(strings.TrimSpace(h.Text()), " ")
		}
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
	buySignal := blockBuySignal(s)
	if opts != nil && opts.buySel != "" {
		if a := s.Find(opts.buySel).First(); a.Length() > 0 {
			if href, ok := a.Attr("href"); ok {
				buyURL = absURL(base, href)
				// An explicit buy selector matched a real link: that
				// is a purchase affordance for this block.
				if buyURL != nil {
					buySignal = true
				}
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
	return parseProductTextFull(text, name, buyURL, hints, labelFirst, buySignal)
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
	return parseProductTextWithOpts(text, name, buyURL, hints, false)
}

// parseProductTextWithOpts is parseProductText with label-first price
// parsing: when the label_prices rule applies (the page writes prices as
// labels, "Monthly: $2.50", with no /mo suffix), label prices are tried
// before suffixed ones; otherwise the original order stands.
func parseProductTextWithOpts(text, name string, buyURL *string, hints *iconHints, labelFirst bool) *ScrapedProduct {
	// A caller-supplied buyURL is, by contract, a purchase link the
	// caller identified as such, so it counts as an in-stock signal;
	// so does buy/order call-to-action text in the segment. (Block
	// parsing passes its DOM-derived signal instead, so a disabled
	// button's label in the block text does not count.)
	return parseProductTextFull(text, name, buyURL, hints, labelFirst,
		(buyURL != nil && *buyURL != "") || buySignalRe.MatchString(text))
}

func parseProductTextFull(text, name string, buyURL *string, hints *iconHints, labelFirst, buySignal bool) *ScrapedProduct {
	type pricePattern struct {
		re        *regexp.Regexp
		isMonth   bool
		quarterly bool
	}
	labelPatterns := []pricePattern{
		{priceMonthlyLabelRe, true, false},
		{priceYearlyLabelRe, false, false},
		{priceQuarterlyLabelRe, true, true},
	}
	suffixPatterns := []pricePattern{
		{priceMoRe1, true, false},
		{priceMoRe2, true, false},
		{priceYrRe, false, false},
	}
	patterns := append(append([]pricePattern{}, suffixPatterns...), labelPatterns...)
	if labelFirst {
		patterns = append(append([]pricePattern{}, labelPatterns...), suffixPatterns...)
	}
	var priceM []string
	isMonth := false
	isQuarterly := false
	// First valid (non-zero, well-formed) price wins; a "$0/mo" promo
	// or a malformed token never becomes the plan price when a real
	// price follows it.
outer:
	for _, pat := range patterns {
		for _, m := range pat.re.FindAllStringSubmatch(text, -1) {
			if parsePriceNum(m) != nil {
				priceM, isMonth, isQuarterly = m, pat.isMonth, pat.quarterly
				break outer
			}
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
		priceMonth = parsePriceNum(priceM)
		if isQuarterly && priceMonth != nil {
			q := *priceMonth / 3
			priceMonth = &q
		}
		for _, y := range priceYr2Re.FindAllStringSubmatch(text, -1) {
			if priceYear = parsePriceNum(y); priceYear != nil {
				break
			}
		}
		if priceYear == nil {
			for _, y := range priceYearlyLabelRe.FindAllStringSubmatch(text, -1) {
				if priceYear = parsePriceNum(y); priceYear != nil {
					break
				}
			}
		}
	} else {
		priceYear = parsePriceNum(priceM)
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
	stock := stockFromSignals(text, buySignal)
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

// ---- SSRF-safe fetching ----
//
// Every scrape fetch (entry, sub-pages, sitemap, archive, stock probe)
// goes through fetchHTML, so this is the single egress gate:
//   - scheme must be http/https, host present, no userinfo;
//   - DNS is resolved in the dialer and every resolved address must be
//     a public unicast IP (private / loopback / link-local /
//     unspecified / multicast / reserved are rejected), then the
//     connection is dialed to a validated IP — a rebinding second
//     resolution never happens, and TLS still verifies against the
//     original hostname (the transport derives SNI from the URL);
//   - redirects are capped and every hop is re-validated (and its
//     dial goes through the same validating dialer);
//   - no proxy is used, so environment proxy settings cannot bypass
//     the dialer validation.
//
// allowPrivateFetchForTest is the ONLY relaxation: tests that serve
// fixtures from httptest (127.0.0.1) set it. It defaults to false and
// production code never sets it.
var allowPrivateFetchForTest = false

// fetchResolver resolves hostnames for the validating dialer. A
// variable so tests can simulate rebinding / private answers.
var fetchResolver = net.DefaultResolver

const maxFetchRedirects = 10
const maxFetchBody = 10 << 20

var blockedFetchPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, cidr := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
		"169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/29", "192.0.2.0/24",
		"192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"::/128", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48",
		"100::/64", "2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8",
	} {
		out = append(out, netip.MustParsePrefix(cidr))
	}
	return out
}()

func isBlockedFetchIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsLoopback() ||
		ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	for _, pre := range blockedFetchPrefixes {
		if pre.Contains(ip) {
			return true
		}
	}
	return false
}

// validateFetchURL checks scheme/host shape. Address-level checks
// happen in the dialer, against the exact IPs being dialed.
func validateFetchURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid fetch URL %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("fetch URL scheme %q not allowed: %s", u.Scheme, raw)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("fetch URL has no host: %s", raw)
	}
	if u.User != nil {
		return nil, fmt.Errorf("fetch URL with userinfo not allowed: %s", raw)
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("fetch URL port invalid: %s", raw)
		}
	}
	// A literal IP host can be rejected up front (clearer error); the
	// dialer re-checks regardless.
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !allowPrivateFetchForTest && isBlockedFetchIP(ip) {
		return nil, fmt.Errorf("fetch URL host %s is a non-public IP", u.Hostname())
	}
	return u, nil
}

// safeFetchDialContext resolves the host, rejects the dial if ANY
// resolved address is non-public (mixed answers are a rebinding
// smell), and dials a validated IP directly.
func safeFetchDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	if allowPrivateFetchForTest {
		return dialer.DialContext(ctx, network, addr)
	}
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{ip}
	} else {
		addrs, err := fetchResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, a := range addrs {
			if ip, ok := netip.AddrFromSlice(a.IP); ok {
				ips = append(ips, ip.Unmap())
			}
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no addresses for %s", host)
	}
	for _, ip := range ips {
		if isBlockedFetchIP(ip) {
			return nil, fmt.Errorf("host %s resolves to non-public IP %s", host, ip)
		}
	}
	var lastErr error
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

type fetchResult struct {
	body      string
	finalURL  string
	truncated bool
}

// fetchHTMLFull is fetchHTML plus truncation reporting: a body larger
// than maxFetchBody is cut and flagged, so callers that care about
// crawl completeness can tell.
func fetchHTMLFull(urlStr string, timeout time.Duration) (fetchResult, error) {
	if _, err := validateFetchURL(urlStr); err != nil {
		return fetchResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return fetchResult{}, err
	}
	req.Header.Set("User-Agent", scraperUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	transport := &http.Transport{
		Proxy:                 nil, // never bypass the validating dialer
		DialContext:           safeFetchDialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxFetchRedirects {
				return fmt.Errorf("too many redirects fetching %s", urlStr)
			}
			// Every hop re-validated; the dial for the new host goes
			// through safeFetchDialContext again.
			if _, err := validateFetchURL(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return fetchResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fetchResult{}, fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, urlStr)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchBody+1))
	if err != nil {
		return fetchResult{}, err
	}
	truncated := len(body) > maxFetchBody
	if truncated {
		body = body[:maxFetchBody]
	}
	finalURL := urlStr
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return fetchResult{body: string(body), finalURL: finalURL, truncated: truncated}, nil
}

func fetchHTML(urlStr string, timeout time.Duration) (string, string, error) {
	// Scheme + private-IP-literal validation always; DNS-level SSRF
	// protection is in the direct dialer (safeFetchDialContext) and
	// validateFetchURL for direct fetches. When exits are enabled the
	// proxy resolves remotely, so a local DNS verdict must not block.
	if u, err := url.Parse(urlStr); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", fmt.Errorf("invalid fetch URL %q", urlStr)
	} else if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !allowPrivateFetchForTest && isBlockedFetchIP(ip) {
		return "", "", fmt.Errorf("fetch URL host %s is a non-public IP", u.Hostname())
	}
	return fetchHTMLViaEgress(urlStr, timeout)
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
	if i := strings.LastIndex(slug, "/"); i >= 0 {
		slug = slug[i+1:]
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
	// Empty segments ("kvm--vps", "-vps", "vps-", "--") are dropped;
	// indexing p[:1] on one used to panic.
	parts := []string{}
	for _, p := range strings.Split(slug, "-") {
		if p == "" {
			continue
		}
		switch strings.ToLower(p) {
		case "vps", "kvm", "gpu", "seo", "ai", "amd", "ddos", "gbps":
			parts = append(parts, strings.ToUpper(p))
		default:
			r := []rune(p)
			parts = append(parts, strings.ToUpper(string(r[0]))+string(r[1:]))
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
		if p == "" {
			continue
		}
		r := []rune(p)
		parts[i] = strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return strings.Join(parts, " ")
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
	html, _ := doc.Html()
	return runScrapeRules(doc, html, base, category, rules, seen)
}

// buyLinkRe scores an anchor as a purchase link ("Buy Now", "Order",
// "Deploy") when choosing a plan's buy URL.
var buyLinkRe = regexp.MustCompile(`(?i)buy|order|deploy|checkout|purchase|get started|立即购买|购买|订购|sipariş ver|jetzt bestellen|commander|заказать|comprar|ordina|bestellen|注文する|주문하기|اطلب الآن|ऑर्डर करें|zamów teraz|objednat|beställ|bestill|bestil|tilaa|παραγγελία|rendelés|comandă|замовити|đặt hàng|สั่งซื้อ|pesan sekarang|bilhin|הזמן עכשיו`)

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
			if tag := goquery.NodeName(el); tag == "script" || tag == "style" || tag == "noscript" {
				continue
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
		p := parseProductTextWithOpts(text, name, buyURL, nil, labelFirst)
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
	return scrapeProviderWithConfig(rawURL, nil, defaultSeedRules())
}

// scrapeProviderWithConfig is scrapeProvider with a provider crawl config
// (nil = defaults) and an explicit rule list. Rules come from the rule
// library (shared + provider-specific, with the provider's overrides
// applied); when rules is nil the in-memory seed library is used.
func scrapeProviderWithConfig(rawURL string, pc *scrapeConfig, rules []scrapeRule) (*scrapeResult, error) {
	if rules == nil {
		rules = defaultSeedRules()
	}
	agg := newRuleResultsAgg()
	var pageChecks []scrapePageCheck
	var review []scrapeReviewItem
	comp := &crawlCompleteness{}
	entryRes, err := fetchHTMLFull(rawURL, 20*time.Second)
	html, base := entryRes.body, entryRes.finalURL
	if err != nil {
		// Cloudflare-blocked storefront (HTTP 403 even with a desktop
		// Chrome UA — TLS fingerprint, not the UA): fall back to the
		// newest web.archive.org snapshots of the same pages, when the
		// archive_fallback rule is enabled. The fallback is generic —
		// any provider whose live site blocks automated fetching gets
		// archive data instead of a bare 403.
		if strings.Contains(err.Error(), "HTTP 403") && archiveFallbackEnabled(rules) {
			if arch, aerr := scrapeProviderArchiveWithConfig(rawURL, rules); aerr == nil && len(arch.Products) > 0 {
				return arch, nil
			}
			return nil, fmt.Errorf("对方网站拦截了自动抓取（Cloudflare，HTTP 403），归档快照也无可用数据：%s。请手动录入商品，或稍后再试。", rawURL)
		}
		return nil, err
	}
	if entryRes.truncated {
		comp.add("response_truncated: " + base)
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
	isRoot := entryURL != nil && strings.Trim(entryURL.Path, "/") == ""
	if !isRoot {
		// A crawl that did not start at the homepage cannot prove the
		// other product lines are gone.
		comp.add("entry_not_root")
	}
	if !pc.useSitemap() {
		comp.add("sitemap_disabled")
	}
	if !pc.followLinks() {
		comp.add("follow_links_disabled")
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
	// /vps-hosting/, a landing-page copy of /vps/).
	discovered := []string{}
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
	if isRoot && pc.useSitemap() {
		sitemapURLs, sitemapReason := fetchSitemapURLs(base)
		if sitemapReason != "" {
			comp.add(sitemapReason)
		}
		for _, u := range sitemapURLs {
			addLink(u)
		}
	}
	if pc.followLinks() {
		for _, link := range extractProductLinks(doc, base) {
			addLink(link)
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
		if tried >= maxPages {
			comp.add("max_pages_truncated")
			break
		}
		if len(products) >= maxProducts {
			comp.add("max_products_truncated")
			break
		}
		tried++
		subRes, err := fetchHTMLFull(link, 20*time.Second)
		if err != nil {
			comp.add("subpage_fetch_failed: " + link)
			continue
		}
		subHTML, subBase := subRes.body, subRes.finalURL
		if subRes.truncated {
			comp.add("response_truncated: " + subBase)
		}
		subDoc, err := goquery.NewDocumentFromReader(strings.NewReader(subHTML))
		if err != nil {
			comp.add("subpage_parse_failed: " + link)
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
	if len(products) > maxProducts {
		products = products[:maxProducts]
		comp.add("max_products_truncated")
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
	if !archiveHistoryEnabled(rules) {
		archiveStatus = "archive: off (rule disabled)"
	} else {
		deadline := time.Now().Add(90 * time.Second)
		type archOut struct {
			products  []ScrapedProduct
			status    string
			truncated bool
		}
		archCh := make(chan archOut, len(crawledCats))
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for _, cc := range crawledCats {
			if time.Now().After(deadline) {
				comp.add("archive_deadline_exceeded")
				break
			}
			if len(products) >= maxProducts {
				comp.add("max_products_truncated")
				break
			}
			wg.Add(1)
			go func(cc struct{ url, cat string }) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				prods, status, truncated := fetchArchiveSnapshots(cc.url, cc.cat, deadline, rules)
				archCh <- archOut{products: prods, status: status, truncated: truncated}
			}(cc)
		}
		wg.Wait()
		close(archCh)
		okPages, nonePages, errPages := 0, 0, 0
		for o := range archCh {
			if o.truncated {
				comp.add("response_truncated: archive snapshot")
			}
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
					comp.add("max_products_truncated")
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
		Provider:          scrapedProvider{Name: name, Website: base, LogoURL: logo, Description: description},
		Products:          products,
		FetchedAt:         time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		Note:              note,
		Full:              comp.full(),
		IncompleteReason:  comp.reason(),
		IncompleteReasons: comp.reasons,
		RuleResults:       agg.list(),
		ConfigApplied:     pc != nil,
		PageChecks:        pageChecks,
		Review:            review,
		ArchiveStatus:     archiveStatus,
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
func parseSitemapXML(body string) (urls, sitemaps []string, ok bool) {
	var sm sitemapXML
	if err := xml.Unmarshal([]byte(body), &sm); err != nil {
		return nil, nil, false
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
	return urls, sitemaps, true
}

// fetchSitemapURLs returns the provider's product-line URLs from
// sitemap.xml, plus an incompleteness reason when discovery could not
// be completed (fetch/parse failure, truncation, nested-sitemap cap).
// Nested sitemap URLs and page URLs must be same-host as the entry:
// a sitemap must not steer the crawl to another origin.
func fetchSitemapURLs(base string) ([]string, string) {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" {
		return nil, "sitemap_fetch_failed"
	}
	smURL := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/sitemap.xml"}).String()
	out := []string{}
	seen := map[string]bool{}
	reason := ""
	nestedFetched := 0
	const maxNestedSitemaps = 20
	var walk func(sitemapURL string, depth int)
	walk = func(sitemapURL string, depth int) {
		if depth > 1 {
			if reason == "" {
				reason = "sitemap_nested_too_deep"
			}
			return
		}
		res, err := fetchHTMLFull(sitemapURL, 15*time.Second)
		if err != nil {
			if reason == "" {
				reason = "sitemap_fetch_failed"
			}
			return
		}
		if res.truncated && reason == "" {
			reason = "response_truncated: " + sitemapURL
		}
		urls, nested, ok := parseSitemapXML(res.body)
		if !ok {
			if reason == "" {
				reason = "sitemap_parse_failed"
			}
			return
		}
		for _, nestedURL := range nested {
			if seen[nestedURL] {
				continue
			}
			seen[nestedURL] = true
			nu, err := url.Parse(nestedURL)
			if err != nil || nu.Hostname() != u.Hostname() ||
				(nu.Scheme != "http" && nu.Scheme != "https") {
				// Cross-host nested sitemap: never fetched, and the
				// crawl cannot claim it covered that part.
				if reason == "" {
					reason = "sitemap_cross_host_skipped"
				}
				continue
			}
			if nestedFetched >= maxNestedSitemaps {
				if reason == "" {
					reason = "sitemap_nested_truncated"
				}
				continue
			}
			nestedFetched++
			walk(nestedURL, depth+1)
		}
		for _, loc := range urls {
			if loc == "" || seen[loc] {
				continue
			}
			seen[loc] = true
			lu, err := url.Parse(loc)
			if err != nil || lu.Hostname() != u.Hostname() ||
				(lu.Scheme != "http" && lu.Scheme != "https") {
				if reason == "" {
					reason = "sitemap_cross_host_skipped"
				}
				continue
			}
			if isProductSitemapPath(lu.Path) {
				out = append(out, loc)
			}
		}
	}
	walk(smURL, 0)
	sort.Strings(out)
	return out, reason
}

// ---- archive fallback (Cloudflare-blocked storefronts) ----

// validateArchiveURL restricts archive fetches to archive hosts:
// the configured archive bases (web.archive.org / archive.org in
// production, a test server in tests). A snapshot URL handed back by
// the availability API must not steer the fetch to an arbitrary host.
func validateArchiveURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("invalid archive URL %q", raw)
	}
	allowed := map[string]bool{}
	for _, base := range []string{archiveBase, archiveAvailabilityBase} {
		if bu, err := url.Parse(base); err == nil && bu.Hostname() != "" {
			allowed[strings.ToLower(bu.Hostname())] = true
		}
	}
	if archiveBase == "https://web.archive.org" {
		allowed["web.archive.org"] = true
	}
	if archiveAvailabilityBase == "https://archive.org" {
		allowed["archive.org"] = true
		allowed["web.archive.org"] = true
	}
	if !allowed[strings.ToLower(u.Hostname())] {
		return fmt.Errorf("archive URL host %q not allowed", u.Hostname())
	}
	return nil
}

// fetchArchiveLatest returns the newest web.archive.org snapshot of a
// page (raw "id_" HTML) plus its capture date ("2006-01-02"). Any
// failure (no captures, timeout, non-200) is an error; the caller
// decides whether to fall back further. web.archive.org throttles
// bursts and fails transiently, so both requests retry (availability
// twice, snapshot three times with 2s/5s backoff) before giving up.
func fetchArchiveLatest(pageURL string, deadline time.Time) (string, string, bool, error) {
	if time.Now().After(deadline) {
		return "", "", false, fmt.Errorf("archive deadline exceeded")
	}
	if _, err := validateFetchURL(pageURL); err != nil {
		return "", "", false, err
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
		return "", "", false, err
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
		return "", "", false, err
	}
	c := av.ArchivedSnapshots.Closest
	if !c.Available || c.URL == "" || len(c.Timestamp) < 8 {
		return "", "", false, fmt.Errorf("no archive snapshot for %s", pageURL)
	}
	// Raw snapshot HTML ("id_" variant): no Wayback toolbar rewrite.
	snapURL := c.URL
	if i := strings.Index(snapURL, "/web/"); i >= 0 {
		rest := snapURL[i+len("/web/"):]
		if j := strings.Index(rest, "/"); j > 0 {
			snapURL = snapURL[:i] + "/web/" + rest[:j] + "id_" + rest[j:]
		}
	}
	if err := validateArchiveURL(snapURL); err != nil {
		return "", "", false, err
	}
	html := ""
	truncated := false
	for attempt := 0; attempt < 3; attempt++ {
		var res fetchResult
		res, err = fetchHTMLFull(snapURL, 20*time.Second)
		if err == nil {
			html, truncated = res.body, res.truncated
			break
		}
		if attempt < 2 {
			time.Sleep(time.Duration(2+3*attempt) * time.Second)
		}
	}
	if err != nil {
		return "", "", false, err
	}
	date := c.Timestamp[:4] + "-" + c.Timestamp[4:6] + "-" + c.Timestamp[6:8]
	return html, date, truncated, nil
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
func scrapeArchiveDocWithRules(doc *goquery.Document, pageURL, category, snapDate string, seen map[string]bool, rules []scrapeRule) ruleRunOutput {
	out := scrapePageProductsWithRules(doc, pageURL, seen, category, rules)
	applyPageFallbacks(doc, out.Products)
	for i := range out.Products {
		out.Products[i].Source = "archive"
		out.Products[i].SnapshotDate = snapDate
		out.Products[i].Delisted = true
		out.Products[i].Stock = "unknown"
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
	deadline := time.Now().Add(120 * time.Second)
	// Snapshot data can never prove a live plan is gone: an archive
	// crawl is never Full, whatever it covered.
	comp := &crawlCompleteness{}
	comp.add("archive_snapshot")
	entryHTML, snapDate, entryTruncated, err := fetchArchiveLatest(entryURL, deadline)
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
	var logo *string
	if v, ok := doc.Find(`meta[property="og:image"]`).First().Attr("content"); ok && v != "" {
		logo = absURL(entryURL, v)
	}
	description := ""
	if v, ok := doc.Find(`meta[name="description"]`).First().Attr("content"); ok {
		description = strings.TrimSpace(v)
	}
	if entryTruncated {
		comp.add("response_truncated: " + entryURL)
	}
	entryParsed, _ := url.Parse(entryURL)
	if entryParsed == nil || strings.Trim(entryParsed.Path, "/") != "" {
		comp.add("entry_not_root")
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
	for _, link := range extractProductLinks(doc, entryURL) {
		if tried >= maxArchivePages {
			comp.add("max_pages_truncated")
			break
		}
		if len(products) >= maxProducts {
			comp.add("max_products_truncated")
			break
		}
		if time.Now().After(deadline) {
			comp.add("archive_deadline_exceeded")
			break
		}
		tried++
		subHTML, subDate, subTruncated, err := fetchArchiveLatest(link, deadline)
		if err != nil {
			comp.add("subpage_fetch_failed: " + link)
			continue
		}
		if subTruncated {
			comp.add("response_truncated: " + link)
		}
		subDoc, err := goquery.NewDocumentFromReader(strings.NewReader(subHTML))
		if err != nil {
			comp.add("subpage_parse_failed: " + link)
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
	// Same landing-page rule as the live crawl: a snapshot twin of a
	// plan that is also sold from a store-backed snapshot adds nothing.
	// Gated on the twin_dedup rule.
	if twinDedupEnabled(rules) {
		products, _ = dropLandingPageCopies(products)
	}
	note := fmt.Sprintf("官网直连被 Cloudflare 拦截（HTTP 403），以下为 web.archive.org 快照数据（首页快照 %s），价格为快照时价格、库存未知，入库前请核对。", snapDate)
	return &scrapeResult{
		Provider:          scrapedProvider{Name: name, Website: entryURL, LogoURL: logo, Description: description},
		Products:          products,
		FetchedAt:         time.Now().UTC().Format("2006-01-02T15:04:05.000Z"),
		Note:              note,
		Full:              false,
		IncompleteReason:  comp.reason(),
		IncompleteReasons: comp.reasons,
		RuleResults:       agg.list(),
		PageChecks:        pageChecks,
		Review:            review,
		ArchiveStatus:     fmt.Sprintf("archive: %d snapshot products", len(products)),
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
func fetchArchiveSnapshots(pageURL, category string, deadline time.Time, rules []scrapeRule) ([]ScrapedProduct, string, bool) {
	seen := map[string]bool{}
	if time.Now().After(deadline) {
		return nil, "error", false
	}
	u, err := url.Parse(pageURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, "error", false
	}
	hostPath := u.Hostname() + u.Path
	cdx := fmt.Sprintf("%s/cdx/search/cdx?url=%s&output=json&fl=timestamp,original,statuscode&filter=statuscode:200&collapse=digest&from=2020&to=2025&limit=2",
		strings.TrimRight(archiveBase, "/"), url.QueryEscape(hostPath))
	if err := validateArchiveURL(cdx); err != nil {
		return nil, "error", false
	}
	cdxRes, err := fetchHTMLFull(cdx, 15*time.Second)
	if err != nil {
		return nil, "error", false
	}
	truncated := cdxRes.truncated
	var rows [][]string
	if err := json.Unmarshal([]byte(cdxRes.body), &rows); err != nil || len(rows) < 2 {
		return nil, "none", truncated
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
		// CDX rows are remote data: the timestamp must be digits and
		// the original a plain http/https URL before either is spliced
		// into a snapshot URL, and the result must stay on an archive
		// host.
		if !regexp.MustCompile(`^\d{8,14}$`).MatchString(r[0]) {
			continue
		}
		orig, err := url.Parse(r[1])
		if err != nil || (orig.Scheme != "http" && orig.Scheme != "https") ||
			orig.Hostname() == "" || strings.ContainsAny(r[1], " \t\r\n") {
			continue
		}
		snap := fmt.Sprintf("%s/web/%sid_/%s", strings.TrimRight(archiveBase, "/"), r[0], r[1])
		if err := validateArchiveURL(snap); err != nil {
			continue
		}
		snapRes, err := fetchHTMLFull(snap, 15*time.Second)
		if err != nil {
			// web.archive.org throttles bursts (parallel category
			// fetches); one retry after a short pause usually lands.
			time.Sleep(2 * time.Second)
			snapRes, err = fetchHTMLFull(snap, 15*time.Second)
			if err != nil {
				continue
			}
		}
		truncated = truncated || snapRes.truncated
		fetchedAny = true
		snapDoc, err := goquery.NewDocumentFromReader(strings.NewReader(snapRes.body))
		if err != nil {
			continue
		}
		// Parse against the live page URL so source/buy links stay usable.
		snapDate := r[0][:4] + "-" + r[0][4:6] + "-" + r[0][6:8]
		prods := scrapePageProductsWithRules(snapDoc, pageURL, seen, category, rules)
		for _, p := range prods.Products {
			p.Delisted = true
			p.Source = "archive"
			p.SnapshotDate = snapDate
			// A snapshot cannot prove current stock, whatever the
			// archived block claimed.
			p.Stock = "unknown"
			out = append(out, p)
		}
	}
	if len(out) > 0 {
		return out, "ok", truncated
	}
	if fetchedAny {
		return nil, "none", truncated
	}
	return nil, "error", truncated
}

func ptrFloat(f *float64) string {
	if f == nil {
		return ""
	}
	return strconv.FormatFloat(*f, 'f', -1, 64)
}

// probeStock determines one product's stock. The buy URL is probed
// first: it is product-specific, so its page-level signals belong to
// this product. The source (listing) page is only used when the
// product's own block can be located there via its buy link — an
// out-of-stock marker elsewhere on a listing page says nothing about
// this product. Fetch failure or no signal returns "unknown", never
// a guessed "in".
func probeStock(sourceURL, buyURL string) string {
	if buyURL != "" {
		if html, _, err := fetchHTML(buyURL, 15*time.Second); err == nil {
			if stock := stockFromPageHTML(html); stock != "unknown" {
				return stock
			}
		}
	}
	if sourceURL != "" && sourceURL != buyURL {
		if html, finalURL, err := fetchHTML(sourceURL, 15*time.Second); err == nil {
			if stock := stockFromListingHTML(html, finalURL, buyURL); stock != "unknown" {
				return stock
			}
		}
	}
	return "unknown"
}

// visiblePageText strips script/style/noscript so stock words in
// code or templates do not count as page signals.
func visibleDocText(doc *goquery.Document) string {
	doc.Find("script, style, noscript, template").Remove()
	return wsRe.ReplaceAllString(strings.TrimSpace(doc.Find("body").Text()), " ")
}

// stockFromPageHTML evaluates a product-specific (buy) page.
func stockFromPageHTML(html string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "unknown"
	}
	text := visibleDocText(doc)
	return stockFromSignals(text, blockBuySignal(doc.Find("body")))
}

func normalizeProbeURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Fragment = ""
	u.RawFragment = ""
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimSuffix(u.Path, "/")
	return u.String()
}

// stockFromListingHTML locates the product block on a listing page by
// its buy link and evaluates only that block. Without a buy link to
// anchor on, page-level markers cannot be attributed: unknown.
func stockFromListingHTML(html, pageURL, buyURL string) string {
	if buyURL == "" {
		return "unknown"
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return "unknown"
	}
	doc.Find("script, style, noscript, template").Remove()
	want := normalizeProbeURL(buyURL)
	var anchor *goquery.Selection
	doc.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		href, _ := a.Attr("href")
		abs := absURL(pageURL, href)
		if abs != nil && normalizeProbeURL(*abs) == want {
			anchor = a
			return false
		}
		return true
	})
	if anchor == nil {
		return "unknown"
	}
	// Smallest ancestor that looks like a product block (has a price
	// or spec text, bounded size); fall back to the anchor's parent.
	block := anchor.Parent()
	for anc := anchor.Parent(); anc.Length() > 0; anc = anc.Parent() {
		if goquery.NodeName(anc) == "body" || goquery.NodeName(anc) == "html" {
			break
		}
		text := wsRe.ReplaceAllString(strings.TrimSpace(anc.Text()), " ")
		if len(text) > 4000 {
			break
		}
		if len(text) >= 20 && strings.ContainsAny(text, "$€¥") {
			block = anc
			break
		}
		block = anc
	}
	text := wsRe.ReplaceAllString(strings.TrimSpace(block.Text()), " ")
	return stockFromSignals(text, blockBuySignal(block))
}
