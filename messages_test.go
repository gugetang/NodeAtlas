package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postMessage(t *testing.T, ip, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/messages", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("CF-Connecting-IP", ip)
	req.RemoteAddr = ip + ":12345"
	rec := httptest.NewRecorder()
	handleGuestMessageCreate(rec, req)
	return rec
}

func TestGuestMessagesPrivateAdminFlow(t *testing.T) {
	openTestDB(t)
	token := makeAdminToken(t)

	// Validation: all three fields required, length capped.
	if rec := postMessage(t, "203.0.113.1", `{"nickname":"A","contact":"","content":"hi"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("missing contact: %d %s", rec.Code, rec.Body.String())
	}
	long := strings.Repeat("x", messageContentMaxRunes+1)
	if rec := postMessage(t, "203.0.113.1", fmt.Sprintf(`{"nickname":"A","contact":"a@b.c","content":%q}`, long)); rec.Code != http.StatusBadRequest {
		t.Fatalf("too long: %d %s", rec.Code, rec.Body.String())
	}
	// Honeypot: success response, nothing stored.
	if rec := postMessage(t, "203.0.113.2", `{"nickname":"Bot","contact":"x","content":"spam","website":"http://spam"}`); rec.Code != http.StatusCreated {
		t.Fatalf("honeypot: %d %s", rec.Code, rec.Body.String())
	}
	if n := countQuery(`SELECT COUNT(*) FROM guest_messages`); n != 0 {
		t.Fatalf("honeypot stored %d messages, want 0", n)
	}

	// Rate limit: 3 per 10 minutes per IP, the 4th is rejected.
	for i := 0; i < messageRateShortLimit; i++ {
		body := fmt.Sprintf(`{"nickname":"访客%d","contact":"@tg%d","content":"合作咨询 %d"}`, i, i, i)
		if rec := postMessage(t, "203.0.113.3", body); rec.Code != http.StatusCreated {
			t.Fatalf("message %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if rec := postMessage(t, "203.0.113.3", `{"nickname":"访客","contact":"@tg","content":"再来一条"}`); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit: %d %s", rec.Code, rec.Body.String())
	}
	// A different IP is unaffected.
	if rec := postMessage(t, "203.0.113.4", `{"nickname":"商家","contact":"m@example.com","content":"想上架产品"}`); rec.Code != http.StatusCreated {
		t.Fatalf("other IP: %d %s", rec.Code, rec.Body.String())
	}

	// Private: no admin token, no reading.
	if rec := callAdmin(t, handleAdminMessagesList, http.MethodGet, "/api/admin/messages", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated list: %d", rec.Code)
	}
	if rec := callAdmin(t, handleAdminMessagesUnread, http.MethodGet, "/api/admin/messages/unread", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated unread: %d", rec.Code)
	}

	// Admin sees the list + unread reminder count.
	rec := callAdmin(t, handleAdminMessagesList, http.MethodGet, "/api/admin/messages", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("admin list: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items  []guestMessage `json:"items"`
		Unread int64          `json:"unread"`
		Total  int64          `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if listed.Unread != 4 || listed.Total != 4 || len(listed.Items) != 4 {
		t.Fatalf("listed unread=%d total=%d items=%d, want 4/4/4", listed.Unread, listed.Total, len(listed.Items))
	}

	// Mark one read, then all read, then delete one.
	id := listed.Items[0].ID
	rec = callAdmin(t, handleAdminMessageByID, http.MethodPost,
		fmt.Sprintf("/api/admin/messages/%d/read", id), token, "")
	if rec.Code != http.StatusOK || unreadMessageCount() != 3 {
		t.Fatalf("mark read: %d unread=%d", rec.Code, unreadMessageCount())
	}
	rec = callAdmin(t, handleAdminMessagesReadAll, http.MethodPost, "/api/admin/messages/read-all", token, "")
	if rec.Code != http.StatusOK || unreadMessageCount() != 0 {
		t.Fatalf("read all: %d unread=%d", rec.Code, unreadMessageCount())
	}
	rec = callAdmin(t, handleAdminMessageByID, http.MethodDelete,
		fmt.Sprintf("/api/admin/messages/%d", id), token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if n := countQuery(`SELECT COUNT(*) FROM guest_messages`); n != 3 {
		t.Fatalf("after delete count=%d, want 3", n)
	}
	// Deleting again is a 404, not a silent success.
	rec = callAdmin(t, handleAdminMessageByID, http.MethodDelete,
		fmt.Sprintf("/api/admin/messages/%d", id), token, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing: %d", rec.Code)
	}
}

func TestMessageClientIPTrustProxy(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/messages", nil)
	req.RemoteAddr = "198.51.100.9:5555"
	req.Header.Set("CF-Connecting-IP", "203.0.113.77")
	req.Header.Set("X-Forwarded-For", "203.0.113.78, 10.0.0.1")
	// Default: forged proxy headers ignored, TCP peer wins.
	t.Setenv("TRUST_PROXY_HEADERS", "")
	if got := messageClientIP(req); got != "198.51.100.9" {
		t.Fatalf("untrusted proxy headers: got %q, want RemoteAddr", got)
	}
	// Opt-in: CF header trusted; invalid values fall back.
	t.Setenv("TRUST_PROXY_HEADERS", "1")
	if got := messageClientIP(req); got != "203.0.113.77" {
		t.Fatalf("trusted CF header: got %q", got)
	}
	req.Header.Set("CF-Connecting-IP", "not-an-ip")
	if got := messageClientIP(req); got != "203.0.113.78" {
		t.Fatalf("trusted XFF fallback: got %q", got)
	}
	req.Header.Set("X-Forwarded-For", "garbage")
	if got := messageClientIP(req); got != "198.51.100.9" {
		t.Fatalf("invalid proxy headers fallback: got %q", got)
	}
}
