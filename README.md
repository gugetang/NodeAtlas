# Server Directory

VPS deals & promo directory with provider scraping, real-time stock monitoring
and restock alerts — a self-hosted directory inspired by
[nodecompass.com](https://nodecompass.com/).

- **Homepage**: live stats (products in stock / providers), featured and recent products.
- **Product list**: card and table views, full filters (location, price, CPU, RAM,
  storage, traffic, IPv4/IPv6, tags, virtualization, CPU model, disk type, port
  speed, in-stock only), dynamic filter options, combined filters, one-click clear,
  live result count; sort by price, popularity, newest, or region.
- **In-site search** with suggestions (products, providers, locations, tags).
- **Compare** 2–4 products side by side with differences highlighted.
- **Providers** page with ratings, company info and product counts; provider detail pages.
- **Ranking** page by clicks + views.
- **Buy button**: green when in stock, red and disabled when out of stock
  (products without a direct buy link still show a green Buy button that opens
  the source page). **Subscribe** button on every card and detail page; restock
  alerts go to the contact saved on the account (Telegram username or email).
- **Hover detail popover** on cards; tap the product name for the full detail page.
- **Auth**: email/password register & login, Google one-click login, Cloudflare
  Turnstile human verification on register/login.
- **Admin**: paste a provider website URL to scrape its name, logo, description
  and VPS plans (in-stock and historical); review the preview and save — every
  scraped field is editable afterwards. Configurable stock recheck interval,
  Telegram Bot Token, SMTP, Google OAuth and Turnstile keys.
- **Notifications**: Telegram and email restock alerts.
- **Languages**: 中文 / English / 日本語 / 한국어 / Русский / فارسی + follow-system.
- **Currency**: USD / CNY / EUR.

## Quick start (Docker)

```bash
cp .env.example .env
# edit .env: set SESSION_SECRET and ADMIN_EMAIL / ADMIN_PASSWORD
docker compose up -d --build
```

Open http://localhost:3000 — the catalog is seeded on first run (18 providers,
64 products read from nodecompass.com on 2026-11-30). Log in with the admin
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
