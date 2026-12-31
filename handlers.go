// HTTP handlers: public API, auth, account/subscriptions.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// ---- auth helpers ----

func authUser(r *http.Request) *userRow {
	token := getToken(r)
	if token == "" {
		return nil
	}
	u, err := scanUser(db.QueryRow(`SELECT u.id, u.email, u.password_hash, u.name, u.telegram_username, u.tg_chat_id, u.google_id, u.is_admin, u.email_verified, u.created_at FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token = ? AND s.expires_at > datetime('now')`, token))
	if err != nil {
		return nil
	}
	return u
}

func requireAuth(w http.ResponseWriter, r *http.Request) *userRow {
	u := authUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "login_required")
		return nil
	}
	return u
}

func requireAdmin(w http.ResponseWriter, r *http.Request) *userRow {
	u := authUser(r)
	if u == nil {
		writeErr(w, http.StatusUnauthorized, "login_required")
		return nil
	}
	if u.IsAdmin == 0 {
		writeErr(w, http.StatusForbidden, "admin_required")
		return nil
	}
	return u
}

func createSession(userID int64) string {
	token := makeToken()
	_, _ = db.Exec(`INSERT INTO sessions(user_id, token, expires_at)
		VALUES (?, ?, datetime('now', '+14 days'))`, userID, token)
	return token
}

func issueAuth(w http.ResponseWriter, r *http.Request, user *userRow) {
	token := createSession(user.ID)
	setSessionCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(user), "token": token})
}

// deleteOtherSessions invalidates every session of the user except the
// one making the current request. Called after password/email changes
// and unbinding, so a stolen session does not survive them.
func deleteOtherSessions(r *http.Request, userID int64) {
	_, _ = db.Exec(`DELETE FROM sessions WHERE user_id = ? AND token != ?`, userID, getToken(r))
}

// captureRecorder buffers a handler response so a wrapper can act on
// its outcome before anything reaches the client.
type captureRecorder struct {
	header http.Header
	status int
	body   []byte
}

func (c *captureRecorder) Header() http.Header {
	if c.header == nil {
		c.header = http.Header{}
	}
	return c.header
}
func (c *captureRecorder) WriteHeader(status int) { c.status = status }
func (c *captureRecorder) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	c.body = append(c.body, p...)
	return len(p), nil
}

// handleChangePasswordSecure wraps handleChangePassword (admin.go) and,
// on success, invalidates the user's other sessions.
func handleChangePasswordSecure(w http.ResponseWriter, r *http.Request) {
	u := authUser(r)
	rec := &captureRecorder{}
	handleChangePassword(rec, r)
	if rec.status == http.StatusOK && u != nil {
		deleteOtherSessions(r, u.ID)
	}
	for k, vs := range rec.Header() {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	status := rec.status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(rec.body)
}

// ---- Turnstile / Google verification ----

type turnstileResult struct {
	configured bool
	ok         bool
}

func verifyTurnstile(token, ip string) turnstileResult {
	secret := envOrSetting("TURNSTILE_SECRET_KEY", "turnstile_secret_key", "")
	if secret == "" {
		return turnstileResult{configured: false, ok: false}
	}
	if token == "" {
		return turnstileResult{configured: true, ok: false}
	}
	form := url.Values{}
	form.Set("secret", secret)
	form.Set("response", token)
	if ip != "" {
		form.Set("remoteip", ip)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://challenges.cloudflare.com/turnstile/v0/siteverify",
		strings.NewReader(form.Encode()))
	if err != nil {
		return turnstileResult{configured: true, ok: false}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return turnstileResult{configured: true, ok: false}
	}
	defer resp.Body.Close()
	var data struct {
		Success bool `json:"success"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&data)
	return turnstileResult{configured: true, ok: data.Success}
}

type googleTokenInfo struct {
	Aud   string `json:"aud"`
	Email string `json:"email"`
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Exp   int64  `json:"exp"`
	// tokeninfo returns email_verified as the string "true"/"false"
	// (older responses) or a JSON bool; accept both.
	EmailVerified any `json:"email_verified"`
}

func (g *googleTokenInfo) emailVerified() bool {
	switch v := g.EmailVerified.(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

func verifyGoogleToken(credential string) (*googleTokenInfo, error) {
	clientID := envOrSetting("GOOGLE_CLIENT_ID", "google_client_id", "")
	if clientID == "" {
		return nil, errors.New("google_not_configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u := "https://oauth2.googleapis.com/tokeninfo?id_token=" + url.QueryEscape(credential)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errors.New("invalid_google_token")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("invalid_google_token")
	}
	defer resp.Body.Close()
	var data googleTokenInfo
	_ = json.NewDecoder(resp.Body).Decode(&data)
	if data.Aud != clientID {
		return nil, errors.New("invalid_google_token")
	}
	if data.Email == "" || data.Sub == "" {
		return nil, errors.New("invalid_google_token")
	}
	if !data.emailVerified() {
		return nil, errors.New("google_email_not_verified")
	}
	if data.Exp != 0 && data.Exp*1000 < time.Now().UnixMilli() {
		return nil, errors.New("invalid_google_token")
	}
	return &data, nil
}

// ---- public config / stats / home ----

func handleConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"googleClientId":         nilOrEmpty(envOrSetting("GOOGLE_CLIENT_ID", "google_client_id", "")),
		"telegramLoginAvailable": tgToken() != "",
		"turnstileSiteKey":       nilOrEmpty(envOrSetting("TURNSTILE_SITE_KEY", "turnstile_site_key", "")),
		"turnstileConfigured":    envOrSetting("TURNSTILE_SECRET_KEY", "turnstile_secret_key", "") != "",
		"fx":                     fxRates(),
		"stockIntervalSeconds":   stockCheckIntervalSeconds(),
		"publicUrl":              strings.TrimSuffix(getEnv("PUBLIC_URL", ""), "/"),
		"bannerEnabled":          bannerEnabled(),
		"bannerAutoplay":         bannerAutoplay(),
		"bannerIntervalSeconds":  bannerIntervalSeconds(),
		"bannerSlides":           bannerSlides(),
		"bannerItems":            bannerItems(),
		"cardFields":             cardFields(),
		"siteName":               envOrSetting("SITE_NAME", "site_name", "ServerNavigation"),
		"siteLogo":               envOrSetting("SITE_LOGO", "site_logo", "/logo.png"),
	})
}

func nilOrEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func countQuery(q string, args ...any) int64 {
	var c int64
	_ = db.QueryRow(q, args...).Scan(&c)
	return c
}

func handleStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"inStock":       countQuery(`SELECT COUNT(*) FROM products WHERE stock = 'in' AND COALESCE(delisted, 0) = 0`),
		"providers":     countQuery(`SELECT COUNT(*) FROM providers`),
		"totalProducts": countQuery(`SELECT COUNT(*) FROM products`),
	})
}

func handleNavTags(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": getNavTags()})
}

func handleFooterContact(w http.ResponseWriter, r *http.Request) {
	email, _ := getSettingString("footer_email")
	tg, _ := getSettingString("footer_telegram")
	writeJSON(w, http.StatusOK, map[string]any{"email": email, "telegram": tg})
}

func subscribedIDs(user *userRow) map[int64]bool {
	out := map[int64]bool{}
	if user == nil {
		return out
	}
	rows, err := db.Query(`SELECT product_id FROM subscriptions WHERE user_id = ?`, user.ID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			out[id] = true
		}
	}
	return out
}

func handleHome(w http.ResponseWriter, r *http.Request) {
	stats := map[string]any{
		"inStock":       countQuery(`SELECT COUNT(*) FROM products WHERE stock = 'in' AND COALESCE(delisted, 0) = 0`),
		"providers":     countQuery(`SELECT COUNT(*) FROM providers`),
		"totalProducts": countQuery(`SELECT COUNT(*) FROM products`),
	}
	sel := `SELECT ` + productCols + `, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
		FROM products p JOIN providers pr ON pr.id = p.provider_id
		WHERE pr.is_default = 0`
	subs := subscribedIDs(authUser(r))
	query := func(order string) []*productJSON {
		rows, err := db.Query(sel + " " + order)
		if err != nil {
			return []*productJSON{}
		}
		defer rows.Close()
		out := []*productJSON{}
		for rows.Next() {
			p, err := scanProductRowJoined(rows, 5)
			if err != nil {
				continue
			}
			s := subs[p.ID]
			p.Subscribed = &s
			out = append(out, p)
		}
		return out
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stats":    stats,
		"hot":      query(`ORDER BY p.hot_score DESC, p.views DESC LIMIT 3`),
		"featured": query(`AND p.featured = 1 ORDER BY p.hot_score DESC LIMIT 3`),
		"recent":   query(`ORDER BY p.created_at DESC, p.id DESC LIMIT 3`),
		"events":   listStockEvents(20),
	})
}

// ---- product search / listing ----

// Chinese location names map to the English names stored in the catalog.
var locAliases = [][2]string{
	{"香港", "Hong Kong"}, {"洛杉矶", "Los Angeles"}, {"纽约", "New York"}, {"圣何塞", "San Jose"},
	{"西雅图", "Seattle"}, {"芝加哥", "Chicago"}, {"达拉斯", "Dallas"}, {"迈阿密", "Miami"},
	{"坦帕", "Tampa"}, {"底特律", "Detroit"}, {"波特兰", "Portland"}, {"盐湖城", "Salt Lake"},
	{"东京", "Tokyo"}, {"新加坡", "Singapore"}, {"悉尼", "Sydney"}, {"首尔", "Seoul"},
	{"伦敦", "London"}, {"法兰克福", "Frankfurt"}, {"阿姆斯特丹", "Amsterdam"}, {"莫斯科", "Moscow"},
	{"索菲亚", "Sofia"}, {"杜塞尔多夫", "Dusseldorf"}, {"伍斯特", "Worcestershire"}, {"大阪", "Osaka"},
	{"台北", "Taipei"}, {"孟买", "Mumbai"}, {"巴黎", "Paris"}, {"多伦多", "Toronto"},
	{"蒙特利尔", "Montreal"}, {"温哥华", "Vancouver"}, {"墨尔本", "Melbourne"}, {"奥克兰", "Auckland"},
	{"约翰内斯堡", "Johannesburg"}, {"鲁贝", "Roubaix"}, {"法尔肯施泰因", "Falkenstein"},
	{"赫尔辛基", "Helsinki"}, {"斯德哥尔摩", "Stockholm"}, {"苏黎世", "Zurich"}, {"维也纳", "Vienna"},
}

func expandSearchTerms(q string) []string {
	terms := []string{q}
	contains := func(list []string, s string) bool {
		for _, t := range list {
			if t == s {
				return true
			}
		}
		return false
	}
	for _, c := range locCityInfo {
		stateZh, stateEn := locStateNames(c.city)
		if (strings.Contains(q, c.countryZh) || strings.Contains(strings.ToLower(q), strings.ToLower(c.countryEn)) ||
			(stateZh != "" && strings.Contains(q, stateZh)) ||
			(stateEn != "" && strings.Contains(strings.ToLower(q), strings.ToLower(stateEn)))) && !contains(terms, c.city) {
			terms = append(terms, c.city)
		}
	}
	for _, pair := range locAliases {
		zh, en := pair[0], pair[1]
		if strings.Contains(q, zh) && !contains(terms, en) {
			terms = append(terms, en)
		}
		if strings.Contains(strings.ToLower(q), strings.ToLower(en)) && !contains(terms, zh) {
			terms = append(terms, zh)
		}
	}
	return terms
}

var sorts = map[string]string{
	"price_asc":  `COALESCE(p.price_month, p.price_year / 12.0) ASC, p.id ASC`,
	"price_desc": `COALESCE(p.price_month, p.price_year / 12.0) DESC, p.id ASC`,
	"hot":        `p.hot_score DESC, p.views DESC, p.id ASC`,
	"newest":     `p.created_at DESC, p.id DESC`,
	"region":     `p.locations ASC, COALESCE(p.price_month, p.price_year / 12.0) ASC`,
}

func buildProductQuery(r *http.Request) (string, []any) {
	q := r.URL.Query()
	get := func(k string) string { return q.Get(k) }
	where := []string{}
	params := []any{}
	monthly := `COALESCE(p.price_month, p.price_year / 12.0)`
	applyQuickFilters(r, &where, &params)
	if s := get("q"); s != "" {
		terms := expandSearchTerms(s)
		group := `(p.name LIKE ? OR pr.name LIKE ? OR p.locations LIKE ? OR p.tags LIKE ? OR p.cpu_model LIKE ? OR p.virtualization LIKE ?)`
		groups := make([]string, len(terms))
		for i := range groups {
			groups[i] = group
		}
		where = append(where, "("+strings.Join(groups, " OR ")+")")
		for _, term := range terms {
			t := "%" + term + "%"
			params = append(params, t, t, t, t, t, t)
		}
	}
	if s := get("locations"); s != "" {
		locs := splitCSV(s)
		if len(locs) > 0 {
			parts := make([]string, len(locs))
			for i := range parts {
				parts[i] = `EXISTS (SELECT 1 FROM json_each(p.locations) WHERE value = ?)`
			}
			where = append(where, "("+strings.Join(parts, " OR ")+")")
			for _, l := range locs {
				params = append(params, l)
			}
		}
	}
	if s := get("tags"); s != "" {
		tags := splitCSV(s)
		if len(tags) > 0 {
			parts := make([]string, len(tags))
			for i := range parts {
				parts[i] = `EXISTS (SELECT 1 FROM json_each(p.tags) WHERE value = ?)`
			}
			where = append(where, "("+strings.Join(parts, " OR ")+")")
			for _, t := range tags {
				params = append(params, t)
			}
		}
	}
	if s := get("minPrice"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			where = append(where, monthly+" >= ?")
			params = append(params, f)
		}
	}
	if s := get("maxPrice"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			where = append(where, monthly+" <= ?")
			params = append(params, f)
		}
	}
	if s := get("cpu"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			where = append(where, "p.cpu >= ?")
			params = append(params, f)
		}
	}
	if s := get("ram"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			where = append(where, "p.ram_mb >= ?")
			params = append(params, f)
		}
	}
	if s := get("storage"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			where = append(where, "p.storage_gb >= ?")
			params = append(params, f)
		}
	}
	if s := get("traffic"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			where = append(where, "(p.traffic_unlimited = 1 OR p.traffic_gb >= ?)")
			params = append(params, f)
		}
	}
	if s := get("ipv4"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			where = append(where, "p.ipv4 >= ?")
			params = append(params, f)
		}
	}
	if s := get("ipv6"); s == "1" || s == "true" {
		where = append(where, "p.ipv6 >= 1")
	}
	if s := get("virt"); s != "" {
		where = append(where, "p.virtualization = ?")
		params = append(params, s)
	}
	if s := get("cpuModel"); s != "" {
		where = append(where, "p.cpu_model = ?")
		params = append(params, s)
	}
	if s := get("disk"); s != "" {
		where = append(where, "p.disk_type = ?")
		params = append(params, s)
	}
	if s := get("port"); s != "" {
		where = append(where, "p.port_speed = ?")
		params = append(params, s)
	}
	if s := get("inStockOnly"); s == "1" || s == "true" {
		where = append(where, "p.stock = 'in'")
		where = append(where, "COALESCE(p.delisted, 0) = 0")
	}
	if s := get("provider"); s != "" {
		where = append(where, "pr.slug = ?")
		params = append(params, s)
	}
	if s := get("featured"); s == "1" || s == "true" {
		where = append(where, "p.featured = 1")
	}
	if s := get("topic"); s != "" {
		applyTopicFilter(s, &where, &params)
	}
	if len(where) == 0 {
		return "", params
	}
	return "WHERE " + strings.Join(where, " AND "), params
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := []string{}
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func handleProducts(w http.ResponseWriter, r *http.Request) {
	where, params := buildProductQuery(r)
	sort := sorts[r.URL.Query().Get("sort")]
	if sort == "" {
		sort = sorts["price_asc"]
	}
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	limit := queryInt(r, "limit", 24)
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}
	offset := (page - 1) * limit
	total := countQuery(`SELECT COUNT(*) FROM products p JOIN providers pr ON pr.id = p.provider_id `+where, params...)
	// Load the user's subscriptions BEFORE opening the product rows:
	// the DB has a single connection, so a nested query while rows are
	// open deadlocks (rows hold the connection, authUser/subscribedIDs
	// wait for it forever).
	subs := subscribedIDs(authUser(r))
	rows, err := db.Query(`SELECT `+productCols+`, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
		FROM products p JOIN providers pr ON pr.id = p.provider_id
		`+where+` ORDER BY `+sort+` LIMIT ? OFFSET ?`, append(params, limit, offset)...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRowJoined(rows, 5)
		if err != nil {
			continue
		}
		s := subs[p.ID]
		p.Subscribed = &s
		items = append(items, p)
	}
	pages := int(math.Ceil(float64(total) / float64(limit)))
	if pages < 1 {
		pages = 1
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": page, "pages": pages, "limit": limit,
	})
}

func distinctStrs(query string, args ...any) []string {
	rows, err := db.Query(query, args...)
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v *string
		if err := rows.Scan(&v); err == nil && v != nil && *v != "" {
			out = append(out, *v)
		}
	}
	return out
}

func handleFilters(w http.ResponseWriter, r *http.Request) {
	locations := distinctStrs(`SELECT DISTINCT value AS v FROM products, json_each(products.locations) ORDER BY v`)
	tags := distinctStrs(`SELECT DISTINCT value AS v FROM products, json_each(products.tags) ORDER BY v`)
	var mn, mx sql.NullFloat64
	_ = db.QueryRow(`SELECT MIN(COALESCE(price_month, price_year / 12.0)) mn,
		MAX(COALESCE(price_month, price_year / 12.0)) mx FROM products`).Scan(&mn, &mx)
	priceMin, priceMax := 0.0, 0.0
	if mn.Valid {
		priceMin = math.Floor(mn.Float64*100) / 100
	}
	if mx.Valid {
		priceMax = math.Ceil(mx.Float64*100) / 100
	}
	ramOpts := []int64{}
	{
		rows, err := db.Query(`SELECT DISTINCT ram_mb AS v FROM products WHERE ram_mb IS NOT NULL ORDER BY v`)
		if err == nil {
			for rows.Next() {
				var v int64
				if err := rows.Scan(&v); err == nil {
					ramOpts = append(ramOpts, v)
				}
			}
			rows.Close()
		}
	}
	cpuOpts := []int64{}
	{
		rows, err := db.Query(`SELECT DISTINCT cpu AS v FROM products WHERE cpu IS NOT NULL ORDER BY v`)
		if err == nil {
			for rows.Next() {
				var v int64
				if err := rows.Scan(&v); err == nil {
					cpuOpts = append(cpuOpts, v)
				}
			}
			rows.Close()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"locations":       locations,
		"tags":            tags,
		"virtualizations": distinctStrs(`SELECT DISTINCT virtualization AS v FROM products WHERE virtualization IS NOT NULL ORDER BY v`),
		"cpuModels":       distinctStrs(`SELECT DISTINCT cpu_model AS v FROM products WHERE cpu_model IS NOT NULL ORDER BY v`),
		"diskTypes":       distinctStrs(`SELECT DISTINCT disk_type AS v FROM products WHERE disk_type IS NOT NULL ORDER BY v`),
		"portSpeeds":      distinctStrs(`SELECT DISTINCT port_speed AS v FROM products WHERE port_speed IS NOT NULL ORDER BY v`),
		"ramOptions":      ramOpts,
		"cpuOptions":      cpuOpts,
		"priceRange":      map[string]any{"min": priceMin, "max": priceMax},
	})
}

func handleSearchSuggest(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []any{}})
		return
	}
	t := "%" + q + "%"
	out := []map[string]any{}
	{
		rows, err := db.Query(`SELECT id, name FROM products WHERE name LIKE ? ORDER BY hot_score DESC LIMIT 6`, t)
		if err == nil {
			for rows.Next() {
				var id int64
				var name string
				if err := rows.Scan(&id, &name); err == nil {
					out = append(out, map[string]any{"type": "product", "label": name, "id": id})
				}
			}
			rows.Close()
		}
	}
	{
		rows, err := db.Query(`SELECT slug, name FROM providers WHERE name LIKE ? LIMIT 3`, t)
		if err == nil {
			for rows.Next() {
				var slug, name string
				if err := rows.Scan(&slug, &name); err == nil {
					out = append(out, map[string]any{"type": "provider", "label": name, "id": slug})
				}
			}
			rows.Close()
		}
	}
	seenLoc := map[string]bool{}
	for _, term := range expandSearchTerms(q) {
		rows, err := db.Query(`SELECT DISTINCT value AS v FROM products, json_each(products.locations) WHERE value LIKE ? LIMIT 3`, "%"+term+"%")
		if err != nil {
			continue
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err == nil && !seenLoc[v] {
				seenLoc[v] = true
				out = append(out, map[string]any{"type": "location", "label": v, "id": v})
			}
		}
		rows.Close()
	}
	{
		rows, err := db.Query(`SELECT DISTINCT value AS v FROM products, json_each(products.tags) WHERE value LIKE ? LIMIT 3`, t)
		if err == nil {
			for rows.Next() {
				var v string
				if err := rows.Scan(&v); err == nil {
					out = append(out, map[string]any{"type": "tag", "label": v, "id": v})
				}
			}
			rows.Close()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": out})
}

func productIDFromPath(r *http.Request, prefix string) (int64, bool) {
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	rest = strings.Trim(rest, "/")
	parts := strings.SplitN(rest, "/", 2)
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

func handleProductDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := productIDFromPath(r, "/api/products/")
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	rows, err := db.Query(`SELECT `+productCols+`, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram,
		pr.website AS provider_website, pr.description AS provider_description
		FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.id = ?`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if !rows.Next() {
		rows.Close()
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	p, err := scanProductRowJoined(rows, 7)
	rows.Close()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	_, _ = db.Exec(`UPDATE products SET views = views + 1 WHERE id = ?`, id)
	p.Views++
	me := authUser(r)
	subscribed := false
	if me != nil {
		var one int
		if err := db.QueryRow(`SELECT 1 FROM subscriptions WHERE user_id = ? AND product_id = ?`, me.ID, id).Scan(&one); err == nil {
			subscribed = true
		}
	}
	p.Subscribed = &subscribed
	writeJSON(w, http.StatusOK, p)
}

func handleProductClick(w http.ResponseWriter, r *http.Request) {
	// Path: /api/products/:id/click
	rest := strings.TrimPrefix(r.URL.Path, "/api/products/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != "click" {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var buyURL, sourceURL *string
	err = db.QueryRow(`SELECT buy_url, source_url FROM products WHERE id = ?`, id).Scan(&buyURL, &sourceURL)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	_, _ = db.Exec(`UPDATE products SET hot_score = hot_score + 1, views = views + 1 WHERE id = ?`, id)
	var u any
	if buyURL != nil {
		u = *buyURL
	} else if sourceURL != nil {
		u = *sourceURL
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": u})
}

// ---- providers / ranking ----

func handleProviders(w http.ResponseWriter, r *http.Request) {
	region := r.URL.Query().Get("region")
	where := ""
	var args []any
	if region == "domestic" || region == "overseas" {
		where = `WHERE pr.region = ?`
		args = append(args, region)
	}
	items := listProvidersWithCounts(where, args)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func listProvidersWithCounts(where string, args []any) []map[string]any {
	rows, err := db.Query(`SELECT pr.id, pr.name, pr.slug, pr.website, pr.logo_url, pr.description, pr.company, pr.founded, pr.rating, pr.premium, pr.verified, pr.created_at, pr.telegram, pr.region, pr.is_default,
		(SELECT COUNT(*) FROM products p WHERE p.provider_id = pr.id) AS product_count,
		(SELECT COUNT(*) FROM products p WHERE p.provider_id = pr.id AND p.stock = 'in' AND COALESCE(p.delisted, 0) = 0) AS in_stock_count
		FROM providers pr `+where+` ORDER BY pr.premium DESC, product_count DESC, pr.name ASC`, args...)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		p := &providerRow{}
		var pc, isc int64
		err := rows.Scan(&p.ID, &p.Name, &p.Slug, &p.Website, &p.LogoURL, &p.Description,
			&p.Company, &p.Founded, &p.Rating, &p.Premium, &p.Verified, &p.CreatedAt,
			&p.Telegram, &p.Region, &p.IsDefault, &pc, &isc)
		if err != nil {
			continue
		}
		items = append(items, providerPublicJSON(p, map[string]any{
			"product_count": pc, "in_stock_count": isc,
		}))
	}
	return items
}

func handleProviderDetail(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/api/providers/")
	slug = strings.Trim(slug, "/")
	if slug == "" || strings.Contains(slug, "/") {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	row := db.QueryRow(`SELECT `+providerCols+` FROM providers WHERE slug = ?`, slug)
	p := &providerRow{}
	err := row.Scan(&p.ID, &p.Name, &p.Slug, &p.Website, &p.LogoURL, &p.Description,
		&p.Company, &p.Founded, &p.Rating, &p.Premium, &p.Verified, &p.CreatedAt,
		&p.Telegram, &p.Region, &p.IsDefault)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	rows, err := db.Query(`SELECT `+productCols+`, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
		FROM products p JOIN providers pr ON pr.id = p.provider_id
		WHERE p.provider_id = ? ORDER BY p.hot_score DESC`, p.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	products := []*productJSON{}
	for rows.Next() {
		pr, err := scanProductRowJoined(rows, 5)
		if err != nil {
			continue
		}
		products = append(products, pr)
	}
	inStock := 0
	for _, pr := range products {
		if pr.stockVal() == "in" && !pr.Delisted {
			inStock++
		}
	}
	out := providerPublicJSON(p, map[string]any{
		"product_count": len(products), "in_stock_count": inStock,
	})
	out["products"] = products
	writeJSON(w, http.StatusOK, out)
}

func handleRanking(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 20)
	if limit < 1 {
		limit = 1
	}
	if limit > 50 {
		limit = 50
	}
	rows, err := db.Query(`SELECT `+productCols+`, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo
		FROM products p JOIN providers pr ON pr.id = p.provider_id
		ORDER BY p.hot_score DESC, p.views DESC LIMIT ?`, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRowJoined(rows, 3)
		if err != nil {
			continue
		}
		items = append(items, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- auth endpoints ----

// ---- email verification ----

// verificationCodeTTL is how long a registration verification code stays valid.
const verificationCodeTTL = 15 * time.Minute

// verificationCodeMaxAttempts locks a registration code after this many
// wrong guesses; verificationCodeResendInterval is the minimum gap
// between codes for one email, counted from creation so locking a code
// does not allow an instant resend.
const (
	verificationCodeMaxAttempts    = 5
	verificationCodeResendInterval = 60 * time.Second
)

// sendVerificationCode generates a 6-digit code for the email, stores it
// (invalidating any earlier unused code), and emails it. It returns
// "code_too_frequent" inside the resend cooldown.
func sendVerificationCode(email string) error {
	if smtpConfig() == nil {
		return errors.New("email_not_configured")
	}
	var recent int
	_ = db.QueryRow(`SELECT COUNT(*) FROM email_verifications
		WHERE email = ? AND datetime(created_at) > datetime('now', ?)`,
		email, fmt.Sprintf("-%d seconds", int(verificationCodeResendInterval.Seconds()))).Scan(&recent)
	if recent > 0 {
		return errors.New("code_too_frequent")
	}
	code, err := randomBindCode()
	if err != nil {
		return err
	}
	_, _ = db.Exec(`UPDATE email_verifications SET used = 1 WHERE email = ? AND used = 0`, email)
	_, err = db.Exec(`INSERT INTO email_verifications(email, code, expires_at)
		VALUES (?, ?, datetime('now', ?))`, email, code, fmt.Sprintf("+%d minutes", int(verificationCodeTTL.Minutes())))
	if err != nil {
		return err
	}
	siteName := getSetting("site_name", "ServerNavigation")
	subject := fmt.Sprintf("[%s] %s", siteName, "邮箱验证码")
	text := fmt.Sprintf("您的注册验证码是：%s\n\n该验证码 15 分钟内有效，仅可使用一次，连续输错 5 次后需重新发送，请勿泄露给他人。\n如果这不是您的操作，请忽略本邮件。", code)
	if err := sendEmail(email, subject, text); err != nil {
		return err
	}
	return nil
}

// verifyCode checks the latest unused, unexpired code for the email.
// Returns "ok"|"invalid_code"|"code_expired"|"code_locked". Wrong
// guesses count atomically; consumption is a conditional UPDATE checked
// via RowsAffected, so concurrent guesses cannot exceed the cap or
// replay a correct code.
func verifyCode(email, code string) string {
	var id int64
	var stored, expires string
	var attempts int
	err := db.QueryRow(`SELECT id, code, expires_at, attempts FROM email_verifications
		WHERE email = ? AND used = 0 ORDER BY id DESC LIMIT 1`, email).Scan(&id, &stored, &expires, &attempts)
	if err != nil {
		return "invalid_code"
	}
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired != 0 {
		_, _ = db.Exec(`UPDATE email_verifications SET used = 1 WHERE id = ? AND used = 0`, id)
		return "code_expired"
	}
	if attempts >= verificationCodeMaxAttempts {
		_, _ = db.Exec(`UPDATE email_verifications SET used = 1 WHERE id = ? AND used = 0`, id)
		return "code_locked"
	}
	if stored != strings.TrimSpace(code) {
		res, err := db.Exec(`UPDATE email_verifications SET attempts = attempts + 1
			WHERE id = ? AND used = 0 AND attempts < ?`, id, verificationCodeMaxAttempts)
		if err != nil {
			return "invalid_code"
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "code_locked"
		}
		if attempts+1 >= verificationCodeMaxAttempts {
			_, _ = db.Exec(`UPDATE email_verifications SET used = 1 WHERE id = ? AND used = 0`, id)
			return "code_locked"
		}
		return "invalid_code"
	}
	res, err := db.Exec(`UPDATE email_verifications SET used = 1
		WHERE id = ? AND used = 0 AND attempts < ? AND datetime(expires_at) > datetime('now')`,
		id, verificationCodeMaxAttempts)
	if err != nil {
		return "invalid_code"
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "invalid_code"
	}
	return "ok"
}

func handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	email := strings.ToLower(bodyStr(b, "email"))
	code := bodyStr(b, "code")
	if email == "" || code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_code")
		return
	}
	if !rateLimitHit("verify:"+clientIP(r)+":"+email, 20, 15*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		return
	}
	user, err := getUserByEmail(email)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_code")
		return
	}
	if user.EmailVerified != 0 {
		writeErr(w, http.StatusBadRequest, "already_verified")
		return
	}
	switch verifyCode(email, code) {
	case "ok":
		if _, err := db.Exec(`UPDATE users SET email_verified = 1 WHERE id = ?`, user.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		// No session is issued here: proving mailbox ownership is not a
		// password login. The client returns to the login form.
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "verified": true, "needsLogin": true})
	case "code_expired":
		writeErr(w, http.StatusBadRequest, "code_expired")
	case "code_locked":
		writeErr(w, http.StatusBadRequest, "code_locked")
	default:
		writeErr(w, http.StatusBadRequest, "invalid_code")
	}
}

func handleResendVerification(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	email := strings.ToLower(bodyStr(b, "email"))
	if email == "" || !emailRe.MatchString(email) {
		writeErr(w, http.StatusBadRequest, "invalid_email")
		return
	}
	vt := verifyTurnstile(bodyStr(b, "turnstileToken"), clientIP(r))
	if vt.configured && !vt.ok {
		writeErr(w, http.StatusForbidden, "turnstile_failed")
		return
	}
	if !rateLimitHit("resend:"+clientIP(r), 10, time.Hour) {
		writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		return
	}
	// Generic ok for unknown / already-verified addresses: no enumeration.
	user, err := getUserByEmail(email)
	if err == nil && user.EmailVerified == 0 {
		if err := sendVerificationCode(email); err != nil {
			switch err.Error() {
			case "code_too_frequent":
				writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
				return
			case "email_not_configured":
				writeErr(w, http.StatusServiceUnavailable, "email_not_configured")
				return
			default:
				writeErr(w, http.StatusInternalServerError, "email_send_failed")
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleRegister(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	email := strings.ToLower(bodyStr(b, "email"))
	password := bodyStr(b, "password")
	name := strings.TrimSpace(bodyStr(b, "name"))
	turnstileToken := bodyStr(b, "turnstileToken")
	if email == "" || !emailRe.MatchString(email) {
		writeErr(w, http.StatusBadRequest, "invalid_email")
		return
	}
	// Both email and username are required at registration. The username
	// is a login credential and cannot be changed later, so it must be
	// given explicitly — the frontend pre-fills it with the email prefix,
	// but an empty value is never silently replaced here.
	if name == "" {
		writeErr(w, http.StatusBadRequest, "username_required")
		return
	}
	// Usernames are looked up before emails at login, so they must not
	// contain "@" or whitespace, and are capped at 64 characters.
	if len(name) > 64 || strings.ContainsAny(name, " \t\r\n@") {
		writeErr(w, http.StatusBadRequest, "invalid_username")
		return
	}
	if len(password) < 8 {
		writeErr(w, http.StatusBadRequest, "password_too_short")
		return
	}
	// Usernames double as a login credential, so they must be unique too
	// (the name is also shown in the header account menu and cannot be
	// changed later). Uniqueness is checked before Turnstile so a taken
	// name fails fast without spending a verification.
	var nameTaken int
	if err := db.QueryRow(`SELECT id FROM users WHERE name = ?`, name).Scan(&nameTaken); err == nil {
		writeErr(w, http.StatusBadRequest, "name_taken")
		return
	}
	vt := verifyTurnstile(turnstileToken, clientIP(r))
	if !vt.configured {
		writeErr(w, http.StatusForbidden, "turnstile_not_configured")
		return
	}
	if !vt.ok {
		writeErr(w, http.StatusForbidden, "turnstile_failed")
		return
	}
	var exists int
	if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&exists); err == nil {
		writeErr(w, http.StatusBadRequest, "email_taken")
		return
	}
	var total int64
	_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&total)
	isFirst := total == 0
	// The first user (site admin) is auto-verified: a fresh install may not
	// have SMTP configured yet, and the owner must never be locked out.
	// Every later account must verify its email before it can log in.
	if !isFirst && smtpConfig() == nil {
		writeErr(w, http.StatusServiceUnavailable, "email_not_configured")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	res, err := db.Exec(`INSERT INTO users(email, password_hash, name, is_admin, email_verified)
		VALUES (?, ?, ?, ?, ?)`, email, string(hash), name, boolInt(isFirst), boolInt(isFirst))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "email_taken")
		return
	}
	id, _ := res.LastInsertId()
	user, err := getUserByID(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if isFirst {
		issueAuth(w, r, user)
		return
	}
	if err := sendVerificationCode(email); err != nil {
		// Registration is atomic: if the code email cannot be sent, the
		// unverified account is removed so the user can simply retry.
		_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, id)
		if err.Error() == "code_too_frequent" {
			writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
			return
		}
		if err.Error() == "email_not_configured" {
			writeErr(w, http.StatusServiceUnavailable, "email_not_configured")
			return
		}
		writeErr(w, http.StatusInternalServerError, "email_send_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"needsVerification": true, "email": email})
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	// The login id is a username or an email address. Look the username
	// up first, then fall back to the email; a username and an email can
	// never collide for the same account because registration keeps both
	// unique. "email" is kept as a fallback for older clients.
	login := strings.TrimSpace(bodyStr(b, "login"))
	if login == "" {
		login = strings.TrimSpace(bodyStr(b, "email"))
	}
	password := bodyStr(b, "password")
	turnstileToken := bodyStr(b, "turnstileToken")
	vt := verifyTurnstile(turnstileToken, clientIP(r))
	if vt.configured && !vt.ok {
		writeErr(w, http.StatusForbidden, "turnstile_failed")
		return
	}
	// Brute-force brake: failed logins are counted per account+IP and
	// per IP; a success clears the account counter.
	loginKey := "login:" + clientIP(r) + ":" + strings.ToLower(login)
	ipKey := "login-ip:" + clientIP(r)
	if rateLimitExceeded(loginKey, 10, 15*time.Minute) || rateLimitExceeded(ipKey, 50, 15*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	failLogin := func() {
		rateLimitHit(loginKey, 10, 15*time.Minute)
		rateLimitHit(ipKey, 50, 15*time.Minute)
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
	}
	user, err := getUserByName(login)
	if err != nil {
		user, err = getUserByEmail(strings.ToLower(login))
	}
	if err != nil || user.PasswordHash == nil {
		// One error for every failure (unknown id, wrong password, no
		// password login): never reveal which part was wrong. Burn a
		// bcrypt comparison anyway so timing does not reveal it either.
		_ = bcrypt.CompareHashAndPassword([]byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"), []byte(password))
		failLogin()
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		failLogin()
		return
	}
	rateLimitClear(loginKey)
	// Unverified accounts cannot log in until they confirm the email code.
	// The email is returned so the client can open the verification step
	// even when the user logged in with a username.
	if user.EmailVerified == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "email_not_verified", "email": user.Email})
		return
	}
	issueAuth(w, r, user)
}

func handleGoogleAuth(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	credential := bodyStr(b, "credential")
	if credential == "" {
		writeErr(w, http.StatusBadRequest, "missing_credential")
		return
	}
	data, err := verifyGoogleTokenFunc(credential)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// An explicitly unbound Google identity cannot log in again until it
	// is re-bound. (Never-bound identities have no unbound_logins row, so
	// their login behaviour is unchanged.)
	if isLoginUnbound("google", data.Sub) {
		writeErr(w, http.StatusForbidden, "google_not_bound")
		return
	}
	email := strings.ToLower(data.Email)
	user, err := getUserByGoogleID(data.Sub)
	if err == nil && user != nil {
		// Already bound: log in. (Binding is the only way an existing
		// account gains a google_id — see handleBindGoogle.)
		if user.EmailVerified == 0 {
			_, _ = db.Exec(`UPDATE users SET email_verified = 1 WHERE id = ?`, user.ID)
			user, _ = getUserByID(user.ID)
		}
	} else if _, err := getUserByEmail(email); err == nil {
		// An account with this email exists but is not bound to this
		// Google identity. Never silently link by email: the owner must
		// log in with their password and bind explicitly (email code).
		writeErr(w, http.StatusForbidden, "google_not_bound")
		return
	} else {
		var total int64
		_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&total)
		isFirst := total == 0
		base := data.Name
		if base == "" {
			base = strings.Split(email, "@")[0]
		}
		// Usernames are a login credential: keep them unique and free of
		// "@"/whitespace like registration does.
		base = strings.Map(func(r rune) rune {
			if r == '@' || r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return '_'
			}
			return r
		}, base)
		if len(base) > 60 {
			base = base[:60]
		}
		displayName := base
		for i := 2; ; i++ {
			var nameTaken int
			if err := db.QueryRow(`SELECT id FROM users WHERE name = ?`, displayName).Scan(&nameTaken); err != nil {
				break
			}
			displayName = fmt.Sprintf("%s%d", base, i)
		}
		// Google-verified email (checked in verifyGoogleToken).
		res, err := db.Exec(`INSERT INTO users(email, password_hash, name, google_id, google_email, is_admin, email_verified)
			VALUES (?, NULL, ?, ?, ?, ?, 1)`, email, displayName, data.Sub, email, boolInt(isFirst))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_google_token")
			return
		}
		id, _ := res.LastInsertId()
		user, err = getUserByID(id)
		if err != nil || user == nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
	}
	issueAuth(w, r, user)
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	if requireAuth(w, r) == nil {
		return
	}
	if token := getToken(r); token != "" {
		_, _ = db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	}
	clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleMe(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(u)})
}

// ---- account / subscriptions ----

func handleAccountUpdate(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	// The username is a login credential and cannot be changed. Any
	// request that tries to set a different name is rejected outright;
	// sending the current name back (or omitting it) is a no-op.
	if bodyHas(b, "name") && !bodyIsNull(b, "name") {
		current := ""
		if u.Name != nil {
			current = *u.Name
		}
		if strings.TrimSpace(bodyStr(b, "name")) != current {
			writeErr(w, http.StatusBadRequest, "username_readonly")
			return
		}
	}
	// Changing the email needs the current password plus a verification
	// code sent to the *new* address. Admins may skip the code but never
	// the password; passwordless (Google/TG-only) accounts must use the
	// code. A stolen session alone can no longer take over the account.
	newEmail := ""
	if bodyHas(b, "email") && !bodyIsNull(b, "email") {
		if v := strings.ToLower(strings.TrimSpace(bodyStr(b, "email"))); v != "" && v != u.Email {
			if !emailRe.MatchString(v) {
				writeErr(w, http.StatusBadRequest, "invalid_email")
				return
			}
			var taken int
			if err := db.QueryRow(`SELECT id FROM users WHERE email = ? AND id != ?`, v, u.ID).Scan(&taken); err == nil {
				writeErr(w, http.StatusBadRequest, "email_taken")
				return
			}
			if u.PasswordHash != nil {
				if bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(bodyStr(b, "current_password"))) != nil {
					writeErr(w, http.StatusUnauthorized, "invalid_credentials")
					return
				}
			}
			if u.IsAdmin == 0 || u.PasswordHash == nil {
				if accountCodeError(w, verifyAccountChangeCode(u.ID, accountChangeEmail, v, bodyStr(b, "email_code"))) {
					return
				}
			}
			newEmail = v
		}
	}
	tg := u.TelegramUsername
	if bodyHas(b, "telegram_username") {
		if bodyIsNull(b, "telegram_username") {
			tg = u.TelegramUsername
		} else {
			v := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(bodyStr(b, "telegram_username")), "@"))
			if v == "" {
				tg = nil
			} else {
				tg = &v
			}
		}
	}
	if newEmail != "" {
		if _, err := db.Exec(`UPDATE users SET telegram_username = ?, email = ?, email_verified = 1 WHERE id = ?`,
			nullStrVal(tg), newEmail, u.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		deleteOtherSessions(r, u.ID)
	} else {
		_, _ = db.Exec(`UPDATE users SET telegram_username = ? WHERE id = ?`, nullStrVal(tg), u.ID)
	}
	user, err := getUserByID(u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(user)})
}

func handleSubscriptionsList(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	rows, err := db.Query(`SELECT `+productCols+`, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo, pr.telegram AS provider_telegram, s.created_at AS subscribed_at
		FROM subscriptions s
		JOIN products p ON p.id = s.product_id
		JOIN providers pr ON pr.id = p.provider_id
		WHERE s.user_id = ? ORDER BY s.created_at DESC`, u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRowJoined(rows, 8)
		if err != nil {
			continue
		}
		items = append(items, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func handleSubscriptionCreate(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	productID, ok := bodyInt(b, "product_id")
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var exists int
	if err := db.QueryRow(`SELECT id FROM products WHERE id = ?`, productID).Scan(&exists); err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	hasTG := u.TelegramUsername != nil && *u.TelegramUsername != ""
	if !hasTG && u.Email == "" {
		writeErr(w, http.StatusBadRequest, "needs_contact")
		return
	}
	_, _ = db.Exec(`INSERT OR IGNORE INTO subscriptions(user_id, product_id) VALUES (?, ?)`, u.ID, productID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleSubscriptionDelete(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/subscriptions/")
	id, err := strconv.ParseInt(strings.Trim(rest, "/"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	_, _ = db.Exec(`DELETE FROM subscriptions WHERE user_id = ? AND product_id = ?`, u.ID, id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleNotifications(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	rows, err := db.Query(`SELECT n.id, n.user_id, n.product_id, n.channel, n.status, n.message, n.created_at, p.name AS product_name
		FROM notifications n JOIN products p ON p.id = n.product_id
		WHERE n.user_id = ? ORDER BY n.created_at DESC LIMIT 50`, u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, userID, productID int64
		var channel, status string
		var message *string
		var createdAt, productName string
		if err := rows.Scan(&id, &userID, &productID, &channel, &status, &message, &createdAt, &productName); err != nil {
			continue
		}
		items = append(items, map[string]any{
			"id": id, "user_id": userID, "product_id": productID,
			"channel": channel, "status": status, "message": message,
			"created_at": createdAt, "product_name": productName,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// clientIP returns the remote IP (Node's req.ip equivalent).
func clientIP(r *http.Request) string {
	// Behind Cloudflare, CF-Connecting-IP is the real visitor IP.
	if ip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); ip != "" {
		return ip
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := splitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func splitHostPort(addr string) (string, string, error) {
	// net.SplitHostPort equivalent without importing net here.
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		return strings.Trim(addr[:i], "[]"), addr[i+1:], nil
	}
	return addr, "", fmt.Errorf("no port")
}
