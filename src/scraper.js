// Provider/product scraper.
// Fetches a provider website and heuristically extracts the provider name,
// logo, description and VPS product plans (price + specs). Provider sites
// all have different layouts, so this is best-effort: results are always
// shown to the admin for review/edit before they are saved.
const cheerio = require('cheerio');

const UA = 'Mozilla/5.0 (compatible; ServerInventoryMonitoringBot/1.0)';

const KNOWN_CITIES = ['Los Angeles', 'New York', 'San Jose', 'Seattle', 'Chicago', 'Dallas',
  'Miami', 'Portland', 'Salt Lake', 'Tampa', 'Detroit', 'Ashburn', 'Atlanta', 'Buffalo',
  'Hong Kong', 'Tokyo', 'Singapore', 'Sydney', 'Seoul', 'Osaka', 'Taipei', 'Mumbai',
  'London', 'Frankfurt', 'Amsterdam', 'Paris', 'Dusseldorf', 'Sofia', 'Moscow',
  'Toronto', 'Montreal', 'Vancouver', 'Melbourne', 'Auckland', 'Johannesburg',
  'Worcestershire', 'Roubaix', 'Falkenstein', 'Helsinki', 'Stockholm', 'Zurich', 'Vienna'];

const OUT_WORDS = /out of stock|sold out|缺货|已售罄|no longer available|unavailable/i;

function absUrl(base, href) {
  try { return new URL(href, base).toString(); } catch { return null; }
}

function num(m) { return m ? parseFloat(m[1].replace(/,/g, '')) : null; }

function parseBlock($, el, base) {
  const text = $(el).text().replace(/\s+/g, ' ').trim();
  if (!text || text.length < 20 || text.length > 4000) return null;
  // Must contain a price and at least one spec signal.
  const priceM = text.match(/\$ ?([\d,]+(?:\.\d{1,2})?)\s*\/\s*(mo|month)/i)
    || text.match(/([\d,]+(?:\.\d{1,2})?)\s*(USD|EUR|CNY|GBP)\s*\/\s*(mo|month)/i)
    || text.match(/\$ ?([\d,]+(?:\.\d{1,2})?)\s*\/\s*(yr|year)/i);
  if (!priceM) return null;
  const cpuM = text.match(/(\d+)\s*(?:vCPU|vCores?|CPU|Cores?)\b/i);
  const ramM = text.match(/(\d+(?:\.\d+)?)\s*(GB|MB)\s*(?:RAM|Memory|DDR\d?)/i);
  if (!cpuM && !ramM) return null;

  const nameEl = $(el).find('h1,h2,h3,h4,.plan-name,.plan-title,.package-name,.title,.name').first();
  let name = nameEl.length ? nameEl.text().trim() : '';
  if ((!name || name.length > 80) && el.tagName && el.tagName.toLowerCase() === 'tr') {
    // Table plan row: first cell is usually "512 MB RAM" — use it as the name.
    const firstCell = $(el).find('td').first().text().replace(/\s+/g, ' ').trim();
    if (firstCell && firstCell.length <= 40) name = `${firstCell} VPS`;
  }
  if (!name || name.length > 80) {
    name = text.split(/[$€¥]/)[0].trim().slice(0, 60) || 'Unnamed plan';
  }
  const storageM = text.match(/(\d+(?:\.\d+)?)\s*(TB|GB)\s*(?:RAID-?\d*\s*)?(?:SSD|NVMe|HDD|Disk|Storage)/i);
  const trafficM = text.match(/(\d+(?:\.\d+)?)\s*(TB|GB)\s*(?:Traffic|Bandwidth|Transfer)/i)
    || text.match(/(\d+(?:\.\d+)?)\s*(TB|GB)\s*@/i); // "500 GB @ 1Gbps" style bandwidth cell
  const unlimited = /unlimited\s*(traffic|bandwidth|transfer)/i.test(text);
  const ipv4M = text.match(/(\d+)\s*IPv4/i) || text.match(/(\d+)\s*Free IP/i);
  const ipv6M = text.match(/(\d+)\s*IPv6/i);
  const virtM = text.match(/\b(KVM|OpenVZ|LXC|Xen|Hyper-V|VMware)\b/i);
  const cpuModelM = text.match(/\b(AMD EPYC|AMD Ryzen(?: \d+)?|Intel Xeon(?: [A-Z0-9-]+)?|Intel(?: Core)? i\d)\b/i);
  const diskM = text.match(/\b(NVMe SSD|NVMe|SSD|HDD)\b/i);
  const portM = text.match(/(\d+(?:\.\d+)?)\s*(Gbps|Mbps)\b/i);
  const locations = KNOWN_CITIES.filter(c => new RegExp('\\b' + c.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '\\b', 'i').test(text));

  const toGB = (v, unit) => (v == null ? null : unit.toUpperCase() === 'TB' ? v * 1024 : v);
  const ramMB = ramM ? (ramM[2].toUpperCase() === 'GB' ? parseFloat(ramM[1]) * 1024 : parseFloat(ramM[1])) : null;

  let priceMonth = null, priceYear = null, currency = 'USD';
  const curM = text.match(/(USD|EUR|CNY|GBP)/i);
  if (curM) currency = curM[1].toUpperCase();
  if (/\/\s*(mo|month)/i.test(priceM[0])) {
    priceMonth = num(priceM);
    const y = text.match(/\$ ?([\d,]+(?:\.\d{1,2})?)\s*\/\s*(yr|year)/i);
    if (y) priceYear = num(y);
  } else {
    priceYear = num(priceM);
  }
  const link = $(el).find('a[href]').last().attr('href');
  return {
    name,
    cpu: cpuM ? parseInt(cpuM[1], 10) : null,
    ram_mb: ramMB,
    storage_gb: storageM ? toGB(parseFloat(storageM[1]), storageM[2]) : null,
    traffic_gb: unlimited ? null : (trafficM ? toGB(parseFloat(trafficM[1]), trafficM[2]) : null),
    traffic_unlimited: unlimited ? 1 : 0,
    ipv4: ipv4M ? parseInt(ipv4M[1], 10) : 1,
    ipv6: ipv6M ? parseInt(ipv6M[1], 10) : 0,
    locations,
    price_month: priceMonth,
    price_year: priceYear,
    currency,
    stock: OUT_WORDS.test(text) ? 'out' : 'in',
    virtualization: virtM ? virtM[1] : null,
    cpu_model: cpuModelM ? cpuModelM[1] : null,
    disk_type: diskM ? diskM[1] : null,
    port_speed: portM ? `${portM[1]}${portM[2]}` : null,
    buy_url: link ? absUrl(base, link) : null,
    tags: [],
  };
}

async function scrapeProvider(url) {
  const res = await fetch(url, {
    headers: { 'User-Agent': UA, Accept: 'text/html,application/xhtml+xml' },
    signal: AbortSignal.timeout(20000),
  });
  if (!res.ok) throw new Error(`HTTP ${res.status} fetching ${url}`);
  const html = await res.text();
  const $ = cheerio.load(html);
  const base = res.url || url;

  const title = ($('meta[property="og:site_name"]').attr('content')
    || $('title').text() || '').trim();
  const name = title.split(/[-|–—]/)[0].trim() || new URL(base).hostname.replace(/^www\./, '');
  let logo = $('meta[property="og:image"]').attr('content')
    || $('meta[name="twitter:image"]').attr('content')
    || $('link[rel="icon"], link[rel="shortcut icon"]').attr('href')
    || $('img[src*="logo" i]').first().attr('src')
    || null;
  if (logo) logo = absUrl(base, logo);
  const description = ($('meta[name="description"]').attr('content')
    || $('meta[property="og:description"]').attr('content') || '').trim();

  // Candidate product blocks, most specific first.
  const seen = new Set();
  const products = [];
  const selectors = [
    '.pricing-table .plan, .pricing .plan, .pricing-card, .plan-card',
    '[class*="pricing"] [class*="plan"], [class*="package"], [class*="product-card"]',
    'table.pricing tr, table.plans tr, table.plan-list tr, table[class*="plan"] tr, .server-list tr',
    '.plan, .package, .pricing-item',
  ];
  for (const sel of selectors) {
    $(sel).each((_, el) => {
      try {
        const p = parseBlock($, el, base);
        if (!p) return;
        const key = `${p.name}|${p.price_month}|${p.price_year}`;
        if (seen.has(key)) return;
        seen.add(key);
        p.source_url = base;
        products.push(p);
      } catch { /* ignore one bad block */ }
    });
    if (products.length >= 3) break;
  }
  // Page-level fallback: virtualization is often stated once in a subheading
  // ("...with KVM virtualization") rather than in each plan row.
  if (products.length) {
    const pageVirt = ($('body').text().match(/\b(KVM|OpenVZ|LXC|Xen|Hyper-V|VMware)\b/i) || [])[1] || null;
    if (pageVirt) for (const p of products) if (!p.virtualization) p.virtualization = pageVirt;
  }
  return {
    provider: { name, website: base, logo_url: logo, description },
    products,
    fetched_at: new Date().toISOString(),
    note: products.length === 0
      ? 'No product plans were recognized on this page. The layout may not use pricing tables/cards; add products manually in Admin.'
      : `${products.length} plan(s) recognized. Review and edit before saving.`,
  };
}

// Light stock probe: fetch a product source page and look for out-of-stock markers.
async function probeStock(product) {
  const url = product.source_url || product.buy_url;
  if (!url) return null; // cannot probe without a URL
  try {
    const res = await fetch(url, {
      headers: { 'User-Agent': UA, Accept: 'text/html,application/xhtml+xml' },
      signal: AbortSignal.timeout(15000),
    });
    if (!res.ok) return null;
    const text = await res.text();
    if (OUT_WORDS.test(text)) return 'out';
    return 'in';
  } catch {
    return null;
  }
}

module.exports = { scrapeProvider, probeStock };
