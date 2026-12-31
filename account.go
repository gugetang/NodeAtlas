// Account changes that need an email code: changing the account email
// and changing the password. Admins skip the code step (decided in the
// handlers, by the caller's is_admin flag); the current password is
// still required for a password change, and a taken new email is still
// rejected for everyone.
//
// Both use the account_change_codes table (5 min TTL, single-use, 5 wrong
// attempts locks that attempt, 60 s between sends to the same target
// email). The code is scoped to the *target* email address, so a code
// sent to one address cannot be spent on a change to another address.
// This is a separate table from bind_codes (login-method binding) and
// email_verifications (registration, 15 min) because the TTL, lockout
// and scoping rules differ.
package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// accountChangeCodeTTL is how long an email/password-change code stays valid.
const accountChangeCodeTTL = 5 * time.Minute

// accountChangeCodeMaxAttempts is how many wrong codes lock the current attempt.
const accountChangeCodeMaxAttempts = 5

// accountChangeCodeResendInterval is the minimum gap between two codes
// sent to the same target email.
const accountChangeCodeResendInterval = 60 * time.Second

// Kinds of account change that need a code.
const (
	accountChangeEmail    = "change_email"
	accountChangePassword = "change_password"
)

// Test seam: overridden in tests so the flows can be verified without a
// real SMTP server. Production code never sets it.
var sendAccountMailFunc = sendEmail

// sendAccountChangeCode issues a fresh 6-digit code for an account change,
// emailed to targetEmail. It fails with "code_too_frequent" when a code
// was already sent to the same target for the same kind within the
// resend interval.
func sendAccountChangeCode(u *userRow, kind, targetEmail string) error {
	if smtpConfig() == nil {
		return errors.New("email_not_configured")
	}
	var recent int
	_ = db.QueryRow(`SELECT COUNT(*) FROM account_change_codes
		WHERE user_id = ? AND kind = ? AND target_email = ?
		AND datetime(created_at) > datetime('now', ?)`,
		u.ID, kind, targetEmail, fmt.Sprintf("-%d seconds", int(accountChangeCodeResendInterval.Seconds()))).Scan(&recent)
	if recent > 0 {
		return errors.New("code_too_frequent")
	}
	code, err := randomBindCode()
	if err != nil {
		return err
	}
	_, _ = db.Exec(`UPDATE account_change_codes SET used = 1
		WHERE user_id = ? AND kind = ? AND target_email = ? AND used = 0`,
		u.ID, kind, targetEmail)
	if _, err := db.Exec(`INSERT INTO account_change_codes(user_id, kind, target_email, code, expires_at)
		VALUES (?, ?, ?, ?, datetime('now', ?))`,
		u.ID, kind, targetEmail, code, fmt.Sprintf("+%d minutes", int(accountChangeCodeTTL.Minutes()))); err != nil {
		return err
	}
	siteName := getSetting("site_name", "ServerNavigation")
	subject := fmt.Sprintf("[%s] %s", siteName, "账号修改验证码")
	what := "修改邮箱"
	if kind == accountChangePassword {
		what = "修改密码"
	} else if kind == accountChangePasswordReset {
		what = "找回密码"
	}
	text := fmt.Sprintf("您的%s验证码是：%s\n\n该验证码 5 分钟内有效，仅可使用一次，连续输错 5 次后需重新发送，请勿泄露给他人。\n如果这不是您的操作，请忽略本邮件。", what, code)
	return sendAccountMailFunc(targetEmail, subject, text)
}

// verifyAccountChangeCode checks the latest unused code for the scope.
// Returns "ok"|"invalid_code"|"code_expired"|"code_locked". Consumption
// and attempt counting are single conditional UPDATEs checked via
// RowsAffected, so concurrent guesses cannot exceed the attempt cap or
// replay a correct code.
func verifyAccountChangeCode(userID int64, kind, targetEmail, code string) string {
	var id int64
	var stored, expires string
	var attempts int
	err := db.QueryRow(`SELECT id, code, expires_at, attempts FROM account_change_codes
		WHERE user_id = ? AND kind = ? AND target_email = ? AND used = 0 ORDER BY id DESC LIMIT 1`,
		userID, kind, targetEmail).Scan(&id, &stored, &expires, &attempts)
	if err != nil {
		return "invalid_code"
	}
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired != 0 {
		_, _ = db.Exec(`UPDATE account_change_codes SET used = 1 WHERE id = ? AND used = 0`, id)
		return "code_expired"
	}
	if attempts >= accountChangeCodeMaxAttempts {
		_, _ = db.Exec(`UPDATE account_change_codes SET used = 1 WHERE id = ? AND used = 0`, id)
		return "code_locked"
	}
	if stored != strings.TrimSpace(code) {
		res, err := db.Exec(`UPDATE account_change_codes SET attempts = attempts + 1
			WHERE id = ? AND used = 0 AND attempts < ?`, id, accountChangeCodeMaxAttempts)
		if err != nil {
			return "invalid_code"
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return "code_locked"
		}
		if attempts+1 >= accountChangeCodeMaxAttempts {
			_, _ = db.Exec(`UPDATE account_change_codes SET used = 1 WHERE id = ? AND used = 0`, id)
			return "code_locked"
		}
		return "invalid_code"
	}
	res, err := db.Exec(`UPDATE account_change_codes SET used = 1
		WHERE id = ? AND used = 0 AND attempts < ? AND datetime(expires_at) > datetime('now')`,
		id, accountChangeCodeMaxAttempts)
	if err != nil {
		return "invalid_code"
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "invalid_code"
	}
	return "ok"
}

// accountCodeError maps a verifyAccountChangeCode result to its HTTP error.
func accountCodeError(w http.ResponseWriter, res string) bool {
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

// handleAccountEmailCode sends the verification code for changing the
// account email. The code goes to the *new* email address.
func handleAccountEmailCode(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	newEmail := strings.ToLower(strings.TrimSpace(bodyStr(b, "email")))
	if newEmail == "" || !emailRe.MatchString(newEmail) {
		writeErr(w, http.StatusBadRequest, "invalid_email")
		return
	}
	if newEmail == u.Email {
		writeErr(w, http.StatusBadRequest, "invalid_email")
		return
	}
	var taken int
	if err := db.QueryRow(`SELECT id FROM users WHERE email = ? AND id != ?`, newEmail, u.ID).Scan(&taken); err == nil {
		writeErr(w, http.StatusBadRequest, "email_taken")
		return
	}
	if err := sendAccountChangeCode(u, accountChangeEmail, newEmail); err != nil {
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
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleAccountPasswordCode sends the verification code for changing the
// password. The code goes to the account's current verified email.
func handleAccountPasswordCode(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	if u.EmailVerified == 0 {
		writeErr(w, http.StatusForbidden, "email_not_verified")
		return
	}
	if err := sendAccountChangeCode(u, accountChangePassword, u.Email); err != nil {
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
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
