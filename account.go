// Account changes that need an email code: changing the account email
// and changing the password. Admins skip the code step (decided in the
// handlers, by the caller's is_admin flag); the current password is
// still required for a password change, and a taken new email is still
// rejected for everyone.
//
// Both use the account_change_codes table (5 min TTL, single-use). The
// code is scoped to the *target* email address, so a code sent to one
// address cannot be spent on a change to another address. This is a
// separate table from bind_codes (login-method binding) and
// email_verifications (registration, 15 min) because the TTL and
// scoping rules differ, but all three code families share the same
// anti-brute-force rules implemented below:
//
//   - 5 wrong guesses lock the code (atomic attempt increment);
//   - a fresh code for the same scope can only be sent 60 s after the
//     previous one, measured by created_at over *all* rows — locking
//     or consuming a code does not reset the resend window;
//   - sends are rate-limited per target email and per IP on top of
//     the resend interval, so the 5-guess budget cannot be cycled;
//   - consumption is an atomic conditional update
//     (used = 0 AND attempts < 5), so concurrent verifies of the same
//     correct code succeed exactly once;
//   - if the mail send fails, the new code row is deleted and the
//     rate-limit hit rolled back, so a failed send occupies neither
//     the resend window nor the send budget.
package main

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// accountChangeCodeTTL is how long an email/password-change code stays valid.
const accountChangeCodeTTL = 5 * time.Minute

// Unified email-code limits (registration, bind, account, recovery).
const (
	emailCodeMaxAttempts    = 5
	emailCodeResendInterval = 60 * time.Second
	// Sends per target email / per IP within an hour, per code scope.
	emailCodeSendPerEmailHour = 10
	emailCodeSendPerIPHour    = 20
)

// Backwards-compatible names for the account-change scope.
const (
	accountChangeCodeMaxAttempts    = emailCodeMaxAttempts
	accountChangeCodeResendInterval = emailCodeResendInterval
)

// Kinds of account change that need a code.
const (
	accountChangeEmail    = "change_email"
	accountChangePassword = "change_password"
	// accountChangeEmailOld is a code sent to the *current* email,
	// used as re-authentication for an email change by accounts
	// without a password (Google/TG-only) or API clients that prefer
	// it over the current password.
	accountChangeEmailOld = "change_email_old"
)

// Test seam: overridden in tests so the flows can be verified without a
// real SMTP server. Production code never sets it.
var sendAccountMailFunc = sendEmail

// ---- shared email-code machinery ----

// codeTooFrequentError carries the seconds until a resend is allowed.
type codeTooFrequentError struct{ retryAfter int }

func (e *codeTooFrequentError) Error() string {
	return fmt.Sprintf("code_too_frequent:%d", e.retryAfter)
}

// mailCodeRateAllow applies the per-email / per-IP hourly send caps
// for one code scope. The rollback undoes the recorded hits (used when
// the durable resend check or the mail send rejects the attempt).
func mailCodeRateAllow(scope, email, ip string) (rollback func(), ok bool) {
	rules := []authRateRule{
		{"mailcode|" + scope + "|email|" + strings.ToLower(email), emailCodeSendPerEmailHour, time.Hour},
	}
	if ip != "" {
		rules = append(rules, authRateRule{"mailcode|" + scope + "|ip|" + ip, emailCodeSendPerIPHour, time.Hour})
	}
	return authRateAllow(rules...)
}

// codeResendRetryAfter returns how many seconds remain of the resend
// interval given the latest code's created_at (SQLite UTC text), or 0
// when a resend is allowed. It counts every row in the scope — used,
// locked or expired alike — so locking a code by guessing cannot be
// used to immediately obtain a fresh guessing budget.
func codeResendRetryAfter(tx *sql.Tx, query string, args ...any) int {
	var latest sql.NullString
	if err := tx.QueryRow(query, args...).Scan(&latest); err != nil || !latest.Valid || latest.String == "" {
		return 0
	}
	created, err := time.ParseInLocation("2006-01-02 15:04:05", latest.String, time.UTC)
	if err != nil {
		return 0
	}
	remaining := int(emailCodeResendInterval.Seconds()) - int(time.Since(created).Seconds())
	if remaining <= 0 {
		return 0
	}
	if remaining > int(emailCodeResendInterval.Seconds()) {
		remaining = int(emailCodeResendInterval.Seconds())
	}
	return remaining
}

// finishEmailCodeVerify applies the shared guess/consume rules to one
// loaded code row. table is an internal constant (bind_codes,
// account_change_codes or email_verifications). Returns "ok",
// "invalid_code", "invalid_code:<attempts remaining>" or "code_locked".
// Wrong guesses increment attempts atomically and lock at the cap;
// a correct code is consumed by a conditional update that exactly one
// concurrent caller can win.
func finishEmailCodeVerify(table string, id int64, stored, input string, attempts int) string {
	if attempts >= emailCodeMaxAttempts {
		_, _ = db.Exec(`UPDATE `+table+` SET used = 1 WHERE id = ? AND used = 0`, id)
		return "code_locked"
	}
	input = strings.TrimSpace(input)
	if len(input) != len(stored) || subtle.ConstantTimeCompare([]byte(input), []byte(stored)) != 1 {
		res, err := db.Exec(`UPDATE `+table+` SET attempts = attempts + 1,
			used = CASE WHEN attempts + 1 >= ? THEN 1 ELSE used END
			WHERE id = ? AND used = 0 AND attempts < ?`,
			emailCodeMaxAttempts, id, emailCodeMaxAttempts)
		if err != nil {
			return "invalid_code"
		}
		if n, _ := res.RowsAffected(); n != 1 {
			// Lost a race with a concurrent lock/consume.
			return "code_locked"
		}
		var nowAttempts int
		_ = db.QueryRow(`SELECT attempts FROM `+table+` WHERE id = ?`, id).Scan(&nowAttempts)
		if nowAttempts >= emailCodeMaxAttempts {
			return "code_locked"
		}
		return fmt.Sprintf("invalid_code:%d", emailCodeMaxAttempts-nowAttempts)
	}
	res, err := db.Exec(`UPDATE `+table+` SET used = 1
		WHERE id = ? AND used = 0 AND attempts < ? AND code = ?`,
		id, emailCodeMaxAttempts, stored)
	if err != nil {
		return "invalid_code"
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "code_locked"
	}
	return "ok"
}

// emailCodeExpired reports whether the loaded row is past its TTL,
// marking it used atomically when it is.
func emailCodeExpired(table string, id int64, expires string) bool {
	var expired int
	_ = db.QueryRow(`SELECT CASE WHEN datetime(?) > datetime('now') THEN 0 ELSE 1 END`, expires).Scan(&expired)
	if expired == 0 {
		return false
	}
	_, _ = db.Exec(`UPDATE `+table+` SET used = 1 WHERE id = ? AND used = 0`, id)
	return true
}

// writeEmailCodeVerifyError maps a verify result to its HTTP error,
// including attempts_remaining for wrong guesses. Returns true when an
// error was written.
func writeEmailCodeVerifyError(w http.ResponseWriter, res string) bool {
	switch {
	case res == "ok":
		return false
	case res == "code_expired":
		writeErr(w, http.StatusBadRequest, "code_expired")
	case res == "code_locked":
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "code_locked", "attempts_remaining": 0})
	case strings.HasPrefix(res, "invalid_code:"):
		remaining, _ := strconv.Atoi(strings.TrimPrefix(res, "invalid_code:"))
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_code", "attempts_remaining": remaining})
	default:
		writeErr(w, http.StatusBadRequest, "invalid_code")
	}
	return true
}

// writeEmailCodeSendError maps a send failure to its HTTP error,
// including retry_after_seconds for resend/rate-limit rejections. The
// error code stays "code_too_frequent", which the existing frontend
// already translates.
func writeEmailCodeSendError(w http.ResponseWriter, err error) {
	var tooFrequent *codeTooFrequentError
	switch {
	case errors.As(err, &tooFrequent):
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error": "code_too_frequent", "retry_after_seconds": tooFrequent.retryAfter,
		})
	case err.Error() == "email_not_configured":
		writeErr(w, http.StatusServiceUnavailable, "email_not_configured")
	case err.Error() == "email_not_verified":
		writeErr(w, http.StatusForbidden, "email_not_verified")
	default:
		writeErr(w, http.StatusInternalServerError, "email_send_failed")
	}
}

// sendAccountChangeCode issues a fresh 6-digit code for an account
// change, emailed to targetEmail. The resend interval is measured by
// created_at over all rows in the scope (a locked/consumed code does
// not reset it); the check, invalidation of the previous code and the
// insert run in one transaction so concurrent sends cannot both pass.
// A failed mail send deletes the new row and rolls back the rate-limit
// hit, so it does not occupy the resend window.
func sendAccountChangeCode(u *userRow, kind, targetEmail, ip, sessionToken string) error {
	if smtpConfig() == nil {
		return errors.New("email_not_configured")
	}
	rollback, allowed := mailCodeRateAllow("account:"+kind, targetEmail, ip)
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
		`SELECT MAX(created_at) FROM account_change_codes WHERE user_id = ? AND kind = ? AND target_email = ?`,
		u.ID, kind, targetEmail); retry > 0 {
		rollback()
		return &codeTooFrequentError{retryAfter: retry}
	}
	if _, err := tx.Exec(`UPDATE account_change_codes SET used = 1
		WHERE user_id = ? AND kind = ? AND target_email = ? AND used = 0`,
		u.ID, kind, targetEmail); err != nil {
		rollback()
		return err
	}
	sessionHash := ""
	if sessionToken != "" {
		sessionHash = secretHash(sessionToken)
	}
	res, err := tx.Exec(`INSERT INTO account_change_codes(user_id, kind, target_email, code, session_token_hash, expires_at)
		VALUES (?, ?, ?, ?, ?, datetime('now', ?))`,
		u.ID, kind, targetEmail, code, sessionHash, fmt.Sprintf("+%d minutes", int(accountChangeCodeTTL.Minutes())))
	if err != nil {
		rollback()
		return err
	}
	codeID, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		rollback()
		return err
	}
	siteName := getSetting("site_name", "NodeAtlas")
	subject := fmt.Sprintf("[%s] %s", siteName, "账号修改验证码")
	what := "修改邮箱"
	if kind == accountChangePassword {
		what = "修改密码"
	} else if kind == accountChangePasswordReset {
		what = "找回密码"
	}
	text := fmt.Sprintf("您的%s验证码是：%s\n\n该验证码 5 分钟内有效，仅可使用一次，连续输错 5 次后需重新发送，请勿泄露给他人。\n如果这不是您的操作，请忽略本邮件。", what, code)
	if err := sendAccountMailFunc(targetEmail, subject, text); err != nil {
		_, _ = db.Exec(`DELETE FROM account_change_codes WHERE id = ?`, codeID)
		rollback()
		return err
	}
	return nil
}

// verifyAccountChangeCode checks the latest unused code for the scope.
// Returns "ok"|"invalid_code[:remaining]"|"code_expired"|"code_locked".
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
	if emailCodeExpired("account_change_codes", id, expires) {
		return "code_expired"
	}
	res := finishEmailCodeVerify("account_change_codes", id, stored, code, attempts)
	if res == "ok" && kind == accountChangePassword {
		// The password-change handler (admin.go) verifies the current
		// password before this code and updates the password right
		// after; revoke every other session now, keeping the session
		// that requested the code. If the subsequent password update
		// were to fail, the revocation still stands (fail-safe).
		var sessionHash string
		_ = db.QueryRow(`SELECT COALESCE(session_token_hash, '') FROM account_change_codes WHERE id = ?`, id).Scan(&sessionHash)
		revokeOtherSessionsByHash(userID, sessionHash)
	}
	return res
}

// revokeOtherSessions deletes every session of the user except the
// given token (the current session survives an email/password change).
func revokeOtherSessions(userID int64, keepToken string) {
	if keepToken == "" {
		_, _ = db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
		return
	}
	_, _ = db.Exec(`DELETE FROM sessions WHERE user_id = ? AND token != ?`, userID, keepToken)
}

// revokeOtherSessionsByHash is revokeOtherSessions when only the kept
// session's token hash is known. An empty hash (code requested without
// a session) revokes nothing.
func revokeOtherSessionsByHash(userID int64, keepHash string) {
	if keepHash == "" {
		return
	}
	rows, err := db.Query(`SELECT token FROM sessions WHERE user_id = ?`, userID)
	if err != nil {
		return
	}
	var drop []string
	for rows.Next() {
		var token string
		if err := rows.Scan(&token); err == nil && secretHash(token) != keepHash {
			drop = append(drop, token)
		}
	}
	rows.Close()
	for _, token := range drop {
		_, _ = db.Exec(`DELETE FROM sessions WHERE user_id = ? AND token = ?`, userID, token)
	}
}

// notifyEmailChanged best-effort emails the old address about an
// account email change, so the previous owner learns about a takeover
// attempt. Failures never block the change itself.
func notifyEmailChanged(oldEmail, newEmail string) {
	if oldEmail == "" || smtpConfig() == nil {
		return
	}
	siteName := getSetting("site_name", "NodeAtlas")
	subject := fmt.Sprintf("[%s] 账号邮箱已修改", siteName)
	text := fmt.Sprintf("您的账号邮箱已修改为：%s\n\n如果这不是您的操作，您的账号可能已被他人接管，请立即联系管理员并通过找回密码重置。", newEmail)
	_ = sendAccountMailFunc(oldEmail, subject, text)
}

// accountCodeError maps a verifyAccountChangeCode result to its HTTP error.
func accountCodeError(w http.ResponseWriter, res string) bool {
	return writeEmailCodeVerifyError(w, res)
}

// handleAccountEmailCode sends the verification code for changing the
// account email. The code goes to the *new* email address.
func handleAccountEmailCode(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	// Re-authentication code for an email change, sent to the current
	// address (for passwordless accounts / API clients).
	if bodyStr(b, "purpose") == "old_email" {
		if u.EmailVerified == 0 {
			writeErr(w, http.StatusForbidden, "email_not_verified")
			return
		}
		if err := sendAccountChangeCode(u, accountChangeEmailOld, u.Email, clientIP(r), getToken(r)); err != nil {
			writeEmailCodeSendError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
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
	if err := sendAccountChangeCode(u, accountChangeEmail, newEmail, clientIP(r), getToken(r)); err != nil {
		writeEmailCodeSendError(w, err)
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
	if err := sendAccountChangeCode(u, accountChangePassword, u.Email, clientIP(r), getToken(r)); err != nil {
		writeEmailCodeSendError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
