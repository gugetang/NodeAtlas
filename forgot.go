// Password recovery ("forgot password") for logged-out users. The flow
// reuses the account_change_codes machinery from account.go (6-digit
// code, 5 min TTL, single-use, 5 wrong attempts lock, 60 s resend gap):
//
//	POST /api/auth/forgot/code  {account, turnstileToken}
//	  sends a code to the account's registered email; account is a
//	  username or an email, looked up in the same order as login.
//	POST /api/auth/forgot/reset {account, code, password}
//	  verifies the code and sets the new password.
//
// A successful reset also marks the email verified — the code proves
// ownership of the registered email, which unblocks accounts that
// registered but never verified — and drops every session, so a stolen
// session cannot survive a recovery.
package main

import (
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// accountChangePasswordReset is the account_change_codes kind for
// password recovery.
const accountChangePasswordReset = "password_reset"

// findUserByAccount looks a user up by username first, then by email —
// the same order as login (handleLogin).
func findUserByAccount(account string) (*userRow, error) {
	user, err := getUserByName(account)
	if err != nil {
		user, err = getUserByEmail(strings.ToLower(account))
	}
	return user, err
}

// handleForgotCode sends the password-recovery code to the account's
// registered email.
func handleForgotCode(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	account := strings.TrimSpace(bodyStr(b, "account"))
	user, err := findUserByAccount(account)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "account_not_found")
		return
	}
	// Turnstile when configured, like login and registration.
	vt := verifyTurnstile(bodyStr(b, "turnstileToken"), clientIP(r))
	if vt.configured && !vt.ok {
		writeErr(w, http.StatusForbidden, "turnstile_failed")
		return
	}
	if err := sendAccountChangeCode(user, accountChangePasswordReset, user.Email); err != nil {
		switch err.Error() {
		case "email_not_configured":
			writeErr(w, http.StatusServiceUnavailable, "email_not_configured")
		case "code_too_frequent":
			writeErr(w, http.StatusTooManyRequests, "code_too_frequent")
		default:
			writeErr(w, http.StatusInternalServerError, "email_send_failed")
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "email": user.Email})
}

// handleForgotReset verifies the recovery code and sets the new password.
func handleForgotReset(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	account := strings.TrimSpace(bodyStr(b, "account"))
	code := bodyStr(b, "code")
	password := bodyStr(b, "password")
	user, err := findUserByAccount(account)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "account_not_found")
		return
	}
	if len(password) < 8 {
		writeErr(w, http.StatusBadRequest, "password_too_short")
		return
	}
	if accountCodeError(w, verifyAccountChangeCode(user.ID, accountChangePasswordReset, user.Email, code)) {
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if _, err := db.Exec(`UPDATE users SET password_hash = ?, email_verified = 1 WHERE id = ?`, string(hash), user.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// A recovery invalidates every existing session.
	_, _ = db.Exec(`DELETE FROM sessions WHERE user_id = ?`, user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
