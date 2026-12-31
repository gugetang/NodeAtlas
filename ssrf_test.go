package main

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// TestMain: the suite's httptest servers listen on loopback, which
// the SSRF guard blocks in production. Allow private fetch for the
// suite generally; SSRF tests below explicitly turn it off.
func TestMain(m *testing.M) {
	_ = os.Setenv("ALLOW_PRIVATE_FETCH", "1")
	os.Exit(m.Run())
}

func TestIsBlockedFetchIP(t *testing.T) {
	for _, s := range []string{
		"127.0.0.1", "::1", "10.0.0.5", "172.16.1.1", "192.168.1.1",
		"169.254.169.254", "fe80::1", "fd00:ec2::254", "0.0.0.0",
		"100.64.1.1", "192.0.2.1", "198.18.0.1", "224.0.0.1", "255.255.255.255",
	} {
		if !isBlockedFetchIP(net.ParseIP(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946"} {
		if isBlockedFetchIP(net.ParseIP(s)) {
			t.Errorf("%s should be allowed", s)
		}
	}
}

func TestValidateFetchURLBlocksPrivate(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_FETCH", "0")
	for _, raw := range []string{
		"http://127.0.0.1/admin", "http://169.254.169.254/latest/meta-data/",
		"http://[::1]/", "http://localhost:9999/", "http://foo.localhost/",
		"http://printer.local/", "https://10.1.2.3/", "file:///etc/passwd",
		"gopher://example.com/", "http://user:pass@example.com/",
	} {
		for _, mode := range []fetchURLMode{fetchDirect, fetchProxied, fetchResolveRequired} {
			if err := validateFetchURL(raw, mode); err == nil {
				t.Errorf("validateFetchURL(%q, %d) accepted", raw, mode)
			}
		}
	}
	if err := validateFetchURL("https://93.184.216.34/path", fetchDirect); err != nil {
		t.Errorf("public literal rejected: %v", err)
	}
	// Redirect hop to a private address is blocked.
	req := httptest.NewRequest(http.MethodGet, "http://169.254.169.254/", nil)
	if err := redirectValidator(fetchDirect, nil)(req, []*http.Request{req}); err == nil {
		t.Error("redirect to metadata address accepted")
	}
}

func TestGuardedFetchBlocksLoopbackAndRebinding(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer srv.Close()

	t.Setenv("ALLOW_PRIVATE_FETCH", "0")
	if _, _, _, _, err := fetchRaw(guardedHTTPClient(), srv.URL, 5*time.Second); !isSSRFBlockedError(err) {
		t.Fatalf("loopback fetch err = %v, want SSRF block", err)
	}
	if _, _, err := fetchHTML(srv.URL, 5*time.Second); !isSSRFBlockedError(err) {
		t.Fatalf("fetchHTML loopback err = %v, want SSRF block", err)
	}
	if _, _, err := downloadLogo(srv.URL+"/logo.png", ""); !isSSRFBlockedError(err) {
		t.Fatalf("downloadLogo loopback err = %v, want SSRF block", err)
	}
	// Hostname resolving to loopback (rebinding shape) is blocked at
	// dial time: resolution and dial use the same checked IP.
	host, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	_ = host
	if _, err := guardedDialContext(context.Background(), "tcp", net.JoinHostPort("localhost", port)); !isSSRFBlockedError(err) {
		t.Fatalf("guarded dial localhost err = %v, want SSRF block", err)
	}

	// Explicit opt-in re-allows private fetch (intranet merchants).
	t.Setenv("ALLOW_PRIVATE_FETCH", "1")
	body, _, status, _, err := fetchRaw(guardedHTTPClient(), srv.URL, 5*time.Second)
	if err != nil || status != 200 || body != "secret" {
		t.Fatalf("allow-private fetch = %q %d %v", body, status, err)
	}
}

func TestProxiedTargetStillValidated(t *testing.T) {
	t.Setenv("ALLOW_PRIVATE_FETCH", "0")
	// The proxy itself may be loopback (admin-configured), but the
	// target may not be private.
	if err := validateFetchURL("http://192.168.0.1/", fetchProxied); err == nil {
		t.Fatal("proxied private target accepted")
	}
	tr, err := transportForExit("http://127.0.0.1:8080")
	if err != nil || tr == nil {
		t.Fatalf("loopback exit proxy should be constructible: %v", err)
	}
	if _, err := transportForExit("http://user:hunter2@%zz"); err == nil || err.Error() == "" {
		t.Fatal("invalid exit url should error")
	} else if got := err.Error(); got != "invalid exit url" {
		t.Fatalf("exit parse error leaked URL: %q", got)
	}
}
