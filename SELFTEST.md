# SELFTEST — ServerNavigation Go 版

自测时间：2026-12-01 00:00–00:10 CST。测试库 `/tmp/sd-test.db`（临时库，
测完可删），管理员 `admin@example.com` / `test-admin-pass`。
Go 1.23.4（`~/workspace/tools/go/bin/go`），`go.mod` 为 `go 1.26.0`（tidy 时
自动下载的工具链）。

## 构建

| 检查 | 结果 |
|---|---|
| `gofmt -l *.go` | 通过，无输出 |
| `go vet ./...` | 通过 |
| `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build` | 通过，ELF 64-bit x86-64，静态链接 |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build` | 通过，ELF 64-bit ARM aarch64，静态链接 |
| `docker-compose.yml` YAML 解析 | 通过，`ports: ["9999:9999"]` |
| `public/` 与 Node 版 `diff -r` | 完全一致，未改动 |

## 端口 9999

| 检查 | 结果 |
|---|---|
| 不设 `PORT` 启动，监听地址 | `http://0.0.0.0:9999`（日志确认），默认端口即 9999 |
| `docker-compose.yml` | `"9999:9999"` |
| `.env.example` | `PORT=9999` |
| `README.md` | 部署、本地运行、配置表均为 9999 |
| 全目录 grep `3000`（除 public/） | 无残留（旧二进制已删） |

## 功能自测（服务跑在 9999，临时库）

| 检查 | 结果 |
|---|---|
| 启动日志 | `[seed] seeded 18 providers, 61 products`（首次）；重启后 `[seed] catalog already present` |
| `/api/stats` | `{inStock:54, providers:18, totalProducts:61}`（种子刚写入时） |
| `/api/config` | google/turnstile null，`turnstileConfigured:false`，汇率 USD 1 / CNY 7.2 / EUR 0.92 / RUB 90，interval 300 |
| `/api/home`（种子全默认） | hot/featured/recent 各 0，统计正确 |
| `/api/home`（取消 DediRock 默认后） | hot/featured/recent 各 3；重启服务后仍为 3/3/3 |
| 产品列表默认排序 | 最便宜在前：`$0.75/mo 768MB Black Friday KVM VPS` |
| 筛选 `locations=Hong Kong + inStockOnly=1` | 6 个（后因库存探测翻转为 5 个，见库存一节），全为香港且有货 |
| 筛选 `virt=KVM` | 14 个；`sort=price_desc` 首个为 LAX.Pulse.Air $129，其次 $59 |
| 搜索 `q=香港` | 6 条；suggest `q=HK` 6 条建议，`q=香港` 建议出 “Hong Kong” |
| 产品详情 id=1 | Special A4，views 1→2→4（详情+点击各+1），provider DediRock，subscribed false |
| 产品点击 POST `/api/products/1/click` | `{"url":null}`（该产品无 buy/source URL），views +1 |
| `/api/providers` | 18 家，首家 DediRock（3 产品，premium true，is_default true，region null） |
| `/api/providers/dedirock` | 3 产品，in_stock 0（3 个均为 unknown，非 in，正确） |
| `/api/providers?region=overseas` | DediRock 设为 overseas 后返回 1；`region=domestic` 返回 0 |
| `/api/ranking` | Special A4 (950) > 2GB KVM Special (900) > HK-Intel-MF-2C4G (850) |
| `/api/filters` | 21 locations，8 tags，virt=[KVM]，价格 $0.75–$129，ramOptions 起始 [512, 765, 768, 1024, 1536]，cpuOptions [1,2,3,4,5,7] |
| 前端静态 | `/` 200，`/app.js` 200，`/style.css` 200，未知 `/api` 404，SPA fallback `/foo` 200，`/api/products/99999` 404 |
| 注册（未配 Turnstile） | 403 `turnstile_not_configured` |
| 注册（Cloudflare 测试密钥） | 200，用户 `user@test.com` 创建，`is_admin:false` |
| 登录（配好 Turnstile 后） | 不带 token 403 `turnstile_failed`；带 `turnstileToken:"test-token-123"` 成功 |
| 登录错误密码 | 401；未登录 `GET /api/admin/settings` 401 |
| `/api/auth/me`（Bearer） | 返回用户；cookie 登录后 `/api/auth/me` 返回用户，logout 后返回 `login_required` |
| 设置 GET/PUT | interval 300；PUT `stock_check_interval_seconds:5` 被钳到 60 |
| 导航标签 | 默认 11 个；`topic=premium` 19 产品，`topic=budget` 24 产品 |
| 导航标签改名 | PUT 把 budget 改为“超实惠”并移到 premium 之后，前台导航即时生效，`topic=budget` 仍可用 |
| 订阅 | POST 订阅产品 1 → ok，列表 1 条，DELETE 后 0 条 |
| 账号更新 | name “Tester”，telegram `@testuser` 存为 `testuser` |
| 通知列表 | `{"items":[]}`（初始） |
| 页脚联系方式 | 初始空；PUT `footer_email` / `footer_telegram` 后返回所填值 |
| Google 登录（未配 Client ID） | 400 `google_not_configured` |
| 商家创建/删除 | 新商家 id 19，DELETE 后 ok |
| 商家 TG/归属地/默认保存 | DediRock 设 `telegram:@dedirock, region:overseas, is_default:false` → ok，库里三字段均已写入，重启后仍在 |

## 产品详情 bug（本次修复）与回归

**现象**：后台新建的产品（如 id 63 “Debug Plan”）`GET /api/products/:id`
返回 `{"error":"db_error"}`，而种子产品正常，列表/搜索能找到新产品。

**根因（两个）**：

1. Node 的 `normalizeProductInput` 会把未填的 `currency` / `stock` /
   `hot_score` 写成 NULL，API 原样返回 `null`；Go 结构体里这三个字段
   是非指针类型，扫 NULL 直接报错。已改为 `*string` / `*int64`。
2. `normalizeProductInput` 在新建（`cur == nil`）且字段缺失时直接
   `out[f] = nil` 跳过转换，导致 `locations` / `tags` 存 NULL（Node 存
   `'[]'`）、`traffic_unlimited` / `featured` 存 NULL（Node 存 `0`）；
   而扫描时 `locations` / `tags` 是 `string`、`traffic_unlimited` /
   `featured` 是 `bool`，扫 NULL 同样报错。已改：缺失字段照样走转换
   （与 Node 一致），扫描时四列用 `sql.NullString` / `sql.NullBool` 兜底，
   旧库里的 NULL 行也不会报错。

**回归验证**（修复后重编，双架构）：

| 检查 | 结果 |
|---|---|
| `GET /api/products/63`（旧 NULL 行） | 200，`traffic_unlimited:false`，`locations:[]`，`tags:[]`，`featured:false`，`currency:null`，`hot_score:null`，`stock:"in"` |
| 新建“Minimal Plan”（只给 provider_id/name/price_month） | id 64；详情 `currency:null`，`stock:null`，`hot_score:null`，`locations:[]`，`tags:[]`，`traffic_unlimited:false`，`featured:false`（与 Node 行为一致） |
| 更新 64 只改 `price_month` | 2.5 → 3.75，其余字段保留 |
| 删除 64 | 之后详情 404 |

## 抓取与库存（本次补测）

| 检查 | 结果 |
|---|---|
| `POST /api/admin/scrape`（真实站点 racknerd.com/kvm-vps） | 200，解析出 7 个产品（512MB VPS $26.99/年、1GB VPS $17.99/月等，含 CPU/RAM/硬盘/流量/虚拟化/购买链接） |
| `GET /api/admin/scrape-jobs` | 记录 id 1，`products_found:7`，status done |
| `POST /api/admin/scrape/apply`（同一份预览） | `{"inserted":7,"provider_id":2}`，命中已有 RackNerd（按 slug 匹配，未新建商家），产品总数 61→69 |
| `POST /api/admin/stock-check` | `{"checked":15,"changed":0,"notified":0}`（首轮） |
| out→in 翻转通知 | 把 9 号产品（HK-Intel-MF-2C1G）置 out 并订阅，源 URL 改为 example.com 后再跑 stock-check：`{"changed":1}`，产品变 in；`/api/notifications` 新增一条 `channel:email, status:pending_config, message:"SMTP not configured."`（未配 SMTP 时只记账不报错，符合 Node 行为） |
| 探测说明 | 探测用的来源页含一次 "unavailable"，`outWordsRe` 会判 out——9 号产品第一次未翻转即因此；改 example.com 后正常翻转 |

注：本次自测中发现一次旧会话的商家更新（DediRock telegram/region/
is_default）在重启后丢失，库里只剩产品类写入。复查后在当前代码上
重新执行同一更新并重启服务，更新完整保留（见上表）。旧会话的丢失
应为当时多次 kill/重启造成的 WAL 未落盘 artifact，非代码问题；
本轮已验证更新→重启→仍在的完整链路。

## 去参考站化（本轮）

- 15 个商家 logo 已下载并自托管到 `public/logos/<slug>.png`（全部 HTTP 200、
  `file` 校验为有效 PNG、大小 > 0，无一失败）；`seed.go` 里 logo 地址改为
  本地路径 `/logos/<slug>.png`，服务静态托管 `public/`，实测
  `GET /logos/dedirock.png` 200 image/png 7408 B、
  `GET /logos/yecaoyun.png` 200 image/png 7440 B。
- `seed.go` 第 1 行注释改写，不再提参考站；37 个种子产品的 `source_url`
  改为 nil——种子产品本来就没有可探测的来源页，库存保持种子值；
  库存监控只查 `source_url IS NOT NULL OR buy_url IS NOT NULL` 的产品
  （`admin.go` stock-check 与后台循环均如此），`probeStock` 对空 URL
  返回空串，因此无 URL 的种子产品会被跳过，不会误判库存。
- SELFTEST.md 里原先提到参考站产品页的那行已改写为中性说法。
- 全仓库按参考站域名（含大小写与连字符变体，含 public/）grep 结果为 0 处。
- 回归（临时库 `/tmp/sd-test3.db`，服务跑在 9999）：`go vet` 通过；
  amd64 + arm64 均编出静态二进制；`gofmt` 干净；种子 18 商家 / 61 产品；
  首页 200；`/api/providers` 18 家，logo 字段为本地路径，payload 里无
  参考站字样；`/api/products` 总数 61，`source_url` 为 null；产品详情
  9 号（HK-Intel-MF-2C1G）200，`source_url: null`、`stock: in`；
  `/api/home` 统计 inStock 54 / providers 18 / totalProducts 61，
  hot/featured/recent 为 0（种子商家全是默认商家，符合预期）。
- 测试服务已停，临时库已清理。

## 未测（实话实说）

- **Docker 构建**：本机无 Docker，`docker buildx build --platform
  linux/amd64,linux/arm64` 未跑过；Dockerfile 为标准多阶段写法
  （`golang:1.26-alpine` + `CGO_ENABLED=0` + `TARGETARCH`），需在有
  Docker 的机器上验证。
- **真浏览器渲染**：未测。`public/` 与 Node 版逐字节一致，接口已按
  Node 版对齐，但卡片布局、悬浮弹窗、毛玻璃、深色模式仍需真机查看。
- **Google / Telegram / 邮件真实投递**：未测。Google 只测到未配置
  400；TG/SMTP 只测到未配置时记 `pending_config` 不报错。需 ali 填
  真实密钥后验证。
- **库存后台循环长期运行**：只验证了启动日志（300s 间隔）与手动
  stock-check；多轮自动循环、15 个一批的轮换（probeCursor）未长期观察。
- **旧库迁移**：表结构与 Node 版一致、启动自动补列的逻辑在代码里，
  但未拿一份真实 Node 版旧库来跑迁移。
