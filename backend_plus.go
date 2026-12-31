package main

// Backend hardening batch:
//   - WHMCS store-page product parser (real names/pids, not sidebar junk)
//   - probe history + per-product exponential backoff
//   - notification retry queue
//   - rule subscriptions (location/price/spec matching on restock)
//   - garbage-product cleanup endpoint

import (
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// ---- WHMCS store parser ----

var whmcsProductIDRe = regexp.MustCompile(`^product(\d+)$`)
var whmcsPriceRe = regexp.MustCompile(`([$€£¥])\s*([0-9]{1,3}(?:,[0-9]{3})+(?:\.[0-9]+)?|[0-9]+(?:\.[0-9]+)?)`)
var whmcsCurrencyCodeRe = regexp.MustCompile(`(?i)\b(USD|EUR|GBP|CNY|JPY|HKD|SGD|AUD|CAD)\b`)

// whmcsPricing parses a WHMCS pricing block ("$1,299.00 USD Annually",
// "€9.99 EUR Quarterly", "£60 Semi-Annually") into a normalized
// price + period + currency. Quarterly/semi-annual prices become a
// monthly equivalent, biennial/triennial a yearly equivalent, so a
// "$90 Quarterly" plan is never stored as $90/mo (3x) or $90/yr.
// Explicit currency code wins over the symbol; ¥ alone is CNY.
func whmcsPricing(pricing string) (amount float64, isYear bool, currency string, ok bool) {
	pm := whmcsPriceRe.FindStringSubmatch(pricing)
	if pm == nil {
		return 0, false, "", false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(pm[2], ",", ""), 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false, "", false
	}
	currency = map[string]string{"$": "USD", "€": "EUR", "£": "GBP", "¥": "CNY"}[pm[1]]
	if cm := whmcsCurrencyCodeRe.FindStringSubmatch(pricing); cm != nil {
		currency = strings.ToUpper(cm[1])
	}
	lower := strings.ToLower(pricing)
	switch {
	case strings.Contains(lower, "triennial") || strings.Contains(lower, "3 year"):
		return v / 3, true, currency, true
	case strings.Contains(lower, "biennial") || strings.Contains(lower, "2 year"):
		return v / 2, true, currency, true
	case strings.Contains(lower, "semi") && (strings.Contains(lower, "annual") || strings.Contains(lower, "year")):
		return v / 6, false, currency, true
	case strings.Contains(lower, "quarter"):
		return v / 3, false, currency, true
	case strings.Contains(lower, "annual") || strings.Contains(lower, "year") || strings.Contains(lower, "/yr"):
		return v, true, currency, true
	default: // monthly / per month / no period word: WHMCS default cycle
		return v, false, currency, true
	}
}

// scrapeWHMCSStoreProducts parses a WHMCS store group page
// (index.php?rp=/store/<group>): each plan is
// <div class="product" id="product{pid}"> with a
// <span id="product{pid}-name">, a description block, a pricing block
// ("$21.99 USD Annually") and an Order Now button. This is authoritative
// where the generic rules are not: sidebar headings ("Actions") and
// category dropdowns otherwise become garbage product names. The buy
// URL is the cart add link for the pid, which is what the restock fast
// lane probes. Returns nil when the page is not a WHMCS store page.
func scrapeWHMCSStoreProducts(doc *goquery.Document, base, category string, seen map[string]bool) []ScrapedProduct {
	origin := ""
	if u, err := url.Parse(base); err == nil && u != nil && u.Host != "" {
		origin = u.Scheme + "://" + u.Host
	}
	var out []ScrapedProduct
	doc.Find("div.product[id]").Each(func(_ int, el *goquery.Selection) {
		id, _ := el.Attr("id")
		m := whmcsProductIDRe.FindStringSubmatch(strings.TrimSpace(id))
		if m == nil {
			return
		}
		pid := m[1]
		name := wsRe.ReplaceAllString(strings.TrimSpace(el.Find("#product"+pid+"-name").First().Text()), " ")
		if name == "" {
			name = wsRe.ReplaceAllString(strings.TrimSpace(el.Find("header").First().Text()), " ")
		}
		if name == "" {
			return
		}
		desc := wsRe.ReplaceAllString(strings.TrimSpace(el.Find(".product-desc").First().Text()), " ")
		pricing := wsRe.ReplaceAllString(strings.TrimSpace(el.Find(".product-pricing").First().Text()), " ")
		// Normalise "$21.99 USD Annually" into the suffixed form the
		// shared price parser understands, with period conversion and
		// thousands separators handled by whmcsPricing.
		priceText := ""
		priceAmount, priceIsYear, priceCurrency, priceOK := whmcsPricing(pricing)
		if priceOK {
			suffix := "/mo"
			if priceIsYear {
				suffix = "/yr"
			}
			priceText = "$" + strconv.FormatFloat(priceAmount, 'f', 2, 64) + suffix + " " + priceCurrency
		}
		text := strings.TrimSpace(name + " " + desc + " " + priceText)
		buyURL := origin + "/cart.php?a=add&pid=" + pid
		p := parseProductText(text, name, &buyURL, nil)
		if p == nil {
			// Configurable WHMCS plans (SmartHost) carry no spec
			// figures on the store card — price + pid is enough;
			// specs are chosen on the config page.
			if priceText == "" {
				return
			}
			p = &ScrapedProduct{Name: name, BuyURL: &buyURL, Currency: priceCurrency,
				Stock: "in", Locations: []string{}, Tags: []string{}, IPv4: 1}
			if priceOK {
				v := priceAmount
				if priceIsYear {
					p.PriceYear = &v
				} else {
					p.PriceMonth = &v
				}
			}
			if strings.Contains(strings.ToUpper(name), "KVM") {
				p.Virtualization = strPtr("KVM")
			}
		}
		if priceOK {
			// The pricing block is authoritative: the shared parser
			// may have picked a setup fee / crossed-out price from the
			// description, or defaulted the currency to USD.
			if priceIsYear {
				v := priceAmount
				p.PriceYear = &v
				p.PriceMonth = nil
			} else {
				v := priceAmount
				p.PriceMonth = &v
				p.PriceYear = nil
			}
			p.Currency = priceCurrency
		}
		// Sold-out WHMCS plans disable the order button / say so.
		btn := el.Find("a.btn-order-now, a[id$='-order-button']").First()
		if _, disabled := btn.Attr("disabled"); disabled || strings.Contains(btn.AttrOr("class", ""), "disabled") {
			p.Stock = "out"
		}
		if href, ok := btn.Attr("href"); ok && href != "" {
			if abs := absURL(base, href); abs != nil {
				p.SourceURL = *abs
			}
		}
		if p.SourceURL == "" {
			p.SourceURL = base
		}
		p.Category = category
		key := scrapeDedupKey(category, p)
		if seen != nil {
			if seen[key] {
				return
			}
			seen[key] = true
		}
		out = append(out, *p)
	})
	return out
}

// ---- probe history + backoff ----

// probeBackoffDelay: undetermined probes back off exponentially from
// 1min, capped at 30min. A determined result resets the streak.
func probeBackoffDelay(failStreak int) time.Duration {
	if failStreak <= 0 {
		return 0
	}
	d := time.Minute << uint(failStreak-1)
	if d > 30*time.Minute || d <= 0 {
		d = 30 * time.Minute
	}
	return d
}

// probeDue reports whether a product may be probed now (backoff gate).
func probeDue(productID int64) bool {
	if db == nil {
		return true
	}
	var next string
	err := db.QueryRow(`SELECT next_probe_at FROM product_probe_state WHERE product_id = ?`, productID).Scan(&next)
	if err != nil || next == "" {
		return true
	}
	t, err := time.Parse("2006-01-02 15:04:05", next)
	if err != nil {
		return true
	}
	return !time.Now().UTC().Before(t)
}

// recordProbe stores one probe outcome and updates backoff state.
func recordProbe(productID int64, result string, locs []string, dur time.Duration) {
	if db == nil {
		return
	}
	_, _ = db.Exec(`INSERT INTO probe_history(product_id, result, locations, duration_ms) VALUES (?, ?, ?, ?)`,
		productID, result, toJSONStr(locs), dur.Milliseconds())
	// Keep history bounded per product (last 200 rows).
	_, _ = db.Exec(`DELETE FROM probe_history WHERE product_id = ? AND id NOT IN
		(SELECT id FROM probe_history WHERE product_id = ? ORDER BY id DESC LIMIT 200)`, productID, productID)
	if result != "" {
		_, _ = db.Exec(`INSERT INTO product_probe_state(product_id, fail_streak, next_probe_at, last_result, updated_at)
			VALUES (?, 0, '', ?, datetime('now'))
			ON CONFLICT(product_id) DO UPDATE SET fail_streak = 0, next_probe_at = '', last_result = excluded.last_result, updated_at = datetime('now')`,
			productID, result)
		return
	}
	var streak int
	_ = db.QueryRow(`SELECT fail_streak FROM product_probe_state WHERE product_id = ?`, productID).Scan(&streak)
	streak++
	next := time.Now().UTC().Add(probeBackoffDelay(streak)).Format("2006-01-02 15:04:05")
	_, _ = db.Exec(`INSERT INTO product_probe_state(product_id, fail_streak, next_probe_at, last_result, updated_at)
		VALUES (?, ?, ?, '', datetime('now'))
		ON CONFLICT(product_id) DO UPDATE SET fail_streak = excluded.fail_streak, next_probe_at = excluded.next_probe_at, last_result = '', updated_at = datetime('now')`,
		productID, streak, next)
}

// ---- notification retry queue ----

func enqueueNotifyRetry(userID, productID int64, channel, message string) {
	if db == nil {
		return
	}
	_, _ = db.Exec(`INSERT INTO notify_retry_queue(user_id, product_id, channel, message, attempts, next_at)
		VALUES (?, ?, ?, ?, 0, datetime('now', '+1 minute'))`, userID, productID, channel, message)
}

// notifyRetryCycle retries due failed deliveries (max 5 attempts,
// exponential spacing). Returns how many were delivered.
func notifyRetryCycle() int {
	rows, err := db.Query(`SELECT id, user_id, product_id, channel, message, attempts FROM notify_retry_queue
		WHERE next_at <= datetime('now') ORDER BY id LIMIT 50`)
	if err != nil {
		return 0
	}
	type item struct {
		id, userID, productID int64
		channel, message      string
		attempts              int
	}
	var items []item
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.id, &it.userID, &it.productID, &it.channel, &it.message, &it.attempts); err == nil {
			items = append(items, it)
		}
	}
	rows.Close()
	delivered := 0
	for _, it := range items {
		u, err := getUserByID(it.userID)
		if err != nil {
			_, _ = db.Exec(`DELETE FROM notify_retry_queue WHERE id = ?`, it.id)
			continue
		}
		var sendErr error
		switch it.channel {
		case "telegram":
			chatID := ""
			if u.TgChatID != nil {
				chatID = *u.TgChatID
			}
			if chatID == "" && u.TelegramUsername != nil {
				chatID = resolveTgChatID(*u.TelegramUsername)
			}
			if chatID == "" || tgToken() == "" {
				sendErr = fmt.Errorf("telegram not reachable")
			} else {
				sendErr = sendTelegram(chatID, it.message)
			}
		case "email":
			if smtpConfig() == nil {
				sendErr = fmt.Errorf("smtp not configured")
			} else {
				sendErr = sendEmail(u.Email, "Back in stock", it.message)
			}
		default:
			sendErr = fmt.Errorf("unknown channel")
		}
		if sendErr == nil {
			_, _ = db.Exec(`DELETE FROM notify_retry_queue WHERE id = ?`, it.id)
			_, _ = db.Exec(`INSERT INTO notifications(user_id, product_id, channel, status, message) VALUES (?, ?, ?, 'sent', ?)`,
				it.userID, it.productID, it.channel, it.message)
			delivered++
			continue
		}
		attempts := it.attempts + 1
		if attempts >= 5 {
			_, _ = db.Exec(`DELETE FROM notify_retry_queue WHERE id = ?`, it.id)
			continue
		}
		delayMin := 1 << uint(attempts)
		_, _ = db.Exec(`UPDATE notify_retry_queue SET attempts = ?, next_at = datetime('now', ?) WHERE id = ?`,
			attempts, fmt.Sprintf("+%d minutes", delayMin), it.id)
	}
	return delivered
}

func notifyRetryLoop() {
	for {
		time.Sleep(time.Minute)
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[notify-retry] panic: %v", rec)
				}
			}()
			notifyRetryCycle()
		}()
	}
}

// ---- rule subscriptions ----

type ruleSubscription struct {
	ID            int64    `json:"id"`
	UserID        int64    `json:"user_id"`
	Name          string   `json:"name"`
	ProviderID    *int64   `json:"provider_id"`
	Location      string   `json:"location"`
	MaxPriceYear  *float64 `json:"max_price_year"`
	MaxPriceMonth *float64 `json:"max_price_month"`
	MinRAMMB      *int64   `json:"min_ram_mb"`
	MinCPU        *int64   `json:"min_cpu"`
	Keyword       string   `json:"keyword"`
	CreatedAt     string   `json:"created_at"`
}

// ruleMatchesProduct reports whether a product satisfies a rule.
// Empty rule fields match anything; price caps compare against the
// corresponding billing period only (a yearly cap does not match a
// monthly-only plan by guessing a conversion).
func ruleMatchesProduct(r *ruleSubscription, p *productJSON) bool {
	if r.ProviderID != nil && *r.ProviderID != p.ProviderID {
		return false
	}
	if r.Location != "" {
		found := false
		for _, l := range p.Locations {
			if strings.EqualFold(l, r.Location) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	// A stored NaN cap (pre-validation rows) must not silently match
	// everything: NaN comparisons are always false.
	if r.MaxPriceYear != nil && (math.IsNaN(*r.MaxPriceYear) || math.IsInf(*r.MaxPriceYear, 0) ||
		p.PriceYear == nil || *p.PriceYear > *r.MaxPriceYear) {
		return false
	}
	if r.MaxPriceMonth != nil && (math.IsNaN(*r.MaxPriceMonth) || math.IsInf(*r.MaxPriceMonth, 0) ||
		p.PriceMonth == nil || *p.PriceMonth > *r.MaxPriceMonth) {
		return false
	}
	if r.MinRAMMB != nil && (p.RAMMB == nil || *p.RAMMB < *r.MinRAMMB) {
		return false
	}
	if r.MinCPU != nil && (p.CPU == nil || *p.CPU < *r.MinCPU) {
		return false
	}
	if r.Keyword != "" && !strings.Contains(strings.ToLower(p.Name), strings.ToLower(r.Keyword)) {
		return false
	}
	return true
}

// notifyRuleSubscribers notifies users whose rule matches a product
// that just restocked / appeared, skipping users already notified via
// a direct product subscription for the same event.
func notifyRuleSubscribers(p *productJSON, newLocs []string, already map[int64]bool) int {
	rows, err := db.Query(`SELECT id, user_id, name, provider_id, location, max_price_year, max_price_month, min_ram_mb, min_cpu, keyword, created_at FROM rule_subscriptions`)
	if err != nil {
		return 0
	}
	var rules []*ruleSubscription
	for rows.Next() {
		r := &ruleSubscription{}
		if err := rows.Scan(&r.ID, &r.UserID, &r.Name, &r.ProviderID, &r.Location,
			&r.MaxPriceYear, &r.MaxPriceMonth, &r.MinRAMMB, &r.MinCPU, &r.Keyword, &r.CreatedAt); err == nil {
			rules = append(rules, r)
		}
	}
	rows.Close()
	notified := 0
	seenUser := map[int64]bool{}
	for _, r := range rules {
		if already[r.UserID] || seenUser[r.UserID] || !ruleMatchesProduct(r, p) {
			continue
		}
		u, err := getUserByID(r.UserID)
		if err != nil {
			continue
		}
		seenUser[r.UserID] = true
		for _, o := range notifySubscriberLoc(u, p, newLocs) {
			if o.Status == "sent" {
				notified++
				break
			}
		}
	}
	return notified
}

func handleRuleSubscriptions(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rows, err := db.Query(`SELECT id, user_id, name, provider_id, location, max_price_year, max_price_month, min_ram_mb, min_cpu, keyword, created_at FROM rule_subscriptions WHERE user_id = ? ORDER BY id`, u.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		defer rows.Close()
		items := []*ruleSubscription{}
		for rows.Next() {
			it := &ruleSubscription{}
			if err := rows.Scan(&it.ID, &it.UserID, &it.Name, &it.ProviderID, &it.Location,
				&it.MaxPriceYear, &it.MaxPriceMonth, &it.MinRAMMB, &it.MinCPU, &it.Keyword, &it.CreatedAt); err == nil {
				items = append(items, it)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	case http.MethodPost:
		b := decodeBody(r)
		// Validate before storing: bodyFloat accepts "NaN"/"+Inf"
		// strings, and a NaN price cap would match everything while
		// an Inf cap breaks JSON encoding of the rule list.
		name := strings.TrimSpace(bodyStr(b, "name"))
		location := strings.TrimSpace(bodyStr(b, "location"))
		keyword := strings.TrimSpace(bodyStr(b, "keyword"))
		if len([]rune(name)) > 80 || len([]rune(location)) > 80 || len([]rune(keyword)) > 80 {
			writeErr(w, http.StatusBadRequest, "invalid_rule")
			return
		}
		var providerID, minRAM, minCPU any
		if v, ok := bodyInt(b, "provider_id"); ok {
			var exists int
			if v <= 0 || db.QueryRow(`SELECT COUNT(*) FROM providers WHERE id = ?`, v).Scan(&exists) != nil || exists == 0 {
				writeErr(w, http.StatusBadRequest, "invalid_rule")
				return
			}
			providerID = v
		}
		if v, ok := bodyInt(b, "min_ram_mb"); ok {
			if v < 0 || v > 1048576 {
				writeErr(w, http.StatusBadRequest, "invalid_rule")
				return
			}
			minRAM = v
		}
		if v, ok := bodyInt(b, "min_cpu"); ok {
			if v < 0 || v > 1024 {
				writeErr(w, http.StatusBadRequest, "invalid_rule")
				return
			}
			minCPU = v
		}
		var maxYear, maxMonth any
		for _, f := range []struct {
			key string
			dst *any
		}{{"max_price_year", &maxYear}, {"max_price_month", &maxMonth}} {
			if v, ok := bodyFloat(b, f.key); ok {
				if v <= 0 || v > 1000000 || math.IsNaN(v) || math.IsInf(v, 0) {
					writeErr(w, http.StatusBadRequest, "invalid_rule")
					return
				}
				*f.dst = v
			}
		}
		var ruleCount int
		if err := db.QueryRow(`SELECT COUNT(*) FROM rule_subscriptions WHERE user_id = ?`, u.ID).Scan(&ruleCount); err == nil && ruleCount >= 20 {
			writeErr(w, http.StatusBadRequest, "too_many_rules")
			return
		}
		res, err := db.Exec(`INSERT INTO rule_subscriptions(user_id, name, provider_id, location, max_price_year, max_price_month, min_ram_mb, min_cpu, keyword)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, u.ID, name, providerID,
			location, maxYear, maxMonth, minRAM, minCPU, keyword)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		id, _ := res.LastInsertId()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

func handleRuleSubscriptionDelete(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/rule-subscriptions/")
	id, err := strconv.ParseInt(strings.Trim(rest, "/"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	res, err := db.Exec(`DELETE FROM rule_subscriptions WHERE user_id = ? AND id = ?`, u.ID, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- admin: probe history + garbage cleanup ----

func handleAdminProbeHistory(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rows, err := db.Query(`SELECT h.id, h.product_id, p.name, h.result, h.locations, h.duration_ms, h.created_at
		FROM probe_history h JOIN products p ON p.id = h.product_id ORDER BY h.id DESC LIMIT 100`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, pid, dur int64
		var name, result, locs, created string
		if err := rows.Scan(&id, &pid, &name, &result, &locs, &dur, &created); err == nil {
			items = append(items, map[string]any{"id": id, "product_id": pid, "product_name": name,
				"result": result, "locations": locs, "duration_ms": dur, "created_at": created})
		}
	}
	// Backoff state summary.
	states := []map[string]any{}
	srows, err := db.Query(`SELECT s.product_id, p.name, s.fail_streak, s.next_probe_at, s.last_result
		FROM product_probe_state s JOIN products p ON p.id = s.product_id WHERE s.fail_streak > 0 ORDER BY s.fail_streak DESC`)
	if err == nil {
		for srows.Next() {
			var pid int64
			var streak int
			var name, next, last string
			if err := srows.Scan(&pid, &name, &streak, &next, &last); err == nil {
				states = append(states, map[string]any{"product_id": pid, "product_name": name,
					"fail_streak": streak, "next_probe_at": next, "last_result": last})
			}
		}
		srows.Close()
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "backoff": states})
}

// garbageProductNames are names the generic scraper invented from page
// chrome (sidebar headings, script names) rather than plan cards.
var garbageProductNames = map[string]bool{
	"index.php actions": true, "actions": true, "shopping cart": true,
	"client area": true, "store": true, "categories": true,
}

// nameFromStoreURL derives a readable name from a WHMCS store product
// slug: .../store/special-promos/1-gb-kvm-vps-special -> "1 GB KVM VPS Special".
func nameFromStoreURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	slug := ""
	if rp := u.Query().Get("rp"); rp != "" {
		parts := strings.Split(strings.Trim(rp, "/"), "/")
		slug = parts[len(parts)-1]
	} else {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		slug = parts[len(parts)-1]
	}
	if slug == "" || slug == "store" || strings.Contains(slug, ".php") {
		return ""
	}
	words := strings.Split(slug, "-")
	for i, wd := range words {
		switch strings.ToLower(wd) {
		case "gb", "mb", "tb", "kvm", "vps", "ssd", "nvme", "amd", "intel", "cpu", "ram", "seo":
			words[i] = strings.ToUpper(wd)
		default:
			if wd != "" {
				words[i] = strings.ToUpper(wd[:1]) + wd[1:]
			}
		}
	}
	return strings.Join(words, " ")
}

// handleAdminCleanupGarbage renames garbage-named products from their
// store URL slug; products with no derivable name are marked delisted
// (kept, never deleted). Conservative by design, because a wrong
// rename/delist hits a legitimate plan:
//   - only exact page-chrome names qualify;
//   - rename requires a /store/ slug (a generic buy URL proves nothing);
//   - delist requires no price and no subscribers;
//   - ?preview=1 (or {"preview":true}) reports without writing;
//   - failed writes are counted as failed, never as success.
func handleAdminCleanupGarbage(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	preview := r.URL.Query().Get("preview") == "1"
	if !preview && r.Body != nil {
		if v, ok := decodeBody(r)["preview"]; ok && string(v) == "true" {
			preview = true
		}
	}
	rows, err := db.Query(`SELECT p.id, p.name, COALESCE(p.buy_url,''), COALESCE(p.source_url,''),
		(p.price_month IS NOT NULL OR p.price_year IS NOT NULL),
		(SELECT COUNT(*) FROM subscriptions s WHERE s.product_id = p.id)
		FROM products p WHERE COALESCE(p.delisted, 0) = 0`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	type row struct {
		id        int64
		name, buy string
		source    string
		hasPrice  bool
		subs      int64
	}
	var all []row
	for rows.Next() {
		var it row
		var priced int
		if err := rows.Scan(&it.id, &it.name, &it.buy, &it.source, &priced, &it.subs); err == nil {
			it.hasPrice = priced != 0
			all = append(all, it)
		}
	}
	rows.Close()
	renamed, delisted, skipped, failed := 0, 0, 0, 0
	items := []map[string]any{}
	for _, it := range all {
		if !garbageProductNames[strings.ToLower(strings.TrimSpace(it.name))] {
			continue
		}
		newName := ""
		for _, u := range []string{it.buy, it.source} {
			if strings.Contains(u, "/store/") {
				if n := nameFromStoreURL(u); n != "" {
					newName = n
					break
				}
			}
		}
		action := "skip"
		if newName != "" {
			action = "rename"
		} else if !it.hasPrice && it.subs == 0 {
			action = "delist"
		}
		items = append(items, map[string]any{"id": it.id, "name": it.name,
			"action": action, "new_name": newName})
		if preview {
			switch action {
			case "rename":
				renamed++
			case "delist":
				delisted++
			default:
				skipped++
			}
			continue
		}
		var res interface{ RowsAffected() (int64, error) }
		var err error
		switch action {
		case "rename":
			res, err = db.Exec(`UPDATE products SET name = ?, updated_at = datetime('now') WHERE id = ?`, newName, it.id)
		case "delist":
			res, err = db.Exec(`UPDATE products SET delisted = 1, updated_at = datetime('now') WHERE id = ?`, it.id)
		default:
			skipped++
			continue
		}
		if err != nil {
			log.Printf("[cleanup-garbage] product %d %s failed: %v", it.id, action, err)
			failed++
			continue
		}
		if n, _ := res.RowsAffected(); n == 0 {
			failed++
			continue
		}
		if action == "rename" {
			renamed++
		} else {
			delisted++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": failed == 0, "preview": preview,
		"renamed": renamed, "delisted": delisted, "skipped": skipped,
		"failed": failed, "items": items})
}
