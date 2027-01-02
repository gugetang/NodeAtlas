package main

// Offer ingest webhook: POST /api/ingest/webhook (generic, any site)
// and POST /api/ingest/let (LowEndTalk bot, same payload).
//
// The sender provides the token; the receiver (this site) is
// configured with the sender domain + token in the admin settings
// (let_domain / let_ingest_token, env LET_INGEST_TOKEN wins). Auth is
// the shared token in X-Ingest-Token / X-Webhook-Token /
// Authorization: Bearer; when no token is configured every request
// is rejected. Each offer upserts a provider (by merchant name /
// buy-url domain) and a product (by source_url, else buy_url +
// product_name) and appends a let_offer row to stock_events so it
// shows in the 实时优惠 stream next to restock events. source names
// the sending site; source_id is idempotent per source: a repeat
// updates the product fields but never creates a second event.

import (
	"bufio"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// flexStr accepts a JSON string or number (the LET side may send
// cpu/price as either).
type flexStr string

func (f *flexStr) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*f = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = flexStr(strings.TrimSpace(s))
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*f = flexStr(n.String())
		return nil
	}
	*f = ""
	return nil
}

func (f flexStr) String() string { return strings.TrimSpace(string(f)) }

type letOffer struct {
	Source         flexStr `json:"source"`
	SourceName     flexStr `json:"source_name"`
	SourceID       flexStr `json:"source_id"`
	Title          flexStr `json:"title"`
	Merchant       flexStr `json:"merchant"`
	ProductName    flexStr `json:"product_name"`
	CPU            flexStr `json:"cpu"`
	Memory         flexStr `json:"memory"`
	Disk           flexStr `json:"disk"`
	Bandwidth      flexStr `json:"bandwidth"`
	Traffic        flexStr `json:"traffic"`
	Location       flexStr `json:"location"`
	Price          flexStr `json:"price"`
	PricePeriod    flexStr `json:"price_period"`
	Currency       flexStr `json:"currency"`
	Coupon         flexStr `json:"coupon"`
	BuyURL         flexStr `json:"buy_url"`
	SourceURL      flexStr `json:"source_url"`
	Virtualization flexStr `json:"virtualization"`
	// IP counts: pointer so unknown (absent) never overwrites, explicit 0 clears.
	IPv4 *int64 `json:"ipv4"`
	IPv6 *int64 `json:"ipv6"`
	RawText        flexStr `json:"raw_text"`
	PublishedAt    flexStr `json:"published_at"`
}

// letIngestToken resolves the shared token: env wins over the admin
// setting. A setting saved through the admin API may be JSON-quoted.
func letIngestToken() string {
	if v := strings.TrimSpace(os.Getenv("LET_INGEST_TOKEN")); v != "" {
		return v
	}
	if v, ok := getSettingString("let_ingest_token"); ok {
		v = strings.TrimSpace(v)
		var s string
		if err := json.Unmarshal([]byte(v), &s); err == nil {
			v = strings.TrimSpace(s)
		}
		return v
	}
	return ""
}

func handleIngestLET(w http.ResponseWriter, r *http.Request) {
	handleIngestOffer(w, r, "LowEndTalk")
}

// handleIngestWebhook is the generic endpoint: any site holding the
// token can push offers with the same JSON payload; "source" names
// the sending site (defaults to the source_url host).
func handleIngestWebhook(w http.ResponseWriter, r *http.Request) {
	handleIngestOffer(w, r, "")
}

func handleIngestOffer(w http.ResponseWriter, r *http.Request, defaultSource string) {
	want := letIngestToken()
	if want == "" {
		writeErr(w, http.StatusUnauthorized, "ingest_not_configured")
		return
	}
	got := strings.TrimSpace(r.Header.Get("X-Ingest-Token"))
	if got == "" {
		got = strings.TrimSpace(r.Header.Get("X-Webhook-Token"))
	}
	if got == "" {
		if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			got = strings.TrimSpace(auth[7:])
		}
	}
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_body")
		return
	}
	var offer letOffer
	if err := json.Unmarshal(body, &offer); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_json")
		return
	}
	if offer.SourceID.String() == "" {
		writeErr(w, http.StatusBadRequest, "source_id_required")
		return
	}
	if offer.ProductName.String() == "" && offer.Title.String() == "" {
		writeErr(w, http.StatusBadRequest, "product_name_required")
		return
	}
	if offer.Merchant.String() == "" && offer.BuyURL.String() == "" {
		writeErr(w, http.StatusBadRequest, "merchant_required")
		return
	}
	source := offer.Source.String()
	if source == "" {
		source = offer.SourceName.String()
	}
	if source == "" {
		source = defaultSource
	}
	if source == "" {
		source = urlHost(cleanHTTPURL(offer.SourceURL.String()))
	}
	if source == "" {
		source = "Webhook"
	}
	offer.Source = flexStr(source)
	// Namespace generic-webhook ids per source so two sites pushing
	// the same source_id never collide; the LET endpoint keeps its
	// historical ids untouched.
	if defaultSource == "" {
		prefix := "webhook:" + slugify(source) + ":"
		if !strings.HasPrefix(offer.SourceID.String(), prefix) {
			offer.SourceID = flexStr(prefix + offer.SourceID.String())
		}
	}
	res, err := ingestLETOffer(&offer, body)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	res["source"] = source
	writeJSON(w, http.StatusOK, res)
}

// ---- parsing helpers ----

var firstNumberRe = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)

func parseFirstFloat(s string) (float64, bool) {
	m := firstNumberRe.FindString(strings.ReplaceAll(s, ",", ""))
	if m == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(m, 64)
	return f, err == nil
}

// parseSizeGB parses "40 GB NVMe" / "1 TB" / "512 MB" into GB.
func parseSizeGB(s string) (float64, bool) {
	f, ok := parseFirstFloat(s)
	if !ok {
		return 0, false
	}
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "tb"):
		return f * 1024, true
	case strings.Contains(low, "mb"):
		return f / 1024, true
	case strings.Contains(low, "kb"):
		return f / 1024 / 1024, true
	default: // GB or bare number
		return f, true
	}
}

// parseRAMMB parses "2 GB RAM" / "2048 MB" / "512MB" / bare "2".
func parseRAMMB(s string) (int64, bool) {
	f, ok := parseFirstFloat(s)
	if !ok {
		return 0, false
	}
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "tb"):
		return int64(math.Round(f * 1024 * 1024)), true
	case strings.Contains(low, "gb"):
		return int64(math.Round(f * 1024)), true
	case strings.Contains(low, "mb"):
		return int64(math.Round(f)), true
	default:
		if f >= 256 { // bare large number is MB
			return int64(math.Round(f)), true
		}
		return int64(math.Round(f * 1024)), true
	}
}

func parseCPUCores(s string) (int64, bool) {
	f, ok := parseFirstFloat(s)
	if !ok || f <= 0 {
		return 0, false
	}
	return int64(math.Round(f)), true
}

// normalizePeriod maps free-form billing periods to a canonical label
// plus the month/year price columns (quarterly etc. become a monthly
// equivalent, matching the scraper; the original price/period is kept
// in original_* for display).
func normalizePeriod(raw string, price float64) (label string, priceMonth, priceYear *float64) {
	low := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case low == "":
		return "", nil, nil
	case strings.Contains(low, "one") || strings.Contains(low, "once") ||
		strings.Contains(low, "lifetime") || strings.Contains(low, "一次性") ||
		strings.Contains(low, "终身"):
		return "one-time", nil, nil
	case strings.Contains(low, "semi") || strings.Contains(low, "半年") ||
		strings.Contains(low, "6 month") || strings.Contains(low, "6month"):
		m := price / 6
		return "semiannual", &m, nil
	case strings.Contains(low, "quarter") || strings.Contains(low, "季") ||
		strings.Contains(low, "3 month") || strings.Contains(low, "3month"):
		m := price / 3
		return "quarter", &m, nil
	case strings.Contains(low, "bienn") || strings.Contains(low, "2 year") ||
		strings.Contains(low, "2year") || strings.Contains(low, "两年") ||
		strings.Contains(low, "2 年"):
		y := price / 2
		return "biennial", nil, &y
	case strings.Contains(low, "trienn") || strings.Contains(low, "3 year") ||
		strings.Contains(low, "3year") || strings.Contains(low, "三年"):
		y := price / 3
		return "triennial", nil, &y
	case strings.Contains(low, "year") || strings.Contains(low, "annual") ||
		strings.Contains(low, "yr") || strings.Contains(low, "年"):
		y := price
		return "year", nil, &y
	case strings.Contains(low, "week") || strings.Contains(low, "周"):
		m := price * 52 / 12
		return "week", &m, nil
	case strings.Contains(low, "month") || strings.Contains(low, "mo") ||
		strings.Contains(low, "月"):
		m := price
		return "month", &m, nil
	default:
		return low, nil, nil
	}
}

func normalizeCurrency(raw, price string) string {
	c := strings.ToUpper(strings.TrimSpace(raw))
	switch {
	case strings.Contains(c, "USD") || c == "$" || strings.Contains(price, "$"):
		if c == "" || strings.Contains(c, "USD") || c == "$" {
			return "USD"
		}
	}
	switch {
	case strings.Contains(c, "EUR") || strings.Contains(c, "€") || strings.Contains(price, "€"):
		return "EUR"
	case strings.Contains(c, "GBP") || strings.Contains(c, "£") || strings.Contains(price, "£"):
		return "GBP"
	case strings.Contains(c, "CNY") || strings.Contains(c, "RMB") || strings.Contains(c, "¥"):
		return "CNY"
	case len(c) == 3:
		return c
	default:
		return "USD"
	}
}

func urlHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func cleanHTTPURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return raw
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

func normName(s string) string {
	return nonAlnumRe.ReplaceAllString(strings.ToLower(s), "")
}

// parsePublishedAt returns a SQLite UTC datetime string, or "".
func parsePublishedAt(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{
		time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05",
		"2006-01-02 15:04", "2006-01-02",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			if t.After(time.Now().Add(time.Hour)) {
				t = time.Now()
			}
			return t.UTC().Format("2006-01-02 15:04:05")
		}
	}
	// Unix seconds / milliseconds.
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
		if n > 1e12 {
			n /= 1000
		}
		return time.Unix(n, 0).UTC().Format("2006-01-02 15:04:05")
	}
	return ""
}

func letLocations(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := regexp.MustCompile(`\s*(?:/|;|、|\|)\s*`).Split(raw, -1)
	out := []string{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		p = canonicalizeLocation(p)
		dup := false
		for _, x := range out {
			if x == p {
				dup = true
			}
		}
		if !dup {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ---- upsert ----

// letProbeAsync gates the immediate post-ingest probe (tests off).
var letProbeAsync = true

func ingestLETOffer(o *letOffer, rawBody []byte) (map[string]any, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	sourceID := o.SourceID.String()
	buyURL := cleanHTTPURL(o.BuyURL.String())
	if isNonOrderURL(buyURL) {
		buyURL = "" // BGP/LG 类不是购买链接，不作探针目标
	}
	sourceURL := cleanHTTPURL(o.SourceURL.String())
	name := o.ProductName.String()
	if name == "" {
		name = o.Title.String()
	}
	published := parsePublishedAt(o.PublishedAt.String())

	// Idempotency: a known source_id reuses its product/event.
	var dupProductID, dupProviderID, dupEventID int64
	duplicate := false
	err = tx.QueryRow(`SELECT product_id, provider_id, event_id FROM let_ingests WHERE source_id = ?`,
		sourceID).Scan(&dupProductID, &dupProviderID, &dupEventID)
	if err == nil {
		duplicate = true
	} else if err != sql.ErrNoRows {
		return nil, err
	}

	providerID := dupProviderID
	providerCreated := false
	if providerID == 0 {
		providerID, providerCreated, err = findOrCreateLETProvider(tx, o.Merchant.String(), buyURL)
		if err != nil {
			return nil, err
		}
	}

	// Products the provider already had before this push: a LET
	// push that creates the provider, or lands its first product,
	// marks it LET-new so a blocked first probe reminds the admin
	// with merchant/product context (see let_block_notify.go).
	var existingProducts int
	_ = tx.QueryRow(`SELECT COUNT(*) FROM products WHERE provider_id = ?`, providerID).Scan(&existingProducts)

	productID := dupProductID
	productCreated := false
	if productID == 0 {
		productID, err = findLETProduct(tx, providerID, sourceURL, buyURL, name)
		if err != nil {
			return nil, err
		}
		if productID == 0 {
			productID, err = createLETProduct(tx, providerID, name, sourceID, published)
			if err != nil {
				return nil, err
			}
			productCreated = true
		}
	}

	if err := updateLETProduct(tx, productID, o, name, buyURL, sourceURL, !duplicate); err != nil {
		return nil, err
	}
	if providerCreated || (productCreated && existingProducts == 0) {
		_, _ = tx.Exec(`UPDATE providers SET let_new_at = datetime('now')
			WHERE id = ? AND COALESCE(let_new_at, '') = ''`, providerID)
	}

	eventID := dupEventID
	if !duplicate {
		detail := o.Title.String()
		if detail == name {
			detail = ""
		}
		if o.Coupon.String() != "" {
			if detail != "" {
				detail += " · "
			}
			detail += "优惠码 " + o.Coupon.String()
		}
		// A pushed offer starts in stock (even without a buy
		// link); the probe lanes then re-judge it from its buy
		// link with the strict LET verdict (probeLETOfferStock).
		stock := "in"
		locs := letLocations(o.Location.String())
		var res sql.Result
		if published != "" {
			res, err = tx.Exec(`INSERT INTO stock_events(product_id, provider_id, event_type,
				prev_stock, new_stock, locations, detail, created_at)
				VALUES (?, ?, 'let_offer', '', ?, ?, ?, ?)`,
				productID, providerID, stock, toJSONStr(locs), detail, published)
		} else {
			res, err = tx.Exec(`INSERT INTO stock_events(product_id, provider_id, event_type,
				prev_stock, new_stock, locations, detail)
				VALUES (?, ?, 'let_offer', '', ?, ?, ?)`,
				productID, providerID, stock, toJSONStr(locs), detail)
		}
		if err != nil {
			return nil, err
		}
		eventID, _ = res.LastInsertId()
		if _, err := tx.Exec(`INSERT INTO let_ingests(source_id, product_id, provider_id, event_id, payload, source)
			VALUES (?, ?, ?, ?, ?, ?)`, sourceID, productID, providerID, eventID, string(rawBody), o.Source.String()); err != nil {
			return nil, err
		}
	} else {
		_, _ = tx.Exec(`UPDATE let_ingests SET payload = ?, source = ?, updated_at = datetime('now') WHERE source_id = ?`,
			string(rawBody), o.Source.String(), sourceID)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	// Fresh push/reply update reset stock to in; queue an immediate
	// buy-link probe to confirm (strict verdict, keeps in when
	// undetermined). Async: ingest must not wait on merchant pages.
	if buyURL != "" && letProbeAsync {
		go func(id int64) {
			defer func() { _ = recover() }()
			clearProbeBackoff(id)
			if p, err := getProductRowByID(id); err == nil && p != nil {
				applyStockProbe(p)
			}
		}(productID)
	}
	return map[string]any{
		"ok": true, "duplicate": duplicate,
		"provider_id": providerID, "provider_created": providerCreated,
		"product_id": productID, "product_created": productCreated,
		"event_id": eventID,
	}, nil
}

func findOrCreateLETProvider(tx *sql.Tx, merchant, buyURL string) (int64, bool, error) {
	host := urlHost(buyURL)
	rows, err := tx.Query(`SELECT id, name, slug, COALESCE(website,'') FROM providers`)
	if err != nil {
		return 0, false, err
	}
	type prov struct {
		id             int64
		name, slug, ws string
	}
	var provs []prov
	for rows.Next() {
		var p prov
		if err := rows.Scan(&p.id, &p.name, &p.slug, &p.ws); err == nil {
			provs = append(provs, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, false, err
	}

	merchant = strings.TrimSpace(merchant)
	if merchant != "" {
		for _, p := range provs {
			if strings.EqualFold(p.name, merchant) || p.slug == slugify(merchant) {
				return p.id, false, nil
			}
		}
	}
	if host != "" {
		for _, p := range provs {
			if urlHost(p.ws) == host {
				return p.id, false, nil
			}
		}
	}
	if merchant != "" {
		nm := normName(merchant)
		if len(nm) >= 4 {
			for _, p := range provs {
				np := normName(p.name)
				if len(np) >= 4 && (strings.Contains(nm, np) || strings.Contains(np, nm)) {
					return p.id, false, nil
				}
			}
		}
	}

	name := merchant
	if name == "" {
		name = host
	}
	website := ""
	if host != "" {
		website = "https://" + host
	}
	slug := slugify(name)
	for i := 2; ; i++ {
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM providers WHERE slug = ?`, slug).Scan(&n); err != nil {
			return 0, false, err
		}
		if n == 0 {
			break
		}
		slug = slugify(name) + "-" + strconv.Itoa(i)
	}
	res, err := tx.Exec(`INSERT INTO providers(name, slug, website, description, verified, is_default)
		VALUES (?, ?, ?, ?, 0, 0)`, name, slug, website, "LowEndTalk 优惠帖收录")
	if err != nil {
		return 0, false, err
	}
	id, _ := res.LastInsertId()
	return id, true, nil
}

func findLETProduct(tx *sql.Tx, providerID int64, sourceURL, buyURL, name string) (int64, error) {
	if sourceURL != "" {
		var id int64
		err := tx.QueryRow(`SELECT id FROM products WHERE source_url = ? ORDER BY id LIMIT 1`,
			sourceURL).Scan(&id)
		if err == nil {
			return id, nil
		} else if err != sql.ErrNoRows {
			return 0, err
		}
	}
	if buyURL != "" && name != "" {
		var id int64
		err := tx.QueryRow(`SELECT id FROM products
			WHERE provider_id = ? AND buy_url = ? AND lower(name) = lower(?)
			ORDER BY id LIMIT 1`, providerID, buyURL, name).Scan(&id)
		if err == nil {
			return id, nil
		} else if err != sql.ErrNoRows {
			return 0, err
		}
	}
	return 0, nil
}

func createLETProduct(tx *sql.Tx, providerID int64, name, sourceID, published string) (int64, error) {
	slug := slugify(name) + "-let-" + slugify(sourceID)
	if len(slug) > 120 {
		slug = slug[:120]
	}
	var res sql.Result
	var err error
	if published != "" {
		res, err = tx.Exec(`INSERT INTO products(provider_id, name, slug, locations, currency,
			stock, delisted, tags, created_at, updated_at)
			VALUES (?, ?, ?, '[]', 'USD', 'in', 0, '["LET"]', ?, ?)`,
			providerID, name, slug, published, published)
	} else {
		res, err = tx.Exec(`INSERT INTO products(provider_id, name, slug, locations, currency,
			stock, delisted, tags) VALUES (?, ?, ?, '[]', 'USD', 'in', 0, '["LET"]')`,
			providerID, name, slug)
	}
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// updateLETProduct writes every field the payload actually carries;
// absent fields keep their stored values. Stock resets to "in" on
// every push (new post or author-reply update = live offer; the
// probe re-checks right after); fresh=true (new source_id) also
// clears the delisted flag — a new LET post means the offer is
// live again.
func updateLETProduct(tx *sql.Tx, productID int64, o *letOffer, name, buyURL, sourceURL string, fresh bool) error {
	sets := []string{"updated_at = datetime('now')"}
	args := []any{}
	add := func(col string, v any) {
		sets = append(sets, col+" = ?")
		args = append(args, v)
	}
	if name != "" {
		add("name", name)
	}
	if buyURL != "" {
		add("buy_url", buyURL)
	} else if isNonOrderURL(o.BuyURL.String()) {
		sets = append(sets, "buy_url = NULL") // 推来的是 BGP/LG 链接：清掉存量错误购买链接
	}
	if sourceURL != "" {
		add("source_url", sourceURL)
	}
	if v, ok := parseCPUCores(o.CPU.String()); ok {
		add("cpu", v)
	}
	if v, ok := parseRAMMB(o.Memory.String()); ok {
		add("ram_mb", v)
	}
	if v, ok := parseSizeGB(o.Disk.String()); ok {
		add("storage_gb", v)
		low := strings.ToLower(o.Disk.String())
		switch {
		case strings.Contains(low, "nvme"):
			add("disk_type", "NVMe")
		case strings.Contains(low, "ssd"):
			add("disk_type", "SSD")
		case strings.Contains(low, "hdd"):
			add("disk_type", "HDD")
		}
	}
	if bw := o.Bandwidth.String(); bw != "" {
		add("port_speed", bw)
	}
	if tr := o.Traffic.String(); tr != "" {
		low := strings.ToLower(tr)
		if strings.Contains(low, "unlimited") || strings.Contains(low, "unmetered") ||
			strings.Contains(tr, "不限") || strings.Contains(tr, "无限") {
			add("traffic_unlimited", 1)
		} else if v, ok := parseSizeGB(tr); ok {
			add("traffic_gb", v)
			add("traffic_unlimited", 0)
		}
	}
	if locs := letLocations(o.Location.String()); locs != nil {
		add("locations", toJSONStr(locs))
	}
	if price, ok := parseFirstFloat(o.Price.String()); ok && price > 0 {
		cur := normalizeCurrency(o.Currency.String(), o.Price.String())
		label, pm, py := normalizePeriod(o.PricePeriod.String(), price)
		if label == "" { // period unknown: treat as monthly, the LET norm
			label = "month"
			pm = &price
		}
		add("currency", cur)
		add("original_price", price)
		add("original_currency", cur)
		add("original_period", label)
		// Only the actual cycle is displayed; clear the other column
		// so a stale scraped price never shows next to the LET price.
		if pm != nil {
			add("price_month", *pm)
		} else {
			sets = append(sets, "price_month = NULL")
		}
		if py != nil {
			add("price_year", *py)
		} else {
			sets = append(sets, "price_year = NULL")
		}
	}
	if o.Coupon.String() != "" {
		add("promo_code", o.Coupon.String())
	}
	if o.Virtualization.String() != "" {
		add("virtualization", o.Virtualization.String())
	}
	if o.IPv4 != nil {
		add("ipv4", *o.IPv4)
	}
	if o.IPv6 != nil {
		add("ipv6", *o.IPv6)
	}
	// Every push (new post or author-reply update) means the offer
	// is live: reset stock to "in", buy link or not. The probe
	// lanes re-judge from the buy link afterwards (strict verdict:
	// only definitive sold-out evidence flips it back to out).
	add("stock", "in")
	if fresh {
		sets = append(sets, "delisted = 0")
	}
	// Merge the LET tag without dropping existing tags.
	var tagsRaw string
	if err := tx.QueryRow(`SELECT COALESCE(tags,'[]') FROM products WHERE id = ?`, productID).Scan(&tagsRaw); err == nil {
		tags := jsonStrSlice(tagsRaw)
		found := false
		for _, t := range tags {
			if strings.EqualFold(t, "LET") {
				found = true
			}
		}
		if !found {
			add("tags", toJSONStr(append(tags, "LET")))
		}
	}
	args = append(args, productID)
	_, err := tx.Exec(`UPDATE products SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...)
	return err
}

// isLETOfferProduct reports whether a product came from the LET
// offer feed (tagged LET at ingest). Such products enter the probe
// lanes like monitored plans, but only their buy link is probed
// (never the LET post) and with the strict LET verdict.
func isLETOfferProduct(p *productJSON) bool {
	for _, t := range p.Tags {
		if strings.EqualFold(strings.TrimSpace(t), "LET") {
			return true
		}
	}
	return false
}

// ---- realtime push from the sender (LET) ----
//
// The sender provides the token; this site is configured with the
// sender domain + token (let_domain / let_ingest_token) and keeps a
// long-lived connection to GET {domain}/api/offers/stream?since=<seq>.
// The sender pushes each extracted offer immediately over that
// connection (SSE); this site never polls on a timer and the sender
// never needs this site's address. On reconnect the stored cursor
// replays anything missed.

func letDomain() string {
	v, _ := getSettingString("let_domain")
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	var s string
	if err := json.Unmarshal([]byte(v), &s); err == nil {
		v = strings.TrimRight(strings.TrimSpace(s), "/")
	}
	return v
}

type letPullItem struct {
	letOffer
	Seq int64 `json:"seq"`
}

func letCursor(domain string) int64 {
	if v, ok := getSettingString("let_pull_cursor"); ok {
		if d, n, found := strings.Cut(v, "|"); found && d == domain {
			cursor, _ := strconv.ParseInt(n, 10, 64)
			return cursor
		}
	}
	return 0
}

// streamLETOffersOnce opens one realtime connection and ingests
// offers as the sender pushes them, until the connection ends.
// Returns how many offers were received on this connection.
func streamLETOffersOnce(ctx context.Context, client *http.Client) (int, error) {
	domain := letDomain()
	token := letIngestToken()
	if domain == "" || token == "" {
		return 0, nil
	}
	cursor := letCursor(domain)
	u := domain + "/api/offers/stream?since=" + strconv.FormatInt(cursor, 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-Ingest-Token", token)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return 0, &pullError{code: resp.StatusCode}
	}
	setSetting("let_pull_status", time.Now().UTC().Format("2006-01-02 15:04:05")+" UTC 实时推送已连接")
	total := 0
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 4<<20)
	var data strings.Builder
	flush := func() error {
		if data.Len() == 0 {
			return nil
		}
		raw := []byte(data.String())
		data.Reset()
		var item letPullItem
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil
		}
		offer := item.letOffer
		if offer.Source.String() == "" {
			offer.Source = "LowEndTalk"
		}
		if offer.SourceID.String() == "" ||
			(offer.ProductName.String() == "" && offer.Title.String() == "") ||
			(offer.Merchant.String() == "" && offer.BuyURL.String() == "") {
			return nil
		}
		if _, err := ingestLETOffer(&offer, raw); err != nil {
			return err
		}
		total++
		if item.Seq > cursor {
			cursor = item.Seq
			setSetting("let_pull_cursor", domain+"|"+strconv.FormatInt(cursor, 10))
		}
		setSetting("let_pull_status", time.Now().UTC().Format("2006-01-02 15:04:05")+" UTC 实时收到优惠（本连接 "+strconv.Itoa(total)+" 条）")
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if err := flush(); err != nil {
				return total, err
			}
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimSpace(line[len("data:"):]))
		}
	}
	if err := flush(); err != nil {
		return total, err
	}
	return total, scanner.Err()
}

type pullError struct{ code int }

func (e *pullError) Error() string { return "offers stream HTTP " + strconv.Itoa(e.code) }

// letStreamLoop keeps the realtime connection up: reconnect with
// backoff on drop (cursor replays missed offers), idle-check the
// settings every few seconds while unconfigured so saving the
// domain + token in admin takes effect without a restart.
func letStreamLoop() {
	client := &http.Client{} // no total timeout: long-lived stream
	backoff := 2 * time.Second
	for {
		if letDomain() == "" || letIngestToken() == "" {
			time.Sleep(5 * time.Second)
			continue
		}
		_, err := streamLETOffersOnce(context.Background(), client)
		if err != nil {
			setSetting("let_pull_status", time.Now().UTC().Format("2006-01-02 15:04:05")+" UTC 实时推送断开，自动重连: "+err.Error())
		}
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}
