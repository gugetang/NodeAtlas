# NodeAtlas — Go 版

VPS 优惠与库存目录的 Go 后端实现。
前端 `public/`（`app.js`、`index.html`、`style.css`）与 Node 版完全相同，原样复制；
后端接口与 Node 版完全一致（路径、参数、返回字段、错误码），前端不用改。

## 技术栈

- **后端**：Go 1.26+ 标准库 + `modernc.org/sqlite`（纯 Go，不用 CGO，跨架构编译才顺）
- **抓取**：`goquery` + `net/http`
- **密码**：`golang.org/x/crypto/bcrypt`
- **配置**：手写 `.env` 解析（无第三方依赖），环境变量优先于数据库设置
- **数据库**：SQLite（`data/nodeatlas.db`），表结构与 Node 版 `src/db.js` 一致，
  旧库字段缺失时启动自动迁移补上
- **前端**：无构建步骤的静态 SPA，直接由 Go 服务托管

## 部署（Docker Compose）

与 CDT 面板同样的部署方式。部署只用 `/opt/NodeAtlas` 这一个目录：
代码直接在该目录下，`docker-compose.yml`、`Dockerfile`、`.env.example`、`.env`、`public/`
都在里面；数据随容器挂载持久化。

### 前置条件

- 一台已装 Docker + Docker Compose 的服务器（amd64 或 arm64 均可，镜像是多架构的）
- 端口 9999 空闲（或改 `docker-compose.yml` 里的端口映射）

### 步骤

**1. 克隆仓库**

```bash
git clone https://github.com/gugetang/NodeAtlas.git /opt/NodeAtlas
cd /opt/NodeAtlas
```

已部署过的主机上直接用现有的 `/opt/NodeAtlas`，不用重新克隆。

**2. 配置环境变量**

```bash
cd /opt/NodeAtlas
cp .env.example .env
```

编辑 `.env`，至少填这三项：

- `SESSION_SECRET`：任意长随机串（可用 `openssl rand -hex 32` 生成）；更换后所有登录会话失效
- `ADMIN_EMAIL` / `ADMIN_PASSWORD`：初始管理员账号，仅首次启动、库里无管理员时创建；默认均为 `admin`，不填也按 `admin`/`admin` 创建，首次登录后请改掉

其余可选：Google 一键登录（`GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET`）、
Cloudflare Turnstile（`TURNSTILE_SITE_KEY` / `TURNSTILE_SECRET_KEY`）、
Telegram 提醒（`TG_BOT_TOKEN`）、SMTP 邮件（`SMTP_*`）。
不填也能跑，但不配 Turnstile 时注册会被拒绝（403），登录不受影响。

**3. 启动**

在 `/opt/NodeAtlas`（`docker-compose.yml` 所在目录）执行：

```bash
docker compose pull
docker compose up -d
```

`docker-compose.yml`（仓库里已有，直接用）：镜像 `ghcr.io/gugetang/nodeatlas:latest`，
容器名 `NodeAtlas`，端口 `9999:9999`，`restart: unless-stopped`，
数据随容器挂载持久化，`.env` 由 `env_file` 引入。

**4. 验证**

```bash
curl http://127.0.0.1:9999/   # 应返回 200
docker compose logs -f        # 在 /opt/NodeAtlas 下执行
```

打开 http://服务器IP:9999，能看到首页即成功。
首次启动自动写入 18 家商家 / 61 个产品的种子数据，并创建管理员账号（默认 `admin` / `admin`）。
数据随容器挂载持久化（SQLite）。

**5. 反向代理 + 域名（对外访问）**

与 CDT 面板相同做法：反向代理到 `127.0.0.1:9999`，不要直接暴露端口
（1Panel OpenResty 或 Caddy/Nginx 均可）。

**6. 首次进后台**

用默认账号 `admin` / 密码 `admin` 登录（或 `.env` 里填的 `ADMIN_EMAIL` / `ADMIN_PASSWORD`），先做两件事：

- 立即修改管理员密码
- 如 `.env` 里的 `SESSION_SECRET` 还是示例值，换成随机串后重启（在 `/opt/NodeAtlas` 下执行 `docker compose up -d`），旧登录会话会失效

然后进「管理」：
- 填 Google OAuth 和 Turnstile 的 key（没有 key 时注册不可用）
- 抓第一个真实商家：后台粘一个商家网址抓取，首页热度、推荐、最新三个分区才会填满

### 更新

```bash
cd /opt/NodeAtlas
docker compose pull && docker compose up -d
```

镜像是 `ghcr.io/gugetang/nodeatlas:latest`，由 GitHub Actions 在打 v* 发布标签时
构建并推送，多架构 amd64 + arm64。

## 本地运行（不用 Docker）

```bash
cp .env.example .env   # 填好 SESSION_SECRET 等
go run .               # 默认监听 0.0.0.0:9999
# 或先编译再跑：
go build -o nodeatlas .
./nodeatlas
```

## 多架构构建（amd64 + arm64）

镜像是纯 Go 静态二进制（`CGO_ENABLED=0`），同一份 Dockerfile 可用 buildx
同时打出两个架构：

```bash
docker buildx build --platform linux/amd64,linux/arm64 -t nodeatlas:latest .
```

`docker-compose.yml` 用的是预构建镜像，不指定平台，Docker 会按宿主机架构自动选择；
ARM 服务器（如 Phoenix）上直接 `docker compose pull && docker compose up -d` 即可拿到 arm64 镜像。

## 配置表

| 变量 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `PORT` | 否 | `9999` | 监听端口 |
| `HOST` | 否 | `0.0.0.0` | 监听地址 |
| `DB_PATH` | 否 | `data/nodeatlas.db` | SQLite 路径（Compose 里为 `/app/data/nodeatlas.db`） |
| `SESSION_SECRET` | 是 | — | 会话密钥，任意长随机串；更换后所有登录失效 |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | 否 | `admin` / `admin` | 初始管理员账号，仅首次启动、库里无管理员时创建；不填也按 `admin`/`admin` 创建，首次登录后请改掉 |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | 否 | — | Google 一键登录；验证时调 `oauth2.googleapis.com/tokeninfo`，aud 必须等于 Client ID |
| `TURNSTILE_SITE_KEY` / `TURNSTILE_SECRET_KEY` | 否 | — | Cloudflare Turnstile；不填则注册被拒绝（403 `turnstile_not_configured`），登录不受影响 |
| `TG_BOT_TOKEN` | 否 | — | Telegram 库存提醒；订阅者需先给 bot 发过一次消息 |
| `SMTP_HOST` / `SMTP_PORT` / `SMTP_USER` / `SMTP_PASS` / `SMTP_FROM` / `SMTP_SECURE` | 否 | 端口 587 | SMTP 邮件提醒；不填则跳过，不报错 |

其余设置（汇率、库存检查间隔、页脚联系方式、导航标签等）在管理后台
「管理 → 设置」里改，存数据库；环境变量优先于数据库设置。

库存检查间隔 `stock_check_interval_seconds` 最小 60 秒（小于 60 会被钳到 60），
每轮抽查最多 15 个产品，库存从 out 变 in 时通知订阅者（Telegram + 邮件）。

WHMCS 购买链接（`cart.php?a=add&pid=N`）走快速通道：默认每 30 秒全量探测
（`fast_stock_interval_seconds` 设置或 `FAST_STOCK_INTERVAL_SECONDS` 环境变量，
最小 15 秒），以购物车跳转配置页判定有货、Out of Stock 页判定缺货，
配置页地区下拉即当前可订地区，某地区重新出现也会通知订阅者；
通知带直达订购链接。RackNerd 特价页每 10 个快速周期抓一次，
新出现的特价 pid 自动加入监控并通知管理员。

## 与 Node 版的对应关系

| Node 版 | Go 版 |
|---|---|
| `server.js`（Express 路由 + 中间件） | `main.go`（路由注册、启动）、`handlers.go`（公共接口 + 认证）、`admin.go`（管理端 + 库存监控） |
| `src/db.js`（表结构、设置读写） | `db.go` |
| `src/seed.js`（18 商家 / 61 产品） | `seed.go`（数据完全一致，含 `is_default=1`、region、telegram 字段） |
| `src/scraper.js`（goquery 对应物） | `scraper.go`（goquery，同样的选择器与价格/规格正则） |
| `src/notify.js`（Telegram + SMTP） | `notify.go` |
| `public/` | `public/`（原样复制，未改动） |
| `package.json` / `node_modules` | `go.mod` / `go.sum` |
| `Dockerfile`（node:alpine） | `Dockerfile`（多阶段：`golang:1.26-alpine` 构建 → `alpine:latest` 运行） |

行为差异（有意为之）：

- **NULL 字段**：Node 的 `normalizeProductInput` 会把未填的 `currency` / `stock` /
  `hot_score` 写成 NULL，API 原样返回 `null`；Go 版同样返回 `null`
  （内部用 `*string` / `*int64` 承载）。而 `locations` / `tags` 缺失时 Node 写 `'[]'`、
  `traffic_unlimited` / `featured` 缺失时 Node 写 `0`，Go 版的归一化与之一致；
  扫描时这四列用 `sql.NullString` / `sql.NullBool` 兜底，旧库里的 NULL 行也不会报错。
- **单连接 SQLite**：`SetMaxOpenConns(1)`，与 Node 同步驱动的行为一致；
  写操作前必须先关掉已打开的 rows，否则会死锁——代码里已按此处理。

## 自测

见 [SELFTEST.md](SELFTEST.md)。

## 补货快讯（2026-12-30 升级）

- **补货快讯**：探针记录补货/售罄/机房新增/可订机房数变化/新产品事件
  （`stock_events` 表，同产品同类型同内容 60 秒去重），首页快讯区展示最近 20 条，
  接口 `GET /api/stock-events?limit=20`，`/api/home` 亦带 `events`。
- **快捷筛选**：`quick=in|cn2|9929|cheap`，可逗号组合。
- **商家模板**：后台一键添加搬瓦工/DMIT/GreenCloud/RackNerd/BuyVM/Rabisu/RakSmart，
  或按 WHMCS 产品链接自动解析 pid 添加产品（同商家同 pid 去重）。
- 前后台统一设计系统（同一套色彩/间距/卡片/按钮/导航），深浅色与手机适配；
  页脚 © 2026 NodeAtlas · GitHub。

## 出口功能（2026-12-31）

- 后台「出口管理」可添加多条 HTTP/HTTPS/SOCKS5 出口（备注、启停），
  抓取与库存探针按策略走出口：默认直连优先，被 Cloudflare 拦截
  （403/429/503/挑战页/网络错误）自动换下一条出口重试；也可切
  「出口优先轮换」。如 DMIT 的 `cart.php?a=add&pid=186` 链接被拦时
  会自动换出口探库存。
- 每条出口可单独/全部健康检测，显示出口 IP 与延迟；出口密码在
  接口中只以 `****` 返回。
- 环境变量 `EXIT_PROXIES`（逗号分隔）可在首次启动时预置出口，
  `EXIT_ENABLED` / `EXIT_STRATEGY=direct_first|proxy_first` 可覆盖设置。

## 优惠实时推送 / Webhook（2026-12-31）

- 实时推送：Token 由发送方提供（如 LowEndTalk_Bot 后台「Token设置」添加）；
  接收方在后台「设置 → 通知设置 → 优惠推送 Webhook」填发送方域名 + Token
  （环境变量 `LET_INGEST_TOKEN` 优先），本站保持长连接
  `GET {域名}/api/offers/stream?since=<游标>`，发送方提取后立即推送到
  「实时优惠」，发送方不用填本站地址，本站也不定时拉取；断线自动重连补齐。
- 通用 Webhook：任何站带 Token 也能推优惠，`POST /api/ingest/webhook`
  （兼容 `/api/ingest/let`），请求头 `X-Ingest-Token` /
  `X-Webhook-Token` / `Authorization: Bearer <token>`。
  未设置 Token 时接口拒绝所有请求。
- JSON 字段：`source`（发送站名）、`source_id`（同站内幂等）、
  `merchant`、`product_name`/`title`、`cpu`、`memory`、`disk`、
  `bandwidth`、`traffic`、`location`、`price`、`price_period`、
  `currency`、`coupon`、`buy_url`、`source_url`、`virtualization`、
  `published_at`。商家/产品自动建档，重复 `source_id` 只更新不重复发事件。
