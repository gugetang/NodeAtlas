package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- rate limiter unit behaviour ----

func TestRateLimiterLockExpiryAndBound(t *testing.T) {
	now := time.Unix(1700000000, 0)
	l := newRateLimiter(3, 10*time.Minute, 5*time.Minute)
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		if ok, _ := l.allow("k"); !ok {
			t.Fatalf("attempt %d should be allowed before limit", i)
		}
		l.recordFailure("k")
	}
	if ok, retry := l.allow("k"); ok || retry <= 0 {
		t.Fatalf("after 3 failures ok=%v retry=%v, want locked", ok, retry)
	}
	// Lockout expiry frees the key and resets the window.
	now = now.Add(11 * time.Minute)
	if ok, _ := l.allow("k"); !ok {
		t.Fatal("key should be free after window+lockout pass")
	}
	// hit(): limit attempts pass, the next is refused.
	for i := 0; i < 3; i++ {
		if ok, _ := l.hit("h"); !ok {
			t.Fatalf("hit %d should pass", i)
		}
	}
	if ok, _ := l.hit("h"); ok {
		t.Fatal("hit over limit should be refused")
	}
	l.reset("h")
	if ok, _ := l.hit("h"); !ok {
		t.Fatal("reset should clear the key")
	}
	// Key spray stays bounded.
	l.maxKeys = 50
	for i := 0; i < 500; i++ {
		l.recordFailure(fmt.Sprintf("spray-%d", i))
	}
	l.mu.Lock()
	n := len(l.entries)
	l.mu.Unlock()
	if n > 50 {
		t.Fatalf("entries=%d, want <= maxKeys 50", n)
	}
	// Expired entries are swept.
	now = now.Add(time.Hour)
	l.allow("fresh")
	l.mu.Lock()
	n = len(l.entries)
	l.mu.Unlock()
	if n > 2 {
		t.Fatalf("entries after expiry sweep=%d, want small", n)
	}
}

func TestRateLimiterConcurrent(t *testing.T) {
	l := newRateLimiter(100000, time.Minute, time.Minute)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				key := fmt.Sprintf("k-%d", (g+i)%16)
				l.allow(key)
				l.recordFailure(key)
				l.hit(key)
				if i%50 == 0 {
					l.reset(key)
				}
			}
		}(g)
	}
	wg.Wait()
}

// ---- login lockout ----

func TestLoginAccountLockout(t *testing.T) {
	openTestDB(t)
	resetAbuseLimiters()
	defer resetAbuseLimiters()
	createLoginTestUser(t, "victim", "victim@example.com", "password123", 1)
	createLoginTestUser(t, "other", "other@example.com", "password123", 1)

	for i := 0; i < 5; i++ {
		rec := callBindHandler(t, handleLogin, "", `{"login":"victim","password":"wrong"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("wrong attempt %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	// Even the correct password is refused while locked.
	rec := callBindHandler(t, handleLogin, "", `{"login":"victim","password":"password123"}`)
	if rec.Code != http.StatusTooManyRequests || bindErrCode(t, rec) != "too_many_attempts" {
		t.Fatalf("locked login: %d %s, want 429 too_many_attempts", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 should carry Retry-After")
	}
	// A different account from the same IP is not account-locked
	// (IP limit is higher), and its success does not unlock victim.
	rec = callBindHandler(t, handleLogin, "", `{"login":"other","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("other account login: %d %s", rec.Code, rec.Body.String())
	}
	// The email spelling shares the same per-account lock (uid key):
	// no fresh budget by switching login form.
	rec = callBindHandler(t, handleLogin, "", `{"login":"victim@example.com","password":"password123"}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("victim by email while locked: %d, want 429", rec.Code)
	}
}

func TestLoginIPLockout(t *testing.T) {
	openTestDB(t)
	resetAbuseLimiters()
	defer resetAbuseLimiters()
	createLoginTestUser(t, "real", "real@example.com", "password123", 1)

	// 20 failures from one IP across throwaway account names.
	for i := 0; i < 20; i++ {
		body := fmt.Sprintf(`{"login":"ghost%d","password":"wrong"}`, i)
		if rec := callBindHandler(t, handleLogin, "", body); rec.Code != http.StatusUnauthorized {
			t.Fatalf("ghost attempt %d: %d", i, rec.Code)
		}
	}
	rec := callBindHandler(t, handleLogin, "", `{"login":"real","password":"password123"}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("IP-locked login: %d %s, want 429", rec.Code, rec.Body.String())
	}
}

// ---- clientIP / trust proxy ----

func TestClientIPTrustProxy(t *testing.T) {
	mk := func() *http.Request {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "198.51.100.7:4321"
		req.Header.Set("CF-Connecting-IP", "203.0.113.9")
		req.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
		req.Header.Set("CF-IPCountry", "us")
		return req
	}
	// Default: forwarding headers are forgeable, ignore them.
	t.Setenv("TRUST_PROXY", "")
	if got := clientIP(mk()); got != "198.51.100.7" {
		t.Fatalf("untrusted clientIP=%q, want RemoteAddr", got)
	}
	if got := clientCountry(mk()); got != "" {
		t.Fatalf("untrusted clientCountry=%q, want empty", got)
	}
	// Trusted proxy: CF header wins, then XFF.
	t.Setenv("TRUST_PROXY", "1")
	if got := clientIP(mk()); got != "203.0.113.9" {
		t.Fatalf("trusted clientIP=%q, want CF-Connecting-IP", got)
	}
	if got := clientCountry(mk()); got != "US" {
		t.Fatalf("trusted clientCountry=%q, want US", got)
	}
	req := mk()
	req.Header.Del("CF-Connecting-IP")
	if got := clientIP(req); got != "203.0.113.10" {
		t.Fatalf("trusted XFF clientIP=%q, want first XFF hop", got)
	}
	// Garbage header values fall back to RemoteAddr even when trusted.
	req = mk()
	req.Header.Set("CF-Connecting-IP", "not-an-ip")
	req.Header.Set("X-Forwarded-For", "also-not-an-ip")
	if got := clientIP(req); got != "198.51.100.7" {
		t.Fatalf("garbage headers clientIP=%q, want RemoteAddr", got)
	}
}

// ---- request body cap ----

func TestDecodeBodySizeCap(t *testing.T) {
	small := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":"b"}`))
	if got := bodyStr(decodeBody(small), "a"); got != "b" {
		t.Fatalf("small body a=%q, want b", got)
	}
	big := `{"a":"` + strings.Repeat("x", maxJSONBodyBytes) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(big))
	if got := decodeBody(req); len(got) != 0 {
		t.Fatalf("over-limit body decoded %d keys, want empty map", len(got))
	}
}

// ---- guest subscriptions ----

func seedGuestSubProduct(t *testing.T, slug string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO providers(name, slug) VALUES (?, ?)`, slug, slug)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := res.LastInsertId()
	res, err = db.Exec(`INSERT INTO products(provider_id, name, slug, stock) VALUES (?, ?, ?, 'in')`, pid, slug, slug)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func postGuestSub(t *testing.T, ip, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/guest-subscriptions", strings.NewReader(body))
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	handleGuestSubscriptionCreate(rec, req)
	return rec
}

func TestGuestSubscriptionValidationAndLimits(t *testing.T) {
	openTestDB(t)
	resetAbuseLimiters()
	defer resetAbuseLimiters()
	productID := seedGuestSubProduct(t, "guest-sub-provider")

	// Email format is really validated now (was: contains "@").
	for _, email := range []string{"a@b", "a b@example.com", "@example.com", "a@example"} {
		body := fmt.Sprintf(`{"product_id":%d,"email":%q}`, productID, email)
		if rec := postGuestSub(t, "203.0.113.1", body); rec.Code != http.StatusBadRequest {
			t.Fatalf("email %q: %d %s, want 400", email, rec.Code, rec.Body.String())
		}
	}
	// Telegram handle charset/length validated.
	body := fmt.Sprintf(`{"product_id":%d,"telegram":"bad handle!"}`, productID)
	if rec := postGuestSub(t, "203.0.113.1", body); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad telegram: %d, want 400", rec.Code)
	}
	// Valid subscribe + idempotent repeat.
	body = fmt.Sprintf(`{"product_id":%d,"email":"Fan@Example.com"}`, productID)
	if rec := postGuestSub(t, "203.0.113.1", body); rec.Code != http.StatusOK {
		t.Fatalf("valid subscribe: %d %s", rec.Code, rec.Body.String())
	}
	if rec := postGuestSub(t, "203.0.113.1", body); rec.Code != http.StatusOK {
		t.Fatalf("idempotent re-subscribe: %d", rec.Code)
	}
	if n := countQuery(`SELECT COUNT(*) FROM guest_subscriptions WHERE email='fan@example.com'`); n != 1 {
		t.Fatalf("rows=%d, want 1", n)
	}

	// Per-contact total cap: seed the contact to the cap, next new
	// product is refused even from a fresh IP.
	for i := 0; i < guestSubscriptionContactCap; i++ {
		pid := seedGuestSubProduct(t, fmt.Sprintf("cap-provider-%d", i))
		if _, err := db.Exec(`INSERT INTO guest_subscriptions(product_id, email, telegram) VALUES (?, 'victim@example.com', '')`, pid); err != nil {
			t.Fatal(err)
		}
	}
	body = fmt.Sprintf(`{"product_id":%d,"email":"victim@example.com"}`, productID)
	if rec := postGuestSub(t, "203.0.113.2", body); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over-cap subscribe: %d %s, want 429", rec.Code, rec.Body.String())
	}

	// Per-IP rate limit: 20 fresh contacts/products from one IP pass
	// the limiter, the 21st is throttled.
	resetAbuseLimiters()
	for i := 0; i < 20; i++ {
		pid := seedGuestSubProduct(t, fmt.Sprintf("rl-provider-%d", i))
		body = fmt.Sprintf(`{"product_id":%d,"email":"user%d@example.com"}`, pid, i)
		if rec := postGuestSub(t, "203.0.113.3", body); rec.Code != http.StatusOK {
			t.Fatalf("subscribe %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	pid := seedGuestSubProduct(t, "rl-provider-over")
	body = fmt.Sprintf(`{"product_id":%d,"email":"user-over@example.com"}`, pid)
	if rec := postGuestSub(t, "203.0.113.3", body); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate-limited subscribe: %d, want 429", rec.Code)
	}
	// Forged forwarding headers do not reset the IP budget.
	req := httptest.NewRequest(http.MethodPost, "/api/guest-subscriptions", strings.NewReader(body))
	req.RemoteAddr = "203.0.113.3:1234"
	req.Header.Set("CF-Connecting-IP", "203.0.113.99")
	rec := httptest.NewRecorder()
	handleGuestSubscriptionCreate(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("forged CF header bypassed limit: %d, want 429", rec.Code)
	}
}

// ---- public query bounds ----

func TestPublicQueryBounds(t *testing.T) {
	// CSV filters are capped and deduplicated.
	locs := make([]string, 0, 100)
	for i := 0; i < 100; i++ {
		locs = append(locs, fmt.Sprintf("City%d", i))
	}
	q := url.Values{}
	q.Set("locations", strings.Join(locs, ","))
	q.Set("tags", strings.Repeat("t,", 50)+"t")
	q.Set("q", strings.Repeat("x", 5000))
	req := httptest.NewRequest(http.MethodGet, "/api/products?"+q.Encode(), nil)
	where, params := buildProductQuery(req)
	// locations(20) + tags(1 after dedupe) + search terms(<=32 x 6)
	if len(params) > 20+1+maxSearchTerms*6 {
		t.Fatalf("params=%d unbounded, where=%s", len(params), where)
	}
	if strings.Count(where, "json_each(p.locations)") != maxCSVFilterItems {
		t.Fatalf("locations conditions=%d, want cap %d", strings.Count(where, "json_each(p.locations)"), maxCSVFilterItems)
	}
	// LIKE wildcards in q are escaped, not wildcards.
	q2 := url.Values{}
	q2.Set("q", "100%_\\")
	req2 := httptest.NewRequest(http.MethodGet, "/api/products?"+q2.Encode(), nil)
	_, params2 := buildProductQuery(req2)
	if len(params2) == 0 || params2[0] != `%100\%\_\\%` {
		t.Fatalf("LIKE pattern=%v, want escaped wildcards", params2)
	}
	// NaN/Inf numeric filters are ignored, not bound into SQL.
	q3 := url.Values{}
	q3.Set("minPrice", "NaN")
	q3.Set("maxPrice", "+Inf")
	req3 := httptest.NewRequest(http.MethodGet, "/api/products?"+q3.Encode(), nil)
	if where3, params3 := buildProductQuery(req3); len(params3) != 0 || where3 != "WHERE COALESCE(pr.enabled, 1) = 1" {
		t.Fatalf("NaN/Inf filters produced where=%q params=%v", where3, params3)
	}
}

func TestSearchSuggestEscapesWildcards(t *testing.T) {
	openTestDB(t)
	pid := seedGuestSubProduct(t, "suggest-provider")
	if _, err := db.Exec(`UPDATE products SET name='100% deal' WHERE id=?`, pid); err != nil {
		t.Fatal(err)
	}
	other := seedGuestSubProduct(t, "suggest-provider-2")
	if _, err := db.Exec(`UPDATE products SET name='1000 deal' WHERE id=?`, other); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/search/suggest?q="+url.QueryEscape("100%"), nil)
	rec := httptest.NewRecorder()
	handleSearchSuggest(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, "100% deal") {
		t.Fatalf("suggest should find literal %% product: %s", body)
	}
	if strings.Contains(body, "1000 deal") {
		t.Fatalf("suggest treated %% as wildcard: %s", body)
	}
	// Absurdly long q is truncated, not an error / full scan blowup.
	req = httptest.NewRequest(http.MethodGet, "/api/search/suggest?q="+strings.Repeat("x", 5000), nil)
	rec = httptest.NewRecorder()
	handleSearchSuggest(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("long suggest q: %d", rec.Code)
	}
}
