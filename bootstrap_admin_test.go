package main

import (
	"bytes"
	"log"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// captureBootstrapLog redirects the standard logger for one test.
func captureBootstrapLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })
	return &buf
}

func adminRow(t *testing.T) (email, hash string, isAdmin int64, count int64) {
	t.Helper()
	_ = db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&count)
	if count == 0 {
		return "", "", 0, 0
	}
	if err := db.QueryRow(`SELECT email, COALESCE(password_hash,''), is_admin FROM users ORDER BY id LIMIT 1`).
		Scan(&email, &hash, &isAdmin); err != nil {
		t.Fatalf("read user: %v", err)
	}
	return email, hash, isAdmin, count
}

// No ADMIN_PASSWORD: a strong random password is generated and printed
// once; "admin" must not work, and the printed password must.
func TestBootstrapAdminGeneratesRandomPassword(t *testing.T) {
	openTestDB(t)
	logs := captureBootstrapLog(t)
	t.Setenv("ADMIN_EMAIL", "  Admin@Example.COM ")
	t.Setenv("ADMIN_PASSWORD", "")

	bootstrapAdmin()

	email, hash, isAdmin, count := adminRow(t)
	if count != 1 || isAdmin != 1 {
		t.Fatalf("users=%d isAdmin=%d, want 1/1", count, isAdmin)
	}
	if email != "admin@example.com" {
		t.Fatalf("email = %q, want trimmed/lowercased admin@example.com", email)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("admin")); err == nil {
		t.Fatal("default password \"admin\" must not work")
	}
	// Extract the generated password from the one-time log line.
	out := logs.String()
	const marker = "(generated password: "
	i := strings.Index(out, marker)
	if i < 0 {
		t.Fatalf("log does not print generated password: %q", out)
	}
	rest := out[i+len(marker):]
	pass := rest[:strings.Index(rest, ")")]
	if len(pass) < 24 {
		t.Fatalf("generated password too short: %q", pass)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(pass)); err != nil {
		t.Fatalf("printed password does not match hash: %v", err)
	}

	// Deleting the only admin must not resurrect it on restart.
	if _, err := db.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	bootstrapAdmin()
	if _, _, _, count := adminRow(t); count != 0 {
		t.Fatalf("admin resurrected after deletion: users=%d", count)
	}
}

// Demoting the only admin must not create a fresh bootstrap admin.
func TestBootstrapAdminDoesNotResurrectAfterDemotion(t *testing.T) {
	openTestDB(t)
	captureBootstrapLog(t)
	t.Setenv("ADMIN_EMAIL", "root@example.com")
	t.Setenv("ADMIN_PASSWORD", "correct horse battery")

	bootstrapAdmin()
	if _, err := db.Exec(`UPDATE users SET is_admin = 0`); err != nil {
		t.Fatal(err)
	}
	bootstrapAdmin()
	_, _, isAdmin, count := adminRow(t)
	if count != 1 || isAdmin != 0 {
		t.Fatalf("after demotion+restart users=%d isAdmin=%d, want 1/0", count, isAdmin)
	}
}

// Pre-marker install with existing users: no admin is created, the
// marker is recorded, and emptying users afterwards stays empty.
func TestBootstrapAdminSkipsExistingInstall(t *testing.T) {
	openTestDB(t)
	captureBootstrapLog(t)
	t.Setenv("ADMIN_EMAIL", "root@example.com")
	t.Setenv("ADMIN_PASSWORD", "whatever123")
	if _, err := db.Exec(`INSERT INTO users(email, name, is_admin, email_verified)
		VALUES ('user@example.com', 'user', 0, 1)`); err != nil {
		t.Fatal(err)
	}
	bootstrapAdmin()
	_, _, isAdmin, count := adminRow(t)
	if count != 1 || isAdmin != 0 {
		t.Fatalf("existing install: users=%d isAdmin=%d, want 1/0", count, isAdmin)
	}
	if _, err := db.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	bootstrapAdmin()
	if _, _, _, count := adminRow(t); count != 0 {
		t.Fatalf("admin created after all users deleted: users=%d", count)
	}
}

// ADMIN_PASSWORD over bcrypt's 72-byte limit: explicit log error, no
// account, no marker — fixing the env and restarting must retry.
func TestBootstrapAdminRejectsPasswordOver72Bytes(t *testing.T) {
	openTestDB(t)
	logs := captureBootstrapLog(t)
	t.Setenv("ADMIN_EMAIL", "root@example.com")
	t.Setenv("ADMIN_PASSWORD", strings.Repeat("x", 73))

	bootstrapAdmin()
	if _, _, _, count := adminRow(t); count != 0 {
		t.Fatalf("users=%d, want 0 for over-long password", count)
	}
	if !strings.Contains(logs.String(), "72") {
		t.Fatalf("log should explain the 72-byte limit: %q", logs.String())
	}
	if _, done := getSettingRaw(adminBootstrapMarker); done {
		t.Fatal("marker must not be recorded when bootstrap failed")
	}

	t.Setenv("ADMIN_PASSWORD", "short-enough-password")
	bootstrapAdmin()
	email, hash, isAdmin, count := adminRow(t)
	if count != 1 || isAdmin != 1 || email != "root@example.com" {
		t.Fatalf("retry: users=%d isAdmin=%d email=%q", count, isAdmin, email)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("short-enough-password")); err != nil {
		t.Fatalf("env password does not match hash: %v", err)
	}
	if strings.Contains(logs.String(), "short-enough-password") {
		t.Fatal("env-provided password must never be printed")
	}
}
