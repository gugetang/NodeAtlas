// SQLite layer (modernc.org/sqlite, pure Go — no CGO).
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

var db *sql.DB

// dbFilePath is the SQLite file in use (set by openDB); the backup
// download/restore handlers need it to copy/replace the file.
var dbFilePath string

const schemaSQL = `
CREATE TABLE IF NOT EXISTS providers (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  slug TEXT NOT NULL UNIQUE,
  website TEXT,
  logo_url TEXT,
  description TEXT DEFAULT '',
  company TEXT,
  founded INTEGER,
  rating REAL DEFAULT 0,
  premium INTEGER DEFAULT 0,
  verified INTEGER DEFAULT 1,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS products (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  slug TEXT NOT NULL,
  cpu INTEGER,
  ram_mb INTEGER,
  storage_gb REAL,
  traffic_gb REAL,
  traffic_unlimited INTEGER DEFAULT 0,
  ipv4 INTEGER DEFAULT 1,
  ipv6 INTEGER DEFAULT 0,
  locations TEXT DEFAULT '[]',
  price_month REAL,
  price_year REAL,
  currency TEXT DEFAULT 'USD',
  original_price REAL,
  original_currency TEXT,
  original_period TEXT,
  stock TEXT DEFAULT 'unknown' CHECK (stock IN ('in','out','unknown')),
  delisted INTEGER DEFAULT 0,
  -- source is "live" or "archive" (web.archive.org snapshot); snapshot_date
  -- is the capture date for archive rows, so a snapshot-time price is
  -- never mistaken for a current one.
  source TEXT,
  snapshot_date TEXT,
  virtualization TEXT,
  cpu_model TEXT,
  arch TEXT,
  disk_type TEXT,
  port_speed TEXT,
  test_ip TEXT,
  buy_url TEXT,
  source_url TEXT,
  promo_code TEXT,
  tags TEXT DEFAULT '[]',
  featured INTEGER DEFAULT 0,
  hot_score INTEGER DEFAULT 0,
  views INTEGER DEFAULT 0,
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_products_provider ON products(provider_id);
CREATE INDEX IF NOT EXISTS idx_products_stock ON products(stock);
CREATE INDEX IF NOT EXISTS idx_products_featured ON products(featured);
CREATE INDEX IF NOT EXISTS idx_products_hot ON products(hot_score);
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  email TEXT NOT NULL UNIQUE,
  password_hash TEXT,
  name TEXT,
  telegram_username TEXT,
  tg_chat_id TEXT,
  tg_bound INTEGER DEFAULT 0,
  google_id TEXT UNIQUE,
  google_email TEXT,
  is_admin INTEGER DEFAULT 0,
  email_verified INTEGER DEFAULT 0,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS email_verifications (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  email TEXT NOT NULL,
  code TEXT NOT NULL,
  attempts INTEGER DEFAULT 0,
  used INTEGER DEFAULT 0,
  expires_at TEXT NOT NULL,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_email_verif_email ON email_verifications(email);
-- Login-method binding codes: emailed 6-digit codes for binding/unbinding
-- a Google/Telegram login method (5 min TTL, single-use, 5 wrong attempts
-- locks that attempt). Separate from email_verifications (registration,
-- 15 min) because the TTL and lockout rules differ.
CREATE TABLE IF NOT EXISTS bind_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider TEXT NOT NULL,
  action TEXT NOT NULL,
  code TEXT NOT NULL,
  attempts INTEGER DEFAULT 0,
  used INTEGER DEFAULT 0,
  expires_at TEXT NOT NULL,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_bind_codes_scope ON bind_codes(user_id, provider, action);
-- Account-change codes: emailed 6-digit codes for changing the account
-- email or password (5 min TTL, single-use, 5 wrong attempts locks that
-- attempt, 60 s between sends to the same target). Separate from
-- bind_codes: those codes are scoped to a login method, these are scoped
-- to a target email address, so a code sent to one address cannot be
-- spent on a change to another address.
CREATE TABLE IF NOT EXISTS account_change_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  target_email TEXT NOT NULL,
  code TEXT NOT NULL,
  attempts INTEGER DEFAULT 0,
  used INTEGER DEFAULT 0,
  expires_at TEXT NOT NULL,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_acct_codes_scope ON account_change_codes(user_id, kind, target_email);
-- Telegram proof codes: the code the user sends to the bot (bind) or to
-- prove TG ownership at TG login. user_id is NULL for login codes.
CREATE TABLE IF NOT EXISTS tg_proof_codes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER,
  purpose TEXT NOT NULL,
  code TEXT NOT NULL,
  initiator TEXT DEFAULT '',
  used INTEGER DEFAULT 0,
  expires_at TEXT NOT NULL,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_tg_proof_codes_code ON tg_proof_codes(code);
-- Identities explicitly unbound by their owner: they cannot log in again
-- until re-bound. (Never-bound identities have no row, so their login
-- behaviour is unchanged.)
CREATE TABLE IF NOT EXISTS unbound_logins (
  provider TEXT NOT NULL,
  provider_id TEXT NOT NULL,
  user_id INTEGER NOT NULL,
  created_at TEXT DEFAULT (datetime('now')),
  PRIMARY KEY (provider, provider_id)
);
-- Audit trail for bind/unbind operations (shown on the account page).
CREATE TABLE IF NOT EXISTS bind_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  provider TEXT NOT NULL,
  action TEXT NOT NULL,
  result TEXT NOT NULL,
  detail TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token TEXT NOT NULL UNIQUE,
  created_at TEXT DEFAULT (datetime('now')),
  expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS subscriptions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  created_at TEXT DEFAULT (datetime('now')),
  UNIQUE(user_id, product_id)
);
CREATE TABLE IF NOT EXISTS notifications (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  channel TEXT NOT NULL,
  status TEXT NOT NULL,
  message TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT
);

CREATE TABLE IF NOT EXISTS stock_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL, provider_id INTEGER NOT NULL,
  event_type TEXT NOT NULL CHECK (event_type IN ('restock','soldout','location','qty','new','let_offer')),
  prev_stock TEXT DEFAULT '', new_stock TEXT DEFAULT '',
  prev_qty INTEGER DEFAULT 0, new_qty INTEGER DEFAULT 0,
  locations TEXT DEFAULT '[]', detail TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_stock_events_product ON stock_events(product_id, created_at);
CREATE INDEX IF NOT EXISTS idx_stock_events_created ON stock_events(created_at);
CREATE INDEX IF NOT EXISTS idx_stock_events_type ON stock_events(event_type, created_at);
CREATE TABLE IF NOT EXISTS let_ingests (
  source_id TEXT PRIMARY KEY,
  product_id INTEGER NOT NULL, provider_id INTEGER NOT NULL,
  event_id INTEGER DEFAULT 0, payload TEXT DEFAULT '', source TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now')), updated_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS guest_messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  nickname TEXT DEFAULT '', contact TEXT DEFAULT '', content TEXT NOT NULL,
  ip TEXT DEFAULT '', user_agent TEXT DEFAULT '',
  is_read INTEGER DEFAULT 0, read_at TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS browser_sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT, host TEXT, exit_id INTEGER DEFAULT 0,
  login_url TEXT DEFAULT '', probe_url TEXT DEFAULT '', enabled INTEGER DEFAULT 1,
  last_status TEXT DEFAULT '', last_stock TEXT DEFAULT '', last_error TEXT DEFAULT '',
  last_probed_at TEXT, last_notified_at TEXT
);
CREATE TABLE IF NOT EXISTS exit_proxies (
  id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT DEFAULT '', url TEXT DEFAULT '',
  enabled INTEGER DEFAULT 1, sort_order INTEGER DEFAULT 0, last_ip TEXT DEFAULT '',
  last_latency_ms INTEGER DEFAULT 0, last_status TEXT DEFAULT '', last_error TEXT DEFAULT '',
  last_checked_at TEXT, created_at TEXT DEFAULT (datetime('now')), updated_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS provider_cookies (
  id INTEGER PRIMARY KEY AUTOINCREMENT, host TEXT, exit_id INTEGER DEFAULT 0,
  refresh_url TEXT DEFAULT '', interval_hours INTEGER DEFAULT 24, user_agent TEXT DEFAULT '',
  cookie_header TEXT DEFAULT '', enabled INTEGER DEFAULT 1, last_status TEXT DEFAULT '',
  last_error TEXT DEFAULT '', last_refreshed_at TEXT
);
CREATE TABLE IF NOT EXISTS rule_subscriptions (
  id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL, name TEXT DEFAULT '',
  provider_id INTEGER, location TEXT DEFAULT '', max_price_year REAL, max_price_month REAL,
  min_ram_mb INTEGER, min_cpu INTEGER, keyword TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS price_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT, product_id INTEGER NOT NULL,
  price_month REAL, price_year REAL, created_at TEXT DEFAULT (datetime('now'))
);

-- Notification retry queue: failed Telegram/email deliveries retried
-- by notifyRetryLoop (backend_plus.go) with exponential spacing.
CREATE TABLE IF NOT EXISTS notify_retry_queue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  channel TEXT NOT NULL,
  message TEXT DEFAULT '',
  attempts INTEGER DEFAULT 0,
  next_at TEXT NOT NULL,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_notify_retry_due ON notify_retry_queue(next_at);
-- Per-product stock probe outcomes (admin probe-history view), pruned
-- to the last 200 rows per product by recordProbe.
CREATE TABLE IF NOT EXISTS probe_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  result TEXT DEFAULT '',
  locations TEXT DEFAULT '[]',
  duration_ms INTEGER DEFAULT 0,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_probe_history_product ON probe_history(product_id, id);
-- Exponential backoff state for undetermined probes (probeDue gate).
CREATE TABLE IF NOT EXISTS product_probe_state (
  product_id INTEGER PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
  fail_streak INTEGER DEFAULT 0,
  next_probe_at TEXT DEFAULT '',
  last_result TEXT DEFAULT '',
  updated_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS scrape_jobs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  url TEXT NOT NULL,
  status TEXT DEFAULT 'done',
  products_found INTEGER DEFAULT 0,
  result_json TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);

-- Site visit log (retained 30 days, auto-pruned on insert).
CREATE TABLE IF NOT EXISTS visits (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ip TEXT NOT NULL,
  country TEXT DEFAULT '',
  path TEXT DEFAULT '',
  user_agent TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_visits_created_at ON visits(created_at);
CREATE INDEX IF NOT EXISTS idx_visits_country ON visits(country);

-- Scrape rule library: one row per parsing strategy (shared when
-- provider_id is NULL, provider-specific otherwise).
CREATE TABLE IF NOT EXISTS scrape_rules (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  kind TEXT NOT NULL,
  enabled INTEGER DEFAULT 1,
  priority INTEGER DEFAULT 100,
  url_patterns TEXT DEFAULT '[]',
  page_patterns TEXT DEFAULT '[]',
  only_when_few INTEGER DEFAULT 0,
  selectors TEXT DEFAULT '[]',
  name_selector TEXT DEFAULT '',
  price_selector TEXT DEFAULT '',
  spec_selector TEXT DEFAULT '',
  buy_selector TEXT DEFAULT '',
  heading_tags TEXT DEFAULT '',
  provider_id INTEGER REFERENCES providers(id) ON DELETE CASCADE,
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now'))
);

-- Light per-provider scrape config: crawl knobs + rule overrides.
-- Parsing rules live in scrape_rules; providers default to the shared library.
CREATE TABLE IF NOT EXISTS provider_scrape_configs (
  provider_id INTEGER PRIMARY KEY REFERENCES providers(id) ON DELETE CASCADE,
  config TEXT NOT NULL DEFAULT '{}',
  updated_at TEXT DEFAULT (datetime('now'))
);
`

// openDB opens (and creates) the SQLite database, applies the schema and the
// lightweight column migrations for databases created before a column existed.
func openDB(dbPath string) error {
	dbFilePath = dbPath
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	var err error
	db, err = sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		return err
	}
	// Serialize all access through one connection: SQLite is single-writer
	// and this service is small; it also matches Node's synchronous driver.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		return fmt.Errorf("schema: %w", err)
	}
	if err := migrateStockEventsLetOffer(); err != nil {
		return fmt.Errorf("stock_events migration: %w", err)
	}
	for _, m := range []struct{ table, column, ddl string }{
		{"providers", "telegram", "TEXT"},
		{"providers", "region", "TEXT"},
		{"providers", "is_default", "INTEGER DEFAULT 0"},
		{"products", "arch", "TEXT"},
		// Delisted marks plans that no longer appear on the live site.
		// It is a separate column because stock has a CHECK constraint
		// ('in','out','unknown') that cannot hold a fourth value, and
		// the stock recheck must never flip a delisted plan back to "in".
		{"products", "delisted", "INTEGER DEFAULT 0"},
		// Source + snapshot date for archive-sourced plans (DMIT: the
		// live site is Cloudflare-blocked, so products come from
		// web.archive.org snapshots and must carry their capture date).
		{"products", "source", "TEXT"},
		{"products", "snapshot_date", "TEXT"},
		{"products", "promo_code", "TEXT"},
		{"users", "email_verified", "INTEGER DEFAULT 0"},
		// Login-method bindings: tg_bound marks an explicit TG *login*
		// binding (tg_chat_id alone is not one — notifications resolve and
		// store it too). Old rows default to 0 = unbound. google_email is
		// the display identifier for a bound Google account.
		{"users", "tg_bound", "INTEGER DEFAULT 0"},
		{"users", "google_email", "TEXT"},
		// Registration codes get the same attempt lockout as bind/account
		// codes; TG proof codes record who initiated them (client IP for
		// login codes) so a code cannot be confirmed from elsewhere.
		{"email_verifications", "attempts", "INTEGER DEFAULT 0"},
		{"tg_proof_codes", "initiator", "TEXT DEFAULT ''"},
	} {
		if err := ensureColumn(m.table, m.column, m.ddl); err != nil {
			return err
		}
	}
	// One-time: users registered before email verification existed are trusted.
	// (Guarded by a settings flag so new unverified accounts are not
	// auto-verified by a later restart.)
	if _, ok := getSettingRaw("email_verify_migrated"); !ok {
		if _, err := db.Exec(`UPDATE users SET email_verified = 1`); err != nil {
			return err
		}
		setSetting("email_verify_migrated", "1")
	}
	// One-time: probe every product once a minute. Older deployments
	// stored stock_check_interval_seconds=300 (and a 30s fast lane),
	// which kept the generic cycle at 5min while WHMCS hammered every
	// 30s. Reset both stored intervals to 60 once; the marker keeps a
	// later admin change from being overwritten on restart.
	if _, ok := getSettingRaw("stock_interval_60_migrated"); !ok {
		setSetting("stock_check_interval_seconds", "60")
		setSetting("fast_stock_interval_seconds", "60")
		setSetting("stock_interval_60_migrated", "1")
	}
	resetExitCooldowns()
	// Seed the scrape rule library (idempotent: inserts only missing names).
	if err := seedScrapeRules(); err != nil {
		return fmt.Errorf("seed scrape rules: %w", err)
	}
	return nil
}

func ensureColumn(table, column, ddl string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt any
		var pk int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = db.Exec(fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, table, column, ddl))
	return err
}

// ---- settings helpers ----

// getSettingRaw returns the stored string value, or "" when absent.
func getSettingRaw(key string) (string, bool) {
	var v string
	err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if err != nil {
		return "", false
	}
	return v, true
}

// getSetting mirrors Node's getSetting: JSON-parse the stored value, fall
// back to the raw string when it is not valid JSON.
func getSetting(key string, fallback any) any {
	v, ok := getSettingRaw(key)
	if !ok {
		return fallback
	}
	return parseJSONValue(v, v)
}

// getSettingString returns the stored value as a plain string (raw, no JSON
// parsing) — used by envOrSetting.
func getSettingString(key string) (string, bool) {
	return getSettingRaw(key)
}

func setSetting(key string, value any) {
	var v string
	switch t := value.(type) {
	case string:
		v = t
	case nil:
		v = ""
	default:
		b, err := json.Marshal(t)
		if err != nil {
			v = fmt.Sprint(t)
		} else {
			v = string(b)
		}
	}
	_, _ = db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, v)
}

// envOrSetting mirrors Node: a non-empty env var wins, then a non-empty
// setting, then the fallback.
func envOrSetting(envKey, settingKey, fallback string) string {
	if v := os.Getenv(envKey); v != "" {
		return v
	}
	if s, ok := getSettingString(settingKey); ok && s != "" {
		return s
	}
	return fallback
}

// stockCheckIntervalSeconds: stored seconds (or STOCK_CHECK_INTERVAL_SECONDS
// env), default 60s (probe all products once a minute), floored at 60s.
func stockCheckIntervalSeconds() int {
	s := 0.0
	if v, ok := getSettingRaw("stock_check_interval_seconds"); ok && v != "" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			s = f
		}
	}
	if s == 0 {
		if ev := os.Getenv("STOCK_CHECK_INTERVAL_SECONDS"); ev != "" {
			if f, err := strconv.ParseFloat(strings.TrimSpace(ev), 64); err == nil {
				s = f
			}
		}
	}
	if s == 0 {
		s = 60
	}
	if s <= 0 || s != s { // NaN guard
		s = 60
	}
	n := int(jsRound(s))
	if n < 60 {
		n = 60
	}
	return n
}

// ---- banner (homepage carousel) settings ----

func bannerEnabled() bool {
	v := getSetting("banner_enabled", true)
	if b, ok := v.(bool); ok {
		return b
	}
	if s, ok := v.(string); ok {
		return s != "false" && s != "0"
	}
	return true
}

func bannerAutoplay() bool {
	v := getSetting("banner_autoplay", true)
	if b, ok := v.(bool); ok {
		return b
	}
	if s, ok := v.(string); ok {
		return s != "false" && s != "0"
	}
	return true
}

func bannerIntervalSeconds() int {
	s := 0.0
	if v, ok := getSettingRaw("banner_interval_seconds"); ok && v != "" {
		if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
			s = f
		}
	}
	if s <= 0 {
		s = 5
	}
	if s < 2 {
		s = 2
	}
	if s > 60 {
		s = 60
	}
	return int(s)
}

// bannerSlides returns the enabled slide numbers (1..5), default all five.
func bannerSlides() []int {
	v := getSetting("banner_slides", nil)
	if v == nil {
		return []int{1, 2, 3, 4, 5}
	}
	var out []int
	switch t := v.(type) {
	case []any:
		for _, e := range t {
			if f, ok := e.(float64); ok {
				n := int(f)
				if n >= 1 && n <= 5 {
					out = append(out, n)
				}
			}
		}
	case string:
		for _, part := range strings.Split(t, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n >= 1 && n <= 5 {
				out = append(out, n)
			}
		}
	}
	if len(out) == 0 {
		return []int{1, 2, 3, 4, 5}
	}
	return out
}

// bannerItem is one homepage carousel banner: an image URL plus an
// optional title (tooltip/aria-label) and an optional click-through link.
type bannerItem struct {
	Image string `json:"image"`
	Title string `json:"title"`
	Link  string `json:"link"`
}

// bannerItems returns the configured banner list (settings key
// "banner_items"), or nil when none is configured — callers fall back to
// the legacy banner_slides numbers.
func bannerItems() []bannerItem {
	v := getSetting("banner_items", nil)
	if v == nil {
		return nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	strVal := func(m map[string]any, k string) string {
		if s, ok := m[k].(string); ok {
			return strings.TrimSpace(s)
		}
		return ""
	}
	var out []bannerItem
	for _, e := range arr {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		it := bannerItem{Image: strVal(m, "image"), Title: strVal(m, "title"), Link: strVal(m, "link")}
		if it.Image == "" {
			continue
		}
		out = append(out, it)
	}
	return out
}

// cardFieldKeys are the product-card fields the admin can toggle in
// settings, in display order. They map 1:1 to product fields; the
// settings key "card_fields" stores the enabled subset. "ip" controls
// both the IPv4 and IPv6 rows; "arch" is the CPU architecture
// (x86_64 / ARM64); "cpu_model" is the CPU model string;
// "virtualization" is the container type (KVM / LXC / OpenVZ ...).
var cardFieldKeys = []string{"cpu", "ram", "storage", "traffic", "ip", "port_speed",
	"virtualization", "locations", "custom_tags", "price", "stock", "cpu_model", "arch"}

// cardFields returns the enabled product-card fields. Unset means all
// fields (existing display unchanged); an explicitly saved empty list
// means none.
func cardFields() []string {
	v := getSetting("card_fields", nil)
	if v == nil {
		return append([]string{}, cardFieldKeys...)
	}
	arr, ok := v.([]any)
	if !ok {
		return append([]string{}, cardFieldKeys...)
	}
	if len(arr) == 0 {
		return []string{}
	}
	allowed := map[string]bool{}
	for _, k := range cardFieldKeys {
		allowed[k] = true
	}
	out := []string{}
	seen := map[string]bool{}
	for _, e := range arr {
		s, ok := e.(string)
		if !ok || !allowed[s] || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if len(out) == 0 {
		return append([]string{}, cardFieldKeys...)
	}
	return out
}

// fxRates returns the currency rates relative to 1 USD.
func fxRates() map[string]any {
	get := func(env string, def float64) float64 {
		if v := os.Getenv(env); v != "" {
			if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
				return f
			}
		}
		return def
	}
	return map[string]any{
		"USD": get("FX_USD", 1),
		"CNY": get("FX_CNY", 7.2),
		"EUR": get("FX_EUR", 0.92),
		"RUB": get("FX_RUB", 90),
	}
}
