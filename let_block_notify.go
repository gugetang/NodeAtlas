package main

// LET-new merchant blocked-probe reminder (Lang 2027-01-02):
// when the LET feed auto-creates a merchant (or its first product)
// and the probe of its buy link is intercepted (Cloudflare
// challenge / need_verify / need_login), remind the admin by
// email + Telegram with merchant/product context so they can pass
// the human verification once in the browser-session window — no
// merchant account needed.
//
// Throttle is shared with the generic browser-session reminder:
// one reminder per merchant/domain per 24h total. While a
// provider is LET-new-pending, the generic session reminder is
// suppressed for its host (notifyBrowserNeedLogin checks
// letNewProviderPendingForHost) and this dedicated one fires
// instead, stamping both throttles. The LET-new mark clears on
// the first successful probe verdict, so later blocks of an
// established merchant go through the generic reminder again —
// and a merchant verified once then blocked again is reminded
// through that path.

import (
	"fmt"
	"strings"
	"time"
)

// letBlockNotifySend delivers one admin reminder (email + TG).
// Package var so tests can capture instead of sending.
var letBlockNotifySend = sendAdminReminder

// sendAdminReminder sends text to every admin user over whichever
// channels are configured (TG chat / SMTP); unconfigured channels
// are skipped silently.
func sendAdminReminder(subject, text string) {
	if db == nil {
		return
	}
	rows, err := db.Query(`SELECT email, telegram_username, tg_chat_id FROM users WHERE is_admin=1`)
	if err != nil {
		return
	}
	type admin struct{ email, tg, chat string }
	var admins []admin
	for rows.Next() {
		var a admin
		var tg, chat *string
		if err := rows.Scan(&a.email, &tg, &chat); err == nil {
			if tg != nil {
				a.tg = *tg
			}
			if chat != nil {
				a.chat = *chat
			}
			admins = append(admins, a)
		}
	}
	rows.Close()
	for _, a := range admins {
		if a.tg != "" && tgToken() != "" {
			chatID := a.chat
			if chatID == "" {
				chatID = resolveTgChatID(a.tg)
			}
			if chatID != "" {
				_ = sendTelegram(chatID, text)
			}
		}
		if a.email != "" && smtpConfig() != nil {
			_ = sendEmail(a.email, subject, text)
		}
	}
}

func notifiedWithin24h(stamp string) bool {
	if stamp == "" {
		return false
	}
	t, err := time.Parse("2006-01-02 15:04:05", stamp)
	return err == nil && time.Since(t) < 24*time.Hour
}

// maybeNotifyLETNewProviderBlocked fires the dedicated reminder
// when a LET product's probe was intercepted and its provider is
// still LET-new. Returns true when a reminder was sent.
func maybeNotifyLETNewProviderBlocked(p *productJSON, buyURL, status string) bool {
	if db == nil || p == nil || (status != "need_verify" && status != "need_login") {
		return false
	}
	var providerName, letNewAt, notifiedAt string
	err := db.QueryRow(`SELECT name, COALESCE(let_new_at, ''), COALESCE(let_block_notified_at, '')
		FROM providers WHERE id = ?`, p.ProviderID).Scan(&providerName, &letNewAt, &notifiedAt)
	if err != nil || letNewAt == "" {
		return false // established merchant: generic session reminder owns it
	}
	if notifiedWithin24h(notifiedAt) {
		return false
	}
	// Shared throttle with the generic browser-session reminder:
	// if that already reminded for this domain within 24h, do not
	// send a second one; stamp ours so the next window aligns.
	if s := browserSessionForHost(buyURL); s != nil {
		if _, sessNotified, err := getBrowserSession(s.ID); err == nil && notifiedWithin24h(sessNotified) {
			_, _ = db.Exec(`UPDATE providers SET let_block_notified_at = ? WHERE id = ?`, sessNotified, p.ProviderID)
			return false
		}
	}
	host := hostOf(buyURL)
	what := "手动过一次人机验证（不需要商家账号密码）"
	statusLabel := "需验证（探针被拦截）"
	if status == "need_login" {
		what = "手动登录一次（该页面要求账号）"
		statusLabel = "需登录（探针被拦截）"
	}
	text := fmt.Sprintf("⚠️ NodeAtlas 新商家探针被拦截：LET 推送新添加商家 %s，产品「%s」，购买域名 %s，状态 %s。\n请到后台 → 出口管理 → 商家浏览器会话 → 验证窗口，%s，完成后点「结束验证」，探针会自动恢复。\n购买链接：%s",
		providerName, p.Name, host, statusLabel, what, buyURL)
	// Stamp both throttles before sending so a slow/failed send
	// cannot double-fire from the next probe lane.
	_, _ = db.Exec(`UPDATE providers SET let_block_notified_at = datetime('now') WHERE id = ?`, p.ProviderID)
	if s := browserSessionForHost(buyURL); s != nil {
		_, _ = db.Exec(`UPDATE browser_sessions SET last_notified_at = datetime('now') WHERE id = ?`, s.ID)
	}
	letBlockNotifySend("NodeAtlas 新商家探针被拦截: "+providerName, text)
	return true
}

// clearLETNewMark ends the LET-new state after the first
// successful probe verdict: the merchant is established, later
// blocks use the generic session reminder.
func clearLETNewMark(providerID int64) {
	if db == nil {
		return
	}
	_, _ = db.Exec(`UPDATE providers SET let_new_at = NULL, let_block_notified_at = NULL
		WHERE id = ? AND COALESCE(let_new_at, '') != ''`, providerID)
}

// letNewProviderPendingForHost reports whether host belongs to a
// LET-new provider whose dedicated reminder has not fired in the
// last 24h. The generic browser-session reminder stays silent
// for such hosts; the dedicated one carries merchant context.
func letNewProviderPendingForHost(host string) bool {
	if db == nil || host == "" {
		return false
	}
	rows, err := db.Query(`SELECT p.buy_url, COALESCE(pr.let_block_notified_at, '')
		FROM products p JOIN providers pr ON pr.id = p.provider_id
		WHERE COALESCE(pr.let_new_at, '') != '' AND COALESCE(p.buy_url, '') != ''`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var buyURL, notifiedAt string
		if err := rows.Scan(&buyURL, &notifiedAt); err != nil {
			continue
		}
		if notifiedWithin24h(notifiedAt) {
			continue
		}
		if h := hostOf(buyURL); h != "" && (h == host ||
			strings.HasSuffix(h, "."+host) || strings.HasSuffix(host, "."+h)) {
			return true
		}
	}
	return false
}
