// Admin handlers + the stock monitor loop.
package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

var secretKeys = map[string]bool{
	"tg_bot_token":         true,
	"smtp_pass":            true,
	"google_client_secret": true,
	"turnstile_secret_key": true,
	"let_ingest_token":     true,
}

// ---- URL / text sanitization (audit #5, backend side) ----
//
// The frontend is frozen, so stored-XSS defence lives here: URLs that
// end up in href/src/background contexts are restricted to http(s)
// (images may also be same-origin paths), and plain-text product /
// provider fields that some frontend views interpolate unescaped
// (compare page) have angle brackets stripped at ingest.

// safeHTTPURL validates an absolute http(s) URL with a host and no
// embedded credentials. javascript:/data:/protocol-relative and
// whitespace/control tricks are rejected.
func safeHTTPURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n<>\"'\\") {
		return "", false
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.Hostname() == "" {
		return "", false
	}
	return raw, true
}

// safeImageURL is safeHTTPURL plus same-origin absolute paths
// (/logos/x.png) and raster data: images.
// data:image/svg+xml is rejected (scriptable).
func safeImageURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		if strings.ContainsAny(raw, " \t\r\n<>\"'\\") {
			return "", false
		}
		return raw, true
	}
	if strings.HasPrefix(strings.ToLower(raw), "data:image/") {
		lower := strings.ToLower(raw)
		for _, mime := range []string{"data:image/png;", "data:image/jpeg;", "data:image/gif;", "data:image/webp;"} {
			if strings.HasPrefix(lower, mime) {
				return raw, true
			}
		}
		return "", false
	}
	return safeHTTPURL(raw)
}

// cleanTextField strips angle brackets and control characters from a
// plain-text field. Legit values (CPU models, disk types, tags,
// locations, names) never contain them; a stored "<svg onload=...>"
// becomes inert text in every frontend interpolation context.
func cleanTextField(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '<' || r == '>' || (r < 0x20 && r != '\t') || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func cleanTextPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := cleanTextField(*p)
	return &v
}

func cleanTextSlice(in []string) []string {
	out := []string{}
	for _, s := range in {
		if v := cleanTextField(s); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// sanitizePromoLinks filters admin-saved promo links to entries
// whose URLs pass the whitelist; bad entries are dropped, never
// stored for the public config to hand to the frontend.
func sanitizePromoLinks(v any) []map[string]any {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := []map[string]any{}
	for _, e := range arr {
		m, ok := e.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		rawURL, _ := m["url"].(string)
		safeURL, ok := safeHTTPURL(rawURL)
		if !ok || strings.TrimSpace(name) == "" {
			continue
		}
		item := map[string]any{"name": cleanTextField(name), "url": safeURL, "enabled": true}
		if sort, ok := m["sort"].(float64); ok {
			item["sort"] = sort
		}
		if enabled, ok := m["enabled"].(bool); ok {
			item["enabled"] = enabled
		}
		out = append(out, item)
	}
	return out
}

func handleAdminSettingsGet(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rows, err := db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	out := map[string]any{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		if secretKeys[k] && v != "" {
			out[k] = "********"
		} else {
			out[k] = parseJSONValue(v, v)
		}
	}
	out["stock_check_interval_seconds"] = stockCheckIntervalSeconds()
	out["fast_stock_interval_seconds"] = fastStockIntervalSeconds()
	out["timezone"] = projectTimezone()
	// Env LET_INGEST_TOKEN wins over the admin setting; tell the UI so
	// it can warn instead of silently saving an ineffective value.
	out["let_ingest_token_env_set"] = strings.TrimSpace(os.Getenv("LET_INGEST_TOKEN")) != ""
	writeJSON(w, http.StatusOK, map[string]any{"settings": out})
}

func handleAdminSettingsPut(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	tgTokenSaved := false
	for k, raw := range b {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			continue
		}
		if k == "tg_bot_username" {
			continue // auto-fetched via getMe, never entered manually
		}
		if secretKeys[k] {
			if s, ok := v.(string); ok && s == "********" {
				continue // keep existing secret
			}
		}
		if k == "tg_bot_token" {
			tgTokenSaved = true
		}
		if k == "let_domain" {
			// LET bot base URL the admin filled in next to the ingest
			// token; keep only a clean http(s) origin, else keep old.
			if s, ok := v.(string); ok {
				s = strings.TrimRight(strings.TrimSpace(s), "/")
				if s == "" {
					setSetting(k, s)
				} else if safe, ok := safeHTTPURL(s); ok {
					setSetting(k, safe)
				}
			}
			continue
		}
		if k == "promo_links" {
			if items := sanitizePromoLinks(v); items != nil {
				setSetting(k, items)
			}
			continue
		}
		if k == "site_logo" {
			if s, ok := v.(string); ok {
				if strings.TrimSpace(s) == "" {
					setSetting(k, "")
				} else if safe, ok := safeImageURL(s); ok {
					setSetting(k, safe)
				}
			}
			continue
		}
		if k == "timezone" {
			// Only accept real IANA names; anything else keeps the
			// current value instead of breaking time handling.
			if s, ok := v.(string); ok {
				if _, err := time.LoadLocation(s); err == nil {
					setSetting(k, s)
				}
			}
			continue
		}
		if k == "fast_stock_interval_seconds" {
			f := 0.0
			switch t := v.(type) {
			case float64:
				f = t
			case string:
				f, _ = strconv.ParseFloat(strings.TrimSpace(t), 64)
			}
			if f == 0 {
				f = 30
			}
			sec := int(jsRound(f))
			if sec < 15 {
				sec = 15 // floor: keep the fast lane from hammering merchants into rate limits
			}
			setSetting(k, sec)
			continue
		}
		if k == "providers_columns" {
			f := 0.0
			switch t := v.(type) {
			case float64:
				f = t
			case string:
				f, _ = strconv.ParseFloat(strings.TrimSpace(t), 64)
			}
			cols := 4
			if int(jsRound(f)) == 5 {
				cols = 5
			}
			setSetting(k, cols)
			continue
		}
		if k == "stock_check_interval_seconds" {
			f := 0.0
			switch t := v.(type) {
			case float64:
				f = t
			case string:
				f, _ = strconv.ParseFloat(strings.TrimSpace(t), 64)
			}
			if f == 0 {
				f = 300
			}
			s := int(jsRound(f))
			if s < 60 {
				s = 60
			}
			setSetting(k, s)
			continue
		}
		if v == nil {
			setSetting(k, "")
		} else {
			setSetting(k, v)
		}
	}
	if tgTokenSaved {
		refreshBotUsernameCache()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stock_check_interval_seconds": stockCheckIntervalSeconds(), "fast_stock_interval_seconds": fastStockIntervalSeconds()})
}

// Change password: any logged-in user may change their own password.
// Previously admin-only (requireAdmin); the handler only ever updates
// the caller's own row, so relaxing it is safe. Registered under both
// /api/admin/password (admin settings page) and /api/account/password
// (account page) for compatibility.
func handleChangePassword(w http.ResponseWriter, r *http.Request) {
	u := requireAuth(w, r)
	if u == nil {
		return
	}
	b := decodeBody(r)
	current := bodyStr(b, "current_password")
	newPass := bodyStr(b, "new_password")
	confirm := bodyStr(b, "confirm_password")
	if u.PasswordHash == nil || bcrypt.CompareHashAndPassword([]byte(*u.PasswordHash), []byte(current)) != nil {
		writeErr(w, http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if len(newPass) < 8 {
		writeErr(w, http.StatusBadRequest, "password_too_short")
		return
	}
	if confirm != "" && confirm != newPass {
		writeErr(w, http.StatusBadRequest, "password_mismatch")
		return
	}
	// Changing the password needs an email code sent to the current
	// verified email, on top of the current password — both are
	// required for regular users. Admins skip the code step, but the
	// current password is still required for everyone. The code is
	// only spent once the new password itself is valid, so a mistyped
	// new password does not burn a code.
	if u.IsAdmin == 0 {
		if accountCodeError(w, verifyAccountChangeCode(u.ID, accountChangePassword, u.Email, bodyStr(b, "code"))) {
			return
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPass), 10)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if _, err := db.Exec(`UPDATE users SET password_hash=? WHERE id=?`, string(hash), u.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// Revoke every other session (admins included — they skip the
	// email-code step that revokes for regular users in account.go).
	revokeOtherSessions(u.ID, getToken(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- backup / restore / system info ----
//
// Backup is a VACUUM INTO snapshot (consistent even while writers
// are active), never a raw copy of the live file. Restore validates
// the upload (size hard limit, SQLite header, integrity_check,
// foreign keys, required schema, at least one admin) before touching
// the live DB, then closes the DB, swaps files, reopens in-process
// (no container restart) and rolls back to the pre-restore file on
// any failure. backupRestoreMu serializes backup/restore against
// each other; other goroutines may see brief "database is closed"
// errors during the swap window, which is the stop-the-world cost
// of replacing a single-connection SQLite file safely.

var backupRestoreMu sync.Mutex

// maxRestoreBytes is the hard upload limit for restore; oversized
// uploads are rejected, never silently truncated. A var so tests
// can shrink it.
var maxRestoreBytes int64 = 200 << 20

var requiredBackupColumns = map[string][]string{
	"providers": {"id", "name", "slug", "website", "logo_url"},
	"products":  {"id", "provider_id", "name", "slug", "stock", "buy_url"},
	"settings":  {"key", "value"},
	"users":     {"id", "email", "password_hash", "is_admin"},
	"sessions":  {"id", "user_id", "token", "expires_at"},
}

func validateBackupDB(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	header := make([]byte, 16)
	if _, err := io.ReadFull(f, header); err != nil {
		f.Close()
		return fmt.Errorf("backup too small")
	}
	f.Close()
	if string(header) != "SQLite format 3\x00" {
		return fmt.Errorf("not a sqlite database")
	}
	dsn := (&url.URL{Scheme: "file", Path: path}).String() + "?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"
	vdb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	defer vdb.Close()
	vdb.SetMaxOpenConns(1)
	rows, err := vdb.Query(`PRAGMA integrity_check`)
	if err != nil {
		return err
	}
	integrityOK := false
	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			rows.Close()
			return err
		}
		if result != "ok" {
			rows.Close()
			return fmt.Errorf("integrity_check: %s", result)
		}
		integrityOK = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if !integrityOK {
		return fmt.Errorf("integrity_check returned nothing")
	}
	fkRows, err := vdb.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	hasFKViolation := fkRows.Next()
	fkRows.Close()
	if hasFKViolation {
		return fmt.Errorf("foreign_key_check failed")
	}
	for table, columns := range requiredBackupColumns {
		colRows, err := vdb.Query(`PRAGMA table_info(` + table + `)`)
		if err != nil {
			return err
		}
		have := map[string]bool{}
		for colRows.Next() {
			var cid int
			var name, typ string
			var notNull, pk int
			var dflt sql.NullString
			if err := colRows.Scan(&cid, &name, &typ, &notNull, &dflt, &pk); err != nil {
				colRows.Close()
				return err
			}
			have[name] = true
		}
		if err := colRows.Err(); err != nil {
			colRows.Close()
			return err
		}
		colRows.Close()
		if len(have) == 0 {
			return fmt.Errorf("missing table %s", table)
		}
		for _, col := range columns {
			if !have[col] {
				return fmt.Errorf("table %s missing column %s", table, col)
			}
		}
	}
	var admins int
	if err := vdb.QueryRow(`SELECT COUNT(*) FROM users WHERE COALESCE(is_admin,0) = 1`).Scan(&admins); err != nil {
		return err
	}
	if admins < 1 {
		return fmt.Errorf("backup has no admin user")
	}
	return nil
}

// vacuumInto writes a consistent snapshot of the live DB to dest
// (which must not exist yet).
func vacuumInto(dest string) error {
	if _, err := db.Exec(`VACUUM INTO ?`, dest); err != nil {
		return err
	}
	return os.Chmod(dest, 0o600)
}

func uniqueSiblingPath(suffix string) string {
	return dbFilePath + suffix + strconv.FormatInt(time.Now().UnixNano(), 10)
}

func handleAdminBackup(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	if dbFilePath == "" || dbFilePath == ":memory:" {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	backupRestoreMu.Lock()
	defer backupRestoreMu.Unlock()
	tmpPath := uniqueSiblingPath(".backup-")
	defer os.Remove(tmpPath)
	if err := vacuumInto(tmpPath); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	name := "nodeatlas-backup-" + time.Now().Format("20060102-150405") + ".db"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	_, _ = io.Copy(w, f)
}

func handleAdminRestore(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	if dbFilePath == "" || dbFilePath == ":memory:" {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	backupRestoreMu.Lock()
	defer backupRestoreMu.Unlock()
	// Hard limit on the whole request (file + multipart overhead):
	// oversized uploads are rejected with 413, never truncated.
	r.Body = http.MaxBytesReader(w, r.Body, maxRestoreBytes+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, "backup_too_large")
			return
		}
		writeErr(w, http.StatusBadRequest, "invalid_backup")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, header, err := r.FormFile("backup")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_backup")
		return
	}
	defer f.Close()
	if header.Size > maxRestoreBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "backup_too_large")
		return
	}
	// Stage the upload next to the live DB so the final rename is
	// atomic on the same filesystem.
	dir := filepath.Dir(dbFilePath)
	tmp, err := os.CreateTemp(dir, ".restore-upload-*")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	uploadPath := tmp.Name()
	defer os.Remove(uploadPath)
	written, err := io.Copy(tmp, io.LimitReader(f, maxRestoreBytes+1))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if written > maxRestoreBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "backup_too_large")
		return
	}
	if written == 0 {
		writeErr(w, http.StatusBadRequest, "invalid_backup")
		return
	}
	_ = os.Chmod(uploadPath, 0o600)
	if err := validateBackupDB(uploadPath); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_backup")
		return
	}
	// Safety snapshot of the current DB for rollback / manual recovery.
	safetyPath := uniqueSiblingPath(".pre-restore-")
	if err := vacuumInto(safetyPath); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if err := swapRestoredDB(uploadPath, safetyPath); err != nil {
		writeErr(w, http.StatusInternalServerError, "restore_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restarting": false})
}

// swapRestoredDB closes the live DB, swaps in the validated upload,
// reopens and verifies. On any failure it restores the previous
// file and reopens it, so the service keeps running on the old DB.
func swapRestoredDB(uploadPath, safetyPath string) error {
	oldPath := uniqueSiblingPath(".old-")
	rollback := func(cause error) error {
		if db != nil {
			_ = db.Close()
		}
		_ = os.Remove(dbFilePath)
		_ = os.Remove(dbFilePath + "-wal")
		_ = os.Remove(dbFilePath + "-shm")
		if _, err := os.Stat(oldPath); err == nil {
			_ = os.Rename(oldPath, dbFilePath)
		} else {
			// Live file never moved or is gone: fall back to the
			// VACUUM safety snapshot.
			_ = os.Rename(safetyPath, dbFilePath)
		}
		_ = os.Remove(dbFilePath + "-wal")
		_ = os.Remove(dbFilePath + "-shm")
		if err := openDB(dbFilePath); err != nil {
			return fmt.Errorf("restore failed (%v) and rollback reopen failed: %w", cause, err)
		}
		return cause
	}
	if err := db.Close(); err != nil {
		// Close marks the handle unusable even on error; reopen the
		// untouched live file before giving up.
		if reopenErr := openDB(dbFilePath); reopenErr != nil {
			return reopenErr
		}
		return err
	}
	_ = os.Remove(dbFilePath + "-wal")
	_ = os.Remove(dbFilePath + "-shm")
	if err := os.Rename(dbFilePath, oldPath); err != nil {
		if reopenErr := openDB(dbFilePath); reopenErr != nil {
			return reopenErr
		}
		return err
	}
	if err := os.Rename(uploadPath, dbFilePath); err != nil {
		return rollback(err)
	}
	_ = os.Chmod(dbFilePath, 0o600)
	if err := openDB(dbFilePath); err != nil {
		return rollback(err)
	}
	// Verify the reopened (migrated) DB before declaring success.
	var integrity string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		return rollback(fmt.Errorf("restored db integrity_check = %q (%v)", integrity, err))
	}
	var admins int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE COALESCE(is_admin,0) = 1`).Scan(&admins); err != nil || admins < 1 {
		return rollback(fmt.Errorf("restored db has no admin"))
	}
	_ = os.Remove(oldPath)
	// Keep the pre-restore snapshot as .bak for manual recovery.
	_ = os.Remove(dbFilePath + ".bak")
	_ = os.Rename(safetyPath, dbFilePath+".bak")
	return nil
}

func handleAdminSystemInfo(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	var dbSize int64
	if dbFilePath != "" {
		if st, err := os.Stat(dbFilePath); err == nil {
			dbSize = st.Size()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers":     countQuery(`SELECT COUNT(*) FROM providers`),
		"products":      countQuery(`SELECT COUNT(*) FROM products`),
		"users":         countQuery(`SELECT COUNT(*) FROM users`),
		"subscriptions": countQuery(`SELECT COUNT(*) FROM subscriptions`),
		"dbSizeBytes":   dbSize,
		"uptimeSeconds": int64(time.Since(startedAt).Seconds()),
	})
}

func handleAdminNavTagsGet(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": getNavTags(), "customized": navTagsCustomized()})
}

func handleAdminNavTagsPut(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	var body struct {
		Items []navTag `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Items) == 0 {
		writeErr(w, http.StatusBadRequest, "invalid_nav_tags")
		return
	}
	old := getNavTags()
	clean := cleanNavTags(body.Items)
	setSetting("nav_tags", clean)
	{
		var texts []string
		for _, t := range clean {
			if t.Label != nil {
				texts = append(texts, *t.Label)
			}
			if t.Title != nil {
				texts = append(texts, *t.Title)
			}
		}
		queueLabelTranslations(texts)
	}
	// An explicit admin save captures the admin's intent (including any
	// placeholder they deleted), so later restarts must not re-add them.
	setSetting("nav_default_tags_seeded", "1")
	// A renamed topic renames its following library tags; a deleted topic
	// deletes them. Runs after the new list is stored, so the rename /
	// delete propagation sees the new list. The sync itself is one
	// transaction; on failure report it (retrying the save re-runs
	// the sync) instead of falsely reporting success (audit #9).
	if err := syncNavTagChanges(old, clean); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": clean})
}

// ---- admin providers ----

func handleAdminProvidersList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rows, err := db.Query(`SELECT ` + providerCols + ` FROM providers ORDER BY name`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	ids := []int64{}
	for rows.Next() {
		p, err := scanProviderRow(rows)
		if err != nil {
			continue
		}
		items = append(items, providerRawJSON(p))
		ids = append(ids, p.ID)
	}
	rows.Close()
	// Enrich after closing rows: the DB pool has one connection, so a
	// nested query inside the row loop would deadlock.
	for i, id := range ids {
		var pay, contactEmail, refundPolicy *string
		_ = db.QueryRow(`SELECT payment_methods, contact_email, refund_policy FROM providers WHERE id = ?`, id).Scan(&pay, &contactEmail, &refundPolicy)
		items[i]["payment_methods"] = pay
		items[i]["contact_email"] = contactEmail
		items[i]["refund_policy"] = refundPolicy
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func validRegion(s string) *string {
	if s == "domestic" || s == "overseas" {
		return &s
	}
	return nil
}

func handleAdminProviderCreate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	name := cleanTextField(bodyStr(b, "name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name_required")
		return
	}
	website, logoURL := "", ""
	if raw := strings.TrimSpace(bodyStr(b, "website")); raw != "" {
		safe, ok := safeHTTPURL(raw)
		if !ok {
			writeErr(w, http.StatusBadRequest, "invalid_url")
			return
		}
		website = safe
	}
	if raw := strings.TrimSpace(bodyStr(b, "logo_url")); raw != "" {
		safe, ok := safeImageURL(raw)
		if !ok {
			writeErr(w, http.StatusBadRequest, "invalid_url")
			return
		}
		logoURL = safe
	}
	slug := bodyStr(b, "slug")
	if slug != "" {
		slug = slugify(slug)
	} else {
		slug = slugify(name)
	}
	region := validRegion(bodyStr(b, "region"))
	prem, _ := bodyBool(b, "premium")
	ver := true
	if v, ok := bodyBool(b, "verified"); ok {
		ver = v
	}
	isDef, _ := bodyBool(b, "is_default")
	rating, _ := bodyFloat(b, "rating")
	founded, _ := bodyInt(b, "founded")
	res, err := db.Exec(`INSERT INTO providers(name, slug, website, logo_url, description, company, founded, rating, premium, verified, telegram, region, is_default)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, slug, nullStr(website), nullStr(logoURL), bodyStr(b, "description"),
		nullStr(cleanTextField(bodyStr(b, "company"))), intOrNil(founded, bodyHas(b, "founded")), rating, boolInt(prem), boolInt(ver),
		nullStr(strings.TrimSpace(bodyStr(b, "telegram"))), nullStrVal(region), boolInt(isDef))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func intOrNil(v int64, present bool) any {
	if !present {
		return nil
	}
	return v
}

func providerIDFromPath(r *http.Request) (int64, bool) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/admin/providers/")
	id, err := strconv.ParseInt(strings.Trim(rest, "/"), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

func handleAdminProviderUpdate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	id, ok := providerIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	cur := &providerRow{}
	err := db.QueryRow(`SELECT `+providerCols+` FROM providers WHERE id = ?`, id).Scan(
		&cur.ID, &cur.Name, &cur.Slug, &cur.Website, &cur.LogoURL, &cur.Description,
		&cur.Company, &cur.Founded, &cur.Rating, &cur.Premium, &cur.Verified, &cur.CreatedAt,
		&cur.Telegram, &cur.Region, &cur.IsDefault, &cur.Enabled, &cur.ReviewURL)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	b := decodeBody(r)
	name := cleanTextField(cur.Name)
	if bodyHas(b, "name") && !bodyIsNull(b, "name") {
		name = cleanTextField(bodyStr(b, "name"))
	}
	slug := cur.Slug
	if s := bodyStr(b, "slug"); s != "" {
		slug = slugify(s)
	}
	website := cur.Website
	if website != nil {
		if safe, ok := safeHTTPURL(*website); ok {
			website = &safe
		} else if strings.TrimSpace(*website) != "" {
			website = nil // drop a legacy unsafe value on next save
		}
	}
	if bodyHas(b, "website") {
		if raw := strings.TrimSpace(bodyStr(b, "website")); raw == "" {
			website = nil
		} else if safe, ok := safeHTTPURL(raw); ok {
			website = &safe
		} else {
			writeErr(w, http.StatusBadRequest, "invalid_url")
			return
		}
	}
	logoURL := cur.LogoURL
	if logoURL != nil {
		if safe, ok := safeImageURL(*logoURL); ok {
			logoURL = &safe
		} else if strings.TrimSpace(*logoURL) != "" {
			logoURL = nil
		}
	}
	if bodyHas(b, "logo_url") {
		if raw := strings.TrimSpace(bodyStr(b, "logo_url")); raw == "" {
			logoURL = nil
		} else if safe, ok := safeImageURL(raw); ok {
			logoURL = &safe
		} else {
			writeErr(w, http.StatusBadRequest, "invalid_url")
			return
		}
	}
	desc := cur.Description
	if bodyHas(b, "description") {
		desc = bodyStr(b, "description")
	}
	company := cur.Company
	if bodyHas(b, "company") {
		company = nullStr(cleanTextField(bodyStr(b, "company")))
	}
	founded := cur.Founded
	if bodyHas(b, "founded") {
		if bodyIsNull(b, "founded") {
			founded = nil
		} else if v, ok := bodyInt(b, "founded"); ok {
			founded = &v
		}
	}
	rating := cur.Rating
	if v, ok := bodyFloat(b, "rating"); ok {
		rating = v
	}
	prem := cur.Premium
	if v, ok := bodyBool(b, "premium"); ok {
		prem = int64(boolInt(v))
	}
	ver := cur.Verified
	if v, ok := bodyBool(b, "verified"); ok {
		ver = int64(boolInt(v))
	}
	tg := cur.Telegram
	if bodyHas(b, "telegram") {
		tg = nullStr(strings.TrimSpace(bodyStr(b, "telegram")))
	}
	region := cur.Region
	if bodyHas(b, "region") {
		region = validRegion(bodyStr(b, "region"))
	}
	isDef := cur.IsDefault
	if v, ok := bodyBool(b, "is_default"); ok {
		isDef = int64(boolInt(v))
	}
	_, _ = db.Exec(`UPDATE providers SET name=?, slug=?, website=?, logo_url=?, description=?,
		company=?, founded=?, rating=?, premium=?, verified=?, telegram=?, region=?, is_default=? WHERE id=?`,
		name, slug, nullStrVal(website), nullStrVal(logoURL), desc, nullStrVal(company),
		nullIntVal(founded), rating, prem, ver, nullStrVal(tg), nullStrVal(region), isDef, id)
	if v, ok := bodyBool(b, "enabled"); ok {
		_, _ = db.Exec(`UPDATE providers SET enabled=? WHERE id=?`, boolInt(v), id)
	}
	if bodyHas(b, "payment_methods") {
		_, _ = db.Exec(`UPDATE providers SET payment_methods=? WHERE id=?`, nullStr(cleanTextField(bodyStr(b, "payment_methods"))), id)
	}
	if bodyHas(b, "contact_email") {
		_, _ = db.Exec(`UPDATE providers SET contact_email=? WHERE id=?`, nullStr(cleanTextField(bodyStr(b, "contact_email"))), id)
	}
	if bodyHas(b, "refund_policy") {
		_, _ = db.Exec(`UPDATE providers SET refund_policy=? WHERE id=?`, nullStr(cleanTextField(bodyStr(b, "refund_policy"))), id)
	}
	if bodyHas(b, "review_url") {
		_, _ = db.Exec(`UPDATE providers SET review_url=? WHERE id=?`, nullStr(cleanTextField(bodyStr(b, "review_url"))), id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func nullIntVal(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func handleAdminProviderDelete(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	id, ok := providerIDFromPath(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	_, _ = db.Exec(`DELETE FROM providers WHERE id = ?`, id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- admin products ----

var productFields = []string{"provider_id", "name", "slug", "cpu", "ram_mb", "storage_gb", "traffic_gb",
	"traffic_unlimited", "ipv4", "ipv6", "locations", "price_month", "price_year", "currency",
	"original_price", "original_currency", "original_period", "stock", "virtualization",
	"cpu_model", "arch", "disk_type", "traffic_direction", "port_speed", "test_ip", "buy_url", "source_url", "tags", "featured", "hot_score", "delisted", "promo_code", "review_url", "review_name", "review_url2", "review_name2"}

// normalizedProduct holds one product's columns as driver values.
type normalizedProduct map[string]any

// cleanTextSliceInput cleans a locations/tags input (array, JSON
// string or CSV) element-wise before normalizeStrSlice re-encodes it.
func cleanTextSliceInput(v any) any {
	switch t := v.(type) {
	case []string:
		return cleanTextSlice(t)
	case []any:
		out := []any{}
		for _, e := range t {
			if s, ok := e.(string); ok {
				if c := cleanTextField(s); c != "" {
					out = append(out, c)
				}
			}
		}
		return out
	case string:
		var arr []string
		if err := json.Unmarshal([]byte(t), &arr); err == nil {
			return cleanTextSlice(arr)
		}
		return cleanTextSlice(splitCSV(t))
	default:
		return v
	}
}

// normalizeProductInput mirrors Node's normalizeProductInput: body fields win,
// missing fields fall back to cur (nil cur = create).
func normalizeProductInput(b map[string]json.RawMessage, cur *productJSON) normalizedProduct {
	out := normalizedProduct{}
	get := func(f string) (any, bool) {
		if bodyHas(b, f) {
			return bodyValue(b, f), true
		}
		if cur == nil {
			return nil, false
		}
		return curField(cur, f), true
	}
	for _, f := range productFields {
		v, present := get(f)
		if !present {
			// Create with the field missing: Node runs the same conversion
			// on undefined (locations/tags -> '[]', bools -> 0, rest -> null),
			// so let nil flow through the switch instead of storing NULL
			// for every field.
			v = nil
		}
		switch f {
		case "locations", "tags":
			out[f] = normalizeStrSlice(cleanTextSliceInput(v))
		case "traffic_unlimited", "featured", "delisted":
			out[f] = boolInt(toBool(v))
		case "provider_id", "cpu", "ram_mb", "ipv4", "ipv6":
			out[f] = toIntOrNil(v)
		case "storage_gb", "traffic_gb", "price_month", "price_year", "original_price", "hot_score":
			out[f] = toFloatOrNil(v)
		case "buy_url", "source_url":
			// Editable product links (admin adds aff params later):
			// trim, empty clears to NULL.
			if s, ok := v.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out[f] = s
				} else {
					out[f] = nil
				}
			} else {
				out[f] = v
			}
		case "stock":
			// need_verify/need_login are derived display states, not
			// storable stock values (DB CHECK); keep unknown.
			if s, ok := v.(string); ok && s != "in" && s != "out" && s != "unknown" {
				out[f] = "unknown"
			} else {
				out[f] = v
			}
		case "slug":
			if s, ok := v.(string); ok && s != "" {
				out[f] = slugify(s)
			} else {
				out[f] = v
			}
		case "name", "virtualization", "cpu_model", "arch", "disk_type", "traffic_direction",
			"port_speed", "currency", "original_currency", "original_period",
			"promo_code", "test_ip":
			// Plain-text fields; some frontend views (compare page)
			// interpolate them unescaped, so strip angle brackets
			// at ingest (audit #5 backend mitigation).
			if s, ok := v.(string); ok {
				out[f] = cleanTextField(s)
			} else {
				out[f] = v
			}
		default:
			out[f] = v
		}
	}
	if out["slug"] == nil || out["slug"] == "" {
		if name, ok := out["name"].(string); ok && name != "" {
			out["slug"] = slugify(name)
		}
	}
	return out
}

// validProductLinks: buy/source links are admin-editable (aff params);
// when present they must be real http(s) URLs.
func validProductLinks(norm normalizedProduct) bool {
	for _, f := range []string{"buy_url", "source_url", "review_url", "review_url2"} {
		if v, ok := norm[f].(string); ok && v != "" {
			if _, ok := safeHTTPURL(v); !ok {
				return false
			}
		}
	}
	return true
}

// bodyValue converts a raw JSON value to a plain Go value.
func bodyValue(b map[string]json.RawMessage, key string) any {
	raw := b[key]
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func curField(cur *productJSON, f string) any {
	switch f {
	case "provider_id":
		return cur.ProviderID
	case "name":
		return cur.Name
	case "slug":
		return cur.Slug
	case "cpu":
		return nullInt64(cur.CPU)
	case "ram_mb":
		return nullInt64(cur.RAMMB)
	case "storage_gb":
		return nullFloat64(cur.StorageGB)
	case "traffic_gb":
		return nullFloat64(cur.TrafficGB)
	case "traffic_unlimited":
		return cur.TrafficUnlimited
	case "ipv4":
		return nullInt64(cur.IPv4)
	case "ipv6":
		return nullInt64(cur.IPv6)
	case "locations":
		return cur.Locations
	case "price_month":
		return nullFloat64(cur.PriceMonth)
	case "price_year":
		return nullFloat64(cur.PriceYear)
	case "currency":
		return nullStrPtr(cur.Currency)
	case "original_price":
		return nullFloat64(cur.OriginalPrice)
	case "original_currency":
		return nullStrPtr(cur.OriginalCurrency)
	case "original_period":
		return nullStrPtr(cur.OriginalPeriod)
	case "stock":
		return nullStrPtr(cur.Stock)
	case "virtualization":
		return nullStrPtr(cur.Virtualization)
	case "cpu_model":
		return nullStrPtr(cur.CPUModel)
	case "arch":
		return nullStrPtr(cur.Arch)
	case "disk_type":
		return nullStrPtr(cur.DiskType)
	case "traffic_direction":
		return nullStrPtr(cur.TrafficDirection)
	case "port_speed":
		return nullStrPtr(cur.PortSpeed)
	case "test_ip":
		return nullStrPtr(cur.TestIP)
	case "buy_url":
		return nullStrPtr(cur.BuyURL)
	case "source_url":
		return nullStrPtr(cur.SourceURL)
	case "tags":
		return cur.Tags
	case "featured":
		return cur.Featured
	case "hot_score":
		return nullInt64(cur.HotScore)
	case "delisted":
		return cur.Delisted
	case "promo_code":
		return nullStrPtr(cur.PromoCode)
	case "review_url":
		return nullStrPtr(cur.ReviewURL)
	case "review_name":
		return nullStrPtr(cur.ReviewName)
	case "review_url2":
		return nullStrPtr(cur.ReviewURL2)
	case "review_name2":
		return nullStrPtr(cur.ReviewName2)
	}
	return nil
}

func nullInt64(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}
func nullFloat64(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}
func nullStrPtr(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

func toBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t != "" && t != "false" && t != "0"
	case nil:
		return false
	}
	return v != nil
}

func toIntOrNil(v any) any {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	case string:
		if t == "" {
			return nil
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil {
			return nil
		}
		return int64(f)
	case nil:
		return nil
	case bool:
		if t {
			return int64(1)
		}
		return int64(0)
	}
	return nil
}

func toFloatOrNil(v any) any {
	switch t := v.(type) {
	case float64:
		return t
	case int64:
		return float64(t)
	case int:
		return float64(t)
	case string:
		if t == "" {
			return nil
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil {
			return nil
		}
		return f
	case nil:
		return nil
	case bool:
		if t {
			return float64(1)
		}
		return float64(0)
	}
	return nil
}

// normalizeStrSlice mirrors Node: string input is JSON-parsed or comma-split;
// arrays pass through; result is a JSON array string.
func normalizeStrSlice(v any) string {
	switch t := v.(type) {
	case []string:
		return toJSONStr(t)
	case []any:
		out := []string{}
		for _, e := range t {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return toJSONStr(out)
	case string:
		var arr []string
		if err := json.Unmarshal([]byte(t), &arr); err == nil {
			return toJSONStr(arr)
		}
		return toJSONStr(splitCSV(t))
	case nil:
		return "[]"
	}
	return "[]"
}

func handleAdminProductsList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rows, err := db.Query(`SELECT ` + productCols + `, pr.name AS provider_name FROM products p
		JOIN providers pr ON pr.id = p.provider_id ORDER BY p.id DESC LIMIT 500`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRowJoined(rows, 1)
		if err != nil {
			continue
		}
		items = append(items, p)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func handleAdminProductCreate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	norm := normalizeProductInput(b, nil)
	if !validProductLinks(norm) {
		writeErr(w, http.StatusBadRequest, "invalid_url")
		return
	}
	providerID, _ := norm["provider_id"].(int64)
	nameStr, _ := norm["name"].(string)
	if providerID == 0 || nameStr == "" {
		writeErr(w, http.StatusBadRequest, "provider_and_name_required")
		return
	}
	cols := strings.Join(productFields, ", ")
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(productFields)), ", ")
	args := make([]any, len(productFields))
	for i, f := range productFields {
		args[i] = norm[f]
	}
	res, err := db.Exec(`INSERT INTO products(`+cols+`) VALUES (`+marks+`)`, args...)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "db_error")
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func productIDFromAdminPath(r *http.Request) (int64, bool) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/admin/products/")
	id, err := strconv.ParseInt(strings.Trim(rest, "/"), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

func getProductRowByID(id int64) (*productJSON, error) {
	rows, err := db.Query(`SELECT `+productCols+` FROM products p WHERE p.id = ?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, sqlErrNoRows
	}
	return scanProductRow(rows)
}

var sqlErrNoRows = fmt.Errorf("not found")

func handleAdminProductUpdate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	id, ok := productIDFromAdminPath(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	cur, err := getProductRowByID(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	b := decodeBody(r)
	norm := normalizeProductInput(b, cur)
	if !validProductLinks(norm) {
		writeErr(w, http.StatusBadRequest, "invalid_url")
		return
	}
	sets := make([]string, len(productFields))
	args := make([]any, len(productFields))
	for i, f := range productFields {
		sets[i] = f + " = ?"
		args[i] = norm[f]
	}
	args = append(args, id)
	_, _ = db.Exec(`UPDATE products SET `+strings.Join(sets, ", ")+`, updated_at = datetime('now') WHERE id = ?`, args...)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleAdminProductDelete(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	id, ok := productIDFromAdminPath(r)
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	_, _ = db.Exec(`DELETE FROM products WHERE id = ?`, id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- scrape ----

func handleAdminScrape(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	u, ok := safeHTTPURL(bodyStr(b, "url"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "invalid_url")
		return
	}
	// Single-page mode (单个抓取): fetch and parse only the given URL —
	// no sitemap discovery, no link following, no archive history. The
	// result carries Single so it is recorded as single-page in the
	// history and never delists on apply.
	single, _ := bodyBool(b, "single")
	result, err := func() (*scrapeResult, error) {
		// A provider whose website matches the URL gets its crawl
		// config + rule overrides; everyone else uses the shared
		// rule library with defaults.
		providerID, website, found := findProviderByURL(u)
		pc := resolveScrapeConfig(providerID, website)
		rules := defaultSeedRules()
		if found {
			if rs, rerr := loadRulesForScrape(providerID); rerr == nil {
				rules = rs
			}
		}
		if single {
			return scrapeSinglePageWithConfig(u, pc, rules)
		}
		return scrapeProviderWithConfig(u, pc, rules)
	}()
	if err != nil {
		msg := redactErrorText(err)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "scrape_failed", "message": msg})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func handleAdminScrapeApply(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	var body struct {
		Provider struct {
			Name        string  `json:"name"`
			Slug        string  `json:"slug"`
			Website     string  `json:"website"`
			LogoURL     *string `json:"logo_url"`
			Description string  `json:"description"`
		} `json:"provider"`
		Products []ScrapedProduct `json:"products"`
		// Full is set by scrapeProvider when the crawl started at the
		// provider homepage and covered the whole site. Only then may
		// products missing from this apply be marked delisted: applying
		// one category page must not delist the other categories.
		Full bool `json:"full"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "provider_required")
		return
	}
	body.Provider.Name = cleanTextField(body.Provider.Name)
	if body.Provider.Name == "" {
		writeErr(w, http.StatusBadRequest, "provider_required")
		return
	}
	if safe, ok := safeHTTPURL(body.Provider.Website); ok {
		body.Provider.Website = safe
	} else {
		body.Provider.Website = ""
	}
	if body.Provider.LogoURL != nil {
		if safe, ok := safeImageURL(*body.Provider.LogoURL); ok {
			body.Provider.LogoURL = &safe
		} else {
			body.Provider.LogoURL = nil
		}
	}
	slug := body.Provider.Slug
	if slug != "" {
		slug = slugify(slug)
	} else {
		slug = slugify(body.Provider.Name)
	}
	var prowID int64
	var prowName, prowDesc string
	var prowWebsite, prowLogoPtr *string
	err := db.QueryRow(`SELECT id, name, website, logo_url, description FROM providers WHERE slug = ?`, slug).
		Scan(&prowID, &prowName, &prowWebsite, &prowLogoPtr, &prowDesc)
	if err != nil && body.Provider.Website != "" {
		err = db.QueryRow(`SELECT id, name, website, logo_url, description FROM providers WHERE website = ?`, body.Provider.Website).
			Scan(&prowID, &prowName, &prowWebsite, &prowLogoPtr, &prowDesc)
	}
	var providerID int64
	if err == nil {
		website := body.Provider.Website
		if website == "" && prowWebsite != nil {
			if safe, ok := safeHTTPURL(*prowWebsite); ok {
				website = safe
			}
		}
		logo := prowLogoPtr
		if logo != nil {
			if safe, ok := safeImageURL(*logo); ok {
				logo = &safe
			} else {
				logo = nil
			}
		}
		if body.Provider.LogoURL != nil {
			logo = body.Provider.LogoURL
		}
		desc := body.Provider.Description
		if desc == "" {
			desc = prowDesc
		}
		// An existing provider keeps its stored name: the scraped name
		// comes from a page title, and a WHMCS store page titles
		// itself "Shopping Cart - RackNerd" — applying that would
		// rename the provider to "Shopping Cart". Renaming belongs
		// in provider management, not in a scrape apply.
		_, _ = db.Exec(`UPDATE providers SET name=?, website=?, logo_url=?, description=? WHERE id=?`,
			prowName, website, nullStrVal(logo), desc, prowID)
		providerID = prowID
	} else {
		res, err := db.Exec(`INSERT INTO providers(name, slug, website, logo_url, description, verified, is_default)
			VALUES (?, ?, ?, ?, ?, 1, 0)`, body.Provider.Name, slug, nullStr(body.Provider.Website),
			nullStrVal(body.Provider.LogoURL), body.Provider.Description)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "db_error")
			return
		}
		providerID, _ = res.LastInsertId()
	}
	// Known providers get their initial scrape config on first apply
	// (soutarmc excludes /vps-hosting/; RackNerd/DMIT record their entry URL).
	var storedWebsite string
	_ = db.QueryRow(`SELECT COALESCE(website,'') FROM providers WHERE id=?`, providerID).Scan(&storedWebsite)
	ensureSeedScrapeConfig(providerID, storedWebsite)
	inserted, updated, skipped, delisted := 0, 0, 0, 0
	seenIDs := []int64{}
	for _, p := range body.Products {
		// Merchant-controlled text/URLs: strip angle brackets and
		// drop non-http(s) links before anything is stored (#5).
		p.Name = cleanTextField(p.Name)
		p.Virtualization = cleanTextPtr(p.Virtualization)
		p.CPUModel = cleanTextPtr(p.CPUModel)
		p.Arch = cleanTextPtr(p.Arch)
		p.DiskType = cleanTextPtr(p.DiskType)
		p.PortSpeed = cleanTextPtr(p.PortSpeed)
		p.Currency = cleanTextField(p.Currency)
		p.Locations = cleanTextSlice(p.Locations)
		p.Tags = cleanTextSlice(p.Tags)
		if p.BuyURL != nil {
			if safe, ok := safeHTTPURL(*p.BuyURL); ok {
				p.BuyURL = &safe
			} else {
				p.BuyURL = nil
			}
		}
		if safe, ok := safeHTTPURL(p.SourceURL); ok {
			p.SourceURL = safe
		} else {
			p.SourceURL = ""
		}
		if p.Name == "" || (p.PriceMonth == nil && p.PriceYear == nil) {
			skipped++
			continue
		}
		// Identity is provider + name + price. The name carries the
		// category prefix, so the same plan on two lines stays two rows.
		// The price must stay in the identity: the same plan at an old
		// price is a different record (history), and two live configs
		// can share a name at different prices (e.g. two "Dual Intel
		// Xeon E5-2650 v2" servers at $199 and $245). A repriced plan
		// therefore inserts a new row and the old-price row is marked
		// delisted by the full-crawl pass below — never overwritten.
		// NOTE: both prices use IS with AND, not OR: a yearly plan has
		// price_month NULL, so an OR would match any same-name yearly
		// plan regardless of price_year (NULL IS NULL is true).
		var cur *productJSON
		rows, qerr := db.Query(`SELECT `+productCols+` FROM products p WHERE provider_id = ? AND name = ?
			AND price_month IS ? AND price_year IS ?`, providerID, p.Name,
			nullFloat64(p.PriceMonth), nullFloat64(p.PriceYear))
		if qerr == nil {
			if rows.Next() {
				cur, _ = scanProductRow(rows)
			}
			rows.Close()
		}
		if cur != nil {
			dupID := cur.ID
			// Refresh the row from the scrape; an unchanged row counts as
			// skipped, a changed one as updated. Either way the plan is
			// present on the live site, so a delisted mark is cleared.
			changed := cur.stockVal() != p.Stock || cur.Delisted != p.Delisted ||
				!strSliceEq(cur.Locations, p.Locations) ||
				!floatPtrEq(cur.StorageGB, p.StorageGB) || !floatPtrEq(cur.TrafficGB, p.TrafficGB) ||
				!floatPtrEq(cur.PriceMonth, p.PriceMonth) || !floatPtrEq(cur.PriceYear, p.PriceYear) ||
				!intPtrEq(cur.CPU, p.CPU) || !intPtrEq(cur.RAMMB, p.RAMMB) ||
				!strPtrEq(cur.Virtualization, p.Virtualization) || !strPtrEq(cur.CPUModel, p.CPUModel) ||
				!strPtrEq(cur.Arch, p.Arch) || !strPtrEq(cur.DiskType, p.DiskType) ||
				!strPtrEq(cur.PortSpeed, p.PortSpeed) || !strPtrEq(cur.BuyURL, p.BuyURL) ||
				!strPtrEq(cur.SourceURL, &p.SourceURL) ||
				!strPtrEq(cur.Source, nullStr(p.Source)) || !strPtrEq(cur.SnapshotDate, nullStr(p.SnapshotDate))
			_, _ = db.Exec(`UPDATE products SET cpu=?, ram_mb=?, storage_gb=?, traffic_gb=?,
				traffic_unlimited=?, ipv4=?, ipv6=?, locations=?, price_month=?, price_year=?,
				currency=?, stock=?, virtualization=?, cpu_model=?, arch=?, disk_type=?, port_speed=?,
				buy_url=?, source_url=?, tags=?, delisted=?, source=?, snapshot_date=?,
				updated_at = datetime('now') WHERE id=?`,
				nullInt64(p.CPU), nullInt64(p.RAMMB), nullFloat64(p.StorageGB),
				nullFloat64(p.TrafficGB), p.TrafficUnlimited, p.IPv4, p.IPv6, toJSONStr(p.Locations),
				nullFloat64(p.PriceMonth), nullFloat64(p.PriceYear),
				p.Currency, p.Stock, nullStrPtr(p.Virtualization), nullStrPtr(p.CPUModel),
				nullStrPtr(p.Arch), nullStrPtr(p.DiskType), nullStrPtr(p.PortSpeed),
				nullStrPtr(p.BuyURL), p.SourceURL, toJSONStr(p.Tags), boolInt(p.Delisted),
				nullStr(p.Source), nullStr(p.SnapshotDate), dupID)
			if changed {
				updated++
			} else {
				skipped++
			}
			recordPriceHistory(dupID, p.PriceMonth, p.PriceYear)
			seenIDs = append(seenIDs, dupID)
			continue
		}
		slug := slugify(p.Name) + "-" + strconv.FormatInt(time.Now().UnixMilli(), 10) + "-" + strconv.Itoa(inserted)
		res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, cpu, ram_mb, storage_gb,
			traffic_gb, traffic_unlimited, ipv4, ipv6, locations, price_month, price_year, currency,
			stock, delisted, virtualization, cpu_model, arch, disk_type, port_speed, buy_url, source_url, tags,
			source, snapshot_date)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			providerID, p.Name, slug, nullInt64(p.CPU), nullInt64(p.RAMMB), nullFloat64(p.StorageGB),
			nullFloat64(p.TrafficGB), p.TrafficUnlimited, p.IPv4, p.IPv6, toJSONStr(p.Locations),
			nullFloat64(p.PriceMonth), nullFloat64(p.PriceYear), p.Currency, p.Stock, boolInt(p.Delisted),
			nullStrPtr(p.Virtualization), nullStrPtr(p.CPUModel), nullStrPtr(p.Arch), nullStrPtr(p.DiskType), nullStrPtr(p.PortSpeed),
			nullStrPtr(p.BuyURL), p.SourceURL, toJSONStr(p.Tags), nullStr(p.Source), nullStr(p.SnapshotDate))
		if err != nil {
			skipped++
			continue
		}
		if id, err := res.LastInsertId(); err == nil {
			recordPriceHistory(id, p.PriceMonth, p.PriceYear)
			seenIDs = append(seenIDs, id)
		}
		inserted++
	}
	// Full crawl only: plans of this provider that did not appear in this
	// scrape are no longer sold — keep them, marked delisted, never delete.
	if body.Full && len(seenIDs) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(seenIDs)), ", ")
		args := []any{providerID}
		for _, id := range seenIDs {
			args = append(args, id)
		}
		res, err := db.Exec(`UPDATE products SET delisted = 1, updated_at = datetime('now')
			WHERE provider_id = ? AND delisted = 0 AND id NOT IN (`+placeholders+`)`, args...)
		if err == nil {
			if n, err := res.RowsAffected(); err == nil {
				delisted = int(n)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider_id": providerID,
		"inserted": inserted, "skipped": skipped, "updated": updated, "delisted": delisted})
}

// ---- scrape rules (library) ----

func handleAdminScrapeRules(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	switch r.Method {
	case http.MethodGet:
		rules, err := listScrapeRules()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		if rules == nil {
			rules = []scrapeRule{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
	case http.MethodPost:
		var rule scrapeRule
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&rule); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body")
			return
		}
		rule.ID = 0
		id, err := insertScrapeRule(&rule)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rule.ID = id
		writeJSON(w, http.StatusCreated, rule)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

func handleAdminScrapeRuleByID(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/admin/scrape-rules/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if len(parts) == 2 && parts[1] == "move" {
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		var body struct {
			Direction string `json:"direction"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body")
			return
		}
		if err := moveScrapeRule(id, body.Direction); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	switch r.Method {
	case http.MethodPut:
		var rule scrapeRule
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&rule); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body")
			return
		}
		// provider_id is set at creation; keep the existing one.
		cur, ok, err := getScrapeRule(id)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		if !ok {
			writeErr(w, http.StatusNotFound, "not_found")
			return
		}
		rule.ProviderID = cur.ProviderID
		if err := updateScrapeRule(id, &rule); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rule.ID = id
		writeJSON(w, http.StatusOK, rule)
	case http.MethodDelete:
		if err := deleteScrapeRule(id); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

// ---- provider scrape config ----

func providerIDAndSuffix(r *http.Request, suffix string) (int64, bool) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/admin/providers/")
	if !strings.HasSuffix(rest, suffix) {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.Trim(strings.TrimSuffix(rest, suffix), "/"), 10, 64)
	if err != nil {
		return 0, false
	}
	return id, true
}

func validateScrapeConfigRefs(cfg *scrapeConfig) error {
	if cfg == nil {
		return nil
	}
	if cfg.MaxPages < 0 || cfg.MaxProducts < 0 {
		return fmt.Errorf("scrape_config_limits_invalid")
	}
	for _, id := range append(append([]int64{}, cfg.PreferRules...), cfg.DisableRules...) {
		if _, ok, err := getScrapeRule(id); err != nil {
			return err
		} else if !ok {
			return fmt.Errorf("rule_not_found")
		}
	}
	return nil
}

func handleAdminProviderScrapeConfig(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	id, ok := providerIDAndSuffix(r, "/scrape-config")
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var website string
	if err := db.QueryRow(`SELECT website FROM providers WHERE id=?`, id).Scan(&website); err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	switch r.Method {
	case http.MethodGet:
		cfg, saved := getScrapeConfig(id)
		writeJSON(w, http.StatusOK, map[string]any{
			"provider_id": id,
			"website":     website,
			"config":      cfg,
			"saved":       saved,
			"seed":        seedScrapeConfigByHost(hostOf(website)),
		})
	case http.MethodPut:
		var cfg *scrapeConfig
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body")
			return
		}
		if err := validateScrapeConfigRefs(cfg); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := putScrapeConfig(id, cfg); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": cfg})
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	}
}

// handleAdminProviderScrapeTest dry-runs a scrape with a draft config:
// recognition only, nothing is imported. The response is the scrape
// result with the per-rule breakdown (rule_results).
func handleAdminProviderScrapeTest(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	id, ok := providerIDAndSuffix(r, "/scrape-test")
	if !ok {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var website string
	if err := db.QueryRow(`SELECT website FROM providers WHERE id=?`, id).Scan(&website); err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	var body struct {
		Config *scrapeConfig `json:"config"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_body")
		return
	}
	cfg := body.Config
	if cfg == nil {
		cfg = resolveScrapeConfig(id, website)
	}
	if err := validateScrapeConfigRefs(cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	entry := ""
	if cfg != nil && cfg.EntryURL != "" {
		entry = cfg.EntryURL
	}
	if entry == "" {
		entry = website
	}
	if !strings.HasPrefix(strings.ToLower(entry), "http://") && !strings.HasPrefix(strings.ToLower(entry), "https://") {
		writeErr(w, http.StatusBadRequest, "invalid_url")
		return
	}
	rules, err := loadRulesForScrapeWithConfig(id, cfg)
	if err != nil {
		// Rule loading must not block a test: fall back to the seed library.
		rules = defaultSeedRules()
	}
	result, err := scrapeProviderWithConfig(entry, cfg, rules)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "scrape_failed", "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// ---- stock monitor ----

var probeCursor = 0

// applyStockProbe probes one product and applies the result: stock
// flip, orderable-location refresh (WHMCS), and subscriber notification
// on out->in or on a new location appearing while in stock.
// Returns (changed, notified) as 0/1 counts.
func applyStockProbe(p *productJSON) (int, int) {
	// Disabled provider: products hidden storefront-wide and never
	// probed (fast/slow/manual/session re-probe all pass here), so
	// no stock flips or restock notifications while closed. Stock
	// keeps its pre-close value; re-enabling resumes probing.
	if db != nil {
		var enabled int
		if err := db.QueryRow(`SELECT COALESCE(enabled, 1) FROM providers WHERE id = ?`, p.ProviderID).Scan(&enabled); err == nil && enabled == 0 {
			return 0, 0
		}
	}
	src := ""
	if p.SourceURL != nil {
		src = *p.SourceURL
	}
	buy := ""
	if p.BuyURL != nil {
		buy = *p.BuyURL
	}
	// LET offer-feed products join the probe lanes (Lang: 加入扫描，
	// 修复误判), but only their buy link is probed — never the LET
	// post in source_url — and with the strict verdict: definitive
	// sold-out evidence flips out, anything undetermined (blocked,
	// need_verify/login, weak words, shared-page ambiguity) keeps
	// the current stock. No buy link: not probed, stays as pushed.
	isLET := isLETOfferProduct(p)
	if isLET && buy == "" {
		return 0, 0
	}
	if isNonOrderURL(buy) {
		return 0, 0 // BGP/LG 类购买链接不探、不建会话、不提醒
	}
	if !probeDue(p.ID) {
		return 0, 0
	}
	start := time.Now()
	// Stamp the attempt time immediately: a slow verdict (browser
	// queue, blocked exits) must not leave the check time stale.
	_, _ = db.Exec(`UPDATE products SET updated_at = datetime('now') WHERE id = ?`, p.ID)
	var next string
	var locs []string
	if isLET {
		next, locs = probeLETOfferStock(p.Name, buy)
	} else {
		next, locs = probeStockEx(p.Name, src, buy)
	}
	if next == "need_verify" || next == "need_login" {
		// Blocked merchant must appear in the admin browser-session
		// list so the verify window is one click away (Lang
		// 2027-01-02), not only in the reminder message.
		if buy != "" {
			ensureBrowserSessionForURL(buy)
		}
		// Any merchant intercepted: remind the admin (email+TG,
		// 24h shared throttle) with merchant context; wording
		// distinguishes LET新商家 from 已有商家.
		maybeNotifyProviderBlocked(p, buy, next, isLET)
		// Undetermined until the admin passes verification (or logs
		// in, for account-walled pages) in the browser session: keep
		// any known in/out verdict, record a failed probe for
		// backoff, and let the API show 需验证/需登录 for unknowns.
		recordProbe(p.ID, "", locs, time.Since(start))
		// Still stamp the check time: the probe ran, it just could
		// not get a verdict until verification/login. Known stock
		// is kept; probe_status exposes 需验证/需登录 alongside it.
		_, _ = db.Exec(`UPDATE products SET updated_at = datetime('now') WHERE id = ?`, p.ID)
		return 0, 0
	}
	recordProbe(p.ID, next, locs, time.Since(start))
	_, _ = db.Exec(`UPDATE products SET updated_at = datetime('now') WHERE id = ?`, p.ID)
	if next == "" {
		return 0, 0
	}
	// Successful verdict: blocked state ends (LET-new mark +
	// reminder throttle clear), so a re-block reminds again.
	clearProviderBlockMark(p.ProviderID)
	// Probe succeeded: clear any stale blocked mark on the buy
	// domain's browser session so cards/API stop showing 需验证.
	if buy != "" {
		if u, err := url.Parse(buy); err == nil && u.Host != "" {
			_, _ = db.Exec(`UPDATE browser_sessions SET last_status='ok', last_error='' WHERE lower(host) IN (lower(?), lower(?)) AND last_status IN ('need_verify','need_login','grace')`, u.Host, strings.TrimPrefix(u.Host, "www."))
		}
	}
	prev := p.stockVal()
	prevLocs := append([]string{}, p.Locations...)
	changed := 0
	if next != prev {
		changed = 1
	}
	// Always stamp the check time so the UI shows the last probe,
	// not the last stock change.
	_, _ = db.Exec(`UPDATE products SET stock = ?, updated_at = datetime('now') WHERE id = ?`, next, p.ID)
	// Location-level restock: the WHMCS config page lists exactly the
	// datacenters orderable now. A location appearing that was not
	// there before is a restock for that location even when the plan
	// as a whole stayed "in".
	var newLocs, removedLocs []string
	if next == "in" && len(locs) > 0 {
		old := map[string]bool{}
		for _, l := range p.Locations {
			old[l] = true
		}
		cur := map[string]bool{}
		for _, l := range locs {
			cur[l] = true
			if !old[l] {
				newLocs = append(newLocs, l)
			}
		}
		for _, l := range p.Locations {
			if !cur[l] {
				removedLocs = append(removedLocs, l)
			}
		}
		if !strSliceEq(p.Locations, locs) {
			_, _ = db.Exec(`UPDATE products SET locations = ?, updated_at = datetime('now') WHERE id = ?`, toJSONStr(locs), p.ID)
			p.Locations = locs
		}
	}
	// Timeline events (restock/soldout/location/qty), recorded for
	// every verdict flip — including sold-out, which never notifies.
	// 60s dedup inside recordStockEvent absorbs fast-lane repeats.
	recordProbeEvents(p, prev, next, prevLocs, locs)
	restock := prev == "out" && next == "in"
	locRestock := next == "in" && prev == "in" && (len(newLocs) > 0 || len(removedLocs) > 0) && len(prevLocs) > 0
	if !restock && !locRestock {
		return changed, 0
	}
	var prowName string
	_ = db.QueryRow(`SELECT name FROM providers WHERE id = ?`, p.ProviderID).Scan(&prowName)
	p2 := *p
	p2.Stock = &next
	p2.ProviderName = &prowName
	// Collect subscribers first, then notify: notifying writes to the
	// DB, which must not happen while rows are open (single connection).
	users := []*userRow{}
	subRows, err := db.Query(`SELECT u.id, u.email, u.password_hash, u.name, u.telegram_username, u.tg_chat_id, u.google_id, u.is_admin, u.email_verified, u.created_at FROM subscriptions s JOIN users u ON u.id = s.user_id WHERE s.product_id = ?`, p.ID)
	if err == nil {
		for subRows.Next() {
			u := &userRow{}
			if err := subRows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.TelegramUsername,
				&u.TgChatID, &u.GoogleID, &u.IsAdmin, &u.EmailVerified, &u.CreatedAt); err == nil {
				users = append(users, u)
			}
		}
		subRows.Close()
	}
	notified := 0
	already := map[int64]bool{}
	for _, u := range users {
		already[u.ID] = true
		outs := notifySubscriberLocChange(u, &p2, newLocs, removedLocs)
		for _, o := range outs {
			if o.Status == "sent" {
				notified++
				break
			}
		}
	}
	guestRows, gerr := db.Query(`SELECT email, telegram FROM guest_subscriptions WHERE product_id = ?`, p.ID)
	if gerr == nil {
		guests := []*userRow{}
		for guestRows.Next() {
			var em, tg string
			if err := guestRows.Scan(&em, &tg); err == nil {
				gu := &userRow{Email: em}
				if tg != "" {
					gu.TelegramUsername = &tg
				}
				guests = append(guests, gu)
			}
		}
		guestRows.Close()
		for _, gu := range guests {
			for _, o := range notifySubscriberLocChange(gu, &p2, newLocs, removedLocs) {
				if o.Status == "sent" {
					notified++
					break
				}
			}
		}
	}
	notified += notifyRuleSubscribers(&p2, newLocs, already)
	if locRestock && changed == 0 {
		changed = 1
	}
	return changed, notified
}

// stockCycle runs one probe pass over the next batch (max 15) and notifies
// subscribers when a product flips from out to in. Delisted plans are
// skipped: a plan that no longer sells must never be flipped back to "in"
// by a page-level probe.
func stockCycle() (checked, changed, notified int) {
	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p
		WHERE (source_url IS NOT NULL OR buy_url IS NOT NULL) AND COALESCE(p.delisted, 0) = 0 ORDER BY id`)
	if err != nil {
		return 0, 0, 0
	}
	all := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRow(rows)
		if err != nil {
			continue
		}
		// Lane split: WHMCS buy-link products belong to the fast
		// lane only. The slow lane must not re-probe them — two
		// lanes racing the same product manufactured duplicate
		// restock events/notifications.
		if p.BuyURL != nil && whmcsPID(*p.BuyURL) != "" {
			continue
		}
		all = append(all, p)
	}
	rows.Close()
	if len(all) == 0 {
		return 0, 0, 0
	}
	batch := []*productJSON{}
	for i := 0; i < len(all) && i < 15; i++ {
		batch = append(batch, all[(probeCursor+i)%len(all)])
	}
	probeCursor = (probeCursor + len(batch)) % len(all)
	for _, p := range batch {
		checked++
		c, n := applyStockProbe(p)
		changed += c
		notified += n
	}
	return checked, changed, notified
}

// stockLoop runs the background recheck loop forever.
func stockLoop() {
	time.Sleep(5 * time.Second)
	for {
		cycleStart := time.Now()
		func() {
			defer func() {
				_ = recover()
			}()
			stockCycle()
		}()
		if wait := time.Duration(stockCheckIntervalSeconds())*time.Second - time.Since(cycleStart); wait > 0 {
			time.Sleep(wait)
		}
	}
}

func handleAdminStockCheck(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	// One immediate pass over the first 15 probables (same logic as the loop).
	// Delisted plans are skipped, same as in stockCycle.
	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p
		WHERE (source_url IS NOT NULL OR buy_url IS NOT NULL) AND COALESCE(p.delisted, 0) = 0 ORDER BY id LIMIT 15`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	all := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRow(rows)
		if err != nil {
			continue
		}
		if p.BuyURL != nil && whmcsPID(*p.BuyURL) != "" {
			continue // fast lane covers WHMCS products below
		}
		all = append(all, p)
	}
	rows.Close()
	checked, changed, notified := 0, 0, 0
	for _, p := range all {
		checked++
		c, n := applyStockProbe(p)
		changed += c
		notified += n
	}
	// Also run one fast-lane pass + specials discovery so the button
	// exercises the WHMCS path immediately.
	fc, fch, fn := fastStockCycle()
	discovered := discoverRackNerdSpecials()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "checked": checked, "changed": changed, "notified": notified,
		"fast_checked": fc, "fast_changed": fch, "fast_notified": fn, "discovered": discovered})
}
