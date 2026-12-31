package main

import (
	"fmt"
	"net/http"
	"testing"
)

// Password recovery: code to the registered email, reset behind the
// code, sessions dropped, unverified accounts unblocked. Mail is
// stubbed; codes are read back from the test database (test data only).
func TestForgotPasswordFlow(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	carolID, carolToken := createLoginTestUser(t, "carol", "carol@example.com", "oldpassword123", 1)

	// Unknown account: same generic ok, no enumeration, no email leaked.
	rec := callBindHandler(t, handleForgotCode, "", `{"account":"nobody"}`)
	if rec.Code != http.StatusOK || bindJSONField(t, rec, "email") != "" {
		t.Fatalf("forgot code for unknown account: status %d, body %s, want generic 200 without email", rec.Code, rec.Body.String())
	}

	// Send the code by username; the response does not contain the email.
	rec = callBindHandler(t, handleForgotCode, "", `{"account":"carol"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot code: status %d, body %s", rec.Code, rec.Body.String())
	}
	if got := bindJSONField(t, rec, "email"); got != "" {
		t.Fatalf("forgot code email field = %q, want empty (no leak)", got)
	}

	// Resend within 60 s: still generic ok (cooldown swallowed), and no
	// second code is issued.
	rec = callBindHandler(t, handleForgotCode, "", `{"account":"carol@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot resend too soon: status %d, body %s, want generic 200", rec.Code, rec.Body.String())
	}
	var codeCount int
	_ = db.QueryRow(`SELECT COUNT(*) FROM account_change_codes WHERE user_id = ? AND kind = ?`, carolID, accountChangePasswordReset).Scan(&codeCount)
	if codeCount != 1 {
		t.Fatalf("forgot codes issued = %d, want 1 (cooldown)", codeCount)
	}

	code := latestAccountCode(t, carolID, accountChangePasswordReset, "carol@example.com")

	// Wrong code fails without burning the right one.
	rec = callBindHandler(t, handleForgotReset, "", fmt.Sprintf(`{"account":"carol","code":"000000","password":"newpassword123"}`))
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("forgot reset wrong code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}

	// Short password fails without burning the code.
	rec = callBindHandler(t, handleForgotReset, "", fmt.Sprintf(`{"account":"carol","code":%q,"password":"short"}`, code))
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "password_too_short" {
		t.Fatalf("forgot reset short password: status %d, body %s, want 400 password_too_short", rec.Code, rec.Body.String())
	}

	// The code still works after the failed attempts above.
	rec = callBindHandler(t, handleForgotReset, "", fmt.Sprintf(`{"account":"carol","code":%q,"password":"newpassword123"}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot reset: status %d, body %s", rec.Code, rec.Body.String())
	}

	// The code is single-use.
	rec = callBindHandler(t, handleForgotReset, "", fmt.Sprintf(`{"account":"carol","code":%q,"password":"anotherpass123"}`, code))
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "invalid_code" {
		t.Fatalf("forgot reset reused code: status %d, body %s, want 400 invalid_code", rec.Code, rec.Body.String())
	}

	// The pre-reset session is gone.
	var sessions int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE token = ?`, carolToken).Scan(&sessions); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if sessions != 0 {
		t.Fatalf("sessions after reset = %d, want 0", sessions)
	}

	// New password logs in; old password does not.
	rec = callBindHandler(t, handleLogin, "", `{"login":"carol","password":"newpassword123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login with new password: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"carol","password":"oldpassword123"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login with old password: status %d, want 401", rec.Code)
	}
}

// An unverified account recovers and becomes verified: the code proves
// ownership of the registered email, the same proof registration uses.
func TestForgotPasswordUnverified(t *testing.T) {
	openTestDB(t)
	restore := stubAccountMail(t)
	defer restore()

	daveID, _ := createLoginTestUser(t, "dave", "dave@example.com", "oldpassword123", 0)
	rec := callBindHandler(t, handleForgotCode, "", `{"account":"dave@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot code for unverified user: status %d, body %s", rec.Code, rec.Body.String())
	}
	code := latestAccountCode(t, daveID, accountChangePasswordReset, "dave@example.com")
	rec = callBindHandler(t, handleForgotReset, "", fmt.Sprintf(`{"account":"dave","code":%q,"password":"newpassword123"}`, code))
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot reset for unverified user: status %d, body %s", rec.Code, rec.Body.String())
	}
	rec = callBindHandler(t, handleLogin, "", `{"login":"dave","password":"newpassword123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("login after unverified reset: status %d, body %s", rec.Code, rec.Body.String())
	}
}
