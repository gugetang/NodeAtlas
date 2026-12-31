// Shared helpers: slugify, JSON responses, auth, small utilities.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	slugRe   = regexp.MustCompile(`[^a-z0-9\x{4e00}-\x{9fa5}]+`)
	slugTrim = regexp.MustCompile(`^-+|-+$`)
	emailRe  = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

// slugify mirrors the Node version: lowercase, runs of non [a-z0-9 CJK]
// become '-', leading/trailing '-' stripped, fallback 'item'.
func slugify(s string) string {
	s = strings.ToLower(s)
	s = slugRe.ReplaceAllString(s, "-")
	s = slugTrim.ReplaceAllString(s, "")
	if s == "" {
		return "item"
	}
	return s
}

// slugifyProduct is the seed variant (fallback 'product').
func slugifyProduct(s string) string {
	s = strings.ToLower(s)
	s = slugRe.ReplaceAllString(s, "-")
	s = slugTrim.ReplaceAllString(s, "")
	if s == "" {
		return "product"
	}
	return s
}

// parseJSONValue mirrors Node's parseJson: JSON-parse, fall back to the raw
// string when it is not valid JSON.
func parseJSONValue(v string, fallback any) any {
	if v == "" {
		return fallback
	}
	var out any
	if err := json.Unmarshal([]byte(v), &out); err == nil {
		return out
	}
	return v
}

// writeJSON writes a JSON response without HTML escaping (like
// JSON.stringify in Node).
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"error": code})
}

// maxJSONBodyBytes caps every JSON request body read through decodeBody.
// Backup restore does not come through here (it is a multipart upload in
// admin.go), so the cap cannot break restores. Handlers that set a
// smaller MaxBytesReader first (guest messages, 32 KiB) keep their
// tighter limit: the inner reader still errors first.
const maxJSONBodyBytes = 1 << 20 // 1 MiB

// decodeBody reads a JSON object body into a map of raw values. A missing,
// invalid, or over-limit body yields an empty map (Node treats it as {}).
// The body is wrapped in MaxBytesReader so an unauthenticated client
// cannot stream an unbounded body into memory; decodeBody has no
// ResponseWriter in its signature, so nil is passed and the over-limit
// condition surfaces as a decode error instead of a 413.
func decodeBody(r *http.Request) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	if r.Body == nil {
		return out
	}
	var raw map[string]json.RawMessage
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxJSONBodyBytes))
	if err := dec.Decode(&raw); err == nil && raw != nil {
		return raw
	}
	return out
}

// escapeLike escapes the LIKE wildcards in user input so %, _ and \
// match literally. Queries using it must add ESCAPE '\'.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// likePattern wraps escaped user input as a contains-pattern.
func likePattern(s string) string {
	return "%" + escapeLike(s) + "%"
}

// trustProxy reports whether forwarding headers (CF-Connecting-IP,
// X-Forwarded-For, CF-IPCountry) may be believed. They are only safe
// when the origin is reachable exclusively through a proxy that sets
// them; a directly reachable origin lets any client forge them and
// bypass per-IP rate limits, so the default is to ignore them. Set
// TRUST_PROXY=1 only when a trusted reverse proxy / Cloudflare fronts
// the service and direct origin access is blocked.
func trustProxy() bool {
	return strings.TrimSpace(os.Getenv("TRUST_PROXY")) == "1"
}

// ---- in-memory rate limiter ----
//
// rateLimiter is a small concurrency-safe fixed-window limiter with a
// lockout period, used for login failures and guest subscriptions.
// State is per-process and resets on restart (acceptable for abuse
// throttling; it is not an account-security record). Entries expire:
// a periodic sweep drops entries whose window and lockout have both
// passed, and the key count is bounded so key-spraying cannot grow
// memory without limit.
type rateEntry struct {
	count       int
	windowStart time.Time
	lockedUntil time.Time
	lastSeen    time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	lockout   time.Duration
	maxKeys   int
	entries   map[string]*rateEntry
	now       func() time.Time
	lastSweep time.Time
}

func newRateLimiter(limit int, window, lockout time.Duration) *rateLimiter {
	return &rateLimiter{
		limit: limit, window: window, lockout: lockout,
		maxKeys: 10000, entries: map[string]*rateEntry{},
		now: time.Now,
	}
}

// sweepLocked drops expired entries. Caller holds mu.
func (l *rateLimiter) sweepLocked(now time.Time) {
	l.lastSweep = now
	for k, e := range l.entries {
		if !e.lockedUntil.After(now) && !e.windowStart.Add(l.window).After(now) {
			delete(l.entries, k)
		}
	}
}

// entryLocked returns (creating if needed) the entry for key, running
// expiry cleanup first. Caller holds mu.
func (l *rateLimiter) entryLocked(key string, now time.Time) *rateEntry {
	if now.Sub(l.lastSweep) > time.Minute || len(l.entries) >= l.maxKeys {
		l.sweepLocked(now)
	}
	e, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= l.maxKeys {
			// Still full after sweeping: evict the least recently
			// seen entry so memory stays bounded under key spray.
			oldestKey := ""
			var oldest time.Time
			for k, v := range l.entries {
				if oldestKey == "" || v.lastSeen.Before(oldest) {
					oldestKey, oldest = k, v.lastSeen
				}
			}
			delete(l.entries, oldestKey)
		}
		e = &rateEntry{windowStart: now}
		l.entries[key] = e
	}
	if !e.lockedUntil.After(now) && !e.windowStart.Add(l.window).After(now) {
		e.count = 0
		e.windowStart = now
		e.lockedUntil = time.Time{}
	}
	e.lastSeen = now
	return e
}

// allow reports whether key may proceed (not currently locked out),
// plus how long to wait when it may not.
func (l *rateLimiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.entryLocked(key, now)
	if e.lockedUntil.After(now) {
		return false, e.lockedUntil.Sub(now)
	}
	return true, 0
}

// recordFailure counts one failure; reaching the limit locks the key
// for the lockout period.
func (l *rateLimiter) recordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.entryLocked(key, now)
	e.count++
	if e.count >= l.limit {
		e.lockedUntil = now.Add(l.lockout)
	}
}

// hit counts one attempt (success or failure) and reports whether it
// is within the limit; exceeding it locks the key for the lockout.
func (l *rateLimiter) hit(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.entryLocked(key, now)
	if e.lockedUntil.After(now) {
		return false, e.lockedUntil.Sub(now)
	}
	e.count++
	if e.count > l.limit {
		e.lockedUntil = now.Add(l.lockout)
		return false, l.lockout
	}
	return true, 0
}

// reset forgets a key (e.g. after a successful login).
func (l *rateLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

func (l *rateLimiter) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = map[string]*rateEntry{}
}

// Abuse throttles (per-process, in-memory):
//   - login: 5 failures per account / 15 min and 20 per IP / 15 min,
//     each locking for 15 min. The per-account lock can be used to
//     annoy a victim, but the alternative (unlimited guessing) is
//     worse; the lock is short and success clears both counters.
//   - guest subscriptions: 20 attempts per IP / hour and 10 per
//     contact / hour, on top of the per-contact total cap in the
//     handler.
var (
	loginAccountLimiter    = newRateLimiter(5, 15*time.Minute, 15*time.Minute)
	loginIPLimiter         = newRateLimiter(20, 15*time.Minute, 15*time.Minute)
	guestSubIPLimiter      = newRateLimiter(20, time.Hour, 15*time.Minute)
	guestSubContactLimiter = newRateLimiter(10, time.Hour, 15*time.Minute)
)

// resetAbuseLimiters clears all limiter state (tests).
func resetAbuseLimiters() {
	loginAccountLimiter.clear()
	loginIPLimiter.clear()
	guestSubIPLimiter.clear()
	guestSubContactLimiter.clear()
}

// bodyStr returns the body field as a string ("" when absent/null).
func bodyStr(b map[string]json.RawMessage, key string) string {
	raw, ok := b[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	return ""
}

// bodyNum reads a JSON number field.
func bodyNum(b map[string]json.RawMessage, key string) (float64, bool) {
	raw, ok := b[key]
	if !ok {
		return 0, false
	}
	var n float64
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	return n, true
}

// bodyHas reports whether the key is present (even if null).
func bodyHas(b map[string]json.RawMessage, key string) bool {
	_, ok := b[key]
	return ok
}

// bodyIsNull reports whether the key is present and JSON null.
func bodyIsNull(b map[string]json.RawMessage, key string) bool {
	raw, ok := b[key]
	if !ok {
		return false
	}
	return string(raw) == "null"
}

// bodyFloat parses a body field as float64 (numbers or numeric strings).
func bodyFloat(b map[string]json.RawMessage, key string) (float64, bool) {
	raw, ok := b[key]
	if !ok || string(raw) == "null" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		f, err = strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err == nil {
			return f, true
		}
	}
	return 0, false
}

// bodyInt parses a body field as int64.
func bodyInt(b map[string]json.RawMessage, key string) (int64, bool) {
	f, ok := bodyFloat(b, key)
	if !ok {
		return 0, false
	}
	return int64(f), true
}

// bodyBool parses a body field as bool (true/false, or 1/0, or "true"/"1").
func bodyBool(b map[string]json.RawMessage, key string) (bool, bool) {
	raw, ok := b[key]
	if !ok || string(raw) == "null" {
		return false, false
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err == nil {
		return v, true
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f != 0, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.ToLower(strings.TrimSpace(s))
		return s == "true" || s == "1", true
	}
	return false, false
}

// bodyStrSlice parses a body field as []string: a JSON array of strings, a
// JSON-encoded array string, or a comma-separated string.
func bodyStrSlice(b map[string]json.RawMessage, key string) ([]string, bool) {
	raw, ok := b[key]
	if !ok || string(raw) == "null" {
		return nil, false
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		return arr, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		var arr2 []string
		if err := json.Unmarshal([]byte(s), &arr2); err == nil {
			return arr2, true
		}
		parts := strings.Split(s, ",")
		out := []string{}
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out, true
	}
	return nil, false
}

// strPtr / floatPtr helpers.
func strPtr(s string) *string     { return &s }
func floatPtr(f float64) *float64 { return &f }
func intPtr(i int64) *int64       { return &i }
func boolPtr(b bool) *bool        { return &b }

// strSliceEq reports whether two string slices hold the same strings in
// the same order. nil and empty count as equal: both mean "no values".
func strSliceEq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// nullStr returns nil for empty strings (Node stores ” as NULL in several places).
func nullStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// jsRound mirrors Math.round (round half up).
func jsRound(f float64) float64 {
	return math.Floor(f + 0.5)
}

// truncateRunes slices a string to at most n runes.
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

// makeToken returns 32 random bytes as hex (Node: crypto.randomBytes(32).toString('hex')).
func makeToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// queryFirst returns the first value of a URL query param.
func queryFirst(r *http.Request, key string) string {
	return r.URL.Query().Get(key)
}

// queryInt parses a query param as int, returning def on failure.
func queryInt(r *http.Request, key string, def int) int {
	s := r.URL.Query().Get(key)
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return n
}

// getToken reads the session token from Authorization: Bearer or the
// sim_token cookie (same as Node's getToken).
func getToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if c, err := r.Cookie("sim_token"); err == nil {
		return c.Value
	}
	return ""
}

// setSessionCookie mirrors Node's res.cookie('sim_token', ...) — 14 days,
// HttpOnly, SameSite=Lax, Path=/.
func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "sim_token",
		Value:    token,
		Path:     "/",
		MaxAge:   14 * 24 * 3600,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:   "sim_token",
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})
}
