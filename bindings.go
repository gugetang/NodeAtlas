// Account login-method bindings: Google / Telegram.
//
// Binding and unbinding both require a 6-digit code emailed to the user's
// verified email (5 min TTL, single-use, 5 wrong attempts locks that
// attempt). A Google/TG identity can be bound to at most one site account
// at a time: google_id is UNIQUE, and TG binds are checked transactionally
// (tg_chat_id alone is not a binding — notifications resolve and store it
// too — so an explicit tg_bound flag marks a TG *login* binding and old
// rows default to unbound). Unbinding records the identity in
// unbound_logins, so it cannot log in again until re-bound; never-bound
// identities have no row, so their login behaviour is unchanged.
//
// Telegram uses the existing Bot API (getUpdates), not the Login Widget:
// the user sends a proof code to the bot, and the server matches it in
// getUpdates. No new login-provider dependency is introduced.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// bindCodeTTL is how long a bind/unbind email code stays valid.
const bindCodeTTL = 5 * time.Minute

// bindCodeMaxAttempts is how many wrong codes lock the current attempt;
// the user must request a fresh code afterwards.
const bindCodeMaxAttempts = 5

// Test seams: overridden in bindings_test.go so the flows can be verified
// without real Google/Telegram accounts. Production code never sets them.
var verifyGoogleTokenFunc = verifyGoogleToken
var fetchTgUpdatesFunc = fetchTgUpdates
var sendBindMailFunc = sendEmail

// tgGetFunc is the Telegram Bot API seam (getMe / getUpdates). Tests stub
// it; production code calls the real Bot API.
var tgGetFunc = tgGet

// tgUpdateOffset is the next getUpdates offset: updates are consumed
// (offset = last update_id + 1) so a proof message is seen once and
// cannot be replayed from the bot's recent history.
var (
	tgOffsetMu     sync.Mutex
	tgUpdateOffset int64
)

func fetchTgUpdates() (map[string]any, error) {
	token := tgToken()
	if token == "" {
		return nil, errors.New("telegram_not_configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tgOffsetMu.Lock()
	offset := tgUpdateOffset
	tgOffsetMu.Unlock()
	method := "getUpdates?limit=100"
	if offset > 0 {
		method = fmt.Sprintf("getUpdates?limit=100&offset=%d", offset)
	}
	data, err := tgGetFunc(ctx, token, method)
	if err == nil && data != nil {
		if results, ok := data["result"].([]any); ok {
			var maxID int64
			for _, item := range results {
				upd, _ := item.(map[string]any)
				if upd == nil {
					continue
				}
				if id, ok := upd["update_id"].(float64); ok && int64(id) > maxID {
					maxID = int64(id)
				}
			}
			if maxID > 0 {
				tgOffsetMu.Lock()
				if maxID+1 > tgUpdateOffset {
					tgUpdateOffset = maxID + 1
				}
				tgOffsetMu.Unlock()
			}
		}
	}
	return data, err
}

func randomBindCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()+100000), nil
}

func validBindProvider(p string) bool { return p == "google" || p == "telegram" }
func validBindAction(a string) bool   { return a == "bind" || a == "unbind" }

// isTgBound reports whether the user has an explicit TG login binding.
// (tg_chat_id alone does not count: notifications store it too.)
func isTgBound(userID int64) bool {
	var n int
	_ = db.QueryRow(`SELECT tg_bound FROM users WHERE id = ?`, userID).Scan(&n)
	return n != 0
}

func providerBound(u *userRow, provider string) bool {
	if provider == "google" {
		return u.GoogleID != nil && *u.GoogleID != ""
	}
	return isTgBound(u.ID)
}

// isLoginUnbound reports whether the identity was explicitly unbound by
// its owner (and not re-bound since).
func isLoginUnbound(provider, providerID string) bool {
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM unbound_logins WHERE provider = ? AND provider_id = ?`, provider, providerID).Scan(&n)
	return n > 0
}

func recordBindEvent(userID int64, provider, action, result, detail string) {
	_, _ = db.Exec(`INSERT INTO bind_events(user_id, provider, action, result, detail) VALUES (?, ?, ?, ?, ?)`,
		userID, provider, action, result, detail)
}

// sendBindCode issues a fresh email code for a bind/unbind step,
// invalidating any earlier unused code for the same scope.
// bindCodeResendInterval: minimum gap between bind/unbind codes for one
// scope, counted from creation so locking a code cannot be bypassed by
// instantly requesting a fresh one.
const bindCodeResendInterval = 60 * time.Second

func sendBindCode(u *userRow, provider, action string) error {
	if u.EmailVerified == 0 {
		return errors.New("email_not_verified")
	}
	if smtpConfig() == nil {
		return errors.New("email_not_configured")
	}
	var recent int
	_ = db.QueryRow(`SELECT COUNT(*) FROM bind_codes
		WHERE user_id = ? AND provider = ? AND action = ?
		AND datetime(created_at) > datetime('now', ?)`,
		u.ID, provider, action, fmt.Sprintf("-%d seconds", int(bindCodeResendInterval.Seconds()))).Scan(&recent)
	if recent > 0 {
		return errors.New("code_too_frequent")
	}
	code, err := randomBindCode()
	if err != nil {
		return err
	}
	_, _ = db.Exec(`UPDATE bind_codes SET used = 1 WHERE user_id = ? AND provider = ? AND action = ? AND used = 0`,
		u.ID, provider, action)
	if _, err := db.Exec(`INSERT INTO bind_codes(user_id, provider, action, code, expires_at)
		VALUES (?, ?, ?, ?, datetime('now', ?))`,
		u.ID, provider, action, code, fmt.Sprintf("+%d minutes", int(bindCodeTTL.Minutes()))); err != nil {
		return err
	}
	siteName := getSetting("site_name", "ServerNavigation")
	verb := "绑定"
	if action == "unbind" {
		verb = "解绑"
	}
	name := map[string]string{"google": "谷歌", "telegram": "Telegram"}[provider]
	subject := fmt.Sprintf("[%s] %s%s验证码", siteName, verb, name)
	text := fmt.Sprintf("您的%s%s验证码是：%s\n\n该验证码 5 分钟内有效，仅可使用一次，连续输错 5 次后需重新发送，请勿泄露给他人。\n如果这不是您的操作，请忽略本邮件。", verb, name, code)
	return sendBindMailFunc(u.Email, subject, text)
}

// verifyBindCode checks the latest unused code for the scope.
// Returns "ok"|"invalid_code"|"code_expired"|"code_locked". Consumption
// and attempt counting are conditional UPDATEs checked via
// RowsAffected, so concurrent guesses cannot exceed the cap or replay.
func verifyBindCode(userID int64, provider, action, code string) string {
	var id int64
	var stored, expires string
	var attempts int
	err := db.QueryRow(`SELECT id, code, expires_at, attempts FROM bind_codes
		WHERE user_id = ? AND provider = ? AND action = ? AND used = 0 ORDER BY id DESC LIMIT 1`,
		userID, provider, action).Scan(&id, &stored, &expires, &attempts)
	if err != nil {
		return "invalid_code"
	}
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired != 0 {
		_, _ = db.Exec(`UPDATE bind_codes SET used = 1 WHERE id = ? AND used = 0`, id)
		return "code_expired"
	}
	if attempts >= bindCodeMaxAttempts {
		_, _ = db.Exec(`UPDATE bind_codes SET used = 1 WHERE id = ? AND used = 0`, id)
		return "code_locked"
	}
	if stored != strings.TrimSpace(code) {
		res, err := db.Exec(`UPDATE bind_codes SET attempts = attempts + 1
			WHERE id = ? AND used = 0 AND attempts < ?`, id, bindCodeMaxAttempts)
		if err != nil {
			return "invalid_code"
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "code_locked"
		}
		if attempts+1 >= bindCodeMaxAttempts {
			_, _ = db.Exec(`UPDATE bind_codes SET used = 1 WHERE id = ? AND used = 0`, id)
			return "code_locked"
		}
		return "invalid_code"
	}
	res, err := db.Exec(`UPDATE bind_codes SET used = 1
		WHERE id = ? AND used = 0 AND attempts < ? AND datetime(expires_at) > datetime('now')`,
		id, bindCodeMaxAttempts)
	if err != nil {
		return "invalid_code"
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "invalid_code"
	}
	return "ok"
}

// bindCodeError maps a verifyBindCode result to its HTTP error code.
func bindCodeError(w http.ResponseWriter, res string) bool {
	switch res {
	case "ok":
		return false
	case "code_expired":
		writeErr(w, http.StatusBadRequest, "code_expired")
	case "code_locked":
		writeErr(w, http.StatusBadRequest, "code_locked")
	default:
		writeErr(w, http.StatusBadRequest, "invalid_code")
	}
	return true
}

func botUsername() string {
	if tgToken() == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, err := tgGetFunc(ctx, tgToken(), "getMe")
	if err != nil || data["ok"] != true {
		return ""
	}
	res, _ := data["result"].(map[string]any)
	name, _ := res["username"].(string)
	return name
}

// ---- status / code ----

func handleBindCode(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	provider := bodyStr(b, "provider")
	action := bodyStr(b, "action")
	if !validBindProvider(provider) || !validBindAction(action) {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	bound := providerBound(u, provider)
	if action == "bind" && bound {
		writeErr(w, http.StatusBadRequest, "already_bound")
		return
	}
	if action == "unbind" && !bound {
		writeErr(w, http.StatusBadRequest, "not_bound")
		return
	}
	if err := sendBindCode(u, provider, action); err != nil {
		switch err.Error() {
		case "code_too_frequent":
			writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		case "email_not_verified":
			writeErr(w, http.StatusForbidden, "email_not_verified")
		case "email_not_configured":
			writeErr(w, http.StatusServiceUnavailable, "email_not_configured")
		default:
			writeErr(w, http.StatusInternalServerError, "email_send_failed")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleBindingsStatus(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	// google_email is not part of userRow (see models.go); read it directly.
	var googleEmail string
	_ = db.QueryRow(`SELECT COALESCE(google_email, '') FROM users WHERE id = ?`, u.ID).Scan(&googleEmail)
	google := map[string]any{"bound": false}
	if u.GoogleID != nil && *u.GoogleID != "" {
		google["bound"] = true
		google["identifier"] = googleEmail
		if googleEmail == "" {
			google["identifier"] = *u.GoogleID
		}
	}
	telegram := map[string]any{"bound": false}
	if isTgBound(u.ID) && u.TgChatID != nil && *u.TgChatID != "" {
		telegram["bound"] = true
		if u.TelegramUsername != nil && *u.TelegramUsername != "" {
			telegram["identifier"] = "@" + strings.TrimPrefix(*u.TelegramUsername, "@")
		} else {
			telegram["identifier"] = "chat " + *u.TgChatID
		}
	}
	rows, _ := db.Query(`SELECT provider, action, result, detail, created_at FROM bind_events
		WHERE user_id = ? ORDER BY id DESC LIMIT 10`, u.ID)
	recent := []map[string]any{}
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var provider, action, result, detail, created string
			if err := rows.Scan(&provider, &action, &result, &detail, &created); err == nil {
				recent = append(recent, map[string]any{
					"provider": provider, "action": action, "result": result,
					"detail": detail, "created_at": created,
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"email": u.Email, "email_verified": u.EmailVerified != 0,
		"google": google, "telegram": telegram, "recent": recent,
	})
}

// ---- Google ----

func handleBindGoogle(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	credential := bodyStr(b, "credential")
	code := bodyStr(b, "code")
	if credential == "" || code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if u.GoogleID != nil && *u.GoogleID != "" {
		writeErr(w, http.StatusBadRequest, "already_bound")
		return
	}
	if bindCodeError(w, verifyBindCode(u.ID, "google", "bind", code)) {
		return
	}
	data, err := verifyGoogleTokenFunc(credential)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	email := strings.ToLower(data.Email)
	tx, err := db.Begin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer tx.Rollback()
	var otherID int64
	if err := tx.QueryRow(`SELECT id FROM users WHERE google_id = ?`, data.Sub).Scan(&otherID); err == nil && otherID != u.ID {
		// Roll back before the audit write: the pool has a single
		// connection and the open tx holds it.
		_ = tx.Rollback()
		recordBindEvent(u.ID, "google", "bind", "already_bound_other", email)
		writeErr(w, http.StatusConflict, "already_bound_other")
		return
	}
	if _, err := tx.Exec(`UPDATE users SET google_id = ?, google_email = ? WHERE id = ?`, data.Sub, email, u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if _, err := tx.Exec(`DELETE FROM unbound_logins WHERE provider = 'google' AND provider_id = ?`, data.Sub); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	recordBindEvent(u.ID, "google", "bind", "ok", email)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "google": map[string]any{"bound": true, "identifier": email}})
}

func handleUnbindGoogle(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	code := bodyStr(b, "code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if u.GoogleID == nil || *u.GoogleID == "" {
		writeErr(w, http.StatusBadRequest, "not_bound")
		return
	}
	if bindCodeError(w, verifyBindCode(u.ID, "google", "unbind", code)) {
		return
	}
	sub := *u.GoogleID
	if _, err := db.Exec(`UPDATE users SET google_id = NULL, google_email = NULL WHERE id = ?`, u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	_, _ = db.Exec(`INSERT OR REPLACE INTO unbound_logins(provider, provider_id, user_id) VALUES ('google', ?, ?)`, sub, u.ID)
	deleteOtherSessions(r, u.ID)
	recordBindEvent(u.ID, "google", "unbind", "ok", sub)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Telegram ----

// findTgProofMessage scans the bot's recent updates for a private
// message whose text is exactly the proof code, sent within the last
// 5 minutes. Returns the sender's chat id + username, or "" when the
// user has not sent the code to the bot yet.
func findTgProofMessage(code string) (chatID, username string) {
	data, err := fetchTgUpdatesFunc()
	if err != nil || data["ok"] != true {
		return "", ""
	}
	results, _ := data["result"].([]any)
	now := time.Now().Unix()
	for i := len(results) - 1; i >= 0; i-- {
		upd, _ := results[i].(map[string]any)
		if upd == nil {
			continue
		}
		msg, _ := upd["message"].(map[string]any)
		if msg == nil {
			continue
		}
		text, _ := msg["text"].(string)
		if strings.TrimSpace(text) != code {
			continue
		}
		if chat, ok := msg["chat"].(map[string]any); ok {
			if typ, _ := chat["type"].(string); typ != "" && typ != "private" {
				continue
			}
		}
		if date, ok := msg["date"].(float64); ok {
			if int64(date) < now-300 || int64(date) > now+60 {
				continue
			}
		}
		from, _ := msg["from"].(map[string]any)
		if from == nil {
			continue
		}
		switch id := from["id"].(type) {
		case float64:
			chatID = strconv.FormatInt(int64(id), 10)
		case string:
			chatID = id
		}
		username, _ = from["username"].(string)
		if chatID != "" {
			return chatID, username
		}
	}
	return "", ""
}

// consumeTgProofCode atomically marks a proof code used; false when it
// was already consumed (replay / concurrent confirm).
func consumeTgProofCode(id int64) bool {
	res, err := db.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE id = ? AND used = 0`, id)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

func handleBindTelegramStart(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	code := bodyStr(b, "code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if providerBound(u, "telegram") {
		writeErr(w, http.StatusBadRequest, "already_bound")
		return
	}
	if bindCodeError(w, verifyBindCode(u.ID, "telegram", "bind", code)) {
		return
	}
	if tgToken() == "" {
		writeErr(w, http.StatusServiceUnavailable, "telegram_not_configured")
		return
	}
	tgCode, err := randomBindCode()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	_, _ = db.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE user_id = ? AND purpose = 'bind' AND used = 0`, u.ID)
	if _, err := db.Exec(`INSERT INTO tg_proof_codes(user_id, purpose, code, expires_at)
		VALUES (?, 'bind', ?, datetime('now', ?))`,
		u.ID, tgCode, fmt.Sprintf("+%d minutes", int(bindCodeTTL.Minutes()))); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "tg_code": tgCode, "bot_username": botUsername(),
		"expires_in": int(bindCodeTTL.Seconds()),
	})
}

func handleBindTelegramConfirm(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	tgCode := strings.TrimSpace(bodyStr(b, "tg_code"))
	if tgCode == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if providerBound(u, "telegram") {
		writeErr(w, http.StatusBadRequest, "already_bound")
		return
	}
	var id int64
	var expires string
	err := db.QueryRow(`SELECT id, expires_at FROM tg_proof_codes
		WHERE user_id = ? AND purpose = 'bind' AND code = ? AND used = 0 ORDER BY id DESC LIMIT 1`,
		u.ID, tgCode).Scan(&id, &expires)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return
	}
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired != 0 {
		_, _ = db.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE id = ?`, id)
		writeErr(w, http.StatusBadRequest, "telegram_proof_expired")
		return
	}
	chatID, username := findTgProofMessage(tgCode)
	if chatID == "" {
		writeErr(w, http.StatusBadRequest, "telegram_proof_not_found")
		return
	}
	if !consumeTgProofCode(id) {
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return
	}
	tx, err := db.Begin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer tx.Rollback()
	var otherID int64
	var otherBound int
	if err := tx.QueryRow(`SELECT id, tg_bound FROM users WHERE tg_chat_id = ?`, chatID).Scan(&otherID, &otherBound); err == nil && otherBound != 0 && otherID != u.ID {
		// Roll back before the audit write: the pool has a single
		// connection and the open tx holds it.
		_ = tx.Rollback()
		recordBindEvent(u.ID, "telegram", "bind", "already_bound_other", chatID)
		writeErr(w, http.StatusConflict, "already_bound_other")
		return
	}
	if username != "" {
		if _, err := tx.Exec(`UPDATE users SET tg_chat_id = ?, tg_bound = 1, telegram_username = ? WHERE id = ?`, chatID, strings.TrimPrefix(username, "@"), u.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
	} else {
		if _, err := tx.Exec(`UPDATE users SET tg_chat_id = ?, tg_bound = 1 WHERE id = ?`, chatID, u.ID); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
	}
	if _, err := tx.Exec(`DELETE FROM unbound_logins WHERE provider = 'telegram' AND provider_id = ?`, chatID); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	identifier := "chat " + chatID
	if username != "" {
		identifier = "@" + strings.TrimPrefix(username, "@")
	}
	recordBindEvent(u.ID, "telegram", "bind", "ok", identifier)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "telegram": map[string]any{"bound": true, "identifier": identifier}})
}

func handleUnbindTelegram(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	code := bodyStr(b, "code")
	if code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if !providerBound(u, "telegram") {
		writeErr(w, http.StatusBadRequest, "not_bound")
		return
	}
	if bindCodeError(w, verifyBindCode(u.ID, "telegram", "unbind", code)) {
		return
	}
	chatID := ""
	if u.TgChatID != nil {
		chatID = *u.TgChatID
	}
	// Only the login binding is removed; telegram_username stays as the
	// notification contact.
	if _, err := db.Exec(`UPDATE users SET tg_chat_id = NULL, tg_bound = 0 WHERE id = ?`, u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if chatID != "" {
		_, _ = db.Exec(`INSERT OR REPLACE INTO unbound_logins(provider, provider_id, user_id) VALUES ('telegram', ?, ?)`, chatID, u.ID)
	}
	deleteOtherSessions(r, u.ID)
	recordBindEvent(u.ID, "telegram", "unbind", "ok", chatID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Telegram login (Bot proof-code flow, same mechanism as binding) ----

func handleTelegramLoginStart(w http.ResponseWriter, r *http.Request) {
	if !rateLimitHit("tg-login-start:"+clientIP(r), 10, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	if tgToken() == "" {
		writeErr(w, http.StatusServiceUnavailable, "telegram_not_configured")
		return
	}
	code, err := randomBindCode()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if _, err := db.Exec(`INSERT INTO tg_proof_codes(user_id, purpose, code, initiator, expires_at)
		VALUES (NULL, 'login', ?, ?, datetime('now', ?))`,
		code, clientIP(r), fmt.Sprintf("+%d minutes", int(bindCodeTTL.Minutes()))); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "login_code": code, "bot_username": botUsername(),
		"expires_in": int(bindCodeTTL.Seconds()),
	})
}

func handleTelegramLoginConfirm(w http.ResponseWriter, r *http.Request) {
	if !rateLimitHit("tg-login-confirm:"+clientIP(r), 30, 10*time.Minute) {
		writeErr(w, http.StatusTooManyRequests, "too_many_attempts")
		return
	}
	b := decodeBody(r)
	code := strings.TrimSpace(bodyStr(b, "login_code"))
	if code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	var id int64
	var expires, initiator string
	err := db.QueryRow(`SELECT id, expires_at, COALESCE(initiator, '') FROM tg_proof_codes
		WHERE purpose = 'login' AND code = ? AND used = 0 ORDER BY id DESC LIMIT 1`, code).Scan(&id, &expires, &initiator)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return
	}
	// The code is bound to whoever started the login: it cannot be
	// confirmed from a different client.
	if initiator != "" && initiator != clientIP(r) {
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return
	}
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired != 0 {
		_, _ = db.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE id = ?`, id)
		writeErr(w, http.StatusBadRequest, "telegram_proof_expired")
		return
	}
	chatID, _ := findTgProofMessage(code)
	if chatID == "" {
		writeErr(w, http.StatusBadRequest, "telegram_proof_not_found")
		return
	}
	if !consumeTgProofCode(id) {
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return
	}
	if isLoginUnbound("telegram", chatID) {
		writeErr(w, http.StatusForbidden, "telegram_not_bound")
		return
	}
	user, err := getUserByTgChatID(chatID)
	if err != nil || user == nil || !isTgBound(user.ID) {
		writeErr(w, http.StatusUnauthorized, "telegram_not_bound")
		return
	}
	issueAuth(w, r, user)
}
