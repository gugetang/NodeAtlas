package main

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"strings"
)

// ---------------------------------------------------------------------------
// 商家抓取配置（轻量）
//
// 解析规则在共享规则库里（scrape_rules），商家默认直接用库。商家配置
// 只放例外：入口、发现方式、抓取上限，以及规则覆盖（优先用哪几条、
// 禁用哪几条）。没有配置的商家走默认值 + 共享规则库。
// ---------------------------------------------------------------------------

type scrapeConfig struct {
	EntryURL        string   `json:"entry_url,omitempty"`
	UseSitemap      *bool    `json:"use_sitemap,omitempty"`      // 默认 true
	FollowLinks     *bool    `json:"follow_links,omitempty"`     // 默认 true
	IncludePatterns []string `json:"include_patterns,omitempty"` // 只跟进含该子串的路径
	ExcludePatterns []string `json:"exclude_patterns,omitempty"` // 跳过含该子串的路径
	MaxPages        int      `json:"max_pages,omitempty"`        // 默认 60
	MaxProducts     int      `json:"max_products,omitempty"`     // 默认 500
	PreferRules     []int64  `json:"prefer_rules,omitempty"`     // 优先用的规则 ID（按所列顺序）
	DisableRules    []int64  `json:"disable_rules,omitempty"`    // 禁用的规则 ID
}

func (c *scrapeConfig) useSitemap() bool  { return c == nil || c.UseSitemap == nil || *c.UseSitemap }
func (c *scrapeConfig) followLinks() bool { return c == nil || c.FollowLinks == nil || *c.FollowLinks }
func (c *scrapeConfig) maxPages() int {
	if c == nil || c.MaxPages <= 0 {
		return 60
	}
	return c.MaxPages
}
func (c *scrapeConfig) maxProducts() int {
	if c == nil || c.MaxProducts <= 0 {
		return 500
	}
	return c.MaxProducts
}

// urlAllowed 判断一条待跟进的链接是否符合商家的包含/排除规则。
func (c *scrapeConfig) urlAllowed(rawURL string) bool {
	if c == nil {
		return true
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	path := u.Path
	for _, pat := range c.ExcludePatterns {
		if pat != "" && (strings.Contains(path, pat) || strings.Contains(rawURL, pat)) {
			return false
		}
	}
	if len(c.IncludePatterns) == 0 {
		return true
	}
	for _, pat := range c.IncludePatterns {
		if pat != "" && (strings.Contains(path, pat) || strings.Contains(rawURL, pat)) {
			return true
		}
	}
	return false
}

func getScrapeConfig(providerID int64) (*scrapeConfig, bool) {
	var raw string
	err := db.QueryRow(`SELECT config FROM provider_scrape_configs WHERE provider_id=?`, providerID).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, false
	}
	if err != nil {
		return nil, false
	}
	var cfg scrapeConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return nil, false
	}
	return &cfg, true
}

func putScrapeConfig(providerID int64, cfg *scrapeConfig) error {
	if cfg == nil {
		_, err := db.Exec(`DELETE FROM provider_scrape_configs WHERE provider_id=?`, providerID)
		return err
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO provider_scrape_configs(provider_id, config, updated_at)
		VALUES (?,?,datetime('now'))
		ON CONFLICT(provider_id) DO UPDATE SET config=excluded.config, updated_at=datetime('now')`,
		providerID, string(b))
	return err
}

// hostOf 取 URL 的 host（小写、去 www./my.），用于按商家域名匹配。
// WHMCS 商店常在 my.<domain> 子域，官网在 www.<domain>，两者是同一商家。
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	h = strings.TrimPrefix(h, "www.")
	return strings.TrimPrefix(h, "my.")
}

func findProviderByURL(rawURL string) (int64, string, bool) {
	host := hostOf(rawURL)
	if host == "" {
		return 0, "", false
	}
	rows, err := db.Query(`SELECT id, website FROM providers WHERE website IS NOT NULL AND website != '' ORDER BY id`)
	if err != nil {
		return 0, "", false
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var website string
		if err := rows.Scan(&id, &website); err != nil {
			continue
		}
		if hostOf(website) == host {
			return id, website, true
		}
	}
	return 0, "", false
}

// seedScrapeConfigByHost 是按域名给新商家的初始配置（保证和现在行为一致）。
func seedScrapeConfigByHost(host string) *scrapeConfig {
	switch host {
	case "soutarmc.com":
		// /vps-hosting/ 是 /vps/ 的落地页副本：没有购买链接，硬盘数字是
		// 硬编码文案（正好 3 倍），抓它会把硬盘来回翻。排除它，只抓 /vps/。
		return &scrapeConfig{ExcludePatterns: []string{"/vps-hosting/"}}
	case "racknerd.com":
		return &scrapeConfig{EntryURL: "https://www.racknerd.com/"}
	case "dmit.io":
		return &scrapeConfig{EntryURL: "https://www.dmit.io/"}
	case "raksmart.com":
		// Plan cards live on the marketing product-line pages; the
		// billing WHMCS store renders empty to automated fetches, and
		// activity/app-market pages only waste the crawl budget.
		return &scrapeConfig{EntryURL: "https://www.raksmart.com/",
			ExcludePatterns: []string{"/activity/", "/app_market/", "/login/"}}
	}
	return nil
}

// ensureSeedScrapeConfig：商家还没有配置时，按域名写入初始配置。
func ensureSeedScrapeConfig(providerID int64, website string) {
	if _, ok := getScrapeConfig(providerID); ok {
		return
	}
	if cfg := seedScrapeConfigByHost(hostOf(website)); cfg != nil {
		_ = putScrapeConfig(providerID, cfg)
	}
}

// seedScrapeConfigs 给库里已有的已知商家补初始配置（启动时跑一次）。
func seedScrapeConfigs() {
	rows, err := db.Query(`SELECT id, website FROM providers WHERE website IS NOT NULL AND website != ''`)
	if err != nil {
		return
	}
	// 先收齐再写：数据库只开一个连接，边遍历边写会死锁。
	type prov struct {
		id      int64
		website string
	}
	var provs []prov
	for rows.Next() {
		var p prov
		if err := rows.Scan(&p.id, &p.website); err != nil {
			continue
		}
		provs = append(provs, p)
	}
	rows.Close()
	for _, p := range provs {
		ensureSeedScrapeConfig(p.id, p.website)
	}
}

// resolveScrapeConfig 取商家的抓取配置：已保存的优先，没有则按域名给种子。
func resolveScrapeConfig(providerID int64, website string) *scrapeConfig {
	if providerID > 0 {
		if cfg, ok := getScrapeConfig(providerID); ok {
			return cfg
		}
	}
	if cfg := seedScrapeConfigByHost(hostOf(website)); cfg != nil {
		return cfg
	}
	return nil
}
