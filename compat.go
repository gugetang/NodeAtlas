package main

// compat.go restores helpers that newer feature files (backend_plus*,
// restock, browser, egress, logo, ingest, scrape_adapter,
// scrape_json_rules) call but that were lost when the security/scrape
// fix batch (based on older code) overwrote the files defining them.

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// ---- rule kinds for structured-data rules ----
const (
	ruleKindJSONLD       = "json_ld"
	ruleKindNextData     = "next_data"
	ruleKindEmbeddedJSON = "embedded_json"
)

// soldOutControlRe matches sold-out wording on a disabled buy control.
var soldOutControlRe = regexp.MustCompile(`(?i)(out of stock|sold out|currently unavailable|缺货|售罄|无货|库存不足)\s*(button|btn)?`)

// ---- project timezone ----
func projectTimezone() string {
	if v := strings.TrimSpace(os.Getenv("PROJECT_TIMEZONE")); v != "" {
		return v
	}
	if db != nil {
		if v, ok := getSettingString("project_timezone"); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return "Asia/Shanghai"
}

func projectNow() time.Time {
	loc, err := time.LoadLocation(projectTimezone())
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	return time.Now().In(loc)
}

// ---- product config lines for notifications ----
func productConfigLines(p *productJSON) string {
	if p == nil {
		return ""
	}
	var lines []string
	if p.CPU != nil {
		lines = append(lines, fmt.Sprintf("CPU：%d 核", *p.CPU))
	}
	if p.RAMMB != nil {
		lines = append(lines, fmt.Sprintf("内存：%s", formatRAM(*p.RAMMB)))
	}
	if p.StorageGB != nil {
		lines = append(lines, fmt.Sprintf("硬盘：%s GB", trimFloat(*p.StorageGB)))
	}
	if p.TrafficUnlimited {
		lines = append(lines, "流量：不限")
	} else if p.TrafficGB != nil {
		lines = append(lines, fmt.Sprintf("流量：%s GB", trimFloat(*p.TrafficGB)))
	}
	if len(p.Locations) > 0 {
		lines = append(lines, "机房："+strings.Join(p.Locations, "、"))
	}
	if p.PriceMonth != nil {
		lines = append(lines, fmt.Sprintf("价格：$%s/月", trimFloat(*p.PriceMonth)))
	}
	if p.PriceYear != nil {
		lines = append(lines, fmt.Sprintf("价格：$%s/年", trimFloat(*p.PriceYear)))
	}
	return strings.Join(lines, "\n")
}

func formatRAM(mb int64) string {
	if mb >= 1024 {
		return trimFloat(float64(mb)/1024) + " GB"
	}
	return strconv.FormatInt(mb, 10) + " MB"
}

func trimFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// notifySubscriberLoc notifies with newly available locations noted;
// falls back to the standard restock notification.
func notifySubscriberLoc(user *userRow, product *productJSON, newLocs []string) []notifyOutcome {
	if product != nil && len(newLocs) > 0 {
		p2 := *product
		p2.Locations = newLocs
		return notifySubscriber(user, &p2)
	}
	return notifySubscriber(user, product)
}

// ---- fetch helpers ----

// sharedSafeTransport is reused by every direct fetch (archive, logo,
// cookie-direct, health-direct) instead of building a Transport per
// request and leaking idle connections/FDs. The dialer resolves and
// validates every IP it dials (SSRF / DNS-rebinding safe).
var sharedSafeTransport = &http.Transport{
	Proxy:                 nil,
	DialContext:           safeFetchDialContext,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          16,
	MaxIdleConnsPerHost:   4,
	IdleConnTimeout:       60 * time.Second,
	TLSHandshakeTimeout:   15 * time.Second,
	ResponseHeaderTimeout: 30 * time.Second,
}

func safeHTTPClient() *http.Client {
	return &http.Client{Transport: sharedSafeTransport}
}

// resolvePublicHost resolves host and rejects if ANY answer is a
// non-public IP (mixed answers are a rebinding smell). Returns the
// validated IPs so callers (Chromium) can pin the resolution.
func resolvePublicHost(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		if !allowPrivateFetchForTest && isBlockedFetchIP(ip) {
			return nil, fmt.Errorf("host %s is a non-public IP", host)
		}
		return []netip.Addr{ip.Unmap()}, nil
	}
	if allowPrivateFetchForTest {
		return nil, nil
	}
	addrs, err := fetchResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	var ips []netip.Addr
	for _, a := range addrs {
		if ip, ok := netip.AddrFromSlice(a.IP); ok {
			ip = ip.Unmap()
			if isBlockedFetchIP(ip) {
				return nil, fmt.Errorf("host %s resolves to non-public IP %s", host, ip)
			}
			ips = append(ips, ip)
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no addresses for %s", host)
	}
	return ips, nil
}

// validatePublicFetchURL = validateFetchURL + DNS-level private-IP
// check. For direct fetches only: through an exit proxy the remote
// side resolves, so a local DNS verdict must not block (literal
// private IPs are still rejected by validateFetchURL everywhere).
func validatePublicFetchURL(ctx context.Context, raw string) (*url.URL, []netip.Addr, error) {
	u, err := validateFetchURL(raw)
	if err != nil {
		return nil, nil, err
	}
	ips, err := resolvePublicHost(ctx, u.Hostname())
	if err != nil {
		return nil, nil, err
	}
	return u, ips, nil
}

// isSSRFError reports validation failures that must never rotate to
// another exit: a redirect to a private address blocked direct must
// not be retried through a proxy (which would dial it from there).
func isSSRFError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, frag := range []string{"non-public IP", "not allowed", "with userinfo", "has no host", "port invalid"} {
		if strings.Contains(msg, frag) {
			return true
		}
	}
	return false
}

// fetchHTMLWithClient fetches with the given client (egress/cookie
// clients carry their own transport), SSRF-validating the URL and
// every redirect hop like fetchHTMLFull. A nil/Default client is
// replaced with the shared safe-dialer client — never DefaultClient,
// whose dialer happily connects to private IPs.
func fetchHTMLWithClient(client *http.Client, urlStr string, timeout time.Duration) (string, string, error) {
	if _, err := validateFetchURL(urlStr); err != nil {
		return "", "", err
	}
	if client == nil || client == http.DefaultClient {
		client = safeHTTPClient()
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := *client
	prevRedirect := c.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxFetchRedirects {
			return fmt.Errorf("too many redirects fetching %s", urlStr)
		}
		if _, err := validateFetchURL(req.URL.String()); err != nil {
			return err
		}
		if prevRedirect != nil {
			return prevRedirect(req, via)
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", scraperUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := c.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("HTTP %d fetching %s", resp.StatusCode, urlStr)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchBody))
	if err != nil {
		return "", "", err
	}
	finalURL := urlStr
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}
	return string(body), finalURL, nil
}

// fetchHTMLNoBrowser is fetchHTML via egress without ever creating a
// browser session (cosmetic fetches like provider logos).
func fetchHTMLNoBrowser(urlStr string, timeout time.Duration) (string, string, error) {
	return fetchHTMLViaEgressMode(urlStr, timeout, false)
}

// ---- WHMCS config locations ----
// extractWHMCSConfigLocations reads location options from a WHMCS
// configure-product page (configoption selects / radio groups whose
// label mentions location/datacenter/机房）.
func extractWHMCSConfigLocations(doc *goquery.Document) []string {
	if doc == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = canonicalizeLocation(strings.TrimSpace(s))
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	doc.Find("select[name^='configoption'], select[id^='inputConfigOption']").Each(func(_ int, sel *goquery.Selection) {
		label := ""
		if id, ok := sel.Attr("id"); ok {
			label = doc.Find("label[for='" + id + "']").Text()
		}
		if label == "" {
			label = sel.Parent().Text()
		}
		low := strings.ToLower(label)
		if !strings.Contains(low, "location") && !strings.Contains(low, "datacenter") &&
			!strings.Contains(low, "data center") && !strings.Contains(label, "机房") &&
			!strings.Contains(label, "地区") {
			// Still accept when options themselves are known cities.
			known := 0
			sel.Find("option").Each(func(_ int, o *goquery.Selection) {
				if isKnownCity(canonicalizeLocation(strings.TrimSpace(o.Text()))) {
					known++
				}
			})
			if known == 0 {
				return
			}
		}
		sel.Find("option").Each(func(_ int, o *goquery.Selection) {
			t := strings.TrimSpace(o.Text())
			if t == "" || strings.Contains(strings.ToLower(t), "select") || strings.Contains(t, "选择") {
				return
			}
			add(t)
		})
	})
	return out
}

func isKnownCity(s string) bool {
	for _, c := range knownCities {
		if strings.EqualFold(c, s) {
			return true
		}
	}
	return false
}

// enrichWHMCSConfigLocations fills empty Locations on scraped
// products by probing their WHMCS buy links (bounded).
func enrichWHMCSConfigLocations(products *[]ScrapedProduct) {
	if products == nil {
		return
	}
	n := 0
	for i := range *products {
		p := &(*products)[i]
		if len(p.Locations) > 0 || p.BuyURL == nil || whmcsPID(*p.BuyURL) == "" {
			continue
		}
		if n >= 20 {
			break
		}
		n++
		if _, locs := probeWHMCSStock(*p.BuyURL); len(locs) > 0 {
			p.Locations = locs
		}
	}
}

// ---- location canonicalization ----
var locationAliases = map[string]string{
	"phx": "Phoenix", "nyc": "New York", "lax": "Los Angeles",
	"sjc": "San Jose", "sea": "Seattle", "ord": "Chicago",
	"dfw": "Dallas", "mia": "Miami", "pdx": "Portland",
	"slc": "Salt Lake", "iad": "Ashburn", "atl": "Atlanta",
	"buf": "Buffalo", "hkg": "Hong Kong", "nrt": "Tokyo",
	"sin": "Singapore", "syd": "Sydney", "icn": "Seoul",
	"kix": "Osaka", "tpe": "Taipei", "bom": "Mumbai",
	"lhr": "London", "fra": "Frankfurt", "ams": "Amsterdam",
	"cdg": "Paris", "sof": "Sofia", "yyz": "Toronto",
	"yul": "Montreal", "yvr": "Vancouver", "mel": "Melbourne",
	"akl": "Auckland", "jnb": "Johannesburg", "hel": "Helsinki",
	"arn": "Stockholm", "zrh": "Zurich", "vie": "Vienna",
	"den": "Denver", "phoenix": "Phoenix", "denver": "Denver",
}

func canonicalizeLocation(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return s
	}
	// Strip parenthetical country/notes: "Tokyo (Japan)" -> "Tokyo".
	if i := strings.Index(s, "("); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	// "Phoenix, AZ" / "Denver, CO, USA" -> city part.
	if i := strings.Index(s, ","); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	if v, ok := locationAliases[strings.ToLower(s)]; ok {
		return v
	}
	for _, c := range knownCities {
		if strings.EqualFold(c, s) {
			return c
		}
	}
	return s
}

// ---- provider logo extraction ----
func extractProviderLogo(doc *goquery.Document, base string) *string {
	if doc == nil {
		return nil
	}
	var found *string
	doc.Find("img[src]").EachWithBreak(func(_ int, img *goquery.Selection) bool {
		src, _ := img.Attr("src")
		alt, _ := img.Attr("alt")
		cls, _ := img.Attr("class")
		hay := strings.ToLower(src + " " + alt + " " + cls)
		if strings.Contains(hay, "logo") {
			if abs := absURL(base, src); abs != nil {
				found = abs
				return false
			}
		}
		return true
	})
	if found != nil {
		return found
	}
	if href, ok := doc.Find("link[rel~='icon'], link[rel='shortcut icon']").First().Attr("href"); ok {
		return absURL(base, href)
	}
	return nil
}

// ---- promo links ----
type promoLink struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Sort    int    `json:"sort"`
	Enabled bool   `json:"enabled"`
}

func promoLinks() []promoLink {
	v := getSetting("promo_links", nil)
	items, _ := v.([]any)
	out := []promoLink{}
	for _, it := range items {
		m, _ := it.(map[string]any)
		if m == nil {
			continue
		}
		name, _ := m["name"].(string)
		rawURL, _ := m["url"].(string)
		name = strings.TrimSpace(name)
		rawURL = strings.TrimSpace(rawURL)
		if name == "" {
			continue
		}
		u, err := url.Parse(rawURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			continue
		}
		pl := promoLink{Name: name, URL: rawURL, Enabled: true}
		if s, ok := m["sort"].(float64); ok {
			pl.Sort = int(s)
		}
		if e, ok := m["enabled"].(bool); ok {
			pl.Enabled = e
		}
		out = append(out, pl)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Sort < out[j].Sort })
	return out
}

func publicPromoLinks() []promoLink {
	out := []promoLink{}
	for _, pl := range promoLinks() {
		if pl.Enabled {
			out = append(out, pl)
		}
	}
	return out
}

// ---- single-page scrape ----
// scrapeSinglePageWithConfig scrapes exactly one page (no crawl),
// used for store/specials pages whose cards are authoritative.
func scrapeSinglePageWithConfig(page string, pc *scrapeConfig, rules []scrapeRule) (*scrapeResult, error) {
	if rules == nil {
		rules = defaultSeedRules()
	}
	html, base, err := fetchHTML(page, 20*time.Second)
	if err != nil {
		return nil, err
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := scrapePageProductsWithRules(doc, base, seen, categoryLabel(""), rules)
	applyPageFallbacks(doc, out.Products)
	return &scrapeResult{
		Products:  out.Products,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
		Full:      false,
	}, nil
}

// ---- apply one stock probe (fast lane) ----
// applyStockProbe probes one product (WHMCS-aware via probeStockEx),
// persists flips (incl. location updates), notifies subscribers on
// restock. Returns (changed, notified) as 0/1 counts.
func applyStockProbe(p *productJSON) (int, int) {
	if p == nil {
		return 0, 0
	}
	src, buy := "", ""
	if p.SourceURL != nil {
		src = *p.SourceURL
	}
	if p.BuyURL != nil {
		buy = *p.BuyURL
	}
	next, locs := probeStockEx(p.Name, src, buy)
	if next != "in" && next != "out" {
		return 0, 0
	}
	prev := p.stockVal()
	if len(locs) > 0 {
		_, _ = db.Exec(`UPDATE products SET locations = ?, updated_at = datetime('now') WHERE id = ?`,
			toJSONStr(locs), p.ID)
		p.Locations = locs
	}
	if next == prev {
		return 0, 0
	}
	res, err := db.Exec(`UPDATE products SET stock = ?, updated_at = datetime('now')
		WHERE id = ? AND COALESCE(stock, '') = ?`, next, p.ID, prev)
	if err != nil {
		return 0, 0
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return 0, 0
	}
	recordStockEvent(stockEventInput{
		ProductID: p.ID, ProviderID: p.ProviderID, EventType: "stock",
		PrevStock: prev, NewStock: next, Locations: locs,
	})
	if next != "in" {
		return 1, 0
	}
	rows, err := db.Query(`SELECT `+userColsPrefixed()+` FROM subscriptions s JOIN users u ON u.id = s.user_id WHERE s.product_id = ?`, p.ID)
	if err != nil {
		return 1, 0
	}
	users := []*userRow{}
	for rows.Next() {
		u, err := scanUserFrom(rows.Scan)
		if err == nil {
			users = append(users, u)
		}
	}
	rows.Close()
	p2 := *p
	p2.Stock = &next
	notified := 0
	for _, u := range users {
		for _, o := range notifySubscriber(u, &p2) {
			if o.Status == "sent" {
				notified++
				break
			}
		}
	}
	return 1, notified
}

func userColsPrefixed() string {
	parts := strings.Split(userCols, ", ")
	for i := range parts {
		parts[i] = "u." + parts[i]
	}
	return strings.Join(parts, ", ")
}

// locCityInfo mirrors the frontend LOC_CITY map: every known city
// with its country (zh/en), so display and search stay in sync.
type locCity struct{ city, countryZh, countryEn string }

var locCityInfo = []locCity{
	{"Los Angeles", "美国", "United States"}, {"New York", "美国", "United States"},
	{"San Jose", "美国", "United States"}, {"Seattle", "美国", "United States"},
	{"Chicago", "美国", "United States"}, {"Dallas", "美国", "United States"},
	{"Miami", "美国", "United States"}, {"Portland", "美国", "United States"},
	{"Salt Lake", "美国", "United States"}, {"Tampa", "美国", "United States"},
	{"Detroit", "美国", "United States"}, {"Ashburn", "美国", "United States"},
	{"Atlanta", "美国", "United States"}, {"Buffalo", "美国", "United States"},
	{"Hong Kong", "中国香港", "Hong Kong"}, {"Tokyo", "日本", "Japan"},
	{"Singapore", "新加坡", "Singapore"}, {"Sydney", "澳大利亚", "Australia"},
	{"Seoul", "韩国", "South Korea"}, {"Osaka", "日本", "Japan"},
	{"Taipei", "中国台湾", "Taiwan"}, {"Mumbai", "印度", "India"},
	{"London", "英国", "United Kingdom"}, {"Frankfurt", "德国", "Germany"},
	{"Amsterdam", "荷兰", "Netherlands"}, {"Paris", "法国", "France"},
	{"Dusseldorf", "德国", "Germany"}, {"Sofia", "保加利亚", "Bulgaria"},
	{"Moscow", "俄罗斯", "Russia"}, {"Toronto", "加拿大", "Canada"},
	{"Montreal", "加拿大", "Canada"}, {"Vancouver", "加拿大", "Canada"},
	{"Melbourne", "澳大利亚", "Australia"}, {"Auckland", "新西兰", "New Zealand"},
	{"Johannesburg", "南非", "South Africa"}, {"Worcestershire", "英国", "United Kingdom"},
	{"Roubaix", "法国", "France"}, {"Falkenstein", "德国", "Germany"},
	{"Helsinki", "芬兰", "Finland"}, {"Stockholm", "瑞典", "Sweden"},
	{"Zurich", "瑞士", "Switzerland"}, {"Vienna", "奥地利", "Austria"},
}

// migrateStockEventsLetOffer rebuilds a pre-let_offer stock_events
// table (CHECK without 'let_offer') preserving rows; no-op otherwise.
func migrateStockEventsLetOffer() error {
	var sqlText string
	err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='stock_events'`).Scan(&sqlText)
	if err != nil {
		return nil // table absent; schema creates it
	}
	if strings.Contains(sqlText, "let_offer") {
		return nil
	}
	stmts := []string{
		`ALTER TABLE stock_events RENAME TO stock_events_old`,
		`CREATE TABLE stock_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			product_id INTEGER NOT NULL, provider_id INTEGER NOT NULL,
			event_type TEXT NOT NULL CHECK (event_type IN ('restock','soldout','location','qty','new','let_offer')),
			prev_stock TEXT DEFAULT '', new_stock TEXT DEFAULT '',
			prev_qty INTEGER DEFAULT 0, new_qty INTEGER DEFAULT 0,
			locations TEXT DEFAULT '[]', detail TEXT DEFAULT '',
			created_at TEXT DEFAULT (datetime('now')))`,
		`INSERT INTO stock_events(id, product_id, provider_id, event_type, prev_stock, new_stock, prev_qty, new_qty, locations, detail, created_at)
			SELECT id, product_id, provider_id, event_type, prev_stock, new_stock, prev_qty, new_qty, locations, detail, created_at FROM stock_events_old`,
		`DROP TABLE stock_events_old`,
		`CREATE INDEX IF NOT EXISTS idx_stock_events_product ON stock_events(product_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_stock_events_created ON stock_events(created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_stock_events_type ON stock_events(event_type, created_at)`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

// autoLocationGroup recognizes a location name (zh or en) and returns
// continent/country/state grouping; empty when unknown.
func autoLocationGroup(name string) (string, string, string) {
	groups := map[string][3]string{
		"东京": {"亚洲", "日本", "东京都"}, "Tokyo": {"亚洲", "日本", "东京都"},
		"大阪": {"亚洲", "日本", "大阪府"}, "Osaka": {"亚洲", "日本", "大阪府"},
		"香港": {"亚洲", "中国", "香港"}, "Hong Kong": {"亚洲", "中国", "香港"},
		"台北": {"亚洲", "中国", "台湾"}, "Taipei": {"亚洲", "中国", "台湾"},
		"新加坡": {"亚洲", "新加坡", ""}, "Singapore": {"亚洲", "新加坡", ""},
		"首尔": {"亚洲", "韩国", ""}, "Seoul": {"亚洲", "韩国", ""},
		"孟买": {"亚洲", "印度", "马哈拉施特拉邦"}, "Mumbai": {"亚洲", "印度", "马哈拉施特拉邦"},
		"洛杉矶": {"北美洲", "美国", "加利福尼亚州"}, "Los Angeles": {"北美洲", "美国", "加利福尼亚州"},
		"圣何塞": {"北美洲", "美国", "加利福尼亚州"}, "San Jose": {"北美洲", "美国", "加利福尼亚州"},
		"纽约": {"北美洲", "美国", "纽约州"}, "New York": {"北美洲", "美国", "纽约州"},
		"西雅图": {"北美洲", "美国", "华盛顿州"}, "Seattle": {"北美洲", "美国", "华盛顿州"},
		"芝加哥": {"北美洲", "美国", "伊利诺伊州"}, "Chicago": {"北美洲", "美国", "伊利诺伊州"},
		"达拉斯": {"北美洲", "美国", "得克萨斯州"}, "Dallas": {"北美洲", "美国", "得克萨斯州"},
		"伦敦": {"欧洲", "英国", ""}, "London": {"欧洲", "英国", ""},
		"法兰克福": {"欧洲", "德国", "黑森州"}, "Frankfurt": {"欧洲", "德国", "黑森州"},
		"阿姆斯特丹": {"欧洲", "荷兰", ""}, "Amsterdam": {"欧洲", "荷兰", ""},
		"巴黎": {"欧洲", "法国", ""}, "Paris": {"欧洲", "法国", ""},
		"悉尼": {"大洋洲", "澳大利亚", "新南威尔士州"}, "Sydney": {"大洋洲", "澳大利亚", "新南威尔士州"},
		"墨尔本": {"大洋洲", "澳大利亚", "维多利亚州"}, "Melbourne": {"大洋洲", "澳大利亚", "维多利亚州"},
		"多伦多": {"北美洲", "加拿大", "安大略省"}, "Toronto": {"北美洲", "加拿大", "安大略省"},
		"温哥华": {"北美洲", "加拿大", "不列颠哥伦比亚省"}, "Vancouver": {"北美洲", "加拿大", "不列颠哥伦比亚省"},
	}
	if g, ok := groups[strings.TrimSpace(name)]; ok {
		return g[0], g[1], g[2]
	}
	return "", "", ""
}

// locStateNames returns state/province names (zh/en) for a city.
func locStateNames(city string) (string, string) {
	states := map[string][2]string{
		"Los Angeles": {"加利福尼亚", "California"}, "San Jose": {"加利福尼亚", "California"},
		"New York": {"纽约州", "New York State"}, "Seattle": {"华盛顿州", "Washington"},
		"Chicago": {"伊利诺伊", "Illinois"}, "Dallas": {"得克萨斯", "Texas"},
		"Miami": {"佛罗里达", "Florida"}, "Tampa": {"佛罗里达", "Florida"},
		"Portland": {"俄勒冈", "Oregon"}, "Salt Lake": {"犹他", "Utah"},
		"Detroit": {"密歇根", "Michigan"}, "Ashburn": {"弗吉尼亚", "Virginia"},
		"Atlanta": {"佐治亚", "Georgia"}, "Buffalo": {"纽约州", "New York State"},
		"Tokyo": {"东京都", "Tokyo Metropolis"}, "Osaka": {"大阪府", "Osaka Prefecture"},
		"Frankfurt": {"黑森", "Hesse"}, "Sydney": {"新南威尔士", "New South Wales"},
		"Melbourne": {"维多利亚", "Victoria"}, "Toronto": {"安大略", "Ontario"},
		"Vancouver": {"不列颠哥伦比亚", "British Columbia"}, "Montreal": {"魁北克", "Quebec"},
	}
	if v, ok := states[city]; ok {
		return v[0], v[1]
	}
	return "", ""
}

// applyDerivedStock surfaces need_verify/need_login for unknown-stock
// products whose buy host has a browser session in that state.
func applyDerivedStock(p *productJSON) {
	if p == nil || db == nil {
		return
	}
	if p.stockVal() != "unknown" && p.stockVal() != "" {
		return
	}
	buy := ""
	if p.BuyURL != nil {
		buy = *p.BuyURL
	}
	if buy == "" {
		return
	}
	host := hostOf(buy)
	if host == "" {
		return
	}
	status := browserSessionStatusCached(host)
	if status == "need_verify" || status == "need_login" {
		p.Stock = &status
	}
}

var (
	derivedStockMu    sync.Mutex
	derivedStockCache = map[string]string{}
	derivedStockAt    time.Time
	derivedStockDB    string
)

// browserSessionStatusCached reads session statuses via a second
// handle (the main pool's single connection is busy with the caller's
// rows during scan), cached 5s.
func browserSessionStatusCached(host string) string {
	derivedStockMu.Lock()
	defer derivedStockMu.Unlock()
	if time.Since(derivedStockAt) > 5*time.Second || derivedStockDB != dbFilePath {
		derivedStockDB = dbFilePath
		derivedStockCache = map[string]string{}
		derivedStockAt = time.Now()
		if ro, err := sql.Open("sqlite", dbFilePath+"?mode=ro&_pragma=busy_timeout(2000)"); err == nil {
			rows, err := ro.Query(`SELECT COALESCE(host,''), COALESCE(last_status,'') FROM browser_sessions WHERE COALESCE(enabled,1) = 1`)
			if err == nil {
				for rows.Next() {
					var h, st string
					if rows.Scan(&h, &st) == nil {
						derivedStockCache[h] = st
					}
				}
				rows.Close()
			}
			ro.Close()
		}
	}
	return derivedStockCache[host]
}
