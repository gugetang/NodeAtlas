package main

import (
	"testing"
	"time"
)

// Same src|buy pair must probe once within the TTL (in-cycle dedup and
// cross-cycle cache), different pairs probe separately, and an expired
// entry re-probes.
func TestProbeStockCached(t *testing.T) {
	orig := probeStockFn
	defer func() { probeStockFn = orig }()
	calls := 0
	probeStockFn = func(src, buy string) string {
		calls++
		return "in"
	}
	probeCacheMu.Lock()
	probeCache = map[string]probeCacheEntry{}
	probeCacheMu.Unlock()

	for i := 0; i < 5; i++ {
		if got := probeStockCached("https://example.com/cat", "https://example.com/buy"); got != "in" {
			t.Fatalf("got %q, want in", got)
		}
	}
	if calls != 1 {
		t.Fatalf("same URL probed %d times, want 1", calls)
	}
	probeStockCached("https://example.com/other", "https://example.com/buy")
	if calls != 2 {
		t.Fatalf("different URL: calls=%d, want 2", calls)
	}

	// Expire the first entry; next call must re-probe.
	probeCacheMu.Lock()
	k := "https://example.com/cat|https://example.com/buy"
	e := probeCache[k]
	e.at = time.Now().Add(-probeCacheTTL - time.Second)
	probeCache[k] = e
	probeCacheMu.Unlock()
	probeStockCached("https://example.com/cat", "https://example.com/buy")
	if calls != 3 {
		t.Fatalf("expired entry: calls=%d, want 3", calls)
	}
}

func TestStockIntervalDefault60(t *testing.T) {
	openTestDB(t)
	t.Setenv("STOCK_CHECK_INTERVAL_SECONDS", "")
	if got := stockCheckIntervalSeconds(); got != 60 {
		t.Fatalf("default interval=%d, want 60", got)
	}
}

func TestProbeConcurrencyAndTTL(t *testing.T) {
	if probeConcurrency != 4 {
		t.Fatalf("probeConcurrency=%d, want 4", probeConcurrency)
	}
	// Cache must expire before the next 60s cycle so every minute
	// really re-probes.
	if probeCacheTTL > 50*time.Second {
		t.Fatalf("probeCacheTTL=%v, want <=50s", probeCacheTTL)
	}
}

// Fast lane and generic cycle share one cache: a WHMCS pair probed via
// probeStockExCached is not re-probed by probeStockCached (and vice
// versa) within the TTL.
func TestProbeCacheSharedFastGeneric(t *testing.T) {
	origEx, orig := probeStockExFn, probeStockFn
	defer func() { probeStockExFn, probeStockFn = origEx, orig }()
	exCalls, calls := 0, 0
	probeStockExFn = func(name, src, buy string) (string, []string) {
		exCalls++
		return "in", []string{"Los Angeles"}
	}
	probeStockFn = func(src, buy string) string { calls++; return "out" }
	probeCacheMu.Lock()
	probeCache = map[string]probeCacheEntry{}
	probeCacheMu.Unlock()

	buy := "https://my.racknerd.com/cart.php?a=add&pid=1"
	stock, locs := probeStockExCached("plan", "", buy)
	if stock != "in" || len(locs) != 1 || exCalls != 1 {
		t.Fatalf("ex: %q %v calls=%d", stock, locs, exCalls)
	}
	if got := probeStockCached("", buy); got != "in" || calls != 0 {
		t.Fatalf("generic re-probed WHMCS pair: got %q calls=%d", got, calls)
	}
	if _, locs := probeStockExCached("plan", "", buy); len(locs) != 1 || exCalls != 1 {
		t.Fatalf("fast lane re-probed: locs=%v calls=%d", locs, exCalls)
	}
}

// Stored 300s interval is migrated to 60 once; a later admin value
// survives because the marker is set.
func TestStockIntervalMigration60(t *testing.T) {
	openTestDB(t) // fresh DB: migration already ran
	if got := stockCheckIntervalSeconds(); got != 60 {
		t.Fatalf("interval=%d, want 60", got)
	}
	if v, ok := getSettingRaw("stock_interval_60_migrated"); !ok || v != "1" {
		t.Fatalf("marker=%q ok=%v", v, ok)
	}
	if v, _ := getSettingRaw("fast_stock_interval_seconds"); v != "60" {
		t.Fatalf("fast interval setting=%q, want 60", v)
	}
	setSetting("stock_check_interval_seconds", "120")
	if got := stockCheckIntervalSeconds(); got != 120 {
		t.Fatalf("admin value overridden: %d, want 120", got)
	}
}
