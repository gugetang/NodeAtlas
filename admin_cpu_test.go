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
