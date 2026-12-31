package main

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// Regression (audit #3): a Telegram network error embeds the
// token-bearing URL; only a category may be stored/shown.
func TestNotifyErrorCategoryStripsToken(t *testing.T) {
	token := "123456789:AAFakeTokenValueForTestOnly123456"
	raw := &url.Error{
		Op:  "Post",
		URL: "https://api.telegram.org/bot" + token + "/sendMessage",
		Err: errors.New("dial tcp: i/o timeout"),
	}
	cat := notifyErrorCategory("telegram", raw)
	if cat != "telegram_timeout" {
		t.Fatalf("category = %q, want telegram_timeout", cat)
	}
	if strings.Contains(cat, token) || strings.Contains(cat, "api.telegram.org") {
		t.Fatalf("category leaked URL/token: %q", cat)
	}
	redacted := redactErrorText(raw)
	if strings.Contains(redacted, token) || strings.Contains(redacted, "bot123") {
		t.Fatalf("redacted error leaked token: %q", redacted)
	}
	// Proxy credentials and secret query params are stripped too.
	proxyErr := fmt.Errorf("proxyconnect tcp: dial socks5://user:hunter2@proxy.example:1080 failed ?token=abc123&x=1")
	redacted = redactErrorText(proxyErr)
	if strings.Contains(redacted, "hunter2") || strings.Contains(redacted, "abc123") {
		t.Fatalf("redacted proxy error leaked secret: %q", redacted)
	}
	if got := redactSecretText("socks5://user:hunter2@host:1080", "hunter2"); strings.Contains(got, "hunter2") {
		t.Fatalf("redactSecretText leaked: %q", got)
	}
	// Already-categorized errors pass through unchanged.
	if got := notifyErrorCategory("email", errors.New("smtp_auth_failed")); got != "smtp_auth_failed" {
		t.Fatalf("category passthrough = %q", got)
	}
	if got := notifyErrorCategory("telegram", errors.New("telegram_api_error_403")); got != "telegram_api_error_403" {
		t.Fatalf("api category passthrough = %q", got)
	}
}
