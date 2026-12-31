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
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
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

// ---- source isolation, quotas, auth rate limiting ----

var (
	errIngestQuota            = errors.New("ingest quota exceeded")
	errIngestSourceMismatch   = errors.New("ingest source mismatch")
	errMerchantDomainMismatch = errors.New("merchant domain mismatch")
)

// canonicalIngestSource folds LET aliases onto one name so a sender
// cannot split its quota/identity across spellings.
func canonicalIngestSource(s string) string {
	s = strings.TrimSpace(s)
	switch slugify(s) {
	case "lowendtalk", "let":
		return "LowEndTalk"
	}
	return s
}

// ingestSourceTokens returns per-source tokens from
// LET_INGEST_TOKENS (env) or the ingest_tokens setting, a JSON object
// {"SourceName":"token",...}. When non-empty it is strict: only
// listed sources may ingest, each with its own token, and the shared
// token no longer works for any source.
func ingestSourceTokens() map[string]string {
	raw := strings.TrimSpace(os.Getenv("LET_INGEST_TOKENS"))
	if raw == "" {
		if v, ok := getSettingString("ingest_tokens"); ok {
			raw = strings.TrimSpace(v)
		}
	}
	if raw == "" {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		log.Printf("[ingest] invalid per-source token config: %v", err)
		return nil
	}
	out := map[string]string{}
	for k, v := range m {
		k = slugify(canonicalIngestSource(k))
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// ingestTokenForSource resolves the token a source must present.
// configured=false means no usable token (unconfigured, or strict
// per-source mode with an unlisted source).
func ingestTokenForSource(source string) (token string, configured bool) {
	if tokens := ingestSourceTokens(); tokens != nil {
		tok, ok := tokens[slugify(canonicalIngestSource(source))]
		return tok, ok
	}
	tok := letIngestToken()
	return tok, tok != ""
}

func tokenEqual(got, want string) bool {
	g := sha256.Sum256([]byte(got))
	w := sha256.Sum256([]byte(want))
	return subtle.ConstantTimeCompare(g[:], w[:]) == 1
}

// remoteIPOnly is the TCP peer; ingest auth must not trust proxy
// headers a direct caller can forge.
func remoteIPOnly(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

const (
	ingestAuthFailLimit  = 10
	ingestAuthFailWindow = 10 * time.Minute
)

var ingestAuthFails = struct {
	sync.Mutex
	byIP map[string][]time.Time
}{byIP: map[string][]time.Time{}}

func ingestAuthLimited(ip string) bool {
	ingestAuthFails.Lock()
	defer ingestAuthFails.Unlock()
	cutoff := time.Now().Add(-ingestAuthFailWindow)
	kept := ingestAuthFails.byIP[ip][:0]
	for _, t := range ingestAuthFails.byIP[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(ingestAuthFails.byIP, ip)
	} else {
		ingestAuthFails.byIP[ip] = kept
	}
	return len(kept) >= ingestAuthFailLimit
}

func ingestAuthFailed(ip string) {
	ingestAuthFails.Lock()
	defer ingestAuthFails.Unlock()
	ingestAuthFails.byIP[ip] = append(ingestAuthFails.byIP[ip], time.Now())
	if len(ingestAuthFails.byIP) > 10000 { // bound memory under spray
		cutoff := time.Now().Add(-ingestAuthFailWindow)
		for k, ts := range ingestAuthFails.byIP {
			if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
				delete(ingestAuthFails.byIP, k)
			}
		}
	}
}

func ingestAuthSucceeded(ip string) {
	ingestAuthFails.Lock()
	delete(ingestAuthFails.byIP, ip)
	ingestAuthFails.Unlock()
}

func ingestQuotaLimit(env string, def int64) int64 {
	if v := strings.TrimSpace(os.Getenv(env)); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
		log.Printf("[ingest] ignoring invalid %s=%q", env, v)
	}
	return def
}

// validateOfferLengths caps every field so a token holder cannot
// fill the DB with oversized rows. Returns the offending field.
func validateOfferLengths(o *letOffer) string {
	limits := []struct {
		name string
		v    flexStr
		max  int
	}{
		{"source", o.Source, 64}, {"source_name", o.SourceName, 64},
		{"source_id", o.SourceID, 128}, {"title", o.Title, 300},
		{"merchant", o.Merchant, 200}, {"product_name", o.ProductName, 300},
		{"cpu", o.CPU, 200}, {"memory", o.Memory, 200},
		{"disk", o.Disk, 200}, {"bandwidth", o.Bandwidth, 200},
		{"traffic", o.Traffic, 200}, {"location", o.Location, 300},
		{"price", o.Price, 64}, {"price_period", o.PricePeriod, 64},
		{"currency", o.Currency, 16}, {"coupon", o.Coupon, 128},
		{"buy_url", o.BuyURL, 2048}, {"source_url", o.SourceURL, 2048},
		{"virtualization", o.Virtualization, 100},
		{"raw_text", o.RawText, 20000}, {"published_at", o.PublishedAt, 64},
	}
	for _, l := range limits {
		if utf8.RuneCountInString(l.v.String()) > l.max {
			return l.name
		}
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
	ip := remoteIPOnly(r)
	if ingestAuthLimited(ip) {
		w.Header().Set("Retry-After", "600")
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	// Parse first (body is capped): the token is per-source, so the
	// claimed source must be known before it can be checked. Nothing
	// is written before auth succeeds.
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
	if field := validateOfferLengths(&offer); field != "" {
		writeErr(w, http.StatusBadRequest, "field_too_long:"+field)
		return
	}
	source := offer.Source.String()
	if source == "" {
		source = offer.SourceName.String()
	}
	if defaultSource != "" {
		// The LET endpoint only ever speaks for LowEndTalk; a payload
		// claiming another source is impersonation, not a rename.
		if source != "" && canonicalIngestSource(source) != defaultSource {
			ingestAuthFailed(ip)
			writeErr(w, http.StatusForbidden, "source_mismatch")
			return
		}
		source = defaultSource
	}
	if source == "" {
		source = urlHost(cleanHTTPURL(offer.SourceURL.String()))
	}
	if source == "" {
		source = "Webhook"
	}
	source = canonicalIngestSource(source)

	got := strings.TrimSpace(r.Header.Get("X-Ingest-Token"))
	if got == "" {
		got = strings.TrimSpace(r.Header.Get("X-Webhook-Token"))
	}
	if got == "" {
		if auth := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			got = strings.TrimSpace(auth[7:])
		}
	}
	want, configured := ingestTokenForSource(source)
	if !configured {
		ingestAuthFailed(ip)
		writeErr(w, http.StatusUnauthorized, "ingest_not_configured")
		return
	}
	if got == "" || !tokenEqual(got, want) {
		ingestAuthFailed(ip)
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	ingestAuthSucceeded(ip)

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
		switch {
		case errors.Is(err, errIngestQuota):
			w.Header().Set("Retry-After", "3600")
			writeErr(w, http.StatusTooManyRequests, "ingest_quota_exceeded")
		case errors.Is(err, errMerchantDomainMismatch):
			writeErr(w, http.StatusConflict, "merchant_domain_mismatch")
		case errors.Is(err, errIngestSourceMismatch):
			writeErr(w, http.StatusForbidden, "source_mismatch")
		default:
			log.Printf("[ingest] source=%s ingest failed: %v", source, err)
			writeErr(w, http.StatusInternalServerError, "db_error")
		}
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

func ingestLETOffer(o *letOffer, rawBody []byte) (map[string]any, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	sourceID := o.SourceID.String()
	buyURL := cleanHTTPURL(o.BuyURL.String())
	sourceURL := cleanHTTPURL(o.SourceURL.String())
	name := o.ProductName.String()
	if name == "" {
		name = o.Title.String()
	}
	published := parsePublishedAt(o.PublishedAt.String())

	// Idempotency: a known source_id reuses its product/event.
	var dupProductID, dupProviderID, dupEventID int64
	var dupSource string
	duplicate := false
	err = tx.QueryRow(`SELECT product_id, provider_id, event_id, COALESCE(source,'') FROM let_ingests WHERE source_id = ?`,
		sourceID).Scan(&dupProductID, &dupProviderID, &dupEventID, &dupSource)
	if err == nil {
		duplicate = true
		// A known id may only be replayed by its own source (legacy
		// rows with no source predate the column and stay replayable
		// by the LET endpoint's canonical source).
		if dupSource != "" && canonicalIngestSource(dupSource) != canonicalIngestSource(o.Source.String()) {
			return nil, errIngestSourceMismatch
		}
	} else if err != sql.ErrNoRows {
		return nil, err
	}

	// Per-source quota on new offers (replays are free): a token
	// holder must not be able to fill the catalog/DB unboundedly.
	if !duplicate {
		for _, q := range []struct {
			window string
			limit  int64
		}{
			{"-1 hours", ingestQuotaLimit("INGEST_MAX_PER_HOUR", 300)},
			{"-24 hours", ingestQuotaLimit("INGEST_MAX_PER_DAY", 2000)},
		} {
			var n int64
			if err := tx.QueryRow(`SELECT COUNT(*) FROM let_ingests
				WHERE source = ? AND created_at >= datetime('now', ?)`,
				o.Source.String(), q.window).Scan(&n); err != nil {
				return nil, err
			}
			if n >= q.limit {
				log.Printf("[ingest] quota hit source=%s window=%s count=%d limit=%d",
					o.Source.String(), q.window, n, q.limit)
				return nil, errIngestQuota
			}
		}
	}

	providerID := dupProviderID
	providerCreated := false
	if providerID == 0 {
		providerID, providerCreated, err = findOrCreateLETProvider(tx, o.Merchant.String(), buyURL)
		if err != nil {
			return nil, err
		}
	}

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
		stock := "unknown"
		if buyURL != "" {
			stock = "in"
		}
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
		eventID, err = res.LastInsertId()
		if err != nil {
			return nil, err
		}
		if _, err := tx.Exec(`INSERT INTO let_ingests(source_id, product_id, provider_id, event_id, payload, source)
			VALUES (?, ?, ?, ?, ?, ?)`, sourceID, productID, providerID, eventID, string(rawBody), o.Source.String()); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec(`UPDATE let_ingests SET payload = ?, source = ?, updated_at = datetime('now') WHERE source_id = ?`,
			string(rawBody), o.Source.String(), sourceID); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]any{
		"ok": true, "duplicate": duplicate,
		"provider_id": providerID, "provider_created": providerCreated,
		"product_id": productID, "product_created": productCreated,
		"event_id": eventID,
	}, nil
}

// sameSiteHost reports whether two hosts belong to the same site
// (equal, or one a subdomain of the other) after stripping the
// usual www/my/client/billing prefixes via hostOf.
func sameSiteHost(a, b string) bool {
	a, b = hostOf("https://"+a), hostOf("https://"+b)
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a)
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
		if err := rows.Scan(&p.id, &p.name, &p.slug, &p.ws); err != nil {
			rows.Close()
			return 0, false, err
		}
		provs = append(provs, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, false, err
	}

	merchant = strings.TrimSpace(merchant)
	// Exact name/slug match only (no fuzzy contains: "RackNerd Deals"
	// must not inherit RackNerd), and when the buy link has a host it
	// must belong to that provider's site — otherwise the offer is
	// trying to hang itself on a merchant it does not belong to.
	if merchant != "" {
		for _, p := range provs {
			if strings.EqualFold(p.name, merchant) || p.slug == slugify(merchant) {
				if host != "" && p.ws != "" && !sameSiteHost(host, urlHost(p.ws)) {
					log.Printf("[ingest] merchant %q buy host %q does not match provider website %q",
						merchant, host, p.ws)
					return 0, false, errMerchantDomainMismatch
				}
				return p.id, false, nil
			}
		}
	}
	// Host match only when no merchant was claimed, or the claimed
	// name agrees with the host's provider; a different name on a
	// known host creates its own provider instead of attaching.
	if host != "" {
		for _, p := range provs {
			if sameSiteHost(host, urlHost(p.ws)) {
				if merchant == "" || strings.EqualFold(p.name, merchant) ||
					p.slug == slugify(merchant) || normName(p.name) == normName(merchant) {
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
	id, err := res.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}

func findLETProduct(tx *sql.Tx, providerID int64, sourceURL, buyURL, name string) (int64, error) {
	if sourceURL != "" {
		// Scoped to the resolved provider: a source_url belonging to
		// another merchant's product must never be reused/rewritten.
		var id int64
		err := tx.QueryRow(`SELECT id FROM products WHERE provider_id = ? AND source_url = ? ORDER BY id LIMIT 1`,
			providerID, sourceURL).Scan(&id)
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
			VALUES (?, ?, ?, '[]', 'USD', 'unknown', 0, '["LET"]', ?, ?)`,
			providerID, name, slug, published, published)
	} else {
		res, err = tx.Exec(`INSERT INTO products(provider_id, name, slug, locations, currency,
			stock, delisted, tags) VALUES (?, ?, ?, '[]', 'USD', 'unknown', 0, '["LET"]')`,
			providerID, name, slug)
	}
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, nil
}

// updateLETProduct writes every field the payload actually carries;
// absent fields keep their stored values. fresh=true (new source_id)
// also marks the plan in stock when it has a buy link and clears the
// delisted flag — a new LET post means the offer is live again.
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
	if fresh {
		sets = append(sets, "delisted = 0")
		if buyURL != "" {
			add("stock", "in")
		}
	}
	// Merge the LET tag without dropping existing tags.
	var tagsRaw string
	if err := tx.QueryRow(`SELECT COALESCE(tags,'[]') FROM products WHERE id = ?`, productID).Scan(&tagsRaw); err != nil {
		return err
	} else {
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
			cursor, err := strconv.ParseInt(n, 10, 64)
			if err != nil {
				log.Printf("[ingest] bad let_pull_cursor %q: %v", v, err)
				return 0
			}
			return cursor
		}
	}
	return 0
}

func setLetStatus(msg string) {
	if err := setSettingChecked("let_pull_status", msg); err != nil {
		log.Printf("[ingest] save let_pull_status: %v", err)
	}
}

// validLetDomain: the stream carries the ingest token, so it must go
// to an https origin (http only for loopback, e.g. local testing).
func validLetDomain(domain string) bool {
	u, err := url.Parse(domain)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme == "http" {
		h := u.Hostname()
		return h == "localhost" || h == "127.0.0.1" || h == "::1"
	}
	return false
}

// streamLETOffersOnce opens one realtime connection and ingests
// offers as the sender pushes them, until the connection ends.
// Returns how many offers were received on this connection.
func streamLETOffersOnce(ctx context.Context, client *http.Client) (int, error) {
	domain := letDomain()
	token, configured := ingestTokenForSource("LowEndTalk")
	if domain == "" || !configured {
		return 0, nil
	}
	if !validLetDomain(domain) {
		return 0, errors.New("let_domain must be an https origin")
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
		if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20)); err != nil {
			log.Printf("[ingest] drain offers stream error body: %v", err)
		}
		return 0, &pullError{code: resp.StatusCode}
	}
	setLetStatus(time.Now().UTC().Format("2006-01-02 15:04:05") + " UTC 实时推送已连接")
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
			// Poison item: log and skip; the cursor still advances
			// below via seq when present, never wedge the stream.
			log.Printf("[ingest] stream item bad json: %v", err)
			return nil
		}
		offer := item.letOffer
		// The stream only ever speaks for LowEndTalk.
		if offer.Source.String() != "" && canonicalIngestSource(offer.Source.String()) != "LowEndTalk" {
			log.Printf("[ingest] stream item claiming source %q skipped", offer.Source.String())
		} else if field := validateOfferLengths(&offer); field != "" {
			log.Printf("[ingest] stream item field %s too long, skipped", field)
		} else if offer.SourceID.String() == "" ||
			(offer.ProductName.String() == "" && offer.Title.String() == "") ||
			(offer.Merchant.String() == "" && offer.BuyURL.String() == "") {
			log.Printf("[ingest] stream item missing required fields, skipped")
		} else {
			offer.Source = "LowEndTalk"
			if _, err := ingestLETOffer(&offer, raw); err != nil {
				if errors.Is(err, errIngestQuota) || errors.Is(err, errMerchantDomainMismatch) ||
					errors.Is(err, errIngestSourceMismatch) {
					// Deterministic rejection: skipping (and advancing
					// the cursor) beats reconnect-looping on it forever.
					log.Printf("[ingest] stream item rejected: %v", err)
				} else {
					return err
				}
			} else {
				total++
			}
		}
		if item.Seq > cursor {
			cursor = item.Seq
			if err := setSettingChecked("let_pull_cursor", domain+"|"+strconv.FormatInt(cursor, 10)); err != nil {
				log.Printf("[ingest] save let_pull_cursor: %v", err)
			}
		}
		setLetStatus(time.Now().UTC().Format("2006-01-02 15:04:05") + " UTC 实时收到优惠（本连接 " + strconv.Itoa(total) + " 条）")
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
	// No total timeout (long-lived stream), but bounded dial/TLS/
	// response-header waits and few redirects, so a hung sender
	// cannot pin the loop forever.
	client := &http.Client{
		Transport: &http.Transport{
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
	backoff := 2 * time.Second
	for {
		if _, configured := ingestTokenForSource("LowEndTalk"); letDomain() == "" || !configured {
			time.Sleep(5 * time.Second)
			continue
		}
		_, err := streamLETOffersOnce(context.Background(), client)
		if err != nil {
			log.Printf("[ingest] offers stream disconnected: %v", err)
			setLetStatus(time.Now().UTC().Format("2006-01-02 15:04:05") + " UTC 实时推送断开，自动重连: " + err.Error())
		}
		time.Sleep(backoff)
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

// Wire the realtime LET stream at startup. It idles (5s settings
// check) until let_domain + a LowEndTalk token are configured, so
// saving them in admin takes effect without a restart.
// LET_STREAM_DISABLED=1 turns it off. Not started under `go test`,
// where tests drive streamLETOffersOnce directly against a fake DB.
func init() {
	if os.Getenv("LET_STREAM_DISABLED") == "1" ||
		strings.HasSuffix(os.Args[0], ".test") {
		return
	}
	go func() {
		// Wait for openDB: settings live in the DB.
		for db == nil {
			time.Sleep(200 * time.Millisecond)
		}
		letStreamLoop()
	}()
}
