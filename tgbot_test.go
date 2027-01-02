package main

import (
	"strings"
	"testing"
	"time"
)

func TestTgBotCommands(t *testing.T) {
	openTestDB(t)
	var sent []string
	orig := tgSendFunc
	tgSendFunc = func(chatID, text string) error { sent = append(sent, text); return nil }
	defer func() { tgSendFunc = orig }()

	now := time.Now().Unix()
	handleTgBotMessage("111", "alice", "/start", now)
	handleTgBotMessage("111", "alice", "/help", now)
	handleTgBotMessage("111", "alice", "/subs", now)
	if len(sent) != 3 || !strings.Contains(sent[0], "还没有绑定") ||
		!strings.Contains(sent[1], "/deals") || !strings.Contains(sent[2], "还没有绑定") {
		t.Fatalf("unbound replies: %q", sent)
	}
	// Help order: start, deals, hot, subs, help, unbind.
	idx := []int{strings.Index(sent[1], "/start"), strings.Index(sent[1], "/deals"),
		strings.Index(sent[1], "/hot"), strings.Index(sent[1], "/subs"),
		strings.Index(sent[1], "/help"), strings.Index(sent[1], "/unbind")}
	for i := 1; i < len(idx); i++ {
		if idx[i] <= idx[i-1] {
			t.Fatalf("help order wrong: %v", idx)
		}
	}

	// Bound user with a subscription; deals/hot from seeded catalog.
	userID, _ := createBindTestUser(t, "bot@example.com")
	if _, err := db.Exec(`UPDATE users SET tg_chat_id='222', tg_bound=1, telegram_username='bob' WHERE id=?`, userID); err != nil {
		t.Fatal(err)
	}
	var productID int64
	if err := db.QueryRow(`SELECT id FROM products ORDER BY hot_score DESC LIMIT 1`).Scan(&productID); err != nil {
		t.Skip("no seeded products")
	}
	if _, err := db.Exec(`INSERT INTO subscriptions(user_id, product_id) VALUES (?,?)`, userID, productID); err != nil {
		t.Fatal(err)
	}
	sent = nil
	handleTgBotMessage("222", "bob", "/start", now)
	handleTgBotMessage("222", "bob", "/subs", now)
	handleTgBotMessage("222", "bob", "/deals", now)
	handleTgBotMessage("222", "bob", "/hot", now)
	if !strings.Contains(sent[0], "已绑定") || !strings.Contains(sent[1], "我的订阅") ||
		!strings.Contains(sent[2], "最新优惠") || !strings.Contains(sent[3], "热门商品") {
		t.Fatalf("bound replies: %q", sent)
	}
	handleTgBotMessage("222", "bob", "/unbind", now)
	if u := tgUserByChatID("222"); u != nil {
		t.Fatalf("still bound after /unbind: %+v", u)
	}
	if !strings.Contains(sent[len(sent)-1], "已解绑") {
		t.Fatalf("unbind reply: %q", sent[len(sent)-1])
	}
}

func TestTgBotProofCodeSeen(t *testing.T) {
	openTestDB(t)
	var sent []string
	orig := tgSendFunc
	tgSendFunc = func(chatID, text string) error { sent = append(sent, text); return nil }
	defer func() { tgSendFunc = orig }()
	code, _, err := issueTgProofCode(nil, "login", false)
	if err != nil {
		t.Fatal(err)
	}
	handleTgBotMessage("333", "carol", code, time.Now().Unix()+1)
	if len(sent) != 1 || !strings.Contains(sent[0], "登录码已收到") {
		t.Fatalf("proof reply: %q", sent)
	}
	chatID, username := findTgProofMessage(code, time.Now().Unix()-10)
	if chatID != "333" || username != "carol" {
		t.Fatalf("findTgProofMessage = %q %q", chatID, username)
	}
	handleTgBotMessage("333", "carol", "ZZZZZZZZZZZZ", time.Now().Unix()+1)
	if !strings.Contains(sent[1], "无效或已过期") {
		t.Fatalf("bad code reply: %q", sent[1])
	}
}

func TestNotifyChannelChoice(t *testing.T) {
	openTestDB(t)
	userID, _ := createBindTestUser(t, "chan@example.com")
	if !notifyChannelAllows(userID, "email") || !notifyChannelAllows(userID, "telegram") {
		t.Fatal("default should allow both")
	}
	_, _ = db.Exec(`UPDATE users SET notify_channel='telegram' WHERE id=?`, userID)
	if notifyChannelAllows(userID, "email") || !notifyChannelAllows(userID, "telegram") {
		t.Fatal("telegram-only choice not respected")
	}
	_, _ = db.Exec(`UPDATE users SET notify_channel='email' WHERE id=?`, userID)
	if !notifyChannelAllows(userID, "email") || notifyChannelAllows(userID, "telegram") {
		t.Fatal("email-only choice not respected")
	}
}
