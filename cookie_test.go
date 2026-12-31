package main

import (
	"net/http"
	"testing"
	"time"
)

func TestCookieHeaderParseMerge(t *testing.T) {
	merged := mergeCookieHeaders("a=1; cf_clearance=old", []*http.Cookie{
		{Name: "cf_clearance", Value: "new"},
		{Name: "b", Value: "2"},
	})
	if merged != "a=1; b=2; cf_clearance=new" {
		t.Fatalf("merged = %q", merged)
	}
	names := cookieHeaderNames(merged)
	if len(names) != 3 || names[2] != "cf_clearance" {
		t.Fatalf("names = %v", names)
	}
}

func TestCookieRefreshDue(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	due := &providerCookie{Enabled: true, IntervalHours: 24, LastRefreshedAt: "2026-12-30 11:00:00"}
	if !cookieRefreshDue(due, now) {
		t.Fatal("expected due after 25h")
	}
	fresh := &providerCookie{Enabled: true, IntervalHours: 24, LastRefreshedAt: "2026-12-31 11:00:00"}
	if cookieRefreshDue(fresh, now) {
		t.Fatal("not due after 1h")
	}
	off := &providerCookie{Enabled: false}
	if cookieRefreshDue(off, now) {
		t.Fatal("disabled never due")
	}
}

func TestCookieRefreshHostMustMatch(t *testing.T) {
	if err := validateCookieConfig(&providerCookie{Host: "example.com", RefreshURL: "https://evil.example.net/"}); err == nil {
		t.Fatal("refresh_url on third-party host must be rejected")
	}
	if err := validateCookieConfig(&providerCookie{Host: "example.com", RefreshURL: "https://my.example.com/"}); err != nil {
		t.Fatalf("subdomain refresh should pass: %v", err)
	}
	if err := validateCookieConfig(&providerCookie{Host: "example.com", RefreshURL: "http://127.0.0.1/"}); err == nil {
		t.Fatal("private refresh_url must be rejected")
	}
}
