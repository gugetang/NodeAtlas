# SELFTEST — Server Directory

Self-test run on 2026-11-30 against the repo code in this directory.
Server started with a throwaway database (`DB_PATH=/tmp/sim-test.db`,
`PORT=3100`); the repo's own `./data/` was never used. Everything below is
what was actually exercised — nothing is claimed that was not run.

## Environment

- Node.js v24.22.1, npm 10.9.4, `npm install` clean (93 packages).
- `node --check` passes for `server.js`, `src/*.js`, `public/app.js`.
- Docker is **not** installed in this VM, so `docker build` / `docker compose`
  could **not** be tested here. The Dockerfile / docker-compose.yml are
  standard and were reviewed, not run.
- No headless browser is available in this VM, so the SPA could **not** be
  rendered in a real browser here. Static checks were done instead (see below).

## Passed

| # | Check | Result |
|---|---|---|
| 1 | Server starts, seeds catalog | 18 providers, 61 products (54 in-stock, 4 out, 3 unknown) |
| 2 | `GET /api/stats` | `{inStock:54, providers:18, totalProducts:61}` |
| 3 | `GET /api/config` | google/turnstile null when unconfigured, fx rates, stock interval 300 |
| 4 | Product list, default sort (price asc) | cheapest first ($0.75/mo 768MB Black Friday KVM VPS) |
| 5 | Filter: locations=Hong Kong + inStockOnly | 6 products, all Hong Kong, all in stock |
| 6 | Filter: virtualization=KVM | 14 products |
| 7 | Sort: price_desc | LAX.Pulse.Air $129 first, then $59 |
| 8 | Search suggest `q=HK` | 6 product suggestions |
| 9 | Search `q=香港` (Chinese location name) | 6 results — **fixed during this test**: Chinese city names are now aliased to the English names stored in the catalog (香港→Hong Kong etc.); before the fix this returned 0 |
| 10 | Search suggest `q=香港` | returns the Hong Kong location suggestion |
| 11 | Product detail `GET /api/products/1` | Special A4, full spec payload, views increment |
| 12 | Providers list / detail | 18 providers; DediRock first (3 products); `/api/providers/dedirock` returns provider + products |
| 13 | Ranking `GET /api/ranking` | Special A4 (950) > 2GB KVM Special (900) > HK-Intel-MF-2C4G (850) |
| 14 | Filter metadata `GET /api/filters` | 21 locations, 8 tags, virt=[KVM], price range $0.75–$129 |
| 15 | Frontend shell serves | `/` 200, `/app.js` 200, `/style.css` 200 |
| 16 | Register with Turnstile **unconfigured** | 403 `turnstile_not_configured` (specified behaviour) |
| 17 | Register with Cloudflare **test keys** | 200, user created (`is_admin:false`); login with the new account 200; wrong password 401 |
| 18 | Admin login (env seed account) | 200, `is_admin:true`; `/api/auth/me` returns the user |
| 19 | Admin settings GET/PUT | interval 5s clamped to **60s** (`stock_check_interval_seconds:60`) |
| 20 | Subscribe / unsubscribe | POST + DELETE 200; subscription listed in `GET /api/subscriptions` |
| 21 | Account update (name + Telegram username) | 200, saved |
| 22 | Admin products list | 61 items; unauthenticated `GET /api/admin/settings` → 401 |
| 23 | Scraper, live site (racknerd.com homepage) | Provider name/logo/description extracted; 0 plans on the homepage (no pricing table there — expected, heuristic) |
| 24 | Scraper, live site (racknerd.com/kvm-vps) | **7 plans recognized with correct specs** (512MB–12GB, CPU/RAM/SSD/traffic/port/price/buy link). **Fixed during this test**: added `table.plan-list` rows, `vCore` CPU pattern, `RAID-10 SSD` storage pattern, `500 GB @ 1Gbps` bandwidth pattern, `Free IP` IPv4 pattern, row-name from first cell, and page-level virtualization fallback (KVM) |
| 25 | Scrape preview → apply (API) | inserted 7, provider matched to existing RackNerd; re-apply inserted 0, skipped 7 (dedup works) |
| 26 | Manual stock check `POST /api/admin/stock-check` | `{checked:15, changed:0, notified:0}` |
| 27 | Scrape jobs log | 3 jobs recorded with URL/status/count |
| 28 | i18n key coverage (static check) | all `t('…')` keys used in `app.js` exist in all 6 languages (zh/en/ja/ko/ru/fa); the 6 apparent gaps are false positives from `.get('tab')` etc. |
| 29 | DOM id consistency (static check) | all 39 `getElementById` targets exist in `index.html` or in JS-generated templates |

## Failed / fixed during testing

- **Search by Chinese location name returned 0** — fixed by adding a
  Chinese→English location alias map in `server.js` (`expandSearchTerms`),
  applied to both product search and location suggestions.
- **Scraper missed RackNerd's plan table** — fixed as described in row 24.
- **First register attempt with Turnstile test keys returned 403
  `turnstile_failed`** — not reproducible: the immediate retry with the same
  keys/token succeeded (200). The direct `siteverify` call with the same
  secret/token returns `success:true` from both curl and Node fetch, so this
  looks like a one-off transient failure right after server start, not a code
  defect. Noted here rather than hidden.

## Not tested (needs real credentials / environment)

- **Google one-click login end-to-end** — the token verification code path
  (Google `tokeninfo`, audience check, account creation/linking) is
  implemented but was not exercised with a real Google credential; it needs a
  real OAuth client id/secret.
- **Telegram / email delivery** — no bot token or SMTP server was available
  here. The notify code paths were exercised only up to `pending_config`
  recording; actual `sendMessage` / SMTP send was not run.
- **Docker build / compose up** — no Docker in this VM (see above).
- **Live browser render of the SPA** — no headless browser in this VM.
  Static checks (syntax, id consistency, i18n coverage) pass; the API the
  SPA calls is verified above. Verify in a real browser before release:
  card layout (logo+name / product name / tags / specs), hover popover,
  card↔list toggle, compare tray, filters, language switch incl. Persian RTL,
  Turnstile widget render, Google button render.
- **Stock monitor background loop over a long period** — the loop starts with
  the server and the manual check endpoint works; multi-hour out→in
  transitions and the resulting notifications were not observed live.
