// HTTP handlers: public API, auth, account/subscriptions.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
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

func issueAuth(w http.ResponseWriter, user *userRow) {
	token := createSession(user.ID)
	setSessionCookie(w, token)
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(user), "token": token})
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

// googleBool / googleInt64 accept both JSON types Google's tokeninfo
// endpoint has used for these claims (email_verified and exp arrive
// as strings there, as native types in the ID token payload). The
// previous plain int64 Exp silently failed to decode the string form,
// which disabled the expiry check entirely.
type googleBool bool

func (b *googleBool) UnmarshalJSON(raw []byte) error {
	*b = googleBool(string(raw) == "true" || string(raw) == `"true"`)
	return nil
}

type googleInt64 int64

func (n *googleInt64) UnmarshalJSON(raw []byte) error {
	v, err := strconv.ParseInt(strings.Trim(string(raw), `"`), 10, 64)
	if err != nil {
		*n = 0
		return nil
	}
	*n = googleInt64(v)
	return nil
}

type googleTokenInfo struct {
	Aud           string      `json:"aud"`
	Iss           string      `json:"iss"`
	Email         string      `json:"email"`
	EmailVerified googleBool  `json:"email_verified"`
	Sub           string      `json:"sub"`
	Name          string      `json:"name"`
	Exp           googleInt64 `json:"exp"`
}

// validateClaims enforces the ID-token claims this service relies on:
// a Google issuer, a non-empty subject, a verified email (the address
// is used for account association), and a present, unexpired exp.
// Audience is checked by verifyGoogleToken, which knows the client id.
func (d *googleTokenInfo) validateClaims() error {
	if d.Iss != "accounts.google.com" && d.Iss != "https://accounts.google.com" {
		return errors.New("invalid_google_token")
	}
	if strings.TrimSpace(d.Sub) == "" || d.Email == "" || !bool(d.EmailVerified) {
		return errors.New("invalid_google_token")
	}
	if int64(d.Exp) <= time.Now().Unix() {
		return errors.New("invalid_google_token")
	}
	return nil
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
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("invalid_google_token")
	}
	var data googleTokenInfo
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, errors.New("invalid_google_token")
	}
	if data.Aud != clientID {
		return nil, errors.New("invalid_google_token")
	}
	if err := data.validateClaims(); err != nil {
		return nil, err
	}
	return &data, nil
}

// ---- public config / stats / home ----

func handleConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"googleClientId":         nilOrEmpty(envOrSetting("GOOGLE_CLIENT_ID", "google_client_id", "")),
		"telegramLoginAvailable": tgToken() != "",
		"telegramBotUsername":    nilOrEmpty(cachedBotUsername()),
		"telegramBotId":          nilOrEmpty(tgBotID()),
		"turnstileSiteKey":       nilOrEmpty(envOrSetting("TURNSTILE_SITE_KEY", "turnstile_site_key", "")),
		"turnstileConfigured":    envOrSetting("TURNSTILE_SECRET_KEY", "turnstile_secret_key", "") != "",
		"fx":                     fxRates(),
		"stockIntervalSeconds":   stockCheckIntervalSeconds(),
		"publicUrl":              strings.TrimSuffix(getEnv("PUBLIC_URL", ""), "/"),
		"cardFields":             cardFields(),
		"timezone":               projectTimezone(),
		"showRulesMenu":          showRulesMenu(),
		"tagLibrary":             getTagLibrary(),
		"promoLinks":             publicPromoLinks(),
		"siteName":               envOrSetting("SITE_NAME", "site_name", "NodeScan"),
		"siteLogo":               envOrSetting("SITE_LOGO", "site_logo", "/logo.svg"),
		"siteNameSize":           settingInt("site_name_size", 28),
		"siteLogoSize":           settingInt("site_logo_size", 38),
		"siteIntro":              envOrSetting("SITE_INTRO", "site_intro", ""),
		"footerEmail":            settingOrEmpty("footer_email"),
		"footerTelegram":         settingOrEmpty("footer_telegram"),
		"footerGithub":           settingOrEmpty("footer_github"),
		"changelog":              settingOrEmpty("changelog"),
		"footerCopyright":        settingOrEmpty("footer_copyright"),
		"privacyPolicy":          settingOrEmpty("privacy_policy"),
		"copyrightNotice":        settingOrEmpty("copyright_notice"),
		"systemAnnouncement":     settingOrEmpty("system_announcement"),
		"coopNote":               settingOrEmpty("coop_note"),
		"mapProvider":            settingOrEmpty("map_provider"),
		"googleMapsKey":          settingOrEmpty("google_maps_key"),
		"mapStyle":               settingOrEmpty("map_style"),
	})
}

func settingOrEmpty(key string) string {
	v, _ := getSettingString(key)
	return v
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
		"inStock":       countQuery(`SELECT COUNT(*) FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.stock = 'in' AND COALESCE(p.delisted, 0) = 0 AND COALESCE(pr.enabled, 1) = 1`),
		"providers":     countQuery(`SELECT COUNT(*) FROM providers WHERE COALESCE(enabled, 1) = 1`),
		"totalProducts": countQuery(`SELECT COUNT(*) FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE COALESCE(pr.enabled, 1) = 1`),
		"subscriptions": countQuery(`SELECT COUNT(*) FROM subscriptions`) + countQuery(`SELECT COUNT(*) FROM rule_subscriptions`),
	})
}

func handleNavTags(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": getNavTags(), "translations": getLabelTranslations()})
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

// homeMapLocations aggregates every catalog location for the homepage
// datacenter map: per city, the providers present and plan counts.
func homeMapLocations() []map[string]any {
	rows, err := db.Query(`SELECT je.value, pr.name, COUNT(DISTINCT p.id),
		SUM(CASE WHEN p.stock = 'in' AND COALESCE(p.delisted, 0) = 0 THEN 1 ELSE 0 END)
		FROM products p JOIN providers pr ON pr.id = p.provider_id,
		json_each(p.locations) je
		WHERE je.value != '' AND COALESCE(pr.enabled, 1) = 1
		GROUP BY je.value, pr.name ORDER BY je.value, pr.name`)
	if err != nil {
		return []map[string]any{}
	}
	defer rows.Close()
	out := []map[string]any{}
	byCity := map[string]map[string]any{}
	for rows.Next() {
		var city, provider string
		var plans, inStock int
		if err := rows.Scan(&city, &provider, &plans, &inStock); err != nil {
			continue
		}
		e := byCity[city]
		if e == nil {
			e = map[string]any{"city": city, "providers": []string{}, "plans": 0, "inStock": 0}
			byCity[city] = e
			out = append(out, e)
		}
		e["providers"] = append(e["providers"].([]string), provider)
		e["plans"] = e["plans"].(int) + plans
		e["inStock"] = e["inStock"].(int) + inStock
	}
	return out
}

func handleHome(w http.ResponseWriter, r *http.Request) {
	stats := map[string]any{
		"inStock":       countQuery(`SELECT COUNT(*) FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.stock = 'in' AND COALESCE(p.delisted, 0) = 0 AND COALESCE(pr.enabled, 1) = 1`),
		"providers":     countQuery(`SELECT COUNT(*) FROM providers WHERE COALESCE(enabled, 1) = 1`),
		"totalProducts": countQuery(`SELECT COUNT(*) FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE COALESCE(pr.enabled, 1) = 1`),
		"subscriptions": countQuery(`SELECT COUNT(*) FROM subscriptions`) + countQuery(`SELECT COUNT(*) FROM rule_subscriptions`),
	}
	sel := `SELECT ` + productCols + `, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
		FROM products p JOIN providers pr ON pr.id = p.provider_id
		WHERE pr.is_default = 0 AND COALESCE(pr.enabled, 1) = 1`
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
		"stats":        stats,
		"mapLocations": homeMapLocations(),
		"hot":          query(`ORDER BY p.hot_score DESC, p.views DESC LIMIT 3`),
		"featured":     query(`AND p.featured = 1 ORDER BY p.hot_score DESC LIMIT 3`),
		"recent":       query(`ORDER BY p.created_at DESC, p.id DESC LIMIT 3`),
		// Stock-event timeline (restock/soldout/location/qty/new),
		// newest first; same shape as GET /api/stock-events.
		"events": listStockEvents(20),
	})
}

// ---- product search / listing ----

// Chinese location names map to the English names stored in the catalog.
var locAliases = [][2]string{
	{"香港", "Hong Kong"}, {"洛杉矶", "Los Angeles"}, {"纽约", "New York"}, {"圣何塞", "San Jose"},
	{"西雅图", "Seattle"}, {"芝加哥", "Chicago"}, {"达拉斯", "Dallas"}, {"迈阿密", "Miami"},
	{"坦帕", "Tampa"}, {"底特律", "Detroit"}, {"凤凰城", "Phoenix"}, {"波特兰", "Portland"}, {"盐湖城", "Salt Lake"},
	{"东京", "Tokyo"}, {"新加坡", "Singapore"}, {"悉尼", "Sydney"}, {"首尔", "Seoul"},
	{"伦敦", "London"}, {"法兰克福", "Frankfurt"}, {"阿姆斯特丹", "Amsterdam"}, {"莫斯科", "Moscow"},
	{"索菲亚", "Sofia"}, {"杜塞尔多夫", "Dusseldorf"}, {"伍斯特", "Worcestershire"}, {"大阪", "Osaka"},
	{"台北", "Taipei"}, {"孟买", "Mumbai"}, {"巴黎", "Paris"}, {"多伦多", "Toronto"},
	{"蒙特利尔", "Montreal"}, {"温哥华", "Vancouver"}, {"墨尔本", "Melbourne"}, {"奥克兰", "Auckland"},
	{"约翰内斯堡", "Johannesburg"}, {"鲁贝", "Roubaix"}, {"法尔肯施泰因", "Falkenstein"},
	{"卡拉奇", "Karachi"}, {"都柏林", "Dublin"}, {"博阿努瓦", "Beauharnois"}, {"艾登", "Aydin"}, {"伊斯坦布尔", "Istanbul"}, {"赫尔辛基", "Helsinki"}, {"斯德哥尔摩", "Stockholm"}, {"苏黎世", "Zurich"}, {"维也纳", "Vienna"},
}

// locCityInfo mirrors the frontend LOC_CITY map in public/app.js (plus state).
// Each entry: stored English city name, country zh/en, state zh/en.
// State is empty where there is no clear admin division. Used to expand a search
// for a country or a state into the cities it contains, so searching "美国",
// "加利福尼亚", "United States" or "California" finds the matching products,
// and a city search is associated with its full hierarchy
// (country -> state -> city). Keep in sync with LOC_CITY in public/app.js.
var locCityInfo = []struct {
	city, countryZh, countryEn, stateZh, stateEn string
}{
	{"Los Angeles", "美国", "United States", "加利福尼亚", "California"},
	{"New York", "美国", "United States", "纽约州", "New York"},
	{"San Jose", "美国", "United States", "加利福尼亚", "California"},
	{"Seattle", "美国", "United States", "华盛顿州", "Washington"},
	{"Chicago", "美国", "United States", "伊利诺伊州", "Illinois"},
	{"Dallas", "美国", "United States", "得克萨斯州", "Texas"},
	{"Miami", "美国", "United States", "佛罗里达州", "Florida"},
	{"Portland", "美国", "United States", "俄勒冈州", "Oregon"},
	{"Salt Lake", "美国", "United States", "犹他州", "Utah"},
	{"Tampa", "美国", "United States", "佛罗里达州", "Florida"},
	{"Detroit", "美国", "United States", "密歇根州", "Michigan"},
	{"Ashburn", "美国", "United States", "弗吉尼亚州", "Virginia"},
	{"Atlanta", "美国", "United States", "佐治亚州", "Georgia"},
	{"Buffalo", "美国", "United States", "纽约州", "New York"},
	{"Phoenix", "美国", "United States", "亚利桑那州", "Arizona"},
	{"Hong Kong", "香港", "Hong Kong", "", ""},
	{"Tokyo", "日本", "Japan", "东京都", "Tokyo"},
	{"Osaka", "日本", "Japan", "大阪府", "Osaka"},
	{"Singapore", "新加坡", "Singapore", "", ""},
	{"Sydney", "澳大利亚", "Australia", "新南威尔士州", "New South Wales"},
	{"Melbourne", "澳大利亚", "Australia", "维多利亚州", "Victoria"},
	{"Seoul", "韩国", "South Korea", "", ""},
	{"Taipei", "台湾", "Taiwan", "", ""},
	{"Mumbai", "印度", "India", "", ""},
	{"London", "英国", "United Kingdom", "英格兰", "England"},
	{"Maidenhead", "英国", "United Kingdom", "英格兰", "England"},
	{"Worcestershire", "英国", "United Kingdom", "英格兰", "England"},
	{"Frankfurt", "德国", "Germany", "", ""},
	{"Dusseldorf", "德国", "Germany", "", ""},
	{"Falkenstein", "德国", "Germany", "", ""},
	{"Amsterdam", "荷兰", "Netherlands", "", ""},
	{"Paris", "法国", "France", "", ""},
	{"Roubaix", "法国", "France", "", ""},
	{"Sofia", "保加利亚", "Bulgaria", "", ""},
	{"Moscow", "俄罗斯", "Russia", "", ""},
	{"Toronto", "加拿大", "Canada", "安大略省", "Ontario"},
	{"Montreal", "加拿大", "Canada", "魁北克省", "Quebec"},
	{"Vancouver", "加拿大", "Canada", "不列颠哥伦比亚省", "British Columbia"},
	{"Auckland", "新西兰", "New Zealand", "", ""},
	{"Johannesburg", "南非", "South Africa", "", ""},
	{"Helsinki", "芬兰", "Finland", "", ""},
	{"Stockholm", "瑞典", "Sweden", "", ""},
	{"Zurich", "瑞士", "Switzerland", "", ""},
	{"Vienna", "奥地利", "Austria", "", ""},
	{"Aydin", "土耳其", "Turkey", "艾登省", "Aydin"},
	{"Istanbul", "土耳其", "Turkey", "伊斯坦布尔省", "Istanbul"},
	{"Karachi", "巴基斯坦", "Pakistan", "信德省", "Sindh"},
	{"Dublin", "爱尔兰", "Ireland", "", ""},
	{"Beauharnois", "加拿大", "Canada", "魁北克省", "Quebec"},
	{"Denver", "美国", "United States", "科罗拉多州", "Colorado"},
	{"Las Vegas", "美国", "United States", "内华达州", "Nevada"},
	{"Houston", "美国", "United States", "得克萨斯州", "Texas"},
	{"San Francisco", "美国", "United States", "加利福尼亚", "California"},
	{"San Diego", "美国", "United States", "加利福尼亚", "California"},
	{"Sacramento", "美国", "United States", "加利福尼亚", "California"},
	{"Fremont", "美国", "United States", "加利福尼亚", "California"},
	{"Boston", "美国", "United States", "马萨诸塞州", "Massachusetts"},
	{"Washington", "美国", "United States", "哥伦比亚特区", "District of Columbia"},
	{"Philadelphia", "美国", "United States", "宾夕法尼亚州", "Pennsylvania"},
	{"Pittsburgh", "美国", "United States", "宾夕法尼亚州", "Pennsylvania"},
	{"Charlotte", "美国", "United States", "北卡罗来纳州", "North Carolina"},
	{"Raleigh", "美国", "United States", "北卡罗来纳州", "North Carolina"},
	{"Nashville", "美国", "United States", "田纳西州", "Tennessee"},
	{"Memphis", "美国", "United States", "田纳西州", "Tennessee"},
	{"Kansas City", "美国", "United States", "密苏里州", "Missouri"},
	{"St Louis", "美国", "United States", "密苏里州", "Missouri"},
	{"Minneapolis", "美国", "United States", "明尼苏达州", "Minnesota"},
	{"Milwaukee", "美国", "United States", "威斯康星州", "Wisconsin"},
	{"Cleveland", "美国", "United States", "俄亥俄州", "Ohio"},
	{"Columbus", "美国", "United States", "俄亥俄州", "Ohio"},
	{"Cincinnati", "美国", "United States", "俄亥俄州", "Ohio"},
	{"Indianapolis", "美国", "United States", "印第安纳州", "Indiana"},
	{"Tucson", "美国", "United States", "亚利桑那州", "Arizona"},
	{"Albuquerque", "美国", "United States", "新墨西哥州", "New Mexico"},
	{"Salt Lake City", "美国", "United States", "犹他州", "Utah"},
	{"Boise", "美国", "United States", "爱达荷州", "Idaho"},
	{"Reno", "美国", "United States", "内华达州", "Nevada"},
	{"Honolulu", "美国", "United States", "夏威夷州", "Hawaii"},
	{"Anchorage", "美国", "United States", "阿拉斯加州", "Alaska"},
	{"Jacksonville", "美国", "United States", "佛罗里达州", "Florida"},
	{"Orlando", "美国", "United States", "佛罗里达州", "Florida"},
	{"New Orleans", "美国", "United States", "路易斯安那州", "Louisiana"},
	{"Oklahoma City", "美国", "United States", "俄克拉荷马州", "Oklahoma"},
	{"Austin", "美国", "United States", "得克萨斯州", "Texas"},
	{"San Antonio", "美国", "United States", "得克萨斯州", "Texas"},
	{"El Paso", "美国", "United States", "得克萨斯州", "Texas"},
	{"Bend", "美国", "United States", "俄勒冈州", "Oregon"},
	{"Spokane", "美国", "United States", "华盛顿州", "Washington"},
	{"Calgary", "加拿大", "Canada", "艾伯塔省", "Alberta"},
	{"Edmonton", "加拿大", "Canada", "艾伯塔省", "Alberta"},
	{"Ottawa", "加拿大", "Canada", "安大略省", "Ontario"},
	{"Winnipeg", "加拿大", "Canada", "曼尼托巴省", "Manitoba"},
	{"Quebec City", "加拿大", "Canada", "魁北克省", "Quebec"},
	{"Mexico City", "墨西哥", "Mexico", "", ""},
	{"Sao Paulo", "巴西", "Brazil", "", ""},
	{"Santiago", "智利", "Chile", "", ""},
	{"Buenos Aires", "阿根廷", "Argentina", "", ""},
	{"Bogota", "哥伦比亚", "Colombia", "", ""},
	{"Lima", "秘鲁", "Peru", "", ""},
	{"Manchester", "英国", "United Kingdom", "英格兰", "England"},
	{"Birmingham", "英国", "United Kingdom", "英格兰", "England"},
	{"Edinburgh", "英国", "United Kingdom", "苏格兰", "Scotland"},
	{"Glasgow", "英国", "United Kingdom", "苏格兰", "Scotland"},
	{"Cardiff", "英国", "United Kingdom", "威尔士", "Wales"},
	{"Berlin", "德国", "Germany", "", ""},
	{"Munich", "德国", "Germany", "", ""},
	{"Hamburg", "德国", "Germany", "", ""},
	{"Nuremberg", "德国", "Germany", "", ""},
	{"Stuttgart", "德国", "Germany", "", ""},
	{"Cologne", "德国", "Germany", "", ""},
	{"Dortmund", "德国", "Germany", "", ""},
	{"Rotterdam", "荷兰", "Netherlands", "", ""},
	{"Brussels", "比利时", "Belgium", "", ""},
	{"Luxembourg", "卢森堡", "Luxembourg", "", ""},
	{"Marseille", "法国", "France", "", ""},
	{"Lyon", "法国", "France", "", ""},
	{"Strasbourg", "法国", "France", "", ""},
	{"Gravelines", "法国", "France", "", ""},
	{"Madrid", "西班牙", "Spain", "", ""},
	{"Barcelona", "西班牙", "Spain", "", ""},
	{"Lisbon", "葡萄牙", "Portugal", "", ""},
	{"Milan", "意大利", "Italy", "", ""},
	{"Rome", "意大利", "Italy", "", ""},
	{"Warsaw", "波兰", "Poland", "", ""},
	{"Krakow", "波兰", "Poland", "", ""},
	{"Prague", "捷克", "Czechia", "", ""},
	{"Budapest", "匈牙利", "Hungary", "", ""},
	{"Bucharest", "罗马尼亚", "Romania", "", ""},
	{"Athens", "希腊", "Greece", "", ""},
	{"Copenhagen", "丹麦", "Denmark", "", ""},
	{"Oslo", "挪威", "Norway", "", ""},
	{"Reykjavik", "冰岛", "Iceland", "", ""},
	{"Tallinn", "爱沙尼亚", "Estonia", "", ""},
	{"Riga", "拉脱维亚", "Latvia", "", ""},
	{"Vilnius", "立陶宛", "Lithuania", "", ""},
	{"Kyiv", "乌克兰", "Ukraine", "", ""},
	{"Kiev", "乌克兰", "Ukraine", "", ""},
	{"Chisinau", "摩尔多瓦", "Moldova", "", ""},
	{"Belgrade", "塞尔维亚", "Serbia", "", ""},
	{"Zagreb", "克罗地亚", "Croatia", "", ""},
	{"Ljubljana", "斯洛文尼亚", "Slovenia", "", ""},
	{"Bratislava", "斯洛伐克", "Slovakia", "", ""},
	{"Saint Petersburg", "俄罗斯", "Russia", "", ""},
	{"Novosibirsk", "俄罗斯", "Russia", "", ""},
	{"Ankara", "土耳其", "Turkey", "", ""},
	{"Izmir", "土耳其", "Turkey", "", ""},
	{"Bursa", "土耳其", "Turkey", "", ""},
	{"Dubai", "阿联酋", "United Arab Emirates", "", ""},
	{"Doha", "卡塔尔", "Qatar", "", ""},
	{"Riyadh", "沙特阿拉伯", "Saudi Arabia", "", ""},
	{"Tel Aviv", "以色列", "Israel", "", ""},
	{"Cairo", "埃及", "Egypt", "", ""},
	{"Lagos", "尼日利亚", "Nigeria", "", ""},
	{"Nairobi", "肯尼亚", "Kenya", "", ""},
	{"Cape Town", "南非", "South Africa", "", ""},
	{"Delhi", "印度", "India", "", ""},
	{"Bangalore", "印度", "India", "", ""},
	{"Chennai", "印度", "India", "", ""},
	{"Hyderabad", "印度", "India", "", ""},
	{"Pune", "印度", "India", "", ""},
	{"Kolkata", "印度", "India", "", ""},
	{"Lahore", "巴基斯坦", "Pakistan", "", ""},
	{"Dhaka", "孟加拉国", "Bangladesh", "", ""},
	{"Bangkok", "泰国", "Thailand", "", ""},
	{"Kuala Lumpur", "马来西亚", "Malaysia", "", ""},
	{"Jakarta", "印度尼西亚", "Indonesia", "", ""},
	{"Manila", "菲律宾", "Philippines", "", ""},
	{"Ho Chi Minh", "越南", "Vietnam", "", ""},
	{"Hanoi", "越南", "Vietnam", "", ""},
	{"Shanghai", "中国", "China", "", ""},
	{"Beijing", "中国", "China", "", ""},
	{"Shenzhen", "中国", "China", "", ""},
	{"Guangzhou", "中国", "China", "", ""},
	{"Chengdu", "中国", "China", "", ""},
	{"Wuhan", "中国", "China", "", ""},
	{"Nanjing", "中国", "China", "", ""},
	{"Hangzhou", "中国", "China", "", ""},
	{"Macau", "澳门", "Macau", "", ""},
	{"Taichung", "台湾", "Taiwan", "", ""},
	{"Kaohsiung", "台湾", "Taiwan", "", ""},
	{"Busan", "韩国", "South Korea", "", ""},
	{"Nagoya", "日本", "Japan", "", ""},
	{"Fukuoka", "日本", "Japan", "", ""},
	{"Perth", "澳大利亚", "Australia", "", ""},
	{"Brisbane", "澳大利亚", "Australia", "", ""},
	{"Adelaide", "澳大利亚", "Australia", "", ""},
	{"Canberra", "澳大利亚", "Australia", "", ""},
	{"Wellington", "新西兰", "New Zealand", "", ""},
	{"Christchurch", "新西兰", "New Zealand", "", ""},
	{"Almaty", "哈萨克斯坦", "Kazakhstan", "", ""},
	{"Tbilisi", "格鲁吉亚", "Georgia", "", ""},
	{"Yerevan", "亚美尼亚", "Armenia", "", ""},
	{"Baku", "阿塞拜疆", "Azerbaijan", "", ""},
	{"Tashkent", "乌兹别克斯坦", "Uzbekistan", "", ""},
	{"Colombo", "斯里兰卡", "Sri Lanka", "", ""},
	{"Kathmandu", "尼泊尔", "Nepal", "", ""},
	{"Ulaanbaatar", "蒙古", "Mongolia", "", ""},
}

// Continent by Chinese country name, for auto-classifying a location
// input like 洛杉矶 -> 美洲 / 美国 / 加利福尼亚 / Los Angeles or
// 东京 -> 亚洲 / 日本 / 东京都 / Tokyo.
var continentByCountryZh = map[string]string{
	"美国": "美洲", "加拿大": "美洲",
	"香港": "亚洲", "日本": "亚洲", "新加坡": "亚洲", "韩国": "亚洲",
	"台湾": "亚洲", "印度": "亚洲", "巴基斯坦": "亚洲",
	"澳大利亚": "大洋洲", "新西兰": "大洋洲",
	"英国": "欧洲", "德国": "欧洲", "荷兰": "欧洲", "法国": "欧洲",
	"保加利亚": "欧洲", "俄罗斯": "欧洲", "芬兰": "欧洲", "瑞典": "欧洲",
	"瑞士": "欧洲", "奥地利": "欧洲", "土耳其": "亚洲", "爱尔兰": "欧洲",
	"南非":     "非洲",
	"墨西哥":    "美洲",
	"巴西":     "美洲",
	"智利":     "美洲",
	"阿根廷":    "美洲",
	"哥伦比亚":   "美洲",
	"秘鲁":     "美洲",
	"比利时":    "欧洲",
	"卢森堡":    "欧洲",
	"西班牙":    "欧洲",
	"葡萄牙":    "欧洲",
	"意大利":    "欧洲",
	"波兰":     "欧洲",
	"捷克":     "欧洲",
	"匈牙利":    "欧洲",
	"罗马尼亚":   "欧洲",
	"希腊":     "欧洲",
	"丹麦":     "欧洲",
	"挪威":     "欧洲",
	"冰岛":     "欧洲",
	"爱沙尼亚":   "欧洲",
	"拉脱维亚":   "欧洲",
	"立陶宛":    "欧洲",
	"乌克兰":    "欧洲",
	"摩尔多瓦":   "欧洲",
	"塞尔维亚":   "欧洲",
	"克罗地亚":   "欧洲",
	"斯洛文尼亚":  "欧洲",
	"斯洛伐克":   "欧洲",
	"阿联酋":    "亚洲",
	"卡塔尔":    "亚洲",
	"沙特阿拉伯":  "亚洲",
	"以色列":    "亚洲",
	"埃及":     "非洲",
	"尼日利亚":   "非洲",
	"肯尼亚":    "非洲",
	"孟加拉国":   "亚洲",
	"泰国":     "亚洲",
	"马来西亚":   "亚洲",
	"印度尼西亚":  "亚洲",
	"菲律宾":    "亚洲",
	"越南":     "亚洲",
	"中国":     "亚洲",
	"澳门":     "亚洲",
	"哈萨克斯坦":  "亚洲",
	"格鲁吉亚":   "亚洲",
	"亚美尼亚":   "亚洲",
	"阿塞拜疆":   "亚洲",
	"乌兹别克斯坦": "亚洲",
	"斯里兰卡":   "亚洲",
	"尼泊尔":    "亚洲",
	"蒙古":     "亚洲",
}

// canonicalizeLocation auto-recognizes a raw location string against the
// city library: case-insensitive, strips ", AZ" / ", USA" / "(...)"
// suffixes, understands airport codes (PHX -> Phoenix) and Chinese
// aliases. Returns the canonical English city name; unknown input is
// returned trimmed as-is (never guessed).
func canonicalizeLocation(input string) string {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return raw
	}
	// drop parenthetical notes
	for {
		i, j := strings.Index(raw, "("), strings.Index(raw, ")")
		if i < 0 || j < i {
			break
		}
		raw = strings.TrimSpace(raw[:i] + raw[j+1:])
	}
	parts := strings.Split(raw, ",")
	for n := len(parts); n >= 1; n-- {
		cand := strings.TrimSpace(strings.Join(parts[:n], " "))
		for _, pair := range locAliases {
			if cand == pair[0] {
				cand = pair[1]
				break
			}
		}
		for _, c := range locCityInfo {
			if strings.EqualFold(c.city, cand) {
				return c.city
			}
		}
		if city, ok := locCodeToCity[strings.ToLower(cand)]; ok {
			return city
		}
		switch strings.ToLower(strings.ReplaceAll(cand, " ", "")) {
		case "nyc", "newyorkcity":
			return "New York"
		case "la":
			return "Los Angeles"
		case "sf":
			return "San Francisco"
		case "hk", "hongkong":
			return "Hong Kong"
		case "sg":
			return "Singapore"
		case "kl":
			return "Kuala Lumpur"
		case "saltlakecity":
			return "Salt Lake"
		case "washingtondc", "dc":
			return "Washington"
		}
	}
	// "Lithuania Vilnius" / "UK Maidenhead" / "Vilnius Lithuania":
	// strip a leading/trailing country or state name and retry the city.
	{
		words := strings.Fields(strings.Join(parts, " "))
		strip := map[string]bool{"uk": true, "usa": true, "us": true, "uae": true}
		for _, c := range locCityInfo {
			for _, name := range []string{c.countryEn, c.countryZh, c.stateEn, c.stateZh} {
				if name != "" {
					strip[strings.ToLower(name)] = true
				}
			}
		}
		for len(words) > 1 {
			changed := false
			for n := len(words) - 1; n >= 1; n-- {
				if strip[strings.ToLower(strings.Join(words[:n], " "))] {
					words = words[n:]
					changed = true
					break
				}
				if strip[strings.ToLower(strings.Join(words[len(words)-n:], " "))] {
					words = words[:len(words)-n]
					changed = true
					break
				}
			}
			if !changed {
				break
			}
			cand := strings.Join(words, " ")
			for _, pair := range locAliases {
				if cand == pair[0] {
					cand = pair[1]
					break
				}
			}
			for _, c := range locCityInfo {
				if strings.EqualFold(c.city, cand) {
					return c.city
				}
			}
		}
	}
	// Unknown city with a recognized country/state suffix: keep the
	// suffix so the frontend library can still add flag + country.
	if len(parts) > 1 {
		suf := strings.TrimSpace(parts[len(parts)-1])
		if _, ok := continentByCountryZh[suf]; ok {
			return raw
		}
		switch strings.ToLower(suf) {
		case "us", "usa", "united states", "ca", "canada", "gb", "uk", "united kingdom",
			"de", "germany", "fr", "france", "nl", "netherlands", "es", "spain",
			"it", "italy", "pl", "poland", "cz", "czechia", "at", "austria",
			"ch", "switzerland", "se", "sweden", "fi", "finland", "no", "norway",
			"dk", "denmark", "ie", "ireland", "be", "belgium", "pt", "portugal",
			"gr", "greece", "hu", "hungary", "ro", "romania", "bg", "bulgaria",
			"hr", "croatia", "rs", "serbia", "ua", "ukraine", "ru", "russia",
			"tr", "turkey", "hk", "hong kong", "tw", "taiwan", "cn", "china",
			"jp", "japan", "kr", "south korea", "sg", "singapore", "my", "malaysia",
			"th", "thailand", "vn", "vietnam", "id", "indonesia", "ph", "philippines",
			"in", "india", "pk", "pakistan", "bd", "bangladesh", "ae", "united arab emirates",
			"qa", "qatar", "sa", "saudi arabia", "il", "israel", "au", "australia",
			"nz", "new zealand", "za", "south africa", "eg", "egypt", "ng", "nigeria",
			"ke", "kenya", "br", "brazil", "ar", "argentina", "cl", "chile",
			"pe", "peru", "co", "colombia", "mx", "mexico", "pa", "panama",
			"al", "ak", "az", "arizona", "ca-state", "co-state", "ct", "de-state",
			"fl", "ga", "hi", "id-state", "il-state", "in-state", "ia", "ks", "ky",
			"la-state", "me", "md", "ma", "mi", "mn", "ms", "mo", "mt", "ne", "nv",
			"nh", "nj", "nm", "ny", "nc", "nd", "oh", "ok", "or", "pa-state", "ri",
			"sc", "sd", "tn", "tx", "texas", "ut", "vt", "va", "wa", "wv", "wi", "wy", "dc":
			return raw
		}
	}
	return strings.TrimSpace(parts[0])
}

// resolveLocationInput recognizes a city input (Chinese or English)
// and returns its canonical stored name plus continent/country/state
// in Chinese. ok=false when the city is unknown.
func resolveLocationInput(input string) (name, continent, country, state string, ok bool) {
	input = canonicalizeLocation(input)
	cityEn := input
	for _, pair := range locAliases {
		if input == pair[0] {
			cityEn = pair[1]
			break
		}
	}
	for _, c := range locCityInfo {
		if strings.EqualFold(c.city, cityEn) {
			return c.city, continentByCountryZh[c.countryZh], c.countryZh, c.stateZh, true
		}
	}
	return "", "", "", "", false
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
	for _, pair := range locAliases {
		zh, en := pair[0], pair[1]
		if strings.Contains(q, zh) && !contains(terms, en) {
			terms = append(terms, en)
		}
		if strings.Contains(strings.ToLower(q), strings.ToLower(en)) && !contains(terms, zh) {
			terms = append(terms, zh)
		}
	}
	// Country / state search: a query naming a country or a state expands to
	// every city in it, so "美国" finds all US products, "加利福尼亚" finds
	// Los Angeles and San Jose, and a city search is associated with its
	// full hierarchy (country -> state -> city).
	lowerQ := strings.ToLower(q)
	for _, c := range locCityInfo {
		hit := false
		if c.countryZh != "" && strings.Contains(q, c.countryZh) {
			hit = true
		}
		if !hit && c.countryEn != "" && strings.Contains(lowerQ, strings.ToLower(c.countryEn)) {
			hit = true
		}
		if !hit && c.stateZh != "" && strings.Contains(q, c.stateZh) {
			hit = true
		}
		if !hit && c.stateEn != "" && strings.Contains(lowerQ, strings.ToLower(c.stateEn)) {
			hit = true
		}
		if hit && !contains(terms, c.city) {
			terms = append(terms, c.city)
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

// Bounds for unauthenticated product-query parameters, so a crafted
// URL cannot build an unbounded SQL statement against the single
// database connection.
const (
	maxSearchQueryRunes = 100
	maxSearchTerms      = 32
	maxCSVFilterItems   = 20
	maxFilterValueRunes = 128
	maxSuggestTerms     = 16
	maxSuggestions      = 12
)

func buildProductQuery(r *http.Request) (string, []any) {
	q := r.URL.Query()
	// Equality-filter values are length-bounded; anything longer can
	// never match a stored value anyway.
	get := func(k string) string { return truncateRunes(q.Get(k), maxFilterValueRunes) }
	// Disabled provider = all its products hidden storefront-wide
	// (delisted flag untouched, re-enabling restores them as-is).
	where := []string{"COALESCE(pr.enabled, 1) = 1"}
	params := []any{}
	monthly := `COALESCE(p.price_month, p.price_year / 12.0)`
	if s := truncateRunes(strings.TrimSpace(q.Get("q")), maxSearchQueryRunes); s != "" {
		terms := expandSearchTerms(s)
		if len(terms) > maxSearchTerms {
			terms = terms[:maxSearchTerms]
		}
		// Every in-site word is searchable: product/provider names,
		// tags, locations, specs, price, line, description, etc.
		fields := []string{
			"p.name", "p.slug", "pr.name", "pr.slug", "pr.description", "pr.company",
			"pr.region", "pr.payment_methods", "pr.refund_policy", "pr.website",
			"p.locations", "p.tags", "p.cpu_model", "p.virtualization", "p.arch",
			"p.disk_type", "p.port_speed", "p.promo_code", "p.traffic_direction",
			"p.currency", "p.stock", "CAST(p.cpu AS TEXT)", "CAST(p.ram_mb AS TEXT)",
			"CAST(p.storage_gb AS TEXT)", "CAST(p.traffic_gb AS TEXT)",
			"CAST(p.ipv4 AS TEXT)", "CAST(p.ipv6 AS TEXT)",
			"CAST(p.price_month AS TEXT)", "CAST(p.price_year AS TEXT)",
		}
		parts := make([]string, len(fields))
		for i, f := range fields {
			parts[i] = "COALESCE(" + f + ", '') LIKE ? ESCAPE '\\'"
		}
		group := "(" + strings.Join(parts, " OR ") + ")"
		groups := make([]string, len(terms))
		for i := range groups {
			groups[i] = group
		}
		where = append(where, "("+strings.Join(groups, " OR ")+")")
		for _, term := range terms {
			t := likePattern(term)
			for range fields {
				params = append(params, t)
			}
		}
		if price, err := strconv.ParseFloat(strings.TrimPrefix(s, "$"), 64); err == nil {
			where[len(where)-1] = "(" + strings.Join(groups, " OR ") + " OR ABS(COALESCE(p.price_year, -1) - ?) < 0.51 OR ABS(COALESCE(p.price_month, -1) - ?) < 0.51)"
			params = append(params, price, price)
		}
	}
	if s := truncateRunes(q.Get("locations"), 4096); s != "" {
		locs := splitCSVLimit(s, maxCSVFilterItems)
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
	if s := truncateRunes(q.Get("tags"), 4096); s != "" {
		tags := splitCSVLimit(s, maxCSVFilterItems)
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
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			where = append(where, monthly+" >= ?")
			params = append(params, f)
		}
	}
	if s := get("maxPrice"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			where = append(where, monthly+" <= ?")
			params = append(params, f)
		}
	}
	if s := get("cpu"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			where = append(where, "p.cpu >= ?")
			params = append(params, f)
		}
	}
	if s := get("ram"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			where = append(where, "p.ram_mb >= ?")
			params = append(params, f)
		}
	}
	if s := get("storage"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			where = append(where, "p.storage_gb >= ?")
			params = append(params, f)
		}
	}
	if s := get("traffic"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			where = append(where, "(p.traffic_unlimited = 1 OR p.traffic_gb >= ?)")
			params = append(params, f)
		}
	}
	if s := get("ipv4"); s != "" {
		if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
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

// splitCSVLimit is splitCSV with a cap on item count and item length,
// deduplicated — for unauthenticated CSV filter parameters.
func splitCSVLimit(s string, max int) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range splitCSV(s) {
		p = truncateRunes(p, maxFilterValueRunes)
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
		if len(out) >= max {
			break
		}
	}
	return out
}

func handleProducts(w http.ResponseWriter, r *http.Request) {
	where, params := buildProductQuery(r)
	sortParam := r.URL.Query().Get("sort")
	sort := sorts[sortParam]
	if sort == "" {
		sort = sorts["price_asc"]
	}
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	if page > 10000 {
		page = 10000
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
	query := `SELECT ` + productCols + `, pr.name AS provider_name, pr.slug AS provider_slug,
		pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
		FROM products p JOIN providers pr ON pr.id = p.provider_id
		` + where
	rows, err := db.Query(query+` ORDER BY p.featured DESC, `+sort+` LIMIT ? OFFSET ?`,
		append(params, limit, offset)...)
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
	rows.Close()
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
	locations := distinctStrs(`SELECT DISTINCT value AS v FROM products p JOIN providers pr ON pr.id = p.provider_id, json_each(p.locations) WHERE COALESCE(pr.enabled, 1) = 1 ORDER BY v`)
	tags := distinctStrs(`SELECT DISTINCT value AS v FROM products p JOIN providers pr ON pr.id = p.provider_id, json_each(p.tags) WHERE COALESCE(pr.enabled, 1) = 1 ORDER BY v`)
	var mn, mx sql.NullFloat64
	_ = db.QueryRow(`SELECT MIN(COALESCE(p.price_month, p.price_year / 12.0)) mn,
		MAX(COALESCE(p.price_month, p.price_year / 12.0)) mx FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE COALESCE(pr.enabled, 1) = 1`).Scan(&mn, &mx)
	priceMin, priceMax := 0.0, 0.0
	if mn.Valid {
		priceMin = math.Floor(mn.Float64*100) / 100
	}
	if mx.Valid {
		priceMax = math.Ceil(mx.Float64*100) / 100
	}
	ramOpts := []int64{}
	{
		rows, err := db.Query(`SELECT DISTINCT p.ram_mb AS v FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.ram_mb IS NOT NULL AND COALESCE(pr.enabled, 1) = 1 ORDER BY v`)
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
		rows, err := db.Query(`SELECT DISTINCT p.cpu AS v FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.cpu IS NOT NULL AND COALESCE(pr.enabled, 1) = 1 ORDER BY v`)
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
		"virtualizations": distinctStrs(`SELECT DISTINCT p.virtualization AS v FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.virtualization IS NOT NULL AND COALESCE(pr.enabled, 1) = 1 ORDER BY v`),
		"cpuModels":       distinctStrs(`SELECT DISTINCT p.cpu_model AS v FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.cpu_model IS NOT NULL AND COALESCE(pr.enabled, 1) = 1 ORDER BY v`),
		"diskTypes":       distinctStrs(`SELECT DISTINCT p.disk_type AS v FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.disk_type IS NOT NULL AND COALESCE(pr.enabled, 1) = 1 ORDER BY v`),
		"portSpeeds":      distinctStrs(`SELECT DISTINCT p.port_speed AS v FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.port_speed IS NOT NULL AND COALESCE(pr.enabled, 1) = 1 ORDER BY v`),
		"ramOptions":      ramOpts,
		"cpuOptions":      cpuOpts,
		"priceRange":      map[string]any{"min": priceMin, "max": priceMax},
	})
}

// Search heat: anonymous per-term counter (no user/IP recorded).
func recordSearchTerm(term string) {
	term = strings.ToLower(truncateRunes(strings.TrimSpace(term), maxSearchQueryRunes))
	if term == "" || db == nil {
		return
	}
	db.Exec(`INSERT INTO search_terms(term, hits, updated_at) VALUES(?, 1, datetime('now'))
		ON CONFLICT(term) DO UPDATE SET hits = hits + 1, updated_at = datetime('now')`, term)
}

func handleSearchHit(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Term string `json:"term"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body); err == nil {
		recordSearchTerm(body.Term)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type suggestion struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	ID    any    `json:"id"`
	Heat  int64  `json:"heat"`
}

// handleSearchSuggest: in-site word association over custom tags,
// location tags, provider names, product names and other terms
// (CPU model / virtualization), ranked by recorded search heat.
// Empty q returns the hottest searched terms.
func handleSearchSuggest(w http.ResponseWriter, r *http.Request) {
	q := truncateRunes(strings.TrimSpace(r.URL.Query().Get("q")), maxSearchQueryRunes)
	heat := map[string]int64{}
	if rows, err := db.Query(`SELECT term, hits FROM search_terms`); err == nil {
		for rows.Next() {
			var term string
			var hits int64
			if rows.Scan(&term, &hits) == nil {
				heat[term] = hits
			}
		}
		rows.Close()
	}
	out := []suggestion{}
	if q == "" {
		rows, err := db.Query(`SELECT term, hits FROM search_terms ORDER BY hits DESC, updated_at DESC LIMIT 8`)
		if err == nil {
			for rows.Next() {
				var term string
				var hits int64
				if rows.Scan(&term, &hits) == nil {
					out = append(out, suggestion{Type: "hot", Label: term, ID: term, Heat: hits})
				}
			}
			rows.Close()
		}
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": out})
		return
	}
	t := likePattern(q)
	seen := map[string]bool{}
	add := func(typ, label string, id any) {
		key := typ + "|" + strings.ToLower(label)
		if label == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, suggestion{Type: typ, Label: label, ID: id, Heat: heat[strings.ToLower(label)]})
	}
	collect := func(typ, query string, args ...any) {
		rows, err := db.Query(query, args...)
		if err != nil {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id, label string
			if rows.Scan(&id, &label) == nil {
				add(typ, label, id)
			}
		}
	}
	// Products (id as number for /product/<id>).
	if rows, err := db.Query(`SELECT p.id, p.name FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.name LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 ORDER BY p.hot_score DESC LIMIT 8`, t); err == nil {
		for rows.Next() {
			var id int64
			var name string
			if rows.Scan(&id, &name) == nil {
				add("product", name, id)
			}
		}
		rows.Close()
	}
	collect("provider", `SELECT slug, name FROM providers WHERE name LIKE ? ESCAPE '\' AND COALESCE(enabled, 1) = 1 LIMIT 5`, t)
	terms := expandSearchTerms(q)
	if len(terms) > maxSuggestTerms {
		terms = terms[:maxSuggestTerms]
	}
	for _, term := range terms {
		collect("location", `SELECT DISTINCT value, value FROM products p JOIN providers pr ON pr.id = p.provider_id, json_each(p.locations) WHERE value LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 5`, likePattern(term))
	}
	collect("tag", `SELECT DISTINCT value, value FROM products p JOIN providers pr ON pr.id = p.provider_id, json_each(p.tags) WHERE value LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 8`, t)
	collect("other", `SELECT DISTINCT cpu_model, cpu_model FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE cpu_model LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 3`, t)
	collect("other", `SELECT DISTINCT virtualization, virtualization FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE virtualization LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 3`, t)
	for _, col := range []string{"arch", "disk_type", "port_speed", "promo_code", "traffic_direction"} {
		collect("other", `SELECT DISTINCT `+col+`, `+col+` FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE `+col+` LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 3`, t)
	}
	// Spec words: 2 vCPU / 4096MB / 40GB / 1000GB style labels.
	collect("other", `SELECT DISTINCT CAST(cpu AS TEXT) || ' vCPU', CAST(cpu AS TEXT) || ' vCPU' FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE CAST(cpu AS TEXT) LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 3`, t)
	collect("other", `SELECT DISTINCT CAST(ram_mb AS TEXT) || 'MB', CAST(ram_mb AS TEXT) || 'MB' FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE CAST(ram_mb AS TEXT) LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 3`, t)
	collect("other", `SELECT DISTINCT CAST(storage_gb AS TEXT) || 'GB', CAST(storage_gb AS TEXT) || 'GB' FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE CAST(storage_gb AS TEXT) LIKE ? ESCAPE '\' AND COALESCE(pr.enabled, 1) = 1 LIMIT 3`, t)
	// Numeric input matches prices (equal or near, year/month).
	if price, err := strconv.ParseFloat(strings.TrimPrefix(q, "$"), 64); err == nil {
		if rows, err := db.Query(`SELECT p.id, p.name, p.price_year, p.price_month FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE COALESCE(pr.enabled, 1) = 1 AND (ABS(COALESCE(p.price_year, -1) - ?) < 0.51 OR ABS(COALESCE(p.price_month, -1) - ?) < 0.51) ORDER BY p.hot_score DESC LIMIT 8`, price, price); err == nil {
			for rows.Next() {
				var id int64
				var name string
				var py, pm sql.NullFloat64
				if rows.Scan(&id, &name, &py, &pm) == nil {
					label := ""
					if py.Valid && math.Abs(py.Float64-price) < 0.51 {
						label = fmt.Sprintf("$%.2f/年", py.Float64)
					} else if pm.Valid {
						label = fmt.Sprintf("$%.2f/月", pm.Float64)
					}
					if label != "" {
						add("price", label+" · "+name, id)
					}
				}
			}
			rows.Close()
		}
	}
	// Tag library words (custom/location tags not yet on a product).
	for _, e := range getTagLibrary() {
		if strings.Contains(strings.ToLower(e.Name), strings.ToLower(q)) {
			typ := "tag"
			if e.Type == "location" {
				typ = "location"
			}
			add(typ, e.Name, e.Name)
		}
	}
	ql := strings.ToLower(q)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Heat != out[j].Heat {
			return out[i].Heat > out[j].Heat
		}
		pi := strings.HasPrefix(strings.ToLower(out[i].Label), ql)
		pj := strings.HasPrefix(strings.ToLower(out[j].Label), ql)
		if pi != pj {
			return pi
		}
		return len(out[i].Label) < len(out[j].Label)
	})
	if len(out) > maxSuggestions {
		out = out[:maxSuggestions]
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
		FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.id = ? AND COALESCE(pr.enabled, 1) = 1`, id)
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
	err = db.QueryRow(`SELECT p.buy_url, p.source_url FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.id = ? AND COALESCE(pr.enabled, 1) = 1`, id).Scan(&buyURL, &sourceURL)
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

// ---- providers ----

func handleProviders(w http.ResponseWriter, r *http.Request) {
	region := r.URL.Query().Get("region")
	where := "WHERE COALESCE(pr.enabled, 1) = 1"
	var args []any
	if region == "domestic" || region == "overseas" {
		where += ` AND pr.region = ?`
		args = append(args, region)
	}
	items := listProvidersWithCounts(where, args)
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "columns": providersColumns()})
}

// providersColumns is the admin-controlled card columns (4 or 5) on
// the all-providers page.
func providersColumns() int {
	if v, ok := getSettingRaw("providers_columns"); ok && (v == "5" || v == "5.0") {
		return 5
	}
	return 4
}

func listProvidersWithCounts(where string, args []any) []map[string]any {
	rows, err := db.Query(`SELECT pr.id, pr.name, pr.slug, pr.website, pr.logo_url, pr.description, pr.company, pr.founded, pr.rating, pr.premium, pr.verified, pr.created_at, pr.telegram, pr.region, pr.is_default, pr.enabled, pr.payment_methods,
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
		var pay *string
		err := rows.Scan(&p.ID, &p.Name, &p.Slug, &p.Website, &p.LogoURL, &p.Description,
			&p.Company, &p.Founded, &p.Rating, &p.Premium, &p.Verified, &p.CreatedAt,
			&p.Telegram, &p.Region, &p.IsDefault, &p.Enabled, &pay, &pc, &isc)
		if err != nil {
			continue
		}
		items = append(items, providerPublicJSON(p, map[string]any{
			"product_count": pc, "in_stock_count": isc, "payment_methods": pay,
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
		&p.Telegram, &p.Region, &p.IsDefault, &p.Enabled)
	if err != nil || p.Enabled == 0 {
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
	var pay, contactEmail, refundPolicy *string
	_ = db.QueryRow(`SELECT payment_methods, contact_email, refund_policy FROM providers WHERE id = ?`, p.ID).Scan(&pay, &contactEmail, &refundPolicy)
	if pay != nil {
		out["payment_methods"] = *pay
	}
	if contactEmail != nil {
		out["contact_email"] = *contactEmail
	}
	if refundPolicy != nil {
		out["refund_policy"] = *refundPolicy
	}
	out["products"] = products
	writeJSON(w, http.StatusOK, out)
}

// ---- auth endpoints ----

// ---- email verification ----

// verificationCodeTTL is how long a registration verification code stays valid.
const verificationCodeTTL = 15 * time.Minute

// Test seam: registration-code mail. Production code never sets it.
var sendVerificationMailFunc = sendEmail

// sendVerificationCode generates a 6-digit code for the email, stores
// it (invalidating any earlier unused code), and emails it. It follows
// the unified email-code rules (see account.go): 60 s resend interval
// by created_at over all rows for the email, per-email/per-IP hourly
// send caps, transactional check+insert, and a failed mail send
// deletes the new row so it does not occupy the resend window.
func sendVerificationCode(email, ip string) error {
	if smtpConfig() == nil {
		return errors.New("email_not_configured")
	}
	rollback, allowed := mailCodeRateAllow("register", email, ip)
	if !allowed {
		return &codeTooFrequentError{retryAfter: int(emailCodeResendInterval.Seconds())}
	}
	// 6-digit code, crypto-random.
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		rollback()
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64()+100000)
	tx, err := db.Begin()
	if err != nil {
		rollback()
		return err
	}
	defer tx.Rollback()
	if retry := codeResendRetryAfter(tx,
		`SELECT MAX(created_at) FROM email_verifications WHERE email = ?`, email); retry > 0 {
		rollback()
		return &codeTooFrequentError{retryAfter: retry}
	}
	if _, err := tx.Exec(`UPDATE email_verifications SET used = 1 WHERE email = ? AND used = 0`, email); err != nil {
		rollback()
		return err
	}
	res, err := tx.Exec(`INSERT INTO email_verifications(email, code, expires_at)
		VALUES (?, ?, datetime('now', ?))`, email, code, fmt.Sprintf("+%d minutes", int(verificationCodeTTL.Minutes())))
	if err != nil {
		rollback()
		return err
	}
	codeID, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		rollback()
		return err
	}
	siteName := getSetting("site_name", "NodeScan")
	subject := fmt.Sprintf("[%s] %s", siteName, "邮箱验证码")
	text := fmt.Sprintf("您的注册验证码是：%s\n\n该验证码 15 分钟内有效，仅可使用一次，连续输错 5 次后需重新发送，请勿泄露给他人。\n如果这不是您的操作，请忽略本邮件。", code)
	if err := sendVerificationMailFunc(email, subject, text); err != nil {
		_, _ = db.Exec(`DELETE FROM email_verifications WHERE id = ?`, codeID)
		rollback()
		return err
	}
	return nil
}

// verifyCode checks the latest unused, unexpired code for the email,
// with the unified guess lockout and atomic consumption.
// Returns "ok"|"invalid_code[:remaining]"|"code_expired"|"code_locked".
func verifyCode(email, code string) string {
	var id int64
	var stored, expires string
	var attempts int
	err := db.QueryRow(`SELECT id, code, expires_at, attempts FROM email_verifications
		WHERE email = ? AND used = 0 ORDER BY id DESC LIMIT 1`, email).Scan(&id, &stored, &expires, &attempts)
	if err != nil {
		return "invalid_code"
	}
	if emailCodeExpired("email_verifications", id, expires) {
		return "code_expired"
	}
	return finishEmailCodeVerify("email_verifications", id, stored, code, attempts)
}

func handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	email := strings.ToLower(bodyStr(b, "email"))
	code := bodyStr(b, "code")
	if email == "" || code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_code")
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
	if _, allowed := authRateAllow(
		authRateRule{"verify_email|ip|" + clientIP(r), 30, 10 * time.Minute},
		authRateRule{"verify_email|email|" + email, 20, 10 * time.Minute},
	); !allowed {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "code_too_frequent", "retry_after_seconds": 60})
		return
	}
	switch res := verifyCode(email, code); {
	case res == "ok":
		if _, err := db.Exec(`UPDATE users SET email_verified = 1 WHERE id = ?`, user.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		user, err = getUserByID(user.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		issueAuth(w, user)
	default:
		writeEmailCodeVerifyError(w, res)
	}
}

func handleResendVerification(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	email := strings.ToLower(bodyStr(b, "email"))
	if email == "" || !emailRe.MatchString(email) {
		writeErr(w, http.StatusBadRequest, "invalid_email")
		return
	}
	user, err := getUserByEmail(email)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "email_not_found")
		return
	}
	if user.EmailVerified != 0 {
		writeErr(w, http.StatusBadRequest, "already_verified")
		return
	}
	if err := sendVerificationCode(email, clientIP(r)); err != nil {
		writeEmailCodeSendError(w, err)
		return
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
		issueAuth(w, user)
		return
	}
	if err := sendVerificationCode(email, clientIP(r)); err != nil {
		// Registration is atomic: if the code email cannot be sent, the
		// unverified account is removed so the user can simply retry.
		_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, id)
		writeEmailCodeSendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"needsVerification": true, "email": email})
}

// writeTooManyAttempts answers 429 with a Retry-After hint.
func writeTooManyAttempts(w http.ResponseWriter, retry time.Duration) {
	secs := int(retry.Seconds())
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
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
	// Brute-force throttle: per-account and per-IP failure counters
	// with a lockout (see util.go). Checked before Turnstile/password
	// work so a locked key costs almost nothing.
	ip := clientIP(r)
	accountKey := strings.ToLower(login)
	if ok, retry := loginIPLimiter.allow(ip); !ok {
		writeTooManyAttempts(w, retry)
		return
	}
	if accountKey != "" {
		if ok, retry := loginAccountLimiter.allow(accountKey); !ok {
			writeTooManyAttempts(w, retry)
			return
		}
	}
	// uidKey is set once the account is resolved, so failures via the
	// username and via the email share one per-account counter
	// instead of getting a fresh budget per spelling.
	uidKey := ""
	recordLoginFailure := func() {
		loginIPLimiter.recordFailure(ip)
		if accountKey != "" {
			loginAccountLimiter.recordFailure(accountKey)
		}
		if uidKey != "" {
			loginAccountLimiter.recordFailure(uidKey)
		}
	}
	turnstileToken := bodyStr(b, "turnstileToken")
	vt := verifyTurnstile(turnstileToken, ip)
	if vt.configured && !vt.ok {
		// Count against the IP only: a failed human-check must not
		// lock the named account for its owner.
		loginIPLimiter.recordFailure(ip)
		writeErr(w, http.StatusForbidden, "turnstile_failed")
		return
	}
	user, err := getUserByName(login)
	if err != nil {
		user, err = getUserByEmail(strings.ToLower(login))
	}
	if err != nil || user.PasswordHash == nil {
		// One error for every failure (unknown id, wrong password, no
		// password login): never reveal which part was wrong.
		recordLoginFailure()
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	uidKey = "uid:" + strconv.FormatInt(user.ID, 10)
	if ok, retry := loginAccountLimiter.allow(uidKey); !ok {
		writeTooManyAttempts(w, retry)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		recordLoginFailure()
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	// Correct password: clear the failure counters even if the account
	// still has to verify its email below.
	loginIPLimiter.reset(ip)
	if accountKey != "" {
		loginAccountLimiter.reset(accountKey)
	}
	loginAccountLimiter.reset(uidKey)
	// Unverified accounts cannot log in until they confirm the email code.
	// The email is returned so the client can open the verification step
	// even when the user logged in with a username.
	if user.EmailVerified == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": "email_not_verified", "email": user.Email})
		return
	}
	issueAuth(w, user)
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
	// Defence in depth: enforce the claims here too, not only inside
	// verifyGoogleToken (email_verified, issuer, subject, expiry).
	if err := data.validateClaims(); err != nil {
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
	if err != nil {
		// No account is bound to this Google identity. Falling back to
		// the email address is only allowed for a never-bound, verified
		// account:
		//   - an account bound to a *different* google_id must not be
		//     silently re-associated by email;
		//   - an account whose owner unbound Google must not regain
		//     Google login by email with another Google identity — it
		//     has to re-bind explicitly from the account page;
		//   - an unverified password account must not be taken over
		//     (or pre-hijacked) by linking a Google identity to it.
		byEmail, emailErr := getUserByEmail(email)
		if emailErr == nil && byEmail != nil {
			if byEmail.GoogleID != nil && *byEmail.GoogleID != "" {
				writeErr(w, http.StatusForbidden, "google_not_bound")
				return
			}
			var unbound int
			_ = db.QueryRow(`SELECT COUNT(*) FROM unbound_logins WHERE provider = 'google' AND user_id = ?`, byEmail.ID).Scan(&unbound)
			if unbound > 0 {
				writeErr(w, http.StatusForbidden, "google_not_bound")
				return
			}
			if byEmail.EmailVerified == 0 && byEmail.PasswordHash != nil {
				writeErr(w, http.StatusForbidden, "google_not_bound")
				return
			}
			if _, err := db.Exec(`UPDATE users SET google_id = ?, google_email = ?, email_verified = 1 WHERE id = ?`,
				data.Sub, email, byEmail.ID); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid_google_token")
				return
			}
			user, err = getUserByID(byEmail.ID)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, "db_error")
				return
			}
		}
	}
	if user != nil {
		if user.PasswordHash == nil && (user.Name == nil || *user.Name == "") && data.Name != "" {
			_, _ = db.Exec(`UPDATE users SET name = ? WHERE id = ?`, data.Name, user.ID)
			user, _ = getUserByID(user.ID)
		}
	} else {
		var total int64
		_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&total)
		isFirst := total == 0
		// Usernames must stay unique (they are a login credential):
		// suffix the Google display name while it is taken.
		base := data.Name
		if base == "" {
			base = strings.Split(email, "@")[0]
		}
		displayName := base
		for i := 2; ; i++ {
			var nameTaken int
			if err := db.QueryRow(`SELECT id FROM users WHERE name = ?`, displayName).Scan(&nameTaken); err != nil {
				break
			}
			displayName = fmt.Sprintf("%s%d", base, i)
		}
		// Google-verified email: no separate code check needed.
		res, err := db.Exec(`INSERT INTO users(email, password_hash, name, google_id, google_email, is_admin, email_verified)
			VALUES (?, NULL, ?, ?, ?, ?, 1)`, email, displayName, data.Sub, email, boolInt(isFirst))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_google_token")
			return
		}
		id, _ := res.LastInsertId()
		user, err = getUserByID(id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
	}
	issueAuth(w, user)
}

func handleLogout(w http.ResponseWriter, r *http.Request) {
	if requireAuth(w, r) == nil {
		return
	}
	if token := getToken(r); token != "" {
		_, _ = db.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	}
	clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleMe(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": publicUser(u)})
}

// reauthWindow is how fresh a session must be to count as
// re-authentication for an email change when no explicit proof
// (current password / old-email code) is presented.
const reauthWindow = 15 * time.Minute

func sessionRecentlyAuthenticated(r *http.Request) bool {
	token := getToken(r)
	if token == "" {
		return false
	}
	var created string
	if err := db.QueryRow(`SELECT created_at FROM sessions WHERE token = ?`, token).Scan(&created); err != nil {
		return false
	}
	at, err := time.ParseInLocation("2006-01-02 15:04:05", created, time.UTC)
	if err != nil {
		return false
	}
	age := time.Since(at)
	return age >= -5*time.Minute && age <= reauthWindow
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
	// Changing the email requires re-authentication of the *old*
	// identity on top of the session, for admins too: a stolen session
	// alone must not be able to move the account to an attacker email
	// and then recover the password. Accepted proofs, in order:
	//   1. current_password (explicit; a wrong one always fails);
	//   2. a session created within the last 15 minutes (the existing
	//      frontend has no current-password field on this form, so a
	//      fresh login is its re-authentication; older sessions must
	//      log in again or use one of the explicit proofs);
	//   3. old_email_code, a code sent to the current address (the
	//      path for passwordless Google/TG-only accounts).
	// Regular users additionally need the code sent to the *new*
	// address; admins skip that code but never the re-authentication.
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
			reauthenticated := false
			if current := bodyStr(b, "current_password"); current != "" {
				if u.PasswordHash == nil || bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(current)) != nil {
					writeErr(w, http.StatusUnauthorized, "invalid_credentials")
					return
				}
				reauthenticated = true
			} else if sessionRecentlyAuthenticated(r) {
				reauthenticated = true
			}
			if !reauthenticated && bodyStr(b, "old_email_code") == "" {
				// Reject before spending the new-email code.
				writeErr(w, http.StatusForbidden, "reauth_required")
				return
			}
			if u.IsAdmin == 0 {
				if accountCodeError(w, verifyAccountChangeCode(u.ID, accountChangeEmail, v, bodyStr(b, "email_code"))) {
					return
				}
			}
			if !reauthenticated {
				if oldCode := bodyStr(b, "old_email_code"); oldCode != "" {
					if accountCodeError(w, verifyAccountChangeCode(u.ID, accountChangeEmailOld, u.Email, oldCode)) {
						return
					}
					reauthenticated = true
				}
			}
			if !reauthenticated {
				writeErr(w, http.StatusForbidden, "reauth_required")
				return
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
		oldEmail := u.Email
		if _, err := db.Exec(`UPDATE users SET telegram_username = ?, email = ?, email_verified = 1 WHERE id = ?`,
			nullStrVal(tg), newEmail, u.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		// An email change revokes every other session and notifies
		// the old address.
		revokeOtherSessions(u.ID, getToken(r))
		notifyEmailChanged(oldEmail, newEmail)
	} else {
		_, _ = db.Exec(`UPDATE users SET telegram_username = ? WHERE id = ?`, nullStrVal(tg), u.ID)
	}
	if bodyHas(b, "notify_channel") {
		choice := strings.TrimSpace(bodyStr(b, "notify_channel"))
		if choice != "email" && choice != "telegram" && choice != "both" && choice != "none" {
			writeErr(w, http.StatusBadRequest, "invalid_notify_channel")
			return
		}
		_, _ = db.Exec(`UPDATE users SET notify_channel = ? WHERE id = ?`, choice, u.ID)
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
		WHERE s.user_id = ? AND COALESCE(pr.enabled, 1) = 1 ORDER BY s.created_at DESC`, u.ID)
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
	hasTG := (u.TelegramUsername != nil && *u.TelegramUsername != "") || (u.TgChatID != nil && *u.TgChatID != "")
	if !hasTG && u.Email == "" {
		writeErr(w, http.StatusBadRequest, "needs_contact")
		return
	}
	res, _ := db.Exec(`INSERT OR IGNORE INTO subscriptions(user_id, product_id) VALUES (?, ?)`, u.ID, productID)
	if n, _ := res.RowsAffected(); n > 0 {
		go notifySubscriptionChange(u, productID, true)
	}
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
	res, _ := db.Exec(`DELETE FROM subscriptions WHERE user_id = ? AND product_id = ?`, u.ID, id)
	if n, _ := res.RowsAffected(); n > 0 {
		go notifySubscriptionChange(u, id, false)
	}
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
// Forwarding headers are honoured only with TRUST_PROXY=1 (see
// trustProxy): otherwise any client that can reach the origin
// directly could forge CF-Connecting-IP / X-Forwarded-For and bypass
// every per-IP rate limit (login, guest messages, subscriptions).
// Header values must parse as IPs; garbage falls back to RemoteAddr.
func clientIP(r *http.Request) string {
	if trustProxy() {
		if ip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); ip != "" && net.ParseIP(ip) != nil {
			return ip
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if ip := strings.TrimSpace(strings.Split(xff, ",")[0]); net.ParseIP(ip) != nil {
				return ip
			}
		}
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

// guestSubscriptionContactCap bounds how many products one contact
// (email or Telegram handle) can be subscribed to as a guest, so the
// endpoint cannot be used to flood a victim with restock notices.
const guestSubscriptionContactCap = 50

var telegramHandleRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

func handleGuestSubscriptionCreate(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	productID, ok := bodyInt(b, "product_id")
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	email := strings.ToLower(strings.TrimSpace(bodyStr(b, "email")))
	telegram := strings.TrimPrefix(strings.TrimSpace(bodyStr(b, "telegram")), "@")
	if email == "" && telegram == "" {
		writeErr(w, http.StatusBadRequest, "needs_contact")
		return
	}
	if email != "" && (len(email) > 254 || !emailRe.MatchString(email)) {
		writeErr(w, http.StatusBadRequest, "bad_email")
		return
	}
	if telegram != "" && !telegramHandleRe.MatchString(telegram) {
		writeErr(w, http.StatusBadRequest, "bad_telegram")
		return
	}
	var exists int
	if err := db.QueryRow(`SELECT id FROM products WHERE id = ?`, productID).Scan(&exists); err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	// Idempotent re-subscribe of the same product+contact stays free
	// and does not consume rate-limit or cap budget.
	var already int
	if err := db.QueryRow(`SELECT id FROM guest_subscriptions WHERE product_id = ? AND email = ? AND telegram = ?`,
		productID, email, telegram).Scan(&already); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	// Rate limits: per IP and per contact (either channel).
	if ok, retry := guestSubIPLimiter.hit(clientIP(r)); !ok {
		writeTooManyAttempts(w, retry)
		return
	}
	contactKey := email
	if contactKey == "" {
		contactKey = "tg:" + strings.ToLower(telegram)
	}
	if ok, retry := guestSubContactLimiter.hit(contactKey); !ok {
		writeTooManyAttempts(w, retry)
		return
	}
	// Per-contact total cap across all products.
	if email != "" && countQuery(`SELECT COUNT(*) FROM guest_subscriptions WHERE email = ?`, email) >= guestSubscriptionContactCap {
		writeErr(w, http.StatusTooManyRequests, "subscription_limit")
		return
	}
	if telegram != "" && countQuery(`SELECT COUNT(*) FROM guest_subscriptions WHERE telegram = ?`, telegram) >= guestSubscriptionContactCap {
		writeErr(w, http.StatusTooManyRequests, "subscription_limit")
		return
	}
	_, err := db.Exec(`INSERT OR IGNORE INTO guest_subscriptions (product_id, email, telegram) VALUES (?, ?, ?)`, productID, email, telegram)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
