package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Regression tests for the A-batch auth hardening (items 1, 2, 10, 11):
// TG login codes, email verification codes, email-change re-auth and
// Google token checks. Mail / Google / Telegram are stubbed; codes are
// read back from the test database (test data only).

func callHandlerWithCookie(t *testing.T, h http.HandlerFunc, token, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func responseCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("cookie %s not set; headers %v", name, rec.Header())
	return nil
}

// Item 1: TG login code is long, bound to the initiating browser by a
// secret (HttpOnly cookie, so the existing frontend needs no new
// field), the bot message must match exactly and postdate issuance,
// the code is single-use, active codes are unique, and start is
// rate-limited.
func TestTelegramLoginCodeSecurity(t *testing.T) {
	openTestDB(t)
	restore := stubBindDeps(t)
	defer restore()
	setSetting("tg_bot_token", "test-bot-token")
	if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified, tg_chat_id, tg_bound, telegram_username)
		VALUES ('tg@example.com', 'x', 'tguser', 1, '12345', 1, 'tguser')`); err != nil {
		t.Fatalf("insert bound user: %v", err)
	}
	// The bot "sees" a configurable message from TG user 12345.
	var msgText string
	var msgDate int64
	fetchTgUpdatesFunc = func() (map[string]any, error) {
		return map[string]any{"ok": true, "result": []any{
			map[string]any{"update_id": float64(7), "message": map[string]any{
				"text": msgText,
				"date": float64(msgDate),
				"chat": map[string]any{"type": "private"},
				"from": map[string]any{"id": float64(12345), "username": "tguser"},
			}},
		}}, nil
	}

	rec := callBindHandler(t, handleTelegramLoginStart, "", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("tg login start: status %d, body %s", rec.Code, rec.Body.String())
	}
	code := bindJSONField(t, rec, "login_code")
	secret := bindJSONField(t, rec, "login_secret")
	if len(code) < 8 {
		t.Fatalf("login code %q too short, want >= 8 chars", code)
	}
	for _, ch := range code {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789", ch) {
			t.Fatalf("login code %q is not alphanumeric", code)
		}
	}
	if secret == "" {
		t.Fatalf("start returned no login_secret")
	}
	cookie := responseCookie(t, rec, "na_tg_login_secret")
	if !cookie.HttpOnly || cookie.Value != secret {
		t.Fatalf("secret cookie = %+v, want HttpOnly cookie carrying the secret", cookie)
	}
	var issuedAt int64
	if err := db.QueryRow(`SELECT issued_at FROM tg_proof_codes WHERE code = ? AND used = 0`, code).Scan(&issuedAt); err != nil {
		t.Fatalf("read issued_at: %v", err)
	}
	// A perfect bot message is in place from here on unless changed.
	msgText = code
	msgDate = issuedAt + 5

	// Confirm without the browser secret (neither cookie nor body)
	// fails even though the code and bot message are correct: knowing
	// or guessing the code alone cannot log in another browser.
	rec = callBindHandler(t, handleTelegramLoginConfirm, "", fmt.Sprintf(`{"login_code":%q}`, code))
	if bindErrCode(t, rec) != "telegram_proof_invalid" {
		t.Fatalf("confirm without secret: status %d, body %s, want telegram_proof_invalid", rec.Code, rec.Body.String())
	}
	// Wrong secret fails the same way.
	rec = callBindHandler(t, handleTelegramLoginConfirm, "", fmt.Sprintf(`{"login_code":%q,"login_secret":"wrong"}`, code))
	if bindErrCode(t, rec) != "telegram_proof_invalid" {
		t.Fatalf("confirm with wrong secret: status %d, body %s, want telegram_proof_invalid", rec.Code, rec.Body.String())
	}
	// A message merely containing the code does not count.
	msgText = "please log me in " + code
	rec = callHandlerWithCookie(t, handleTelegramLoginConfirm, "", fmt.Sprintf(`{"login_code":%q}`, code), cookie)
	if bindErrCode(t, rec) != "telegram_proof_not_found" {
		t.Fatalf("substring message: status %d, body %s, want telegram_proof_not_found", rec.Code, rec.Body.String())
	}
	// An exact message dated at/before issuance (replay) does not count.
	msgText = code
	msgDate = issuedAt
	rec = callHandlerWithCookie(t, handleTelegramLoginConfirm, "", fmt.Sprintf(`{"login_code":%q}`, code), cookie)
	if bindErrCode(t, rec) != "telegram_proof_not_found" {
		t.Fatalf("pre-issuance message: status %d, body %s, want telegram_proof_not_found", rec.Code, rec.Body.String())
	}
	// Exact message after issuance + cookie secret (the existing
	// frontend flow: body carries only login_code) logs in.
	msgDate = issuedAt + 5
	rec = callHandlerWithCookie(t, handleTelegramLoginConfirm, "", fmt.Sprintf(`{"login_code":%q}`, code), cookie)
	if rec.Code != http.StatusOK || bindJSONField(t, rec, "token") == "" {
		t.Fatalf("confirm via cookie: status %d, body %s, want 200 with token", rec.Code, rec.Body.String())
	}
	// The code is single-use: replaying code+secret fails.
	rec = callHandlerWithCookie(t, handleTelegramLoginConfirm, "", fmt.Sprintf(`{"login_code":%q}`, code), cookie)
	if bindErrCode(t, rec) != "telegram_proof_invalid" {
		t.Fatalf("replay: status %d, body %s, want telegram_proof_invalid", rec.Code, rec.Body.String())
	}
	// Active codes are unique at the database level.
	if _, err := db.Exec(`INSERT INTO tg_proof_codes(user_id, purpose, code, secret_hash, issued_at, expires_at)
		VALUES (NULL, 'login', 'UNIQUECODE12', 'h', ?, datetime('now', '+5 minutes'))`, time.Now().Unix()); err != nil {
		t.Fatalf("insert active code: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO tg_proof_codes(user_id, purpose, code, secret_hash, issued_at, expires_at)
		VALUES (NULL, 'login', 'UNIQUECODE12', 'h2', ?, datetime('now', '+5 minutes'))`, time.Now().Unix()); err == nil {
		t.Fatalf("duplicate active tg code inserted, want UNIQUE violation")
	}
	// Start is rate-limited per IP (10 per 10 minutes; one was used).
	limited := false
	for i := 0; i < 12; i++ {
		rec = callBindHandler(t, handleTelegramLoginStart, "", `{}`)
		if rec.Code == http.StatusTooManyRequests && bindErrCode(t, rec) == "code_too_frequent" {
			limited = true
			break
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("tg login start #%d: status %d, body %s", i, rec.Code, rec.Body.String())
		}
	}
	if !limited {
		t.Fatalf("tg login start never rate-limited")
	}
}

// Item 1: getUpdates offset is persisted and advances past returned
// updates, so a >100 backlog cannot permanently hide proof messages.
// Username -> chat id mappings in consumed batches are persisted.
func TestTgUpdatesOffsetPersisted(t *testing.T) {
	openTestDB(t)
	restore := stubBindDeps(t)
	defer restore()
	setSetting("tg_bot_token", "test-bot-token")
	fetchTgUpdatesFunc = fetchTgUpdates
	if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified, telegram_username)
		VALUES ('notify@example.com', 'x', 'notify', 1, 'notifyuser')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	var methods []string
	tgGetFunc = func(ctx context.Context, token, method string) (map[string]any, error) {
		methods = append(methods, method)
		return map[string]any{"ok": true, "result": []any{
			map[string]any{"update_id": float64(41), "message": map[string]any{
				"text": "hi", "date": float64(time.Now().Unix()),
				"from": map[string]any{"id": float64(777), "username": "notifyuser"},
			}},
			map[string]any{"update_id": float64(42), "message": map[string]any{
				"text": "yo", "date": float64(time.Now().Unix()),
				"from": map[string]any{"id": float64(888), "username": "someoneelse"},
			}},
		}}, nil
	}
	if _, err := fetchTgUpdates(); err != nil {
		t.Fatalf("fetchTgUpdates: %v", err)
	}
	if v, ok := getSettingRaw("tg_updates_offset"); !ok || v != "43" {
		t.Fatalf("persisted offset = %q (ok=%v), want 43", v, ok)
	}
	var chatID string
	if err := db.QueryRow(`SELECT COALESCE(tg_chat_id, '') FROM users WHERE email = 'notify@example.com'`).Scan(&chatID); err != nil || chatID != "777" {
		t.Fatalf("persisted tg_chat_id = %q, err %v, want 777", chatID, err)
	}
	if _, err := fetchTgUpdates(); err != nil {
		t.Fatalf("fetchTgUpdates #2: %v", err)
	}
	if len(methods) != 2 || !strings.Contains(methods[1], "offset=43") {
		t.Fatalf("getUpdates methods = %v, want second call with offset=43", methods)
	}
}

// ---- Item 2: email verification codes (unified) ----

func stubVerificationMail(t *testing.T, fail *bool) func() {
	t.Helper()
	orig := sendVerificationMailFunc
	sendVerificationMailFunc = func(to, subject, text string) error {
		if fail != nil && *fail {
			return fmt.Errorf("smtp boom")
		}
		return nil
	}
	setSetting("smtp_host", "test.local")
	return func() { sendVerificationMailFunc = orig }
}

func latestVerificationCode(t *testing.T, email string) string {
	t.Helper()
	var code string
	if err := db.QueryRow(`SELECT code FROM email_verifications WHERE email = ? AND used = 0 ORDER BY id DESC LIMIT 1`, email).Scan(&code); err != nil {
		t.Fatalf("no verification code for %s: %v", email, err)
	}
	return code
}

func jsonNumberField(t *testing.T, rec *httptest.ResponseRecorder, field string) float64 {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad json %q: %v", rec.Body.String(), err)
	}
	n, _ := out[field].(float64)
	return n
}

// Registration codes: 5 wrong guesses lock (with attempts_remaining
// reported), locking does not reset the 60 s resend window (measured
// by created_at over all rows), and a failed mail send does not
// occupy the window.
func TestRegistrationCodeBruteForceAndResend(t *testing.T) {
	openTestDB(t)
	mailFail := false
	restore := stubVerificationMail(t, &mailFail)
	defer restore()
	if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified) VALUES ('new@example.com', 'x', 'newuser', 0)`); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	rec := callBindHandler(t, handleResendVerification, "", `{"email":"new@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("resend: status %d, body %s", rec.Code, rec.Body.String())
	}
	// Immediate resend is refused with a retry hint.
	rec = callBindHandler(t, handleResendVerification, "", `{"email":"new@example.com"}`)
	if rec.Code != http.StatusTooManyRequests || bindErrCode(t, rec) != "code_too_frequent" || jsonNumberField(t, rec, "retry_after_seconds") <= 0 {
		t.Fatalf("immediate resend: status %d, body %s, want 429 code_too_frequent with retry_after_seconds", rec.Code, rec.Body.String())
	}
	code := latestVerificationCode(t, "new@example.com")
	// Wrong guesses count down the remaining attempts, then lock.
	for i := 0; i < 4; i++ {
		rec = callBindHandler(t, handleVerifyEmail, "", `{"email":"new@example.com","code":"000000"}`)
		if bindErrCode(t, rec) != "invalid_code" || jsonNumberField(t, rec, "attempts_remaining") != float64(4-i) {
			t.Fatalf("wrong guess %d: status %d, body %s, want invalid_code attempts_remaining=%d", i+1, rec.Code, rec.Body.String(), 4-i)
		}
	}
	rec = callBindHandler(t, handleVerifyEmail, "", `{"email":"new@example.com","code":"000000"}`)
	if bindErrCode(t, rec) != "code_locked" || jsonNumberField(t, rec, "attempts_remaining") != 0 {
		t.Fatalf("5th wrong guess: status %d, body %s, want code_locked attempts_remaining=0", rec.Code, rec.Body.String())
	}
	// Even the correct code is dead after lockout.
	rec = callBindHandler(t, handleVerifyEmail, "", fmt.Sprintf(`{"email":"new@example.com","code":%q}`, code))
	if rec.Code == http.StatusOK {
		t.Fatalf("correct code after lockout verified the account")
	}
	// Locking must not reset the resend window: an immediate resend
	// (the classic lockout-bypass) is still refused.
	rec = callBindHandler(t, handleResendVerification, "", `{"email":"new@example.com"}`)
	if rec.Code != http.StatusTooManyRequests || bindErrCode(t, rec) != "code_too_frequent" {
		t.Fatalf("resend after lockout: status %d, body %s, want 429 code_too_frequent", rec.Code, rec.Body.String())
	}
	// After the interval (simulated by aging created_at) a fresh code
	// is issued and verifies.
	if _, err := db.Exec(`UPDATE email_verifications SET created_at = datetime('now', '-61 seconds') WHERE email = 'new@example.com'`); err != nil {
		t.Fatalf("age codes: %v", err)
	}
	rec = callBindHandler(t, handleResendVerification, "", `{"email":"new@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("resend after interval: status %d, body %s", rec.Code, rec.Body.String())
	}
	code = latestVerificationCode(t, "new@example.com")
	rec = callBindHandler(t, handleVerifyEmail, "", fmt.Sprintf(`{"email":"new@example.com","code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("verify with fresh code: status %d, body %s", rec.Code, rec.Body.String())
	}

	// A failed mail send does not occupy the resend window: the code
	// row is deleted, so an immediate retry succeeds.
	if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified) VALUES ('new2@example.com', 'x', 'newuser2', 0)`); err != nil {
		t.Fatalf("insert user2: %v", err)
	}
	mailFail = true
	rec = callBindHandler(t, handleResendVerification, "", `{"email":"new2@example.com"}`)
	if rec.Code != http.StatusInternalServerError || bindErrCode(t, rec) != "email_send_failed" {
		t.Fatalf("resend with failing mail: status %d, body %s, want 500 email_send_failed", rec.Code, rec.Body.String())
	}
	mailFail = false
	rec = callBindHandler(t, handleResendVerification, "", `{"email":"new2@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("retry after mail failure: status %d, body %s, want 200 (window not occupied)", rec.Code, rec.Body.String())
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM email_verifications WHERE email = 'new2@example.com'`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("verification rows for new2 = %d, err %v, want 1 (failed send deleted)", rows, err)
	}
}

// Recovery codes: guessing locks the code and cannot be bypassed by
// immediately requesting a new one.
func TestForgotCodeLockoutResendBypass(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()
	userID, _ := createLoginTestUser(t, "erin", "erin@example.com", "oldpassword123", 1)

	rec := callBindHandler(t, handleForgotCode, "", `{"account":"erin"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot code: status %d, body %s", rec.Code, rec.Body.String())
	}
	for i := 0; i < 4; i++ {
		rec = callBindHandler(t, handleForgotReset, "", `{"account":"erin","code":"000000","password":"newpassword123"}`)
		if bindErrCode(t, rec) != "invalid_code" {
			t.Fatalf("wrong guess %d: body %s, want invalid_code", i+1, rec.Body.String())
		}
	}
	rec = callBindHandler(t, handleForgotReset, "", `{"account":"erin","code":"000000","password":"newpassword123"}`)
	if bindErrCode(t, rec) != "code_locked" {
		t.Fatalf("5th wrong guess: body %s, want code_locked", rec.Body.String())
	}
	// The bypass: request a fresh code right after lockout. The
	// response stays fuzzy (anti-enumeration, item 12), but no new
	// code may be issued inside the resend interval.
	var codesBefore int
	if err := db.QueryRow(`SELECT COUNT(*) FROM account_change_codes WHERE user_id = ?`, userID).Scan(&codesBefore); err != nil {
		t.Fatalf("count codes: %v", err)
	}
	rec = callBindHandler(t, handleForgotCode, "", `{"account":"erin"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("resend after lockout: status %d, body %s, want fuzzy 200", rec.Code, rec.Body.String())
	}
	var codesAfter int
	if err := db.QueryRow(`SELECT COUNT(*) FROM account_change_codes WHERE user_id = ?`, userID).Scan(&codesAfter); err != nil || codesAfter != codesBefore {
		t.Fatalf("resend after lockout issued a code: rows %d -> %d, err %v", codesBefore, codesAfter, err)
	}
	// After the interval a new code works.
	if _, err := db.Exec(`UPDATE account_change_codes SET created_at = datetime('now', '-61 seconds') WHERE user_id = ?`, userID); err != nil {
		t.Fatalf("age codes: %v", err)
	}
	rec = callBindHandler(t, handleForgotCode, "", `{"account":"erin"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot code after interval: status %d, body %s", rec.Code, rec.Body.String())
	}
	code := latestAccountCode(t, userID, accountChangePasswordReset, "erin@example.com")
	rec = callBindHandler(t, handleForgotReset, "", fmt.Sprintf(`{"account":"erin","code":%q,"password":"newpassword123"}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("reset with fresh code: status %d, body %s", rec.Code, rec.Body.String())
	}
}

// Atomic consumption: concurrent verifies of the same correct code
// succeed exactly once; concurrent wrong guesses never exceed the
// 5-attempt cap; concurrent sends for one scope issue exactly one code.
func TestEmailCodeConcurrentConsumeAndSend(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()
	userID, _ := createLoginTestUser(t, "frank", "frank@example.com", "password123", 1)
	user, err := getUserByID(userID)
	if err != nil {
		t.Fatalf("load user: %v", err)
	}
	if err := sendAccountChangeCode(user, accountChangePassword, user.Email, "192.0.2.1", ""); err != nil {
		t.Fatalf("send code: %v", err)
	}
	code := latestAccountCode(t, userID, accountChangePassword, user.Email)

	const n = 10
	results := make(chan string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- verifyAccountChangeCode(userID, accountChangePassword, user.Email, code)
		}()
	}
	wg.Wait()
	close(results)
	okCount := 0
	for res := range results {
		if res == "ok" {
			okCount++
		}
	}
	if okCount != 1 {
		t.Fatalf("concurrent correct verifies succeeded %d times, want exactly 1", okCount)
	}

	// Fresh code, then a burst of wrong guesses.
	if _, err := db.Exec(`UPDATE account_change_codes SET created_at = datetime('now', '-61 seconds') WHERE user_id = ?`, userID); err != nil {
		t.Fatalf("age codes: %v", err)
	}
	if err := sendAccountChangeCode(user, accountChangePassword, user.Email, "192.0.2.1", ""); err != nil {
		t.Fatalf("send code #2: %v", err)
	}
	code = latestAccountCode(t, userID, accountChangePassword, user.Email)
	const guesses = 20
	results = make(chan string, guesses)
	for i := 0; i < guesses; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- verifyAccountChangeCode(userID, accountChangePassword, user.Email, "000000")
		}()
	}
	wg.Wait()
	close(results)
	for res := range results {
		if res == "ok" {
			t.Fatalf("wrong guess reported ok")
		}
	}
	var attempts, used int
	if err := db.QueryRow(`SELECT attempts, used FROM account_change_codes WHERE user_id = ? ORDER BY id DESC LIMIT 1`, userID).Scan(&attempts, &used); err != nil {
		t.Fatalf("read code row: %v", err)
	}
	if attempts != emailCodeMaxAttempts || used != 1 {
		t.Fatalf("after guess burst attempts=%d used=%d, want attempts=%d used=1", attempts, used, emailCodeMaxAttempts)
	}
	if res := verifyAccountChangeCode(userID, accountChangePassword, user.Email, code); res == "ok" {
		t.Fatalf("correct code after guess burst still works")
	}

	// Concurrent sends for the same scope: exactly one issues a code.
	if _, err := db.Exec(`UPDATE account_change_codes SET created_at = datetime('now', '-61 seconds') WHERE user_id = ?`, userID); err != nil {
		t.Fatalf("age codes: %v", err)
	}
	const sends = 8
	sendErrs := make(chan error, sends)
	for i := 0; i < sends; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sendErrs <- sendAccountChangeCode(user, accountChangePassword, user.Email, "192.0.2.1", "")
		}()
	}
	wg.Wait()
	close(sendErrs)
	sent := 0
	for err := range sendErrs {
		if err == nil {
			sent++
		}
	}
	if sent != 1 {
		t.Fatalf("concurrent sends issued %d codes, want exactly 1", sent)
	}
}

// Hourly send caps: per target email (even when the 60 s interval is
// aged away) and per IP across many target emails.
func TestEmailCodeSendRateLimits(t *testing.T) {
	openTestDB(t)
	restore := stubBindDeps(t)
	defer restore()
	userID, token := createBindTestUser(t, "gina@example.com")
	// 5 bind codes within the hour are allowed (aging created_at
	// between sends to satisfy the 60 s interval); the 6th hits the
	// per-email hourly cap.
	for i := 0; i < emailCodeSendPerEmailHour; i++ {
		ageBindCodes(t, userID)
		rec := callBindHandler(t, handleBindCode, token, `{"provider":"google","action":"bind"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("bind code #%d: status %d, body %s", i+1, rec.Code, rec.Body.String())
		}
	}
	ageBindCodes(t, userID)
	rec := callBindHandler(t, handleBindCode, token, `{"provider":"google","action":"bind"}`)
	if rec.Code != http.StatusTooManyRequests || bindErrCode(t, rec) != "code_too_frequent" {
		t.Fatalf("bind code over hourly cap: status %d, body %s, want 429 code_too_frequent", rec.Code, rec.Body.String())
	}

	// Per-IP cap on registration codes: 20 distinct emails from one
	// IP pass, the 21st is refused, another IP is unaffected.
	mailFail := false
	restoreMail := stubVerificationMail(t, &mailFail)
	defer restoreMail()
	for i := 0; i < emailCodeSendPerIPHour; i++ {
		if err := sendVerificationCode(fmt.Sprintf("ip%d@example.com", i), "203.0.113.9"); err != nil {
			t.Fatalf("register code #%d: %v", i+1, err)
		}
	}
	if err := sendVerificationCode("ip-overflow@example.com", "203.0.113.9"); err == nil {
		t.Fatalf("register code over per-IP cap succeeded, want refusal")
	}
	if err := sendVerificationCode("ip-other@example.com", "203.0.113.10"); err != nil {
		t.Fatalf("register code from other IP: %v", err)
	}
}

// ---- Item 10: email-change re-authentication + session revocation ----

func ageSession(t *testing.T, token string) {
	t.Helper()
	if _, err := db.Exec(`UPDATE sessions SET created_at = datetime('now', '-1 hour') WHERE token = ?`, token); err != nil {
		t.Fatalf("age session: %v", err)
	}
}

func sessionExists(t *testing.T, token string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE token = ?`, token).Scan(&n); err != nil {
		t.Fatalf("count session: %v", err)
	}
	return n > 0
}

// A stolen (old) session alone cannot change the email: the current
// password is required, admins included. A successful change revokes
// other sessions, keeps the current one, and notifies the old email.
// Passwordless accounts re-authenticate with an old-email code.
func TestChangeEmailReauthAndSessionRevoke(t *testing.T) {
	openTestDB(t)
	var mailTo, mailSubject []string
	origMail := sendAccountMailFunc
	sendAccountMailFunc = func(to, subject, text string) error {
		mailTo = append(mailTo, to)
		mailSubject = append(mailSubject, subject)
		return nil
	}
	setSetting("smtp_host", "test.local")
	defer func() { sendAccountMailFunc = origMail }()

	userID, token := createLoginTestUser(t, "alice", "alice@example.com", "password123", 1)
	otherToken := createSession(userID)
	ageSession(t, token)

	rec := callBindHandler(t, handleAccountEmailCode, token, `{"email":"alice2@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("email code: status %d, body %s", rec.Code, rec.Body.String())
	}
	code := latestAccountCode(t, userID, accountChangeEmail, "alice2@example.com")

	// Old session + new-email code only: refused, email unchanged,
	// and the code is not burned.
	rec = callBindHandler(t, handleAccountUpdate, token, fmt.Sprintf(`{"email":"alice2@example.com","email_code":%q}`, code))
	if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "reauth_required" {
		t.Fatalf("email change without reauth: status %d, body %s, want 403 reauth_required", rec.Code, rec.Body.String())
	}
	var email string
	_ = db.QueryRow(`SELECT email FROM users WHERE id = ?`, userID).Scan(&email)
	if email != "alice@example.com" {
		t.Fatalf("email after refused change = %q, want alice@example.com", email)
	}
	// Wrong current password: refused.
	rec = callBindHandler(t, handleAccountUpdate, token, fmt.Sprintf(`{"email":"alice2@example.com","email_code":%q,"current_password":"wrongpass"}`, code))
	if rec.Code != http.StatusUnauthorized || bindErrCode(t, rec) != "invalid_credentials" {
		t.Fatalf("email change with wrong password: status %d, body %s, want 401 invalid_credentials", rec.Code, rec.Body.String())
	}
	// Correct current password + the same (unburned) code: succeeds.
	rec = callBindHandler(t, handleAccountUpdate, token, fmt.Sprintf(`{"email":"alice2@example.com","email_code":%q,"current_password":"password123"}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("email change with reauth: status %d, body %s", rec.Code, rec.Body.String())
	}
	_ = db.QueryRow(`SELECT email FROM users WHERE id = ?`, userID).Scan(&email)
	if email != "alice2@example.com" {
		t.Fatalf("email after change = %q, want alice2@example.com", email)
	}
	if sessionExists(t, otherToken) {
		t.Fatalf("other session survived email change")
	}
	if !sessionExists(t, token) {
		t.Fatalf("current session was revoked by email change")
	}
	notified := false
	for i, to := range mailTo {
		if to == "alice@example.com" && strings.Contains(mailSubject[i], "邮箱已修改") {
			notified = true
		}
	}
	if !notified {
		t.Fatalf("old email was not notified; mail to %v subjects %v", mailTo, mailSubject)
	}

	// Admins skip the new-email code but not re-authentication.
	adminID, adminToken := createLoginTestUser(t, "admin", "admin@example.com", "password123", 1)
	if _, err := db.Exec(`UPDATE users SET is_admin = 1 WHERE id = ?`, adminID); err != nil {
		t.Fatalf("make admin: %v", err)
	}
	ageSession(t, adminToken)
	rec = callBindHandler(t, handleAccountUpdate, adminToken, `{"email":"admin2@example.com"}`)
	if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "reauth_required" {
		t.Fatalf("admin email change without reauth: status %d, body %s, want 403 reauth_required", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleAccountUpdate, adminToken, `{"email":"admin2@example.com","current_password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin email change with password: status %d, body %s", rec.Code, rec.Body.String())
	}

	// Passwordless (Google-only) account: old-email code re-authenticates.
	res, err := db.Exec(`INSERT INTO users(email, password_hash, name, google_id, email_verified) VALUES ('gonly@example.com', NULL, 'gonly', 'google-sub-7', 1)`)
	if err != nil {
		t.Fatalf("insert passwordless user: %v", err)
	}
	gID, _ := res.LastInsertId()
	gToken := createSession(gID)
	ageSession(t, gToken)
	rec = callBindHandler(t, handleAccountEmailCode, gToken, `{"purpose":"old_email"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("old-email code: status %d, body %s", rec.Code, rec.Body.String())
	}
	oldCode := latestAccountCode(t, gID, accountChangeEmailOld, "gonly@example.com")
	rec = callBindHandler(t, handleAccountEmailCode, gToken, `{"email":"gonly2@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("new-email code: status %d, body %s", rec.Code, rec.Body.String())
	}
	newCode := latestAccountCode(t, gID, accountChangeEmail, "gonly2@example.com")
	rec = callBindHandler(t, handleAccountUpdate, gToken, fmt.Sprintf(`{"email":"gonly2@example.com","email_code":%q}`, newCode))
	if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "reauth_required" {
		t.Fatalf("passwordless change without old-email code: status %d, body %s, want 403 reauth_required", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleAccountUpdate, gToken, fmt.Sprintf(`{"email":"gonly2@example.com","email_code":%q,"old_email_code":%q}`, newCode, oldCode))
	if rec.Code != http.StatusOK {
		t.Fatalf("passwordless change with old-email code: status %d, body %s", rec.Code, rec.Body.String())
	}
}

// Changing the password revokes every other session, keeping the
// session that requested the change code.
func TestChangePasswordRevokesOtherSessions(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()
	userID, token := createLoginTestUser(t, "henry", "henry@example.com", "password123", 1)
	otherToken := createSession(userID)

	rec := callBindHandler(t, handleAccountPasswordCode, token, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("password code: status %d, body %s", rec.Code, rec.Body.String())
	}
	code := latestAccountCode(t, userID, accountChangePassword, "henry@example.com")
	rec = callBindHandler(t, handleChangePassword, token, fmt.Sprintf(
		`{"current_password":"password123","new_password":"newpass456","confirm_password":"newpass456","code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("password change: status %d, body %s", rec.Code, rec.Body.String())
	}
	if sessionExists(t, otherToken) {
		t.Fatalf("other session survived password change")
	}
	if !sessionExists(t, token) {
		t.Fatalf("current session was revoked by password change")
	}
}

// ---- Item 11: Google claims and association rules ----

func validGoogleInfo() *googleTokenInfo {
	return &googleTokenInfo{
		Aud: "test-client", Iss: "https://accounts.google.com",
		Email: "guser@example.com", EmailVerified: true,
		Sub: "google-sub-1", Name: "G User",
		Exp: googleInt64(time.Now().Add(time.Hour).Unix()),
	}
}

func TestGoogleTokenClaimValidation(t *testing.T) {
	if err := validGoogleInfo().validateClaims(); err != nil {
		t.Fatalf("valid claims rejected: %v", err)
	}
	for name, mutate := range map[string]func(*googleTokenInfo){
		"bad issuer":       func(d *googleTokenInfo) { d.Iss = "https://evil.example.com" },
		"empty issuer":     func(d *googleTokenInfo) { d.Iss = "" },
		"empty sub":        func(d *googleTokenInfo) { d.Sub = "" },
		"unverified email": func(d *googleTokenInfo) { d.EmailVerified = false },
		"empty email":      func(d *googleTokenInfo) { d.Email = "" },
		"missing exp":      func(d *googleTokenInfo) { d.Exp = 0 },
		"expired":          func(d *googleTokenInfo) { d.Exp = googleInt64(time.Now().Add(-time.Minute).Unix()) },
	} {
		d := validGoogleInfo()
		mutate(d)
		if err := d.validateClaims(); err == nil {
			t.Fatalf("%s: claims accepted, want rejection", name)
		}
	}
	// tokeninfo wire shape: email_verified and exp as strings.
	var d googleTokenInfo
	raw := fmt.Sprintf(`{"aud":"test-client","iss":"accounts.google.com","email":"guser@example.com","email_verified":"true","sub":"google-sub-1","exp":"%d"}`,
		time.Now().Add(time.Hour).Unix())
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatalf("decode tokeninfo shape: %v", err)
	}
	if err := d.validateClaims(); err != nil {
		t.Fatalf("tokeninfo-shaped claims rejected: %v", err)
	}
	raw = fmt.Sprintf(`{"aud":"test-client","iss":"accounts.google.com","email":"guser@example.com","email_verified":false,"sub":"google-sub-1","exp":%d}`,
		time.Now().Add(time.Hour).Unix())
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatalf("decode unverified shape: %v", err)
	}
	if err := d.validateClaims(); err == nil {
		t.Fatalf("email_verified=false accepted")
	}
}

// verifyGoogleToken against a stubbed tokeninfo endpoint: string exp
// in the past and unverified email are rejected end to end.
func TestVerifyGoogleTokenEndpoint(t *testing.T) {
	t.Setenv("GOOGLE_CLIENT_ID", "test-client")
	orig := http.DefaultTransport
	defer func() { http.DefaultTransport = orig }()
	respond := func(body string) {
		http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(body)),
				Header:     make(http.Header),
				Request:    req,
			}, nil
		})
	}
	respond(fmt.Sprintf(`{"aud":"test-client","iss":"https://accounts.google.com","email":"guser@example.com","email_verified":"true","sub":"google-sub-1","exp":"%d"}`,
		time.Now().Add(-time.Hour).Unix()))
	if _, err := verifyGoogleToken("fake"); err == nil {
		t.Fatalf("expired tokeninfo response accepted")
	}
	respond(fmt.Sprintf(`{"aud":"test-client","iss":"https://accounts.google.com","email":"guser@example.com","email_verified":"false","sub":"google-sub-1","exp":"%d"}`,
		time.Now().Add(time.Hour).Unix()))
	if _, err := verifyGoogleToken("fake"); err == nil {
		t.Fatalf("unverified-email tokeninfo response accepted")
	}
	respond(fmt.Sprintf(`{"aud":"other-client","iss":"https://accounts.google.com","email":"guser@example.com","email_verified":"true","sub":"google-sub-1","exp":"%d"}`,
		time.Now().Add(time.Hour).Unix()))
	if _, err := verifyGoogleToken("fake"); err == nil {
		t.Fatalf("wrong-audience tokeninfo response accepted")
	}
	respond(fmt.Sprintf(`{"aud":"test-client","iss":"https://accounts.google.com","email":"guser@example.com","email_verified":"true","sub":"google-sub-1","exp":"%d"}`,
		time.Now().Add(time.Hour).Unix()))
	if _, err := verifyGoogleToken("fake"); err != nil {
		t.Fatalf("valid tokeninfo response rejected: %v", err)
	}
}

// Email fallback association: refused for a different bound google_id,
// after an explicit unbind, and for unverified password accounts;
// allowed for a never-bound verified account.
func TestGoogleAuthAssociationRules(t *testing.T) {
	setup := func(t *testing.T) func() {
		openTestDB(t)
		restore := stubBindDeps(t)
		verifyGoogleTokenFunc = func(string) (*googleTokenInfo, error) { return validGoogleInfo(), nil }
		return restore
	}

	t.Run("different google_id refused", func(t *testing.T) {
		defer setup(t)()
		if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, google_id, email_verified)
			VALUES ('guser@example.com', 'x', 'guser', 'google-sub-other', 1)`); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		rec := callBindHandler(t, handleGoogleAuth, "", `{"credential":"fake"}`)
		if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "google_not_bound" {
			t.Fatalf("google login: status %d, body %s, want 403 google_not_bound", rec.Code, rec.Body.String())
		}
		var gid string
		_ = db.QueryRow(`SELECT google_id FROM users WHERE email = 'guser@example.com'`).Scan(&gid)
		if gid != "google-sub-other" {
			t.Fatalf("google_id = %q, want unchanged google-sub-other", gid)
		}
	})

	t.Run("after unbind no email fallback", func(t *testing.T) {
		defer setup(t)()
		res, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified)
			VALUES ('guser@example.com', 'x', 'guser', 1)`)
		if err != nil {
			t.Fatalf("insert user: %v", err)
		}
		uid, _ := res.LastInsertId()
		if _, err := db.Exec(`INSERT INTO unbound_logins(provider, provider_id, user_id) VALUES ('google', 'google-sub-old', ?)`, uid); err != nil {
			t.Fatalf("insert unbound row: %v", err)
		}
		rec := callBindHandler(t, handleGoogleAuth, "", `{"credential":"fake"}`)
		if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "google_not_bound" {
			t.Fatalf("google login after unbind with another identity: status %d, body %s, want 403 google_not_bound", rec.Code, rec.Body.String())
		}
	})

	t.Run("unverified password account refused", func(t *testing.T) {
		defer setup(t)()
		if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified)
			VALUES ('guser@example.com', 'x', 'guser', 0)`); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		rec := callBindHandler(t, handleGoogleAuth, "", `{"credential":"fake"}`)
		if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "google_not_bound" {
			t.Fatalf("google login to unverified account: status %d, body %s, want 403 google_not_bound", rec.Code, rec.Body.String())
		}
	})

	t.Run("never-bound verified account auto-links", func(t *testing.T) {
		defer setup(t)()
		if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified)
			VALUES ('guser@example.com', 'x', 'guser', 1)`); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		rec := callBindHandler(t, handleGoogleAuth, "", `{"credential":"fake"}`)
		if rec.Code != http.StatusOK || bindJSONField(t, rec, "token") == "" {
			t.Fatalf("google auto-link login: status %d, body %s, want 200 with token", rec.Code, rec.Body.String())
		}
		var gid string
		_ = db.QueryRow(`SELECT google_id FROM users WHERE email = 'guser@example.com'`).Scan(&gid)
		if gid != "google-sub-1" {
			t.Fatalf("google_id = %q, want google-sub-1", gid)
		}
	})
}
