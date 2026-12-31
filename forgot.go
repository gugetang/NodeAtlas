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
	"log"
	"net/http"
	"strings"
	"time"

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
// registered email. The response is deliberately fuzzy: identical
// success whether or not the account exists (and whether the mail
// could be sent), and never the registered email — otherwise this
// endpoint enumerates usernames and leaks their email addresses.
// The "email" field is kept (masked) for frontend compatibility: the
// existing UI interpolates it into its "code sent to {email}" text.
// Send failures are logged server-side only; the resend gap in
// sendAccountChangeCode still throttles mail to a real account.
func handleForgotCode(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	account := strings.TrimSpace(bodyStr(b, "account"))
	// Turnstile when configured, like login and registration. Checked
	// before the account lookup so both paths behave the same.
	vt := verifyTurnstile(bodyStr(b, "turnstileToken"), clientIP(r))
	if vt.configured && !vt.ok {
		writeErr(w, http.StatusForbidden, "turnstile_failed")
		return
	}
	if user, err := findUserByAccount(account); err == nil {
		// Fuzzy response (anti-enumeration): resend gap / rate limit /
		// send failure are enforced inside sendAccountChangeCode and
		// only logged, never surfaced — a distinct error would reveal
		// that the account exists.
		if err := sendAccountChangeCode(user, accountChangePasswordReset, user.Email, clientIP(r), ""); err != nil {
			log.Printf("[forgot] recovery code not sent for account %q: %v", account, err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "email": "***"})
}

// handleForgotReset verifies the recovery code and sets the new password.
func handleForgotReset(w http.ResponseWriter, r *http.Request) {
	b := decodeBody(r)
	account := strings.TrimSpace(bodyStr(b, "account"))
	code := bodyStr(b, "code")
	password := bodyStr(b, "password")
	if len(password) < 8 {
		writeErr(w, http.StatusBadRequest, "password_too_short")
		return
	}
	user, err := findUserByAccount(account)
	if err != nil {
		// Same answer as a wrong code: no account enumeration.
		writeErr(w, http.StatusBadRequest, "invalid_code")
		return
	}
	if _, allowed := authRateAllow(
		authRateRule{"forgot_reset|ip|" + clientIP(r), 30, 10 * time.Minute},
		authRateRule{"forgot_reset|email|" + user.Email, 20, 10 * time.Minute},
	); !allowed {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "code_too_frequent", "retry_after_seconds": 60})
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
