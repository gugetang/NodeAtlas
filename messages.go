// Guest messages for the site owner. Messages are private: there is
// deliberately no public list endpoint or message wall. Only an
// authenticated admin can read, mark read, or delete them.
package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	messageNicknameMaxRunes = 40
	messageContactMaxRunes  = 120
	messageContentMaxRunes  = 2000
	// Per-IP anti-spam limits, enforced from stored rows so they
	// survive restarts: at most 3 messages in any 10 minutes and
	// at most 10 in any 24 hours.
	messageRateShortLimit  = 3
	messageRateShortWindow = "-10 minutes"
	messageRateDayLimit    = 10
	messageRateDayWindow   = "-24 hours"
)

type guestMessage struct {
	ID        int64  `json:"id"`
	Nickname  string `json:"nickname"`
	Contact   string `json:"contact"`
	Content   string `json:"content"`
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	IsRead    bool   `json:"is_read"`
	CreatedAt string `json:"created_at"`
	ReadAt    string `json:"read_at,omitempty"`
}

// messageClientIP is the rate-limit identity. Proxy headers are
// forgeable by any direct caller, so CF-Connecting-IP /
// X-Forwarded-For are trusted only when the operator opts in with
// TRUST_PROXY_HEADERS=1 (site actually behind Cloudflare/a reverse
// proxy that overwrites them); otherwise the TCP peer is used.
func messageClientIP(r *http.Request) string {
	if v := strings.TrimSpace(os.Getenv("TRUST_PROXY_HEADERS")); v == "1" || strings.EqualFold(v, "true") {
		if ip := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(ip) != nil {
			return ip
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if ip := strings.TrimSpace(strings.Split(xff, ",")[0]); net.ParseIP(ip) != nil {
				return ip
			}
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func cleanMessageField(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\x00", ""))
}

// handleGuestMessageCreate accepts one private message to the owner.
// A hidden honeypot field ("website") silently drops obvious bots:
// it returns success without storing anything.
func handleGuestMessageCreate(w http.ResponseWriter, r *http.Request) {
	// Cap the request body well above the field limits.
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	b := decodeBody(r)
	if cleanMessageField(bodyStr(b, "website")) != "" {
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
		return
	}
	nickname := cleanMessageField(bodyStr(b, "nickname"))
	contact := cleanMessageField(bodyStr(b, "contact"))
	content := cleanMessageField(bodyStr(b, "content"))
	if nickname == "" || contact == "" || content == "" {
		writeErr(w, http.StatusBadRequest, "message_fields_required")
		return
	}
	if utf8.RuneCountInString(nickname) > messageNicknameMaxRunes ||
		utf8.RuneCountInString(contact) > messageContactMaxRunes ||
		utf8.RuneCountInString(content) > messageContentMaxRunes {
		writeErr(w, http.StatusBadRequest, "message_too_long")
		return
	}

	ip := messageClientIP(r)
	shortCount := countQuery(
		`SELECT COUNT(*) FROM guest_messages WHERE ip = ? AND created_at >= datetime('now', ?)`,
		ip, messageRateShortWindow)
	dayCount := countQuery(
		`SELECT COUNT(*) FROM guest_messages WHERE ip = ? AND created_at >= datetime('now', ?)`,
		ip, messageRateDayWindow)
	if shortCount >= messageRateShortLimit || dayCount >= messageRateDayLimit {
		w.Header().Set("Retry-After", "600")
		writeErr(w, http.StatusTooManyRequests, "message_too_frequent")
		return
	}

	ua := r.UserAgent()
	if len(ua) > 255 {
		ua = ua[:255]
	}
	res, err := db.Exec(
		`INSERT INTO guest_messages(nickname, contact, content, ip, user_agent)
		 VALUES (?, ?, ?, ?, ?)`, nickname, contact, content, ip, ua)
	if err != nil {
		log.Printf("[messages] insert: %v", err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		log.Printf("[messages] last insert id: %v", err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": id})
}

func unreadMessageCount() int64 {
	return countQuery(`SELECT COUNT(*) FROM guest_messages WHERE is_read = 0`)
}

// handleAdminMessagesList returns the newest messages plus the unread
// count used for the admin reminder badge. Admin only.
func handleAdminMessagesList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	limit := queryInt(r, "limit", 100)
	if limit < 1 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := db.Query(
		`SELECT id, nickname, contact, content, ip, user_agent, is_read,
		        created_at, COALESCE(read_at, '')
		 FROM guest_messages ORDER BY is_read ASC, id DESC LIMIT ?`, limit)
	if err != nil {
		log.Printf("[messages] list query: %v", err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	items := []guestMessage{}
	for rows.Next() {
		var m guestMessage
		var isRead int64
		if err := rows.Scan(&m.ID, &m.Nickname, &m.Contact, &m.Content,
			&m.IP, &m.UserAgent, &isRead, &m.CreatedAt, &m.ReadAt); err != nil {
			log.Printf("[messages] list scan: %v", err)
			continue
		}
		m.IsRead = isRead != 0
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		log.Printf("[messages] list rows: %v", err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  items,
		"unread": unreadMessageCount(),
		"total":  countQuery(`SELECT COUNT(*) FROM guest_messages`),
	})
}

// handleAdminMessagesUnread is the lightweight reminder probe for the
// admin sidebar/dashboard badge. Admin only.
func handleAdminMessagesUnread(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unread": unreadMessageCount()})
}

// handleAdminMessageByID marks one message read/unread or deletes it:
// POST /api/admin/messages/{id}/read, POST .../unread, DELETE .../{id}.
func handleAdminMessageByID(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/admin/messages/"), "/")
	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	action := ""
	if len(parts) > 1 {
		action = parts[1]
	}
	var res interface{ RowsAffected() (int64, error) }
	var execErr error
	switch {
	case r.Method == http.MethodPost && action == "read":
		res, execErr = db.Exec(
			`UPDATE guest_messages SET is_read = 1, read_at = datetime('now') WHERE id = ?`, id)
	case r.Method == http.MethodPost && action == "unread":
		res, execErr = db.Exec(
			`UPDATE guest_messages SET is_read = 0, read_at = NULL WHERE id = ?`, id)
	case r.Method == http.MethodDelete && action == "":
		res, execErr = db.Exec(`DELETE FROM guest_messages WHERE id = ?`, id)
	default:
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if execErr != nil {
		log.Printf("[messages] admin action id=%d: %v", id, execErr)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if n, err := res.RowsAffected(); err != nil {
		log.Printf("[messages] rows affected id=%d: %v", id, err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	} else if n == 0 {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unread": unreadMessageCount()})
}

// handleAdminMessagesReadAll marks every message read. Admin only.
func handleAdminMessagesReadAll(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	if _, err := db.Exec(
		`UPDATE guest_messages SET is_read = 1, read_at = datetime('now') WHERE is_read = 0`); err != nil {
		log.Printf("[messages] read-all: %v", err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unread": 0})
}
