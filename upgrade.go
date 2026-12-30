package main

// Backend upgrade: stock-event timeline, product value score, quick
// filters, provider templates and add-product-from-URL.
//
// Everything here is additive: existing tables, subscriptions and the
// original_price/original_period display data are untouched. The score
// is computed on read (scan helpers call computeScore), never stored,
// so it always reflects the current specs/price.

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- price period normalization ----

var periodNumberRe = regexp.MustCompile(`(\d+(?:\.\d+)?)`)

// normalizePeriod converts a billing-period label ("Monthly",
// "Semi-Annually", "Annually", "年付", "半年", "6 months", "2年", ...)
// to its length in months. ok=false when the label is not recognized.
// It only reads the period: original_period in the DB/display is kept
// as-is; scoring uses this to derive a monthly-equivalent price.
func normalizePeriod(period string) (months float64, ok bool) {
	s := strings.ToLower(strings.TrimSpace(period))
	if s == "" {
		return 0, false
	}
	compact := strings.NewReplacer(" ", "", "-", "", "_", "", "/", "").Replace(s)
	num := 0.0
	hasNum := false
	if m := periodNumberRe.FindStringSubmatch(compact); m != nil {
		if f, err := strconv.ParseFloat(m[1], 64); err == nil {
			num, hasNum = f, true
		}
	}
	or := func(def float64) float64 {
		if hasNum && num > 0 {
			return num
		}
		return def
	}
	switch {
	// Longer phrases first: "semiannually" contains "annually",
	// "半年" must win over the generic 年 rule below.
	case strings.Contains(compact, "triennial") || strings.Contains(compact, "三年"):
		return 36, true
	case strings.Contains(compact, "biennial") || strings.Contains(compact, "两年"):
		return 24, true
	case strings.Contains(compact, "semiannual") || strings.Contains(compact, "halfyear") ||
		strings.Contains(compact, "半年"):
		return 6, true
	case strings.Contains(compact, "quarter") || strings.Contains(compact, "季"):
		return or(1) * 3, true
	case strings.Contains(compact, "month") || strings.Contains(compact, "月"):
		// "monthly"/"月付" = 1, "6months"/"6个月" = 6.
		return or(1), true
	case strings.Contains(compact, "annual") || strings.Contains(compact, "year") ||
		strings.Contains(compact, "年"):
		// "annually"/"年付" = 12, "2years"/"2年" = 24.
		return or(1) * 12, true
	case strings.Contains(compact, "week") || strings.Contains(compact, "周"):
		return or(1) * 7 / 30.4375, true
	case strings.Contains(compact, "day") || strings.Contains(compact, "daily") ||
		strings.Contains(compact, "日"):
		return or(1) / 30.4375, true
	}
	return 0, false
}

// toUSD converts an amount in currency to USD using the fx rates
// (rates are units per 1 USD). Unknown currencies pass through as-is.
func toUSD(amount float64, currency string) float64 {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" || cur == "USD" {
		return amount
	}
	if v, ok := fxRates()[cur]; ok {
		if rate, ok := v.(float64); ok && rate > 0 {
			return amount / rate
		}
	}
	return amount
}

func strVal(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// monthlyPriceUSD is the monthly-equivalent price used as the value
// denominator: price_month, else price_year/12, else the original
// price spread over its original_period. Display fields are not
// modified. ok=false when no usable price exists.
func monthlyPriceUSD(p *productJSON) (float64, bool) {
	if p.PriceMonth != nil && *p.PriceMonth > 0 {
		return toUSD(*p.PriceMonth, strVal(p.Currency)), true
	}
	if p.PriceYear != nil && *p.PriceYear > 0 {
		return toUSD(*p.PriceYear/12, strVal(p.Currency)), true
	}
	if p.OriginalPrice != nil && *p.OriginalPrice > 0 {
		if months, ok := normalizePeriod(strVal(p.OriginalPeriod)); ok && months > 0 {
			cur := strVal(p.OriginalCurrency)
			if cur == "" {
				cur = strVal(p.Currency)
			}
			return toUSD(*p.OriginalPrice/months, cur), true
		}
	}
	return 0, false
}

// ---- product score (0-100) ----

// scoreParts are the weighted contributions to Score; they sum to it.
// Maxima: line 30, cpu 25, storage 15, value 30.
type scoreParts struct {
	Line    float64 `json:"line"`
	CPU     float64 `json:"cpu"`
	Storage float64 `json:"storage"`
	Value   float64 `json:"value"`
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }

func clamp(f, lo, hi float64) float64 {
	if f < lo {
		return lo
	}
	if f > hi {
		return hi
	}
	return f
}

// lineScore grades the network line from tags/name keywords.
func lineScore(p *productJSON) float64 {
	hay := strings.ToUpper(p.Name + " " + strings.Join(p.Tags, " "))
	switch {
	case strings.Contains(hay, "CN2 GIA") || strings.Contains(hay, "CN2GIA") ||
		strings.Contains(hay, "GIA"):
		return 30
	case strings.Contains(hay, "CN2 GT") || strings.Contains(hay, "CN2GT"):
		return 20
	case strings.Contains(hay, "CN2"):
		return 26
	case strings.Contains(hay, "CMIN2"):
		return 25
	case strings.Contains(hay, "9929"):
		return 24
	case strings.Contains(hay, "4837"):
		return 19
	case strings.Contains(hay, "优化") || strings.Contains(hay, "OPTIMIZED") ||
		strings.Contains(hay, "三网"):
		return 18
	case strings.Contains(hay, "CMI"):
		return 17
	case strings.Contains(hay, "BGP"):
		return 14
	case strings.Contains(hay, "直连") || strings.Contains(hay, "DIRECT"):
		return 12
	case strings.Contains(hay, "163"):
		return 6
	}
	return 6 // no line information: low-neutral, never zero-ranked out
}

// cpuScore: core count (log scale, 15) + model tier bonus (10).
func cpuScore(p *productJSON) float64 {
	score := 0.0
	if p.CPU != nil && *p.CPU > 0 {
		cores := math.Min(float64(*p.CPU), 16)
		score += 15 * math.Log2(cores+1) / math.Log2(17)
	}
	hay := strings.ToUpper(strVal(p.CPUModel) + " " + p.Name + " " + strings.Join(p.Tags, " "))
	switch {
	case strings.Contains(hay, "9950X"):
		score += 10
	case strings.Contains(hay, "9900X"), strings.Contains(hay, "7950X"):
		score += 9
	case strings.Contains(hay, "9700X"), strings.Contains(hay, "9600X"),
		strings.Contains(hay, "7950"), strings.Contains(hay, "7900"):
		score += 8
	case strings.Contains(hay, "RYZEN"), strings.Contains(hay, "EPYC"):
		score += 7
	case strings.Contains(hay, "XEON GOLD"), strings.Contains(hay, "XEON PLATINUM"),
		strings.Contains(hay, "CORE I9"), strings.Contains(hay, "CORE I7"):
		score += 5
	case strings.Contains(hay, "AMPERE"), strings.Contains(hay, "ALTRA"):
		score += 4
	case strings.Contains(hay, "XEON"):
		score += 3
	case strings.Contains(hay, "ARM"):
		score += 3
	}
	return clamp(score, 0, 25)
}

// storageScore: capacity (sqrt scale to 250GB, 10) + disk type (5).
func storageScore(p *productJSON) float64 {
	score := 0.0
	if p.StorageGB != nil && *p.StorageGB > 0 {
		score += 10 * math.Sqrt(math.Min(*p.StorageGB, 250)/250)
		disk := strings.ToUpper(strVal(p.DiskType) + " " + p.Name + " " + strings.Join(p.Tags, " "))
		switch {
		case strings.Contains(disk, "NVME"):
			score += 5
		case strings.Contains(disk, "SSD"):
			score += 3
		case strings.Contains(disk, "HDD"):
			score += 0.5
		default:
			score += 1.5 // unknown type: assume ordinary SSD-class
		}
	}
	return clamp(score, 0, 15)
}

// valueScore is spec-per-dollar: (RAM/CPU/storage/traffic points)
// divided by the monthly-equivalent price, saturating at 30 so a
// near-free plan cannot run away with the ranking.
func valueScore(p *productJSON) float64 {
	monthly, ok := monthlyPriceUSD(p)
	if !ok || monthly <= 0 {
		return 0
	}
	spec := 0.0
	if p.RAMMB != nil && *p.RAMMB > 0 {
		spec += float64(*p.RAMMB) / 1024 * 2
	}
	if p.CPU != nil && *p.CPU > 0 {
		spec += float64(*p.CPU) * 1.5
	}
	if p.StorageGB != nil && *p.StorageGB > 0 {
		spec += *p.StorageGB / 25
	}
	if p.TrafficUnlimited {
		spec += 2
	} else if p.TrafficGB != nil && *p.TrafficGB > 0 {
		spec += math.Min(*p.TrafficGB/1000, 2)
	}
	if spec <= 0 {
		spec = 0.5 // price known but specs unknown: minimal credit
	}
	raw := spec / monthly
	return clamp(30*raw/(raw+2.5), 0, 30)
}

// computeScore fills Score/ScoreParts from the product's own fields.
func (p *productJSON) computeScore() {
	parts := scoreParts{
		Line:    round1(lineScore(p)),
		CPU:     round1(cpuScore(p)),
		Storage: round1(storageScore(p)),
		Value:   round1(valueScore(p)),
	}
	p.ScoreParts = parts
	p.Score = clamp(round1(parts.Line+parts.CPU+parts.Storage+parts.Value), 0, 100)
}

// sortProductsByScore orders by score desc (ties: hot, views, id).
func sortProductsByScore(items []*productJSON) {
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		ah, bh := int64(0), int64(0)
		if a.HotScore != nil {
			ah = *a.HotScore
		}
		if b.HotScore != nil {
			bh = *b.HotScore
		}
		if ah != bh {
			return ah > bh
		}
		if a.Views != b.Views {
			return a.Views > b.Views
		}
		return a.ID < b.ID
	})
}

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

// applyQuickFilters adds the quick=in|cn2|9929|cheap conditions to the
// product query. quick=score adds no WHERE clause; it only switches
// handleProducts to score ordering (see there).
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
	EventType  string // restock|soldout|location|qty|new
	PrevStock  string
	NewStock   string
	PrevQty    int
	NewQty     int
	Locations  []string
	Detail     string
}

var stockEventTypes = map[string]bool{
	"restock": true, "soldout": true, "location": true, "qty": true, "new": true,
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
		var added []string
		for _, l := range locs {
			if !old[l] {
				added = append(added, l)
			}
		}
		if len(added) > 0 {
			in := base
			in.EventType = "location"
			in.Locations = locs
			in.Detail = strings.Join(added, ",")
			record(in)
		}
		if len(locs) != len(prevLocs) {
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
	ProductName    string   `json:"product_name"`
	PriceMonth     *float64 `json:"price_month"`
	PriceYear      *float64 `json:"price_year"`
	Price          *float64 `json:"price"` // monthly-equivalent display price
	Currency       *string  `json:"currency"`
	OriginalPrice  *float64 `json:"original_price,omitempty"`
	OriginalPeriod *string  `json:"original_period,omitempty"`
	BuyURL         *string  `json:"buy_url"`
	Stock          *string  `json:"stock,omitempty"`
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
		pr.name, pr.slug, p.name, p.price_month, p.price_year, p.currency,
		p.original_price, p.original_period, p.buy_url, p.stock
		FROM stock_events e
		JOIN products p ON p.id = e.product_id
		JOIN providers pr ON pr.id = e.provider_id
		ORDER BY e.id DESC LIMIT ?`, limit)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var ev stockEventJSON
		var locs string
		if err := rows.Scan(&ev.ID, &ev.ProductID, &ev.ProviderID, &ev.EventType,
			&ev.PrevStock, &ev.NewStock, &ev.PrevQty, &ev.NewQty, &locs, &ev.Detail,
			&ev.CreatedAt, &ev.ProviderName, &ev.ProviderSlug, &ev.ProductName,
			&ev.PriceMonth, &ev.PriceYear, &ev.Currency,
			&ev.OriginalPrice, &ev.OriginalPeriod, &ev.BuyURL, &ev.Stock); err != nil {
			continue
		}
		ev.Locations = jsonStrSlice(locs)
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
		&p.Telegram, &p.Region, &p.IsDefault)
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
		&p.Telegram, &p.Region, &p.IsDefault)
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
		"id": id, "existed": false, "created": true, "template": tpl,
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
func handleAdminProductFromURL(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	providerID, _ := bodyInt(b, "provider_id")
	rawURL := strings.TrimSpace(bodyStr(b, "url"))
	if providerID <= 0 || rawURL == "" {
		writeErr(w, http.StatusBadRequest, "provider_and_url_required")
		return
	}
	provider, err := getProviderByID(providerID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "provider_not_found")
		return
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
		"pid": pid, "buy_url": buyURL, "whmcs": isWHMCS,
	}
	if p, err := getProductRowByID(id); err == nil {
		out["product"] = p
	}
	writeJSON(w, http.StatusOK, out)
}
