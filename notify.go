// Subscription notifications: Telegram (Bot API) + email (SMTP).
// Telegram can only message a chat id, not a username. When a user gives a
// Telegram username, we record the notification as `pending_link` until the
// user messages the bot once; then the bot's getUpdates resolves the username
// to a chat id and later notifications go through.
//
// Delivery is idempotent: every (user, product, channel) has a row in
// notification_dedup (created here, IF NOT EXISTS — the notifications
// table itself is only an append-only outcome log with no dedup key).
// A send must atomically claim that row first, a successful send
// suppresses repeats for the cooldown window, and failed/pending rows
// are retried by retryPendingNotifications (called from stockCycle)
// with backoff and an attempt cap, so a flapping stock probe or a
// transient SMTP failure neither spams nor silently drops alerts.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

const (
	// notifyCooldownMinutes: after a successful send, the same
	// user/product/channel is not notified again within this window,
	// however often the stock flips.
	notifyCooldownMinutes = 60
	// notifyRetryBackoffMinutes: minimum gap before a failed send is
	// retried.
	notifyRetryBackoffMinutes = 10
	// notifyMaxAttempts caps retries of a failing send (pending_*
	// rows are exempt: they wait for config/link, however long).
	notifyMaxAttempts = 5
	// notifySendingStaleMinutes: a row stuck in "sending" longer than
	// this (crash mid-send) becomes retryable again.
	notifySendingStaleMinutes = 15
	// notifyRetryBatch caps one retry pass so a huge backlog cannot
	// stall the stock cycle.
	notifyRetryBatch = 20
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
		if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && p >= 1 && p <= 65535 {
			port = p
		}
	}
	secure := strings.ToLower(strings.TrimSpace(envOrSetting("SMTP_SECURE", "smtp_secure", "false")))
	return &smtpCfg{
		Host:   host,
		Port:   port,
		Secure: secure == "true" || secure == "1" || secure == "yes",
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
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data); err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram %s: HTTP %d", method, resp.StatusCode)
	}
	return data, nil
}

func resolveTgChatID(username string) string {
	token := tgToken()
	username = strings.TrimSpace(username)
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
	if token == "" {
		return errors.New("Telegram Bot Token not configured")
	}
	if strings.TrimSpace(chatID) == "" {
		return errors.New("telegram chat id empty")
	}
	body, err := json.Marshal(map[string]any{"chat_id": chatID, "text": text})
	if err != nil {
		return err
	}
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
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&data)
	if resp.StatusCode != http.StatusOK || data["ok"] != true {
		desc, _ := data["description"].(string)
		if desc == "" {
			desc = fmt.Sprintf("Telegram send failed (HTTP %d)", resp.StatusCode)
		}
		return errors.New(desc)
	}
	return nil
}

// sanitizeHeader strips CR/LF so a product name or address can never
// inject extra SMTP headers.
func sanitizeHeader(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(s))
}

func sendEmail(to, subject, text string) error {
	cfg := smtpConfig()
	if cfg == nil {
		return errors.New("SMTP not configured")
	}
	to = sanitizeHeader(to)
	if to == "" {
		return errors.New("email recipient empty")
	}
	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	// Whole-session deadline: dial, TLS handshake, auth and DATA all
	// share one budget, so a hung SMTP server cannot stall the stock
	// cycle (previously smtp.Dial/tls.Dial had no timeout at all).
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var conn net.Conn
	var err error
	if cfg.Secure {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr,
			&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12})
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	if err := conn.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		conn.Close()
		return err
	}
	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer client.Close()
	if !cfg.Secure {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(&tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}); err != nil {
				return err
			}
		}
	}
	if cfg.User != "" {
		if err := client.Auth(smtp.PlainAuth("", cfg.User, cfg.Pass, cfg.Host)); err != nil {
			return err
		}
	}
	if err := client.Mail(sanitizeHeader(cfg.From)); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	msg := "From: " + sanitizeHeader(cfg.From) + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + sanitizeHeader(subject) + "\r\n" +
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

// ensureNotifyDedupTable creates the dedup/cooldown state table. It
// lives in notify.go (not db.go's schema) and is idempotent; the FK
// cascades clean rows up when a user/product is deleted.
func ensureNotifyDedupTable() error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS notification_dedup (
		dedup_key TEXT PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
		channel TEXT NOT NULL,
		status TEXT NOT NULL,
		message TEXT NOT NULL DEFAULT '',
		attempts INTEGER NOT NULL DEFAULT 0,
		last_attempt_at TEXT,
		created_at TEXT DEFAULT (datetime('now')),
		updated_at TEXT DEFAULT (datetime('now'))
	)`); err != nil {
		return err
	}
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_notification_dedup_status
		ON notification_dedup(status, updated_at)`)
	return err
}

func notifyDedupKey(userID, productID int64, channel string) string {
	return fmt.Sprintf("%d:%d:%s", userID, productID, channel)
}

// recordNotification appends one outcome to the notifications log.
// Failures are logged, never silently dropped.
func recordNotification(userID, productID int64, channel, status, message string) {
	if _, err := db.Exec(`INSERT INTO notifications(user_id, product_id, channel, status, message)
		VALUES (?, ?, ?, ?, ?)`, userID, productID, channel, status, message); err != nil {
		log.Printf("notify: record %s/%s for user %d product %d: %v", channel, status, userID, productID, err)
	}
}

func buildNotifyText(product *productJSON) string {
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
	return fmt.Sprintf("✅ Back in stock: %s (%s)\n%s CPU · %s RAM · %s\n%s",
		product.Name, providerName, cpuStr, ramStr, priceStr, productURL)
}

// deliverNotification sends (or parks) one channel's notification
// under the dedup/cooldown rules and returns its outcome. Status is
// one of sent / failed / pending_config / pending_link / duplicate
// (suppressed by cooldown, an in-flight claim, or retry backoff).
func deliverNotification(user *userRow, product *productJSON, channel, text string) notifyOutcome {
	key := notifyDedupKey(user.ID, product.ID, channel)

	// Resolve deliverability first: a channel that cannot send yet
	// parks as pending_* without consuming a send attempt.
	pendingStatus, pendingMsg := "", ""
	var send func() error
	switch channel {
	case "telegram":
		username := ""
		if user.TelegramUsername != nil {
			username = strings.TrimSpace(*user.TelegramUsername)
		}
		chatID := ""
		if user.TgChatID != nil {
			chatID = strings.TrimSpace(*user.TgChatID)
		}
		if tgToken() == "" {
			pendingStatus, pendingMsg = "pending_config", "Telegram Bot Token not configured."
		} else {
			if chatID == "" && username != "" {
				chatID = resolveTgChatID(username)
				if chatID != "" {
					if _, err := db.Exec(`UPDATE users SET tg_chat_id = ? WHERE id = ?`, chatID, user.ID); err != nil {
						log.Printf("notify: store tg_chat_id for user %d: %v", user.ID, err)
					} else {
						user.TgChatID = &chatID
					}
				}
			}
			if chatID == "" {
				pendingStatus = "pending_link"
				pendingMsg = fmt.Sprintf("Please message the bot once so it can reach @%s.", strings.TrimPrefix(username, "@"))
			} else {
				send = func() error { return sendTelegram(chatID, text) }
			}
		}
	case "email":
		if smtpConfig() == nil {
			pendingStatus, pendingMsg = "pending_config", "SMTP not configured."
		} else {
			send = func() error { return sendEmail(user.Email, "Back in stock: "+product.Name, text) }
		}
	default:
		return notifyOutcome{channel, "failed"}
	}

	if pendingStatus != "" {
		// Park it for retryPendingNotifications. A recent successful
		// send still wins: never overwrite "sent" inside the cooldown.
		var prior string
		var recentSent int
		err := db.QueryRow(`SELECT status,
			(status = 'sent' AND updated_at > datetime('now', ?)) FROM notification_dedup WHERE dedup_key = ?`,
			"-"+strconv.Itoa(notifyCooldownMinutes)+" minutes", key).Scan(&prior, &recentSent)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.Printf("notify: dedup lookup %s: %v", key, err)
		}
		if recentSent != 0 {
			return notifyOutcome{channel, "duplicate"}
		}
		if _, err := db.Exec(`INSERT INTO notification_dedup(dedup_key, user_id, product_id, channel, status, message)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(dedup_key) DO UPDATE SET status = excluded.status,
				message = excluded.message, updated_at = datetime('now')`,
			key, user.ID, product.ID, channel, pendingStatus, text); err != nil {
			log.Printf("notify: park %s: %v", key, err)
		}
		// Only log a transition into this pending state, so every
		// stock cycle does not append another identical row.
		if prior != pendingStatus {
			recordNotification(user.ID, product.ID, channel, pendingStatus, pendingMsg)
		}
		return notifyOutcome{channel, pendingStatus}
	}

	// Deliverable: claim the dedup row atomically before sending.
	// Exactly one concurrent caller wins the claim; everyone else sees
	// "duplicate". The claim also enforces cooldown (sent), retry
	// backoff + attempt cap (failed) and stale-claim recovery.
	if _, err := db.Exec(`INSERT OR IGNORE INTO notification_dedup(dedup_key, user_id, product_id, channel, status, message)
		VALUES (?, ?, ?, ?, 'pending', ?)`, key, user.ID, product.ID, channel, text); err != nil {
		log.Printf("notify: dedup insert %s: %v", key, err)
		recordNotification(user.ID, product.ID, channel, "failed", err.Error())
		return notifyOutcome{channel, "failed"}
	}
	res, err := db.Exec(`UPDATE notification_dedup SET
			status = 'sending',
			attempts = CASE WHEN status = 'sent' THEN 1 ELSE attempts + 1 END,
			last_attempt_at = datetime('now'),
			message = ?,
			updated_at = datetime('now')
		WHERE dedup_key = ? AND (
			status IN ('pending', 'pending_config', 'pending_link')
			OR (status = 'failed' AND attempts < ? AND
				(last_attempt_at IS NULL OR last_attempt_at <= datetime('now', ?)))
			OR (status = 'sending' AND
				(last_attempt_at IS NULL OR last_attempt_at <= datetime('now', ?)))
			OR (status = 'sent' AND updated_at <= datetime('now', ?))
		)`, text, key, notifyMaxAttempts,
		"-"+strconv.Itoa(notifyRetryBackoffMinutes)+" minutes",
		"-"+strconv.Itoa(notifySendingStaleMinutes)+" minutes",
		"-"+strconv.Itoa(notifyCooldownMinutes)+" minutes")
	if err != nil {
		log.Printf("notify: dedup claim %s: %v", key, err)
		recordNotification(user.ID, product.ID, channel, "failed", err.Error())
		return notifyOutcome{channel, "failed"}
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		// Suppressed. Refresh the parked message so a later retry
		// sends the freshest text, then report the duplicate.
		if _, err := db.Exec(`UPDATE notification_dedup SET message = ?
			WHERE dedup_key = ? AND status IN ('failed', 'pending', 'pending_config', 'pending_link')`,
			text, key); err != nil {
			log.Printf("notify: refresh parked message %s: %v", key, err)
		}
		return notifyOutcome{channel, "duplicate"}
	}

	sendErr := send()
	status, recordMsg := "sent", text
	if sendErr != nil {
		status, recordMsg = "failed", sendErr.Error()
	}
	if _, err := db.Exec(`UPDATE notification_dedup SET status = ?, message = ?, updated_at = datetime('now')
		WHERE dedup_key = ?`, status, text, key); err != nil {
		log.Printf("notify: dedup finalize %s: %v", key, err)
	}
	recordNotification(user.ID, product.ID, channel, status, recordMsg)
	return notifyOutcome{channel, status}
}

// notifySubscriber notifies one subscriber that a product is back in stock.
// Returns a list of {channel, status} outcomes (also stored in notifications).
func notifySubscriber(user *userRow, product *productJSON) []notifyOutcome {
	outcomes := []notifyOutcome{}
	if user == nil || product == nil {
		return outcomes
	}
	if err := ensureNotifyDedupTable(); err != nil {
		// Without the dedup table we cannot guarantee idempotency;
		// fail closed instead of risking duplicate sends.
		log.Printf("notify: ensure dedup table: %v", err)
		if user.TelegramUsername != nil && strings.TrimSpace(*user.TelegramUsername) != "" {
			recordNotification(user.ID, product.ID, "telegram", "failed", err.Error())
			outcomes = append(outcomes, notifyOutcome{"telegram", "failed"})
		}
		if strings.TrimSpace(user.Email) != "" {
			recordNotification(user.ID, product.ID, "email", "failed", err.Error())
			outcomes = append(outcomes, notifyOutcome{"email", "failed"})
		}
		return outcomes
	}
	text := buildNotifyText(product)
	if user.TelegramUsername != nil && strings.TrimSpace(*user.TelegramUsername) != "" {
		outcomes = append(outcomes, deliverNotification(user, product, "telegram", text))
	}
	if strings.TrimSpace(user.Email) != "" {
		outcomes = append(outcomes, deliverNotification(user, product, "email", text))
	}
	return outcomes
}

// loadProductForNotify fetches a product with its provider name for a
// retried notification.
func loadProductForNotify(productID int64) (*productJSON, error) {
	rows, err := db.Query(`SELECT `+productCols+`, pr.name AS provider_name FROM products p
		LEFT JOIN providers pr ON pr.id = p.provider_id WHERE p.id = ?`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, sql.ErrNoRows
	}
	return scanProductRowJoined(rows, 1)
}

// retryPendingNotifications re-attempts parked notifications: failed
// sends past their backoff (up to the attempt cap), pending_config /
// pending_link rows whose blocker may have cleared, and stale
// "sending" claims. Called from stockCycle; returns how many were
// newly sent. Rows whose user/product vanished are dropped.
func retryPendingNotifications() int {
	if err := ensureNotifyDedupTable(); err != nil {
		log.Printf("notify: ensure dedup table: %v", err)
		return 0
	}
	rows, err := db.Query(`SELECT dedup_key, user_id, product_id, channel, message
		FROM notification_dedup
		WHERE status IN ('pending', 'pending_config', 'pending_link')
			OR (status = 'failed' AND attempts < ? AND
				(last_attempt_at IS NULL OR last_attempt_at <= datetime('now', ?)))
			OR (status = 'sending' AND
				(last_attempt_at IS NULL OR last_attempt_at <= datetime('now', ?)))
		ORDER BY updated_at, dedup_key LIMIT ?`,
		notifyMaxAttempts,
		"-"+strconv.Itoa(notifyRetryBackoffMinutes)+" minutes",
		"-"+strconv.Itoa(notifySendingStaleMinutes)+" minutes",
		notifyRetryBatch)
	if err != nil {
		log.Printf("notify: retry query: %v", err)
		return 0
	}
	type pending struct {
		key       string
		userID    int64
		productID int64
		channel   string
		message   string
	}
	var batch []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.key, &p.userID, &p.productID, &p.channel, &p.message); err != nil {
			log.Printf("notify: retry scan: %v", err)
			continue
		}
		batch = append(batch, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("notify: retry rows: %v", err)
	}
	rows.Close()

	sent := 0
	for _, p := range batch {
		if p.channel != "telegram" && p.channel != "email" {
			if _, err := db.Exec(`DELETE FROM notification_dedup WHERE dedup_key = ?`, p.key); err != nil {
				log.Printf("notify: drop unknown-channel dedup %s: %v", p.key, err)
			}
			continue
		}
		user, err := getUserByID(p.userID)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := db.Exec(`DELETE FROM notification_dedup WHERE dedup_key = ?`, p.key); err != nil {
				log.Printf("notify: drop orphan dedup %s: %v", p.key, err)
			}
			continue
		}
		if err != nil {
			log.Printf("notify: retry load user %d: %v", p.userID, err)
			continue
		}
		product, err := loadProductForNotify(p.productID)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := db.Exec(`DELETE FROM notification_dedup WHERE dedup_key = ?`, p.key); err != nil {
				log.Printf("notify: drop orphan dedup %s: %v", p.key, err)
			}
			continue
		}
		if err != nil {
			log.Printf("notify: retry load product %d: %v", p.productID, err)
			continue
		}
		// A channel the user has since removed (email cleared,
		// telegram unbound) must not be retried forever.
		if p.channel == "email" && strings.TrimSpace(user.Email) == "" {
			continue
		}
		if p.channel == "telegram" &&
			(user.TelegramUsername == nil || strings.TrimSpace(*user.TelegramUsername) == "") &&
			(user.TgChatID == nil || strings.TrimSpace(*user.TgChatID) == "") {
			continue
		}
		text := p.message
		if strings.TrimSpace(text) == "" {
			text = buildNotifyText(product)
		}
		if outcome := deliverNotification(user, product, p.channel, text); outcome.Status == "sent" {
			sent++
		}
	}
	return sent
}
