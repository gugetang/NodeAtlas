package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

// Bind/unbind flows, verified without real Google/Telegram accounts:
// the Google token check, the Telegram Bot API and the outgoing mail are
// stubbed; codes are read back from the test database (test data only).
func TestGoogleBindUnbindFlow(t *testing.T) {
	openTestDB(t)
	restore := stubBindDeps(t)
	defer restore()

	userID, token := createBindTestUser(t, "alice@example.com")
	// 1. Request a bind code; a wrong code fails, 5 wrong codes lock it.
	rec := callBindHandler(t, handleBindCode, token, `{"provider":"google","action":"bind"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bind code: status %d, body %s", rec.Code, rec.Body.String())
	}
	for i := 0; i < 4; i++ {
		rec = callBindHandler(t, handleBindGoogle, token, `{"credential":"fake","code":"000000"}`)
		if got := bindErrCode(t, rec); got != "invalid_code" {
			t.Fatalf("wrong code %d: error %q, want invalid_code", i+1, got)
		}
	}
	rec = callBindHandler(t, handleBindGoogle, token, `{"credential":"fake","code":"000000"}`)
	if got := bindErrCode(t, rec); got != "code_locked" {
		t.Fatalf("5th wrong code: error %q, want code_locked", got)
	}
	// Locked attempt: even the right (old) code no longer works.
	rec = callBindHandler(t, handleBindGoogle, token, `{"credential":"fake","code":"000000"}`)
	if got := bindErrCode(t, rec); got != "invalid_code" {
		t.Fatalf("after lock: error %q, want invalid_code", got)
	}
	// 2. Fresh code, correct code binds. (Resend waits out the 60 s
	// interval: locking the old code must not reset it.)
	ageBindCodes(t, userID)
	rec = callBindHandler(t, handleBindCode, token, `{"provider":"google","action":"bind"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bind code #2: status %d", rec.Code)
	}
	code := latestBindCode(t, userID, "google", "bind")
	// Expired code fails first: force expiry, then re-issue.
	if _, err := db.Exec(`UPDATE bind_codes SET expires_at = datetime('now', '-1 minute') WHERE user_id = ? AND used = 0`, userID); err != nil {
		t.Fatalf("expire code: %v", err)
	}
	rec = callBindHandler(t, handleBindGoogle, token, fmt.Sprintf(`{"credential":"fake","code":%q}`, code))
	if got := bindErrCode(t, rec); got != "code_expired" {
		t.Fatalf("expired code: error %q, want code_expired", got)
	}
	ageBindCodes(t, userID)
	rec = callBindHandler(t, handleBindCode, token, `{"provider":"google","action":"bind"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bind code #3: status %d", rec.Code)
	}
	code = latestBindCode(t, userID, "google", "bind")
	rec = callBindHandler(t, handleBindGoogle, token, fmt.Sprintf(`{"credential":"fake","code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("bind google: status %d, body %s", rec.Code, rec.Body.String())
	}
	var gid, gemail string
	if err := db.QueryRow(`SELECT google_id, google_email FROM users WHERE id = ?`, userID).Scan(&gid, &gemail); err != nil {
		t.Fatalf("read google binding: %v", err)
	}
	if gid != "google-sub-1" || gemail != "guser@example.com" {
		t.Fatalf("google binding = (%q, %q), want (google-sub-1, guser@example.com)", gid, gemail)
	}
	// 3. Same Google identity cannot bind a second account.
	_, token2 := createBindTestUser(t, "bob@example.com")
	rec = callBindHandler(t, handleBindCode, token2, `{"provider":"google","action":"bind"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("user2 bind code: status %d", rec.Code)
	}
	user2ID := bindUserID(t, "bob@example.com")
	code2 := latestBindCode(t, user2ID, "google", "bind")
	rec = callBindHandler(t, handleBindGoogle, token2, fmt.Sprintf(`{"credential":"fake","code":%q}`, code2))
	if rec.Code != http.StatusConflict || bindErrCode(t, rec) != "already_bound_other" {
		t.Fatalf("duplicate bind: status %d, body %s, want 409 already_bound_other", rec.Code, rec.Body.String())
	}
	// 4. Unbind needs a code: wrong code fails and leaves the binding.
	rec = callBindHandler(t, handleBindCode, token, `{"provider":"google","action":"unbind"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("unbind code: status %d", rec.Code)
	}
	rec = callBindHandler(t, handleUnbindGoogle, token, `{"code":"000000"}`)
	if got := bindErrCode(t, rec); got != "invalid_code" {
		t.Fatalf("unbind wrong code: error %q, want invalid_code", got)
	}
	if got := bindGoogleID(t, userID); got != "google-sub-1" {
		t.Fatalf("after failed unbind google_id = %q, want google-sub-1", got)
	}
	code = latestBindCode(t, userID, "google", "unbind")
	rec = callBindHandler(t, handleUnbindGoogle, token, fmt.Sprintf(`{"code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("unbind google: status %d, body %s", rec.Code, rec.Body.String())
	}
	if got := bindGoogleID(t, userID); got != "" {
		t.Fatalf("after unbind google_id = %q, want empty", got)
	}
	// 5. After unbinding, that Google account cannot log in any more.
	rec = callBindHandler(t, handleGoogleAuth, "", `{"credential":"fake"}`)
	if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "google_not_bound" {
		t.Fatalf("google login after unbind: status %d, body %s, want 403 google_not_bound", rec.Code, rec.Body.String())
	}
	// 6. Re-binding the same identity restores login.
	ageBindCodes(t, userID)
	rec = callBindHandler(t, handleBindCode, token, `{"provider":"google","action":"bind"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-bind code: status %d", rec.Code)
	}
	code = latestBindCode(t, userID, "google", "bind")
	rec = callBindHandler(t, handleBindGoogle, token, fmt.Sprintf(`{"credential":"fake","code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("re-bind google: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleGoogleAuth, "", `{"credential":"fake"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("google login after re-bind: status %d, body %s", rec.Code, rec.Body.String())
	}
}

// tgWidgetPayload builds a signed Login Widget payload for tests.
func tgWidgetPayload(t *testing.T, token, id, username string) string {
	t.Helper()
	fields := map[string]string{
		"id": id, "first_name": "TG", "username": username,
		"auth_date": fmt.Sprintf("%d", time.Now().Unix()),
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
	fields["hash"] = hex.EncodeToString(mac.Sum(nil))
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal widget payload: %v", err)
	}
	return string(b)
}

func TestTelegramBindUnbindFlow(t *testing.T) {
	openTestDB(t)
	restore := stubBindDeps(t)
	defer restore()
	setSetting("tg_bot_token", "123456:test-bot-token")
	payload := tgWidgetPayload(t, "123456:test-bot-token", "12345", "tguser")

	userID, token := createBindTestUser(t, "carol@example.com")
	// 1. Widget authorization binds directly, no code.
	rec := callBindHandler(t, handleBindTelegramWidget, token, payload)
	if rec.Code != http.StatusOK {
		t.Fatalf("tg widget bind: status %d, body %s", rec.Code, rec.Body.String())
	}
	var chatID string
	var bound int
	if err := db.QueryRow(`SELECT tg_chat_id, tg_bound FROM users WHERE id = ?`, userID).Scan(&chatID, &bound); err != nil {
		t.Fatalf("read tg binding: %v", err)
	}
	if chatID != "12345" || bound != 1 {
		t.Fatalf("tg binding = (%q, %d), want (12345, 1)", chatID, bound)
	}
	// 2. One-click TG login works while bound.
	rec = callBindHandler(t, handleTelegramWidgetAuth, "", payload)
	if rec.Code != http.StatusOK || bindJSONField(t, rec, "token") == "" {
		t.Fatalf("tg widget login: status %d, body %s", rec.Code, rec.Body.String())
	}
	// 3. Same TG identity cannot bind a second account.
	_, token2 := createBindTestUser(t, "dave@example.com")
	rec = callBindHandler(t, handleBindTelegramWidget, token2, payload)
	if rec.Code != http.StatusConflict || bindErrCode(t, rec) != "already_bound_other" {
		t.Fatalf("duplicate tg bind: status %d, body %s, want 409 already_bound_other", rec.Code, rec.Body.String())
	}
	// 4. Unbind still needs the email code.
	rec = callBindHandler(t, handleBindCode, token, `{"provider":"telegram","action":"unbind"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("unbind code: status %d", rec.Code)
	}
	rec = callBindHandler(t, handleUnbindTelegram, token, `{"code":"000000"}`)
	if got := bindErrCode(t, rec); got != "invalid_code" {
		t.Fatalf("unbind wrong code: error %q, want invalid_code", got)
	}
	code := latestBindCode(t, userID, "telegram", "unbind")
	rec = callBindHandler(t, handleUnbindTelegram, token, fmt.Sprintf(`{"code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("unbind telegram: status %d, body %s", rec.Code, rec.Body.String())
	}
	if got := bindTgBound(t, userID); got {
		t.Fatalf("after unbind tg_bound = true, want false")
	}
	// 5. After unbinding, that TG account cannot log in any more.
	rec = callBindHandler(t, handleTelegramWidgetAuth, "", payload)
	if bindErrCode(t, rec) != "telegram_not_bound" {
		t.Fatalf("tg login after unbind: status %d, body %s, want telegram_not_bound", rec.Code, rec.Body.String())
	}
}

// ---- helpers ----
// ageBindCodes backdates bind-code rows so the 60 s resend interval
// (measured by created_at) is treated as elapsed.
func ageBindCodes(t *testing.T, userID int64) {
	t.Helper()
	if _, err := db.Exec(`UPDATE bind_codes SET created_at = datetime('now', '-61 seconds') WHERE user_id = ?`, userID); err != nil {
		t.Fatalf("age bind codes: %v", err)
	}
}

func stubBindDeps(t *testing.T) func() {
	t.Helper()
	origGoogle := verifyGoogleTokenFunc
	origUpdates := fetchTgUpdatesFunc
	origMail := sendBindMailFunc
	origGet := tgGetFunc
	verifyGoogleTokenFunc = func(string) (*googleTokenInfo, error) {
		return &googleTokenInfo{
			Aud: "test-client", Iss: "https://accounts.google.com",
			Email: "guser@example.com", EmailVerified: true,
			Sub: "google-sub-1", Name: "G User",
			Exp: googleInt64(time.Now().Add(time.Hour).Unix()),
		}, nil
	}
	sendBindMailFunc = func(to, subject, text string) error { return nil }
	tgGetFunc = func(ctx context.Context, token, method string) (map[string]any, error) {
		if method == "getMe" {
			return map[string]any{"ok": true, "result": map[string]any{"username": "testbot"}}, nil
		}
		return nil, fmt.Errorf("unexpected tg call %s", method)
	}
	setSetting("smtp_host", "test.local")
	return func() {
		verifyGoogleTokenFunc = origGoogle
		fetchTgUpdatesFunc = origUpdates
		sendBindMailFunc = origMail
		tgGetFunc = origGet
	}
}

func createBindTestUser(t *testing.T, email string) (int64, string) {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified) VALUES (?, 'x', 'Test', 1)`, email)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	id, _ := res.LastInsertId()
	return id, createSession(id)
}

func bindUserID(t *testing.T, email string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&id); err != nil {
		t.Fatalf("find user %s: %v", email, err)
	}
	return id
}

func callBindHandler(t *testing.T, h http.HandlerFunc, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func bindErrCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad json %q: %v", rec.Body.String(), err)
	}
	s, _ := out["error"].(string)
	return s
}

func bindJSONField(t *testing.T, rec *httptest.ResponseRecorder, field string) string {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad json %q: %v", rec.Body.String(), err)
	}
	s, _ := out[field].(string)
	return s
}

func latestBindCode(t *testing.T, userID int64, provider, action string) string {
	t.Helper()
	var code string
	if err := db.QueryRow(`SELECT code FROM bind_codes WHERE user_id = ? AND provider = ? AND action = ? AND used = 0 ORDER BY id DESC LIMIT 1`,
		userID, provider, action).Scan(&code); err != nil {
		t.Fatalf("no bind code: %v", err)
	}
	return code
}

func bindGoogleID(t *testing.T, userID int64) string {
	t.Helper()
	var gid *string
	if err := db.QueryRow(`SELECT google_id FROM users WHERE id = ?`, userID).Scan(&gid); err != nil {
		t.Fatalf("read google_id: %v", err)
	}
	if gid == nil {
		return ""
	}
	return *gid
}

func bindTgBound(t *testing.T, userID int64) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT tg_bound FROM users WHERE id = ?`, userID).Scan(&n); err != nil {
		t.Fatalf("read tg_bound: %v", err)
	}
	return n != 0
}

func TestBotUsernameAutoGetMe(t *testing.T) {
	openTestDB(t)
	restore := stubBindDeps(t)
	defer restore()
	setSetting("tg_bot_token", "test-bot-token")
	setSetting("tg_bot_username", "manualwrong")
	botNameCache.Lock()
	botNameCache.name, botNameCache.at = "", time.Time{}
	botNameCache.Unlock()
	if got := refreshBotUsernameCache(); got != "testbot" {
		t.Fatalf("refreshBotUsernameCache = %q, want testbot", got)
	}
	if v, _ := getSettingString("tg_bot_username"); v != "testbot" {
		t.Fatalf("cached setting = %q, want testbot", v)
	}
	if got := cachedBotUsername(); got != "testbot" {
		t.Fatalf("cachedBotUsername = %q, want testbot", got)
	}
}
