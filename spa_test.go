package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Clean-path routes fall back to index.html (direct visit / refresh
// must not 404); unknown API paths and missing assets still 404.
func TestServeSPACleanPathFallback(t *testing.T) {
	openTestDB(t)
	for _, path := range []string{"/", "/cooperation", "/about", "/product/1", "/admin"} {
		rec := httptest.NewRecorder()
		serveSPA(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
			t.Fatalf("GET %s = %d, want 200 index.html", path, rec.Code)
		}
	}
	for _, path := range []string{"/api/nope", "/missing.js", "/nope.png"} {
		rec := httptest.NewRecorder()
		serveSPA(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", path, rec.Code)
		}
	}
}
