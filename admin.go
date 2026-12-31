// Admin handlers + the stock monitor loop.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// dbQuerier is satisfied by *sql.DB, *sql.Tx and *sql.Conn, so helpers
// can run either standalone or inside a caller's transaction. This
// matters because the pool has a single connection: any db.* call made
// while a transaction is open deadlocks waiting for that connection.
type dbQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// setSettingOn is setSetting with the error surfaced (db.go's setSetting
// swallows it), runnable on any querier including a transaction.
func setSettingOn(q dbQuerier, key string, value any) error {
	var v string
	switch t := value.(type) {
	case string:
		v = t
	case nil:
		v = ""
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		v = string(b)
	}
	_, err := q.ExecContext(context.Background(), `INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, v)
	return err
}

func setSettingChecked(key string, value any) error {
	return setSettingOn(db, key, value)
}

// normalizeStock maps any scraped/manual stock value onto the three
// values the products.stock CHECK constraint allows.
func normalizeStock(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "in":
		return "in"
	case "out":
		return "out"
	default:
		return "unknown"
	}
}

// validPricePtr reports whether a price may be stored: nil (no price)
// is fine, NaN/Inf/negative are not. JSON numbers cannot carry Inf/NaN,
// but numeric strings ("Inf", "-5") reach here via bodyFloat/ParseFloat
// and scrape payloads, so every write path checks.
func validPricePtr(p *float64) bool {
	return p == nil || (!math.IsNaN(*p) && !math.IsInf(*p, 0) && *p >= 0)
}

func validPriceValue(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case float64:
		return validPricePtr(&t)
	case int64:
		return t >= 0
	case int:
		return t >= 0
	}
	return false
}

var secretKeys = map[string]bool{
	"tg_bot_token":         true,
	"smtp_pass":            true,
	"google_client_secret": true,
	"turnstile_secret_key": true,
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
		var k string
		var v sql.NullString
		if err := rows.Scan(&k, &v); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		if secretKeys[k] && v.String != "" {
			out[k] = "********"
		} else {
			out[k] = parseJSONValue(v.String, v.String)
		}
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	out["stock_check_interval_seconds"] = stockCheckIntervalSeconds()
	writeJSON(w, http.StatusOK, map[string]any{"settings": out})
}

func handleAdminSettingsPut(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	// One transaction for the whole save: a failure halfway must not
	// leave half the settings applied while reporting an error.
	tx, err := db.Begin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer tx.Rollback()
	for k, raw := range b {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_body")
			return
		}
		if secretKeys[k] {
			if s, ok := v.(string); ok && s == "********" {
				continue // keep existing secret
			}
		}
		if k == "stock_check_interval_seconds" {
			f := 0.0
			switch t := v.(type) {
			case float64:
				f = t
			case string:
				f, _ = strconv.ParseFloat(strings.TrimSpace(t), 64)
			}
			if f == 0 || math.IsNaN(f) || math.IsInf(f, 0) {
				f = 300
			}
			s := int(jsRound(f))
			if s < 60 {
				s = 60
			}
			if err := setSettingOn(tx, k, s); err != nil {
				writeErr(w, http.StatusInternalServerError, "db_error")
				return
			}
			continue
		}
		if v == nil {
			v = ""
		}
		if err := setSettingOn(tx, k, v); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stock_check_interval_seconds": stockCheckIntervalSeconds()})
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
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- backup / restore / system info ----

var requiredBackupTables = []string{"providers", "products", "settings", "users", "sessions"}

func validateBackupDB(path string) error {
	vdb, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return err
	}
	defer vdb.Close()
	vdb.SetMaxOpenConns(1)
	// A truncated/corrupt upload can still carry a readable schema;
	// quick_check catches page-level corruption before we swap it in.
	var check string
	if err := vdb.QueryRow(`PRAGMA quick_check`).Scan(&check); err != nil {
		return err
	}
	if check != "ok" {
		return fmt.Errorf("backup integrity check: %s", check)
	}
	for _, t := range requiredBackupTables {
		var name string
		if err := vdb.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, t).Scan(&name); err != nil {
			return fmt.Errorf("missing table %s", t)
		}
	}
	return nil
}

// maxRestoreBytes caps a restore upload (multipart body included).
const maxRestoreBytes = 200 << 20

func handleAdminBackup(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	// VACUUM INTO a temp file: a consistent snapshot including WAL
	// contents, without checkpointing or copying the live file while
	// writers may be appending to it. The temp dir is removed after
	// the download finishes (or fails).
	dir, err := os.MkdirTemp("", "sd-backup-*")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer os.RemoveAll(dir)
	tmpPath := filepath.Join(dir, "backup.db")
	// VACUUM INTO takes a filename literal; quote-escape the temp path
	// (it is ours, but TMPDIR could contain a quote).
	quoted := "'" + strings.ReplaceAll(tmpPath, "'", "''") + "'"
	if _, err := db.Exec(`VACUUM INTO ` + quoted); err != nil {
		log.Printf("admin backup: VACUUM INTO: %v", err)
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
	name := "servernavigation-backup-" + time.Now().Format("20060102-150405") + ".db"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	if _, err := io.Copy(w, f); err != nil {
		// Headers are already sent; only log the truncated download.
		log.Printf("admin backup: send: %v", err)
	}
}

func handleAdminRestore(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	if dbFilePath == "" {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// Hard cap on the whole multipart body, not just the file part:
	// without it an oversized upload fills memory/disk before any
	// size check runs. ParseMultipartForm's argument is only the
	// in-memory threshold; larger parts spill to temp files, which
	// RemoveAll cleans up.
	r.Body = http.MaxBytesReader(w, r.Body, maxRestoreBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, "backup_too_large")
		} else {
			writeErr(w, http.StatusBadRequest, "invalid_backup")
		}
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	f, _, err := r.FormFile("backup")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_backup")
		return
	}
	defer f.Close()
	// Stream to a temp file instead of ReadAll: a 200MB backup must
	// not sit in memory. LimitReader+1 detects an over-limit file
	// even if the multipart framing somehow slipped past the cap.
	tmp, err := os.CreateTemp("", "sd-restore-*.db")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	n, copyErr := io.Copy(tmp, io.LimitReader(f, maxRestoreBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		var maxErr *http.MaxBytesError
		if errors.As(copyErr, &maxErr) {
			writeErr(w, http.StatusRequestEntityTooLarge, "backup_too_large")
		} else {
			writeErr(w, http.StatusBadRequest, "invalid_backup")
		}
		return
	}
	if closeErr != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n > maxRestoreBytes {
		writeErr(w, http.StatusRequestEntityTooLarge, "backup_too_large")
		return
	}
	if n == 0 {
		writeErr(w, http.StatusBadRequest, "invalid_backup")
		return
	}
	if err := validateBackupDB(tmpPath); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_backup")
		return
	}
	staging := dbFilePath + ".restore"
	if err := copyFile(tmpPath, staging); err != nil {
		os.Remove(staging)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// Keep the current DB as .bak by renaming (atomic, no copy of a
	// live WAL file), drop its WAL/SHM so the restored DB never
	// replays the old journal, then swap the staging file in. Any
	// failure after the first rename rolls the .bak back.
	bak := dbFilePath + ".bak"
	if err := os.Rename(dbFilePath, bak); err != nil {
		os.Remove(staging)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	rollback := func() {
		os.Remove(staging)
		if err := os.Rename(bak, dbFilePath); err != nil {
			log.Printf("admin restore: rollback rename: %v", err)
		}
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(dbFilePath + suffix); err != nil && !os.IsNotExist(err) {
			log.Printf("admin restore: remove %s: %v", suffix, err)
			rollback()
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
	}
	if err := os.Rename(staging, dbFilePath); err != nil {
		rollback()
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restarting": true})
	// Restart the container (Docker restart policy brings it back with the
	// restored DB). Delay briefly so the response flushes first.
	go func() {
		time.Sleep(500 * time.Millisecond)
		os.Exit(0)
	}()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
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
		"scrapeJobs":    countQuery(`SELECT COUNT(*) FROM scrape_jobs`),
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
	// Store + sync in one transaction: a failed sync (library/product
	// propagation) must not leave the new nav list saved with stale
	// library tags pointing at renamed/deleted topics.
	tx, err := db.Begin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer tx.Rollback()
	if err := setSettingOn(tx, "nav_tags", clean); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// An explicit admin save captures the admin's intent (including any
	// placeholder they deleted), so later restarts must not re-add them.
	if err := setSettingOn(tx, "nav_default_tags_seeded", "1"); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// A renamed topic renames its following library tags; a deleted topic
	// deletes them. Runs inside the same tx after the new list is
	// stored, so the rename/delete propagation sees the new list.
	if err := syncNavTagChangesTx(tx, old, clean); err != nil {
		log.Printf("admin nav tags: sync: %v", err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if err := tx.Commit(); err != nil {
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
	for rows.Next() {
		p, err := scanProviderRow(rows)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		items = append(items, providerRawJSON(p))
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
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
	name := strings.TrimSpace(bodyStr(b, "name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name_required")
		return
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
	if math.IsNaN(rating) || math.IsInf(rating, 0) || rating < 0 {
		writeErr(w, http.StatusBadRequest, "invalid_rating")
		return
	}
	founded, _ := bodyInt(b, "founded")
	res, err := db.Exec(`INSERT INTO providers(name, slug, website, logo_url, description, company, founded, rating, premium, verified, telegram, region, is_default)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		name, slug, nullStr(bodyStr(b, "website")), nullStr(bodyStr(b, "logo_url")), bodyStr(b, "description"),
		nullStr(bodyStr(b, "company")), intOrNil(founded, bodyHas(b, "founded")), rating, boolInt(prem), boolInt(ver),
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
		&cur.Telegram, &cur.Region, &cur.IsDefault)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	b := decodeBody(r)
	name := cur.Name
	if bodyHas(b, "name") && !bodyIsNull(b, "name") {
		name = strings.TrimSpace(bodyStr(b, "name"))
	}
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name_required")
		return
	}
	slug := cur.Slug
	if s := bodyStr(b, "slug"); s != "" {
		slug = slugify(s)
	}
	website := cur.Website
	if bodyHas(b, "website") {
		website = nullStr(bodyStr(b, "website"))
	}
	logoURL := cur.LogoURL
	if bodyHas(b, "logo_url") {
		logoURL = nullStr(bodyStr(b, "logo_url"))
	}
	desc := cur.Description
	if bodyHas(b, "description") {
		desc = bodyStr(b, "description")
	}
	company := cur.Company
	if bodyHas(b, "company") {
		company = nullStr(bodyStr(b, "company"))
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
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			writeErr(w, http.StatusBadRequest, "invalid_rating")
			return
		}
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
	res, err := db.Exec(`UPDATE providers SET name=?, slug=?, website=?, logo_url=?, description=?,
		company=?, founded=?, rating=?, premium=?, verified=?, telegram=?, region=?, is_default=? WHERE id=?`,
		name, slug, nullStrVal(website), nullStrVal(logoURL), desc, nullStrVal(company),
		nullIntVal(founded), rating, prem, ver, nullStrVal(tg), nullStrVal(region), isDef, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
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
	res, err := db.Exec(`DELETE FROM providers WHERE id = ?`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- admin products ----

var productFields = []string{"provider_id", "name", "slug", "cpu", "ram_mb", "storage_gb", "traffic_gb",
	"traffic_unlimited", "ipv4", "ipv6", "locations", "price_month", "price_year", "currency",
	"original_price", "original_currency", "original_period", "stock", "virtualization",
	"cpu_model", "arch", "disk_type", "port_speed", "test_ip", "buy_url", "source_url", "tags", "featured", "hot_score", "delisted"}

// normalizedProduct holds one product's columns as driver values.
type normalizedProduct map[string]any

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
			out[f] = normalizeStrSlice(v)
		case "traffic_unlimited", "featured", "delisted":
			out[f] = boolInt(toBool(v))
		case "provider_id", "cpu", "ram_mb", "ipv4", "ipv6":
			out[f] = toIntOrNil(v)
		case "storage_gb", "traffic_gb", "hot_score":
			// Non-price floats: Inf/NaN (via numeric strings) become
			// NULL instead of poisoning the row. Prices keep their
			// raw value so validation can reject them explicitly.
			fv := toFloatOrNil(v)
			if fl, ok := fv.(float64); ok && (math.IsNaN(fl) || math.IsInf(fl, 0)) {
				fv = nil
			}
			out[f] = fv
		case "price_month", "price_year", "original_price":
			out[f] = toFloatOrNil(v)
		case "stock":
			stockStr, _ := v.(string)
			out[f] = normalizeStock(stockStr)
		case "name", "currency", "original_currency":
			if str, ok := v.(string); ok {
				out[f] = strings.TrimSpace(str)
			} else {
				out[f] = v
			}
		case "slug":
			if s, ok := v.(string); ok && s != "" {
				out[f] = slugify(s)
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
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return nil
		}
		return int64(t)
	case string:
		if t == "" {
			return nil
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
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

// handleAdminProductsList pages the admin product list. Without
// parameters it keeps the old behaviour (first 500, newest first);
// page/page_size walk the rest. total always counts every row so the
// UI can render a pager; items stays the row array.
func handleAdminProductsList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	page, pageSize := int64(1), int64(500)
	if v, err := strconv.ParseInt(r.URL.Query().Get("page"), 10, 64); err == nil && v > 0 {
		page = v
	}
	if page > 1000000 {
		page = 1000000
	}
	if v, err := strconv.ParseInt(r.URL.Query().Get("page_size"), 10, 64); err == nil && v > 0 {
		pageSize = v
	}
	if pageSize > 1000 {
		pageSize = 1000
	}
	var total int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM products p
		JOIN providers pr ON pr.id = p.provider_id`).Scan(&total); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	rows, err := db.Query(`SELECT `+productCols+`, pr.name AS provider_name FROM products p
		JOIN providers pr ON pr.id = p.provider_id ORDER BY p.id DESC LIMIT ? OFFSET ?`,
		pageSize, (page-1)*pageSize)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRowJoined(rows, 1)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		items = append(items, p)
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func handleAdminProductCreate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	norm := normalizeProductInput(b, nil)
	providerID, _ := norm["provider_id"].(int64)
	nameStr, _ := norm["name"].(string)
	if providerID <= 0 || strings.TrimSpace(nameStr) == "" {
		writeErr(w, http.StatusBadRequest, "provider_and_name_required")
		return
	}
	if !validPriceValue(norm["price_month"]) || !validPriceValue(norm["price_year"]) ||
		!validPriceValue(norm["original_price"]) {
		writeErr(w, http.StatusBadRequest, "invalid_price")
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
		if err := rows.Err(); err != nil {
			return nil, err
		}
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
	if nameStr, _ := norm["name"].(string); strings.TrimSpace(nameStr) == "" {
		writeErr(w, http.StatusBadRequest, "name_required")
		return
	}
	if providerID, _ := norm["provider_id"].(int64); providerID <= 0 {
		writeErr(w, http.StatusBadRequest, "provider_and_name_required")
		return
	}
	if !validPriceValue(norm["price_month"]) || !validPriceValue(norm["price_year"]) ||
		!validPriceValue(norm["original_price"]) {
		writeErr(w, http.StatusBadRequest, "invalid_price")
		return
	}
	sets := make([]string, len(productFields))
	args := make([]any, len(productFields))
	for i, f := range productFields {
		sets[i] = f + " = ?"
		args[i] = norm[f]
	}
	args = append(args, id)
	res, err := db.Exec(`UPDATE products SET `+strings.Join(sets, ", ")+`, updated_at = datetime('now') WHERE id = ?`, args...)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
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
	res, err := db.Exec(`DELETE FROM products WHERE id = ?`, id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- scrape ----

func handleAdminScrape(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	u := strings.TrimSpace(bodyStr(b, "url"))
	if !strings.HasPrefix(strings.ToLower(u), "http://") && !strings.HasPrefix(strings.ToLower(u), "https://") {
		writeErr(w, http.StatusBadRequest, "invalid_url")
		return
	}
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
		return scrapeProviderWithConfig(u, pc, rules)
	}()
	if err != nil {
		msg := err.Error()
		jb, _ := json.Marshal(map[string]any{"error": msg})
		if _, err := db.Exec(`INSERT INTO scrape_jobs(url, status, products_found, result_json)
			VALUES (?, 'failed', 0, ?)`, u, string(jb)); err != nil {
			log.Printf("admin scrape: record failed job: %v", err)
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "scrape_failed", "message": msg})
		return
	}
	jb, err := json.Marshal(result)
	if err != nil {
		log.Printf("admin scrape: marshal result: %v", err)
	}
	s := string(jb)
	if len([]rune(s)) > 20000 {
		s = string([]rune(s)[:20000])
	}
	if _, err := db.Exec(`INSERT INTO scrape_jobs(url, status, products_found, result_json)
		VALUES (?, 'done', ?, ?)`, u, len(result.Products), s); err != nil {
		log.Printf("admin scrape: record job: %v", err)
	}
	writeJSON(w, http.StatusOK, result)
}

func equalStrSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ensureSeedScrapeConfigTx is ensureSeedScrapeConfig (scrape_config.go)
// on a transaction querier: the original reads/writes through the
// global db, which would deadlock on the single pooled connection
// while the apply transaction is open. Best-effort like the original:
// a missing provider_scrape_configs table (old restored DB) must not
// fail the whole apply.
func ensureSeedScrapeConfigTx(ctx context.Context, q dbQuerier, providerID int64, website string) {
	var n int
	if err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM provider_scrape_configs WHERE provider_id = ?`, providerID).Scan(&n); err != nil {
		log.Printf("scrape apply: seed config check: %v", err)
		return
	}
	if n > 0 {
		return
	}
	cfg := seedScrapeConfigByHost(hostOf(website))
	if cfg == nil {
		return
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		log.Printf("scrape apply: seed config marshal: %v", err)
		return
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO provider_scrape_configs(provider_id, config, updated_at)
		VALUES (?, ?, datetime('now')) ON CONFLICT(provider_id) DO NOTHING`, providerID, string(b)); err != nil {
		log.Printf("scrape apply: seed config insert: %v", err)
	}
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
	body.Provider.Name = strings.TrimSpace(body.Provider.Name)
	if body.Provider.Name == "" {
		writeErr(w, http.StatusBadRequest, "provider_required")
		return
	}
	slug := body.Provider.Slug
	if slug != "" {
		slug = slugify(slug)
	} else {
		slug = slugify(body.Provider.Name)
	}

	// The whole apply — provider upsert, every product upsert and the
	// full-crawl delist pass — runs in ONE immediate transaction.
	// BEGIN IMMEDIATE takes the write lock up front, so two concurrent
	// applies (or an apply racing a manual insert) serialize instead
	// of both passing the duplicate check and inserting twins; any
	// failure rolls everything back instead of leaving a half-applied
	// scrape behind. A dedicated connection is required because
	// database/sql's Begin is deferred.
	ctx := r.Context()
	conn, err := db.Conn(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), `ROLLBACK`)
		}
	}()
	fail := func() {
		writeErr(w, http.StatusInternalServerError, "db_error")
	}

	// Belt-and-braces duplicate guard matching the apply identity
	// (provider + name + both prices; COALESCE so NULL prices compare
	// equal). If legacy duplicates already exist the index cannot be
	// built — tolerate that and rely on the in-transaction recheck
	// below, which still prevents new duplicates.
	if _, err := conn.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS idx_products_provider_name_price
		ON products(provider_id, name, COALESCE(price_month, ''), COALESCE(price_year, ''))`); err != nil {
		log.Printf("scrape apply: unique index not created (existing duplicates?): %v", err)
	}

	var prowID int64
	var prowName, prowDesc string
	var prowWebsite, prowLogoPtr *string
	err = conn.QueryRowContext(ctx, `SELECT id, name, website, logo_url, description FROM providers WHERE slug = ?`, slug).
		Scan(&prowID, &prowName, &prowWebsite, &prowLogoPtr, &prowDesc)
	if errors.Is(err, sql.ErrNoRows) && body.Provider.Website != "" {
		err = conn.QueryRowContext(ctx, `SELECT id, name, website, logo_url, description FROM providers WHERE website = ?`, body.Provider.Website).
			Scan(&prowID, &prowName, &prowWebsite, &prowLogoPtr, &prowDesc)
	}
	var providerID int64
	website := body.Provider.Website
	if err == nil {
		if website == "" && prowWebsite != nil {
			website = *prowWebsite
		}
		logo := prowLogoPtr
		if body.Provider.LogoURL != nil {
			logo = body.Provider.LogoURL
		}
		desc := body.Provider.Description
		if desc == "" {
			desc = prowDesc
		}
		if _, err := conn.ExecContext(ctx, `UPDATE providers SET name=?, website=?, logo_url=?, description=? WHERE id=?`,
			body.Provider.Name, website, nullStrVal(logo), desc, prowID); err != nil {
			fail()
			return
		}
		providerID = prowID
	} else if errors.Is(err, sql.ErrNoRows) {
		res, err := conn.ExecContext(ctx, `INSERT INTO providers(name, slug, website, logo_url, description, verified, is_default)
			VALUES (?, ?, ?, ?, ?, 1, 0)`, body.Provider.Name, slug, nullStr(body.Provider.Website),
			nullStrVal(body.Provider.LogoURL), body.Provider.Description)
		if err != nil {
			fail()
			return
		}
		providerID, err = res.LastInsertId()
		if err != nil {
			fail()
			return
		}
	} else {
		fail()
		return
	}
	// Known providers get their initial scrape config on first apply
	// (soutarmc excludes /vps-hosting/; RackNerd/DMIT record their entry URL).
	ensureSeedScrapeConfigTx(ctx, conn, providerID, website)

	inserted, updated, skipped, delisted := 0, 0, 0, 0
	seenIDs := []int64{}
	seenSet := map[int64]bool{}
	markSeen := func(id int64) {
		if !seenSet[id] {
			seenSet[id] = true
			seenIDs = append(seenIDs, id)
		}
	}
	for _, p := range body.Products {
		p.Name = strings.TrimSpace(p.Name)
		// Reject (skip) nameless, priceless and invalid-priced rows:
		// a negative/Inf/NaN price must never reach the catalogue.
		if p.Name == "" || (p.PriceMonth == nil && p.PriceYear == nil) ||
			!validPricePtr(p.PriceMonth) || !validPricePtr(p.PriceYear) {
			skipped++
			continue
		}
		// Sanitize the remaining numerics the same way manual input is.
		if p.StorageGB != nil && (math.IsNaN(*p.StorageGB) || math.IsInf(*p.StorageGB, 0) || *p.StorageGB < 0) {
			p.StorageGB = nil
		}
		if p.TrafficGB != nil && (math.IsNaN(*p.TrafficGB) || math.IsInf(*p.TrafficGB, 0) || *p.TrafficGB < 0) {
			p.TrafficGB = nil
		}
		if p.CPU != nil && *p.CPU < 0 {
			p.CPU = nil
		}
		if p.RAMMB != nil && *p.RAMMB < 0 {
			p.RAMMB = nil
		}
		if p.IPv4 < 0 {
			p.IPv4 = 0
		}
		if p.IPv6 < 0 {
			p.IPv6 = 0
		}
		stock := normalizeStock(p.Stock)
		currency := strings.TrimSpace(p.Currency)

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
		// The recheck runs inside the transaction, so it also sees
		// rows inserted earlier in this same apply.
		var cur *productJSON
		rows, qerr := conn.QueryContext(ctx, `SELECT `+productCols+` FROM products p WHERE provider_id = ? AND name = ?
			AND price_month IS ? AND price_year IS ?`, providerID, p.Name,
			nullFloat64(p.PriceMonth), nullFloat64(p.PriceYear))
		if qerr != nil {
			fail()
			return
		}
		if rows.Next() {
			cur, qerr = scanProductRow(rows)
			if qerr != nil {
				rows.Close()
				fail()
				return
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			fail()
			return
		}
		rows.Close()

		if cur != nil {
			// Empty scrape values never overwrite curated/manual
			// values: a crawl that failed to parse tags/locations,
			// reported ipv4/ipv6 as 0, or omitted the currency must
			// not wipe what an admin set by hand.
			tags := p.Tags
			if len(tags) == 0 {
				tags = cur.Tags
			}
			locations := p.Locations
			if len(locations) == 0 {
				locations = cur.Locations
			}
			ipv4 := p.IPv4
			if ipv4 == 0 && cur.IPv4 != nil {
				ipv4 = *cur.IPv4
			}
			ipv6 := p.IPv6
			if ipv6 == 0 && cur.IPv6 != nil {
				ipv6 = *cur.IPv6
			}
			if currency == "" && cur.Currency != nil {
				currency = *cur.Currency
			}
			// Refresh the row from the scrape; an unchanged row counts
			// as skipped, a changed one as updated. Either way the plan
			// is present on the live site, so a delisted mark is cleared.
			// The comparison uses the merged effective values, so a
			// scrape that merely omits fields counts as unchanged.
			changed := cur.stockVal() != stock || cur.Delisted != p.Delisted ||
				!floatPtrEq(cur.StorageGB, p.StorageGB) || !floatPtrEq(cur.TrafficGB, p.TrafficGB) ||
				cur.TrafficUnlimited != (p.TrafficUnlimited != 0) ||
				!intPtrEq(cur.IPv4, &ipv4) || !intPtrEq(cur.IPv6, &ipv6) ||
				!equalStrSlices(cur.Locations, locations) || !equalStrSlices(cur.Tags, tags) ||
				!floatPtrEq(cur.PriceMonth, p.PriceMonth) || !floatPtrEq(cur.PriceYear, p.PriceYear) ||
				!strPtrEq(cur.Currency, nullStr(currency)) ||
				!intPtrEq(cur.CPU, p.CPU) || !intPtrEq(cur.RAMMB, p.RAMMB) ||
				!strPtrEq(cur.Virtualization, p.Virtualization) || !strPtrEq(cur.CPUModel, p.CPUModel) ||
				!strPtrEq(cur.Arch, p.Arch) || !strPtrEq(cur.DiskType, p.DiskType) ||
				!strPtrEq(cur.PortSpeed, p.PortSpeed) || !strPtrEq(cur.BuyURL, p.BuyURL) ||
				!strPtrEq(cur.SourceURL, &p.SourceURL) ||
				!strPtrEq(cur.Source, nullStr(p.Source)) || !strPtrEq(cur.SnapshotDate, nullStr(p.SnapshotDate))
			if _, err := conn.ExecContext(ctx, `UPDATE products SET cpu=?, ram_mb=?, storage_gb=?, traffic_gb=?,
				traffic_unlimited=?, ipv4=?, ipv6=?, locations=?, price_month=?, price_year=?,
				currency=?, stock=?, virtualization=?, cpu_model=?, arch=?, disk_type=?, port_speed=?,
				buy_url=?, source_url=?, tags=?, delisted=?, source=?, snapshot_date=?,
				updated_at = datetime('now') WHERE id=?`,
				nullInt64(p.CPU), nullInt64(p.RAMMB), nullFloat64(p.StorageGB),
				nullFloat64(p.TrafficGB), boolInt(p.TrafficUnlimited != 0), ipv4, ipv6, toJSONStr(locations),
				nullFloat64(p.PriceMonth), nullFloat64(p.PriceYear),
				nullStr(currency), stock, nullStrPtr(p.Virtualization), nullStrPtr(p.CPUModel),
				nullStrPtr(p.Arch), nullStrPtr(p.DiskType), nullStrPtr(p.PortSpeed),
				nullStrPtr(p.BuyURL), p.SourceURL, toJSONStr(tags), boolInt(p.Delisted),
				nullStr(p.Source), nullStr(p.SnapshotDate), cur.ID); err != nil {
				fail()
				return
			}
			if changed {
				updated++
			} else {
				skipped++
			}
			markSeen(cur.ID)
			continue
		}
		if currency == "" {
			currency = "USD"
		}
		prodSlug := slugify(p.Name) + "-" + strconv.FormatInt(time.Now().UnixNano(), 10) + "-" + strconv.Itoa(inserted)
		res, err := conn.ExecContext(ctx, `INSERT INTO products(provider_id, name, slug, cpu, ram_mb, storage_gb,
			traffic_gb, traffic_unlimited, ipv4, ipv6, locations, price_month, price_year, currency,
			stock, delisted, virtualization, cpu_model, arch, disk_type, port_speed, buy_url, source_url, tags,
			source, snapshot_date)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			providerID, p.Name, prodSlug, nullInt64(p.CPU), nullInt64(p.RAMMB), nullFloat64(p.StorageGB),
			nullFloat64(p.TrafficGB), boolInt(p.TrafficUnlimited != 0), p.IPv4, p.IPv6, toJSONStr(p.Locations),
			nullFloat64(p.PriceMonth), nullFloat64(p.PriceYear), currency, stock, boolInt(p.Delisted),
			nullStrPtr(p.Virtualization), nullStrPtr(p.CPUModel), nullStrPtr(p.Arch), nullStrPtr(p.DiskType), nullStrPtr(p.PortSpeed),
			nullStrPtr(p.BuyURL), p.SourceURL, toJSONStr(p.Tags), nullStr(p.Source), nullStr(p.SnapshotDate))
		if err != nil {
			// No partial apply: one bad row rolls the whole scrape back
			// so the admin can fix and re-apply cleanly.
			log.Printf("scrape apply: insert %q: %v", p.Name, err)
			fail()
			return
		}
		id, err := res.LastInsertId()
		if err != nil {
			fail()
			return
		}
		markSeen(id)
		inserted++
	}
	// Full crawl only: plans of this provider that did not appear in this
	// scrape are no longer sold — keep them, marked delisted, never
	// delete. A non-full (single category page) apply never delists,
	// and an apply with zero valid products delists nothing either (a
	// broken scrape must not empty the catalogue).
	if body.Full && len(seenIDs) > 0 {
		placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(seenIDs)), ", ")
		args := []any{providerID}
		for _, id := range seenIDs {
			args = append(args, id)
		}
		res, err := conn.ExecContext(ctx, `UPDATE products SET delisted = 1, updated_at = datetime('now')
			WHERE provider_id = ? AND delisted = 0 AND id NOT IN (`+placeholders+`)`, args...)
		if err != nil {
			fail()
			return
		}
		n, err := res.RowsAffected()
		if err != nil {
			fail()
			return
		}
		delisted = int(n)
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		fail()
		return
	}
	committed = true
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
	var website sql.NullString
	if err := db.QueryRow(`SELECT website FROM providers WHERE id=?`, id).Scan(&website); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "not_found")
		} else {
			writeErr(w, http.StatusInternalServerError, "db_error")
		}
		return
	}
	switch r.Method {
	case http.MethodGet:
		cfg, saved := getScrapeConfig(id)
		writeJSON(w, http.StatusOK, map[string]any{
			"provider_id": id,
			"website":     website.String,
			"config":      cfg,
			"saved":       saved,
			"seed":        seedScrapeConfigByHost(hostOf(website.String)),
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
	var website sql.NullString
	if err := db.QueryRow(`SELECT website FROM providers WHERE id=?`, id).Scan(&website); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "not_found")
		} else {
			writeErr(w, http.StatusInternalServerError, "db_error")
		}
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
		cfg = resolveScrapeConfig(id, website.String)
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
		entry = website.String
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

func handleAdminScrapeJobs(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rows, err := db.Query(`SELECT id, url, status, products_found, result_json, created_at FROM scrape_jobs ORDER BY id DESC LIMIT 50`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var url, status string
		var found int64
		var resultJSON *string
		var createdAt string
		if err := rows.Scan(&id, &url, &status, &found, &resultJSON, &createdAt); err != nil {
			writeErr(w, http.StatusInternalServerError, "db_error")
			return
		}
		items = append(items, map[string]any{
			"id": id, "url": url, "status": status, "products_found": found,
			"result_json": resultJSON, "created_at": createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ---- stock monitor ----

// stockCycleMu serializes cycles: a manual check racing the loop
// must not double-probe or double-notify.
var stockCycleMu sync.Mutex

// probeConcurrency bounds parallel probes within one cycle. Every
// cycle probes ALL products (one cycle per minute by default), and
// probing can trigger a headless-browser render, so serial probing
// could overrun the minute; 4 in flight keeps CPU bounded.
const probeConcurrency = 4

// probeCacheTTL dedupes identical source/buy URL pairs: many
// products share one category/buy page, so within a cycle each pair
// is probed once. Kept under the 60s cycle interval so the next
// minute's cycle always re-probes for real.
const probeCacheTTL = 50 * time.Second

type probeCacheEntry struct {
	result string
	locs   []string
	at     time.Time
}

var (
	probeCacheMu sync.Mutex
	probeCache   = map[string]probeCacheEntry{}
	// probeStockFn / probeStockExFn are indirected for tests.
	probeStockFn   = probeStock
	probeStockExFn = probeStockEx
)

// probeStockCached returns the probe result for a src|buy pair,
// reusing this cycle's and recent cycles' results: identical URLs
// are probed at most once per probeCacheTTL.
func probeStockCached(src, buy string) string {
	result, _ := probeCached(src, buy, func() (string, []string) {
		return probeStockFn(src, buy), nil
	})
	return result
}

// probeStockExCached is the WHMCS-aware twin sharing the same cache:
// the fast lane and the generic cycle must never probe the same
// src|buy pair twice within a minute.
func probeStockExCached(name, src, buy string) (string, []string) {
	return probeCached(src, buy, func() (string, []string) {
		return probeStockExFn(name, src, buy)
	})
}

func probeCached(src, buy string, probe func() (string, []string)) (string, []string) {
	key := src + "|" + buy
	now := time.Now()
	probeCacheMu.Lock()
	if e, ok := probeCache[key]; ok && now.Sub(e.at) < probeCacheTTL {
		probeCacheMu.Unlock()
		return e.result, e.locs
	}
	probeCacheMu.Unlock()

	result, locs := probe()

	probeCacheMu.Lock()
	// Prune expired entries so the map stays bounded by live URLs.
	for k, e := range probeCache {
		if now.Sub(e.at) >= probeCacheTTL {
			delete(probeCache, k)
		}
	}
	probeCache[key] = probeCacheEntry{result: result, locs: locs, at: now}
	probeCacheMu.Unlock()
	return result, locs
}

// stockCycle runs one probe pass over ALL products and notifies
// subscribers when a product flips to "in" from anything else ("out",
// "unknown" or unset — a subscriber who signed up before the first
// probe still wants the restock alert; notification dedup/cooldown in
// notify.go prevents repeats). Delisted plans are skipped: a plan that
// no longer sells must never be flipped back to "in" by a page-level
// probe. Pending/failed notifications are retried first, so a
// transient SMTP/Telegram failure or a late-linked chat still delivers
// even when nothing changed this cycle.
func stockCycle() (checked, changed, notified int) {
	stockCycleMu.Lock()
	defer stockCycleMu.Unlock()

	notified += retryPendingNotifications()

	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p
		WHERE (source_url IS NOT NULL OR buy_url IS NOT NULL) AND COALESCE(p.delisted, 0) = 0 ORDER BY id`)
	if err != nil {
		log.Printf("stock cycle: query: %v", err)
		return 0, 0, notified
	}
	all := []*productJSON{}
	for rows.Next() {
		p, err := scanProductRow(rows)
		if err != nil {
			log.Printf("stock cycle: scan: %v", err)
			continue
		}
		all = append(all, p)
	}
	if err := rows.Err(); err != nil {
		log.Printf("stock cycle: rows: %v", err)
	}
	rows.Close()
	if len(all) == 0 {
		return 0, 0, notified
	}

	// Probe phase: every product, deduplicated by src|buy (products
	// sharing a page probe once), unique pairs probed concurrently
	// (bounded) so a full pass fits inside the minute. No DB access
	// here; results are applied serially below.
	type probeTarget struct{ src, buy string }
	targets := map[string]probeTarget{}
	keys := make([]string, len(all))
	for i, p := range all {
		src, buy := "", ""
		if p.SourceURL != nil {
			src = *p.SourceURL
		}
		if p.BuyURL != nil {
			buy = *p.BuyURL
		}
		// WHMCS products belong to the fast lane (same 60s cadence,
		// authoritative cart probe + locations). Probing them here
		// too meant every WHMCS product was fetched twice a minute.
		if whmcsPID(buy) != "" {
			continue
		}
		key := src + "|" + buy
		keys[i] = key
		targets[key] = probeTarget{src, buy}
	}
	results := make(map[string]string, len(targets))
	var resMu sync.Mutex
	sem := make(chan struct{}, probeConcurrency)
	var wg sync.WaitGroup
	for key, tg := range targets {
		wg.Add(1)
		go func(key string, tg probeTarget) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r := probeStockCached(tg.src, tg.buy)
			resMu.Lock()
			results[key] = r
			resMu.Unlock()
		}(key, tg)
	}
	wg.Wait()

	// Apply phase: serial DB writes + notifications, original order.
	for i, p := range all {
		if keys[i] == "" {
			continue // WHMCS: fast lane owns it
		}
		checked++
		next := results[keys[i]]
		if next != "in" && next != "out" {
			continue // cannot determine; leave stock untouched
		}
		prev := p.stockVal()
		if next == prev {
			continue
		}
		// Conditional update: if a scrape apply changed the stock
		// while we were probing, its value wins and we neither count
		// nor notify for a transition that no longer happened.
		res, err := db.Exec(`UPDATE products SET stock = ?, updated_at = datetime('now')
			WHERE id = ? AND COALESCE(stock, '') = ?`, next, p.ID, prev)
		if err != nil {
			log.Printf("stock cycle: update product %d: %v", p.ID, err)
			continue
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			continue
		}
		changed++
		if next != "in" || prev == "in" {
			continue
		}
		var prowName string
		if err := db.QueryRow(`SELECT name FROM providers WHERE id = ?`, p.ProviderID).Scan(&prowName); err != nil {
			log.Printf("stock cycle: provider name for product %d: %v", p.ID, err)
		}
		p2 := *p
		p2.Stock = &next
		p2.ProviderName = &prowName
		// Collect subscribers first, then notify: notifying writes to
		// the DB, which must not happen while the rows are open
		// (single SQLite connection).
		users := []*userRow{}
		subRows, err := db.Query(`SELECT u.id, u.email, u.password_hash, u.name, u.telegram_username, u.tg_chat_id, u.google_id, u.is_admin, u.email_verified, u.created_at FROM subscriptions s JOIN users u ON u.id = s.user_id WHERE s.product_id = ?`, p.ID)
		if err != nil {
			log.Printf("stock cycle: subscribers for product %d: %v", p.ID, err)
			continue
		}
		for subRows.Next() {
			u := &userRow{}
			if err := subRows.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.TelegramUsername,
				&u.TgChatID, &u.GoogleID, &u.IsAdmin, &u.EmailVerified, &u.CreatedAt); err != nil {
				log.Printf("stock cycle: scan subscriber: %v", err)
				continue
			}
			users = append(users, u)
		}
		if err := subRows.Err(); err != nil {
			log.Printf("stock cycle: subscriber rows: %v", err)
		}
		subRows.Close()
		for _, u := range users {
			outs := notifySubscriber(u, &p2)
			for _, o := range outs {
				if o.Status == "sent" {
					notified++
					break
				}
			}
		}
	}
	return checked, changed, notified
}

// stockLoop runs the background recheck loop forever: one full pass
// per interval (60s by default), first pass immediately. The sleep
// is the interval minus the cycle's own duration, so passes start
// one interval apart instead of drifting by the probe time.
func stockLoop() {
	for {
		start := time.Now()
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					log.Printf("stock loop: panic: %v", rec)
				}
			}()
			stockCycle()
		}()
		if wait := time.Duration(stockCheckIntervalSeconds())*time.Second - time.Since(start); wait > 0 {
			time.Sleep(wait)
		}
	}
}

// handleAdminStockCheck runs one immediate full cycle — the same
// all-products logic as the background loop (and retries pending
// notifications).
func handleAdminStockCheck(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	checked, changed, notified := stockCycle()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "checked": checked, "changed": changed, "notified": notified})
}
