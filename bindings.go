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
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// bindCodeTTL is how long a bind/unbind email code stays valid.
const bindCodeTTL = 5 * time.Minute

// bindCodeMaxAttempts is how many wrong codes lock the current attempt;
// the user must request a fresh code afterwards.
const bindCodeMaxAttempts = emailCodeMaxAttempts

// Test seams: overridden in bindings_test.go so the flows can be verified
// without real Google/Telegram accounts. Production code never sets them.
var verifyGoogleTokenFunc = verifyGoogleToken
var fetchTgUpdatesFunc = fetchTgUpdates
var sendBindMailFunc = sendEmail

// tgGetFunc is the Telegram Bot API seam (getMe / getUpdates). Tests stub
// it; production code calls the real Bot API.
var tgGetFunc = tgGet

// ---- in-memory auth rate limiting ----
//
// Sliding-window limiter for the unauthenticated / code-sending auth
// endpoints (TG login start/confirm, email-code sends and verifies).
// It is deliberately in-memory: the service is a single process, and the
// durable guards (60 s resend interval by created_at, 5-attempt lockout)
// live in the database. The limiter only caps burst volume per IP /
// per target so those durable guards cannot be cycled at line rate.
// State is reset when the database is (re)opened.

type authRateRule struct {
	key    string
	limit  int
	window time.Duration
}

var (
	authRateMu   sync.Mutex
	authRateHits = map[string][]time.Time{}
)

func resetAuthRateLimits() {
	authRateMu.Lock()
	defer authRateMu.Unlock()
	authRateHits = map[string][]time.Time{}
}

// authRateAllow records one hit against every rule and reports whether
// all rules allowed it. When any rule is exhausted nothing is recorded
// (a blocked attempt must not extend a victim's window). The returned
// rollback removes the recorded hits; code-sending paths call it when
// the mail send fails so a failed send does not occupy the window.
func authRateAllow(rules ...authRateRule) (rollback func(), ok bool) {
	now := time.Now()
	authRateMu.Lock()
	defer authRateMu.Unlock()
	for _, rule := range rules {
		hits := authRateHits[rule.key][:0]
		for _, at := range authRateHits[rule.key] {
			if now.Sub(at) < rule.window {
				hits = append(hits, at)
			}
		}
		authRateHits[rule.key] = hits
		if len(hits) >= rule.limit {
			return func() {}, false
		}
	}
	for _, rule := range rules {
		authRateHits[rule.key] = append(authRateHits[rule.key], now)
	}
	return func() {
		authRateMu.Lock()
		defer authRateMu.Unlock()
		for _, rule := range rules {
			hits := authRateHits[rule.key]
			for i := len(hits) - 1; i >= 0; i-- {
				if hits[i].Equal(now) {
					authRateHits[rule.key] = append(hits[:i], hits[i+1:]...)
					break
				}
			}
		}
	}, true
}

// ---- Telegram proof codes ----
//
// A proof code is a long random alphanumeric string the user sends to
// the bot. It is bound to the initiating browser by a high-entropy
// secret: start returns the secret and also sets it as an HttpOnly
// cookie (so the existing frontend, which only carries the code,
// confirms without any new field); confirm must present the secret via
// cookie or request body. Only the secret's SHA-256 hash is stored.
// Active codes are unique (partial unique index on used = 0), the bot
// message must match the code exactly and be dated after issuance, and
// consumption is an atomic conditional update.

const tgProofCodeLen = 6

// Unambiguous alphabet (no 0/O, 1/I) so the code can be typed by hand.
const tgProofCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// randomTgProofCode returns a 6-char code mixing letters and digits.
func randomTgProofCode() (string, error) {
	for {
		var sb strings.Builder
		hasLetter, hasDigit := false, false
		for i := 0; i < tgProofCodeLen; i++ {
			n, err := rand.Int(rand.Reader, big.NewInt(int64(len(tgProofCodeAlphabet))))
			if err != nil {
				return "", err
			}
			c := tgProofCodeAlphabet[n.Int64()]
			if c >= '0' && c <= '9' { hasDigit = true } else { hasLetter = true }
			sb.WriteByte(c)
		}
		if hasLetter && hasDigit {
			return sb.String(), nil
		}
	}
}

// tgBotID is the numeric bot id (public, used by the Login Widget).
func tgBotID() string {
	tok := tgToken()
	if i := strings.Index(tok, ":"); i > 0 {
		return tok[:i]
	}
	return ""
}

func secretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// issueTgProofCode inserts a fresh active proof code, retrying on the
// (astronomically unlikely) active-code collision. For bind codes the
// caller's earlier active bind code is invalidated first, in the same
// transaction, so a user has at most one active bind code. Login codes
// do not invalidate other browsers' codes; uniqueness is by code value.
func issueTgProofCode(userID any, purpose string, invalidateUserBind bool) (code, secret string, err error) {
	for attempt := 0; attempt < 5; attempt++ {
		code, err = randomTgProofCode()
		if err != nil {
			return "", "", err
		}
		secret = makeToken()
		tx, txErr := db.Begin()
		if txErr != nil {
			return "", "", txErr
		}
		if invalidateUserBind {
			if _, txErr = tx.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE user_id = ? AND purpose = 'bind' AND used = 0`, userID); txErr != nil {
				_ = tx.Rollback()
				return "", "", txErr
			}
		}
		_, txErr = tx.Exec(`INSERT INTO tg_proof_codes(user_id, purpose, code, secret_hash, issued_at, expires_at)
			VALUES (?, ?, ?, ?, ?, datetime('now', ?))`,
			userID, purpose, code, secretHash(secret), time.Now().Unix(),
			fmt.Sprintf("+%d minutes", int(bindCodeTTL.Minutes())))
		if txErr != nil {
			_ = tx.Rollback()
			if strings.Contains(txErr.Error(), "UNIQUE") {
				continue
			}
			return "", "", txErr
		}
		if txErr = tx.Commit(); txErr != nil {
			if strings.Contains(txErr.Error(), "UNIQUE") {
				continue
			}
			return "", "", txErr
		}
		return code, secret, nil
	}
	return "", "", errors.New("tg_code_collision")
}

func setTgSecretCookie(w http.ResponseWriter, r *http.Request, name, path, secret string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    secret,
		Path:     path,
		MaxAge:   int(bindCodeTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
	})
}

func clearTgSecretCookie(w http.ResponseWriter, name, path string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: path, MaxAge: -1, HttpOnly: true})
}

// tgSecretMatches reports whether the presented secret (request body
// field, falling back to the HttpOnly cookie set at start) matches the
// stored hash. No secret at all never matches.
func tgSecretMatches(r *http.Request, bodySecret, cookieName, storedHash string) bool {
	secret := strings.TrimSpace(bodySecret)
	if secret == "" {
		if c, err := r.Cookie(cookieName); err == nil {
			secret = c.Value
		}
	}
	if secret == "" || storedHash == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(secretHash(secret)), []byte(storedHash)) == 1
}

// tgUpdatesMu serializes getUpdates so the persisted offset advances
// monotonically even under concurrent confirms.
var tgUpdatesMu sync.Mutex

// fetchTgUpdates reads the next batch of bot updates from the persisted
// offset and advances the offset past everything returned. Without
// this, getUpdates keeps returning the oldest 100 unconfirmed updates
// and proof messages are never seen once the backlog exceeds 100.
// Advancing consumes updates for other getUpdates readers
// (resolveTgChatID in notify.go), so username -> chat id mappings seen
// in the batch are persisted onto matching user rows first.
func fetchTgUpdates() (map[string]any, error) { return fetchTgUpdatesTimeout(0) }

func fetchTgUpdatesTimeout(pollSeconds int) (map[string]any, error) {
	token := tgToken()
	if token == "" {
		return nil, errors.New("telegram_not_configured")
	}
	tgUpdatesMu.Lock()
	var offset int64
	if v, ok := getSettingRaw("tg_updates_offset"); ok {
		offset, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(pollSeconds+10)*time.Second)
	defer cancel()
	data, err := tgGetFunc(ctx, token, fmt.Sprintf("getUpdates?limit=100&timeout=%d&offset=%d", pollSeconds, offset))
	if err != nil || data["ok"] != true {
		tgUpdatesMu.Unlock()
		return data, err
	}
	results, _ := data["result"].([]any)
	maxID := offset - 1
	type botMsg struct {
		chatID, username, text string
		date                   int64
	}
	var botMsgs []botMsg
	for _, item := range results {
		upd, _ := item.(map[string]any)
		if upd == nil {
			continue
		}
		if id, ok := upd["update_id"].(float64); ok && int64(id) > maxID {
			maxID = int64(id)
		}
		if msg, ok := upd["message"].(map[string]any); ok {
			private := true
			if chat, ok := msg["chat"].(map[string]any); ok {
				if typ, _ := chat["type"].(string); typ != "" && typ != "private" {
					private = false
				}
			}
			if from, ok := msg["from"].(map[string]any); ok {
				username, _ := from["username"].(string)
				chatID := tgFromID(from)
				if username != "" && chatID != "" {
					_, _ = db.Exec(`UPDATE users SET tg_chat_id = ?
						WHERE lower(telegram_username) = lower(?) AND (tg_chat_id IS NULL OR tg_chat_id = '')`,
						chatID, strings.TrimPrefix(username, "@"))
				}
				if private && chatID != "" {
					text, _ := msg["text"].(string)
					date, _ := msg["date"].(float64)
					if strings.TrimSpace(text) != "" {
						botMsgs = append(botMsgs, botMsg{chatID, username, text, int64(date)})
					}
				}
			}
		}
	}
	if maxID >= offset {
		setSetting("tg_updates_offset", strconv.FormatInt(maxID+1, 10))
	}
	tgUpdatesMu.Unlock()
	// Reply after releasing the lock: sendMessage must not block
	// concurrent binding confirms. Offset already advanced, so each
	// message is handled exactly once.
	for _, m := range botMsgs {
		handleTgBotMessage(m.chatID, m.username, m.text, m.date)
	}
	return data, nil
}

func tgFromID(from map[string]any) string {
	switch id := from["id"].(type) {
	case float64:
		return strconv.FormatInt(int64(id), 10)
	case string:
		return id
	}
	return ""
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
// invalidating any earlier unused code for the same scope. It follows
// the unified email-code rules (see account.go): 60 s resend interval
// by created_at over all rows in the scope, per-email/per-IP hourly
// send caps, transactional check+insert, and a failed mail send
// deletes the new row so it does not occupy the resend window.
func sendBindCode(u *userRow, provider, action, ip string) error {
	if u.EmailVerified == 0 {
		return errors.New("email_not_verified")
	}
	if smtpConfig() == nil {
		return errors.New("email_not_configured")
	}
	rollback, allowed := mailCodeRateAllow("bind:"+provider+":"+action, u.Email, ip)
	if !allowed {
		return &codeTooFrequentError{retryAfter: int(emailCodeResendInterval.Seconds())}
	}
	code, err := randomBindCode()
	if err != nil {
		rollback()
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		rollback()
		return err
	}
	defer tx.Rollback()
	if retry := codeResendRetryAfter(tx,
		`SELECT MAX(created_at) FROM bind_codes WHERE user_id = ? AND provider = ? AND action = ?`,
		u.ID, provider, action); retry > 0 {
		rollback()
		return &codeTooFrequentError{retryAfter: retry}
	}
	if _, err := tx.Exec(`UPDATE bind_codes SET used = 1 WHERE user_id = ? AND provider = ? AND action = ? AND used = 0`,
		u.ID, provider, action); err != nil {
		rollback()
		return err
	}
	res, err := tx.Exec(`INSERT INTO bind_codes(user_id, provider, action, code, expires_at)
		VALUES (?, ?, ?, ?, datetime('now', ?))`,
		u.ID, provider, action, code, fmt.Sprintf("+%d minutes", int(bindCodeTTL.Minutes())))
	if err != nil {
		rollback()
		return err
	}
	codeID, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		rollback()
		return err
	}
	siteName := getSetting("site_name", "NodeScan")
	verb := "绑定"
	if action == "unbind" {
		verb = "解绑"
	}
	name := map[string]string{"google": "谷歌", "telegram": "Telegram"}[provider]
	subject := fmt.Sprintf("[%s] %s%s验证码", siteName, verb, name)
	text := fmt.Sprintf("您的%s%s验证码是：%s\n\n该验证码 5 分钟内有效，仅可使用一次，连续输错 5 次后需重新发送，请勿泄露给他人。\n如果这不是您的操作，请忽略本邮件。", verb, name, code)
	if err := sendBindMailFunc(u.Email, subject, text); err != nil {
		_, _ = db.Exec(`DELETE FROM bind_codes WHERE id = ?`, codeID)
		rollback()
		return err
	}
	return nil
}

// verifyBindCode checks the latest unused code for the scope.
// Returns "ok"|"invalid_code[:remaining]"|"code_expired"|"code_locked".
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
	if emailCodeExpired("bind_codes", id, expires) {
		return "code_expired"
	}
	return finishEmailCodeVerify("bind_codes", id, stored, code, attempts)
}

// bindCodeError maps a verifyBindCode result to its HTTP error code.
func bindCodeError(w http.ResponseWriter, res string) bool {
	return writeEmailCodeVerifyError(w, res)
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
	if err := sendBindCode(u, provider, action, clientIP(r)); err != nil {
		writeEmailCodeSendError(w, err)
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
	if err := data.validateClaims(); err != nil {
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
	recordBindEvent(u.ID, "google", "unbind", "ok", sub)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Telegram ----

// findTgProofMessage scans bot updates for a private message whose
// text is exactly the proof code (or "/start <code>") and whose date
// is after the code was issued. Substring matches and messages that
// predate issuance (replays of an old code sighting) never count.
// Returns the sender's chat id + username, or "" when not found yet.
// Full batches are drained (up to 10) so a >100 backlog cannot hide
// the proof message; fetchTgUpdates persists the offset as it goes.
func findTgProofMessage(code string, issuedAt int64) (chatID, username string) {
	if issuedAt <= 0 {
		return "", ""
	}
	// The bot poller may already have consumed the proof message and
	// persisted who sent it.
	var seenChat, seenUser string
	var seenAt int64
	if err := db.QueryRow(`SELECT COALESCE(seen_chat_id,''), COALESCE(seen_username,''), COALESCE(seen_at,0)
		FROM tg_proof_codes WHERE code = ? AND used = 0`, code).Scan(&seenChat, &seenUser, &seenAt); err == nil &&
		seenChat != "" && seenAt > issuedAt {
		return seenChat, seenUser
	}
	for batch := 0; batch < 10; batch++ {
		data, err := fetchTgUpdatesFunc()
		if err != nil || data["ok"] != true {
			return "", ""
		}
		results, _ := data["result"].([]any)
		for i := len(results) - 1; i >= 0; i-- {
			upd, _ := results[i].(map[string]any)
			if upd == nil {
				continue
			}
			msg, _ := upd["message"].(map[string]any)
			if msg == nil {
				continue
			}
			if chat, ok := msg["chat"].(map[string]any); ok {
				if typ, _ := chat["type"].(string); typ != "" && typ != "private" {
					continue
				}
			}
			text, _ := msg["text"].(string)
			text = strings.TrimSpace(text)
			if text != code {
				fields := strings.Fields(text)
				if len(fields) != 2 || fields[1] != code ||
					(fields[0] != "/start" && !strings.HasPrefix(fields[0], "/start@")) {
					continue
				}
			}
			date, _ := msg["date"].(float64)
			if int64(date) <= issuedAt {
				continue
			}
			from, _ := msg["from"].(map[string]any)
			if from == nil {
				continue
			}
			chatID = tgFromID(from)
			username, _ = from["username"].(string)
			if chatID != "" {
				return chatID, username
			}
		}
		if len(results) < 100 {
			break
		}
	}
	return "", ""
}

// loadTgProofCode fetches an active proof code row and checks expiry
// and the browser secret. It writes the HTTP error and returns ok=false
// on any failure; a secret mismatch is indistinguishable from an
// unknown code.
func loadTgProofCode(w http.ResponseWriter, r *http.Request, purpose string, userID any, code, bodySecret, cookieName string) (id int64, issuedAt int64, ok bool) {
	var expires, storedHash string
	var err error
	if userID != nil {
		err = db.QueryRow(`SELECT id, expires_at, COALESCE(secret_hash, ''), COALESCE(issued_at, 0) FROM tg_proof_codes
			WHERE user_id = ? AND purpose = ? AND code = ? AND used = 0`,
			userID, purpose, code).Scan(&id, &expires, &storedHash, &issuedAt)
	} else {
		err = db.QueryRow(`SELECT id, expires_at, COALESCE(secret_hash, ''), COALESCE(issued_at, 0) FROM tg_proof_codes
			WHERE purpose = ? AND code = ? AND used = 0`,
			purpose, code).Scan(&id, &expires, &storedHash, &issuedAt)
	}
	if err != nil || !tgSecretMatches(r, bodySecret, cookieName, storedHash) {
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return 0, 0, false
	}
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired != 0 {
		_, _ = db.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE id = ? AND used = 0`, id)
		writeErr(w, http.StatusBadRequest, "telegram_proof_expired")
		return 0, 0, false
	}
	return id, issuedAt, true
}

// consumeTgProofCode atomically spends a proof code: exactly one
// concurrent confirm can win.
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
	if _, allowed := authRateAllow(
		authRateRule{"tg_bind_start|ip|" + clientIP(r), 10, 10 * time.Minute},
		authRateRule{fmt.Sprintf("tg_bind_start|user|%d", u.ID), 10, 10 * time.Minute},
	); !allowed {
		writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		return
	}
	if bindCodeError(w, verifyBindCode(u.ID, "telegram", "bind", code)) {
		return
	}
	if tgToken() == "" {
		writeErr(w, http.StatusServiceUnavailable, "telegram_not_configured")
		return
	}
	tgCode, secret, err := issueTgProofCode(u.ID, "bind", true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	setTgSecretCookie(w, r, "na_tg_bind_secret", "/api/account/bind/telegram", secret)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "tg_code": tgCode, "tg_secret": secret, "bot_username": botUsername(),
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
	if _, allowed := authRateAllow(
		authRateRule{"tg_bind_confirm|ip|" + clientIP(r), 20, 10 * time.Minute},
		authRateRule{fmt.Sprintf("tg_bind_confirm|user|%d", u.ID), 20, 10 * time.Minute},
	); !allowed {
		writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		return
	}
	id, issuedAt, ok := loadTgProofCode(w, r, "bind", u.ID, tgCode, bodyStr(b, "tg_secret"), "na_tg_bind_secret")
	if !ok {
		return
	}
	chatID, username := findTgProofMessage(tgCode, issuedAt)
	if chatID == "" {
		writeErr(w, http.StatusBadRequest, "telegram_proof_not_found")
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
	res, err := tx.Exec(`UPDATE tg_proof_codes SET used = 1 WHERE id = ? AND used = 0`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		_ = tx.Rollback()
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	clearTgSecretCookie(w, "na_tg_bind_secret", "/api/account/bind/telegram")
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
	recordBindEvent(u.ID, "telegram", "unbind", "ok", chatID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Telegram login (Bot proof-code flow, same mechanism as binding) ----

func handleTelegramLoginStart(w http.ResponseWriter, r *http.Request) {
	if tgToken() == "" {
		writeErr(w, http.StatusServiceUnavailable, "telegram_not_configured")
		return
	}
	if _, allowed := authRateAllow(
		authRateRule{"tg_login_start|ip|" + clientIP(r), 10, 10 * time.Minute},
	); !allowed {
		writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		return
	}
	code, secret, err := issueTgProofCode(nil, "login", false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// The secret rides in an HttpOnly cookie so the existing frontend
	// (which only sends login_code back) is bound to this browser
	// without any new field; it is also returned for non-browser
	// clients, which must present it at confirm.
	setTgSecretCookie(w, r, "na_tg_login_secret", "/api/auth/telegram", secret)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "login_code": code, "login_secret": secret, "bot_username": botUsername(),
		"expires_in": int(bindCodeTTL.Seconds()),
	})
}

func handleTelegramLoginConfirm(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	code := strings.TrimSpace(bodyStr(b, "login_code"))
	if code == "" {
		writeErr(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, allowed := authRateAllow(
		authRateRule{"tg_login_confirm|ip|" + clientIP(r), 20, 10 * time.Minute},
	); !allowed {
		writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		return
	}
	id, issuedAt, ok := loadTgProofCode(w, r, "login", nil, code, bodyStr(b, "login_secret"), "na_tg_login_secret")
	if !ok {
		return
	}
	chatID, _ := findTgProofMessage(code, issuedAt)
	if chatID == "" {
		writeErr(w, http.StatusBadRequest, "telegram_proof_not_found")
		return
	}
	if !consumeTgProofCode(id) {
		writeErr(w, http.StatusBadRequest, "telegram_proof_invalid")
		return
	}
	clearTgSecretCookie(w, "na_tg_login_secret", "/api/auth/telegram")
	if isLoginUnbound("telegram", chatID) {
		writeErr(w, http.StatusForbidden, "telegram_not_bound")
		return
	}
	user, err := getUserByTgChatID(chatID)
	if err != nil || user == nil || !isTgBound(user.ID) {
		writeErr(w, http.StatusUnauthorized, "telegram_not_bound")
		return
	}
	issueAuth(w, user)
}

// ---- Telegram one-click login (official Login Widget) ----
// The widget (telegram.org/js/telegram-widget.js) returns the user
// payload signed with HMAC-SHA256 keyed by SHA256(bot token). Verify
// the signature and freshness, then log in the bound account or
// create one on first use (like Google login). Requires the bot
// domain to be set in BotFather (/setdomain) for the widget to work.

func verifyTelegramWidget(fields map[string]string, hash string) bool {
	token := tgToken()
	if token == "" || hash == "" {
		return false
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+fields[k])
	}
	secret := sha256.Sum256([]byte(token))
	mac := hmac.New(sha256.New, secret[:])
	mac.Write([]byte(strings.Join(parts, "\n")))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(strings.ToLower(hash)))
}

func handleTelegramWidgetAuth(w http.ResponseWriter, r *http.Request) {
	if tgToken() == "" {
		writeErr(w, http.StatusServiceUnavailable, "telegram_not_configured")
		return
	}
	if _, allowed := authRateAllow(
		authRateRule{"tg_widget|ip|" + clientIP(r), 20, 10 * time.Minute},
	); !allowed {
		writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		return
	}
	b := decodeBody(r)
	fields := map[string]string{}
	for _, k := range []string{"id", "first_name", "last_name", "username", "photo_url", "auth_date"} {
		if v := strings.TrimSpace(bodyStr(b, k)); v != "" {
			fields[k] = v
		}
	}
	// id/auth_date may arrive as JSON numbers.
	if fields["id"] == "" {
		if n, ok := bodyNum(b, "id"); ok {
			fields["id"] = strconv.FormatInt(int64(n), 10)
		}
	}
	if fields["auth_date"] == "" {
		if n, ok := bodyNum(b, "auth_date"); ok {
			fields["auth_date"] = strconv.FormatInt(int64(n), 10)
		}
	}
	if fields["id"] == "" || fields["auth_date"] == "" || !verifyTelegramWidget(fields, bodyStr(b, "hash")) {
		writeErr(w, http.StatusUnauthorized, "telegram_auth_invalid")
		return
	}
	authDate, err := strconv.ParseInt(fields["auth_date"], 10, 64)
	if err != nil || time.Since(time.Unix(authDate, 0)) > 24*time.Hour || time.Until(time.Unix(authDate, 0)) > 5*time.Minute {
		writeErr(w, http.StatusUnauthorized, "telegram_auth_expired")
		return
	}
	chatID := fields["id"]
	if isLoginUnbound("telegram", chatID) {
		writeErr(w, http.StatusForbidden, "telegram_not_bound")
		return
	}
	user, err := getUserByTgChatID(chatID)
	if err == nil && user != nil && isTgBound(user.ID) {
		issueAuth(w, user)
		return
	}
	// First one-click login: create the account bound to this TG id.
	username := strings.TrimPrefix(fields["username"], "@")
	base := username
	if base == "" {
		base = cleanTextField(fields["first_name"])
	}
	if base == "" {
		base = "tg" + chatID
	}
	displayName := base
	for i := 2; ; i++ {
		var taken int
		if err := db.QueryRow(`SELECT id FROM users WHERE name = ?`, displayName).Scan(&taken); err != nil {
			break
		}
		displayName = fmt.Sprintf("%s%d", base, i)
	}
	var total int64
	_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&total)
	email := "tg" + chatID + "@telegram.local"
	res, err := db.Exec(`INSERT INTO users(email, password_hash, name, telegram_username, tg_chat_id, tg_bound, is_admin, email_verified)
		VALUES (?, NULL, ?, ?, ?, 1, ?, 0)`, email, displayName, nullStr(username), chatID, boolInt(total == 0))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	user, err = getUserByID(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	recordBindEvent(user.ID, "telegram", "bind", "ok", "@"+username)
	issueAuth(w, user)
}

// cachedBotUsername caches getMe for an hour so /api/config stays cheap.
var botNameCache struct {
	sync.Mutex
	name string
	at   time.Time
}

// refreshBotUsernameCache re-runs getMe (called when the Bot Token is
// saved) and caches the username in memory and in settings, so the
// Telegram login widget never needs a manually entered bot username.
func refreshBotUsernameCache() string {
	name := strings.TrimPrefix(strings.TrimSpace(botUsername()), "@")
	botNameCache.Lock()
	botNameCache.name = name
	botNameCache.at = time.Now()
	botNameCache.Unlock()
	setSetting("tg_bot_username", name)
	return name
}

func cachedBotUsername() string {
	botNameCache.Lock()
	name, at := botNameCache.name, botNameCache.at
	botNameCache.Unlock()
	fresh := time.Hour
	if name == "" {
		fresh = time.Minute // retry getMe soon after a failure
	}
	if !at.IsZero() && time.Since(at) < fresh {
		return name
	}
	return refreshBotUsernameCache()
}
