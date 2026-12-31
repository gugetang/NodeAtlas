package main

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func restoreRequest(t *testing.T, token string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("backup", "backup.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/admin/restore", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handleAdminRestore(rec, req)
	return rec
}

// Audit #7: VACUUM INTO backup, validated restore without restart,
// oversized/garbage uploads rejected, live DB untouched on failure.
func TestBackupRestoreRoundTrip(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	if _, err := db.Exec(`INSERT INTO providers(name, slug) VALUES('Marker', 'marker')`); err != nil {
		t.Fatal(err)
	}
	rec := callTagsHandler(t, handleAdminBackup, http.MethodGet, "/api/admin/backup", token, "")
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("backup: %d len=%d", rec.Code, rec.Body.Len())
	}
	backup := append([]byte(nil), rec.Body.Bytes()...)

	// Mutate, then restore: marker must come back, service stays up.
	if _, err := db.Exec(`DELETE FROM providers WHERE slug='marker'`); err != nil {
		t.Fatal(err)
	}
	rec = restoreRequest(t, token, backup)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body.String())
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM providers WHERE slug='marker'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("marker after restore = %d err=%v", n, err)
	}
	// DB is usable immediately (no restart).
	if _, err := db.Exec(`INSERT INTO providers(name, slug) VALUES('After', 'after')`); err != nil {
		t.Fatalf("db unusable after restore: %v", err)
	}

	// Garbage upload rejected, live DB untouched.
	rec = restoreRequest(t, token, []byte("not a database at all, padding padding padding"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("garbage restore: %d %s, want 400", rec.Code, rec.Body.String())
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM providers WHERE slug='after'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("live db changed by garbage restore: n=%d err=%v", n, err)
	}

	// Oversized upload rejected with 413, never truncated.
	oldMax := maxRestoreBytes
	maxRestoreBytes = 1024
	defer func() { maxRestoreBytes = oldMax }()
	rec = restoreRequest(t, token, backup)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized restore: %d %s, want 413", rec.Code, rec.Body.String())
	}
}

func TestValidateBackupDBRejectsNoAdmin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "noadmin.db")
	vdb, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE providers(id INTEGER PRIMARY KEY, name TEXT, slug TEXT, website TEXT, logo_url TEXT)`,
		`CREATE TABLE products(id INTEGER PRIMARY KEY, provider_id INTEGER, name TEXT, slug TEXT, stock TEXT, buy_url TEXT)`,
		`CREATE TABLE settings(key TEXT PRIMARY KEY, value TEXT)`,
		`CREATE TABLE users(id INTEGER PRIMARY KEY, email TEXT, password_hash TEXT, is_admin INTEGER)`,
		`CREATE TABLE sessions(id INTEGER PRIMARY KEY, user_id INTEGER, token TEXT, expires_at TEXT)`,
		`INSERT INTO users(email, password_hash, is_admin) VALUES('u@test.local','x',0)`,
	}
	for _, stmt := range stmts {
		if _, err := vdb.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := vdb.Close(); err != nil {
		t.Fatal(err)
	}
	if err := validateBackupDB(path); err == nil {
		t.Fatal("backup without admin accepted")
	}
}
