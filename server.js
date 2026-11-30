// Server Directory — VPS deals directory with provider scraping,
// stock monitoring and restock alerts. Single service: Express API + static SPA.
const express = require('express');
const path = require('path');
const crypto = require('crypto');
const bcrypt = require('bcryptjs');
const { db, getSetting, setSetting, envOrSetting, stockCheckIntervalSeconds, fxRates } = require('./src/db');
const { seed } = require('./src/seed');
const { scrapeProvider, probeStock } = require('./src/scraper');
const { notifySubscriber } = require('./src/notify');

const PORT = Number(process.env.PORT || 3000);
const HOST = process.env.HOST || '0.0.0.0';
const PUBLIC_URL = (process.env.PUBLIC_URL || '').replace(/\/$/, '');
const SESSION_SECRET = process.env.SESSION_SECRET || 'dev-secret-change-me';

const app = express();
app.use(express.json({ limit: '2mb' }));
app.use(express.static(path.join(__dirname, 'public'), { maxAge: '1h' }));

// ---------- helpers ----------
function slugify(s) {
  return String(s || '').toLowerCase().replace(/[^a-z0-9\u4e00-\u9fa5]+/g, '-').replace(/^-+|-+$/g, '') || 'item';
}
function parseJson(v, fallback) {
  try { const x = JSON.parse(v); return x == null ? fallback : x; } catch { return fallback; }
}
function publicUser(u) {
  if (!u) return null;
  return { id: u.id, email: u.email, name: u.name, telegram_username: u.telegram_username, is_admin: !!u.is_admin };
}
function publicProduct(p) {
  if (!p) return null;
  return {
    ...p,
    locations: parseJson(p.locations, []),
    tags: parseJson(p.tags, []),
    featured: !!p.featured,
    traffic_unlimited: !!p.traffic_unlimited,
  };
}
function publicProvider(p, counts) {
  if (!p) return null;
  return {
    ...p,
    premium: !!p.premium,
    verified: !!p.verified,
    is_default: !!p.is_default,
    telegram: p.telegram || null,
    region: p.region || null, // 'domestic' | 'overseas' | null (unset, manual only)
    ...(counts || {}),
  };
}
function makeToken() {
  return crypto.randomBytes(32).toString('hex');
}
function getToken(req) {
  const h = req.headers.authorization || '';
  if (h.startsWith('Bearer ')) return h.slice(7);
  const cookie = req.headers.cookie || '';
  const m = cookie.match(/(?:^|;\s*)sim_token=([^;]+)/);
  return m ? decodeURIComponent(m[1]) : null;
}
function authUser(req) {
  const token = getToken(req);
  if (!token) return null;
  const s = db.prepare(`SELECT u.* FROM sessions s JOIN users u ON u.id = s.user_id
    WHERE s.token = ? AND s.expires_at > datetime('now')`).get(token);
  return s || null;
}
function requireAuth(req, res, next) {
  const u = authUser(req);
  if (!u) return res.status(401).json({ error: 'login_required' });
  req.user = u;
  next();
}
function requireAdmin(req, res, next) {
  const u = authUser(req);
  if (!u) return res.status(401).json({ error: 'login_required' });
  if (!u.is_admin) return res.status(403).json({ error: 'admin_required' });
  req.user = u;
  next();
}
function setSessionCookie(res, token) {
  res.cookie('sim_token', token, { httpOnly: true, sameSite: 'lax', maxAge: 14 * 24 * 3600 * 1000, path: '/' });
}
function createSession(userId) {
  const token = makeToken();
  db.prepare(`INSERT INTO sessions(user_id, token, expires_at)
    VALUES (?, ?, datetime('now', '+14 days'))`).run(userId, token);
  return token;
}
function issueAuth(res, user) {
  const token = createSession(user.id);
  setSessionCookie(res, token);
  return res.json({ user: publicUser(user), token });
}

// ---------- Turnstile / Google verification ----------
async function verifyTurnstile(token, ip) {
  const secret = envOrSetting('TURNSTILE_SECRET_KEY', 'turnstile_secret_key', '');
  if (!secret) return { configured: false, ok: false };
  if (!token) return { configured: true, ok: false };
  try {
    const params = new URLSearchParams({ secret, response: token });
    if (ip) params.set('remoteip', ip);
    const res = await fetch('https://challenges.cloudflare.com/turnstile/v0/siteverify', {
      method: 'POST', body: params, signal: AbortSignal.timeout(10000),
    });
    const data = await res.json().catch(() => ({}));
    return { configured: true, ok: !!data.success };
  } catch {
    return { configured: true, ok: false };
  }
}
async function verifyGoogleToken(credential) {
  const clientId = envOrSetting('GOOGLE_CLIENT_ID', 'google_client_id', '');
  if (!clientId) throw new Error('google_not_configured');
  const res = await fetch(`https://oauth2.googleapis.com/tokeninfo?id_token=${encodeURIComponent(credential)}`, {
    signal: AbortSignal.timeout(10000),
  });
  const data = await res.json().catch(() => ({}));
  if (!data || data.aud !== clientId) throw new Error('invalid_google_token');
  if (!data.email) throw new Error('invalid_google_token');
  if (data.exp && Number(data.exp) * 1000 < Date.now()) throw new Error('invalid_google_token');
  return data;
}

// ---------- public config ----------
app.get('/api/config', (req, res) => {
  res.json({
    googleClientId: envOrSetting('GOOGLE_CLIENT_ID', 'google_client_id', '') || null,
    turnstileSiteKey: envOrSetting('TURNSTILE_SITE_KEY', 'turnstile_site_key', '') || null,
    turnstileConfigured: !!envOrSetting('TURNSTILE_SECRET_KEY', 'turnstile_secret_key', ''),
    fx: fxRates(),
    stockIntervalSeconds: stockCheckIntervalSeconds(),
    publicUrl: PUBLIC_URL,
  });
});

app.get('/api/stats', (req, res) => {
  const inStock = db.prepare(`SELECT COUNT(*) c FROM products WHERE stock = 'in'`).get().c;
  const providers = db.prepare(`SELECT COUNT(*) c FROM providers`).get().c;
  const total = db.prepare(`SELECT COUNT(*) c FROM products`).get().c;
  res.json({ inStock, providers, totalProducts: total });
});

// Navigation tags (public) + footer contact info (public).
app.get('/api/nav-tags', (req, res) => {
  res.json({ items: getNavTags() });
});
app.get('/api/footer-contact', (req, res) => {
  res.json({
    email: getSetting('footer_email', '') || '',
    telegram: getSetting('footer_telegram', '') || '',
  });
});

// Homepage sections: 3 cards each. Showcase sections only list products
// from REAL (non-default) providers; seed/default providers never appear
// here (they still show in lists, categories and search).
app.get('/api/home', (req, res) => {
  const inStock = db.prepare(`SELECT COUNT(*) c FROM products WHERE stock = 'in'`).get().c;
  const providers = db.prepare(`SELECT COUNT(*) c FROM providers`).get().c;
  const total = db.prepare(`SELECT COUNT(*) c FROM products`).get().c;
  const sel = `SELECT p.*, pr.name AS provider_name, pr.slug AS provider_slug,
      pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
    FROM products p JOIN providers pr ON pr.id = p.provider_id
    WHERE pr.is_default = 0`;
  const hot = db.prepare(`${sel} ORDER BY p.hot_score DESC, p.views DESC LIMIT 3`).all();
  const featured = db.prepare(`${sel} AND p.featured = 1 ORDER BY p.hot_score DESC LIMIT 3`).all();
  const recent = db.prepare(`${sel} ORDER BY p.created_at DESC, p.id DESC LIMIT 3`).all();
  const me = authUser(req);
  let subIds = new Set();
  if (me) {
    subIds = new Set(db.prepare(`SELECT product_id FROM subscriptions WHERE user_id = ?`).all(me.id).map(r => r.product_id));
  }
  const map = (rows) => rows.map(r => ({ ...publicProduct(r), subscribed: subIds.has(r.id) }));
  res.json({ stats: { inStock, providers, totalProducts: total }, hot: map(hot), featured: map(featured), recent: map(recent) });
});

// ---------- product listing / filters / search ----------
// Chinese location names map to the English names stored in the catalog,
// so searching 香港 finds "Hong Kong" (and vice versa).
const LOC_ALIASES = {
  '香港': 'Hong Kong', '洛杉矶': 'Los Angeles', '纽约': 'New York', '圣何塞': 'San Jose',
  '西雅图': 'Seattle', '芝加哥': 'Chicago', '达拉斯': 'Dallas', '迈阿密': 'Miami',
  '坦帕': 'Tampa', '底特律': 'Detroit', '波特兰': 'Portland', '盐湖城': 'Salt Lake',
  '东京': 'Tokyo', '新加坡': 'Singapore', '悉尼': 'Sydney', '首尔': 'Seoul',
  '伦敦': 'London', '法兰克福': 'Frankfurt', '阿姆斯特丹': 'Amsterdam', '莫斯科': 'Moscow',
  '索菲亚': 'Sofia', '杜塞尔多夫': 'Dusseldorf', '伍斯特': 'Worcestershire', '大阪': 'Osaka',
  '台北': 'Taipei', '孟买': 'Mumbai', '巴黎': 'Paris', '多伦多': 'Toronto',
  '蒙特利尔': 'Montreal', '温哥华': 'Vancouver', '墨尔本': 'Melbourne', '奥克兰': 'Auckland',
  '约翰内斯堡': 'Johannesburg', '鲁贝': 'Roubaix', '法尔肯施泰因': 'Falkenstein',
  '赫尔辛基': 'Helsinki', '斯德哥尔摩': 'Stockholm', '苏黎世': 'Zurich', '维也纳': 'Vienna',
};
function expandSearchTerms(q) {
  const terms = [q];
  for (const [zh, en] of Object.entries(LOC_ALIASES)) {
    if (q.includes(zh) && !terms.includes(en)) terms.push(en);
    if (q.toLowerCase().includes(en.toLowerCase()) && !terms.includes(zh)) terms.push(zh);
  }
  return terms;
}

const SORTS = {
  price_asc: `COALESCE(p.price_month, p.price_year / 12.0) ASC, p.id ASC`,
  price_desc: `COALESCE(p.price_month, p.price_year / 12.0) DESC, p.id ASC`,
  hot: `p.hot_score DESC, p.views DESC, p.id ASC`,
  newest: `p.created_at DESC, p.id DESC`,
  region: `p.locations ASC, COALESCE(p.price_month, p.price_year / 12.0) ASC`,
};

// ---------- navigation tags (admin-manageable) ----------
// kind: 'home' | 'topic' | 'providers' | 'ranking' | 'subscriptions' | 'admin'.
// A topic matches a product when ANY non-empty criterion group matches
// (keywords are checked against name/tags/cpu_model/disk_type/virtualization)
// AND the price bounds hold. Labels of built-in tags are i18n keys; a custom
// tag stores a raw label string instead.
const DEFAULT_NAV_TAGS = [
  { id: 'home', labelKey: 'home', kind: 'home' },
  { id: 'budget', labelKey: 'navBudget', kind: 'topic', titleKey: 'navBudget', descKey: 'navBudgetDesc',
    match: { keywords: [], tags: [], virtualizations: [], cpuModels: [], diskTypes: [], minPrice: null, maxPrice: 2 } },
  { id: 'premium', labelKey: 'navPremium', kind: 'topic', titleKey: 'navPremium', descKey: 'navPremiumDesc',
    match: { keywords: ['Premium CN', 'High Value', 'CN2', '9929'], tags: [], virtualizations: [], cpuModels: [], diskTypes: [], minPrice: null, maxPrice: null } },
  { id: 'performance', labelKey: 'navPerformance', kind: 'topic', titleKey: 'navPerformance', descKey: 'navPerformanceDesc',
    match: { keywords: ['EPYC', 'Ryzen', 'NVMe'], tags: [], virtualizations: [], cpuModels: [], diskTypes: [], minPrice: null, maxPrice: null } },
  { id: 'dedicated', labelKey: 'navDedicated', kind: 'topic', titleKey: 'navDedicated', descKey: 'navDedicatedDesc',
    match: { keywords: ['Dedicated', '独服'], tags: [], virtualizations: [], cpuModels: [], diskTypes: [], minPrice: null, maxPrice: null } },
  { id: 'unlock', labelKey: 'navUnlock', kind: 'topic', titleKey: 'navUnlock', descKey: 'navUnlockDesc',
    match: { keywords: ['Netflix', 'Disney', '解锁', 'Unlock', '流媒体'], tags: [], virtualizations: [], cpuModels: [], diskTypes: [], minPrice: null, maxPrice: null } },
  { id: 'routes', labelKey: 'navRoutes', kind: 'topic', titleKey: 'navRoutes', descKey: 'navRoutesDesc',
    match: { keywords: ['CN2', 'BGP', '9929', 'CMIN2', 'Premium CN'], tags: [], virtualizations: [], cpuModels: [], diskTypes: [], minPrice: null, maxPrice: null } },
  { id: 'providers', labelKey: 'providers', kind: 'providers' },
  { id: 'ranking', labelKey: 'ranking', kind: 'ranking' },
  { id: 'alerts', labelKey: 'myAlerts', kind: 'subscriptions' },
  { id: 'admin', labelKey: 'admin', kind: 'admin' },
];
function getNavTags() {
  const stored = getSetting('nav_tags', null);
  if (Array.isArray(stored) && stored.length) return stored;
  return DEFAULT_NAV_TAGS;
}
function findNavTag(id) {
  return getNavTags().find(t => t.id === id) || null;
}
// Push SQL conditions for one topic tag into the product query builder.
function applyTopicFilter(topicId, where, params) {
  const tag = findNavTag(topicId);
  if (!tag || tag.kind !== 'topic' || !tag.match) { where.push('1 = 0'); return; }
  const m = tag.match;
  const ors = [];
  const like = (v) => `%${v}%`;
  const kwFields = `(p.name LIKE ? OR p.tags LIKE ? OR p.cpu_model LIKE ? OR p.disk_type LIKE ? OR p.virtualization LIKE ?)`;
  for (const kw of (m.keywords || [])) {
    ors.push(kwFields);
    const v = like(kw);
    params.push(v, v, v, v, v);
  }
  if ((m.tags || []).length) {
    ors.push(`(${m.tags.map(() => `EXISTS (SELECT 1 FROM json_each(p.tags) WHERE value = ?)`).join(' OR ')})`);
    params.push(...m.tags);
  }
  if ((m.virtualizations || []).length) {
    ors.push(`p.virtualization IN (${m.virtualizations.map(() => '?').join(',')})`);
    params.push(...m.virtualizations);
  }
  if ((m.cpuModels || []).length) {
    ors.push(`p.cpu_model IN (${m.cpuModels.map(() => '?').join(',')})`);
    params.push(...m.cpuModels);
  }
  if ((m.diskTypes || []).length) {
    ors.push(`p.disk_type IN (${m.diskTypes.map(() => '?').join(',')})`);
    params.push(...m.diskTypes);
  }
  if (ors.length) where.push(`(${ors.join(' OR ')})`);
  const monthly = `COALESCE(p.price_month, p.price_year / 12.0)`;
  if (m.minPrice != null && m.minPrice !== '') { where.push(`${monthly} >= ?`); params.push(Number(m.minPrice)); }
  if (m.maxPrice != null && m.maxPrice !== '') { where.push(`${monthly} <= ?`); params.push(Number(m.maxPrice)); }
}

function buildProductQuery(q) {
  const where = [];
  const params = [];
  const like = (v) => `%${v}%`;
  if (q.q) {
    const terms = expandSearchTerms(q.q);
    const group = `(p.name LIKE ? OR pr.name LIKE ? OR p.locations LIKE ? OR p.tags LIKE ? OR p.cpu_model LIKE ? OR p.virtualization LIKE ?)`;
    where.push(`(${terms.map(() => group).join(' OR ')})`);
    for (const term of terms) {
      const t = `%${term}%`;
      params.push(t, t, t, t, t, t);
    }
  }
  if (q.locations) {
    const locs = String(q.locations).split(',').map(s => s.trim()).filter(Boolean);
    if (locs.length) {
      where.push(`(${locs.map(() => `EXISTS (SELECT 1 FROM json_each(p.locations) WHERE value = ?)`).join(' OR ')})`);
      params.push(...locs);
    }
  }
  if (q.tags) {
    const tags = String(q.tags).split(',').map(s => s.trim()).filter(Boolean);
    if (tags.length) {
      where.push(`(${tags.map(() => `EXISTS (SELECT 1 FROM json_each(p.tags) WHERE value = ?)`).join(' OR ')})`);
      params.push(...tags);
    }
  }
  const monthly = `COALESCE(p.price_month, p.price_year / 12.0)`;
  if (q.minPrice != null && q.minPrice !== '') { where.push(`${monthly} >= ?`); params.push(Number(q.minPrice)); }
  if (q.maxPrice != null && q.maxPrice !== '') { where.push(`${monthly} <= ?`); params.push(Number(q.maxPrice)); }
  if (q.cpu) { where.push(`p.cpu >= ?`); params.push(Number(q.cpu)); }
  if (q.ram) { where.push(`p.ram_mb >= ?`); params.push(Number(q.ram)); }
  if (q.storage) { where.push(`p.storage_gb >= ?`); params.push(Number(q.storage)); }
  if (q.traffic) { where.push(`(p.traffic_unlimited = 1 OR p.traffic_gb >= ?)`); params.push(Number(q.traffic)); }
  if (q.ipv4) { where.push(`p.ipv4 >= ?`); params.push(Number(q.ipv4)); }
  if (q.ipv6 === '1' || q.ipv6 === 'true') { where.push(`p.ipv6 >= 1`); }
  if (q.virt) { where.push(`p.virtualization = ?`); params.push(q.virt); }
  if (q.cpuModel) { where.push(`p.cpu_model = ?`); params.push(q.cpuModel); }
  if (q.disk) { where.push(`p.disk_type = ?`); params.push(q.disk); }
  if (q.port) { where.push(`p.port_speed = ?`); params.push(q.port); }
  if (q.inStockOnly === '1' || q.inStockOnly === 'true') { where.push(`p.stock = 'in'`); }
  if (q.provider) { where.push(`pr.slug = ?`); params.push(q.provider); }
  if (q.featured === '1' || q.featured === 'true') { where.push(`p.featured = 1`); }
  if (q.topic) applyTopicFilter(q.topic, where, params);
  return { where: where.length ? `WHERE ${where.join(' AND ')}` : '', params };
}

app.get('/api/products', (req, res) => {
  const q = req.query;
  const { where, params } = buildProductQuery(q);
  const sort = SORTS[q.sort] || SORTS.price_asc;
  const page = Math.max(1, Number(q.page || 1));
  const limit = Math.min(100, Math.max(1, Number(q.limit || 24)));
  const offset = (page - 1) * limit;
  const total = db.prepare(`SELECT COUNT(*) c FROM products p JOIN providers pr ON pr.id = p.provider_id ${where}`).get(...params).c;
  const rows = db.prepare(`SELECT p.*, pr.name AS provider_name, pr.slug AS provider_slug,
      pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
    FROM products p JOIN providers pr ON pr.id = p.provider_id
    ${where} ORDER BY ${sort} LIMIT ? OFFSET ?`).all(...params, limit, offset);
  const me = authUser(req);
  let subIds = new Set();
  if (me) {
    subIds = new Set(db.prepare(`SELECT product_id FROM subscriptions WHERE user_id = ?`).all(me.id).map(r => r.product_id));
  }
  res.json({
    items: rows.map(r => ({ ...publicProduct(r), subscribed: subIds.has(r.id) })),
    total, page, pages: Math.max(1, Math.ceil(total / limit)), limit,
  });
});

app.get('/api/filters', (req, res) => {
  const q = (sql) => db.prepare(sql).all().map(r => r.v).filter(v => v != null && v !== '');
  const locations = q(`SELECT DISTINCT value AS v FROM products, json_each(products.locations) ORDER BY v`);
  const tags = q(`SELECT DISTINCT value AS v FROM products, json_each(products.tags) ORDER BY v`);
  const range = db.prepare(`SELECT MIN(COALESCE(price_month, price_year / 12.0)) mn,
    MAX(COALESCE(price_month, price_year / 12.0)) mx FROM products`).get();
  res.json({
    locations,
    tags,
    virtualizations: q(`SELECT DISTINCT virtualization AS v FROM products WHERE virtualization IS NOT NULL ORDER BY v`),
    cpuModels: q(`SELECT DISTINCT cpu_model AS v FROM products WHERE cpu_model IS NOT NULL ORDER BY v`),
    diskTypes: q(`SELECT DISTINCT disk_type AS v FROM products WHERE disk_type IS NOT NULL ORDER BY v`),
    portSpeeds: q(`SELECT DISTINCT port_speed AS v FROM products WHERE port_speed IS NOT NULL ORDER BY v`),
    ramOptions: q(`SELECT DISTINCT ram_mb AS v FROM products WHERE ram_mb IS NOT NULL ORDER BY v`),
    cpuOptions: q(`SELECT DISTINCT cpu AS v FROM products WHERE cpu IS NOT NULL ORDER BY v`),
    priceRange: { min: range.mn == null ? 0 : Math.floor(range.mn * 100) / 100, max: range.mx == null ? 0 : Math.ceil(range.mx * 100) / 100 },
  });
});

app.get('/api/search/suggest', (req, res) => {
  const q = String(req.query.q || '').trim();
  if (!q) return res.json({ suggestions: [] });
  const t = `%${q}%`;
  const out = [];
  for (const r of db.prepare(`SELECT id, name FROM products WHERE name LIKE ? ORDER BY hot_score DESC LIMIT 6`).all(t)) {
    out.push({ type: 'product', label: r.name, id: r.id });
  }
  for (const r of db.prepare(`SELECT slug, name FROM providers WHERE name LIKE ? LIMIT 3`).all(t)) {
    out.push({ type: 'provider', label: r.name, id: r.slug });
  }
  const locTerms = expandSearchTerms(q);
  const seenLoc = new Set();
  for (const term of locTerms) {
    for (const r of db.prepare(`SELECT DISTINCT value AS v FROM products, json_each(products.locations) WHERE value LIKE ? LIMIT 3`).all(`%${term}%`)) {
      if (!seenLoc.has(r.v)) { seenLoc.add(r.v); out.push({ type: 'location', label: r.v, id: r.v }); }
    }
  }
  for (const r of db.prepare(`SELECT DISTINCT value AS v FROM products, json_each(products.tags) WHERE value LIKE ? LIMIT 3`).all(t)) {
    out.push({ type: 'tag', label: r.v, id: r.v });
  }
  res.json({ suggestions: out });
});

app.get('/api/products/:id', (req, res) => {
  const id = Number(req.params.id);
  const row = db.prepare(`SELECT p.*, pr.name AS provider_name, pr.slug AS provider_slug,
      pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram,
      pr.website AS provider_website, pr.description AS provider_description
    FROM products p JOIN providers pr ON pr.id = p.provider_id WHERE p.id = ?`).get(id);
  if (!row) return res.status(404).json({ error: 'not_found' });
  db.prepare(`UPDATE products SET views = views + 1 WHERE id = ?`).run(id);
  const me = authUser(req);
  const subscribed = me
    ? !!db.prepare(`SELECT 1 FROM subscriptions WHERE user_id = ? AND product_id = ?`).get(me.id, id)
    : false;
  res.json({ ...publicProduct(row), views: row.views + 1, subscribed });
});

app.post('/api/products/:id/click', (req, res) => {
  const id = Number(req.params.id);
  const row = db.prepare(`SELECT id, buy_url, source_url FROM products WHERE id = ?`).get(id);
  if (!row) return res.status(404).json({ error: 'not_found' });
  db.prepare(`UPDATE products SET hot_score = hot_score + 1, views = views + 1 WHERE id = ?`).run(id);
  res.json({ url: row.buy_url || row.source_url || null });
});

// ---------- providers / ranking ----------
app.get('/api/providers', (req, res) => {
  // region filter: all | domestic | overseas (manual-only field; unset
  // providers only appear under "all").
  const region = req.query.region;
  const where = (region === 'domestic' || region === 'overseas') ? `WHERE pr.region = ?` : '';
  const args = where ? [region] : [];
  const rows = db.prepare(`SELECT pr.*,
      (SELECT COUNT(*) FROM products p WHERE p.provider_id = pr.id) AS product_count,
      (SELECT COUNT(*) FROM products p WHERE p.provider_id = pr.id AND p.stock = 'in') AS in_stock_count
    FROM providers pr ${where} ORDER BY pr.premium DESC, product_count DESC, pr.name ASC`).all(...args);
  res.json({ items: rows.map(r => publicProvider(r)) });
});

app.get('/api/providers/:slug', (req, res) => {
  const row = db.prepare(`SELECT * FROM providers WHERE slug = ?`).get(req.params.slug);
  if (!row) return res.status(404).json({ error: 'not_found' });
  const products = db.prepare(`SELECT p.*, pr.name AS provider_name, pr.slug AS provider_slug,
      pr.logo_url AS provider_logo, pr.premium AS provider_premium, pr.telegram AS provider_telegram
    FROM products p JOIN providers pr ON pr.id = p.provider_id
    WHERE p.provider_id = ? ORDER BY p.hot_score DESC`).all(row.id);
  const counts = {
    product_count: products.length,
    in_stock_count: products.filter(p => p.stock === 'in').length,
  };
  res.json({ ...publicProvider(row, counts), products: products.map(publicProduct) });
});

app.get('/api/ranking', (req, res) => {
  const limit = Math.min(50, Math.max(1, Number(req.query.limit || 20)));
  const rows = db.prepare(`SELECT p.*, pr.name AS provider_name, pr.slug AS provider_slug,
      pr.logo_url AS provider_logo, pr.telegram AS provider_telegram
    FROM products p JOIN providers pr ON pr.id = p.provider_id
    ORDER BY p.hot_score DESC, p.views DESC LIMIT ?`).all(limit);
  res.json({ items: rows.map(publicProduct) });
});

// ---------- auth ----------
const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

app.post('/api/auth/register', async (req, res) => {
  const { email, password, name, turnstileToken } = req.body || {};
  if (!email || !EMAIL_RE.test(String(email))) return res.status(400).json({ error: 'invalid_email' });
  if (!password || String(password).length < 8) return res.status(400).json({ error: 'password_too_short' });
  const vt = await verifyTurnstile(turnstileToken, req.ip);
  if (!vt.configured) {
    return res.status(403).json({ error: 'turnstile_not_configured' });
  }
  if (!vt.ok) return res.status(403).json({ error: 'turnstile_failed' });
  const exists = db.prepare(`SELECT id FROM users WHERE email = ?`).get(String(email).toLowerCase());
  if (exists) return res.status(400).json({ error: 'email_taken' });
  const isFirst = db.prepare(`SELECT COUNT(*) c FROM users`).get().c === 0;
  const hash = bcrypt.hashSync(String(password), 10);
  const r = db.prepare(`INSERT INTO users(email, password_hash, name, is_admin)
    VALUES (?, ?, ?, ?)`).run(String(email).toLowerCase(), hash, name || String(email).split('@')[0], isFirst ? 1 : 0);
  const user = db.prepare(`SELECT * FROM users WHERE id = ?`).get(Number(r.lastInsertRowid));
  return issueAuth(res, user);
});

app.post('/api/auth/login', async (req, res) => {
  const { email, password, turnstileToken } = req.body || {};
  const vt = await verifyTurnstile(turnstileToken, req.ip);
  if (vt.configured && !vt.ok) return res.status(403).json({ error: 'turnstile_failed' });
  const user = db.prepare(`SELECT * FROM users WHERE email = ?`).get(String(email || '').toLowerCase());
  if (!user || !user.password_hash || !bcrypt.compareSync(String(password || ''), user.password_hash)) {
    return res.status(401).json({ error: 'invalid_credentials' });
  }
  return issueAuth(res, user);
});

app.post('/api/auth/google', async (req, res) => {
  const { credential } = req.body || {};
  if (!credential) return res.status(400).json({ error: 'missing_credential' });
  let data;
  try {
    data = await verifyGoogleToken(credential);
  } catch (e) {
    return res.status(400).json({ error: String(e.message || 'invalid_google_token') });
  }
  const email = String(data.email).toLowerCase();
  let user = db.prepare(`SELECT * FROM users WHERE google_id = ?`).get(data.sub)
    || db.prepare(`SELECT * FROM users WHERE email = ?`).get(email);
  if (user) {
    if (!user.google_id) db.prepare(`UPDATE users SET google_id = ? WHERE id = ?`).run(data.sub, user.id);
    if (user.password_hash === null && !user.name && data.name) {
      db.prepare(`UPDATE users SET name = ? WHERE id = ?`).run(data.name, user.id);
    }
  } else {
    const isFirst = db.prepare(`SELECT COUNT(*) c FROM users`).get().c === 0;
    const r = db.prepare(`INSERT INTO users(email, password_hash, name, google_id, is_admin)
      VALUES (?, NULL, ?, ?, ?)`).run(email, data.name || email.split('@')[0], data.sub, isFirst ? 1 : 0);
    user = db.prepare(`SELECT * FROM users WHERE id = ?`).get(Number(r.lastInsertRowid));
  }
  return issueAuth(res, user);
});

app.post('/api/auth/logout', requireAuth, (req, res) => {
  const token = getToken(req);
  if (token) db.prepare(`DELETE FROM sessions WHERE token = ?`).run(token);
  res.clearCookie('sim_token', { path: '/' });
  res.json({ ok: true });
});

app.get('/api/auth/me', requireAuth, (req, res) => {
  res.json({ user: publicUser(req.user) });
});

// ---------- account / subscriptions ----------
app.put('/api/account', requireAuth, (req, res) => {
  const { name, telegram_username } = req.body || {};
  const tg = telegram_username == null ? req.user.telegram_username
    : String(telegram_username).trim().replace(/^@/, '') || null;
  db.prepare(`UPDATE users SET name = ?, telegram_username = ? WHERE id = ?`)
    .run(name != null ? String(name).slice(0, 80) : req.user.name, tg, req.user.id);
  const user = db.prepare(`SELECT * FROM users WHERE id = ?`).get(req.user.id);
  res.json({ user: publicUser(user) });
});

app.get('/api/subscriptions', requireAuth, (req, res) => {
  const rows = db.prepare(`SELECT p.*, pr.name AS provider_name, pr.slug AS provider_slug,
      pr.logo_url AS provider_logo, pr.telegram AS provider_telegram, s.created_at AS subscribed_at
    FROM subscriptions s
    JOIN products p ON p.id = s.product_id
    JOIN providers pr ON pr.id = p.provider_id
    WHERE s.user_id = ? ORDER BY s.created_at DESC`).all(req.user.id);
  res.json({ items: rows.map(publicProduct) });
});

app.post('/api/subscriptions', requireAuth, (req, res) => {
  const productId = Number((req.body || {}).product_id);
  const product = db.prepare(`SELECT id FROM products WHERE id = ?`).get(productId);
  if (!product) return res.status(404).json({ error: 'not_found' });
  if (!req.user.telegram_username && !req.user.email) {
    return res.status(400).json({ error: 'needs_contact' });
  }
  db.prepare(`INSERT OR IGNORE INTO subscriptions(user_id, product_id) VALUES (?, ?)`).run(req.user.id, productId);
  res.json({ ok: true });
});

app.delete('/api/subscriptions/:productId', requireAuth, (req, res) => {
  db.prepare(`DELETE FROM subscriptions WHERE user_id = ? AND product_id = ?`).run(req.user.id, Number(req.params.productId));
  res.json({ ok: true });
});

app.get('/api/notifications', requireAuth, (req, res) => {
  const rows = db.prepare(`SELECT n.*, p.name AS product_name
    FROM notifications n JOIN products p ON p.id = n.product_id
    WHERE n.user_id = ? ORDER BY n.created_at DESC LIMIT 50`).all(req.user.id);
  res.json({ items: rows });
});

// ---------- admin ----------
const SECRET_KEYS = ['tg_bot_token', 'smtp_pass', 'google_client_secret', 'turnstile_secret_key'];

app.get('/api/admin/settings', requireAdmin, (req, res) => {
  const rows = db.prepare(`SELECT key, value FROM settings`).all();
  const out = {};
  for (const r of rows) {
    out[r.key] = SECRET_KEYS.includes(r.key) && r.value ? '********' : parseJson(r.value, r.value);
  }
  out.stock_check_interval_seconds = stockCheckIntervalSeconds();
  res.json({ settings: out });
});

app.put('/api/admin/settings', requireAdmin, (req, res) => {
  const body = req.body || {};
  for (const [k, v] of Object.entries(body)) {
    if (SECRET_KEYS.includes(k) && v === '********') continue; // keep existing secret
    if (k === 'stock_check_interval_seconds') {
      const s = Math.max(60, Math.round(Number(v) || 300));
      setSetting(k, s);
      continue;
    }
    setSetting(k, v == null ? '' : v);
  }
  res.json({ ok: true, stock_check_interval_seconds: stockCheckIntervalSeconds() });
});

app.get('/api/admin/nav-tags', requireAdmin, (req, res) => {
  const stored = getSetting('nav_tags', null);
  res.json({ items: getNavTags(), customized: Array.isArray(stored) && stored.length > 0 });
});
app.put('/api/admin/nav-tags', requireAdmin, (req, res) => {
  const items = (req.body || {}).items;
  if (!Array.isArray(items) || !items.length) return res.status(400).json({ error: 'invalid_nav_tags' });
  const clean = items.map(t => {
    const kind = ['home', 'topic', 'providers', 'ranking', 'subscriptions', 'admin'].includes(t.kind) ? t.kind : 'topic';
    const tag = { id: String(t.id || slugify(t.label || 'tag')).slice(0, 40), kind };
    if (t.labelKey) tag.labelKey = String(t.labelKey);
    if (t.label) tag.label = String(t.label).slice(0, 40);
    if (kind === 'topic') {
      if (t.titleKey) tag.titleKey = String(t.titleKey);
      if (t.title) tag.title = String(t.title).slice(0, 60);
      if (t.descKey) tag.descKey = String(t.descKey);
      if (t.desc) tag.desc = String(t.desc).slice(0, 200);
      const m = t.match || {};
      tag.match = {
        keywords: Array.isArray(m.keywords) ? m.keywords.map(String).slice(0, 20) : [],
        tags: Array.isArray(m.tags) ? m.tags.map(String).slice(0, 20) : [],
        virtualizations: Array.isArray(m.virtualizations) ? m.virtualizations.map(String).slice(0, 10) : [],
        cpuModels: Array.isArray(m.cpuModels) ? m.cpuModels.map(String).slice(0, 10) : [],
        diskTypes: Array.isArray(m.diskTypes) ? m.diskTypes.map(String).slice(0, 10) : [],
        minPrice: m.minPrice != null && m.minPrice !== '' ? Number(m.minPrice) : null,
        maxPrice: m.maxPrice != null && m.maxPrice !== '' ? Number(m.maxPrice) : null,
      };
    }
    return tag;
  });
  // Keep ids unique and keep at least one home tag.
  const seen = new Set();
  for (const t of clean) {
    if (seen.has(t.id)) t.id = t.id + '-' + Math.floor(Math.random() * 1000);
    seen.add(t.id);
  }
  if (!clean.some(t => t.kind === 'home')) clean.unshift({ id: 'home', labelKey: 'home', kind: 'home' });
  setSetting('nav_tags', clean);
  res.json({ ok: true, items: clean });
});

app.get('/api/admin/providers', requireAdmin, (req, res) => {
  res.json({ items: db.prepare(`SELECT * FROM providers ORDER BY name`).all() });
});
app.post('/api/admin/providers', requireAdmin, (req, res) => {
  const b = req.body || {};
  if (!b.name) return res.status(400).json({ error: 'name_required' });
  const slug = b.slug ? slugify(b.slug) : slugify(b.name);
  const region = (b.region === 'domestic' || b.region === 'overseas') ? b.region : null;
  const r = db.prepare(`INSERT INTO providers(name, slug, website, logo_url, description, company, founded, rating, premium, verified, telegram, region, is_default)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`).run(
    b.name, slug, b.website || null, b.logo_url || null, b.description || '',
    b.company || null, b.founded || null, Number(b.rating || 0), b.premium ? 1 : 0, b.verified === false ? 0 : 1,
    b.telegram ? String(b.telegram).trim() : null, region, b.is_default ? 1 : 0);
  res.json({ id: Number(r.lastInsertRowid) });
});
app.put('/api/admin/providers/:id', requireAdmin, (req, res) => {
  const b = req.body || {};
  const cur = db.prepare(`SELECT * FROM providers WHERE id = ?`).get(Number(req.params.id));
  if (!cur) return res.status(404).json({ error: 'not_found' });
  const region = b.region === undefined ? cur.region
    : (b.region === 'domestic' || b.region === 'overseas' ? b.region : null);
  db.prepare(`UPDATE providers SET name=?, slug=?, website=?, logo_url=?, description=?,
    company=?, founded=?, rating=?, premium=?, verified=?, telegram=?, region=?, is_default=? WHERE id=?`).run(
    b.name ?? cur.name, b.slug ? slugify(b.slug) : cur.slug, b.website ?? cur.website,
    b.logo_url ?? cur.logo_url, b.description ?? cur.description, b.company ?? cur.company,
    b.founded ?? cur.founded, b.rating != null ? Number(b.rating) : cur.rating,
    b.premium != null ? (b.premium ? 1 : 0) : cur.premium,
    b.verified != null ? (b.verified ? 1 : 0) : cur.verified,
    b.telegram !== undefined ? (b.telegram ? String(b.telegram).trim() : null) : cur.telegram,
    region,
    b.is_default != null ? (b.is_default ? 1 : 0) : cur.is_default,
    cur.id);
  res.json({ ok: true });
});
app.delete('/api/admin/providers/:id', requireAdmin, (req, res) => {
  db.prepare(`DELETE FROM providers WHERE id = ?`).run(Number(req.params.id));
  res.json({ ok: true });
});

const PRODUCT_FIELDS = ['provider_id', 'name', 'slug', 'cpu', 'ram_mb', 'storage_gb', 'traffic_gb',
  'traffic_unlimited', 'ipv4', 'ipv6', 'locations', 'price_month', 'price_year', 'currency',
  'original_price', 'original_currency', 'original_period', 'stock', 'virtualization',
  'cpu_model', 'disk_type', 'port_speed', 'test_ip', 'buy_url', 'source_url', 'tags', 'featured', 'hot_score'];

function normalizeProductInput(b, cur) {
  const out = {};
  for (const f of PRODUCT_FIELDS) {
    let v = b[f] !== undefined ? b[f] : (cur ? cur[f] : undefined);
    if (f === 'locations' || f === 'tags') {
      if (typeof v === 'string') {
        try { v = JSON.parse(v); } catch { v = v.split(',').map(s => s.trim()).filter(Boolean); }
      }
      v = JSON.stringify(Array.isArray(v) ? v : []);
    }
    if (f === 'traffic_unlimited' || f === 'featured') v = v ? 1 : 0;
    if (['cpu', 'ram_mb', 'ipv4', 'ipv6'].includes(f)) v = v == null || v === '' ? null : parseInt(v, 10);
    if (['storage_gb', 'traffic_gb', 'price_month', 'price_year', 'original_price', 'hot_score'].includes(f)) {
      v = v == null || v === '' ? null : Number(v);
    }
    if (f === 'slug' && v) v = slugify(v);
    out[f] = v ?? null;
  }
  if (!out.slug && out.name) out.slug = slugify(out.name);
  return out;
}

app.get('/api/admin/products', requireAdmin, (req, res) => {
  const rows = db.prepare(`SELECT p.*, pr.name AS provider_name FROM products p
    JOIN providers pr ON pr.id = p.provider_id ORDER BY p.id DESC LIMIT 500`).all();
  res.json({ items: rows.map(publicProduct) });
});
app.post('/api/admin/products', requireAdmin, (req, res) => {
  const b = normalizeProductInput(req.body || {}, null);
  if (!b.provider_id || !b.name) return res.status(400).json({ error: 'provider_and_name_required' });
  const cols = PRODUCT_FIELDS.join(', ');
  const marks = PRODUCT_FIELDS.map(() => '?').join(', ');
  const r = db.prepare(`INSERT INTO products(${cols}) VALUES (${marks})`)
    .run(...PRODUCT_FIELDS.map(f => b[f]));
  res.json({ id: Number(r.lastInsertRowid) });
});
app.put('/api/admin/products/:id', requireAdmin, (req, res) => {
  const cur = db.prepare(`SELECT * FROM products WHERE id = ?`).get(Number(req.params.id));
  if (!cur) return res.status(404).json({ error: 'not_found' });
  const b = normalizeProductInput(req.body || {}, cur);
  const sets = PRODUCT_FIELDS.map(f => `${f} = ?`).join(', ');
  db.prepare(`UPDATE products SET ${sets}, updated_at = datetime('now') WHERE id = ?`)
    .run(...PRODUCT_FIELDS.map(f => b[f]), cur.id);
  res.json({ ok: true });
});
app.delete('/api/admin/products/:id', requireAdmin, (req, res) => {
  db.prepare(`DELETE FROM products WHERE id = ?`).run(Number(req.params.id));
  res.json({ ok: true });
});

// Scrape: preview only (admin reviews before saving).
app.post('/api/admin/scrape', requireAdmin, async (req, res) => {
  const url = String((req.body || {}).url || '').trim();
  if (!/^https?:\/\//i.test(url)) return res.status(400).json({ error: 'invalid_url' });
  try {
    const result = await scrapeProvider(url);
    db.prepare(`INSERT INTO scrape_jobs(url, status, products_found, result_json)
      VALUES (?, 'done', ?, ?)`).run(url, result.products.length, JSON.stringify(result).slice(0, 20000));
    res.json(result);
  } catch (e) {
    db.prepare(`INSERT INTO scrape_jobs(url, status, products_found, result_json)
      VALUES (?, 'failed', 0, ?)`).run(url, JSON.stringify({ error: String(e.message || e) }));
    res.status(502).json({ error: 'scrape_failed', message: String(e.message || e) });
  }
});

// Scrape: apply a reviewed preview into the catalog.
app.post('/api/admin/scrape/apply', requireAdmin, (req, res) => {
  const { provider, products } = req.body || {};
  if (!provider || !provider.name) return res.status(400).json({ error: 'provider_required' });
  const slug = provider.slug ? slugify(provider.slug) : slugify(provider.name);
  let prow = db.prepare(`SELECT * FROM providers WHERE slug = ?`).get(slug)
    || (provider.website ? db.prepare(`SELECT * FROM providers WHERE website = ?`).get(provider.website) : null);
  let providerId;
  if (prow) {
    db.prepare(`UPDATE providers SET name=?, website=?, logo_url=?, description=? WHERE id=?`).run(
      provider.name, provider.website || prow.website, provider.logo_url || prow.logo_url,
      provider.description || prow.description, prow.id);
    providerId = prow.id;
  } else {
    const r = db.prepare(`INSERT INTO providers(name, slug, website, logo_url, description, verified, is_default)
      VALUES (?, ?, ?, ?, ?, 1, 0)`).run(provider.name, slug, provider.website || null,
      provider.logo_url || null, provider.description || '');
    providerId = Number(r.lastInsertRowid);
  }
  let inserted = 0, skipped = 0;
  const ins = db.prepare(`INSERT INTO products(provider_id, name, slug, cpu, ram_mb, storage_gb,
    traffic_gb, traffic_unlimited, ipv4, ipv6, locations, price_month, price_year, currency,
    stock, virtualization, cpu_model, disk_type, port_speed, buy_url, source_url, tags)
    VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`);
  for (const p of (products || [])) {
    const dup = db.prepare(`SELECT id FROM products WHERE provider_id = ? AND name = ?
      AND (price_month IS ? OR price_year IS ?)`).get(providerId, p.name, p.price_month ?? null, p.price_year ?? null);
    if (dup) { skipped++; continue; }
    ins.run(providerId, p.name, slugify(p.name) + '-' + Date.now() + '-' + inserted,
      p.cpu ?? null, p.ram_mb ?? null, p.storage_gb ?? null, p.traffic_gb ?? null,
      p.traffic_unlimited ? 1 : 0, p.ipv4 ?? 1, p.ipv6 ?? 0, JSON.stringify(p.locations || []),
      p.price_month ?? null, p.price_year ?? null, p.currency || 'USD', p.stock || 'in',
      p.virtualization || null, p.cpu_model || null, p.disk_type || null, p.port_speed || null,
      p.buy_url || null, p.source_url || null, JSON.stringify(p.tags || []));
    inserted++;
  }
  res.json({ ok: true, provider_id: providerId, inserted, skipped });
});

app.get('/api/admin/scrape-jobs', requireAdmin, (req, res) => {
  res.json({ items: db.prepare(`SELECT * FROM scrape_jobs ORDER BY id DESC LIMIT 50`).all() });
});

// ---------- stock monitor ----------
let probeCursor = 0;
async function stockCycle() {
  try {
    const all = db.prepare(`SELECT * FROM products WHERE source_url IS NOT NULL OR buy_url IS NOT NULL ORDER BY id`).all();
    if (all.length) {
      const batch = [];
      for (let i = 0; i < Math.min(15, all.length); i++) batch.push(all[(probeCursor + i) % all.length]);
      probeCursor = (probeCursor + batch.length) % all.length;
      for (const p of batch) {
        const prev = p.stock;
        const next = await probeStock(p);
        if (!next || next === prev) continue;
        db.prepare(`UPDATE products SET stock = ?, updated_at = datetime('now') WHERE id = ?`).run(next, p.id);
        if (prev === 'out' && next === 'in') {
          const subs = db.prepare(`SELECT u.* FROM subscriptions s JOIN users u ON u.id = s.user_id WHERE s.product_id = ?`).all(p.id);
          const prow = db.prepare(`SELECT name FROM providers WHERE id = ?`).get(p.provider_id);
          const full = { ...p, stock: next, provider_name: prow ? prow.name : '' };
          for (const u of subs) {
            try { await notifySubscriber(u, full); } catch (e) { console.error('notify error', e); }
          }
        }
      }
    }
  } catch (e) {
    console.error('stock cycle error', e);
  }
  setTimeout(stockCycle, stockCheckIntervalSeconds() * 1000);
}

app.post('/api/admin/stock-check', requireAdmin, async (req, res) => {
  // One immediate pass over the next batch (same logic as the loop).
  const all = db.prepare(`SELECT * FROM products WHERE source_url IS NOT NULL OR buy_url IS NOT NULL ORDER BY id`).all();
  let checked = 0, changed = 0, notified = 0;
  for (const p of all.slice(0, 15)) {
    checked++;
    const prev = p.stock;
    const next = await probeStock(p);
    if (!next || next === prev) continue;
    changed++;
    db.prepare(`UPDATE products SET stock = ?, updated_at = datetime('now') WHERE id = ?`).run(next, p.id);
    if (prev === 'out' && next === 'in') {
      const subs = db.prepare(`SELECT u.* FROM subscriptions s JOIN users u ON u.id = s.user_id WHERE s.product_id = ?`).all(p.id);
      const prow = db.prepare(`SELECT name FROM providers WHERE id = ?`).get(p.provider_id);
      for (const u of subs) {
        const outs = await notifySubscriber(u, { ...p, stock: next, provider_name: prow ? prow.name : '' });
        if (outs.some(o => o.status === 'sent')) notified++;
      }
    }
  }
  res.json({ ok: true, checked, changed, notified });
});

// ---------- startup ----------
function bootstrapAdmin() {
  const adminCount = db.prepare(`SELECT COUNT(*) c FROM users WHERE is_admin = 1`).get().c;
  if (adminCount > 0) return;
  const email = (process.env.ADMIN_EMAIL || '').toLowerCase();
  const pass = process.env.ADMIN_PASSWORD || '';
  if (!email || !pass) return;
  if (db.prepare(`SELECT id FROM users WHERE email = ?`).get(email)) return;
  db.prepare(`INSERT INTO users(email, password_hash, name, is_admin) VALUES (?, ?, 'Admin', 1)`)
    .run(email, bcrypt.hashSync(pass, 10));
  console.log(`[bootstrap] admin account created: ${email}`);
}

const seeded = seed();
console.log(`[seed] ${seeded.skipped ? 'catalog already present' : `seeded ${seeded.providers} providers, ${seeded.products} products`}`);
bootstrapAdmin();
setTimeout(stockCycle, stockCheckIntervalSeconds() * 1000);
console.log(`[stock] recheck every ${stockCheckIntervalSeconds()}s (min 60s)`);

// SPA fallback (hash routing handles the rest).
app.get(/^\/(?!api\/).*/, (req, res) => {
  res.sendFile(path.join(__dirname, 'public', 'index.html'));
});

app.listen(PORT, HOST, () => {
  console.log(`[server] Server Directory listening on http://${HOST}:${PORT}`);
});
