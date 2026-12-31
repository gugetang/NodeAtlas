// Shared helpers: slugify, JSON responses, auth, small utilities.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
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

// maxJSONBodyBytes caps JSON request bodies (1 MiB is far above any
// legitimate payload this API accepts).
const maxJSONBodyBytes = 1 << 20

// decodeBody reads a JSON object body into a map of raw values. The body
// is size-capped here as a backstop; jsonBodyMiddleware rejects oversized
// or malformed JSON with a real HTTP error before handlers run.
func decodeBody(r *http.Request) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	if r.Body == nil {
		return out
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
	if err != nil || len(data) > maxJSONBodyBytes {
		return out
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return out
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err == nil && raw != nil {
		return raw
	}
	return out
}

// jsonBodyMiddleware enforces the JSON body size cap and rejects
// malformed JSON instead of silently treating it as {}. Multipart
// uploads (backup restore) and bodyless methods pass through.
func jsonBodyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body == nil || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodDelete {
			next.ServeHTTP(w, r)
			return
		}
		ct := r.Header.Get("Content-Type")
		if strings.HasPrefix(ct, "multipart/") {
			next.ServeHTTP(w, r)
			return
		}
		data, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
		_ = r.Body.Close()
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid_json")
			return
		}
		if len(data) > maxJSONBodyBytes {
			writeErr(w, http.StatusRequestEntityTooLarge, "body_too_large")
			return
		}
		if len(bytes.TrimSpace(data)) > 0 {
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(data, &raw); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid_json")
				return
			}
		}
		r.Body = io.NopCloser(bytes.NewReader(data))
		r.ContentLength = int64(len(data))
		next.ServeHTTP(w, r)
	})
}

// ---- in-memory rate limiting (per-process; resets on restart) ----

var (
	rateMu     sync.Mutex
	rateEvents = map[string][]time.Time{}
)

// rateLimitHit records an event for key and reports whether it is within
// limit events per window. When over the limit the event is not recorded,
// so the window can drain.
func rateLimitHit(key string, limit int, window time.Duration) bool {
	now := time.Now()
	rateMu.Lock()
	defer rateMu.Unlock()
	cutoff := now.Add(-window)
	ev := rateEvents[key][:0]
	for _, t := range rateEvents[key] {
		if t.After(cutoff) {
			ev = append(ev, t)
		}
	}
	if len(ev) >= limit {
		rateEvents[key] = ev
		return false
	}
	rateEvents[key] = append(ev, now)
	return true
}

// rateLimitExceeded reports whether key already has limit events in the
// window, without recording a new one.
func rateLimitExceeded(key string, limit int, window time.Duration) bool {
	now := time.Now()
	rateMu.Lock()
	defer rateMu.Unlock()
	cutoff := now.Add(-window)
	n := 0
	for _, t := range rateEvents[key] {
		if t.After(cutoff) {
			n++
		}
	}
	return n >= limit
}

// rateLimitClear forgets all events for key (e.g. after a good login).
func rateLimitClear(key string) {
	rateMu.Lock()
	defer rateMu.Unlock()
	delete(rateEvents, key)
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

// requestIsHTTPS reports whether the request arrived over HTTPS,
// directly or via a TLS-terminating proxy.
func requestIsHTTPS(r *http.Request) bool {
	if r == nil {
		return false
	}
	if r.TLS != nil {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	return os.Getenv("COOKIE_SECURE") == "1"
}

// setSessionCookie: 14 days, HttpOnly, SameSite=Lax, Path=/, and Secure
// whenever the request is HTTPS (plain-HTTP local dev still works).
func setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "sim_token",
		Value:    token,
		Path:     "/",
		MaxAge:   14 * 24 * 3600,
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "sim_token",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}
