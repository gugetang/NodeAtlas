// HTTP handlers: public API, auth, account/subscriptions.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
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

type googleTokenInfo struct {
	Aud   string `json:"aud"`
	Email string `json:"email"`
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Exp   int64  `json:"exp"`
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
	if data.Email == "" {
		return nil, errors.New("invalid_google_token")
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
		"timezone":               projectTimezone(),
		"showRulesMenu":          showRulesMenu(),
		"tagLibrary":             getTagLibrary(),
		"promoLinks":             publicPromoLinks(),
		"siteName":               envOrSetting("SITE_NAME", "site_name", "NodeAtlas"),
		"siteLogo":               envOrSetting("SITE_LOGO", "site_logo", "/logo.png"),
		"siteNameSize":           settingInt("site_name_size", 28),
		"siteLogoSize":           settingInt("site_logo_size", 38),
		"siteIntro":              envOrSetting("SITE_INTRO", "site_intro", ""),
		"footerEmail":            settingOrEmpty("footer_email"),
		"footerTelegram":         settingOrEmpty("footer_telegram"),
		"footerGithub":           settingOrEmpty("footer_github"),
		"changelog":              settingOrEmpty("changelog"),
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
		"inStock":       countQuery(`SELECT COUNT(*) FROM products WHERE stock = 'in' AND COALESCE(delisted, 0) = 0`),
		"providers":     countQuery(`SELECT COUNT(*) FROM providers`),
		"totalProducts": countQuery(`SELECT COUNT(*) FROM products`),
		"subscriptions": countQuery(`SELECT COUNT(*) FROM subscriptions`) + countQuery(`SELECT COUNT(*) FROM rule_subscriptions`),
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

// homeMapLocations aggregates every catalog location for the homepage
// datacenter map: per city, the providers present and plan counts.
func homeMapLocations() []map[string]any {
	rows, err := db.Query(`SELECT je.value, pr.name, COUNT(DISTINCT p.id),
		SUM(CASE WHEN p.stock = 'in' AND COALESCE(p.delisted, 0) = 0 THEN 1 ELSE 0 END)
		FROM products p JOIN providers pr ON pr.id = p.provider_id,
		json_each(p.locations) je
		WHERE je.value != ''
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
		"inStock":       countQuery(`SELECT COUNT(*) FROM products WHERE stock = 'in' AND COALESCE(delisted, 0) = 0`),
		"providers":     countQuery(`SELECT COUNT(*) FROM providers`),
		"totalProducts": countQuery(`SELECT COUNT(*) FROM products`),
		"subscriptions": countQuery(`SELECT COUNT(*) FROM subscriptions`) + countQuery(`SELECT COUNT(*) FROM rule_subscriptions`),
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
		"stats":        stats,
		"mapLocations": homeMapLocations(),
		"hot":      query(`ORDER BY p.hot_score DESC, p.views DESC LIMIT 3`),
		"featured": query(`AND p.featured = 1 ORDER BY p.hot_score DESC LIMIT 3`),
		"recent":   query(`ORDER BY p.created_at DESC, p.id DESC LIMIT 3`),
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
	"南非": "非洲",
	"墨西哥": "美洲",
	"巴西": "美洲",
	"智利": "美洲",
	"阿根廷": "美洲",
	"哥伦比亚": "美洲",
	"秘鲁": "美洲",
	"比利时": "欧洲",
	"卢森堡": "欧洲",
	"西班牙": "欧洲",
	"葡萄牙": "欧洲",
	"意大利": "欧洲",
	"波兰": "欧洲",
	"捷克": "欧洲",
	"匈牙利": "欧洲",
	"罗马尼亚": "欧洲",
	"希腊": "欧洲",
	"丹麦": "欧洲",
	"挪威": "欧洲",
	"冰岛": "欧洲",
	"爱沙尼亚": "欧洲",
	"拉脱维亚": "欧洲",
	"立陶宛": "欧洲",
	"乌克兰": "欧洲",
	"摩尔多瓦": "欧洲",
	"塞尔维亚": "欧洲",
	"克罗地亚": "欧洲",
	"斯洛文尼亚": "欧洲",
	"斯洛伐克": "欧洲",
	"阿联酋": "亚洲",
	"卡塔尔": "亚洲",
	"沙特阿拉伯": "亚洲",
	"以色列": "亚洲",
	"埃及": "非洲",
	"尼日利亚": "非洲",
	"肯尼亚": "非洲",
	"孟加拉国": "亚洲",
	"泰国": "亚洲",
	"马来西亚": "亚洲",
	"印度尼西亚": "亚洲",
	"菲律宾": "亚洲",
	"越南": "亚洲",
	"中国": "亚洲",
	"澳门": "亚洲",
	"哈萨克斯坦": "亚洲",
	"格鲁吉亚": "亚洲",
	"亚美尼亚": "亚洲",
	"阿塞拜疆": "亚洲",
	"乌兹别克斯坦": "亚洲",
	"斯里兰卡": "亚洲",
	"尼泊尔": "亚洲",
	"蒙古": "亚洲",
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
			"al", "ak", "az", "arizona", "ar", "ca-state", "co-state", "ct", "de-state",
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

func buildProductQuery(r *http.Request) (string, []any) {
	q := r.URL.Query()
	get := func(k string) string { return q.Get(k) }
	where := []string{}
	params := []any{}
	monthly := `COALESCE(p.price_month, p.price_year / 12.0)`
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
	// Quick filters: quick=in|cn2|9929|cheap (comma list allowed).
	applyQuickFilters(r, &where, &params)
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
	sortParam := r.URL.Query().Get("sort")
	sort := sorts[sortParam]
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

// ---- providers ----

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
	rows, err := db.Query(`SELECT pr.id, pr.name, pr.slug, pr.website, pr.logo_url, pr.description, pr.company, pr.founded, pr.rating, pr.premium, pr.verified, pr.created_at, pr.telegram, pr.region, pr.is_default, pr.payment_methods,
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
			&p.Telegram, &p.Region, &p.IsDefault, &pay, &pc, &isc)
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
	var pay *string
	_ = db.QueryRow(`SELECT payment_methods FROM providers WHERE id = ?`, p.ID).Scan(&pay)
	if pay != nil {
		out["payment_methods"] = *pay
	}
	out["products"] = products
	writeJSON(w, http.StatusOK, out)
}

// ---- auth endpoints ----

// ---- email verification ----

// verificationCodeTTL is how long a registration verification code stays valid.
const verificationCodeTTL = 15 * time.Minute

// sendVerificationCode generates a 6-digit code for the email, stores it
// (invalidating any earlier unused code), and emails it. It returns an error
// when SMTP is not configured or the send fails.
func sendVerificationCode(email string) error {
	if smtpConfig() == nil {
		return errors.New("email_not_configured")
	}
	// 6-digit code, crypto-random.
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%06d", n.Int64()+100000)
	_, _ = db.Exec(`UPDATE email_verifications SET used = 1 WHERE email = ? AND used = 0`, email)
	_, err = db.Exec(`INSERT INTO email_verifications(email, code, expires_at)
		VALUES (?, ?, datetime('now', ?))`, email, code, fmt.Sprintf("+%d minutes", int(verificationCodeTTL.Minutes())))
	if err != nil {
		return err
	}
	siteName := getSetting("site_name", "NodeAtlas")
	subject := fmt.Sprintf("[%s] %s", siteName, "邮箱验证码")
	text := fmt.Sprintf("您的注册验证码是：%s\n\n该验证码 15 分钟内有效，请勿泄露给他人。\n如果这不是您的操作，请忽略本邮件。", code)
	if err := sendEmail(email, subject, text); err != nil {
		return err
	}
	return nil
}

// verifyCode checks the latest unused, unexpired code for the email.
// It returns ("ok"|"invalid_code"|"code_expired", matched).
func verifyCode(email, code string) string {
	var stored, expires string
	err := db.QueryRow(`SELECT code, expires_at FROM email_verifications
		WHERE email = ? AND used = 0 ORDER BY id DESC LIMIT 1`, email).Scan(&stored, &expires)
	if err != nil {
		return "invalid_code"
	}
	if stored != strings.TrimSpace(code) {
		return "invalid_code"
	}
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired != 0 {
		return "code_expired"
	}
	_, _ = db.Exec(`UPDATE email_verifications SET used = 1 WHERE email = ? AND code = ? AND used = 0`, email, stored)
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
		user, err = getUserByID(user.ID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		issueAuth(w, user)
	case "code_expired":
		writeErr(w, http.StatusBadRequest, "code_expired")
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
	user, err := getUserByEmail(email)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "email_not_found")
		return
	}
	if user.EmailVerified != 0 {
		writeErr(w, http.StatusBadRequest, "already_verified")
		return
	}
	if err := sendVerificationCode(email); err != nil {
		if err.Error() == "email_not_configured" {
			writeErr(w, http.StatusServiceUnavailable, "email_not_configured")
			return
		}
		writeErr(w, http.StatusInternalServerError, "email_send_failed")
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
	if err := sendVerificationCode(email); err != nil {
		// Registration is atomic: if the code email cannot be sent, the
		// unverified account is removed so the user can simply retry.
		_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, id)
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
	user, err := getUserByName(login)
	if err != nil {
		user, err = getUserByEmail(strings.ToLower(login))
	}
	if err != nil || user.PasswordHash == nil {
		// One error for every failure (unknown id, wrong password, no
		// password login): never reveal which part was wrong.
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(password)); err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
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
		user, err = getUserByEmail(email)
	}
	if err == nil && user != nil {
		if user.GoogleID == nil || *user.GoogleID == "" {
			_, _ = db.Exec(`UPDATE users SET google_id = ? WHERE id = ?`, data.Sub, user.ID)
		}
		if user.PasswordHash == nil && (user.Name == nil || *user.Name == "") && data.Name != "" {
			_, _ = db.Exec(`UPDATE users SET name = ? WHERE id = ?`, data.Name, user.ID)
		}
		// Google has verified this email, so the account is verified too.
		if user.EmailVerified == 0 {
			_, _ = db.Exec(`UPDATE users SET email_verified = 1 WHERE id = ?`, user.ID)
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
		res, err := db.Exec(`INSERT INTO users(email, password_hash, name, google_id, is_admin, email_verified)
			VALUES (?, NULL, ?, ?, ?, 1)`, email, displayName, data.Sub, boolInt(isFirst))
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
	// Changing the email needs a verification code sent to the *new*
	// address — for regular users. Admins skip the code step (the new
	// address is still checked for format and uniqueness). The new
	// address is trusted immediately once the code checks out.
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
			if u.IsAdmin == 0 {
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
		_, _ = db.Exec(`UPDATE users SET telegram_username = ?, email = ?, email_verified = 1 WHERE id = ?`,
			nullStrVal(tg), newEmail, u.ID)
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
	if email != "" && !strings.Contains(email, "@") {
		writeErr(w, http.StatusBadRequest, "bad_email")
		return
	}
	var exists int
	if err := db.QueryRow(`SELECT id FROM products WHERE id = ?`, productID).Scan(&exists); err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	_, err := db.Exec(`INSERT OR IGNORE INTO guest_subscriptions (product_id, email, telegram) VALUES (?, ?, ?)`, productID, email, telegram)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
