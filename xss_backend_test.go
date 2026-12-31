package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Audit #5 backend mitigation: URL whitelist + text cleaning at
// ingest (frontend is frozen; compare-page escaping is not done).
func TestSafeHTTPAndImageURLs(t *testing.T) {
	for _, bad := range []string{
		"javascript:alert(1)", "JaVaScRiPt:alert(1)", "data:text/html,<script>1</script>",
		"//evil.example/x", "https://user:pass@example.com/", "ftp://example.com/",
		"https://exa mple.com/", "https://example.com/\"onclick=\"x", "", "/relative/path",
		"vbscript:msgbox", "https://",
	} {
		if _, ok := safeHTTPURL(bad); ok {
			t.Errorf("safeHTTPURL(%q) accepted", bad)
		}
	}
	for _, good := range []string{"https://example.com/path?a=1", "http://example.com:8080/x"} {
		if _, ok := safeHTTPURL(good); !ok {
			t.Errorf("safeHTTPURL(%q) rejected", good)
		}
	}
	if _, ok := safeImageURL("/logos/abc.png"); !ok {
		t.Error("safeImageURL rejected local logo path")
	}
	if _, ok := safeImageURL("/banner/banner1.jpg"); !ok {
		t.Error("safeImageURL rejected local banner path")
	}
	for _, bad := range []string{"//evil.example/x.png", "data:image/svg+xml,<svg onload=alert(1)>", "javascript:alert(1)"} {
		if _, ok := safeImageURL(bad); ok {
			t.Errorf("safeImageURL(%q) accepted", bad)
		}
	}
}

func TestSanitizeBannerAndPromoSettings(t *testing.T) {
	banners := sanitizeBannerItems([]any{
		map[string]any{"image": "/banner/banner1.jpg", "title": "<b>hi</b>", "link": "javascript:alert(1)"},
		map[string]any{"image": "javascript:alert(1)", "title": "x", "link": "https://example.com"},
		map[string]any{"image": "https://cdn.example/b.jpg", "title": "ok", "link": "https://example.com"},
	})
	if len(banners) != 2 {
		t.Fatalf("banners = %+v, want 2 kept", banners)
	}
	if banners[0]["link"] != "" || banners[0]["title"] != "bhi/b" {
		t.Fatalf("banner[0] not sanitized: %+v", banners[0])
	}
	promos := sanitizePromoLinks([]any{
		map[string]any{"name": "good", "url": "https://example.com", "enabled": true},
		map[string]any{"name": "bad", "url": "javascript:alert(1)"},
	})
	if len(promos) != 1 || promos[0]["name"] != "good" {
		t.Fatalf("promos = %+v, want only good", promos)
	}
}

func TestCleanTextFieldAndProductNormalize(t *testing.T) {
	if got := cleanTextField(`<svg onload=alert(1)>`); strings.ContainsAny(got, "<>") {
		t.Fatalf("cleanTextField kept brackets: %q", got)
	}
	raw, _ := json.Marshal(map[string]any{
		"name":           "<script>alert(1)</script>Plan",
		"virtualization": "<svg onload=alert(1)>KVM",
		"cpu_model":      "EPYC <b>7763</b>",
		"tags":           []string{"<img src=x onerror=alert(1)>", "good"},
		"locations":      []string{"<svg>Los Angeles"},
		"buy_url":        "javascript:alert(1)",
	})
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	norm := normalizeProductInput(body, nil)
	for _, f := range []string{"name", "virtualization", "cpu_model", "tags", "locations"} {
		v, _ := norm[f].(string)
		if strings.ContainsAny(v, "<>") {
			t.Errorf("norm[%s] kept angle brackets: %q", f, v)
		}
	}
	if validProductLinks(norm) {
		t.Error("javascript: buy_url passed validProductLinks")
	}
}

func TestProviderCreateRejectsUnsafeWebsite(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	rec := callTagsHandler(t, handleAdminProviderCreate, "POST", "/", token,
		`{"name":"Evil","website":"javascript:alert(1)"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("javascript website: %d %s, want 400", rec.Code, rec.Body.String())
	}
	rec = callTagsHandler(t, handleAdminProviderCreate, "POST", "/", token,
		`{"name":"Good","website":"https://example.com","logo_url":"data:image/svg+xml,<svg onload=alert(1)>"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("svg data logo: %d %s, want 400", rec.Code, rec.Body.String())
	}
	rec = callTagsHandler(t, handleAdminProviderCreate, "POST", "/", token,
		`{"name":"Good","website":"https://example.com","logo_url":"/logos/good.png"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("good provider: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSecurityHeadersMiddleware(t *testing.T) {
	h := securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "object-src 'none'", "https://challenges.cloudflare.com", "'unsafe-inline'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP missing %q: %s", want, csp)
		}
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("nosniff header missing: %v", rec.Header())
	}
}
