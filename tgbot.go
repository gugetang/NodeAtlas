package main

// Telegram bot command handling. A single long-polling loop owns
// getUpdates (webhook is deleted on startup / token change so the two
// never conflict); binding proof codes seen by the poller are persisted
// onto tg_proof_codes so the website confirm flow still finds them
// after the update offset has advanced.

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"
)

// tgSendFunc is the sendMessage seam; tests stub it.
var tgSendFunc = sendTelegram

const tgHelpText = "NodeAtlas 机器人命令：\n" +
	"/start - 欢迎与绑定状态\n" +
	"/deals - 最新优惠\n" +
	"/hot - 热门商品\n" +
	"/subs - 我的订阅\n" +
	"/help - 命令列表\n" +
	"/unbind - 解绑本站账号\n" +
	"绑定：网站账户管理里生成绑定码后，直接把绑定码发给我。"

func tgBotLoop() {
	lastToken := ""
	for {
		token := tgToken()
		if token == "" {
			lastToken = ""
			time.Sleep(15 * time.Second)
			continue
		}
		if token != lastToken {
			lastToken = token
			// getUpdates and a webhook are mutually exclusive (409);
			// this bot is poll-only.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_, _ = tgGetFunc(ctx, token, "deleteWebhook")
			cancel()
			refreshBotUsernameCache()
			log.Printf("[tgbot] polling started")
		}
		if _, err := fetchTgUpdatesTimeout(25); err != nil {
			log.Printf("[tgbot] getUpdates failed: %v", err)
			time.Sleep(5 * time.Second)
		}
	}
}

type tgBotUser struct {
	id       int64
	email    string
	username string
	bound    bool
}

func tgUserByChatID(chatID string) *tgBotUser {
	var u tgBotUser
	var bound int
	err := db.QueryRow(`SELECT id, COALESCE(email,''), COALESCE(telegram_username,''), COALESCE(tg_bound,0)
		FROM users WHERE tg_chat_id = ?`, chatID).Scan(&u.id, &u.email, &u.username, &bound)
	if err != nil {
		return nil
	}
	u.bound = bound != 0
	return &u
}

func tgPriceText(month, year sql.NullFloat64, currency string) string {
	cur := currency
	if cur == "" {
		cur = "USD"
	}
	sym := map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "CNY": "¥"}[cur]
	if sym == "" {
		sym = cur + " "
	}
	if year.Valid && year.Float64 > 0 {
		return fmt.Sprintf("%s%.2f/年", sym, year.Float64)
	}
	if month.Valid && month.Float64 > 0 {
		return fmt.Sprintf("%s%.2f/月", sym, month.Float64)
	}
	return ""
}

func tgStockText(stock string) string {
	switch stock {
	case "in":
		return "有货"
	case "out":
		return "无货"
	default:
		return "库存未知"
	}
}

func tgProductLines(query string, args ...any) string {
	rows, err := db.Query(query, args...)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var provider, name, stock, currency string
		var month, year sql.NullFloat64
		if err := rows.Scan(&provider, &name, &stock, &currency, &month, &year); err != nil {
			continue
		}
		line := fmt.Sprintf("• %s %s", provider, name)
		if p := tgPriceText(month, year, currency); p != "" {
			line += " " + p
		}
		line += "（" + tgStockText(stock) + "）"
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

const tgProductCols = `pr.name, p.name, p.stock, COALESCE(p.currency,'USD'), p.price_month, p.price_year`

// handleTgBotMessage replies to one private bot message. It is called
// by fetchTgUpdates for every consumed update, exactly once.
func handleTgBotMessage(chatID, username, text string, date int64) {
	if chatID == "" {
		return
	}
	text = strings.TrimSpace(text)
	reply := func(s string) {
		if err := tgSendFunc(chatID, s); err != nil {
			log.Printf("[tgbot] send failed: %v", err)
		}
	}
	// Binding / login proof code (bare code or "/start <code>").
	code := text
	if fields := strings.Fields(text); len(fields) == 2 &&
		(fields[0] == "/start" || strings.HasPrefix(fields[0], "/start@")) {
		code = fields[1]
	}
	if isTgProofCodeText(code) {
		if purpose, ok := recordTgProofSeen(code, chatID, username, date); ok {
			if purpose == "login" {
				reply("✅ 登录码已收到，请回网站点确认完成登录。")
			} else {
				reply("✅ 绑定码已收到，请回网站点确认完成绑定。绑定后补货提醒会发到这里。")
			}
		} else {
			reply("❌ 绑定码无效或已过期，请回网站重新生成后再发给我。")
		}
		return
	}
	cmd := strings.ToLower(strings.Fields(text + " ")[0])
	if i := strings.Index(cmd, "@"); i > 0 {
		cmd = cmd[:i]
	}
	u := tgUserByChatID(chatID)
	switch cmd {
	case "/start":
		if u != nil && u.bound {
			reply("👋 欢迎来到 NodeAtlas，你的账号已绑定，补货提醒会发到这里。\n\n" + tgHelpText)
		} else if u != nil {
			reply("👋 欢迎来到 NodeAtlas，你的 Telegram 已关联本站账号。\n\n" + tgHelpText)
		} else {
			reply("👋 欢迎来到 NodeAtlas！\n你还没有绑定本站账号：到网站「账户管理」生成绑定码，把绑定码发给我即可绑定，之后补货提醒会发到这里。\n\n" + tgHelpText)
		}
	case "/help":
		reply(tgHelpText)
	case "/subs":
		if u == nil {
			reply("你还没有绑定本站账号，先到网站「账户管理」生成绑定码发给我。")
			return
		}
		lines := tgProductLines(`SELECT `+tgProductCols+` FROM subscriptions s
			JOIN products p ON p.id = s.product_id
			JOIN providers pr ON pr.id = p.provider_id
			WHERE s.user_id = ? AND COALESCE(p.delisted,0) = 0
			ORDER BY s.created_at DESC LIMIT 20`, u.id)
		if lines == "" {
			reply("你还没有订阅任何商品，到网站点商品旁的铃铛即可订阅补货提醒。")
		} else {
			reply("🔔 我的订阅：\n" + lines)
		}
	case "/deals":
		lines := tgProductLines(`SELECT ` + tgProductCols + ` FROM stock_events e
			JOIN products p ON p.id = e.product_id
			JOIN providers pr ON pr.id = p.provider_id
			WHERE e.event_type IN ('let_offer','restock','new')
			  AND COALESCE(p.delisted,0) = 0 AND COALESCE(pr.enabled,1) = 1
			GROUP BY p.id ORDER BY MAX(e.id) DESC LIMIT 5`)
		if lines == "" {
			lines = tgProductLines(`SELECT ` + tgProductCols + ` FROM products p
				JOIN providers pr ON pr.id = p.provider_id
				WHERE p.stock = 'in' AND COALESCE(p.delisted,0) = 0 AND COALESCE(pr.enabled,1) = 1
				ORDER BY p.id DESC LIMIT 5`)
		}
		if lines == "" {
			reply("暂时没有最新优惠。")
		} else {
			reply("🆕 最新优惠：\n" + lines)
		}
	case "/hot":
		lines := tgProductLines(`SELECT ` + tgProductCols + ` FROM products p
			JOIN providers pr ON pr.id = p.provider_id
			WHERE COALESCE(p.delisted,0) = 0 AND COALESCE(pr.enabled,1) = 1
			ORDER BY p.hot_score DESC, p.views DESC, p.id ASC LIMIT 5`)
		if lines == "" {
			reply("暂时没有热门商品。")
		} else {
			reply("🔥 热门商品：\n" + lines)
		}
	case "/unbind":
		if u == nil {
			reply("你还没有绑定本站账号，无需解绑。")
			return
		}
		if _, err := db.Exec(`UPDATE users SET tg_chat_id = NULL, tg_bound = 0 WHERE id = ?`, u.id); err != nil {
			reply("解绑失败，请稍后再试。")
			return
		}
		_, _ = db.Exec(`INSERT OR REPLACE INTO unbound_logins(provider, provider_id, user_id) VALUES ('telegram', ?, ?)`, chatID, u.id)
		recordBindEvent(u.id, "telegram", "unbind", "ok", "bot /unbind")
		reply("✅ 已解绑本站账号，不再接收补货提醒。重新绑定到网站「账户管理」生成绑定码发给我。")
	default:
		reply("没看懂这条消息。\n\n" + tgHelpText)
	}
}

func isTgProofCodeText(s string) bool {
	if len(s) != tgProofCodeLen {
		return false
	}
	for _, r := range s {
		if !strings.ContainsRune(tgProofCodeAlphabet, r) {
			return false
		}
	}
	return true
}

// recordTgProofSeen persists who sent an active proof code so the
// website confirm can complete after the poller consumed the update.
func recordTgProofSeen(code, chatID, username string, date int64) (string, bool) {
	var purpose string
	var issuedAt int64
	err := db.QueryRow(`SELECT purpose, COALESCE(issued_at,0) FROM tg_proof_codes
		WHERE code = ? AND used = 0 AND expires_at > datetime('now')`, code).Scan(&purpose, &issuedAt)
	if err != nil || date <= issuedAt {
		return "", false
	}
	if _, err := db.Exec(`UPDATE tg_proof_codes SET seen_chat_id = ?, seen_username = ?, seen_at = ?
		WHERE code = ? AND used = 0`, chatID, strings.TrimPrefix(username, "@"), date, code); err != nil {
		return "", false
	}
	return purpose, true
}
