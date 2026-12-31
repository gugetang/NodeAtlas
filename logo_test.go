package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A hotlink-protected logo (403 HTML) must be rejected, a real image
// accepted with its extension.
func TestDownloadLogo(t *testing.T) {
	old := allowPrivateFetchForTest
	allowPrivateFetchForTest = true
	defer func() { allowPrivateFetchForTest = old }()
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

func TestSniffLogoExtRejectsDisguisedHTML(t *testing.T) {
	if _, ok := sniffLogoExt([]byte("<html><script>alert(1)</script></html>")); ok {
		t.Fatal("HTML must not sniff as logo")
	}
	if _, ok := sniffLogoExt([]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`)); ok {
		t.Fatal("SVG with event handler must be rejected")
	}
	if ext, ok := sniffLogoExt([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`)); !ok || ext != ".svg" {
		t.Fatalf("clean SVG = %q %v", ext, ok)
	}
}
