package main

// Second backend batch:
//   - duplicate merge by stable buy-URL identity (WHMCS pid)
//   - price history recording
//   - daily auto-backup (keep 7) + daily rescrape of known source
//     pages, updating prices/stock and notifying on price drops

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var buyPidRe = regexp.MustCompile(`[?&]pid=(\d+)`)

// buyIdentity is the stable key for a plan: provider + WHMCS pid from
// the buy URL when present, else the full buy URL.
func buyIdentity(providerID int64, buyURL string) string {
	if buyURL == "" {
		return ""
	}
	if m := buyPidRe.FindStringSubmatch(buyURL); m != nil {
		host := hostOf(buyURL)
		return fmt.Sprintf("%d|%s|pid=%s", providerID, host, m[1])
	}
	return "" // shared order-page URL is not a plan identity (Rabisu)
}

// sameBuyIdentity reports whether two buy URLs identify the same
// plan. Empty identity (shared order page, no pid) never matches:
// comparing "" == "" made every Rabisu plan match the first row in
// rescrapeKnownSources, so each plan's price overwrote Aydın VPS x4
// in turn and it ended up showing x32's $20.99 instead of $2.99.
func sameBuyIdentity(providerID int64, a, b string) bool {
	ia := buyIdentity(providerID, a)
	return ia != "" && ia == buyIdentity(providerID, b)
}

// dedupeProductsByBuyURL merges rows that are the same plan imported
// through different entry points (same buy identity): keeps the most
// complete row, fills its gaps from the duplicates, moves
// subscriptions, deletes the rest. Returns merged-away count.
func dedupeProductsByBuyURL() int {
	rows, err := db.Query(`SELECT id, provider_id, COALESCE(buy_url,''),
		(cpu IS NOT NULL)+(ram_mb IS NOT NULL)+(storage_gb IS NOT NULL)+
		(traffic_gb IS NOT NULL)+(price_month IS NOT NULL)+(price_year IS NOT NULL)+
		(locations IS NOT NULL AND locations != '[]') AS completeness
		FROM products WHERE buy_url IS NOT NULL AND buy_url != '' ORDER BY COALESCE(delisted,0) ASC, completeness DESC, id ASC`)
	if err != nil {
		return 0
	}
	type row struct {
		id, providerID int64
		buy            string
		score          int
	}
	groups := map[string][]row{}
	order := []string{}
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.providerID, &r.buy, &r.score); err != nil {
			continue
		}
		k := buyIdentity(r.providerID, r.buy)
		if k == "" {
			continue
		}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	rows.Close()
	merged := 0
	for _, k := range order {
		g := groups[k]
		if len(g) < 2 {
			continue
		}
		keep := g[0]
		for _, dup := range g[1:] {
			// One transaction per duplicate: a half-merged row
			// (gaps filled but duplicate alive, or subscriptions
			// moved but history cascade-deleted) is worse than
			// leaving the duplicate for the next daily run.
			tx, err := db.Begin()
			if err != nil {
				log.Printf("[dedupe] begin merge %d->%d: %v", dup.id, keep.id, err)
				continue
			}
			stmts := []struct {
				q    string
				args []any
			}{
				// Fill gaps on the keeper from the duplicate.
				{`UPDATE products SET
					cpu=COALESCE(cpu,(SELECT cpu FROM products WHERE id=?)),
					ram_mb=COALESCE(ram_mb,(SELECT ram_mb FROM products WHERE id=?)),
					storage_gb=COALESCE(storage_gb,(SELECT storage_gb FROM products WHERE id=?)),
					traffic_gb=COALESCE(traffic_gb,(SELECT traffic_gb FROM products WHERE id=?)),
					price_month=COALESCE(price_month,(SELECT price_month FROM products WHERE id=?)),
					price_year=COALESCE(price_year,(SELECT price_year FROM products WHERE id=?)),
					locations=CASE WHEN locations IS NULL OR locations='[]'
						THEN (SELECT locations FROM products WHERE id=?) ELSE locations END
					WHERE id=?`,
					[]any{dup.id, dup.id, dup.id, dup.id, dup.id, dup.id, dup.id, keep.id}},
				{`UPDATE OR IGNORE subscriptions SET product_id=? WHERE product_id=?`, []any{keep.id, dup.id}},
				{`DELETE FROM subscriptions WHERE product_id=?`, []any{dup.id}},
				{`UPDATE price_history SET product_id=? WHERE product_id=?`, []any{keep.id, dup.id}},
				// History must move, not cascade-delete with the dup.
				{`UPDATE notifications SET product_id=? WHERE product_id=?`, []any{keep.id, dup.id}},
				{`UPDATE stock_events SET product_id=? WHERE product_id=?`, []any{keep.id, dup.id}},
				{`UPDATE probe_history SET product_id=? WHERE product_id=?`, []any{keep.id, dup.id}},
				{`UPDATE notify_retry_queue SET product_id=? WHERE product_id=?`, []any{keep.id, dup.id}},
				{`DELETE FROM product_probe_state WHERE product_id=?`, []any{dup.id}},
				{`DELETE FROM products WHERE id=?`, []any{dup.id}},
			}
			failed := false
			for _, st := range stmts {
				if _, err := tx.Exec(st.q, st.args...); err != nil {
					log.Printf("[dedupe] merge %d->%d failed, rolling back: %v", dup.id, keep.id, err)
					failed = true
					break
				}
			}
			if failed {
				_ = tx.Rollback()
				continue
			}
			if err := tx.Commit(); err != nil {
				log.Printf("[dedupe] commit merge %d->%d: %v", dup.id, keep.id, err)
				continue
			}
			merged++
		}
	}
	if merged > 0 {
		log.Printf("[dedupe] merged %d duplicate product row(s) by buy identity", merged)
	}
	return merged
}

func recordPriceHistory(productID int64, month, year *float64) {
	if month == nil && year == nil {
		return
	}
	var lastMonth, lastYear *float64
	err := db.QueryRow(`SELECT price_month, price_year FROM price_history
		WHERE product_id=? ORDER BY id DESC LIMIT 1`, productID).Scan(&lastMonth, &lastYear)
	if err == nil && floatPtrEq(lastMonth, month) && floatPtrEq(lastYear, year) {
		return
	}
	if _, err := db.Exec(`INSERT INTO price_history(product_id, price_month, price_year) VALUES (?,?,?)`,
		productID, nullFloat64(month), nullFloat64(year)); err != nil {
		log.Printf("[price-history] product %d: %v", productID, err)
	}
}

// dailyMaintenanceLoop: once a day, back up the DB (keep 7) and
// rescrape every distinct source page products came from, updating
// prices/stock; a price drop notifies that product's subscribers.
func dailyMaintenanceLoop() {
	// First run shortly after startup so a fresh deploy proves the
	// path, then every 24h.
	time.Sleep(2 * time.Minute)
	for {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("[daily] maintenance panic: %v", rec)
				}
			}()
			autoBackup()
			dedupeProductsByBuyURL()
			ensureProviderLogos()
			rescrapeKnownSources()
		}()
		// Next run at 03:00 project timezone.
		now := projectNow()
		next := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, now.Location())
		if !next.After(now) {
			next = next.AddDate(0, 0, 1)
		}
		time.Sleep(time.Until(next))
	}
}

func autoBackup() {
	dir := filepath.Join(filepath.Dir(dbFilePath), "backups")
	if dbFilePath == "" {
		dir = filepath.Join("data", "backups")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	name := filepath.Join(dir, "nodeatlas-"+projectNow().Format("20060102")+".db")
	if _, err := os.Stat(name); err == nil {
		return
	}
	if _, err := db.Exec(`VACUUM INTO ?`, name); err != nil {
		log.Printf("[backup] auto backup failed: %v", err)
		return
	}
	entries, _ := os.ReadDir(dir)
	var files []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".db") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	for len(files) > 7 {
		_ = os.Remove(filepath.Join(dir, files[0]))
		files = files[1:]
	}
	log.Printf("[backup] auto backup %s (kept %d)", name, len(files))
}

func rescrapeKnownSources() {
	rows, err := db.Query(`SELECT DISTINCT provider_id, source_url FROM products
		WHERE source_url IS NOT NULL AND source_url != '' AND delisted = 0`)
	if err != nil {
		return
	}
	type src struct {
		providerID int64
		url        string
	}
	var sources []src
	for rows.Next() {
		var s src
		if err := rows.Scan(&s.providerID, &s.url); err == nil {
			sources = append(sources, s)
		}
	}
	rows.Close()
	updated, drops := 0, 0
	adapterDone := map[string]bool{}
	for _, s := range sources {
		// Provider adapters return the provider's whole catalog in
		// one call; running one per stored source URL would refetch
		// the same pages for every product row.
		if adapterForURL(s.url) != nil {
			host := hostOf(s.url)
			if adapterDone[host] {
				continue
			}
			adapterDone[host] = true
		}
		rules := defaultSeedRules()
		if rs, rerr := loadRulesForScrape(s.providerID); rerr == nil {
			rules = rs
		}
		res, err := scrapeWithAdapters(s.url, nil, rules)
		if err != nil || res == nil {
			if err != nil {
				log.Printf("[rescrape] %s: %v", s.url, err)
			}
			continue
		}
		for _, p := range res.Products {
			buy := ""
			if p.BuyURL != nil {
				buy = *p.BuyURL
			}
			var id int64
			var oldMonth, oldYear *float64
			// Match by buy identity first, then provider+name.
			found := false
			if buy != "" {
				prows, qerr := db.Query(`SELECT id, price_month, price_year, COALESCE(buy_url,'') FROM products WHERE provider_id=?`, s.providerID)
				if qerr == nil {
					for prows.Next() {
						var pid int64
						var pm, py *float64
						var pb string
						if prows.Scan(&pid, &pm, &py, &pb) == nil &&
							sameBuyIdentity(s.providerID, pb, buy) {
							id, oldMonth, oldYear, found = pid, pm, py, true
							break
						}
					}
					prows.Close()
				}
			}
			if !found {
				err := db.QueryRow(`SELECT id, price_month, price_year FROM products
					WHERE provider_id=? AND name=?`, s.providerID, p.Name).
					Scan(&id, &oldMonth, &oldYear)
				if err != nil {
					continue
				}
			}
			// A price the rescrape failed to parse (nil) never
			// overwrites a known price with NULL; only a parsed
			// price that differs counts as a change.
			monthChanged := p.PriceMonth != nil && !floatPtrEq(oldMonth, p.PriceMonth)
			yearChanged := p.PriceYear != nil && !floatPtrEq(oldYear, p.PriceYear)
			if monthChanged || yearChanged {
				effMonth, effYear := oldMonth, oldYear
				if p.PriceMonth != nil {
					effMonth = p.PriceMonth
				}
				if p.PriceYear != nil {
					effYear = p.PriceYear
				}
				stock := ""
				if p.Stock == "in" || p.Stock == "out" {
					stock = p.Stock
				}
				if _, err := db.Exec(`UPDATE products SET
					price_month=COALESCE(?, price_month), price_year=COALESCE(?, price_year),
					stock=CASE WHEN ? != '' THEN ? ELSE stock END, updated_at=datetime('now')
					WHERE id=?`, nullFloat64(p.PriceMonth), nullFloat64(p.PriceYear),
					stock, stock, id); err != nil {
					log.Printf("[rescrape] update product %d: %v", id, err)
					continue
				}
				recordPriceHistory(id, effMonth, effYear)
				updated++
				dropped := (oldMonth != nil && p.PriceMonth != nil && *p.PriceMonth < *oldMonth) ||
					(oldYear != nil && p.PriceYear != nil && *p.PriceYear < *oldYear)
				if dropped {
					drops++
					notifyPriceDrop(id, oldMonth, oldYear, effMonth, effYear)
				}
			}
		}
	}
	if updated > 0 {
		log.Printf("[rescrape] %d source page(s), %d price update(s), %d drop(s)", len(sources), updated, drops)
	}
}

func notifyPriceDrop(productID int64, oldMonth, oldYear, newMonth, newYear *float64) {
	rows, err := db.Query(`SELECT `+productCols+` FROM products p WHERE p.id=?`, productID)
	if err != nil {
		return
	}
	var prod *productJSON
	if rows.Next() {
		prod, _ = scanProductRow(rows)
	}
	rows.Close()
	if prod == nil {
		return
	}
	priceStr := func(m, y *float64) string {
		if m != nil {
			return fmt.Sprintf("$%.2f/mo", *m)
		}
		if y != nil {
			return fmt.Sprintf("$%.2f/yr", *y)
		}
		return "?"
	}
	msg := fmt.Sprintf("📉 降价：%s\n%s → %s", prod.Name,
		priceStr(oldMonth, oldYear), priceStr(newMonth, newYear))
	if cfg := productConfigLines(prod); cfg != "" {
		msg += "\n商品配置\n" + cfg
	}
	msg += "\n时间：" + projectNow().Format("2006-01-02 15:04:05") + " (" + projectTimezone() + ")"
	if prod.BuyURL != nil && *prod.BuyURL != "" {
		msg += "\n订购链接：" + *prod.BuyURL
	}
	urows, err := db.Query(`SELECT u.id, COALESCE(u.tg_chat_id,'') FROM subscriptions s
		JOIN users u ON u.id = s.user_id WHERE s.product_id=?`, productID)
	if err != nil {
		return
	}
	type target struct {
		id     int64
		chatID string
	}
	var targets []target
	for urows.Next() {
		var t target
		if urows.Scan(&t.id, &t.chatID) == nil {
			targets = append(targets, t)
		}
	}
	urows.Close()
	for _, t := range targets {
		status := "pending_link"
		if t.chatID != "" && tgToken() != "" {
			if err := sendTelegram(t.chatID, msg); err != nil {
				status = "failed"
				enqueueNotifyRetry(t.id, productID, "telegram", msg)
			} else {
				status = "sent"
			}
		}
		_, _ = db.Exec(`INSERT INTO notifications(user_id, product_id, channel, status, message)
			VALUES (?, ?, 'telegram', ?, ?)`, t.id, productID, status, msg)
	}
}
