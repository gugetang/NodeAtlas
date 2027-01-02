package main

// Restock fast lane for WHMCS storefronts (RackNerd & friends).
//
// The generic stock probe reads marketing pages for out-of-stock words,
// which is slow to flip and easy to misread. A WHMCS add-to-cart link is
// authoritative instead: cart.php?a=add&pid=N redirects to the product
// configuration page (a=confproduct) when the plan can be bought, and to
// an "Out of Stock" page when it cannot. The configuration page's
// "Server Location" select also lists exactly the datacenters that can
// be ordered right now, so a single location coming back is detectable.
//
// Products with a WHMCS buy link are probed on a fast interval (default
// 30s, all of them, no 15-per-round rotation) because flash sales sell
// out in minutes. RackNerd's specials page is additionally re-read on a
// slower cadence so new special pids are discovered and added to the
// watch list without manual entry.

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// whmcsPID returns the product id of a WHMCS add-to-cart URL, or "".
func whmcsPID(buyURL string) string {
	u, err := url.Parse(buyURL)
	if err != nil || u == nil {
		return ""
	}
	if !strings.Contains(strings.ToLower(u.Path), "cart.php") {
		return ""
	}
	q := u.Query()
	if q.Get("a") != "add" {
		return ""
	}
	return q.Get("pid")
}

// A real Cloudflare interstitial, not the precursor script every
// passed page carries (/cdn-cgi/challenge-platform/scripts/precursor/
// main.js): matching bare "challenge-platform" marked DMIT's passed
// homepage (cf_clearance valid, full page rendered) as need_verify
// forever. The interstitial itself loads .../challenge-platform/h/
// orchestrate/chl_page/ and sets _cf_chl_opt.
var cloudflareChallengeRe = regexp.MustCompile(`(?i)just a moment|attention required|challenge-platform/h/|_cf_chl_opt|cf-challenge-running|正在进行安全验证|正在验证您是否是真人|verify you are human`)

// whmcsStrongOutRe is unambiguous sold-out wording on a product/cart
// page. Bare "unavailable"/"notify me" are excluded: config pages use
// them for single locations or footer links on orderable plans.
var whmcsStrongOutRe = regexp.MustCompile(`(?i)out of stock|sold out|currently unavailable|no longer available` +
	`|(?:stock|quantity|available)\s*[:：]\s*0\b|0\s+(?:available|in stock)\b` +
	`|缺货|缺貨|已售罄|售罄|无货|沒貨|库存不足|庫存不足|已售完`)

// visiblePageText is the rendered text with script/style/template
// removed, so i18n bundles and JS templates carrying "Out of Stock"
// strings cannot flip an orderable plan to out (or vice versa).
func visiblePageText(html string) string {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return html
	}
	doc.Find("script, style, noscript, template").Remove()
	return strings.Join(strings.Fields(doc.Find("body").Text()), " ")
}

// whmcsPageOut: strong sold-out wording in the visible page text.
func whmcsPageOut(html string) bool {
	return whmcsStrongOutRe.MatchString(visiblePageText(html))
}

// whmcsPageIn: a real WHMCS configuration form — a form posting to
// confproduct, or configoption fields under a Configure Product /
// Order Summary heading. A confproduct link or script mention alone
// (nav, cart sidebar, JS bundle) is not evidence the plan can be
// bought, and a sold-out banner on the same page wins (whmcsPageOut
// is always checked first).
func whmcsPageIn(html string) bool {
	if whmcsPageOut(html) {
		return false
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return false
	}
	found := false
	doc.Find("form").EachWithBreak(func(_ int, f *goquery.Selection) bool {
		action, _ := f.Attr("action")
		if strings.Contains(strings.ToLower(action), "confproduct") {
			found = true
			return false
		}
		if f.Find("select[name^='configoption'], input[name^='configoption'], select[id^='inputConfigOption']").Length() > 0 {
			visible := strings.ToLower(visiblePageText(html))
			if strings.Contains(visible, "configure product") ||
				strings.Contains(visible, "order summary") ||
				strings.Contains(visible, "配置产品") ||
				strings.Contains(visible, "订单摘要") {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

// classifyStockPage is the ONE verdict order for every lane
// (WHMCS HTTP, browser session, generic buy page), all merchants:
//
//  1. Cloudflare challenge        -> need_verify
//  2. Definitive sold-out wording -> out
//     (strong out words / notify-me control; wins over a config
//     page that still renders for a sold-out plan, DMIT-style)
//  3. Real buyable evidence       -> in
//     (WHMCS config form, enabled buy control, cart/checkout
//     link/form, explicit in-stock words, or the server itself
//     redirecting add-to-cart to confproduct)
//  4. Ambiguous out words         -> out
//     (weak words like "unavailable" only count when there is
//     no buyable evidence: config pages use them per-location)
//  5. Password wall               -> need_login
//  6. Anything else               -> unknown, never guessed
func classifyStockPage(html string, confRedirect bool) (stock, status string, locs []string) {
	if cloudflareChallengeRe.MatchString(html) {
		return "", "need_verify", nil
	}
	visible := visiblePageText(html)
	if whmcsPageOut(html) || soldOutControlRe.MatchString(visible) {
		return "out", "ok", nil
	}
	if doc, err := goquery.NewDocumentFromReader(strings.NewReader(html)); err == nil && blockSoldOut(doc.Selection) {
		return "out", "ok", nil
	}
	if confRedirect || whmcsPageIn(html) || inWordsRe.MatchString(visible) {
		if doc, err := goquery.NewDocumentFromReader(strings.NewReader(html)); err == nil {
			locs = extractWHMCSConfigLocations(doc)
		}
		return "in", "ok", locs
	}
	if doc, err := goquery.NewDocumentFromReader(strings.NewReader(html)); err == nil && blockBuyable(doc.Selection) {
		return "in", "ok", nil
	}
	if outWordsRe.MatchString(visible) {
		return "out", "ok", nil
	}
	lower := strings.ToLower(html)
	if browserDOMNeedsLogin(html, "") || strings.Contains(lower, "clientarea.php?login") {
		return "", "need_login", nil
	}
	return "", "fail", nil
}

// classifyLETOfferPage is the strict verdict for LET offer-feed
// products. They join the probe lanes like monitored plans, but
// their buy link is often a shared store/order page (every plan of
// the merchant on one page) or an aff redirect landing on a generic
// page, so whole-page weak signals must never flip a live offer to
// out — that was the Servitro/Linveo false-缺货. Same order as
// classifyStockPage, stricter evidence:
//  1. Cloudflare challenge -> need_verify (keep current stock)
//  2. Definitive sold-out wording -> out, but on a shared page only
//     when there is no buyable evidence anywhere (another plan being
//     sold out next to buyable plans is ambiguous, not this plan out)
//  3. Real buyable evidence -> in
//  4. Sold-out/notify control with no buyable evidence -> out
//  5. Weak out words alone ("unavailable" in a footer/per-location)
//     -> unknown, keep current stock, never guess
//  6. Password wall -> need_login (keep); anything else unknown.
func classifyLETOfferPage(html string, confRedirect, productSpecific bool) (stock, status string, locs []string) {
	if cloudflareChallengeRe.MatchString(html) {
		return "", "need_verify", nil
	}
	visible := visiblePageText(html)
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
	buyable := confRedirect || whmcsPageIn(html) || inWordsRe.MatchString(visible)
	if !buyable && doc != nil && blockBuyable(doc.Selection) {
		buyable = true
	}
	strongOut := whmcsPageOut(html)
	if strongOut && (productSpecific || !buyable) {
		return "out", "ok", nil
	}
	if buyable && !strongOut {
		if doc != nil {
			locs = extractWHMCSConfigLocations(doc)
		}
		return "in", "ok", locs
	}
	if !buyable && (soldOutControlRe.MatchString(visible) ||
		(doc != nil && blockSoldOut(doc.Selection))) {
		return "out", "ok", nil
	}
	lower := strings.ToLower(html)
	if browserDOMNeedsLogin(html, "") || strings.Contains(lower, "clientarea.php?login") {
		return "", "need_login", nil
	}
	return "", "fail", nil
}

// probeLETOfferStock probes a LET product's buy link only — never
// its source_url (the LET post carries no stock state). No buy link
// means no probe: the offer keeps its pushed in-stock state. Aff /
// redirect links are followed to the merchant page; a landing page
// with no definitive signal stays unknown (keep current stock).
// WHMCS pid links are product-specific and use the cart flow with
// the strict verdict; everything else is a shared/generic page.
func probeLETOfferStock(name, buyURL string) (string, []string) {
	if strings.TrimSpace(buyURL) == "" {
		return "", nil
	}
	if whmcsPID(buyURL) != "" {
		if s := browserSessionForHost(buyURL); s != nil && browserSessionRecentlyBlocked(s) {
			if s.LastStatus == "grace" {
				return "need_verify", nil
			}
			return s.LastStatus, nil
		}
		attempts := egressAttempts(true)
		if ca := cookieAttempt(buyURL); ca != nil {
			attempts = append([]egressAttempt{*ca}, attempts...)
		}
		blocked := false
		for _, at := range attempts {
			html, finalURL, err := fetchHTMLWithClient(at.client, buyURL, 15*time.Second)
			if err != nil {
				blocked = true
				continue
			}
			stock, status, locs := classifyLETOfferPage(html, strings.Contains(finalURL, "a=confproduct"), true)
			switch status {
			case "ok":
				return stock, locs
			case "need_login":
				return "need_login", nil
			case "need_verify":
				blocked = true
				continue
			}
			// Unknown on the add page: second hop to confproduct
			// with the cart session cookie, same strict verdict.
			u, err := url.Parse(buyURL)
			if err != nil {
				return "", nil
			}
			confURL := *u
			confQ := url.Values{}
			confQ.Set("a", "confproduct")
			confQ.Set("i", "0")
			confURL.RawQuery = confQ.Encode()
			html, _, err = fetchHTMLWithClient(at.client, confURL.String(), 15*time.Second)
			if err != nil {
				blocked = true
				continue
			}
			stock, status, locs = classifyLETOfferPage(html, false, true)
			switch status {
			case "ok":
				return stock, locs
			case "need_login":
				return "need_login", nil
			case "need_verify":
				blocked = true
				continue
			}
			return "", nil
		}
		if blocked {
			// Intercepted: domain browser session (auto-created),
			// same as monitored WHMCS products. Its page is this
			// product's cart page, so its verdict stands.
			if stock, locs, status := probeViaBrowserSessionStatus(buyURL); stock != "" {
				return stock, locs
			} else if status == "need_verify" || status == "need_login" || status == "grace" {
				if status == "grace" {
					status = "need_verify"
				}
				return status, nil
			}
		}
		return "", nil
	}
	html, _, err := fetchHTML(buyURL, 15*time.Second)
	if err != nil {
		if s := browserSessionForHost(buyURL); s != nil &&
			(s.LastStatus == "need_verify" || s.LastStatus == "need_login" || s.LastStatus == "grace") {
			if s.LastStatus == "grace" {
				return "need_verify", nil
			}
			return s.LastStatus, nil
		}
		// Intercepted outright (403/429/503 on every exit): that
		// is a blocked probe, not an unknown page — surface
		// need_verify so the admin reminder can fire. Stock
		// itself stays untouched either way.
		if msg := err.Error(); strings.Contains(msg, "HTTP 403") ||
			strings.Contains(msg, "HTTP 429") || strings.Contains(msg, "HTTP 503") {
			return "need_verify", nil
		}
		return "", nil
	}
	stock, status, locs := classifyLETOfferPage(html, false, false)
	if status == "need_verify" || status == "need_login" {
		return status, nil
	}
	return stock, locs
}

// probeWHMCSStock probes one WHMCS add-to-cart link, rotating exits
// when an attempt is blocked (Cloudflare / network): the whole cart
// flow (add + confproduct, one cookie jar) stays on a single exit.
func probeWHMCSStock(buyURL string) (string, []string) {
	stock, locs, _ := probeWHMCSStockBlocked(buyURL)
	return stock, locs
}

// probeWHMCSStockBlocked also reports whether every attempt was
// blocked (Cloudflare/network), which is the trigger for the
// browser-session fallback.
func probeWHMCSStockBlocked(buyURL string) (string, []string, bool) {
	if whmcsPID(buyURL) == "" {
		return "", nil, false
	}
	attempts := egressAttempts(true)
	if ca := cookieAttempt(buyURL); ca != nil {
		attempts = append([]egressAttempt{*ca}, attempts...)
	}
	for _, at := range attempts {
		stock, locs, blocked := probeWHMCSStockWithClient(at.client, buyURL)
		if stock != "" {
			return stock, locs, false
		}
		if !blocked {
			return "", nil, false
		}
		log.Printf("[egress] WHMCS probe %s blocked via %s, rotating exit", buyURL, at.name)
	}
	return "", nil, true
}

// probeWHMCSStockWithClient is one attempt. Returns the verdict
// ("in"/"out"/"" undetermined — never guess), orderable locations,
// and whether the attempt looked blocked (worth another exit).
func probeWHMCSStockWithClient(client *http.Client, buyURL string) (string, []string, bool) {
	html, finalURL, err := fetchHTMLWithClient(client, buyURL, 15*time.Second)
	if err != nil {
		return "", nil, true
	}
	// Add-to-cart redirecting to confproduct is the server saying
	// the plan entered the cart: real buyable evidence (step 3),
	// still behind challenge + definitive sold-out checks.
	stock, status, locs := classifyStockPage(html, strings.Contains(finalURL, "a=confproduct"))
	switch status {
	case "need_verify":
		return "", nil, true
	case "need_login":
		return "need_login", nil, false
	case "ok":
		return stock, locs, false
	}
	// Some WHMCS themes land on the product page first and only reach
	// confproduct via a second hop with the cart session cookie.
	// This hop is not a server redirect, so no confRedirect trust:
	// the page itself must carry buyable evidence.
	u, err := url.Parse(buyURL)
	if err != nil {
		return "", nil, false
	}
	confURL := *u
	confQ := url.Values{}
	confQ.Set("a", "confproduct")
	confQ.Set("i", "0")
	confURL.RawQuery = confQ.Encode()
	html, _, err = fetchHTMLWithClient(client, confURL.String(), 15*time.Second)
	if err != nil {
		return "", nil, true
	}
	stock, status, locs = classifyStockPage(html, false)
	switch status {
	case "need_verify":
		return "", nil, true
	case "need_login":
		return "need_login", nil, false
	case "ok":
		return stock, locs, false
	}
	return "", nil, false
}

// probeStockEx is probeStock plus orderable locations for WHMCS links.
// RakSmart calculator pages (billing.raksmart.com/ec/price?pid=...)
// render stock via JS; the server HTML carries buy controls when the
// plan is orderable and a sold-out notice when it is not.
func probeRakSmartStock(buyURL string) string {
	if !strings.Contains(buyURL, "billing.raksmart.com/ec/price") {
		return ""
	}
	html, _, err := fetchHTML(buyURL, 20*time.Second)
	if err != nil || len(html) < 1000 {
		return ""
	}
	// Sold-out phrases live in the i18n bundle on every page, so they
	// cannot signal stock; buy controls are the only reliable marker.
	if strings.Contains(html, "立即购买") || strings.Contains(html, "加入购物车") {
		return "in"
	}
	return ""
}

// probeRabisuStock reads the order page's embedded product JSON via
// the Rabisu adapter and matches this product by name. The buy URL is
// the shared order page for every plan, so the generic whole-page
// probe blames this plan for another category's out-of-stock markers
// in the embedded payload and flips orderable plans to 没货.
func probeRabisuStock(name, sourceURL, buyURL string) string {
	page := ""
	for _, u := range []string{buyURL, sourceURL} {
		if hostOf(u) == "rabisu.com" {
			page = u
			break
		}
	}
	if page == "" {
		return ""
	}
	res, err := scrapeRabisu(page, nil)
	if err != nil || res == nil {
		return ""
	}
	return rabisuStockForName(res, name)
}

func rabisuStockForName(res *scrapeResult, name string) string {
	want := strings.ToLower(strings.TrimSpace(name))
	for _, p := range res.Products {
		if strings.ToLower(strings.TrimSpace(p.Name)) == want {
			return p.Stock
		}
	}
	return ""
}

func probeStockEx(name, sourceURL, buyURL string) (string, []string) {
	if stock := probeRabisuStock(name, sourceURL, buyURL); stock != "" {
		return stock, nil
	}
	if stock := probeRakSmartStock(buyURL); stock != "" {
		return stock, nil
	}
	if whmcsPID(buyURL) != "" {
		// Known blocked domain: report 需验证/需登录 instantly
		// without hammering the challenge or queueing a browser
		// render every cycle. Otherwise HTTP first (parallel, ~1s):
		// a verified session must not force every product of that
		// merchant through one serial Chromium profile (~8s each,
		// which stretched the 30s lane to ~2min). Browser is the
		// fallback when HTTP is actually blocked.
		if s := browserSessionForHost(buyURL); s != nil && browserSessionRecentlyBlocked(s) {
			if s.LastStatus == "grace" {
				return "need_verify", nil
			}
			return s.LastStatus, nil
		}
		// Normal path: HTTP probe through the exits first.
		if stock, locs, blocked := probeWHMCSStockBlocked(buyURL); stock != "" {
			return stock, locs
		} else if blocked {
			// Intercepted (Cloudflare human verification): go
			// straight to the domain browser session, auto-creating
			// it if this domain is new. Manual verification once
			// (cf_clearance) is enough — no account required.
			if stock, locs, status := probeViaBrowserSessionStatus(buyURL); stock != "" {
				return stock, locs
			} else if status == "need_verify" || status == "need_login" || status == "grace" {
				// Sentinel: callers must not persist it as stock
				// (DB CHECK); the API shows 需验证/需登录.
				if status == "grace" {
					status = "need_verify"
				}
				return status, nil
			}
		}
		// Undetermined stays undetermined: a WHMCS cart link must
		// not fall through to the generic page probe.
		return "", nil
	}
	if stock := probeStock(name, sourceURL, buyURL); stock != "" {
		return stock, nil
	}
	// Generic fetch may have hit the challenge and auto-created /
	// consulted the domain session; surface its blocked state.
	for _, u := range []string{buyURL, sourceURL} {
		if s := browserSessionForHost(u); s != nil &&
			(s.LastStatus == "need_verify" || s.LastStatus == "need_login" || s.LastStatus == "grace") {
			if s.LastStatus == "grace" {
				return "need_verify", nil
			}
			return s.LastStatus, nil
		}
	}
	return "", nil
}

// fastStockIntervalSeconds: stored seconds (or
// FAST_STOCK_INTERVAL_SECONDS env), default 30, floored at 15.
func fastStockIntervalSeconds() int {
	s := 0.0
	if db != nil {
		if v, ok := getSettingRaw("fast_stock_interval_seconds"); ok && v != "" {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				s = f
			}
		}
	}
	if s == 0 {
		if ev := os.Getenv("FAST_STOCK_INTERVAL_SECONDS"); ev != "" {
			if f, err := strconv.ParseFloat(strings.TrimSpace(ev), 64); err == nil {
				s = f
			}
		}
	}
	if s == 0 || s != s {
		s = 30
	}
	n := int(jsRound(s))
	if n < 15 {
		n = 15
	}
	return n
}

// fastStockCycle probes every product with a WHMCS buy link (bounded),
// applying the same flip/notify logic as the slow cycle.
func fastStockCycle() (checked, changed, notified int) {
	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p
		WHERE buy_url IS NOT NULL AND COALESCE(p.delisted, 0) = 0 ORDER BY p.updated_at ASC, p.id`)
	if err != nil {
		return 0, 0, 0
	}
	all := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRow(rows)
		if err != nil || p.BuyURL == nil || whmcsPID(*p.BuyURL) == "" {
			continue
		}
		all = append(all, p)
		if len(all) >= 100 {
			break
		}
	}
	rows.Close()
	// Parallel workers: serial probing made one cycle last ~2min
	// (11 browser renders x ~8s), so the nominal 30s lane refreshed
	// check times every ~2min. Oldest check time first.
	start := time.Now()
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, p := range all {
		wg.Add(1)
		sem <- struct{}{}
		go func(p *productJSON) {
			defer wg.Done()
			defer func() { <-sem }()
			c, n := applyStockProbe(p)
			mu.Lock()
			checked++
			changed += c
			notified += n
			mu.Unlock()
		}(p)
	}
	wg.Wait()
	log.Printf("[stock] fast lane cycle checked=%d duration=%s", checked, time.Since(start).Round(time.Millisecond))
	return checked, changed, notified
}

// fastStockLoop runs the WHMCS fast lane forever; RackNerd specials
// discovery runs on the first cycle (so a restart backfills placeholder
// rows immediately) and then every 10th cycle (~5min at the default
// interval).
func fastStockLoop() {
	cycle := 0
	time.Sleep(2 * time.Second) // first cycle soon after restart
	for {
		cycleStart := time.Now()
		func() {
			defer func() { _ = recover() }()
			cycle++
			fastStockCycle()
			if cycle == 1 || cycle%10 == 0 {
				if added := discoverRackNerdSpecials(); added > 0 {
					log.Printf("[stock] RackNerd specials discovery added %d products", added)
				}
			}
		}()
		// Period is measured from cycle start, not sleep-after-cycle
		// (which made the real period interval + cycle duration).
		if wait := time.Duration(fastStockIntervalSeconds())*time.Second - time.Since(cycleStart); wait > 0 {
			time.Sleep(wait)
		}
	}
}

const rackNerdSpecialsURL = "https://www.racknerd.com/specials/"

var specialsPIDRe = regexp.MustCompile(`cart\.php\?a=add&(?:amp;)?pid=(\d+)`)

// parseSpecialsPIDs extracts the distinct WHMCS pids a specials page
// links to, in page order.
func parseSpecialsPIDs(html string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range specialsPIDRe.FindAllStringSubmatch(html, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// discoverRackNerdSpecials reads the RackNerd specials page and adds
// any special pid not yet in the catalog as a watched product, then
// notifies admins. Existing pids are left alone (the fast lane probes
// them). Returns how many products were added.
func discoverRackNerdSpecials() int {
	html, _, err := fetchHTML(rackNerdSpecialsURL, 20*time.Second)
	if err != nil || cloudflareChallengeRe.MatchString(html) {
		return 0
	}
	pids := parseSpecialsPIDs(html)
	if len(pids) == 0 {
		return 0
	}
	providerID, _, ok := findProviderByURL(rackNerdSpecialsURL)
	if !ok {
		return 0
	}
	// Pids already catalogued for this provider.
	known := map[string]bool{}
	rows, err := db.Query(`SELECT COALESCE(buy_url,'') FROM products WHERE provider_id = ?`, providerID)
	if err != nil {
		return 0
	}
	for rows.Next() {
		var buy string
		if err := rows.Scan(&buy); err == nil {
			if pid := whmcsPID(buy); pid != "" {
				known[pid] = true
			}
		}
	}
	rows.Close()
	var fresh []string
	for _, pid := range pids {
		if !known[pid] {
			fresh = append(fresh, pid)
		}
	}
	// Placeholder rows from earlier discoveries (name still carries the
	// pid) get backfilled from the store cards below.
	placeholder := map[string]int64{}
	prows, perr := db.Query(`SELECT id, COALESCE(buy_url,'') FROM products WHERE provider_id = ? AND (name LIKE 'RackNerd Special (pid %' OR price_year IS NULL OR ram_mb IS NULL OR storage_gb IS NULL OR traffic_gb IS NULL OR storage_gb = 0 OR traffic_gb = 0)`, providerID)
	if perr == nil {
		for prows.Next() {
			var id int64
			var buy string
			if err := prows.Scan(&id, &buy); err == nil {
				if pid := whmcsPID(buy); pid != "" {
					placeholder[pid] = id
				}
			}
		}
		prows.Close()
	}
	if len(fresh) == 0 && len(placeholder) == 0 {
		return 0
	}
	// Scrape the specials page for named/priced cards so new rows are
	// real products, not placeholders; fall back to a minimal row for
	// any pid the card parser missed.
	byPID := map[string]*ScrapedProduct{}
	// The WHMCS store group page carries authoritative cards (name,
	// specs, price, pid); the marketing specials page is the fallback.
	for _, page := range []string{
		"https://my.racknerd.com/index.php?rp=/store/special-promos",
		rackNerdSpecialsURL,
	} {
		res, err := scrapeSinglePageWithConfig(page, nil, nil)
		if err != nil || res == nil {
			continue
		}
		for i := range res.Products {
			p := &res.Products[i]
			if p.BuyURL != nil {
				if pid := whmcsPID(*p.BuyURL); pid != "" {
					if _, exists := byPID[pid]; !exists {
						byPID[pid] = p
					}
				}
			}
		}
	}
	for pid, id := range placeholder {
		if sp := byPID[pid]; sp != nil && sp.Name != "" {
			_, _ = db.Exec(`UPDATE products SET name = ?, cpu = COALESCE(?, cpu), ram_mb = COALESCE(?, ram_mb),
				storage_gb = COALESCE(?, storage_gb), traffic_gb = COALESCE(?, traffic_gb),
				price_month = COALESCE(?, price_month), price_year = COALESCE(?, price_year),
				updated_at = datetime('now') WHERE id = ?`,
				sp.Name, nullInt64(sp.CPU), nullInt64(sp.RAMMB), nullFloat64(sp.StorageGB),
				nullFloat64(sp.TrafficGB), nullFloat64(sp.PriceMonth), nullFloat64(sp.PriceYear), id)
		}
	}
	added := 0
	for _, pid := range fresh {
		buyURL := "https://my.racknerd.com/cart.php?a=add&pid=" + pid
		sp := byPID[pid]
		name := "RackNerd Special (pid " + pid + ")"
		var cpu, ramMB *int64
		var storageGB, trafficGB, priceMonth, priceYear *float64
		locs := []string{}
		if sp != nil {
			if sp.Name != "" {
				name = sp.Name
			}
			cpu, ramMB = sp.CPU, sp.RAMMB
			storageGB, trafficGB = sp.StorageGB, sp.TrafficGB
			priceMonth, priceYear = sp.PriceMonth, sp.PriceYear
			locs = sp.Locations
			if sp.BuyURL != nil && *sp.BuyURL != "" {
				buyURL = *sp.BuyURL
			}
		}
		stock, probeLocs := probeWHMCSStock(buyURL)
		if len(probeLocs) > 0 {
			locs = probeLocs
		}
		slug := slugify(name) + "-" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "-" + pid
		res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, cpu, ram_mb, storage_gb,
			traffic_gb, traffic_unlimited, ipv4, ipv6, locations, price_month, price_year, currency,
			stock, delisted, buy_url, source_url, tags)
			VALUES (?, ?, ?, ?, ?, ?, ?, 0, 1, 0, ?, ?, ?, 'USD', ?, 0, ?, ?, ?)`,
			providerID, name, slug, nullInt64(cpu), nullInt64(ramMB),
			nullFloat64(storageGB), nullFloat64(trafficGB), toJSONStr(locs),
			nullFloat64(priceMonth), nullFloat64(priceYear), nullStr(stock),
			buyURL, rackNerdSpecialsURL, toJSONStr([]string{"special", "restock-watch"}))
		if err != nil {
			continue
		}
		added++
		if id, err := res.LastInsertId(); err == nil {
			recordStockEvent(stockEventInput{
				ProductID: id, ProviderID: providerID, EventType: "new",
				PrevStock: "", NewStock: stock, NewQty: len(locs),
				Locations: locs, Detail: "pid=" + pid,
			})
			notifyAdminsNewSpecial(id, name, buyURL, stock)
			if stock == "in" {
				np := &productJSON{ID: id, ProviderID: providerID, Name: name,
					CPU: cpu, RAMMB: ramMB, PriceMonth: priceMonth, PriceYear: priceYear,
					Locations: locs, BuyURL: &buyURL, Stock: &stock}
				notifyRuleSubscribers(np, nil, map[int64]bool{})
			}
		}
	}
	return added
}

// notifyAdminsNewSpecial tells admin users a new RackNerd special was
// discovered and added to the watch list.
func notifyAdminsNewSpecial(productID int64, name, buyURL, stock string) {
	rows, err := db.Query(`SELECT id, email, password_hash, name, telegram_username, tg_chat_id, google_id, is_admin, email_verified, created_at FROM users WHERE is_admin = 1`)
	if err != nil {
		return
	}
	users := []*userRow{}
	for rows.Next() {
		u := &userRow{}
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.TelegramUsername,
			&u.TgChatID, &u.GoogleID, &u.IsAdmin, &u.EmailVerified, &u.CreatedAt); err == nil {
			users = append(users, u)
		}
	}
	rows.Close()
	stockStr := stock
	if stockStr == "" {
		stockStr = "unknown"
	}
	text := "🆕 RackNerd 新特价上架：" + name + "\n库存：" + stockStr
	if prows, perr := db.Query(`SELECT `+productCols+` FROM products p WHERE p.id=?`, productID); perr == nil {
		if prows.Next() {
			if prod, serr := scanProductRow(prows); serr == nil && prod != nil {
				if cfg := productConfigLines(prod); cfg != "" {
					text += "\n商品配置\n" + cfg
				}
			}
		}
		prows.Close()
	}
	text += "\n时间：" + projectNow().Format("2006-01-02 15:04:05") + " (" + projectTimezone() + ")\n订购链接：" + buyURL
	for _, u := range users {
		if u.TelegramUsername != nil && *u.TelegramUsername != "" && tgToken() != "" {
			chatID := ""
			if u.TgChatID != nil {
				chatID = *u.TgChatID
			}
			if chatID == "" {
				chatID = resolveTgChatID(*u.TelegramUsername)
			}
			if chatID != "" {
				_ = sendTelegram(chatID, text)
			}
		}
		if u.Email != "" && smtpConfig() != nil {
			_ = sendEmail(u.Email, "New RackNerd special: "+name, text)
		}
		_, _ = db.Exec(`INSERT INTO notifications(user_id, product_id, channel, status, message)
			VALUES (?, ?, 'discovery', 'sent', ?)`, u.ID, productID, text)
	}
}
