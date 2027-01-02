package main

// Backend upgrade: stock-event timeline, quick filters, provider
// templates and add-product-from-URL.
//
// Everything here is additive: existing tables, subscriptions and the
// original_price/original_period display data are untouched.

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---- quick filters ----

// quickValues parses ?quick= (single value or comma-separated list).
func quickValues(r *http.Request) []string {
	return splitCSV(strings.ToLower(r.URL.Query().Get("quick")))
}

func quickHas(r *http.Request, want string) bool {
	for _, q := range quickValues(r) {
		if q == want {
			return true
		}
	}
	return false
}

// applyQuickFilters adds the quick=in|cn2|9929|cheap conditions to
// the product query.
func applyQuickFilters(r *http.Request, where *[]string, params *[]any) {
	for _, q := range quickValues(r) {
		switch q {
		case "in":
			*where = append(*where, "p.stock = 'in'", "COALESCE(p.delisted, 0) = 0")
		case "cn2":
			*where = append(*where, "(UPPER(p.tags) LIKE '%CN2%' OR UPPER(p.name) LIKE '%CN2%')")
		case "9929":
			*where = append(*where, "(p.tags LIKE '%9929%' OR p.name LIKE '%9929%')")
		case "cheap":
			// 年付 <= 20 或 月付 <= 2 (either billing cycle qualifies).
			*where = append(*where, "((p.price_year IS NOT NULL AND p.price_year <= 20) OR (p.price_month IS NOT NULL AND p.price_month <= 2))")
		}
	}
}

// ---- stock events ----

type stockEventInput struct {
	ProductID  int64
	ProviderID int64
	EventType  string // restock|soldout|location|qty|new|let_offer
	PrevStock  string
	NewStock   string
	PrevQty    int
	NewQty     int
	Locations  []string
	Detail     string
}

var stockEventTypes = map[string]bool{
	"restock": true, "soldout": true, "location": true, "qty": true, "new": true, "let_offer": true,
}

// recordStockEvent inserts one timeline event, deduplicated: the same
// product + type + detail within 60 seconds is recorded only once
// (the fast lane probes every ~30s, so a flapping verdict must not
// spam the timeline). Returns true when a row was inserted.
func recordStockEvent(in stockEventInput) bool {
	if db == nil || in.ProductID <= 0 || in.ProviderID <= 0 || !stockEventTypes[in.EventType] {
		return false
	}
	if in.EventType == "new" && in.NewStock == "" {
		in.NewStock = "unknown"
	}
	var dup int
	err := db.QueryRow(`SELECT COUNT(*) FROM stock_events
		WHERE product_id = ? AND event_type = ? AND detail = ?
		AND created_at >= datetime('now', '-60 seconds')`,
		in.ProductID, in.EventType, in.Detail).Scan(&dup)
	if err != nil || dup > 0 {
		return false
	}
	_, err = db.Exec(`INSERT INTO stock_events(product_id, provider_id, event_type,
		prev_stock, new_stock, prev_qty, new_qty, locations, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.ProductID, in.ProviderID, in.EventType, in.PrevStock, in.NewStock,
		in.PrevQty, in.NewQty, toJSONStr(in.Locations), in.Detail)
	return err == nil
}

// recordProbeEvents translates one probe verdict into timeline events.
// qty is the orderable-location count: prevQty counts only while the
// plan was in stock, newQty only while it is in stock now (a sold-out
// plan has 0 orderable locations even though the stored location list
// is kept for display). locs is nil when the probe could not read the
// orderable locations (non-WHMCS); then location/qty events are
// skipped rather than guessed. Returns how many events were recorded.
func recordProbeEvents(p *productJSON, prev, next string, prevLocs, locs []string) int {
	prevQty, newQty := 0, 0
	if prev == "in" {
		prevQty = len(prevLocs)
	}
	effectiveLocs := prevLocs
	if len(locs) > 0 {
		effectiveLocs = locs
	}
	if next == "in" {
		newQty = len(effectiveLocs)
	}
	base := stockEventInput{
		ProductID: p.ID, ProviderID: p.ProviderID,
		PrevStock: prev, NewStock: next, PrevQty: prevQty, NewQty: newQty,
	}
	recorded := 0
	record := func(in stockEventInput) {
		if recordStockEvent(in) {
			recorded++
		}
	}
	switch {
	case prev == "out" && next == "in":
		in := base
		in.EventType = "restock"
		in.Locations = effectiveLocs
		in.Detail = strings.Join(effectiveLocs, ",")
		record(in)
	case prev == "in" && next == "out":
		in := base
		in.EventType = "soldout"
		in.Locations = prevLocs
		in.Detail = strings.Join(prevLocs, ",")
		record(in)
	case prev == "in" && next == "in" && len(locs) > 0 && len(prevLocs) > 0:
		old := map[string]bool{}
		for _, l := range prevLocs {
			old[l] = true
		}
		var added, removed []string
		cur := map[string]bool{}
		for _, l := range locs {
			cur[l] = true
			if !old[l] {
				added = append(added, l)
			}
		}
		for _, l := range prevLocs {
			if !cur[l] {
				removed = append(removed, l)
			}
		}
		if len(added) > 0 || len(removed) > 0 {
			parts := []string{}
			if len(added) > 0 {
				parts = append(parts, "+"+strings.Join(added, ","))
			}
			if len(removed) > 0 {
				parts = append(parts, "-"+strings.Join(removed, ","))
			}
			in := base
			in.EventType = "location"
			in.Locations = locs
			in.Detail = strings.Join(parts, ";")
			record(in)
		}
		if len(added) == 0 && len(removed) == 0 && len(locs) != len(prevLocs) {
			in := base
			in.EventType = "qty"
			in.Locations = locs
			in.Detail = fmt.Sprintf("%d->%d", len(prevLocs), len(locs))
			record(in)
		}
	}
	return recorded
}

// stockEventJSON is one timeline row joined with provider/product.
type stockEventJSON struct {
	ID             int64    `json:"id"`
	ProductID      int64    `json:"product_id"`
	ProviderID     int64    `json:"provider_id"`
	EventType      string   `json:"event_type"`
	PrevStock      string   `json:"prev_stock"`
	NewStock       string   `json:"new_stock"`
	PrevQty        int64    `json:"prev_qty"`
	NewQty         int64    `json:"new_qty"`
	Locations      []string `json:"locations"`
	Detail         string   `json:"detail"`
	CreatedAt      string   `json:"created_at"`
	ProviderName   string   `json:"provider_name"`
	ProviderSlug   *string  `json:"provider_slug,omitempty"`
	ProviderLogo   *string  `json:"provider_logo,omitempty"`
	ProductName    string   `json:"product_name"`
	PriceMonth     *float64 `json:"price_month"`
	PriceYear      *float64 `json:"price_year"`
	Price          *float64 `json:"price"` // monthly-equivalent display price
	Currency       *string  `json:"currency"`
	OriginalPrice  *float64 `json:"original_price,omitempty"`
	OriginalPeriod *string  `json:"original_period,omitempty"`
	BuyURL         *string  `json:"buy_url"`
	Stock          *string  `json:"stock,omitempty"`
	// Source labels where the event came from: "LowEndTalk" for
	// let_offer rows, "补货监控" for probe/restock rows. SourceURL is
	// the LET thread for let_offer rows.
	Source    string  `json:"source"`
	SourceURL *string `json:"source_url,omitempty"`
	// Display split for the two-line event row: Config links to the
	// product page, Extras/Title/PromoCode/source go on line two.
	Config    string `json:"config,omitempty"`
	Extras    string `json:"extras,omitempty"`
	Title     string `json:"title,omitempty"`
	PromoCode string `json:"promo_code,omitempty"`
}

// eventExtraRe marks product-name segments that are extras (refund,
// payment, panel...) rather than plan config.
var eventExtraRe = regexp.MustCompile(`退款|付款[:：]|免安装费|面板$|^(NAT|BGP)$|DDoS|快照|备份|黑色星期五|网络星期一|限时抢购|圣诞|新年促销|年末促销|周年庆|夏季促销|冬季促销|双11|万圣节|情人节|续费同价|活动`)

// splitEventName splits a LET product name ("1 vCore / 1GB RAM / ... /
// IPv4+IPv6 · 7天退款 · 付款:paypal/crypto") into config and extras.
func splitEventName(name string) (config, extras string) {
	parts := strings.Split(name, " · ")
	var cfg, ext []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(ext) > 0 || (len(cfg) > 0 && eventExtraRe.MatchString(p)) {
			ext = append(ext, p)
		} else {
			cfg = append(cfg, p)
		}
	}
	return strings.Join(cfg, " · "), strings.Join(ext, " · ")
}

var eventPromoRe = regexp.MustCompile(`\s*·\s*优惠码\s*([A-Za-z0-9][A-Za-z0-9\-_]*)\s*$`)

// fillEventDisplay derives config/extras/title/promo from existing fields.
func fillEventDisplay(ev *stockEventJSON, promoCode *string) {
	ev.Config, ev.Extras = splitEventName(ev.ProductName)
	if promoCode != nil {
		ev.PromoCode = strings.TrimSpace(*promoCode)
	}
	if ev.EventType == "let_offer" {
		title := strings.TrimSpace(ev.Detail)
		if m := eventPromoRe.FindStringSubmatch(title); m != nil {
			if ev.PromoCode == "" {
				ev.PromoCode = m[1]
			}
			title = strings.TrimSpace(eventPromoRe.ReplaceAllString(title, ""))
		}
		ev.Title = title
	}
}

// listStockEvents returns the newest events first (limit capped 100).
func listStockEvents(limit int) []stockEventJSON {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	out := []stockEventJSON{}
	if db == nil {
		return out
	}
	rows, err := db.Query(`SELECT e.id, e.product_id, e.provider_id, e.event_type,
		e.prev_stock, e.new_stock, e.prev_qty, e.new_qty, e.locations, e.detail, e.created_at,
		pr.name, pr.slug, pr.logo_url, p.name, p.price_month, p.price_year, p.currency,
		p.original_price, p.original_period, p.buy_url, p.stock, p.source_url,
		p.promo_code, COALESCE(li.source, '')
		FROM stock_events e
		JOIN products p ON p.id = e.product_id
		JOIN providers pr ON pr.id = e.provider_id
		LEFT JOIN let_ingests li ON li.event_id = e.id
		WHERE COALESCE(pr.enabled, 1) = 1
		ORDER BY e.created_at DESC, e.id DESC LIMIT ?`, limit)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var ev stockEventJSON
		var locs, ingestSource string
		var promoCode *string
		if err := rows.Scan(&ev.ID, &ev.ProductID, &ev.ProviderID, &ev.EventType,
			&ev.PrevStock, &ev.NewStock, &ev.PrevQty, &ev.NewQty, &locs, &ev.Detail,
			&ev.CreatedAt, &ev.ProviderName, &ev.ProviderSlug, &ev.ProviderLogo, &ev.ProductName,
			&ev.PriceMonth, &ev.PriceYear, &ev.Currency,
			&ev.OriginalPrice, &ev.OriginalPeriod, &ev.BuyURL, &ev.Stock, &ev.SourceURL, &promoCode, &ingestSource); err != nil {
			continue
		}
		ev.Locations = jsonStrSlice(locs)
		if ev.EventType == "let_offer" {
			ev.Source = ingestSource
			if ev.Source == "" {
				ev.Source = "LowEndTalk"
			}
		} else {
			ev.Source = "补货监控"
			ev.SourceURL = nil
		}
		fillEventDisplay(&ev, promoCode)
		if ev.PriceMonth != nil {
			ev.Price = ev.PriceMonth
		} else if ev.PriceYear != nil {
			m := *ev.PriceYear / 12
			ev.Price = &m
		}
		out = append(out, ev)
	}
	return out
}

func handleStockEvents(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 20)
	writeJSON(w, http.StatusOK, map[string]any{"items": listStockEvents(limit)})
}

// ---- provider templates ----

// providerTemplate is a one-click provider preset for the admin UI.
type providerTemplate struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Website     string `json:"website"`
	WHMCSBase   string `json:"whmcs_base"`
	ScrapeURL   string `json:"scrape_url"`
	Description string `json:"description"`
	Note        string `json:"note"`
}

var providerTemplates = []providerTemplate{
	{
		Name: "搬瓦工 BandwagonHost", Slug: "bandwagonhost",
		Website: "https://bandwagonhost.com", WHMCSBase: "https://bandwagonhost.com",
		ScrapeURL:   "https://bandwagonhost.com/vps-hosting.php",
		Description: "CN2 GIA / CN2 GT 优化线路，洛杉矶等机房；WHMCS 订购链接 cart.php?a=add&pid=N 可用快车道探针。",
	},
	{
		Name: "DMIT", Slug: "dmit",
		Website: "https://www.dmit.io", WHMCSBase: "https://www.dmit.io",
		ScrapeURL:   "https://www.dmit.io/",
		Description: "CN2 GIA / 9929 / CMIN2 高端优化线路（洛杉矶、香港、东京等）；站点有 Cloudflare，抓取可能需存档快照，WHMCS pid 链接可探针。",
	},
	{
		Name: "GreenCloud", Slug: "greencloud",
		Website: "https://greencloudvps.com", WHMCSBase: "https://greencloudvps.com/billing",
		ScrapeURL:   "https://greencloudvps.com/",
		Description: "亚太/欧美多机房，Ryzen/EPYC 套餐与特价活动多；WHMCS 在 /billing 下，cart.php?a=add&pid=N 可探针。",
	},
	{
		Name: "RackNerd", Slug: "racknerd",
		Website: "https://www.racknerd.com", WHMCSBase: "https://my.racknerd.com",
		ScrapeURL:   "https://www.racknerd.com/specials/",
		Description: "低价特价机主力，年付小鸡多；specials 页自动发现新 pid，快车道 30s 探针盯补货与机房。",
	},
	{
		Name: "BuyVM", Slug: "buyvm",
		Website: "https://buyvm.net", WHMCSBase: "https://my.frantech.ca",
		ScrapeURL:   "https://buyvm.net/kvm-dedicated-server-slices/",
		Description: "KVM Slice 系列，拉斯维加斯/卢森堡/纽约等，常年缺货需盯补货；WHMCS 在 my.frantech.ca。",
	},
	{
		Name: "Rabisu", Slug: "rabisu",
		Website: "https://rabisu.com", WHMCSBase: "https://rabisu.com",
		ScrapeURL:   "https://rabisu.com/",
		Description: "土耳其商家，低价大流量/大硬盘套餐；WHMCS 订购链接 cart.php?a=add&pid=N 可探针。",
	},
	{
		Name: "RakSmart", Slug: "raksmart",
		Website: "https://www.raksmart.com", WHMCSBase: "https://billing.raksmart.com",
		ScrapeURL:   "https://www.raksmart.com/",
		Description: "香港/美国等机房，中文站；订购走 billing.raksmart.com/ec/price?pid=N（非标准 WHMCS），已有专用探针。",
	},
}

func init() {
	for i := range providerTemplates {
		providerTemplates[i].Note = providerTemplates[i].Description
	}
}

// findProviderTemplate matches by slug, exact name, or name substring
// (so "bandwagonhost", "搬瓦工" and "DMIT" all resolve).
func findProviderTemplate(key string) *providerTemplate {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	for i := range providerTemplates {
		t := &providerTemplates[i]
		if strings.EqualFold(t.Slug, key) || strings.EqualFold(t.Name, key) {
			return t
		}
	}
	for i := range providerTemplates {
		t := &providerTemplates[i]
		if strings.Contains(strings.ToLower(t.Name), strings.ToLower(key)) {
			return t
		}
	}
	return nil
}

func getProviderBySlug(slug string) (*providerRow, error) {
	p := &providerRow{}
	err := db.QueryRow(`SELECT `+providerCols+` FROM providers WHERE slug = ?`, slug).Scan(
		&p.ID, &p.Name, &p.Slug, &p.Website, &p.LogoURL, &p.Description,
		&p.Company, &p.Founded, &p.Rating, &p.Premium, &p.Verified, &p.CreatedAt,
		&p.Telegram, &p.Region, &p.IsDefault, &p.Enabled)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func getProviderByID(id int64) (*providerRow, error) {
	p := &providerRow{}
	err := db.QueryRow(`SELECT `+providerCols+` FROM providers WHERE id = ?`, id).Scan(
		&p.ID, &p.Name, &p.Slug, &p.Website, &p.LogoURL, &p.Description,
		&p.Company, &p.Founded, &p.Rating, &p.Premium, &p.Verified, &p.CreatedAt,
		&p.Telegram, &p.Region, &p.IsDefault, &p.Enabled)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func handleAdminProviderTemplates(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": providerTemplates})
}

// handleAdminProviderFromTemplate creates a provider from a preset.
// Idempotent: when the slug already exists the existing row is
// returned (existed=true) and nothing is duplicated or overwritten.
func handleAdminProviderFromTemplate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	key := bodyStr(b, "template")
	if key == "" {
		key = bodyStr(b, "slug")
	}
	if key == "" {
		key = bodyStr(b, "name")
	}
	tpl := findProviderTemplate(key)
	if tpl == nil {
		writeErr(w, http.StatusNotFound, "template_not_found")
		return
	}
	if existing, err := getProviderBySlug(tpl.Slug); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": existing.ID, "existed": true, "created": false,
			"provider": providerRawJSON(existing), "template": tpl,
		})
		return
	}
	res, err := db.Exec(`INSERT INTO providers(name, slug, website, description, verified)
		VALUES (?, ?, ?, ?, 1)`, tpl.Name, tpl.Slug, tpl.Website, tpl.Description)
	if err != nil {
		// Slug race / unique conflict: return whoever won.
		if existing, err2 := getProviderBySlug(tpl.Slug); err2 == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"id": existing.ID, "existed": true, "created": false,
				"provider": providerRawJSON(existing), "template": tpl,
			})
			return
		}
		writeErr(w, http.StatusBadRequest, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	// Point the scraper at the template's entry page (only for the
	// freshly created provider; existing configs are never touched).
	if _, ok := getScrapeConfig(id); !ok && tpl.ScrapeURL != "" {
		_ = putScrapeConfig(id, &scrapeConfig{EntryURL: tpl.ScrapeURL})
	}
	created, _ := getProviderByID(id)
	out := map[string]any{
		"id": id, "existed": false, "created": true,
		"template": tpl,
	}
	if created != nil {
		out["provider"] = providerRawJSON(created)
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- add product from URL ----

var pidDigitsRe = regexp.MustCompile(`^\d+$`)

// parseProductURL extracts a WHMCS pid from an order URL and returns
// the normalized buy URL. WHMCS cart links (any .../cart.php path,
// e.g. /billing/cart.php) normalize to cart.php?a=add&pid=N with all
// tracking params dropped — that exact shape is what the fast-lane
// probe recognizes. Non-WHMCS links (including RakSmart
// ec/price?pid=N) keep their URL (fragment dropped) and still report
// their pid when present, for dedup. pid="" when none is present.
func parseProductURL(raw string) (pid, buyURL string, isWHMCS bool) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u == nil || u.Host == "" ||
		(u.Scheme != "http" && u.Scheme != "https") {
		return "", "", false
	}
	if p := u.Query().Get("pid"); pidDigitsRe.MatchString(p) {
		pid = p
	}
	u.Fragment = ""
	if strings.Contains(strings.ToLower(u.Path), "cart.php") && pid != "" {
		u.RawQuery = "a=add&pid=" + pid
		return pid, u.String(), true
	}
	return pid, u.String(), false
}

// handleAdminProductFromURL creates a watched product from an order
// link: WHMCS pid links get a normalized buy_url (fast-lane probe
// picks them up automatically); any other link is stored as both
// buy_url and source_url. Same provider + same pid (or same buy_url
// for non-pid links) returns the existing product instead of a copy.
// rootDomain reduces a hostname to its registrable-ish root
// (my.racknerd.com -> racknerd.com).
func rootDomain(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	parts := strings.Split(host, ".")
	if len(parts) <= 2 {
		return host
	}
	// co.uk / com.cn style second-level suffixes keep three labels.
	if len(parts[len(parts)-1]) == 2 && len(parts[len(parts)-2]) <= 3 {
		return strings.Join(parts[len(parts)-3:], ".")
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

// resolveProviderForURL finds the provider for a product link by
// domain, creating it when new: name/logo come from the domain
// (template preset when known, otherwise the domain label; the logo
// is fetched from the site favicon in the background).
func resolveProviderForURL(rawURL string) (*providerRow, bool, error) {
	host := hostOf(rawURL)
	if host == "" {
		return nil, false, fmt.Errorf("invalid_url")
	}
	root := rootDomain(host)
	rows, err := db.Query(`SELECT id, COALESCE(website,'') FROM providers`)
	if err != nil {
		return nil, false, err
	}
	var matchID int64
	for rows.Next() {
		var id int64
		var site string
		if rows.Scan(&id, &site) == nil && site != "" && rootDomain(hostOf(site)) == root {
			matchID = id
			break
		}
	}
	rows.Close()
	if matchID > 0 {
		p, err := getProviderByID(matchID)
		return p, false, err
	}
	// Known preset by domain: create with its proper name/description.
	for i := range providerTemplates {
		tpl := &providerTemplates[i]
		if rootDomain(hostOf(tpl.Website)) == root || rootDomain(hostOf(tpl.WHMCSBase)) == root {
			if existing, err := getProviderBySlug(tpl.Slug); err == nil {
				return existing, false, nil
			}
			res, err := db.Exec(`INSERT INTO providers(name, slug, website, description, verified)
				VALUES (?, ?, ?, ?, 1)`, tpl.Name, tpl.Slug, tpl.Website, tpl.Description)
			if err != nil {
				return nil, false, err
			}
			id, _ := res.LastInsertId()
			if _, ok := getScrapeConfig(id); !ok && tpl.ScrapeURL != "" {
				_ = putScrapeConfig(id, &scrapeConfig{EntryURL: tpl.ScrapeURL})
			}
			go ensureProviderLogos()
			p, err := getProviderByID(id)
			return p, true, err
		}
	}
	label := strings.Split(root, ".")[0]
	name := strings.ToUpper(label[:1]) + label[1:]
	slug := slugify(label)
	website := "https://" + host
	res, err := db.Exec(`INSERT INTO providers(name, slug, website, verified)
		VALUES (?, ?, ?, 0)`, name, slug, website)
	if err != nil {
		// Slug taken by an unrelated provider: suffix it.
		slug = slug + "-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
		res, err = db.Exec(`INSERT INTO providers(name, slug, website, verified)
			VALUES (?, ?, ?, 0)`, name, slug, website)
		if err != nil {
			return nil, false, err
		}
	}
	id, _ := res.LastInsertId()
	go ensureProviderLogos()
	p, err := getProviderByID(id)
	return p, true, err
}

func handleAdminProductFromURL(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	providerID, _ := bodyInt(b, "provider_id")
	rawURL := strings.TrimSpace(bodyStr(b, "url"))
	if rawURL == "" {
		writeErr(w, http.StatusBadRequest, "url_required")
		return
	}
	var provider *providerRow
	providerCreated := false
	if providerID > 0 {
		p, err := getProviderByID(providerID)
		if err != nil {
			writeErr(w, http.StatusNotFound, "provider_not_found")
			return
		}
		provider = p
	} else {
		// No provider chosen: resolve by link domain, auto-create
		// the provider (name + website + logo) when new.
		p, created, err := resolveProviderForURL(rawURL)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_url")
			return
		}
		provider, providerCreated = p, created
		providerID = p.ID
	}
	pid, buyURL, isWHMCS := parseProductURL(rawURL)
	if buyURL == "" {
		writeErr(w, http.StatusBadRequest, "invalid_url")
		return
	}
	// Dedup within the provider.
	rows, err := db.Query(`SELECT id, COALESCE(buy_url,''), COALESCE(source_url,'')
		FROM products WHERE provider_id = ?`, providerID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	var existingID int64
	for rows.Next() {
		var id int64
		var buy, src string
		if err := rows.Scan(&id, &buy, &src); err != nil {
			continue
		}
		if pid != "" {
			if p1, _, _ := parseProductURL(buy); p1 == pid {
				existingID = id
				break
			}
			if p2, _, _ := parseProductURL(src); p2 == pid {
				existingID = id
				break
			}
		} else if buy == buyURL || src == buyURL {
			existingID = id
			break
		}
	}
	rows.Close()
	if existingID > 0 {
		out := map[string]any{
			"id": existingID, "existed": true, "created": false,
			"provider_id": providerID, "provider_name": provider.Name, "provider_created": providerCreated,
			"pid": pid, "buy_url": buyURL, "whmcs": isWHMCS,
		}
		if p, err := getProductRowByID(existingID); err == nil {
			out["product"] = p
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	name := strings.TrimSpace(bodyStr(b, "name"))
	if name == "" {
		name = nameFromStoreURL(rawURL)
	}
	if name == "" && pid != "" {
		name = fmt.Sprintf("%s Plan (pid %s)", provider.Name, pid)
	}
	if name == "" {
		name = provider.Name + " Plan"
	}
	slug := slugify(name) + "-" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	if pid != "" {
		slug += "-" + pid
	}
	tags := []string{"restock-watch"}
	res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, locations,
		currency, stock, delisted, buy_url, source_url, tags)
		VALUES (?, ?, ?, '[]', 'USD', 'unknown', 0, ?, ?, ?)`,
		providerID, name, slug, buyURL, rawURL, toJSONStr(tags))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	detail := rawURL
	if pid != "" {
		detail = "pid=" + pid
	}
	recordStockEvent(stockEventInput{
		ProductID: id, ProviderID: providerID, EventType: "new",
		PrevStock: "", NewStock: "unknown", Detail: detail,
	})
	out := map[string]any{
		"id": id, "existed": false, "created": true,
		"provider_id": providerID, "provider_name": provider.Name, "provider_created": providerCreated,
		"pid": pid, "buy_url": buyURL, "whmcs": isWHMCS,
	}
	if p, err := getProductRowByID(id); err == nil {
		out["product"] = p
	}
	writeJSON(w, http.StatusOK, out)
}
