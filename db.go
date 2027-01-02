// SQLite layer (modernc.org/sqlite, pure Go — no CGO).
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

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
  session_token_hash TEXT,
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
  secret_hash TEXT,
  issued_at INTEGER DEFAULT 0,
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
CREATE TABLE IF NOT EXISTS search_terms (
  term TEXT PRIMARY KEY,
  hits INTEGER NOT NULL DEFAULT 0,
  updated_at TEXT DEFAULT (datetime('now'))
);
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

-- Price observations over time (recorded on scrape apply / rescrape
-- when the price actually changes).
CREATE TABLE IF NOT EXISTS price_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  price_month REAL,
  price_year REAL,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_price_history_product ON price_history(product_id, id);

-- Every stock probe result, for observability and backoff decisions.
CREATE TABLE IF NOT EXISTS probe_history (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  result TEXT NOT NULL DEFAULT '',
  locations TEXT DEFAULT '[]',
  duration_ms INTEGER DEFAULT 0,
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_probe_history_product ON probe_history(product_id, id);

-- Per-product probe backoff: consecutive undetermined results push the
-- next probe out exponentially (capped), so a Cloudflare-blocked
-- storefront is not hammered every fast cycle.
CREATE TABLE IF NOT EXISTS product_probe_state (
  product_id INTEGER PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
  fail_streak INTEGER DEFAULT 0,
  next_probe_at TEXT DEFAULT '',
  last_result TEXT DEFAULT '',
  updated_at TEXT DEFAULT (datetime('now'))
);

-- Failed notification deliveries awaiting retry.
CREATE TABLE IF NOT EXISTS notify_retry_queue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  channel TEXT NOT NULL,
  message TEXT NOT NULL,
  attempts INTEGER DEFAULT 0,
  next_at TEXT DEFAULT (datetime('now')),
  created_at TEXT DEFAULT (datetime('now'))
);

-- Rule subscriptions: notify when a restock/new product matches.
CREATE TABLE IF NOT EXISTS rule_subscriptions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT DEFAULT '',
  provider_id INTEGER REFERENCES providers(id) ON DELETE CASCADE,
  location TEXT DEFAULT '',
  max_price_year REAL,
  max_price_month REAL,
  min_ram_mb INTEGER,
  min_cpu INTEGER,
  keyword TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS guest_subscriptions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  email TEXT DEFAULT '',
  telegram TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now')),
  UNIQUE(product_id, email, telegram)
);

-- Stock event timeline: one row per observed restock / sold-out /
-- orderable-location change / location-count change / newly discovered
-- product. qty is the number of orderable locations (datacenters) at
-- probe time, not a unit count (WHMCS does not expose units).
-- CREATE ... IF NOT EXISTS doubles as the migration: openDB re-runs
-- schemaSQL on every start, so existing databases gain the table and
-- its indexes without touching products/subscriptions data.
CREATE TABLE IF NOT EXISTS stock_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
  event_type TEXT NOT NULL CHECK (event_type IN ('restock','soldout','location','qty','new','let_offer')),
  prev_stock TEXT DEFAULT '',
  new_stock TEXT DEFAULT '',
  prev_qty INTEGER DEFAULT 0,
  new_qty INTEGER DEFAULT 0,
  locations TEXT DEFAULT '[]',
  detail TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS idx_stock_events_created ON stock_events(created_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_stock_events_product ON stock_events(product_id, event_type, detail, created_at);
CREATE INDEX IF NOT EXISTS idx_stock_events_provider ON stock_events(provider_id, id DESC);

-- LET offer ingest idempotency: one row per source_id pushed by the
-- LowEndTalk bot; a repeat source_id updates the product but never
-- creates a second let_offer event. payload keeps the raw push for audit.
CREATE TABLE IF NOT EXISTS let_ingests (
  source_id TEXT PRIMARY KEY,
  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
  event_id INTEGER NOT NULL DEFAULT 0,
  payload TEXT DEFAULT '',
  source TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now'))
);

-- Private guest messages to the site owner (cooperation / feedback).
-- Never shown publicly: only the admin endpoints read this table.
CREATE TABLE IF NOT EXISTS guest_messages (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  nickname TEXT NOT NULL,
  contact TEXT NOT NULL,
  content TEXT NOT NULL,
  ip TEXT NOT NULL DEFAULT '',
  user_agent TEXT NOT NULL DEFAULT '',
  is_read INTEGER NOT NULL DEFAULT 0,
  created_at TEXT DEFAULT (datetime('now')),
  read_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_guest_messages_unread ON guest_messages(is_read, id DESC);
CREATE INDEX IF NOT EXISTS idx_guest_messages_ip_created ON guest_messages(ip, created_at);

-- Egress exits for scraping/probes (HTTP/HTTPS/SOCKS5). url may carry
-- credentials; the admin API only returns it password-masked.
CREATE TABLE IF NOT EXISTS exit_proxies (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT DEFAULT '',
  url TEXT NOT NULL,
  enabled INTEGER DEFAULT 1,
  sort_order INTEGER DEFAULT 0,
  last_ip TEXT DEFAULT '',
  last_latency_ms INTEGER DEFAULT 0,
  last_status TEXT DEFAULT '',
  last_error TEXT DEFAULT '',
  last_checked_at TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now'))
);

-- Provider cookie renewal: per-host exit + refresh URL + interval.
-- cookie_header is a credential; the admin API never returns values.
CREATE TABLE IF NOT EXISTS browser_sessions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  host TEXT NOT NULL,
  exit_id INTEGER DEFAULT 0,
  login_url TEXT NOT NULL,
  probe_url TEXT NOT NULL,
  enabled INTEGER DEFAULT 1,
  last_status TEXT DEFAULT '',
  last_stock TEXT DEFAULT '',
  last_error TEXT DEFAULT '',
  last_probed_at TEXT DEFAULT '',
  last_notified_at TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now')),
  updated_at TEXT DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS provider_cookies (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  host TEXT NOT NULL,
  exit_id INTEGER DEFAULT 0,
  refresh_url TEXT NOT NULL,
  interval_hours INTEGER DEFAULT 24,
  user_agent TEXT DEFAULT '',
  cookie_header TEXT DEFAULT '',
  enabled INTEGER DEFAULT 1,
  last_status TEXT DEFAULT '',
  last_error TEXT DEFAULT '',
  last_refreshed_at TEXT DEFAULT '',
  created_at TEXT DEFAULT (datetime('now')),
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
	cleanupLegacyProviderDescriptions()
	// Scrape-job history was removed; drop its table from old DBs.
	_, _ = db.Exec(`DROP TABLE IF EXISTS scrape_jobs`)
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
		{"providers", "payment_methods", "TEXT"},
		{"providers", "contact_email", "TEXT"},
		{"providers", "refund_policy", "TEXT"},
		{"providers", "enabled", "INTEGER DEFAULT 1"},
		// LET-new provider mark: set when the LET feed creates the
		// provider (or its first product), cleared on the first
		// successful probe verdict. While set, a blocked probe
		// sends the dedicated new-merchant reminder (throttled by
		// let_block_notified_at, 24h) instead of the generic
		// browser-session one.
		{"providers", "let_new_at", "TEXT"},
		{"providers", "let_block_notified_at", "TEXT"},
		// Blocked-probe reminder throttle for every merchant
		// (Lang 2027-01-02: 所有商家探针被拦截都消息提醒):
		// one reminder per provider per 24h, cleared on the
		// next successful verdict so a re-block reminds again.
		{"providers", "block_notified_at", "TEXT"},
		{"products", "promo_code", "TEXT"},
		{"providers", "review_url", "TEXT"},
		{"products", "review_url", "TEXT"},
		{"products", "review_name", "TEXT"},
		{"products", "review_url2", "TEXT"},
		{"products", "review_name2", "TEXT"},
		{"products", "traffic_direction", "TEXT"},
		{"browser_sessions", "manual_verified_at", "TEXT"},
		{"users", "email_verified", "INTEGER DEFAULT 0"},
		// Login-method bindings: tg_bound marks an explicit TG *login*
		// binding (tg_chat_id alone is not one — notifications resolve and
		// store it too). Old rows default to 0 = unbound. google_email is
		// the display identifier for a bound Google account.
		{"users", "tg_bound", "INTEGER DEFAULT 0"},
		{"users", "notify_channel", "TEXT DEFAULT 'both'"},
		{"users", "google_email", "TEXT"},
		{"let_ingests", "source", "TEXT DEFAULT ''"},
		// TG proof codes: browser-secret hash + issuance time (unix
		// seconds) for the message-date check.
		{"tg_proof_codes", "secret_hash", "TEXT"},
		{"tg_proof_codes", "issued_at", "INTEGER DEFAULT 0"},
		{"tg_proof_codes", "seen_chat_id", "TEXT"},
		{"tg_proof_codes", "seen_username", "TEXT"},
		{"tg_proof_codes", "seen_at", "INTEGER DEFAULT 0"},
		// Registration codes get the same guess counter as the other
		// email-code tables (5 wrong guesses lock the code).
		{"email_verifications", "attempts", "INTEGER DEFAULT 0"},
		// Hash of the session that requested an account-change code,
		// so a password change can revoke every *other* session.
		{"account_change_codes", "session_token_hash", "TEXT"},
	} {
		if err := ensureColumn(m.table, m.column, m.ddl); err != nil {
			return err
		}
	}
	// TG proof codes: invalidate legacy/expired/duplicate active codes
	// (legacy rows have no browser secret and can never confirm under
	// the new scheme), then enforce one active row per code value.
	if _, err := db.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE used = 0 AND (
		expires_at <= datetime('now') OR secret_hash IS NULL OR secret_hash = ''
		OR id NOT IN (SELECT MIN(id) FROM tg_proof_codes WHERE used = 0 GROUP BY code))`); err != nil {
		return fmt.Errorf("tg_proof_codes cleanup: %w", err)
	}
	if _, err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS idx_tg_proof_active_code
		ON tg_proof_codes(code) WHERE used = 0`); err != nil {
		return fmt.Errorf("tg_proof_codes active-code index: %w", err)
	}
	resetAuthRateLimits()
	// NodeScan rename (2027-01-02): rewrite stored brand/domain strings.
	_, _ = db.Exec(`UPDATE settings SET value = REPLACE(REPLACE(value, 'NodeAtlas', 'NodeScan'), 'na.alicloud.ru', 'ns.alicloud.ru') WHERE value LIKE '%NodeAtlas%' OR value LIKE '%na.alicloud.ru%'`)
	// One-time: users registered before email verification existed are trusted.
	// (Guarded by a settings flag so new unverified accounts are not
	// auto-verified by a later restart.)
	if _, ok := getSettingRaw("email_verify_migrated"); !ok {
		if _, err := db.Exec(`UPDATE users SET email_verified = 1`); err != nil {
			return err
		}
		setSetting("email_verify_migrated", "1")
	}
	// One browser session per domain: merge www/bare duplicates and
	// enforce it with a unique index.
	if err := dedupeBrowserSessions(); err != nil {
		return fmt.Errorf("browser sessions: %w", err)
	}
	// Clear stored BGP/LG-style buy links + their auto-created
	// sessions (Cloudnium/bgp.tools): never a probe target.
	cleanupNonOrderLinks()
	// LET offer-feed products are probed like monitored plans
	// (buy link only, strict verdict — see probeLETOfferStock), so
	// no startup stock correction: a genuinely sold-out LET offer
	// must stay out across restarts.
	// Backfill LET product IP counts from their config text (payloads
	// before ipv4/ipv6 fields existed): name mentions IPv6 or /64.
	if res, err := db.Exec(`UPDATE products SET ipv6 = 1
		WHERE COALESCE(ipv6, 0) = 0
		AND (name LIKE '%IPv6%' OR name LIKE '%/64%')
		AND (id IN (SELECT product_id FROM let_ingests) OR COALESCE(tags, '') LIKE '%"LET"%')`); err == nil {
		if n, _ := res.RowsAffected(); n > 0 {
			log.Printf("LET ipv6 backfill: %d products", n)
		}
	}
	if _, err := db.Exec(`UPDATE products SET ipv4 = 1
		WHERE COALESCE(ipv4, 0) = 0 AND name LIKE '%IPv4%'
		AND (id IN (SELECT product_id FROM let_ingests) OR COALESCE(tags, '') LIKE '%"LET"%')`); err != nil {
		return err
	}
	// Seed the scrape rule library (idempotent: inserts only missing names).
	if err := seedScrapeRules(); err != nil {
		return fmt.Errorf("seed scrape rules: %w", err)
	}
	return nil
}

// migrateStockEventsLetOffer rebuilds stock_events when the existing
// table's CHECK constraint predates the let_offer event type (SQLite
// cannot alter a CHECK in place). Rows and indexes are preserved.
func migrateStockEventsLetOffer() error {
	var sqlText string
	err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='table' AND name='stock_events'`).Scan(&sqlText)
	if err != nil {
		return nil // fresh DB: schemaSQL already created the new shape
	}
	if strings.Contains(sqlText, "let_offer") {
		return nil
	}
	stmts := []string{
		`PRAGMA foreign_keys=OFF`,
		`CREATE TABLE stock_events_new (
		  id INTEGER PRIMARY KEY AUTOINCREMENT,
		  product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
		  provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
		  event_type TEXT NOT NULL CHECK (event_type IN ('restock','soldout','location','qty','new','let_offer')),
		  prev_stock TEXT DEFAULT '',
		  new_stock TEXT DEFAULT '',
		  prev_qty INTEGER DEFAULT 0,
		  new_qty INTEGER DEFAULT 0,
		  locations TEXT DEFAULT '[]',
		  detail TEXT DEFAULT '',
		  created_at TEXT DEFAULT (datetime('now'))
		)`,
		`INSERT INTO stock_events_new(id, product_id, provider_id, event_type,
			prev_stock, new_stock, prev_qty, new_qty, locations, detail, created_at)
			SELECT id, product_id, provider_id, event_type,
			prev_stock, new_stock, prev_qty, new_qty, locations, detail, created_at
			FROM stock_events`,
		`DROP TABLE stock_events`,
		`ALTER TABLE stock_events_new RENAME TO stock_events`,
		`CREATE INDEX IF NOT EXISTS idx_stock_events_created ON stock_events(created_at DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_stock_events_product ON stock_events(product_id, event_type, detail, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_stock_events_provider ON stock_events(provider_id, id DESC)`,
		`PRAGMA foreign_keys=ON`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			_, _ = db.Exec(`PRAGMA foreign_keys=ON`)
			return err
		}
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

// ---- project timezone ----

// projectTimezone is the admin-selected IANA timezone (settings key
// "timezone", default Asia/Shanghai). It drives notification
// timestamps, the daily maintenance hour and frontend date display.
func projectTimezone() string {
	if v, ok := getSettingString("timezone"); ok && v != "" {
		if _, err := time.LoadLocation(v); err == nil {
			return v
		}
	}
	return "Asia/Shanghai"
}

func projectLocation() *time.Location {
	loc, err := time.LoadLocation(projectTimezone())
	if err != nil {
		return time.UTC
	}
	return loc
}

func projectNow() time.Time { return time.Now().In(projectLocation()) }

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
// env), floored at 60s.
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
		s = 300
	}
	if s <= 0 || s != s { // NaN guard
		s = 300
	}
	n := int(jsRound(s))
	if n < 60 {
		n = 60
	}
	return n
}

// promoLink is one footer promotion link (settings key "promo_links"):
// display name + URL, admin-controlled sort order and on/off switch.
type promoLink struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Sort    int    `json:"sort"`
	Enabled bool   `json:"enabled"`
	Logo    string `json:"logo,omitempty"`
}

// promoLinks returns the configured footer promotion links, sorted by
// Sort (stable, so equal sorts keep the admin's list order). Entries
// without a name or a non-http(s) URL are dropped.
func promoLinks() []promoLink {
	v := getSetting("promo_links", nil)
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []promoLink
	for _, e := range arr {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		url, _ := m["url"].(string)
		name = strings.TrimSpace(name)
		url = strings.TrimSpace(url)
		if name == "" || !(strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")) {
			continue
		}
		it := promoLink{Name: name, URL: url, Enabled: true}
		if f, ok := m["sort"].(float64); ok {
			it.Sort = int(f)
		}
		if b, ok := m["enabled"].(bool); ok {
			it.Enabled = b
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Sort < out[j].Sort })
	return out
}

// publicPromoLinks is promoLinks filtered to enabled entries, for the
// public config / footer.
func publicPromoLinks() []promoLink {
	var out []promoLink
	for _, it := range promoLinks() {
		if it.Enabled {
			it.Logo = promoLogoURL(it.URL)
			out = append(out, it)
		}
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
// showRulesMenu: rule library menu hidden by default; admin can
// enable it in Site Settings. Position in the menu is unchanged.
func settingInt(key string, def int) int {
	v, _ := getSettingString(key)
	n, err := strconv.Atoi(v)
	if err != nil || n < 10 || n > 80 {
		return def
	}
	return n
}

func showRulesMenu() bool {
	v, _ := getSettingString("show_rules_menu")
	return v == "true" || v == "1"
}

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
