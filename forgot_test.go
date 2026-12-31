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

	// Unknown account: fuzzy success, indistinguishable from a real
	// one, and no email is leaked (anti-enumeration, item 12).
	rec := callBindHandler(t, handleForgotCode, "", `{"account":"nobody"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot code for unknown account: status %d, body %s, want fuzzy 200", rec.Code, rec.Body.String())
	}
	unknownBody := rec.Body.String()

	// Send the code by username; the response is the same fuzzy
	// success and never contains the registered email.
	rec = callBindHandler(t, handleForgotCode, "", `{"account":"carol"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot code: status %d, body %s", rec.Code, rec.Body.String())
	}
	if rec.Body.String() != unknownBody {
		t.Fatalf("forgot code response differs for known vs unknown account: %s vs %s", rec.Body.String(), unknownBody)
	}
	if got := bindJSONField(t, rec, "email"); got == "carol@example.com" {
		t.Fatalf("forgot code leaked the registered email")
	}

	// Resend within 60 s: still fuzzy success (the code itself is not
	// re-sent; that is enforced inside sendAccountChangeCode).
	rec = callBindHandler(t, handleForgotCode, "", `{"account":"carol@example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("forgot resend too soon: status %d, body %s, want fuzzy 200", rec.Code, rec.Body.String())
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
