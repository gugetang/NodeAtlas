// Subscription notifications: Telegram (Bot API) + email (SMTP).
// Telegram can only message a chat id, not a username. When a user gives a
// Telegram username, we record the notification as `pending_link` until the
// user messages the bot once; then the bot's getUpdates resolves the username
// to a chat id and later notifications go through.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---- secret redaction / error categories (audit #3) ----
//
// The Telegram bot token lives in the request URL, so a raw network
// error (url.Error) embeds the full token; those errors used to be
// stored verbatim in user-visible notification records. Errors that
// leave this file — returned, stored or logged — are therefore
// reduced to a category, and any free-form error text elsewhere is
// passed through redactSecretText first.

var (
	botTokenRe     = regexp.MustCompile(`(?i)bot\d+:[A-Za-z0-9_-]{8,}`)
	bareTokenRe    = regexp.MustCompile(`\b\d{6,}:[A-Za-z0-9_-]{20,}\b`)
	urlUserinfoRe  = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/@\s"']+@`)
	secretParamRe  = regexp.MustCompile(`(?i)\b(token|password|passwd|secret|api[_-]?key|access_token)=[^&\s"']+`)
	urlInTextRe    = regexp.MustCompile(`(?i)https?://[^\s"']+`)
	safeCategoryRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// redactSecretText strips credentials from free-form text: bot
// tokens, URL userinfo, secret query parameters and any explicitly
// passed secret values.
func redactSecretText(s string, secrets ...string) string {
	for _, secret := range secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "****")
		}
	}
	s = botTokenRe.ReplaceAllString(s, "bot****")
	s = bareTokenRe.ReplaceAllString(s, "****")
	s = urlUserinfoRe.ReplaceAllString(s, "${1}****@")
	s = secretParamRe.ReplaceAllString(s, "$1=****")
	return s
}

// redactErrorText renders an error safe to store/log/return: URLs
// are reduced to scheme://host/path (no userinfo, no query — aff
// params and tokens live there) and secret patterns are stripped.
func redactErrorText(err error) string {
	if err == nil {
		return ""
	}
	s := urlInTextRe.ReplaceAllStringFunc(err.Error(), func(raw string) string {
		trimmed := strings.TrimRight(raw, `).,;]`)
		suffix := raw[len(trimmed):]
		u, perr := url.Parse(trimmed)
		if perr != nil || u.Host == "" {
			return "https://****" + suffix
		}
		return u.Scheme + "://" + u.Host + u.Path + suffix
	})
	return redactSecretText(s)
}

// classifyNetError buckets a transport error without echoing it.
func classifyNetError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns_failed"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
		return "timeout"
	case strings.Contains(msg, "no such host") || strings.Contains(msg, "dns"):
		return "dns_failed"
	case strings.Contains(msg, "connection refused"):
		return "connection_refused"
	case strings.Contains(msg, "connection reset") || strings.Contains(msg, "broken pipe") || strings.Contains(msg, "eof"):
		return "connection_reset"
	case strings.Contains(msg, "tls") || strings.Contains(msg, "x509") || strings.Contains(msg, "certificate"):
		return "tls_failed"
	case strings.Contains(msg, "blocked") && strings.Contains(msg, "private"):
		return "blocked_private_address"
	default:
		return "network_failed"
	}
}

// notifyErrorCategory is the only form in which a notification
// failure may be stored or shown: channel + category, never the raw
// error (which can carry the bot token / SMTP credentials / URLs).
func notifyErrorCategory(channel string, err error) string {
	if err == nil {
		return ""
	}
	msg := strings.TrimSpace(err.Error())
	// Already a bare category produced by sendTelegram/sendEmail.
	if safeCategoryRe.MatchString(msg) {
		return msg
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "535") || strings.Contains(lower, "534") ||
		strings.Contains(lower, "authentication") || strings.Contains(lower, "auth failed"):
		return channel + "_auth_failed"
	case strings.Contains(lower, "private") && strings.Contains(lower, "blocked"):
		return channel + "_blocked_private_address"
	default:
		return channel + "_" + classifyNetError(err)
	}
}

func tgToken() string {
	return envOrSetting("TG_BOT_TOKEN", "tg_bot_token", "")
}

type smtpCfg struct {
	Host   string
	Port   int
	Secure bool
	User   string
	Pass   string
	From   string
}

func smtpConfig() *smtpCfg {
	host := envOrSetting("SMTP_HOST", "smtp_host", "")
	if host == "" {
		return nil
	}
	port := 587
	if v := envOrSetting("SMTP_PORT", "smtp_port", "587"); v != "" {
		if p, err := strconv.Atoi(v); err == nil {
			port = p
		}
	}
	return &smtpCfg{
		Host:   host,
		Port:   port,
		Secure: envOrSetting("SMTP_SECURE", "smtp_secure", "false") == "true",
		User:   envOrSetting("SMTP_USER", "smtp_user", ""),
		Pass:   envOrSetting("SMTP_PASS", "smtp_pass", ""),
		From:   envOrSetting("SMTP_FROM", "smtp_from", "noreply@example.com"),
	}
}

func tgGet(ctx context.Context, token, method string) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.telegram.org/bot"+token+"/"+method, nil)
	if err != nil {
		return nil, errors.New("telegram_request_invalid")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// url.Error embeds the token-bearing URL: category only.
		return nil, errors.New(notifyErrorCategory("telegram", err))
	}
	defer resp.Body.Close()
	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, errors.New("telegram_bad_response")
	}
	return data, nil
}

func resolveTgChatID(username string) string {
	// DB only: the bot poller (tgbot.go) owns getUpdates and persists
	// username -> chat id onto user rows as messages arrive. A second
	// getUpdates reader here would conflict (409) and steal updates.
	if username == "" {
		return ""
	}
	var chatID string
	_ = db.QueryRow(`SELECT COALESCE(tg_chat_id,'') FROM users
		WHERE lower(telegram_username) = lower(?) AND tg_chat_id IS NOT NULL AND tg_chat_id != ''
		LIMIT 1`, strings.TrimPrefix(username, "@")).Scan(&chatID)
	return chatID
}

func sendTelegram(chatID, text string) error {
	token := tgToken()
	if token == "" {
		return errors.New("telegram_not_configured")
	}
	body, _ := json.Marshal(map[string]any{"chat_id": chatID, "text": text})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return errors.New("telegram_request_invalid")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// url.Error embeds the token-bearing URL: category only.
		return errors.New(notifyErrorCategory("telegram", err))
	}
	defer resp.Body.Close()
	var data map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&data)
	if data["ok"] != true {
		// Description can echo chat/text details; keep the numeric
		// API error code only.
		if code, ok := data["error_code"].(float64); ok && code > 0 {
			return fmt.Errorf("telegram_api_error_%d", int(code))
		}
		return errors.New("telegram_api_error")
	}
	return nil
}

var codeRe = regexp.MustCompile(`验证码是：(\d{4,8})`)

const codeEmailHTML = `<div style="background:#111827;padding:32px 16px;font-family:sans-serif"><div style="max-width:480px;margin:0 auto;background:#1f2937;border-radius:16px;padding:36px 28px;text-align:center"><div style="width:72px;height:72px;margin:0 auto 20px;background:#14b8a6;border-radius:50%%;line-height:72px;font-size:34px">🔐</div><h2 style="color:#f9fafb;margin:0 0 12px">%s</h2><p style="color:#d1d5db;margin:0 0 24px">检测到操作请求。<br>如果您是本人，请输入以下验证码。</p><div style="border:1px solid #065f46;background:#022c22;border-radius:12px;padding:18px"><div style="color:#9ca3af;font-size:13px">安全码</div><div style="color:#34d399;font-size:40px;letter-spacing:6px;font-weight:700">%s</div></div><p style="color:#f87171;background:#450a0a;border-radius:8px;padding:10px">⚠️ 此代码将在 %s 分钟后过期。</p><div style="text-align:left;color:#fbbf24;background:#451a03;border-radius:12px;padding:16px;font-size:14px;line-height:1.7">⚠️ 安全提示<br>• 如果您没有尝试此操作，请忽略本邮件并考虑更改密码。<br>• 为了您的安全，请勿将此代码分享给任何人。<br>• %s 绝不会通过电话或短信向您索要验证码。</div><p style="color:#9ca3af;margin-top:24px">%s</p></div></div>`

const restockEmailHTML = `<div style="background:#111827;padding:32px 16px;font-family:sans-serif"><div style="max-width:520px;margin:0 auto;background:#1f2937;border-radius:16px;padding:36px 28px"><div style="width:72px;height:72px;margin:0 auto 20px;background:#16a34a;border-radius:50%%;line-height:72px;font-size:34px;text-align:center">✅</div><h2 style="color:#f9fafb;text-align:center;margin:0 0 20px">%s</h2><div style="color:#d1d5db;line-height:1.9;font-size:15px;word-break:break-all">%s</div><p style="color:#9ca3af;text-align:center;margin-top:24px">%s 补货提醒</p></div></div>`

func sendEmail(to, subject, text string) error {
	cfg := smtpConfig()
	if cfg == nil {
		return errors.New("email_not_configured")
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	var client *smtp.Client
	var err error
	if cfg.Secure {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: cfg.Host})
		if err != nil {
			return errors.New("smtp_" + classifyNetError(err))
		}
		client, err = smtp.NewClient(conn, cfg.Host)
		if err != nil {
			return errors.New("smtp_connection_failed")
		}
	} else {
		client, err = smtp.Dial(addr)
		if err != nil {
			return errors.New("smtp_" + classifyNetError(err))
		}
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: cfg.Host}); err != nil {
			return errors.New("smtp_tls_failed")
		}
	}
	if cfg.User != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.User, cfg.Pass, cfg.Host)); err != nil {
			return errors.New("smtp_auth_failed")
		}
	}
	if err := client.Mail(cfg.From); err != nil {
		return errors.New("smtp_send_failed")
	}
	if err := client.Rcpt(to); err != nil {
		return errors.New("smtp_send_failed")
	}
	w, err := client.Data()
	if err != nil {
		return errors.New("smtp_send_failed")
	}
	msg := "From: " + cfg.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" + text
	if strings.HasPrefix(subject, "Back in stock:") {
		siteName := getSetting("site_name", "NodeAtlas")
		lines := strings.Split(text, "\n")
		title := ""
		if len(lines) > 0 {
			title = lines[0]
		}
		body := strings.ReplaceAll(strings.Join(lines[1:], "<br>"), "订购链接：", "👉 订购链接：")
		html := fmt.Sprintf(restockEmailHTML, title, body, siteName)
		boundary := "nodeatlas-boundary"
		msg = "From: " + cfg.From + "\r\nTo: " + to + "\r\nSubject: " + subject + "\r\n" +
			"MIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n" +
			"--" + boundary + "\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + text + "\r\n" +
			"--" + boundary + "\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + html + "\r\n--" + boundary + "--\r\n"
	} else if m := codeRe.FindStringSubmatch(text); m != nil {
		siteName := getSetting("site_name", "NodeAtlas")
		minutes := "5"
		if strings.Contains(text, "15 分钟") {
			minutes = "15"
		}
		spaced := strings.Join(strings.Split(m[1], ""), " ")
		html := fmt.Sprintf(codeEmailHTML, subject, spaced, minutes, siteName, siteName)
		boundary := "nodeatlas-boundary"
		msg = "From: " + cfg.From + "\r\nTo: " + to + "\r\nSubject: " + subject + "\r\n" +
			"MIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n" +
			"--" + boundary + "\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + text + "\r\n" +
			"--" + boundary + "\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + html + "\r\n--" + boundary + "--\r\n"
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return errors.New("smtp_send_failed")
	}
	if err := w.Close(); err != nil {
		return errors.New("smtp_send_failed")
	}
	if err := client.Quit(); err != nil {
		return errors.New("smtp_send_failed")
	}
	return nil
}

type notifyOutcome struct {
	Channel string `json:"channel"`
	Status  string `json:"status"`
}

// productConfigLines renders the card-style configuration block used
// in notifications: only fields the product actually has, one per
// line, so a restock/price-drop message carries the full spec.
func productConfigLines(p *productJSON) string {
	lines := []string{}
	if p.CPU != nil {
		cpu := fmt.Sprintf("CPU：%d核", *p.CPU)
		if p.CPUModel != nil && *p.CPUModel != "" {
			cpu += " (" + *p.CPUModel + ")"
		}
		lines = append(lines, cpu)
	}
	if p.RAMMB != nil {
		lines = append(lines, "内存："+strconv.FormatFloat(jsRound(float64(*p.RAMMB)/102.4)/10, 'f', -1, 64)+" GB")
	}
	if p.StorageGB != nil {
		st := "硬盘：" + strconv.FormatFloat(*p.StorageGB, 'f', -1, 64) + " GB"
		if p.DiskType != nil && *p.DiskType != "" {
			st += " " + *p.DiskType
		}
		lines = append(lines, st)
	}
	if p.TrafficUnlimited {
		lines = append(lines, "流量：不限")
	} else if p.TrafficGB != nil {
		lines = append(lines, "流量："+strconv.FormatFloat(*p.TrafficGB, 'f', -1, 64)+" GB/月")
	}
	if p.PortSpeed != nil && *p.PortSpeed != "" {
		lines = append(lines, "端口："+*p.PortSpeed)
	}
	ip := []string{}
	if p.IPv4 != nil && *p.IPv4 > 0 {
		ip = append(ip, fmt.Sprintf("IPv4 ×%d", *p.IPv4))
	}
	if p.IPv6 != nil && *p.IPv6 > 0 {
		ip = append(ip, "IPv6")
	}
	if len(ip) > 0 {
		lines = append(lines, "IP："+strings.Join(ip, " · "))
	}
	if p.Virtualization != nil && *p.Virtualization != "" {
		lines = append(lines, "虚拟化："+*p.Virtualization)
	}
	if len(p.Locations) > 0 {
		lines = append(lines, "机房："+strings.Join(p.Locations, ", "))
	}
	price := []string{}
	if p.PriceMonth != nil {
		price = append(price, "$"+strconv.FormatFloat(*p.PriceMonth, 'f', -1, 64)+"/mo")
	}
	if p.PriceYear != nil {
		price = append(price, "$"+strconv.FormatFloat(*p.PriceYear, 'f', -1, 64)+"/yr")
	}
	if len(price) > 0 {
		lines = append(lines, "价格："+strings.Join(price, " · "))
	}
	return strings.Join(lines, "\n")
}

// notifySubscriber notifies one subscriber that a product is back in stock.
// Returns a list of {channel, status} outcomes (also stored in notifications).
// notifyChannelAllows reports whether the user's push-channel choice
// (email / telegram / both, default both) includes this channel.
func notifyChannelAllows(userID int64, channel string) bool {
	choice := "both"
	if db != nil {
		_ = db.QueryRow(`SELECT COALESCE(NULLIF(notify_channel,''),'both') FROM users WHERE id = ?`, userID).Scan(&choice)
	}
	return choice == "both" || choice == channel
}

func notifySubscriber(user *userRow, product *productJSON) []notifyOutcome {
	return notifySubscriberLoc(user, product, nil)
}

// notifySubscriberLoc is notifySubscriber with the newly-restocked
// locations (WHMCS location-level restock) named in the message. The
// direct order link is included: flash sales sell out in minutes, and
// routing through the catalog page first costs the sale.
func notifySubscriberLoc(user *userRow, product *productJSON, newLocs []string) []notifyOutcome {
	return notifySubscriberLocChange(user, product, newLocs, nil)
}
func notifySubscriberLocChange(user *userRow, product *productJSON, newLocs, removedLocs []string) []notifyOutcome {
	outcomes := []notifyOutcome{}
	publicURL := strings.TrimSuffix(getEnv("PUBLIC_URL", ""), "/")
	productURL := fmt.Sprintf("%s/product/%d", publicURL, product.ID)
	ramStr := "?"
	if product.RAMMB != nil {
		ramStr = strconv.FormatFloat(jsRound(float64(*product.RAMMB)/102.4)/10, 'f', -1, 64) + "GB"
	}
	priceStr := ""
	if product.PriceMonth != nil {
		priceStr += "$" + strconv.FormatFloat(*product.PriceMonth, 'f', -1, 64) + "/mo"
	}
	if product.PriceYear != nil {
		priceStr += " $" + strconv.FormatFloat(*product.PriceYear, 'f', -1, 64) + "/yr"
	}
	cpuStr := "?"
	if product.CPU != nil {
		cpuStr = strconv.FormatInt(*product.CPU, 10)
	}
	providerName := ""
	if product.ProviderName != nil {
		providerName = *product.ProviderName
	}
	_ = ramStr
	_ = priceStr
	_ = cpuStr
	text := fmt.Sprintf("✅ %s 补货：%s", providerName, product.Name)
	if len(newLocs) > 0 {
		text += "\n📍 新增机房：" + strings.Join(newLocs, ", ")
	}
	if len(removedLocs) > 0 {
		text = fmt.Sprintf("📍 %s 机房变动：%s", providerName, product.Name)
		if len(newLocs) > 0 {
			text += "\n新增机房：" + strings.Join(newLocs, ", ")
		}
		text += "\n减少机房：" + strings.Join(removedLocs, ", ")
	}
	if cfg := productConfigLines(product); cfg != "" {
		text += "\n商品配置\n" + cfg
	}
	if product.PromoCode != nil && *product.PromoCode != "" {
		text += "\n🎟 优惠码：" + *product.PromoCode
	}
	text += "\n时间：" + projectNow().Format("2006-01-02 15:04:05") + " (" + projectTimezone() + ")"
	text += "\n详情：" + productURL
	if product.BuyURL != nil && *product.BuyURL != "" {
		text += "\n订购链接：" + *product.BuyURL
	}

	record := func(channel, status, message string) {
		_, _ = db.Exec(`INSERT INTO notifications(user_id, product_id, channel, status, message)
			VALUES (?, ?, ?, ?, ?)`, user.ID, product.ID, channel, status, message)
	}

	if notifyChannelAllows(user.ID, "telegram") && ((user.TelegramUsername != nil && *user.TelegramUsername != "") || (user.TgChatID != nil && *user.TgChatID != "")) {
		chatID := ""
		if user.TgChatID != nil {
			chatID = *user.TgChatID
		}
		if chatID == "" && user.TelegramUsername != nil {
			chatID = resolveTgChatID(*user.TelegramUsername)
			if chatID != "" {
				_, _ = db.Exec(`UPDATE users SET tg_chat_id = ? WHERE id = ?`, chatID, user.ID)
			}
		}
		if tgToken() == "" {
			outcomes = append(outcomes, notifyOutcome{"telegram", "pending_config"})
			record("telegram", "pending_config", "Telegram Bot Token not configured.")
		} else if chatID == "" {
			outcomes = append(outcomes, notifyOutcome{"telegram", "pending_link"})
			record("telegram", "pending_link", "Please message the bot once so it can reach you.")
		} else {
			if err := sendTelegram(chatID, text); err != nil {
				outcomes = append(outcomes, notifyOutcome{"telegram", "failed"})
				record("telegram", "failed", notifyErrorCategory("telegram", err))
				enqueueNotifyRetry(user.ID, product.ID, "telegram", text)
			} else {
				outcomes = append(outcomes, notifyOutcome{"telegram", "sent"})
				record("telegram", "sent", text)
			}
		}
	}
	if notifyChannelAllows(user.ID, "email") && user.Email != "" {
		if smtpConfig() == nil {
			outcomes = append(outcomes, notifyOutcome{"email", "pending_config"})
			record("email", "pending_config", "SMTP not configured.")
		} else {
			if err := sendEmail(user.Email, "Back in stock: "+product.Name, text); err != nil {
				outcomes = append(outcomes, notifyOutcome{"email", "failed"})
				record("email", "failed", notifyErrorCategory("email", err))
				enqueueNotifyRetry(user.ID, product.ID, "email", text)
			} else {
				outcomes = append(outcomes, notifyOutcome{"email", "sent"})
				record("email", "sent", text)
			}
		}
	}
	return outcomes
}

func notifySubscriptionChange(user *userRow, productID int64, subscribed bool) {
	var name, provider string
	_ = db.QueryRow(`SELECT p.name, pr.name FROM products p JOIN providers pr ON pr.id=p.provider_id WHERE p.id=?`, productID).Scan(&name, &provider)
	action := "已订阅"
	if !subscribed {
		action = "已取消订阅"
	}
	text := fmt.Sprintf("🔔 %s：%s %s", action, provider, name)
	if notifyChannelAllows(user.ID, "telegram") && ((user.TelegramUsername != nil && *user.TelegramUsername != "") || (user.TgChatID != nil && *user.TgChatID != "")) {
		chatID := ""
		if user.TgChatID != nil {
			chatID = *user.TgChatID
		}
		if chatID == "" && user.TelegramUsername != nil {
			chatID = resolveTgChatID(*user.TelegramUsername)
		}
		if chatID != "" && tgToken() != "" {
			_ = sendTelegram(chatID, text)
		}
	}
	if notifyChannelAllows(user.ID, "email") && user.Email != "" && smtpConfig() != nil {
		_ = sendEmail(user.Email, action+": "+name, text)
	}
	_, _ = db.Exec(`INSERT INTO notifications(user_id, product_id, channel, status, message) VALUES (?, ?, 'system', 'sent', ?)`, user.ID, productID, text)
}
