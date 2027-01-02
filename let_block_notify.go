package main

// Blocked-probe admin reminder for every merchant (Lang
// 2027-01-02: 「letbot推送新添加的商家探针被拦截，邮件/TG提醒
// 站长」, then widened: 「所有商家探针被拦截都消息提醒」).
// When any product's probe is intercepted (Cloudflare challenge /
// need_verify / need_login / 403·429·503), remind the admin by
// email + Telegram with merchant/product context so they can pass
// the human verification once in the browser-session window — no
// merchant account needed. The wording names the source:
// LET新商家 (just auto-created by the LET feed) vs 已有商家.
//
// Throttle is shared with the generic browser-session reminder:
// one reminder per merchant/domain per 24h total. The generic
// session reminder stays silent for hosts that map to an enabled
// provider (this dedicated one fires from applyStockProbe and
// stamps both throttles); domains with no provider mapping keep
// the generic reminder. A successful probe verdict clears the
// throttle (and the LET-new mark), so a merchant verified once
// and blocked again is reminded again without waiting 24h.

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

// maybeNotifyProviderBlocked fires the dedicated reminder when a
// product's probe was intercepted. Every merchant qualifies;
// isLET + the LET-new mark only pick the source wording. Returns
// true when a reminder was sent.
func maybeNotifyProviderBlocked(p *productJSON, buyURL, status string, isLET bool) bool {
	if db == nil || p == nil || (status != "need_verify" && status != "need_login") {
		return false
	}
	if isNonOrderURL(buyURL) {
		return false // BGP/LG 类不提醒、不建会话
	}
	// The blocked merchant belongs in the session list too:
	// auto-create (first enabled exit, verify URL = blocked buy
	// link) unless one exists or the admin disabled it.
	if buyURL != "" {
		ensureBrowserSessionForURL(buyURL)
	}
	var providerName, letNewAt, notifiedAt string
	err := db.QueryRow(`SELECT name, COALESCE(let_new_at, ''),
		COALESCE(NULLIF(block_notified_at, ''), let_block_notified_at, '')
		FROM providers WHERE id = ?`, p.ProviderID).Scan(&providerName, &letNewAt, &notifiedAt)
	if err != nil {
		return false
	}
	if notifiedWithin24h(notifiedAt) {
		return false
	}
	// Shared throttle with the generic browser-session reminder:
	// if that already reminded for this domain within 24h, do not
	// send a second one; stamp ours so the next window aligns.
	if s := browserSessionForHost(buyURL); s != nil {
		if _, sessNotified, err := getBrowserSession(s.ID); err == nil && notifiedWithin24h(sessNotified) {
			_, _ = db.Exec(`UPDATE providers SET block_notified_at = ? WHERE id = ?`, sessNotified, p.ProviderID)
			return false
		}
	}
	source := "已有商家"
	if letNewAt != "" {
		source = "LET新商家"
	} else if isLET {
		source = "LET商家"
	}
	host := hostOf(buyURL)
	what := "手动过一次人机验证（不需要商家账号密码）"
	statusLabel := "需验证（探针被拦截）"
	if status == "need_login" {
		what = "手动登录一次（该页面要求账号）"
		statusLabel = "需登录（探针被拦截）"
	}
	text := fmt.Sprintf("⚠️ NodeAtlas 商家探针被拦截：%s %s，产品「%s」，购买域名 %s，状态 %s。\n请到后台 → 出口管理 → 商家浏览器会话 → 验证窗口，%s，完成后点「结束验证」，探针会自动恢复。\n购买链接：%s",
		source, providerName, p.Name, host, statusLabel, what, buyURL)
	// Stamp both throttles before sending so a slow/failed send
	// cannot double-fire from the next probe lane.
	_, _ = db.Exec(`UPDATE providers SET block_notified_at = datetime('now') WHERE id = ?`, p.ProviderID)
	if s := browserSessionForHost(buyURL); s != nil {
		_, _ = db.Exec(`UPDATE browser_sessions SET last_notified_at = datetime('now') WHERE id = ?`, s.ID)
	}
	letBlockNotifySend("NodeAtlas 商家探针被拦截: "+providerName, text)
	return true
}

// clearProviderBlockMark ends the blocked state after a
// successful probe verdict: LET-new mark and reminder throttle
// both clear, so a later re-block reminds again immediately.
func clearProviderBlockMark(providerID int64) {
	if db == nil {
		return
	}
	_, _ = db.Exec(`UPDATE providers SET let_new_at = NULL,
		let_block_notified_at = NULL, block_notified_at = NULL
		WHERE id = ?`, providerID)
	// Shared throttle: clear the session stamp too, or a merchant
	// verified once and blocked again stays silent for 24h.
	rows, err := db.Query(`SELECT COALESCE(buy_url, '') FROM products
		WHERE provider_id = ? AND COALESCE(buy_url, '') != ''`, providerID)
	if err != nil {
		return
	}
	var buys []string
	for rows.Next() {
		var buy string
		if err := rows.Scan(&buy); err == nil {
			buys = append(buys, buy)
		}
	}
	rows.Close()
	for _, buy := range buys {
		if s := browserSessionForHost(buy); s != nil {
			_, _ = db.Exec(`UPDATE browser_sessions SET last_notified_at = NULL WHERE id = ?`, s.ID)
		}
	}
}

// providerOwnsHost reports whether host maps to a buy link of an
// enabled provider. The generic browser-session reminder stays
// silent for such hosts — the dedicated per-merchant reminder
// (applyStockProbe, same 24h throttle) owns them, so the admin
// gets one message with merchant context, not two.
func providerOwnsHost(host string) bool {
	if db == nil || host == "" {
		return false
	}
	rows, err := db.Query(`SELECT p.buy_url FROM products p
		JOIN providers pr ON pr.id = p.provider_id
		WHERE COALESCE(pr.enabled, 1) = 1 AND COALESCE(p.buy_url, '') != ''`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var buyURL string
		if err := rows.Scan(&buyURL); err != nil {
			continue
		}
		if h := hostOf(buyURL); h != "" && (h == host ||
			strings.HasSuffix(h, "."+host) || strings.HasSuffix(host, "."+h)) {
			return true
		}
	}
	return false
}
