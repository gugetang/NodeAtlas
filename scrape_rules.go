package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

// ---------------------------------------------------------------------------
// 抓取规则库
//
// 规则库是数据库里的一组解析策略。一个规则就是一种解析策略：选择器、
// 标题分段、标签价格、图标规格等。抓取一个页面时，按优先级依次调用每条
// 规则，各自认出的商品全部合并、按商家+名称+价格去重，直到完整一轮没有
// 新商品为止；不会第一条规则出结果就停——同一页面上不同规则可能各认出
// 一部分商品（比如 VPS 卡片 + 独服表格）。
//
// 规则分两类：
//   - 共享规则（provider_id 为空）：所有商家默认都用。
//   - 商家专属规则（provider_id 非空）：只对该商家生效，由商家配置里
//     的覆盖（优先/禁用）配合使用。
//
// 归档兜底与孪生去重也是规则库里的两条流程规则：启用时对应流程才执行，
// 禁用即关闭该流程（比如某商家不需要归档兜底时）。
// ---------------------------------------------------------------------------

// scrapeRuleKind 是规则的类型。
const (
	ruleKindSelector     = "selector"         // 用 CSS 选择器找商品块
	ruleKindHeading      = "heading"          // 按标题（h2/h3）分段解析
	ruleKindLabelPrices  = "label_prices"     // 标签式价格：优先用 "Monthly: $x" 这类写法
	ruleKindIconSpecs    = "icon_specs"       // 图标规格：用 .plan-spec 等图标项补规格
	ruleKindArchive      = "archive_fallback" // 403 时走归档快照
	ruleKindArchiveHist  = "archive_history"  // 每类取 2 个旧快照，补历史/下架商品
	ruleKindTwinDedup    = "twin_dedup"       // 孪生去重：无购买链接的落地页副本丢弃
	ruleKindFourSpecs    = "four_specs"       // 四项齐全即商品：CPU+内存+硬盘+IP
	ruleKindNuxtData     = "nuxt_data"        // Nuxt 数据：解析 __NUXT_DATA__ 里的商品（vmrack）
	ruleKindJSONLD       = "json_ld"          // JSON-LD：Product/Offer 结构化数据
	ruleKindNextData     = "next_data"        // Next.js：__NEXT_DATA__ 内嵌套餐
	ruleKindEmbeddedJSON = "embedded_json"    // 内嵌 JSON：script 里的套餐 JSON
)

var validRuleKinds = map[string]bool{
	ruleKindSelector: true, ruleKindHeading: true, ruleKindLabelPrices: true,
	ruleKindIconSpecs: true, ruleKindArchive: true, ruleKindArchiveHist: true,
	ruleKindTwinDedup: true, ruleKindFourSpecs: true, ruleKindNuxtData: true,
	ruleKindJSONLD: true, ruleKindNextData: true, ruleKindEmbeddedJSON: true,
}

// scrapeRule 是一条抓取规则。
type scrapeRule struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Enabled       bool     `json:"enabled"`
	Priority      int      `json:"priority"`
	URLPatterns   []string `json:"url_patterns,omitempty"`  // 命中才跑（子串，空=全部）
	PagePatterns  []string `json:"page_patterns,omitempty"` // 页面 HTML 含该子串才跑（空=全部）
	OnlyWhenFew   bool     `json:"only_when_few,omitempty"` // 仅在已认出 <3 个商品时跑
	Selectors     []string `json:"selectors,omitempty"`     // selector 规则：按顺序兜底
	NameSelector  string   `json:"name_selector,omitempty"`
	PriceSelector string   `json:"price_selector,omitempty"`
	SpecSelector  string   `json:"spec_selector,omitempty"`
	BuySelector   string   `json:"buy_selector,omitempty"`
	HeadingTags   string   `json:"heading_tags,omitempty"` // heading 规则：默认 "h2,h3"
	ProviderID    *int64   `json:"provider_id,omitempty"`  // 空=共享规则库
}

// scrapeRuleResult 是测试抓取里每条规则的结果。
type scrapeRuleResult struct {
	RuleID  int64  `json:"rule_id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Found   int    `json:"found"`   // 本轮该规则新认出的商品数
	Skipped bool   `json:"skipped"` // 条件不满足，未运行
	Applied bool   `json:"applied"` // 已运行（修饰类规则用）
	ran     bool   // 内部用：该规则至少跑过一次
}

// ruleParseOpts 是传给 parseBlock 的规则级解析选项。
type ruleParseOpts struct {
	labelFirst bool
	iconSpecs  bool
	nameSel    string
	priceSel   string
	specSel    string
	buySel     string
}

// ---------------------------------------------------------------------------
// 四项齐全即商品（four_specs）
//
// 认定标准：一个候选块同时含有 CPU、内存、硬盘、IP 这 4 项即认定是商品。
//   - CPU：核数（4 vCPU / 4核）或型号（Xeon Gold 6152 / AMD EPYC）
//   - 内存：GB/MB（4096MB / 8G RAM / 16GB 内存）
//   - 硬盘：GB/TB（80GB SSD / 1TB NVMe）
//   - IP：IPv4 数量或地址（1 IPv4 / 1x IPv4 / Dedicated IP / 一个 IPv4 地址）
// 4 项齐全是强信号，直接提取；缺 1 项是弱信号，进人工复核列表，
// 不直接丢掉——缺项的真实商品（比如有的独服页不写 IP 数量）由其他
// 解析规则（表格、卡片、标题分段）兜底，合并去重后不会互相打架。
// ---------------------------------------------------------------------------

// fourSpecHits 是 4 项各自是否命中。
type fourSpecHits struct {
	CPU  bool `json:"cpu"`
	RAM  bool `json:"ram"`
	Disk bool `json:"disk"`
	IP   bool `json:"ip"`
}

func (h fourSpecHits) all() bool { return h.CPU && h.RAM && h.Disk && h.IP }
func (h fourSpecHits) count() int {
	n := 0
	for _, b := range []bool{h.CPU, h.RAM, h.Disk, h.IP} {
		if b {
			n++
		}
	}
	return n
}
func (h fourSpecHits) missing() string {
	switch {
	case !h.CPU:
		return "cpu"
	case !h.RAM:
		return "ram"
	case !h.Disk:
		return "disk"
	case !h.IP:
		return "ip"
	}
	return ""
}

var (
	// CPU：核数（英文 vCPU/Cores 或中文核）或 CPU 型号。注意结尾不加
	// \b：goquery 的 Text() 会把相邻文本节点直接拼起来（"vCore1gb"），
	// \b 在词内字符间不成立，会把 "1 vCore" 漏掉。
	fourCPURe = regexp.MustCompile(`(?i)(\d+)\s*(?:vCPU|Virtual Cores?|vCores?|CPU|Cores?|核)`)
	// 内存：数字 + GB/MB/G，带 RAM/Memory/内存字样（字样可在数字前后，
	// 如 "RAM: 4096MB"）；裸 MB 数字也算内存（硬盘/流量不用 MB 计）。
	fourRAMRe       = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:GB|MB|G)\s*(?:RAM|Memory|DDR\d?|内存)`)
	fourRAMBeforeRe = regexp.MustCompile(`(?i)(?:RAM|Memory|内存)\s*[:：]?\s*\d+(?:\.\d+)?\s*(?:GB|MB|G)`)
	fourRAMBareMBRe = regexp.MustCompile(`(?i)\b\d+(?:\.\d+)?\s*MB\b`)
	// 硬盘：数字 + GB/TB，带 SSD/NVMe/HDD/硬盘字样；大小与字样之间
	// 最多隔两个词（如 "30 GB RAID-10 SSD"）。
	fourDiskRe = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:TB|GB)\s*(?:[A-Za-z0-9-]+\s+){0,2}?(?:SSD|NVMe|HDD|Disk|Storage|硬盘|磁盘)`)
	// IP：数量（1 IPv4 / 1x IPv4 / IPv4: 1）、独立 IP 字样，或一个 IPv4 地址。
	fourIPCountRe = regexp.MustCompile(`(?i)(\d+)\s*x?\s*IPv4`)
	fourIPLabelRe = regexp.MustCompile(`(?i)(?:dedicated\s+ip|独立\s*ip|专用\s*ip|ipv4\s*[:：]\s*\d+)`)
	fourIPAddrRe  = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
)

// fourSpecHitsOf 排查一段文本里 4 项各是否命中。
func fourSpecHitsOf(text string) fourSpecHits {
	return fourSpecHits{
		CPU:  fourCPURe.MatchString(text) || cpuModelRe.MatchString(text),
		RAM:  fourRAMRe.MatchString(text) || fourRAMBeforeRe.MatchString(text) || fourRAMBareMBRe.MatchString(text),
		Disk: fourDiskRe.MatchString(text),
		IP:   fourIPCountRe.MatchString(text) || fourIPLabelRe.MatchString(text) || fourIPAddrRe.MatchString(text),
	}
}

// fourSpecHitsOfDoc 排查一页里 4 项各是否命中：正文文本 + 图标规格
// （.plan-spec 的 FontAwesome 图标本身就是规格标签：fa-memory 的
// "4GB" 就是内存，哪怕文本里没有 RAM 字样，如 DMIT 定价卡片）。
func fourSpecHitsOfDoc(doc *goquery.Document) fourSpecHits {
	hits := fourSpecHitsOf(doc.Find("body").Text())
	if hits.all() {
		return hits
	}
	doc.Find(".plan-spec").Each(func(_ int, sp *goquery.Selection) {
		icon, _ := sp.Find("i").First().Attr("class")
		switch {
		case strings.Contains(icon, "fa-memory"):
			hits.RAM = true
		case strings.Contains(icon, "fa-microchip"), strings.Contains(icon, "fa-cpu"):
			hits.CPU = true
		case strings.Contains(icon, "fa-hdd"), strings.Contains(icon, "fa-database"), strings.Contains(icon, "fa-hard-drive"):
			hits.Disk = true
		}
	})
	return hits
}

// scrapePageCheck 是测试抓取里每个链接的 4 项判定：页面是否被认定
// 为商品页、4 项各是否命中、该页认出多少商品。
type scrapePageCheck struct {
	URL       string `json:"url"`
	Checked   bool   `json:"checked"` // 四项规则是否跑过
	IsProduct bool   `json:"is_product"`
	CPU       bool   `json:"cpu"`
	RAM       bool   `json:"ram"`
	Disk      bool   `json:"disk"`
	IP        bool   `json:"ip"`
	Products  int    `json:"products"`
}

// scrapeReviewItem 是弱信号复核项：4 项缺 1 项的候选块，或 4 项齐全
// 但解析不出价格的块。只进复核列表，不直接入库。
type scrapeReviewItem struct {
	URL     string `json:"url"`
	Name    string `json:"name,omitempty"`
	CPU     bool   `json:"cpu"`
	RAM     bool   `json:"ram"`
	Disk    bool   `json:"disk"`
	IP      bool   `json:"ip"`
	Missing string `json:"missing,omitempty"` // 缺哪项："cpu"/"ram"/"disk"/"ip"/"price"
	Snippet string `json:"snippet,omitempty"`
}

// ruleRunOutput 是一页规则运行的全部输出。
type ruleRunOutput struct {
	Products  []ScrapedProduct
	Results   []scrapeRuleResult
	PageCheck scrapePageCheck
	Review    []scrapeReviewItem
}

// ---------------------------------------------------------------------------
// 种子规则：现在已有的解析策略拆成规则。seedRuleDefs 是唯一事实来源，
// 内存默认值与数据库种子都从这里生成。
// ---------------------------------------------------------------------------

func seedRuleDefs() []scrapeRule {
	// 四项规则的候选块选择器：与下面 5 条选择器规则的并集一致，
	// 但去掉 "[class*=\"pricing\"] [class*=\"plan\"]" 这一组——它会
	// 命中卡片内部的小元素（.plan-spec、.plan-price），祖先排查
	// 会因此把真正的商品卡片当容器丢掉。价格套餐类页面由“价格套餐”
	// 选择器规则负责认领，四项规则只做页面级判定与复核。
	fourSpecsSelectors := []string{
		".pricing-table .plan, .pricing .plan, .pricing-card, .plan-card",
		"table.pricing tr, table.plans tr, table.plan-list tr, table[class*=\"plan\"] tr, .server-list tr",
		".plan, .package, .pricing-item, .product-item",
		".box",
	}
	return []scrapeRule{
		// 流程规则：优先级最低（最先看），不产商品，只控制流程。
		{Name: "归档兜底", Kind: ruleKindArchive, Enabled: true, Priority: 1},
		{Name: "孪生去重", Kind: ruleKindTwinDedup, Enabled: true, Priority: 2},
		// 归档历史：每类取 2 个旧快照，补过期/下架商品（并行现站爬取）。
		{Name: "归档历史", Kind: ruleKindArchiveHist, Enabled: true, Priority: 3},
		// 修饰规则：先于解析规则运行，改解析上下文。
		{Name: "标签式价格", Kind: ruleKindLabelPrices, Enabled: true, Priority: 5,
			PagePatterns: []string{"Monthly: $"}},
		{Name: "图标规格", Kind: ruleKindIconSpecs, Enabled: true, Priority: 6,
			PagePatterns: []string{"plan-spec"}},
		// 选择器规则：原来 scrapePageProducts 的选择器列表按结构拆开，
		// 每条各认一部分页面，合并去重。注意：选择器规则内部仍保留
		// “已认出 >=3 即停”的顺序兜底语义——实测全部选择器全跑会把
		// DMIT 从 91 认成 102（选择器 UI  chrome 的祖先元素被误认）。
		{Name: "定价卡片", Kind: ruleKindSelector, Enabled: true, Priority: 10,
			Selectors: []string{".pricing-table .plan, .pricing .plan, .pricing-card, .plan-card"}},
		{Name: "价格套餐", Kind: ruleKindSelector, Enabled: true, Priority: 12, OnlyWhenFew: true,
			Selectors: []string{"[class*=\"pricing\"] [class*=\"plan\"], [class*=\"package\"], [class*=\"product-card\"]"}},
		{Name: "定价表", Kind: ruleKindSelector, Enabled: true, Priority: 14,
			Selectors: []string{"table.pricing tr, table.plans tr, table.plan-list tr, table[class*=\"plan\"] tr, .server-list tr"}},
		{Name: "商品块", Kind: ruleKindSelector, Enabled: true, Priority: 16,
			Selectors: []string{".plan, .package, .pricing-item, .product-item"}},
		{Name: "WHMCS 产品行", Kind: ruleKindSelector, Enabled: true, Priority: 17,
			Selectors: []string{".product-item"}},
		{Name: "方块卡片", Kind: ruleKindSelector, Enabled: true, Priority: 18,
			Selectors: []string{".box"}},
		// 四项齐全即商品：跑在选择器规则之后、标题分段之前。它不替
		// 代其他规则，只做认定与补漏：4 项齐全的块直接提取（与前面
		// 规则的结果合并去重，不打架）；缺 1 项的块进复核列表。
		{Name: "四项齐全即商品", Kind: ruleKindFourSpecs, Enabled: true, Priority: 19,
			Selectors: fourSpecsSelectors},
		// Nuxt 数据：页面是 Nuxt SPA、商品只在 __NUXT_DATA__ 里时
		// （vmrack.net 的定价页静态 HTML 里没有套餐文字），从该
		// payload 解析商品。页面模式限定，只在带该 payload 的页跑。
		{Name: "Nuxt 数据", Kind: ruleKindNuxtData, Enabled: true, Priority: 15,
			PagePatterns: []string{"__NUXT_DATA__"}},
		// 标题分段：仅在前面规则认出 <3 个商品时跑（与原来行为一致）。
		{Name: "JSON-LD 结构化数据", Kind: ruleKindJSONLD, Enabled: true, Priority: 8,
			PagePatterns: []string{"application/ld+json"}},
		{Name: "Next.js 数据", Kind: ruleKindNextData, Enabled: true, Priority: 9,
			PagePatterns: []string{"__NEXT_DATA__"}},
		{Name: "内嵌 JSON 套餐", Kind: ruleKindEmbeddedJSON, Enabled: true, Priority: 11, OnlyWhenFew: true},
		{Name: "表格定价行", Kind: ruleKindSelector, Enabled: true, Priority: 13,
			Selectors: []string{"table tbody tr, .pricing-table tr, [class*=\"comparison\"] tr"}},
		{Name: "标题分段", Kind: ruleKindHeading, Enabled: true, Priority: 20, OnlyWhenFew: true,
			HeadingTags: "h2,h3"},
	}
}

// defaultSeedRules 返回内存里的种子规则副本（无数据库时用，比如纯解析测试）。
func defaultSeedRules() []scrapeRule {
	defs := seedRuleDefs()
	out := make([]scrapeRule, len(defs))
	copy(out, defs)
	return out
}

func jsonStrList(v []string) string {
	if len(v) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func parseStrList(s string) []string {
	var out []string
	if s == "" {
		return out
	}
	_ = json.Unmarshal([]byte(s), &out)
	return out
}

func seedScrapeRules() error {
	for _, def := range seedRuleDefs() {
		var id int64
		err := db.QueryRow(`SELECT id FROM scrape_rules WHERE name=? AND provider_id IS NULL`, def.Name).Scan(&id)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err := db.Exec(`INSERT INTO scrape_rules
			(name, kind, enabled, priority, url_patterns, page_patterns, only_when_few,
			 selectors, name_selector, price_selector, spec_selector, buy_selector, heading_tags, provider_id)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,NULL)`,
			def.Name, def.Kind, boolInt(def.Enabled), def.Priority,
			jsonStrList(def.URLPatterns), jsonStrList(def.PagePatterns), boolInt(def.OnlyWhenFew),
			jsonStrList(def.Selectors), def.NameSelector, def.PriceSelector,
			def.SpecSelector, def.BuySelector, def.HeadingTags); err != nil {
			return err
		}
	}
	return nil
}

func scanScrapeRule(row interface{ Scan(...interface{}) error }) (scrapeRule, error) {
	var r scrapeRule
	var enabled, onlyFew int
	var urlP, pageP, sels string
	var providerID sql.NullInt64
	err := row.Scan(&r.ID, &r.Name, &r.Kind, &enabled, &r.Priority,
		&urlP, &pageP, &onlyFew, &sels,
		&r.NameSelector, &r.PriceSelector, &r.SpecSelector, &r.BuySelector, &r.HeadingTags,
		&providerID)
	if err != nil {
		return r, err
	}
	r.Enabled = enabled != 0
	r.OnlyWhenFew = onlyFew != 0
	r.URLPatterns = parseStrList(urlP)
	r.PagePatterns = parseStrList(pageP)
	r.Selectors = parseStrList(sels)
	if providerID.Valid {
		v := providerID.Int64
		r.ProviderID = &v
	}
	return r, nil
}

const scrapeRuleCols = `id, name, kind, enabled, priority, url_patterns, page_patterns, only_when_few,
	selectors, name_selector, price_selector, spec_selector, buy_selector, heading_tags, provider_id`

func listScrapeRules() ([]scrapeRule, error) {
	rows, err := db.Query(`SELECT ` + scrapeRuleCols + ` FROM scrape_rules
		ORDER BY provider_id IS NOT NULL, priority ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scrapeRule
	for rows.Next() {
		r, err := scanScrapeRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func getScrapeRule(id int64) (scrapeRule, bool, error) {
	r, err := scanScrapeRule(db.QueryRow(`SELECT `+scrapeRuleCols+` FROM scrape_rules WHERE id=?`, id))
	if err == sql.ErrNoRows {
		return r, false, nil
	}
	if err != nil {
		return r, false, err
	}
	return r, true, nil
}

func validateScrapeRule(r *scrapeRule) error {
	if strings.TrimSpace(r.Name) == "" {
		return errors.New("rule_name_required")
	}
	if !validRuleKinds[r.Kind] {
		return errors.New("rule_kind_invalid")
	}
	if r.Kind == ruleKindSelector && len(r.Selectors) == 0 {
		return errors.New("rule_selectors_required")
	}
	if r.Kind == ruleKindFourSpecs && len(r.Selectors) == 0 {
		return errors.New("rule_selectors_required")
	}
	for _, sel := range r.Selectors {
		if _, err := cascadia.Compile(sel); err != nil {
			return fmt.Errorf("rule_selector_invalid: %s", sel)
		}
	}
	for _, sel := range []string{r.NameSelector, r.PriceSelector, r.SpecSelector, r.BuySelector} {
		if sel != "" {
			if _, err := cascadia.Compile(sel); err != nil {
				return fmt.Errorf("rule_selector_invalid: %s", sel)
			}
		}
	}
	if r.HeadingTags != "" {
		for _, tg := range strings.Split(r.HeadingTags, ",") {
			tg = strings.TrimSpace(strings.ToLower(tg))
			if tg == "" || len(tg) > 6 || !isAlnum(tg) {
				return errors.New("rule_heading_tags_invalid")
			}
		}
	}
	return nil
}

func isAlnum(s string) bool {
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return len(s) > 0
}

func insertScrapeRule(r *scrapeRule) (int64, error) {
	if err := validateScrapeRule(r); err != nil {
		return 0, err
	}
	res, err := db.Exec(`INSERT INTO scrape_rules
		(name, kind, enabled, priority, url_patterns, page_patterns, only_when_few,
		 selectors, name_selector, price_selector, spec_selector, buy_selector, heading_tags, provider_id)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.Name, r.Kind, boolInt(r.Enabled), r.Priority,
		jsonStrList(r.URLPatterns), jsonStrList(r.PagePatterns), boolInt(r.OnlyWhenFew),
		jsonStrList(r.Selectors), r.NameSelector, r.PriceSelector,
		r.SpecSelector, r.BuySelector, r.HeadingTags, r.ProviderID)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func updateScrapeRule(id int64, r *scrapeRule) error {
	if err := validateScrapeRule(r); err != nil {
		return err
	}
	_, err := db.Exec(`UPDATE scrape_rules SET
		name=?, kind=?, enabled=?, priority=?, url_patterns=?, page_patterns=?, only_when_few=?,
		selectors=?, name_selector=?, price_selector=?, spec_selector=?, buy_selector=?, heading_tags=?,
		updated_at=datetime('now') WHERE id=?`,
		r.Name, r.Kind, boolInt(r.Enabled), r.Priority,
		jsonStrList(r.URLPatterns), jsonStrList(r.PagePatterns), boolInt(r.OnlyWhenFew),
		jsonStrList(r.Selectors), r.NameSelector, r.PriceSelector,
		r.SpecSelector, r.BuySelector, r.HeadingTags, id)
	return err
}

func deleteScrapeRule(id int64) error {
	_, err := db.Exec(`DELETE FROM scrape_rules WHERE id=?`, id)
	return err
}

// moveScrapeRule 与同范围（共享库 / 同一商家）内相邻规则交换优先级。
func moveScrapeRule(id int64, direction string) error {
	cur, ok, err := getScrapeRule(id)
	if err != nil || !ok {
		if err == nil {
			err = errors.New("rule_not_found")
		}
		return err
	}
	scope := `provider_id IS NULL`
	if cur.ProviderID != nil {
		scope = `provider_id=?`
	}
	var neighborID, neighborPriority int64
	var q string
	if direction == "up" {
		q = `SELECT id, priority FROM scrape_rules WHERE ` + scope + `
			AND (priority < ? OR (priority = ? AND id < ?)) ORDER BY priority DESC, id DESC LIMIT 1`
	} else if direction == "down" {
		q = `SELECT id, priority FROM scrape_rules WHERE ` + scope + `
			AND (priority > ? OR (priority = ? AND id > ?)) ORDER BY priority ASC, id ASC LIMIT 1`
	} else {
		return errors.New("rule_direction_invalid")
	}
	var row *sql.Row
	if cur.ProviderID != nil {
		row = db.QueryRow(q, *cur.ProviderID, cur.Priority, cur.Priority, cur.ID)
	} else {
		row = db.QueryRow(q, cur.Priority, cur.Priority, cur.ID)
	}
	if err := row.Scan(&neighborID, &neighborPriority); err != nil {
		if err == sql.ErrNoRows {
			return nil // 已到顶/底，无事可做
		}
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE scrape_rules SET priority=? WHERE id=?`, neighborPriority, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE scrape_rules SET priority=? WHERE id=?`, cur.Priority, neighborID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------------------------------------------------------------------------
// 规则解析：给一次抓取拼出规则列表（共享库 + 商家专属，去掉禁用，优先置前）
// ---------------------------------------------------------------------------

func loadRulesForScrape(providerID int64) ([]scrapeRule, error) {
	var pc *scrapeConfig
	if providerID > 0 {
		if cfg, ok := getScrapeConfig(providerID); ok {
			pc = cfg
		}
	}
	return loadRulesForScrapeWithConfig(providerID, pc)
}

// loadRulesForScrapeWithConfig is loadRulesForScrape with an explicit
// provider config (the test endpoint passes a draft config that is not
// saved yet, so its overrides must apply without touching the database).
func loadRulesForScrapeWithConfig(providerID int64, pc *scrapeConfig) ([]scrapeRule, error) {
	rows, err := db.Query(`SELECT `+scrapeRuleCols+` FROM scrape_rules
		WHERE enabled=1 AND (provider_id IS NULL OR provider_id=?)
		ORDER BY priority ASC, id ASC`, providerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scrapeRule
	for rows.Next() {
		r, err := scanScrapeRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 商家覆盖：优先置前，禁用去掉。
	if pc != nil {
		disabled := map[int64]bool{}
		for _, id := range pc.DisableRules {
			disabled[id] = true
		}
		prefer := map[int64]int{}
		for i, id := range pc.PreferRules {
			prefer[id] = i
		}
		var kept, pref []scrapeRule
		for _, r := range out {
			if disabled[r.ID] {
				continue
			}
			if _, isPref := prefer[r.ID]; isPref {
				pref = append(pref, r)
			} else {
				kept = append(kept, r)
			}
		}
		// 优先列表按商家写的顺序排。
		for i := 0; i < len(pref); i++ {
			for j := i + 1; j < len(pref); j++ {
				if prefer[pref[j].ID] < prefer[pref[i].ID] {
					pref[i], pref[j] = pref[j], pref[i]
				}
			}
		}
		out = append(pref, kept...)
	}
	return out, nil
}

func hasRuleKind(rules []scrapeRule, kind string) bool {
	for _, r := range rules {
		if r.Kind == kind {
			return true
		}
	}
	return false
}

func archiveFallbackEnabled(rules []scrapeRule) bool { return hasRuleKind(rules, ruleKindArchive) }
func archiveHistoryEnabled(rules []scrapeRule) bool  { return hasRuleKind(rules, ruleKindArchiveHist) }
func twinDedupEnabled(rules []scrapeRule) bool       { return hasRuleKind(rules, ruleKindTwinDedup) }

// ---------------------------------------------------------------------------
// 规则引擎：对一个页面按优先级跑规则，合并去重
// ---------------------------------------------------------------------------

func ruleMatches(rule scrapeRule, baseURL, html string) bool {
	for _, pat := range rule.URLPatterns {
		if pat != "" && !strings.Contains(baseURL, pat) {
			return false
		}
	}
	for _, pat := range rule.PagePatterns {
		if pat != "" && !strings.Contains(html, pat) {
			return false
		}
	}
	return true
}

// runScrapeRules 对一个页面执行规则列表，返回认出的商品、每条规则的
// 结果、该页的 4 项判定与弱信号复核项。seen 是整轮抓取共享的去重集合
// （商家+分类+名称+价格）。
func runScrapeRules(doc *goquery.Document, html, base, category string, rules []scrapeRule, seen map[string]bool) ruleRunOutput {
	out := ruleRunOutput{PageCheck: scrapePageCheck{URL: base}}
	results := make([]scrapeRuleResult, 0, len(rules))
	for _, r := range rules {
		results = append(results, scrapeRuleResult{RuleID: r.ID, Name: r.Name, Kind: r.Kind})
	}
	ctx := ruleParseOpts{iconSpecs: false, labelFirst: false}
	// 页面级 4 项判定：整页文本里 4 项各是否命中。只在四项规则存在且
	// 适用时算一次（第 0 轮之前），与块级提取分开——标题分段页
	// （soutarmc）没有商品块，但整页仍是 4 项齐全的商品页。
	fourRuleIdx := -1
	for i, r := range rules {
		if r.Kind == ruleKindFourSpecs && ruleMatches(r, base, html) {
			fourRuleIdx = i
			break
		}
	}
	if fourRuleIdx >= 0 {
		hits := fourSpecHitsOfDoc(doc)
		out.PageCheck.Checked = true
		out.PageCheck.CPU, out.PageCheck.RAM, out.PageCheck.Disk, out.PageCheck.IP =
			hits.CPU, hits.RAM, hits.Disk, hits.IP
		// IsProduct 在轮次跑完后定：4 项齐全是强信号；4 项不全但确实
		// 认出商品的页（比如 DMIT 卡片不写 IP、KVM 表格 IP 只有列名）
		// 同样是商品页——缺项只说明该项没写出来，不是否定商品。
		out.PageCheck.IsProduct = hits.all()
	}
	// 完整轮次：每轮都跑一遍，直到某一轮没有新商品（最多 3 轮兜底）。
	for round := 0; round < 3; round++ {
		added := 0
		for i, rule := range rules {
			res := &results[i]
			if res.Skipped {
				continue
			}
			if !ruleMatches(rule, base, html) {
				if !res.ran {
					res.Skipped = true
				}
				continue
			}
			if rule.OnlyWhenFew && len(out.Products) >= 3 {
				if !res.ran {
					res.Skipped = true
				}
				continue
			}
			res.ran = true
			switch rule.Kind {
			case ruleKindLabelPrices:
				ctx.labelFirst = true
				res.Applied = true
			case ruleKindIconSpecs:
				ctx.iconSpecs = true
				res.Applied = true
			case ruleKindArchive, ruleKindArchiveHist, ruleKindTwinDedup:
				// 流程规则不在页面层执行，由抓取流程读取。
				res.Applied = true
			case ruleKindSelector:
				opts := ctx
				opts.nameSel = rule.NameSelector
				opts.priceSel = rule.PriceSelector
				opts.specSel = rule.SpecSelector
				opts.buySel = rule.BuySelector
				n := runSelectorRule(doc, base, category, rule.Selectors, &opts, seen, &out.Products)
				res.Found += n
				added += n
			case ruleKindFourSpecs:
				// 第 0 轮做块级认定与复核收集；后续轮次只做去重后的
				// 补漏（复核项不重复收集）。
				opts := ctx
				opts.nameSel = rule.NameSelector
				opts.priceSel = rule.PriceSelector
				opts.specSel = rule.SpecSelector
				opts.buySel = rule.BuySelector
				n, review := runFourSpecsRule(doc, base, category, rule.Selectors, &opts, seen, &out.Products, round == 0)
				res.Found += n
				added += n
				out.Review = append(out.Review, review...)
			case ruleKindNuxtData:
				newProducts := scrapeNuxtDataProducts(html, base, category, seen)
				out.Products = append(out.Products, newProducts...)
				n := len(newProducts)
				res.Found += n
				added += n
			case ruleKindJSONLD, ruleKindNextData, ruleKindEmbeddedJSON:
				newProducts := scrapeJSONRuleProducts(html, base, category, rule.Kind, seen)
				out.Products = append(out.Products, newProducts...)
				n := len(newProducts)
				res.Found += n
				added += n
			case ruleKindHeading:
				tags := []string{"h2", "h3"}
				if strings.TrimSpace(rule.HeadingTags) != "" {
					tags = nil
					for _, tg := range strings.Split(rule.HeadingTags, ",") {
						tags = append(tags, strings.TrimSpace(strings.ToLower(tg)))
					}
				}
				newProducts := scrapeHeadingProductsWithOpts(doc, base, seen, category, tags, ctx.labelFirst)
				out.Products = append(out.Products, newProducts...)
				n := len(newProducts)
				res.Found += n
				added += n
			}
		}
		if added == 0 {
			break
		}
	}
	out.Results = results
	out.PageCheck.Products = len(out.Products)
	if out.PageCheck.Checked && len(out.Products) > 0 {
		out.PageCheck.IsProduct = true
	}
	return out
}

// collectCandidateBlocks 收集一条规则的选择器命中的候选块，并去掉祖先
// 元素：一个块包含另一个候选块时，只留最内层的——祖先块的文本是其
// 子块文本的并集，解析它会造出与子块同名同价或错位的重复商品
// （实测 DMIT 定价页因此多出 11 个）。
func collectCandidateBlocks(doc *goquery.Document, selectors []string) []*goquery.Selection {
	var blocks []*goquery.Selection
	seenNode := map[*html.Node]bool{}
	for _, sel := range selectors {
		doc.Find(sel).Each(func(_ int, el *goquery.Selection) {
			n := el.Get(0)
			if n == nil || seenNode[n] {
				return
			}
			seenNode[n] = true
			blocks = append(blocks, el)
		})
	}
	if len(blocks) > 3000 {
		// 极端大页兜底：只看前 3000 个块，避免祖先排查 O(n²) 失控。
		blocks = blocks[:3000]
	}
	keep := make([]*goquery.Selection, 0, len(blocks))
	for _, b := range blocks {
		bn := b.Get(0)
		isAncestor := false
		for _, o := range blocks {
			if o == b {
				continue
			}
			// 只有像商品的后代块（够长且含价格）才算数：卡片内部的
			// .plan-spec、.plan-price 这类小元素不是商品，不能因
			// 为卡片包含它们就把卡片当容器丢掉。
			ot := wsRe.ReplaceAllString(strings.TrimSpace(o.Text()), " ")
			if len([]rune(ot)) < 20 || !strings.ContainsAny(ot, "$€¥") {
				continue
			}
			for p := o.Get(0).Parent; p != nil; p = p.Parent {
				if p == bn {
					isAncestor = true
					break
				}
			}
			if isAncestor {
				break
			}
		}
		if !isAncestor {
			keep = append(keep, b)
		}
	}
	return keep
}

// runFourSpecsRule 执行“四项齐全即商品”：逐块排查 CPU、内存、硬盘、IP。
// 4 项齐全的块直接提取为商品（与其他规则的结果合并去重）；缺 1 项
// 的块、或 4 项齐全但解析不出价格的块，进复核列表（collectReview 时）。
// 返回新认出的商品数与复核项。
func runFourSpecsRule(doc *goquery.Document, base, category string, selectors []string, opts *ruleParseOpts, seen map[string]bool, products *[]ScrapedProduct, collectReview bool) (int, []scrapeReviewItem) {
	found := 0
	var review []scrapeReviewItem
	for _, el := range collectCandidateBlocks(doc, selectors) {
		text := visibleText(el)
		if len(text) < 20 || len(text) > 4000 {
			continue
		}
		hits := fourSpecHitsOf(text)
		// 块内图标规格同样是标签：fa-memory 的裸 "4GB" 就是内存。
		if h := collectIconHints(el); h != nil {
			if h.cpu != nil {
				hits.CPU = true
			}
			if h.ram != nil {
				hits.RAM = true
			}
			if h.storage != nil {
				hits.Disk = true
			}
		}
		if !hits.all() && hits.count() < 3 {
			continue
		}
		p := parseBlockWithOpts(el, base, opts)
		if hits.all() {
			if p == nil {
				// 4 项齐全但没有可解析的价格：强信号候选，进复核。
				if collectReview {
					review = append(review, scrapeReviewItem{
						URL: base, CPU: hits.CPU, RAM: hits.RAM, Disk: hits.Disk, IP: hits.IP,
						Missing: "price", Snippet: truncateRunes(text, 120),
					})
				}
				continue
			}
			cat := category
			if g := groupLabel(el); g != "" {
				cat = g
			}
			if pre := categoryPrefix(cat, p.Name); pre != "" {
				p.Name = pre + " " + p.Name
			}
			p.Category = cat
			p.SourceURL = base
			p.Source = "live"
			key := scrapeDedupKey(cat, p)
			if seen[key] {
				continue
			}
			seen[key] = true
			*products = append(*products, *p)
			found++
			continue
		}
		// 缺 1 项：弱信号。已是其他规则认出的商品就不重复进复核；
		// 否则进复核列表，等人工确认（比如独服页不写 IP 数量）。
		if !collectReview {
			continue
		}
		name := ""
		if p != nil {
			cat := category
			if g := groupLabel(el); g != "" {
				cat = g
			}
			name = p.Name
			if pre := categoryPrefix(cat, p.Name); pre != "" {
				name = pre + " " + p.Name
			}
			// 去重键必须用加前缀后的名字，与 runSelectorRule 一致。
			keyed := *p
			keyed.Name = name
			if seen[scrapeDedupKey(cat, &keyed)] {
				continue
			}
		}
		review = append(review, scrapeReviewItem{
			URL: base, Name: name, CPU: hits.CPU, RAM: hits.RAM, Disk: hits.Disk, IP: hits.IP,
			Missing: hits.missing(), Snippet: truncateRunes(text, 120),
		})
	}
	return found, review
}

// ruleResultsAgg aggregates per-rule results across crawled pages:
// Found sums up, Skipped only when skipped on every page, Applied when
// applied on any page. Keyed by rule name (in-memory seed rules have ID 0).
type ruleResultsAgg struct {
	byName map[string]*scrapeRuleResult
	order  []string
}

func newRuleResultsAgg() *ruleResultsAgg {
	return &ruleResultsAgg{byName: map[string]*scrapeRuleResult{}}
}

func (a *ruleResultsAgg) merge(rs []scrapeRuleResult) {
	for _, r := range rs {
		if ex, ok := a.byName[r.Name]; ok {
			ex.Found += r.Found
			ex.Skipped = ex.Skipped && r.Skipped
			ex.Applied = ex.Applied || r.Applied
			continue
		}
		cp := r
		a.byName[r.Name] = &cp
		a.order = append(a.order, r.Name)
	}
}

// addFound credits n newly found products to a rule by name (used for
// pipeline phases such as the archive history pass, which run outside
// the per-page rule loop).
func (a *ruleResultsAgg) addFound(name string, n int) {
	if ex, ok := a.byName[name]; ok {
		ex.Found += n
		return
	}
	a.byName[name] = &scrapeRuleResult{Name: name, Found: n, Applied: true}
	a.order = append(a.order, name)
}

func (a *ruleResultsAgg) list() []scrapeRuleResult {
	out := make([]scrapeRuleResult, 0, len(a.order))
	for _, n := range a.order {
		out = append(out, *a.byName[n])
	}
	return out
}

// runSelectorRule 按顺序跑一条选择器规则的多个选择器：每组选择器都解析，
// 组内认出 >=3 即停（与原来 scrapePageProducts 的顺序兜底语义一致）。
func runSelectorRule(doc *goquery.Document, base, category string, selectors []string, opts *ruleParseOpts, seen map[string]bool, products *[]ScrapedProduct) int {
	found := 0
	for _, sel := range selectors {
		doc.Find(sel).Each(func(_ int, el *goquery.Selection) {
			p := parseBlockWithOpts(el, base, opts)
			if p == nil {
				return
			}
			cat := category
			if g := groupLabel(el); g != "" {
				cat = g
			}
			if pre := categoryPrefix(cat, p.Name); pre != "" {
				p.Name = pre + " " + p.Name
			}
			p.Category = cat
			p.SourceURL = base
			p.Source = "live"
			key := scrapeDedupKey(cat, p)
			if seen[key] {
				return
			}
			seen[key] = true
			*products = append(*products, *p)
			found++
		})
		if found >= 3 {
			break
		}
	}
	return found
}
