# Server Directory

VPS deals & promo directory with provider scraping, real-time stock monitoring
and restock alerts — a self-hosted directory inspired by
[nodecompass.com](https://nodecompass.com/).

- **Homepage**: live stats (products in stock / providers), three sections of
  3 cards each — hot products (by clicks/views, ranked), featured, recent.
  Section titles link to the matching list. **Home sections list only real
  (non-default) providers** — all seed providers are marked default, so the
  sections stay empty until an admin scrapes a real provider or clears the
  default flag; the full list, categories and search still show default
  providers.
- **Navigation tags are admin-manageable** (Admin → Navigation Tags): rename,
  reorder (up/down), delete, edit a topic tag's title/description and match
  rules (keywords or tags matching product tags, name, CPU model, disk type,
  virtualization, plus price bounds), add new tags. Saved tags apply to the
  front navigation immediately; the default set is 首页、实惠、高端、性能、独服、
  解锁、线路、商家、热度排行、我的提醒、管理.
- **Product list**: card and table views, full filters (location, price, CPU, RAM,
  storage, traffic, IPv4/IPv6, tags, virtualization, CPU model, disk type, port
  speed, in-stock only), dynamic filter options, combined filters, one-click clear,
  live result count; sort by price, popularity, newest, or region.
- **In-site search** with suggestions (products, providers, locations, tags).
- **Compare** 2–4 products side by side with differences highlighted.
- **Providers** page with ratings, company info and product counts, filterable
  by all / domestic / overseas; provider detail pages. A provider's
  domestic/overseas region is **manual only** — set in the admin provider form
  (未设置 / 境内商家 / 境外商家); scraping never auto-detects it, unset
  providers show no badge and appear only under "全部".
- **Ranking** page by clicks + views.
- **Buy button**: blue when in stock, red "无货" and disabled when out of stock
  (stock unknown is purchasable). In-stock products without a direct buy link
  still show a blue Buy button that opens the source/purchase page — never a
  grey "source page" button. **Subscribe** button on every card and detail page; restock
  alerts go to the contact saved on the account (Telegram username or email).
- **Card layout**: provider logo 44px + larger bold provider name on top,
  product name second, tags third, then spec info (line SVG icons — memory
  stick for RAM, up/down arrows for traffic, gauge for port speed), locations,
  price and Buy/Subscribe buttons. A **stock dot** sits at the card's top-right
  corner (green in stock, red out of stock, amber unknown). **Telegram contact
  button** (blue) appears on cards and provider pages only when the provider's
  Telegram contact is filled in admin.
- **Hover detail popover** on cards; tap the product name for the full detail page.
- **Auth**: email/password register & login, Google one-click login, Cloudflare
  Turnstile human verification on register/login.
- **Admin**: paste a provider website URL to scrape its name, logo, description
  and VPS plans (in-stock and historical); review the preview and save — every
  scraped field is editable afterwards. Configurable stock recheck interval,
  Telegram Bot Token, SMTP, Google OAuth, Turnstile keys and **footer contact**
  (email / Telegram shown on the contact page).
- **Notifications**: Telegram and email restock alerts.
- **Languages**: 中文 / English / 日本語 / 한국어 / Русский / فارسی + follow-system.
- **Currency**: USD / CNY / EUR.
- **Theme**: follows the system light/dark setting; navigation bar and cards
  use frosted glass (translucent + backdrop blur); main buttons are blue filled.
- **Typography**: Roboto for body/interface, Roboto Serif for headings; the site
  name, home stat numbers and "view all" links use the primary blue.
- **Footer**: original site copy, quick links to the site's own tags
  (实惠套餐 / 高端套餐), an "关于" column with 联系我们 / 合作 / 版权声明 pages.
  The contact page's email/Telegram come from Admin → Settings → 页脚联系方式;
  unset shows "暂未公开".

## Quick start (Docker)

```bash
cp .env.example .env
# edit .env: set SESSION_SECRET and ADMIN_EMAIL / ADMIN_PASSWORD
docker compose up -d --build
```

Open http://localhost:3000 — the catalog is seeded on first run (18 providers,
61 products read from nodecompass.com on 2026-11-30). Log in with the admin
account from `.env`; the first registered user becomes admin if no admin exists.

## Quick start (Node.js)

Requires Node.js 24+ (uses the built-in `node:sqlite`, no native addons).

```bash
cp .env.example .env
npm install
npm start
```

## Configuration

All settings can be changed in **Admin → Settings**; environment variables in
`.env` are the defaults.

| Setting | Env var | Notes |
|---|---|---|
| Port / host | `PORT`, `HOST` | Default `3000` / `0.0.0.0` |
| Database | `DB_PATH` | Default `./data/server-directory.db` |
| Admin account | `ADMIN_EMAIL`, `ADMIN_PASSWORD` | Created on first run if no admin exists |
| Google login | `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET` | Create a Web-application OAuth client in Google Cloud Console; add your site origin to “Authorized JavaScript origins”. Leave empty to hide the Google button |
| Turnstile | `TURNSTILE_SITE_KEY`, `TURNSTILE_SECRET_KEY` | Create a Turnstile widget in the Cloudflare dashboard. Leave empty to disable verification — register then shows “admin has not configured verification” and the button is disabled; login keeps working |
| Telegram | `TG_BOT_TOKEN` | Create a bot with @BotFather. Subscribers must message the bot once before it can deliver to them |
| Email | `SMTP_HOST`, `SMTP_PORT`, `SMTP_SECURE`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` | Leave `SMTP_HOST` empty to disable email notifications |
| Currency rates | `FX_CNY`, `FX_EUR`, `FX_RUB` | Rates relative to 1 USD |
| Stock recheck | `STOCK_CHECK_INTERVAL_SECONDS` | Minimum **60** seconds — smaller values are clamped to 60 (the scheduler runs at 1-minute granularity, so a 5-second check is not possible) |

## Stock monitoring

A background loop re-probes product source pages in rotating batches (15 per
cycle) and updates the stock status. When a product flips from out-of-stock to
in-stock, all subscribers are notified via their saved Telegram username and/or
email. **Admin → Products → Check stock now** runs one immediate pass.

## Project layout

```
server.js            Express API + static SPA + stock monitor loop
public/              SPA frontend (index.html, app.js, style.css) — no build step
src/db.js            SQLite schema + settings helpers
src/seed.js          Seed catalog (real providers/products from nodecompass.com)
src/scraper.js       Heuristic provider/product scraper + stock probe
src/notify.js        Telegram + email notifications
data/                SQLite database (created on first run)
```

## Notes & limits

- The scraper is heuristic: provider websites all have different layouts, so
  recognized plans are always shown for admin review/edit before saving.
- Telegram can only message a chat id, not a username. When a user gives a
  Telegram username, notifications stay `pending_link` until the user messages
  the bot once; then the bot's `getUpdates` resolves the username to a chat id.
- Prices are stored in USD; CNY/EUR display uses the configured FX rates.
