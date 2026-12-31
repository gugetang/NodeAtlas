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

var cloudflareChallengeRe = regexp.MustCompile(`(?i)just a moment|attention required|cf-challenge|challenge-platform`)

// probeWHMCSStock probes one WHMCS add-to-cart link, rotating exits
// when an attempt is blocked (Cloudflare / network): the whole cart
// flow (add + confproduct, one cookie jar) stays on a single exit.
func probeWHMCSStock(buyURL string) (string, []string) {
	if whmcsPID(buyURL) == "" {
		return "", nil
	}
	attempts := egressAttempts(true)
	if ca := cookieAttempt(buyURL); ca != nil {
		attempts = append([]egressAttempt{*ca}, attempts...)
	}
	for _, at := range attempts {
		stock, locs, blocked := probeWHMCSStockWithClient(at.client, buyURL)
		if stock != "" {
			return stock, locs
		}
		if !blocked {
			return "", nil
		}
		log.Printf("[egress] WHMCS probe %s blocked via %s, rotating exit", buyURL, at.name)
	}
	return "", nil
}

// probeWHMCSStockWithClient is one attempt. Returns the verdict
// ("in"/"out"/"" undetermined — never guess), orderable locations,
// and whether the attempt looked blocked (worth another exit).
func probeWHMCSStockWithClient(client *http.Client, buyURL string) (string, []string, bool) {
	html, finalURL, err := fetchHTMLWithClient(client, buyURL, 15*time.Second)
	if err != nil {
		return "", nil, true
	}
	if cloudflareChallengeRe.MatchString(html) {
		return "", nil, true
	}
	if strings.Contains(finalURL, "a=confproduct") {
		var locs []string
		if doc, err := goquery.NewDocumentFromReader(strings.NewReader(html)); err == nil {
			locs = extractWHMCSConfigLocations(doc)
		}
		return "in", locs, false
	}
	if outWordsRe.MatchString(html) || soldOutControlRe.MatchString(html) {
		return "out", nil, false
	}
	// Some WHMCS themes land on the product page first and only reach
	// confproduct via a second hop with the cart session cookie.
	u, err := url.Parse(buyURL)
	if err != nil {
		return "", nil, false
	}
	confURL := *u
	confQ := url.Values{}
	confQ.Set("a", "confproduct")
	confQ.Set("i", "0")
	confURL.RawQuery = confQ.Encode()
	html, finalURL, err = fetchHTMLWithClient(client, confURL.String(), 15*time.Second)
	if err != nil || cloudflareChallengeRe.MatchString(html) {
		return "", nil, true
	}
	if strings.Contains(finalURL, "a=confproduct") && !outWordsRe.MatchString(html) {
		var locs []string
		if doc, err := goquery.NewDocumentFromReader(strings.NewReader(html)); err == nil {
			locs = extractWHMCSConfigLocations(doc)
		}
		return "in", locs, false
	}
	if outWordsRe.MatchString(html) || soldOutControlRe.MatchString(html) {
		return "out", nil, false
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
		// Persistent browser session first for Cloudflare-gated hosts
		// (DMIT): rendered DOM with the admin's manual login session.
		if stock, locs, status := probeViaBrowserSessionStatus(buyURL); stock != "" {
			return stock, locs
		} else if status == "need_login" {
			// Sentinel: session expired/challenged. Callers must not
			// persist it as stock (DB CHECK) nor fall through to HTTP
			// probes that only hit the same challenge; the product API
			// derives the public "need_login" display from the session.
			return "need_login", nil
		}
		if stock, locs := probeWHMCSStock(buyURL); stock != "" {
			return stock, locs
		}
		// Undetermined (e.g. Cloudflare): fall through to the generic
		// page probe rather than reporting nothing at all.
	}
	return probeStock(name, sourceURL, buyURL), nil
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
		WHERE buy_url IS NOT NULL AND COALESCE(p.delisted, 0) = 0 ORDER BY id`)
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
	for _, p := range all {
		checked++
		c, n := applyStockProbe(p)
		changed += c
		notified += n
	}
	return checked, changed, notified
}

// fastStockLoop runs the WHMCS fast lane forever; RackNerd specials
// discovery runs on the first cycle (so a restart backfills placeholder
// rows immediately) and then every 10th cycle (~5min at the default
// interval).
func fastStockLoop() {
	cycle := 0
	for {
		time.Sleep(time.Duration(fastStockIntervalSeconds()) * time.Second)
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
