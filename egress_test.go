package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidateAndMaskExitURL(t *testing.T) {
	cases := map[string]string{
		"socks5://2.26.205.250:1080":      "socks5://2.26.205.250:1080",
		"socks5://user:pass@host.example": "socks5://user:pass@host.example:1080",
		"http://127.0.0.1:8080":           "http://127.0.0.1:8080",
		"host.example:3128":               "http://host.example:3128",
		"https://user:pass@proxy.example": "https://user:pass@proxy.example:443",
	}
	for in, want := range cases {
		got, err := validateExitURL(in)
		if err != nil || got != want {
			t.Fatalf("validateExitURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "ftp://host:21", "http://", "://nope"} {
		if _, err := validateExitURL(bad); err == nil {
			t.Fatalf("validateExitURL(%q) should fail", bad)
		}
	}
	if got := maskExitURL("socks5://user:secret@host:1080"); got != "socks5://user:****@host:1080" {
		t.Fatalf("mask = %q", got)
	}
	if got := mergeMaskedExitURL("socks5://user:****@host:1080", "socks5://user:secret@host:1080"); got != "socks5://user:secret@host:1080" {
		t.Fatalf("merge masked = %q", got)
	}
}

func TestIsBlockedResponse(t *testing.T) {
	cf := http.Header{"Server": []string{"cloudflare"}, "Cf-Ray": []string{"abc"}}
	if !isBlockedResponse(403, cf, "Attention Required! Cloudflare", nil) {
		t.Fatal("CF 403 should be blocked")
	}
	if !isBlockedResponse(200, nil, "<title>Just a moment...</title>", nil) {
		t.Fatal("CF challenge body should be blocked")
	}
	if !isBlockedResponse(0, nil, "", fmt.Errorf("dial timeout")) {
		t.Fatal("network error should rotate")
	}
	if isBlockedResponse(404, nil, "not found", nil) {
		t.Fatal("plain 404 must not rotate")
	}
	if isBlockedResponse(200, nil, "hello", nil) {
		t.Fatal("200 must not rotate")
	}
}

// A blocked exit (403 Cloudflare) rotates to the next exit; the second
// HTTP proxy serves the page. Direct is last under proxy_first, so the
// test never touches the real network.
func TestFetchHTMLRotatesExitsOnBlock(t *testing.T) {
	openTestDB(t)
	blocked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "cloudflare")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, "Attention Required! Cloudflare Ray ID")
	}))
	defer blocked.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<html>DMIT cart ok</html>")
	}))
	defer good.Close()
	for i, u := range []string{blocked.URL, good.URL} {
		if _, err := db.Exec(`INSERT INTO exit_proxies(name, url, enabled, sort_order) VALUES (?, ?, 1, ?)`,
			fmt.Sprintf("exit-%d", i+1), u, i+1); err != nil {
			t.Fatal(err)
		}
	}
	setSetting("exit_enabled", "1")
	setSetting("exit_strategy", "proxy_first")
	egressCounter.Store(0) // start at first exit (blocked), rotate to second
	body, _, err := fetchHTML("http://store.example/cart.php?a=add&pid=186", 10*time.Second)
	if err != nil {
		t.Fatalf("fetchHTML: %v", err)
	}
	if !strings.Contains(body, "DMIT cart ok") {
		t.Fatalf("body = %q", body)
	}
}

func TestAdminExitsCRUD(t *testing.T) {
	openTestDB(t)
	token := makeAdminToken(t)
	if rec := callAdmin(t, handleAdminExitsList, http.MethodGet, "/api/admin/exits", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list: %d", rec.Code)
	}
	rec := callAdmin(t, handleAdminExitCreate, http.MethodPost, "/api/admin/exits", token,
		`{"name":"香港","url":"socks5://user:secret@2.26.205.250:1080","enabled":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("password leaked in create response: %s", rec.Body.String())
	}
	rec = callAdmin(t, handleAdminExitsList, http.MethodGet, "/api/admin/exits", token, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "****") || strings.Contains(rec.Body.String(), "secret") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	// Save with the masked password: stored password must survive.
	rec = callAdmin(t, handleAdminExitByID, http.MethodPut, "/api/admin/exits/1", token,
		`{"name":"香港2","url":"socks5://user:****@2.26.205.250:1080","enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	e, err := getExitProxy(1)
	if err != nil || e.URL != "socks5://user:secret@2.26.205.250:1080" || e.Enabled || e.Name != "香港2" {
		t.Fatalf("stored exit = %+v, %v", e, err)
	}
	rec = callAdmin(t, handleAdminExitByID, http.MethodPut, "/api/admin/exits/settings", token,
		`{"enabled":true,"strategy":"proxy_first"}`)
	if rec.Code != http.StatusOK || exitStrategy() != "proxy_first" || !exitEnabled() {
		t.Fatalf("settings: %d %s", rec.Code, rec.Body.String())
	}
	rec = callAdmin(t, handleAdminExitByID, http.MethodDelete, "/api/admin/exits/1", token, "")
	if rec.Code != http.StatusOK || len(listExitProxies(false)) != 0 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
}

// Redirects to private addresses are rejected and never rotated.
func TestFetchRawRejectsPrivateRedirect(t *testing.T) {
	old := allowPrivateFetchForTest
	allowPrivateFetchForTest = false
	defer func() { allowPrivateFetchForTest = old }()
	if _, _, _, _, err := fetchRawMode(safeHTTPClient(), "http://169.254.169.254/latest/meta-data/", 5*time.Second, false); err == nil || !isSSRFError(err) {
		t.Fatalf("metadata IP must be SSRF-rejected, got %v", err)
	}
	if _, _, _, _, err := fetchRawMode(safeHTTPClient(), "http://127.0.0.1:9999/", 5*time.Second, true); err == nil || !isSSRFError(err) {
		t.Fatalf("loopback literal must be rejected even proxied, got %v", err)
	}
}

// A blocked exit is skipped for the cooldown window; direct remains.
func TestExitCooldownSkipsBlocked(t *testing.T) {
	openTestDB(t)
	for i, u := range []string{"http://127.0.0.1:18081", "http://127.0.0.1:18082"} {
		if _, err := db.Exec(`INSERT INTO exit_proxies(name, url, enabled, sort_order) VALUES (?, ?, 1, ?)`,
			fmt.Sprintf("exit-%d", i+1), u, i+1); err != nil {
			t.Fatal(err)
		}
	}
	setSetting("exit_enabled", "1")
	setSetting("exit_strategy", "proxy_first")
	resetExitCooldowns()
	defer resetExitCooldowns()

	markExitBlocked(1, "exit-1")
	for _, at := range egressAttempts(false) {
		if at.proxyID == 1 {
			t.Fatalf("cooled exit still attempted: %+v", at)
		}
	}
	markExitBlocked(2, "exit-2")
	ats := egressAttempts(false)
	if len(ats) != 1 || ats[0].proxyID != 0 {
		t.Fatalf("all cooled: attempts=%+v, want direct only", ats)
	}
	clearExitCooldown(1)
	found := false
	for _, at := range egressAttempts(false) {
		if at.proxyID == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("cleared exit not attempted again")
	}
	// Direct (0) is never cooled down.
	markExitBlocked(0, "direct")
	if exitInCooldown(0) {
		t.Fatal("direct in cooldown")
	}
}
