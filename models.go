// Database row types and their public JSON shapes.
// Field order and null handling mirror the Node version's publicProduct /
// publicProvider / publicUser spreads.
package main

import (
	"database/sql"
	"encoding/json"
	"strings"
)

// ---- users ----

type userRow struct {
	ID               int64
	Email            string
	PasswordHash     *string
	Name             *string
	TelegramUsername *string
	TgChatID         *string
	GoogleID         *string
	IsAdmin          int64
	EmailVerified    int64
	CreatedAt        string
}

func scanUser(row *sql.Row) (*userRow, error) {
	u := &userRow{}
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.TelegramUsername,
		&u.TgChatID, &u.GoogleID, &u.IsAdmin, &u.EmailVerified, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// userCols is the explicit column list for user reads. Never use SELECT *
// for users: the live database was migrated (email_verified appended after
// created_at by ALTER TABLE), while the CREATE TABLE lists email_verified
// before created_at, so SELECT * returns the columns in a different order
// than scanUser expects and every user lookup fails.
const userCols = `id, email, password_hash, name, telegram_username, tg_chat_id, google_id, is_admin, email_verified, created_at`

func getUserByID(id int64) (*userRow, error) {
	return scanUser(db.QueryRow(`SELECT `+userCols+` FROM users WHERE id = ?`, id))
}

func getUserByEmail(email string) (*userRow, error) {
	return scanUser(db.QueryRow(`SELECT `+userCols+` FROM users WHERE email = ?`, email))
}

// getUserByName looks a user up by username (the name field). Names are
// not unique in old databases (registration only started enforcing
// uniqueness with username login), so this returns a user only when
// exactly one row matches; zero or several matches both count as "not
// found" and the caller falls through to the email lookup.
func getUserByName(name string) (*userRow, error) {
	rows, err := db.Query(`SELECT `+userCols+` FROM users WHERE name = ? LIMIT 2`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *userRow
	n := 0
	for rows.Next() {
		u := &userRow{}
		if err := rows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.TelegramUsername,
			&u.TgChatID, &u.GoogleID, &u.IsAdmin, &u.EmailVerified, &u.CreatedAt); err != nil {
			return nil, err
		}
		found = u
		n++
	}
	if n != 1 {
		return nil, sql.ErrNoRows
	}
	return found, nil
}

func getUserByGoogleID(gid string) (*userRow, error) {
	return scanUser(db.QueryRow(`SELECT `+userCols+` FROM users WHERE google_id = ?`, gid))
}

func getUserByTgChatID(chatID string) (*userRow, error) {
	return scanUser(db.QueryRow(`SELECT `+userCols+` FROM users WHERE tg_chat_id = ?`, chatID))
}

// publicUser mirrors Node's publicUser.
func publicUser(u *userRow) map[string]any {
	if u == nil {
		return nil
	}
	channel := "both"
	var tgBound int
	if db != nil {
		_ = db.QueryRow(`SELECT COALESCE(NULLIF(notify_channel,''),'both'), COALESCE(tg_bound,0) FROM users WHERE id = ?`, u.ID).Scan(&channel, &tgBound)
	}
	return map[string]any{
		"id":                u.ID,
		"email":             u.Email,
		"name":              u.Name,
		"telegram_username": u.TelegramUsername,
		"notify_channel":    channel,
		"tg_bound":          tgBound != 0 || (u.TgChatID != nil && *u.TgChatID != ""),
		"is_admin":          u.IsAdmin != 0,
	}
}

// ---- products ----

// productJSON is the wire shape of a product (Node's publicProduct spread
// plus the joined provider_* fields and an optional subscribed flag).
type productJSON struct {
	ID               int64    `json:"id"`
	ProviderID       int64    `json:"provider_id"`
	Name             string   `json:"name"`
	Slug             string   `json:"slug"`
	CPU              *int64   `json:"cpu"`
	RAMMB            *int64   `json:"ram_mb"`
	StorageGB        *float64 `json:"storage_gb"`
	TrafficGB        *float64 `json:"traffic_gb"`
	TrafficUnlimited bool     `json:"traffic_unlimited"`
	IPv4             *int64   `json:"ipv4"`
	IPv6             *int64   `json:"ipv6"`
	Locations        []string `json:"locations"`
	PriceMonth       *float64 `json:"price_month"`
	PriceYear        *float64 `json:"price_year"`
	Currency         *string  `json:"currency"`
	OriginalPrice    *float64 `json:"original_price"`
	OriginalCurrency *string  `json:"original_currency"`
	OriginalPeriod   *string  `json:"original_period"`
	Stock            *string  `json:"stock"`
	// ProbeStatus is need_verify/need_login when the domain browser
	// session is blocked, shown alongside (never overwriting) Stock.
	ProbeStatus *string `json:"probe_status,omitempty"`
	Delisted    bool    `json:"delisted"`
	// Source is "live" or "archive"; SnapshotDate is the archive
	// capture date ("2006-01-02") for archive rows, empty otherwise.
	Source           *string  `json:"source,omitempty"`
	SnapshotDate     *string  `json:"snapshot_date,omitempty"`
	Virtualization   *string  `json:"virtualization"`
	CPUModel         *string  `json:"cpu_model"`
	Arch             *string  `json:"arch"`
	DiskType         *string  `json:"disk_type"`
	TrafficDirection *string  `json:"traffic_direction"`
	PortSpeed        *string  `json:"port_speed"`
	TestIP           *string  `json:"test_ip"`
	BuyURL           *string  `json:"buy_url"`
	SourceURL        *string  `json:"source_url"`
	Tags             []string `json:"tags"`
	Featured         bool     `json:"featured"`
	HotScore         *int64   `json:"hot_score"`
	Views            int64    `json:"views"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`

	// joined provider fields (only when the query selected them)
	ProviderName      *string `json:"provider_name,omitempty"`
	ProviderSlug      *string `json:"provider_slug,omitempty"`
	ProviderLogo      *string `json:"provider_logo,omitempty"`
	ProviderPremium   *int64  `json:"provider_premium,omitempty"`
	ProviderTelegram  *string `json:"provider_telegram,omitempty"`
	ProviderWebsite   *string `json:"provider_website,omitempty"`
	ProviderDesc      *string `json:"provider_description,omitempty"`
	SubscribedAt      *string `json:"subscribed_at,omitempty"`
	Subscribed        *bool   `json:"subscribed,omitempty"`
	SubCount          int64   `json:"sub_count"`
	PromoCode         *string `json:"promo_code,omitempty"`
	ReviewURL         *string `json:"review_url,omitempty"`
	ReviewName        *string `json:"review_name,omitempty"`
	ReviewURL2        *string `json:"review_url2,omitempty"`
	ReviewName2       *string `json:"review_name2,omitempty"`
	ProviderReviewURL *string `json:"provider_review_url,omitempty"`
	ProviderPayment   *string `json:"provider_payment,omitempty"`
}

// stockVal returns the stock value ("" when NULL). Node's publicProduct
// passes the raw DB value through, so stock can be NULL for products created
// without a stock field; Go must not assume a non-NULL string.
func (p *productJSON) stockVal() string {
	if p.Stock == nil {
		return ""
	}
	return *p.Stock
}

// productRow is a full DB row plus optional joined columns.
type productRow struct {
	productJSON
}

const productCols = `p.id, p.provider_id, p.name, p.slug, p.cpu, p.ram_mb, p.storage_gb,
	p.traffic_gb, p.traffic_unlimited, p.ipv4, p.ipv6, p.locations, p.price_month,
	p.price_year, p.currency, p.original_price, p.original_currency, p.original_period,
	CASE WHEN COALESCE(p.stock,'unknown') = 'unknown' AND EXISTS (
		SELECT 1 FROM browser_sessions bs WHERE COALESCE(bs.enabled,1) = 1
		AND bs.last_status IN ('need_verify','need_login')
		AND (lower(COALESCE(p.buy_url,'')) LIKE '%://' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.buy_url,'')) LIKE '%://%.' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.source_url,'')) LIKE '%://' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.source_url,'')) LIKE '%://%.' || lower(bs.host) || '/%')
	) THEN (SELECT bs.last_status FROM browser_sessions bs WHERE COALESCE(bs.enabled,1) = 1
		AND bs.last_status IN ('need_verify','need_login')
		AND (lower(COALESCE(p.buy_url,'')) LIKE '%://' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.buy_url,'')) LIKE '%://%.' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.source_url,'')) LIKE '%://' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.source_url,'')) LIKE '%://%.' || lower(bs.host) || '/%')
		LIMIT 1) ELSE p.stock END,
	(SELECT bs.last_status FROM browser_sessions bs WHERE COALESCE(bs.enabled,1) = 1
		AND bs.last_status IN ('need_verify','need_login')
		AND (lower(COALESCE(p.buy_url,'')) LIKE '%://' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.buy_url,'')) LIKE '%://%.' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.source_url,'')) LIKE '%://' || lower(bs.host) || '/%'
			OR lower(COALESCE(p.source_url,'')) LIKE '%://%.' || lower(bs.host) || '/%')
		LIMIT 1), p.virtualization, p.cpu_model, p.arch, p.disk_type, p.traffic_direction, p.port_speed, p.test_ip,
	p.buy_url, p.source_url, p.tags, p.featured, p.hot_score, p.views, p.created_at, p.updated_at,
	p.delisted, p.source, p.snapshot_date, p.promo_code, ((SELECT COUNT(*) FROM subscriptions s WHERE s.product_id = p.id) + (SELECT COUNT(*) FROM guest_subscriptions g WHERE g.product_id = p.id)), (SELECT payment_methods FROM providers WHERE id = p.provider_id), p.review_url, (SELECT review_url FROM providers WHERE id = p.provider_id), p.review_name, p.review_url2, p.review_name2`

func scanProductRow(row *sql.Rows) (*productJSON, error) {
	p := &productJSON{}
	// locations/tags/traffic_unlimited/featured can be NULL in rows created
	// before this fix (or by a Node-created DB); scan them nullably so a
	// NULL never fails the whole row.
	var locs, tags sql.NullString
	var tu, feat, del sql.NullBool
	err := row.Scan(&p.ID, &p.ProviderID, &p.Name, &p.Slug, &p.CPU, &p.RAMMB,
		&p.StorageGB, &p.TrafficGB, &tu, &p.IPv4, &p.IPv6, &locs,
		&p.PriceMonth, &p.PriceYear, &p.Currency, &p.OriginalPrice, &p.OriginalCurrency,
		&p.OriginalPeriod, &p.Stock, &p.ProbeStatus, &p.Virtualization, &p.CPUModel, &p.Arch, &p.DiskType, &p.TrafficDirection,
		&p.PortSpeed, &p.TestIP, &p.BuyURL, &p.SourceURL, &tags, &feat,
		&p.HotScore, &p.Views, &p.CreatedAt, &p.UpdatedAt, &del, &p.Source, &p.SnapshotDate, &p.PromoCode, &p.SubCount, &p.ProviderPayment, &p.ReviewURL, &p.ProviderReviewURL, &p.ReviewName, &p.ReviewURL2, &p.ReviewName2)
	if err != nil {
		return nil, err
	}
	p.TrafficUnlimited = tu.Bool
	p.Featured = feat.Bool
	p.Delisted = del.Bool
	p.Locations = jsonStrSlice(locs.String)
	p.Tags = jsonStrSlice(tags.String)
	return p, nil
}

// scanProductRowJoined scans product columns plus the joined provider columns
// selected by the list/detail queries.
func scanProductRowJoined(row *sql.Rows, extra int) (*productJSON, error) {
	p := &productJSON{}
	// See scanProductRow: these four columns can be NULL in older rows.
	var locs, tags sql.NullString
	var tu, feat, del sql.NullBool
	vals := []any{&p.ID, &p.ProviderID, &p.Name, &p.Slug, &p.CPU, &p.RAMMB,
		&p.StorageGB, &p.TrafficGB, &tu, &p.IPv4, &p.IPv6, &locs,
		&p.PriceMonth, &p.PriceYear, &p.Currency, &p.OriginalPrice, &p.OriginalCurrency,
		&p.OriginalPeriod, &p.Stock, &p.ProbeStatus, &p.Virtualization, &p.CPUModel, &p.Arch, &p.DiskType, &p.TrafficDirection,
		&p.PortSpeed, &p.TestIP, &p.BuyURL, &p.SourceURL, &tags, &feat,
		&p.HotScore, &p.Views, &p.CreatedAt, &p.UpdatedAt, &del, &p.Source, &p.SnapshotDate, &p.PromoCode, &p.SubCount, &p.ProviderPayment, &p.ReviewURL, &p.ProviderReviewURL, &p.ReviewName, &p.ReviewURL2, &p.ReviewName2}
	switch extra {
	case 1: // provider_name only (admin products list)
		vals = append(vals, &p.ProviderName)
	case 3: // provider_name, provider_slug, provider_logo (ranking)
		vals = append(vals, &p.ProviderName, &p.ProviderSlug, &p.ProviderLogo)
	case 4: // provider_name, provider_slug, provider_logo, provider_premium
		vals = append(vals, &p.ProviderName, &p.ProviderSlug, &p.ProviderLogo, &p.ProviderPremium)
	case 5: // + provider_telegram
		vals = append(vals, &p.ProviderName, &p.ProviderSlug, &p.ProviderLogo, &p.ProviderPremium, &p.ProviderTelegram)
	case 7: // detail: + provider_telegram, provider_website, provider_description
		vals = append(vals, &p.ProviderName, &p.ProviderSlug, &p.ProviderLogo, &p.ProviderPremium, &p.ProviderTelegram, &p.ProviderWebsite, &p.ProviderDesc)
	case 8: // subscriptions: + provider_telegram, subscribed_at
		vals = append(vals, &p.ProviderName, &p.ProviderSlug, &p.ProviderLogo, &p.ProviderTelegram, &p.SubscribedAt)
	}
	if err := row.Scan(vals...); err != nil {
		return nil, err
	}
	p.TrafficUnlimited = tu.Bool
	p.Featured = feat.Bool
	p.Delisted = del.Bool
	p.Locations = jsonStrSlice(locs.String)
	p.Tags = jsonStrSlice(tags.String)
	return p, nil
}

// jsonStrSlice parses a JSON array string into []string (never nil).
func jsonStrSlice(s string) []string {
	out := []string{}
	if s == "" {
		return out
	}
	var arr []string
	if err := json.Unmarshal([]byte(s), &arr); err == nil && arr != nil {
		return arr
	}
	return out
}

// toJSONStr marshals a string slice to a JSON array string.
func toJSONStr(v []string) string {
	if v == nil {
		v = []string{}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ---- providers ----

type providerRow struct {
	ID          int64
	Name        string
	Slug        string
	Website     *string
	LogoURL     *string
	Description string
	Company     *string
	Founded     *int64
	Rating      float64
	Premium     int64
	Verified    int64
	CreatedAt   string
	Telegram    *string
	Region      *string
	IsDefault   int64
	Enabled     int64
	ReviewURL   *string
}

// providerCols is the explicit column list for provider reads (same reason
// as userCols: never SELECT * — a migrated table's physical column order
// can differ from the CREATE TABLE order).
const providerCols = `id, name, slug, website, logo_url, description, company, founded, rating, premium, verified, created_at, telegram, region, is_default, enabled, review_url`

func scanProviderRow(row *sql.Rows) (*providerRow, error) {
	p := &providerRow{}
	err := row.Scan(&p.ID, &p.Name, &p.Slug, &p.Website, &p.LogoURL, &p.Description,
		&p.Company, &p.Founded, &p.Rating, &p.Premium, &p.Verified, &p.CreatedAt,
		&p.Telegram, &p.Region, &p.IsDefault, &p.Enabled, &p.ReviewURL)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// providerPublicJSON mirrors Node's publicProvider.
func providerPublicJSON(p *providerRow, counts map[string]any) map[string]any {
	m := map[string]any{
		"id":          p.ID,
		"name":        p.Name,
		"slug":        p.Slug,
		"website":     p.Website,
		"logo_url":    p.LogoURL,
		"description": p.Description,
		"company":     p.Company,
		"founded":     p.Founded,
		"rating":      p.Rating,
		"premium":     p.Premium != 0,
		"verified":    p.Verified != 0,
		"created_at":  p.CreatedAt,
		"telegram":    nilOrStr(p.Telegram),
		"region":      nilOrStr(p.Region),
		"is_default":  p.IsDefault != 0,
		"enabled":     p.Enabled != 0,
		"review_url":  nilOrStr(p.ReviewURL),
	}
	for k, v := range counts {
		m[k] = v
	}
	return m
}

// providerRawJSON is the raw DB row (admin providers list).
func providerRawJSON(p *providerRow) map[string]any {
	return map[string]any{
		"id":          p.ID,
		"name":        p.Name,
		"slug":        p.Slug,
		"website":     p.Website,
		"logo_url":    p.LogoURL,
		"description": p.Description,
		"company":     p.Company,
		"founded":     p.Founded,
		"rating":      p.Rating,
		"premium":     p.Premium,
		"verified":    p.Verified,
		"created_at":  p.CreatedAt,
		"telegram":    p.Telegram,
		"region":      p.Region,
		"is_default":  p.IsDefault,
		"enabled":     p.Enabled,
		"review_url":  p.ReviewURL,
	}
}

func nilOrStr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

// nullStrVal converts a *string to a driver value (nil stays NULL).
func nullStrVal(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Pointer equality helpers for the scrape-apply upsert change check.
func floatPtrEq(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func intPtrEq(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func strPtrEq(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// parseProductJSONList parses a JSON array of products (scrape apply input).
func parseScrapedProducts(raw json.RawMessage) []ScrapedProduct {
	var out []ScrapedProduct
	if raw == nil {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = []ScrapedProduct{}
	}
	return out
}

var _ = strings.TrimSpace
