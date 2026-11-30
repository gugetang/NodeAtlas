// SQLite layer (Node built-in node:sqlite, no native addons needed).
const { DatabaseSync } = require('node:sqlite');
const fs = require('fs');
const path = require('path');

const DB_PATH = process.env.DB_PATH || path.join(__dirname, '..', 'data', 'server-directory.db');
fs.mkdirSync(path.dirname(DB_PATH), { recursive: true });

const db = new DatabaseSync(DB_PATH);
db.exec('PRAGMA journal_mode = WAL');
db.exec('PRAGMA foreign_keys = ON');

db.exec(`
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
  virtualization TEXT,
  cpu_model TEXT,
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
  google_id TEXT UNIQUE,
  is_admin INTEGER DEFAULT 0,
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
CREATE TABLE IF NOT EXISTS scrape_jobs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  url TEXT NOT NULL,
  status TEXT DEFAULT 'done',
  products_found INTEGER DEFAULT 0,
  result_json TEXT,
  created_at TEXT DEFAULT (datetime('now'))
);
`);

// Lightweight migrations for databases created before a column existed.
function ensureColumn(table, column, ddl) {
  const cols = db.prepare(`PRAGMA table_info(${table})`).all().map(c => c.name);
  if (!cols.includes(column)) db.exec(`ALTER TABLE ${table} ADD COLUMN ${column} ${ddl}`);
}
// Provider Telegram contact (username or t.me link, admin-filled; shown on
// cards only when set) and domestic/overseas region, which is MANUAL only:
// 'domestic' | 'overseas' | NULL (unset). Scraping never sets it.
ensureColumn('providers', 'telegram', 'TEXT');
ensureColumn('providers', 'region', 'TEXT');
// Seed/default merchants are marked is_default=1; home showcase sections
// only list products from real (non-default) providers.
ensureColumn('providers', 'is_default', 'INTEGER DEFAULT 0');

// ---- settings helpers ----
function getSetting(key, fallback = null) {
  const row = db.prepare('SELECT value FROM settings WHERE key = ?').get(key);
  if (!row) return fallback;
  try { return JSON.parse(row.value); } catch { return row.value; }
}
function setSetting(key, value) {
  const v = typeof value === 'string' ? value : JSON.stringify(value);
  db.prepare(`INSERT INTO settings(key, value) VALUES(?, ?)
    ON CONFLICT(key) DO UPDATE SET value = excluded.value`).run(key, v);
}
function envOrSetting(envKey, settingKey, fallback) {
  const envVal = process.env[envKey];
  if (envVal !== undefined && envVal !== '') return envVal;
  const s = getSetting(settingKey);
  return s !== null && s !== undefined && s !== '' ? s : fallback;
}

// Stock-check interval: minutes in the UI, stored as seconds, floored at 60s.
function stockCheckIntervalSeconds() {
  let s = Number(getSetting('stock_check_interval_seconds',
    process.env.STOCK_CHECK_INTERVAL_SECONDS || 300));
  if (!Number.isFinite(s) || s <= 0) s = 300;
  return Math.max(60, Math.round(s));
}

function fxRates() {
  return {
    USD: Number(process.env.FX_USD || 1),
    CNY: Number(process.env.FX_CNY || 7.2),
    EUR: Number(process.env.FX_EUR || 0.92),
    RUB: Number(process.env.FX_RUB || 90),
  };
}

module.exports = {
  db, getSetting, setSetting, envOrSetting, stockCheckIntervalSeconds, fxRates,
};
