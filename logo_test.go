package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// A hotlink-protected logo (403 HTML) must be rejected, a real image
// accepted with its extension.
func TestDownloadLogo(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 200)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/logo.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		case "/hotlink.png":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("<html>403</html>"))
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>not an image, padding padding padding padding padding padding padding padding padding padding</html>"))
		}
	}))
	defer srv.Close()

	data, ext, err := downloadLogo(srv.URL+"/logo.png", srv.URL+"/")
	if err != nil || ext != ".png" || len(data) != len(png) {
		t.Errorf("logo.png = %d bytes %q err %v", len(data), ext, err)
	}
	if _, _, err := downloadLogo(srv.URL+"/hotlink.png", "https://na.example/"); err == nil {
		t.Error("403 hotlink response must be rejected")
	}
	if _, _, err := downloadLogo(srv.URL+"/page", ""); err == nil {
		t.Error("HTML page must be rejected as logo")
	}
}

// WHMCS storefront subdomains get main-site favicon candidates, and
// the current remote logo is tried first.
func TestLogoCandidates(t *testing.T) {
	got := logoCandidates("https://my.example.com/index.php?rp=/store/x",
		"https://my.example.com/templates/x/favicon.png")
	joined := strings.Join(got, " ")
	for _, want := range []string{
		"https://my.example.com/templates/x/favicon.png",
		"https://my.example.com/favicon.ico",
		"https://example.com/favicon.ico",
		"https://www.example.com/favicon.ico",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("candidates %v missing %s", got, want)
		}
	}
	if got[0] != "https://my.example.com/templates/x/favicon.png" {
		t.Errorf("current logo should be first candidate, got %v", got)
	}
	// Already-local logos are not re-downloaded.
	if c := logoCandidates("", "/logos/rabisu.webp"); len(c) != 0 {
		t.Errorf("local logo must yield no candidates, got %v", c)
	}
}

// Audit #5: logo type comes from magic bytes, scriptable SVG and
// HTML-as-image are rejected, and serving re-validates the file.
func TestDetectLogoTypeMagicAndSVG(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 200)...)
	if ext, ct, ok := detectLogoType(png); !ok || ext != ".png" || ct != "image/png" {
		t.Fatalf("png detect = %q %q %v", ext, ct, ok)
	}
	html := []byte("<html><script>alert(1)</script>" + strings.Repeat("x", 200) + "</html>")
	if _, _, ok := detectLogoType(html); ok {
		t.Fatal("HTML accepted as logo")
	}
	goodSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect width="10" height="10" fill="red"/></svg>` + strings.Repeat(" ", 50))
	if ext, _, ok := detectLogoType(goodSVG); !ok || ext != ".svg" {
		t.Fatalf("good svg detect = %q %v", ext, ok)
	}
	for _, bad := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><rect width="10" height="10" onload="alert(1)"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><a href="javascript:alert(1)"><rect width="10" height="10"/></a></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><body xmlns="http://www.w3.org/1999/xhtml">x</body></foreignObject></svg>`,
	} {
		if _, _, ok := detectLogoType([]byte(bad + strings.Repeat(" ", 60))); ok {
			t.Errorf("scriptable SVG accepted: %s", bad)
		}
	}
}

func TestDownloadLogoRejectsHTMLWithImageContentType(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("<html><script>alert(1)</script>" + strings.Repeat("x", 200) + "</html>"))
	}))
	defer srv.Close()
	if _, _, err := downloadLogo(srv.URL+"/logo.png", ""); err == nil {
		t.Fatal("HTML body with image/png header must be rejected")
	}
	if _, _, err := downloadLogo("javascript:alert(1)", ""); err == nil {
		t.Fatal("javascript: logo URL must be rejected")
	}
}

func TestHandleProviderLogoRevalidates(t *testing.T) {
	openTestDB(t)
	dir := providerLogoDir()
	if err := mkdirAllForTest(dir); err != nil {
		t.Fatal(err)
	}
	png := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 200)...)
	if err := writeFileForTest(dir+"/good.png", png); err != nil {
		t.Fatal(err)
	}
	if err := writeFileForTest(dir+"/evil.png", []byte("<html><script>alert(1)</script></html>")); err != nil {
		t.Fatal(err)
	}
	if err := writeFileForTest(dir+"/mismatch.svg", png); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handleProviderLogo(rec, httptest.NewRequest(http.MethodGet, "/logos/good.png", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("good logo: %d headers=%v", rec.Code, rec.Header())
	}
	for _, name := range []string{"evil.png", "mismatch.svg"} {
		rec = httptest.NewRecorder()
		handleProviderLogo(rec, httptest.NewRequest(http.MethodGet, "/logos/"+name, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: %d, want 404", name, rec.Code)
		}
	}
}

func mkdirAllForTest(dir string) error                { return os.MkdirAll(dir, 0o755) }
func writeFileForTest(path string, data []byte) error { return os.WriteFile(path, data, 0o644) }
