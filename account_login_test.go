package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Login by username or email, username read-only, email/password changes
// behind a 6-digit email code. Mail is stubbed; codes are read back from
// the test database (test data only).
func TestLoginByUsernameOrEmail(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	aliceID, _ := createLoginTestUser(t, "alice", "alice@example.com", "password123", 1)

	// Username login works.
	rec := callBindHandler(t, handleLogin, "", `{"login":"alice","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login by username: status %d, body %s", rec.Code, rec.Body.String())
	}
	// Email login works, case-insensitively.
	rec = callBindHandler(t, handleLogin, "", `{"login":"ALICE@EXAMPLE.COM","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login by email: status %d, body %s", rec.Code, rec.Body.String())
	}
	// Old clients sending "email" still work.
	rec = callBindHandler(t, handleLogin, "", `{"email":"alice@example.com","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login by legacy email field: status %d, body %s", rec.Code, rec.Body.String())
	}
	// Wrong password, unknown id: one unified error, no hint which part.
	for _, body := range []string{
		`{"login":"alice","password":"wrongpass"}`,
		`{"login":"nobody","password":"password123"}`,
		`{"login":"alice@example.com","password":"wrongpass"}`,
	} {
		rec = callBindHandler(t, handleLogin, "", body)
		if rec.Code != http.StatusUnauthorized || bindErrCode(t, rec) != "invalid_credentials" {
			t.Fatalf("login %s: status %d, body %s, want 401 invalid_credentials", body, rec.Code, rec.Body.String())
		}
	}
	// Ambiguous username (two rows share the name): username login fails
	// safely, email login still works.
	if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified) VALUES (?, ?, 'alice', 1)`,
		"alice2@example.com", mustHash(t, "password123")); err != nil {
		t.Fatalf("insert duplicate-name user: %v", err)
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"alice","password":"password123"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("ambiguous username login: status %d, want 401", rec.Code)
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"alice@example.com","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("email login after duplicate name: status %d, body %s", rec.Code, rec.Body.String())
	}
	_ = aliceID

	// Unverified account: login by username reports email_not_verified
	// and returns the email so the client can open the verify step.
	createLoginTestUser(t, "bob", "bob@example.com", "password123", 0)
	rec = callBindHandler(t, handleLogin, "", `{"login":"bob","password":"password123"}`)
	if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "email_not_verified" {
		t.Fatalf("unverified login: status %d, body %s, want 403 email_not_verified", rec.Code, rec.Body.String())
	}
	if got := bindJSONField(t, rec, "email"); got != "bob@example.com" {
		t.Fatalf("unverified login email field = %q, want bob@example.com", got)
	}
}

func TestUsernameReadonly(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	_, token := createLoginTestUser(t, "alice", "alice@example.com", "password123", 1)
	// Any attempt to set a different username is rejected.
	rec := callBindHandler(t, handleAccountUpdate, token, `{"name":"mallory"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "username_readonly" {
		t.Fatalf("rename: status %d, body %s, want 400 username_readonly", rec.Code, rec.Body.String())
	}
	var name string
	_ = db.QueryRow(`SELECT name FROM users WHERE email = 'alice@example.com'`).Scan(&name)
	if name != "alice" {
		t.Fatalf("name after rejected rename = %q, want alice", name)
	}
	// Sending the current name back is a no-op; other fields still save.
	rec = callBindHandler(t, handleAccountUpdate, token, `{"name":"alice","telegram_username":"@alice_tg"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("save with same name: status %d, body %s", rec.Code, rec.Body.String())
	}
	var tg *string
	_ = db.QueryRow(`SELECT telegram_username FROM users WHERE email = 'alice@example.com'`).Scan(&tg)
	if tg == nil || *tg != "alice_tg" {
		t.Fatalf("telegram_username = %v, want alice_tg", tg)
	}
}

func TestChangeEmailFlow(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	userID, token := createLoginTestUser(t, "alice", "alice@example.com", "password123", 1)
	createLoginTestUser(t, "bob", "bob@example.com", "password123", 1)

	// Taken address: no code is sent.
	rec := callBindHandler(t, handleAccountEmailCode, token, `{"email":"bob@example.com"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "email_taken" {
		t.Fatalf("code to taken email: status %d, body %s, want 400 email_taken", rec.Code, rec.Body.String())
	}
	// Same-as-current address is rejected too.
	rec = callBindHandler(t, handleAccountEmailCode, token, `{"email":"alice@example.com"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code to current email: status %d, want 400", rec.Code)
	}
	// Send a code to the new address; immediate resend is rate-limited.
	rec = callBindHandler(t, handleAccountEmailCode, token, `{"email":"alice2@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("email code: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleAccountEmailCode, token, `{"email":"alice2@example.com"}`)
	if rec.Code != http.StatusTooManyRequests || bindErrCode(t, rec) != "code_too_frequent" {
		t.Fatalf("resend within 60s: status %d, body %s, want 429 code_too_frequent", rec.Code, rec.Body.String())
	}
	code := latestAccountCode(t, userID, accountChangeEmail, "alice2@example.com")
	// Wrong code fails and the email does not change.
	rec = callBindHandler(t, handleAccountUpdate, token, `{"email":"alice2@example.com","email_code":"000000","current_password":"password123"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("email change with wrong code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}
	// A code sent to one address cannot be spent on another address.
	rec = callBindHandler(t, handleAccountUpdate, token, `{"email":"alice3@example.com","current_password":"password123","email_code":`+fmt.Sprintf("%q", code)+`}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("code spent on another address: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}
	// Correct code changes the email (and marks it verified).
	rec = callBindHandler(t, handleAccountUpdate, token, fmt.Sprintf(`{"email":"alice2@example.com","current_password":"password123","email_code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("email change: status %d, body %s", rec.Code, rec.Body.String())
	}
	var email string
	var verified int
	_ = db.QueryRow(`SELECT email, email_verified FROM users WHERE id = ?`, userID).Scan(&email, &verified)
	if email != "alice2@example.com" || verified != 1 {
		t.Fatalf("after change: email=%q verified=%d, want alice2@example.com/1", email, verified)
	}
	// The code is single-use.
	rec = callBindHandler(t, handleAccountUpdate, token, fmt.Sprintf(`{"email":"alice3@example.com","current_password":"password123","email_code":%q}`, code))
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("reused code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}
	// New email logs in, old email does not.
	rec = callBindHandler(t, handleLogin, "", `{"login":"alice2@example.com","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login with new email: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"alice@example.com","password":"password123"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login with old email: status %d, want 401", rec.Code)
	}
	// Expired code fails with code_expired.
	rec = callBindHandler(t, handleAccountEmailCode, token, `{"email":"alice3@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("email code #2: status %d, body %s", rec.Code, rec.Body.String())
	}
	code = latestAccountCode(t, userID, accountChangeEmail, "alice3@example.com")
	if _, err := db.Exec(`UPDATE account_change_codes SET expires_at = datetime('now', '-1 minute') WHERE user_id = ? AND kind = ? AND target_email = ? AND used = 0`,
		userID, accountChangeEmail, "alice3@example.com"); err != nil {
		t.Fatalf("expire code: %v", err)
	}
	rec = callBindHandler(t, handleAccountUpdate, token, fmt.Sprintf(`{"email":"alice3@example.com","current_password":"password123","email_code":%q}`, code))
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "code_expired" {
		t.Fatalf("expired code: status %d, body %s, want 400 code_expired", rec.Code, rec.Body.String())
	}
}

func TestChangePasswordFlow(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	userID, token := createLoginTestUser(t, "alice", "alice@example.com", "password123", 1)

	// No code at all: rejected.
	rec := callBindHandler(t, handleChangePassword, token, `{"current_password":"password123","new_password":"newpass456","confirm_password":"newpass456"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("password change without code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}
	// Send the code.
	rec = callBindHandler(t, handleAccountPasswordCode, token, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("password code: status %d, body %s", rec.Code, rec.Body.String())
	}
	code := latestAccountCode(t, userID, accountChangePassword, "alice@example.com")
	// Wrong current password: rejected, and the code is NOT consumed.
	rec = callBindHandler(t, handleChangePassword, token, fmt.Sprintf(`{"current_password":"wrongpass","new_password":"newpass456","confirm_password":"newpass456","code":%q}`, code))
	if rec.Code != http.StatusUnauthorized || bindErrCode(t, rec) != "invalid_credentials" {
		t.Fatalf("wrong current password: status %d, body %s, want 401 invalid_credentials", rec.Code, rec.Body.String())
	}
	// Wrong code: rejected.
	rec = callBindHandler(t, handleChangePassword, token, `{"current_password":"password123","new_password":"newpass456","confirm_password":"newpass456","code":"000000"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("wrong code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}
	// The untouched code still works with the right current password.
	rec = callBindHandler(t, handleChangePassword, token, fmt.Sprintf(`{"current_password":"password123","new_password":"newpass456","confirm_password":"newpass456","code":%q}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("password change: status %d, body %s", rec.Code, rec.Body.String())
	}
	// New password logs in, old password does not.
	rec = callBindHandler(t, handleLogin, "", `{"login":"alice","password":"newpass456"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login with new password: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"alice","password":"password123"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login with old password: status %d, want 401", rec.Code)
	}
	// 5 wrong codes lock the attempt. (Backdate past the 60s cooldown,
	// which is counted from creation even for used codes.)
	if _, err := db.Exec(`UPDATE account_change_codes SET created_at = datetime('now', '-61 seconds') WHERE user_id = ?`, userID); err != nil {
		t.Fatalf("backdate account codes: %v", err)
	}
	rec = callBindHandler(t, handleAccountPasswordCode, token, `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("password code #2: status %d, body %s", rec.Code, rec.Body.String())
	}
	for i := 0; i < 4; i++ {
		rec = callBindHandler(t, handleChangePassword, token, `{"current_password":"newpass456","new_password":"newpass789","confirm_password":"newpass789","code":"000000"}`)
		if got := bindErrCode(t, rec); got != "invalid_code" {
			t.Fatalf("wrong code %d: error %q, want invalid_code", i+1, got)
		}
	}
	rec = callBindHandler(t, handleChangePassword, token, `{"current_password":"newpass456","new_password":"newpass789","confirm_password":"newpass789","code":"000000"}`)
	if got := bindErrCode(t, rec); got != "code_locked" {
		t.Fatalf("5th wrong code: error %q, want code_locked", got)
	}
	// Passwordless (Google-only) accounts cannot change a password they
	// do not have.
	if _, err := db.Exec(`INSERT INTO users(email, password_hash, name, google_id, email_verified) VALUES ('g@example.com', NULL, 'guser', 'google-sub-9', 1)`); err != nil {
		t.Fatalf("insert google-only user: %v", err)
	}
	var gid int64
	_ = db.QueryRow(`SELECT id FROM users WHERE email = 'g@example.com'`).Scan(&gid)
	gtoken := createSession(gid)
	rec = callBindHandler(t, handleChangePassword, gtoken, `{"current_password":"","new_password":"newpass456","confirm_password":"newpass456","code":"000000"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("passwordless change: status %d, want 401", rec.Code)
	}
}

// Admins change their own email/password without a verification code;
// the current password is still required for a password change, a taken
// new email is still rejected, and regular users still need a code.
func TestAdminChangeNoCode(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	adminID, adminToken := createLoginTestUser(t, "admin", "admin@example.com", "password123", 1)
	if _, err := db.Exec(`UPDATE users SET is_admin = 1 WHERE id = ?`, adminID); err != nil {
		t.Fatalf("make admin: %v", err)
	}
	_, userToken := createLoginTestUser(t, "alice", "alice@example.com", "password123", 1)

	// Admin changes email with no code but the current password: succeeds.
	rec := callBindHandler(t, handleAccountUpdate, adminToken, `{"email":"admin2@example.com"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("admin email change without password: status %d, want 401", rec.Code)
	}
	rec = callBindHandler(t, handleAccountUpdate, adminToken, `{"email":"admin2@example.com","current_password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin email change without code: status %d, body %s, want 200", rec.Code, rec.Body.String())
	}
	var email string
	_ = db.QueryRow(`SELECT email FROM users WHERE id = ?`, adminID).Scan(&email)
	if email != "admin2@example.com" {
		t.Fatalf("admin email = %q, want admin2@example.com", email)
	}
	// Admin changing to a taken email still fails.
	rec = callBindHandler(t, handleAccountUpdate, adminToken, `{"email":"alice@example.com","current_password":"password123"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "email_taken" {
		t.Fatalf("admin email to taken: status %d, body %s, want 400 email_taken", rec.Code, rec.Body.String())
	}
	// Admin changes password with no code: succeeds with the right
	// current password...
	rec = callBindHandler(t, handleChangePassword, adminToken, `{"current_password":"password123","new_password":"newpass456","confirm_password":"newpass456"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin password change without code: status %d, body %s, want 200", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"admin","password":"newpass456"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login with new password: status %d, body %s", rec.Code, rec.Body.String())
	}
	// ...but a wrong current password is still rejected.
	rec = callBindHandler(t, handleChangePassword, adminToken, `{"current_password":"wrongpass","new_password":"newpass789","confirm_password":"newpass789"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("admin wrong current password: status %d, want 401", rec.Code)
	}
	// Regular users are unchanged: no code, no change.
	rec = callBindHandler(t, handleAccountUpdate, userToken, `{"email":"alice2@example.com","current_password":"password123"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("user email change without code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleChangePassword, userToken, `{"current_password":"password123","new_password":"newpass456","confirm_password":"newpass456"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("user password change without code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}
}

func TestRegisterNameUnique(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	createLoginTestUser(t, "alice", "alice@example.com", "password123", 1)
	// Duplicate username at registration is rejected (usernames are a
	// login credential). Turnstile is unconfigured in tests, so a
	// duplicate-name registration must fail with name_taken, not with
	// a turnstile error — register checks the name before Turnstile.
	rec := callBindHandler(t, handleRegister, "", `{"email":"alice2@example.com","password":"password123","name":"alice"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "name_taken" {
		t.Fatalf("duplicate name register: status %d, body %s, want 400 name_taken", rec.Code, rec.Body.String())
	}
}

// Registration requires both email and username; the username is
// validated (no "@"/whitespace, max 64 chars) and a custom username is
// stored and usable for login.
func TestRegisterNameRequired(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	// Missing email: rejected.
	rec := callBindHandler(t, handleRegister, "", `{"email":"","password":"password123","name":"bob"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_email" {
		t.Fatalf("missing email register: status %d, body %s, want 400 invalid_email", rec.Code, rec.Body.String())
	}
	// Missing username: rejected, never silently replaced by the email
	// prefix (the frontend pre-fills it, but the backend must not).
	for _, body := range []string{
		`{"email":"bob@example.com","password":"password123","name":""}`,
		`{"email":"bob@example.com","password":"password123","name":"   "}`,
		`{"email":"bob@example.com","password":"password123"}`,
	} {
		rec = callBindHandler(t, handleRegister, "", body)
		if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "username_required" {
			t.Fatalf("missing name register %s: status %d, body %s, want 400 username_required", body, rec.Code, rec.Body.String())
		}
	}
	// Bad username shapes are rejected.
	for _, body := range []string{
		`{"email":"bob@example.com","password":"password123","name":"bob smith"}`,
		`{"email":"bob@example.com","password":"password123","name":"bob@example.com"}`,
		`{"email":"bob@example.com","password":"password123","name":"` + strings.Repeat("x", 65) + `"}`,
	} {
		rec = callBindHandler(t, handleRegister, "", body)
		if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_username" {
			t.Fatalf("bad name register %s: status %d, body %s, want 400 invalid_username", body, rec.Code, rec.Body.String())
		}
	}

	// A custom username registers fine (first user: auto-verified, no
	// verification email) and works for login, as does the email.
	stubTurnstileOK(t)
	rec = callBindHandler(t, handleRegister, "", `{"email":"bob@example.com","password":"password123","name":"bobby","turnstileToken":"test-token"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("custom name register: status %d, body %s, want 200", rec.Code, rec.Body.String())
	}
	var stored string
	if err := db.QueryRow(`SELECT name FROM users WHERE email = 'bob@example.com'`).Scan(&stored); err != nil || stored != "bobby" {
		t.Fatalf("stored name = %q, err %v, want bobby", stored, err)
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"bobby","password":"password123","turnstileToken":"test-token"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login by custom username: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"bob@example.com","password":"password123","turnstileToken":"test-token"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login by email: status %d, body %s", rec.Code, rec.Body.String())
	}
}

// stubTurnstileOK makes Turnstile verification succeed by answering the
// Cloudflare siteverify call with {"success":true}. Test data only.
func stubTurnstileOK(t *testing.T) {
	t.Helper()
	t.Setenv("TURNSTILE_SECRET_KEY", "test-secret")
	orig := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"success":true}`)),
			Header:     make(http.Header),
			Request:    req,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = orig })
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// ---- helpers ----

func mustHash(t *testing.T, password string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	return string(h)
}

func createLoginTestUser(t *testing.T, name, email, password string, verified int) (int64, string) {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users(email, password_hash, name, email_verified) VALUES (?, ?, ?, ?)`,
		email, mustHash(t, password), name, verified)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	id, _ := res.LastInsertId()
	return id, createSession(id)
}

// stubAccountMail stubs the outgoing mail for account-change codes and
// enables the SMTP check, mirroring stubBindDeps.
func stubAccountMail(t *testing.T) func() {
	t.Helper()
	origMail := sendAccountMailFunc
	sendAccountMailFunc = func(to, subject, text string) error { return nil }
	setSetting("smtp_host", "test.local")
	return func() { sendAccountMailFunc = origMail }
}

func latestAccountCode(t *testing.T, userID int64, kind, targetEmail string) string {
	t.Helper()
	var code string
	if err := db.QueryRow(`SELECT code FROM account_change_codes WHERE user_id = ? AND kind = ? AND target_email = ? AND used = 0 ORDER BY id DESC LIMIT 1`,
		userID, kind, targetEmail).Scan(&code); err != nil {
		t.Fatalf("no account code: %v", err)
	}
	return code
}

// Short passwords must still log in: the login form no longer enforces a
// minimum length (the default admin password is 5 characters), while
// registration still requires 8+.
func TestLoginShortPassword(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	createLoginTestUser(t, "admin", "admin", "admin", 1)

	// 5-character password logs in by username and by legacy email field.
	for _, body := range []string{
		`{"login":"admin","password":"admin"}`,
		`{"email":"admin","password":"admin"}`,
	} {
		rec := callBindHandler(t, handleLogin, "", body)
		if rec.Code != http.StatusOK {
			t.Fatalf("short-password login %s: status %d, body %s", body, rec.Code, rec.Body.String())
		}
	}
	// A wrong short password still fails.
	rec := callBindHandler(t, handleLogin, "", `{"login":"admin","password":"wrong"}`)
	if rec.Code != http.StatusUnauthorized || bindErrCode(t, rec) != "invalid_credentials" {
		t.Fatalf("wrong short password: status %d, body %s, want 401 invalid_credentials", rec.Code, rec.Body.String())
	}
	// Registration with a short password is still rejected.
	rec = callBindHandler(t, handleRegister, "", `{"email":"new@example.com","name":"newuser","password":"short","turnstileToken":"x"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "password_too_short" {
		t.Fatalf("short-password register: status %d, body %s, want 400 password_too_short", rec.Code, rec.Body.String())
	}
}

// The login/register password input must not carry an unconditional
// minlength: the login form has to accept short passwords (the default
// admin password is 5 characters). Registration keeps its 8-character
// minimum, gated on the register mode. The check is scoped to the
// login/register template inside renderAuthPage — the forgot-password
// step lives in the same function but sets a *new* password, so its
// unconditional minlength=8 is legitimate and is excluded here.
func TestAuthFormPasswordMinlength(t *testing.T) {
	src, err := os.ReadFile("public/app.js")
	if err != nil {
		t.Fatalf("read public/app.js: %v", err)
	}
	js := string(src)
	start := strings.Index(js, "async function renderAuthPage(view, mode) {")
	end := strings.Index(js[start:], "// ---------------- account ----------------")
	if start < 0 || end < 0 {
		t.Fatalf("renderAuthPage not found in public/app.js")
	}
	authJS := js[start : start+end]
	fs := strings.Index(authJS, "function showForgotStep() {")
	fe := strings.Index(authJS[fs:], "const forgotLink = document.getElementById('forgotLink');")
	if fs < 0 || fe < 0 {
		t.Fatalf("showForgotStep not found in renderAuthPage")
	}
	authJS = authJS[:fs] + authJS[fs+fe:]
	if strings.Contains(authJS, `required minlength="8"`) {
		t.Fatalf("auth form password input still has an unconditional minlength=8")
	}
	if !strings.Contains(authJS, `${isLogin ? '' : ' minlength="8"'}`) {
		t.Fatalf("register form lost its minlength=8")
	}
}

// Site stats lives inside system settings now: no standalone admin sidebar
// tab, a stats sub-tab in settings, and the old #/admin?tab=stats route
// redirects into settings.
func TestSiteStatsInsideSettings(t *testing.T) {
	src, err := os.ReadFile("public/app.js")
	if err != nil {
		t.Fatalf("read public/app.js: %v", err)
	}
	js := string(src)
	// Admin sidebar must not carry a standalone stats tab any more: find
	// the adminTabs list (the one next to adminScrape/adminProviders) and
	// assert it has no stats entry.
	lines := strings.Split(js, "\n")
	sidebarFound := false
	for _, ln := range lines {
		if strings.Contains(ln, "adminScrape") && strings.Contains(ln, "adminProviders") {
			sidebarFound = true
			if strings.Contains(ln, "'stats'") {
				t.Fatalf("admin sidebar still has a standalone stats tab: %s", strings.TrimSpace(ln))
			}
		}
	}
	if !sidebarFound {
		t.Fatalf("admin sidebar tab list not found")
	}
	// Settings sub-tabs include stats (labelled with the existing siteStats key).
	if !strings.Contains(js, `['stats', 'siteStats']`) {
		t.Fatalf("settings sub-tabs do not include stats")
	}
	// Settings must accept stats as a sub page and render stats into it.
	// (Tags/cards are top-level admin tabs now, so they are no longer in
	// the settings sub-page whitelist.)
	if !strings.Contains(js, `'navigation', 'stats'].includes(initialSub)`) {
		t.Fatalf("settings does not accept 'stats' as a sub page")
	}
	if !strings.Contains(js, `} else if (sub === 'stats') {`) {
		t.Fatalf("settings does not render the stats sub page")
	}
	// Old standalone stats route redirects into settings.
	if !strings.Contains(js, `if (tab === 'stats') { location.hash = '#/admin?tab=settings&sub=stats'; return; }`) {
		t.Fatalf("old #/admin?tab=stats route does not redirect into settings")
	}
}
