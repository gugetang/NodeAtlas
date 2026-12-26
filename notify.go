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
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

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
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var data map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, err
	}
	return data, nil
}

func resolveTgChatID(username string) string {
	token := tgToken()
	if token == "" || username == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, err := tgGet(ctx, token, "getUpdates?limit=100")
	if err != nil || data["ok"] != true {
		return ""
	}
	clean := strings.ToLower(strings.TrimPrefix(username, "@"))
	results, _ := data["result"].([]any)
	for i := len(results) - 1; i >= 0; i-- {
		u, _ := results[i].(map[string]any)
		if u == nil {
			continue
		}
		var from map[string]any
		if m, ok := u["message"].(map[string]any); ok {
			from, _ = m["from"].(map[string]any)
		}
		if from == nil {
			if m, ok := u["my_chat_member"].(map[string]any); ok {
				from, _ = m["from"].(map[string]any)
			}
		}
		if from == nil {
			continue
		}
		un, _ := from["username"].(string)
		if strings.ToLower(un) == clean {
			switch id := from["id"].(type) {
			case float64:
				return strconv.FormatInt(int64(id), 10)
			case string:
				return id
			}
		}
	}
	return ""
}

func sendTelegram(chatID, text string) error {
	token := tgToken()
	body, _ := json.Marshal(map[string]any{"chat_id": chatID, "text": text})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var data map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&data)
	if data["ok"] != true {
		desc, _ := data["description"].(string)
		if desc == "" {
			desc = "Telegram send failed"
		}
		return fmt.Errorf("%s", desc)
	}
	return nil
}

func sendEmail(to, subject, text string) error {
	cfg := smtpConfig()
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	var client *smtp.Client
	var err error
	if cfg.Secure {
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: cfg.Host})
		if err != nil {
			return err
		}
		client, err = smtp.NewClient(conn, cfg.Host)
		if err != nil {
			return err
		}
	} else {
		client, err = smtp.Dial(addr)
		if err != nil {
			return err
		}
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: cfg.Host}); err != nil {
			return err
		}
	}
	if cfg.User != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.User, cfg.Pass, cfg.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(cfg.From); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	msg := "From: " + cfg.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" + text
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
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
func notifySubscriber(user *userRow, product *productJSON) []notifyOutcome {
	return notifySubscriberLoc(user, product, nil)
}

// notifySubscriberLoc is notifySubscriber with the newly-restocked
// locations (WHMCS location-level restock) named in the message. The
// direct order link is included: flash sales sell out in minutes, and
// routing through the catalog page first costs the sale.
func notifySubscriberLoc(user *userRow, product *productJSON, newLocs []string) []notifyOutcome {
	outcomes := []notifyOutcome{}
	publicURL := strings.TrimSuffix(getEnv("PUBLIC_URL", ""), "/")
	productURL := fmt.Sprintf("%s/#/product/%d", publicURL, product.ID)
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
	if cfg := productConfigLines(product); cfg != "" {
		text += "\n商品配置\n" + cfg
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

	if user.TelegramUsername != nil && *user.TelegramUsername != "" {
		chatID := ""
		if user.TgChatID != nil {
			chatID = *user.TgChatID
		}
		if chatID == "" {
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
			record("telegram", "pending_link", fmt.Sprintf("Please message the bot once so it can reach @%s.", strings.TrimPrefix(*user.TelegramUsername, "@")))
		} else {
			if err := sendTelegram(chatID, text); err != nil {
				outcomes = append(outcomes, notifyOutcome{"telegram", "failed"})
				record("telegram", "failed", err.Error())
				enqueueNotifyRetry(user.ID, product.ID, "telegram", text)
			} else {
				outcomes = append(outcomes, notifyOutcome{"telegram", "sent"})
				record("telegram", "sent", text)
			}
		}
	}
	if user.Email != "" {
		if smtpConfig() == nil {
			outcomes = append(outcomes, notifyOutcome{"email", "pending_config"})
			record("email", "pending_config", "SMTP not configured.")
		} else {
			if err := sendEmail(user.Email, "Back in stock: "+product.Name, text); err != nil {
				outcomes = append(outcomes, notifyOutcome{"email", "failed"})
				record("email", "failed", err.Error())
				enqueueNotifyRetry(user.ID, product.ID, "email", text)
			} else {
				outcomes = append(outcomes, notifyOutcome{"email", "sent"})
				record("email", "sent", text)
			}
		}
	}
	return outcomes
}
