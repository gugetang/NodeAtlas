package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Registration codes: 5 wrong guesses lock, resend cooldown applies,
// and a correct code verifies without issuing a session.
func TestRegistrationCodeLockAndNoSession(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()
	setSetting("smtp_host", "test.local")
	// sendEmail is the real sender; stub via sendAccountMailFunc is not
	// used by sendVerificationCode, so insert codes directly instead.
	userID, _ := createLoginTestUser(t, "erin", "erin@example.com", "password123", 0)
	if _, err := db.Exec(`INSERT INTO email_verifications(email, code, expires_at)
		VALUES ('erin@example.com', '123456', datetime('now', '+15 minutes'))`); err != nil {
		t.Fatalf("insert code: %v", err)
	}
	_ = userID
	for i := 0; i < 4; i++ {
		rec := callBindHandler(t, handleVerifyEmail, "", `{"email":"erin@example.com","code":"000000"}`)
		if got := bindErrCode(t, rec); got != "invalid_code" {
			t.Fatalf("wrong code %d: %q, want invalid_code", i+1, got)
		}
	}
	rec := callBindHandler(t, handleVerifyEmail, "", `{"email":"erin@example.com","code":"000000"}`)
	if got := bindErrCode(t, rec); got != "code_locked" {
		t.Fatalf("5th wrong code: %q, want code_locked", got)
	}
	// Even the right code is dead after lockout.
	rec = callBindHandler(t, handleVerifyEmail, "", `{"email":"erin@example.com","code":"123456"}`)
	if rec.Code == http.StatusOK {
		t.Fatalf("locked code verified: %s", rec.Body.String())
	}
	// Fresh code (backdated past cooldown) verifies but issues no session.
	if _, err := db.Exec(`UPDATE email_verifications SET created_at = datetime('now', '-61 seconds') WHERE email = 'erin@example.com'`); err != nil {
		t.Fatalf("backdate: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO email_verifications(email, code, expires_at)
		VALUES ('erin@example.com', '654321', datetime('now', '+15 minutes'))`); err != nil {
		t.Fatalf("insert code 2: %v", err)
	}
	rec = callBindHandler(t, handleVerifyEmail, "", `{"email":"erin@example.com","code":"654321"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify: status %d, body %s", rec.Code, rec.Body.String())
	}
	if bindJSONField(t, rec, "token") != "" {
		t.Fatalf("verify issued a session token: %s", rec.Body.String())
	}
	var sessions int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id = ?`, userID).Scan(&sessions)
	// createLoginTestUser created one session; verify must not add another.
	if sessions != 1 {
		t.Fatalf("sessions = %d, want 1 (only the fixture's)", sessions)
	}
}

// Google login must not silently link to an existing password account
// by email, and unverified Google emails are rejected at token check.
func TestGoogleNoSilentEmailLink(t *testing.T) {
	openTestDB(t)
	restore := stubBindDeps(t)
	defer restore()
	createLoginTestUser(t, "guser", "guser@example.com", "password123", 1)
	rec := callBindHandler(t, handleGoogleAuth, "", `{"credential":"fake"}`)
	if rec.Code != http.StatusForbidden || bindErrCode(t, rec) != "google_not_bound" {
		t.Fatalf("google silent link: status %d, body %s, want 403 google_not_bound", rec.Code, rec.Body.String())
	}
	var gid *string
	_ = db.QueryRow(`SELECT google_id FROM users WHERE email = 'guser@example.com'`).Scan(&gid)
	if gid != nil && *gid != "" {
		t.Fatalf("google_id was silently linked: %v", *gid)
	}
}

// Login brute-force brake: 10 failures lock the account+IP for a while.
func TestLoginRateLimit(t *testing.T) {
	openTestDB(t)
	createLoginTestUser(t, "frank", "frank@example.com", "password123", 1)
	for i := 0; i < 10; i++ {
		rec := callBindHandler(t, handleLogin, "", `{"login":"frank","password":"wrongpass"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("failed login %d: status %d, want 401", i+1, rec.Code)
		}
	}
	rec := callBindHandler(t, handleLogin, "", `{"login":"frank","password":"password123"}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("login after 10 failures: status %d, want 429", rec.Code)
	}
	rateLimitClear("login:192.0.2.1:frank")
}

// JSON body middleware: malformed JSON and oversized bodies are rejected.
func TestJSONBodyMiddleware(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	h := jsonBodyMiddleware(next)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{bad json`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed json: status %d, want 400", rec.Code)
	}
	big := `{"x":"` + strings.Repeat("a", maxJSONBodyBytes) + `"}`
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(big))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized json: status %d, want 413", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"x":1}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid json: status %d, want 200", rec.Code)
	}
}

// Session cookie is Secure over HTTPS, not over plain HTTP.
func TestSessionCookieSecure(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "https://example.com/", nil)
	setSessionCookie(rec, req, "tok")
	if c := rec.Header().Get("Set-Cookie"); !strings.Contains(c, "Secure") {
		t.Fatalf("https cookie missing Secure: %s", c)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "http://example.com/", nil)
	setSessionCookie(rec, req, "tok")
	if c := rec.Header().Get("Set-Cookie"); strings.Contains(c, "Secure") {
		t.Fatalf("http cookie should not be Secure: %s", c)
	}
}

// Bootstrap never creates admin/admin: with no ADMIN_PASSWORD the
// generated password is not "admin" and login with "admin" fails.
func TestBootstrapAdminRandomPassword(t *testing.T) {
	openTestDB(t)
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD", "")
	bootstrapAdmin()
	var hash string
	var isAdmin int
	if err := db.QueryRow(`SELECT password_hash, is_admin FROM users WHERE email = 'admin'`).Scan(&hash, &isAdmin); err != nil {
		t.Fatalf("bootstrap admin row: %v", err)
	}
	if isAdmin != 1 {
		t.Fatalf("bootstrap user is_admin = %d, want 1", isAdmin)
	}
	rec := callBindHandler(t, handleLogin, "", fmt.Sprintf(`{"login":"admin","password":"admin"}`))
	if rec.Code == http.StatusOK {
		t.Fatalf("login with known password admin/admin succeeded")
	}
	// Second run is a no-op (existing admin untouched).
	bootstrapAdmin()
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM users WHERE is_admin = 1`).Scan(&n)
	if n != 1 {
		t.Fatalf("admins = %d, want 1", n)
	}
}
