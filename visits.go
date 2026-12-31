// Site visit logging and admin statistics / cleanup endpoints.
package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

// visitRetentionDays: visit records older than this are pruned automatically
// (and by the manual cleanup endpoint).
const visitRetentionDays = 30

// staticExts: file extensions served as static assets (not page views).
var staticExts = map[string]bool{
	".js": true, ".css": true, ".png": true, ".jpg": true, ".jpeg": true,
	".webp": true, ".gif": true, ".svg": true, ".ico": true,
	".woff": true, ".woff2": true, ".ttf": true, ".map": true,
	".json": true, ".xml": true, ".txt": true,
}

// clientCountry returns the 2-letter country code from Cloudflare's
// CF-IPCountry header, or "" when the request did not come through
// Cloudflare (region unknown). The header is only believed with
// TRUST_PROXY=1 (see trustProxy): a directly reachable origin would
// let any client forge its country in the visit stats.
func clientCountry(r *http.Request) string {
	if !trustProxy() {
		return ""
	}
	c := strings.ToUpper(strings.TrimSpace(r.Header.Get("CF-IPCountry")))
	if len(c) != 2 || c[0] < 'A' || c[0] > 'Z' || c[1] < 'A' || c[1] > 'Z' {
		return ""
	}
	return c
}

// isPageView reports whether this request is a page load (not an API call
// or a static asset). Only page loads are counted as visits.
func isPageView(r *http.Request) bool {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	if i := strings.LastIndex(r.URL.Path, "."); i >= 0 {
		if staticExts[strings.ToLower(r.URL.Path[i:])] {
			return false
		}
	}
	return true
}

// recordVisit logs one page view and prunes records older than the
// retention window. Admin page loads are not counted.
func recordVisit(r *http.Request) {
	if u := authUser(r); u != nil && u.IsAdmin != 0 {
		return
	}
	ip := clientIP(r)
	country := clientCountry(r)
	path := r.URL.Path
	if path == "" {
		path = "/"
	}
	ua := r.UserAgent()
	if len(ua) > 255 {
		ua = ua[:255]
	}
	_, _ = db.Exec(`INSERT INTO visits(ip, country, path, user_agent) VALUES (?, ?, ?, ?)`,
		ip, country, path, ua)
	// Auto-prune records older than the retention window.
	_, _ = db.Exec(`DELETE FROM visits WHERE created_at < datetime('now', '-30 days')`)
}

type visitRow struct {
	IP        string `json:"ip"`
	Country   string `json:"country"`
	Path      string `json:"path"`
	UserAgent string `json:"user_agent"`
	CreatedAt string `json:"created_at"`
}

// handleAdminVisitStats returns visit statistics for the admin dashboard
// (last 30 days): totals, unique visitors, top countries, daily trend and
// the most recent visits.
func handleAdminVisitStats(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	total := countQuery(`SELECT COUNT(*) FROM visits WHERE created_at >= datetime('now', '-30 days')`)
	unique := countQuery(`SELECT COUNT(DISTINCT ip) FROM visits WHERE created_at >= datetime('now', '-30 days')`)
	today := countQuery(`SELECT COUNT(*) FROM visits WHERE date(created_at) = date('now')`)

	type kv struct {
		Key   string `json:"key"`
		Count int64  `json:"count"`
	}
	byCountry := []kv{}
	if rows, err := db.Query(`SELECT COALESCE(NULLIF(country, ''), '??') AS c, COUNT(*) AS n
		FROM visits WHERE created_at >= datetime('now', '-30 days')
		GROUP BY c ORDER BY n DESC LIMIT 10`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var row kv
			if err := rows.Scan(&row.Key, &row.Count); err == nil {
				byCountry = append(byCountry, row)
			}
		}
	}
	byDay := []kv{}
	if rows, err := db.Query(`SELECT date(created_at) AS d, COUNT(*) AS n
		FROM visits WHERE created_at >= datetime('now', '-7 days')
		GROUP BY d ORDER BY d`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var row kv
			if err := rows.Scan(&row.Key, &row.Count); err == nil {
				byDay = append(byDay, row)
			}
		}
	}
	recent := []visitRow{}
	if rows, err := db.Query(`SELECT ip, country, path, user_agent, created_at
		FROM visits ORDER BY id DESC LIMIT 50`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var v visitRow
			if err := rows.Scan(&v.IP, &v.Country, &v.Path, &v.UserAgent, &v.CreatedAt); err == nil {
				recent = append(recent, v)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"total": total, "unique": unique, "today": today,
		"byCountry": byCountry, "byDay": byDay, "recent": recent,
		"retentionDays": visitRetentionDays,
	})
}

// handleAdminStatsClear deletes all visit records (admin only).
func handleAdminStatsClear(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	_, _ = db.Exec(`DELETE FROM visits`)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleAdminCleanup removes stale data: visit records older than the
// retention window, expired login sessions and scrape jobs older than the
// retention window. Returns how many rows were removed from each table.
func handleAdminCleanup(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	deleted := func(res sql.Result, err error) int64 {
		if err != nil {
			return 0
		}
		n, _ := res.RowsAffected()
		return n
	}
	res, err := db.Exec(`DELETE FROM visits WHERE created_at < datetime('now', '-30 days')`)
	visits := deleted(res, err)
	res, err = db.Exec(`DELETE FROM sessions WHERE expires_at < datetime('now')`)
	sessions := deleted(res, err)
	res, err = db.Exec(`DELETE FROM scrape_jobs WHERE created_at < datetime('now', '-30 days')`)
	jobs := deleted(res, err)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "visitsDeleted": visits,
		"sessionsDeleted": sessions, "jobsDeleted": jobs,
	})
}

// ---- Registered-user management (admin) ----

type adminUserRow struct {
	ID               int64  `json:"id"`
	Email            string `json:"email"`
	Name             string `json:"name"`
	TelegramUsername string `json:"telegram_username"`
	IsAdmin          int64  `json:"is_admin"`
	CreatedAt        string `json:"created_at"`
	SubCount         int64  `json:"sub_count"`
}

// derefStr turns a nullable string into "" when nil.
func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// handleAdminUsersList lists registered users with their subscription count.
func handleAdminUsersList(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	users := []adminUserRow{}
	rows, err := db.Query(`SELECT u.id, u.email, u.name, u.telegram_username,
		u.is_admin, u.created_at, COUNT(s.id) AS sub_count
		FROM users u LEFT JOIN subscriptions s ON s.user_id = u.id
		GROUP BY u.id ORDER BY u.created_at DESC`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u adminUserRow
		var name, tg *string
		if err := rows.Scan(&u.ID, &u.Email, &name, &tg, &u.IsAdmin, &u.CreatedAt, &u.SubCount); err == nil {
			u.Name = derefStr(name)
			u.TelegramUsername = derefStr(tg)
			users = append(users, u)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": users, "total": len(users)})
}

type adminSubRow struct {
	ProductID    int64  `json:"product_id"`
	ProductName  string `json:"product_name"`
	ProviderName string `json:"provider_name"`
	PriceMonth   any    `json:"price_month"`
	Stock        string `json:"stock"`
	CreatedAt    string `json:"created_at"`
}

type adminNotifRow struct {
	ProductName string `json:"product_name"`
	Channel     string `json:"channel"`
	Status      string `json:"status"`
	Message     string `json:"message"`
	CreatedAt   string `json:"created_at"`
}

// handleAdminUserDetail returns one user plus what they subscribed to
// (products with provider names) and their recent notification history.
func handleAdminUserDetail(w http.ResponseWriter, r *http.Request) {
	me := requireAdmin(w, r)
	if me == nil {
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	id, err := strconv.ParseInt(strings.TrimSuffix(idStr, "/"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id")
		return
	}
	var u adminUserRow
	var name, tg *string
	err = db.QueryRow(`SELECT u.id, u.email, u.name, u.telegram_username,
		u.is_admin, u.created_at, COUNT(s.id) AS sub_count
		FROM users u LEFT JOIN subscriptions s ON s.user_id = u.id
		WHERE u.id = ? GROUP BY u.id`, id).Scan(
		&u.ID, &u.Email, &name, &tg, &u.IsAdmin, &u.CreatedAt, &u.SubCount)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	u.Name = derefStr(name)
	u.TelegramUsername = derefStr(tg)

	subs := []adminSubRow{}
	if rows, err := db.Query(`SELECT p.id, p.name, pr.name, p.price_month, p.stock, s.created_at
		FROM subscriptions s
		JOIN products p ON p.id = s.product_id
		JOIN providers pr ON pr.id = p.provider_id
		WHERE s.user_id = ? ORDER BY s.created_at DESC`, id); err == nil {
		defer rows.Close()
		for rows.Next() {
			var s adminSubRow
			if err := rows.Scan(&s.ProductID, &s.ProductName, &s.ProviderName, &s.PriceMonth, &s.Stock, &s.CreatedAt); err == nil {
				subs = append(subs, s)
			}
		}
	}
	notifs := []adminNotifRow{}
	if rows, err := db.Query(`SELECT p.name, n.channel, n.status, n.message, n.created_at
		FROM notifications n JOIN products p ON p.id = n.product_id
		WHERE n.user_id = ? ORDER BY n.created_at DESC LIMIT 20`, id); err == nil {
		defer rows.Close()
		for rows.Next() {
			var n adminNotifRow
			var msg *string
			if err := rows.Scan(&n.ProductName, &n.Channel, &n.Status, &msg, &n.CreatedAt); err == nil {
				n.Message = derefStr(msg)
				notifs = append(notifs, n)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": u, "subscriptions": subs, "notifications": notifs,
	})
}

// handleAdminUserDelete deletes a registered user (admin only). The admin
// cannot delete their own account or another admin.
func handleAdminUserDelete(w http.ResponseWriter, r *http.Request) {
	me := requireAdmin(w, r)
	if me == nil {
		return
	}
	idStr := strings.TrimPrefix(r.URL.Path, "/api/admin/users/")
	id, err := strconv.ParseInt(strings.TrimSuffix(idStr, "/"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_id")
		return
	}
	if id == me.ID {
		writeErr(w, http.StatusBadRequest, "cannot_delete_self")
		return
	}
	var isAdmin int64
	if err := db.QueryRow(`SELECT is_admin FROM users WHERE id = ?`, id).Scan(&isAdmin); err != nil {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if isAdmin != 0 {
		writeErr(w, http.StatusForbidden, "cannot_delete_admin")
		return
	}
	_, _ = db.Exec(`DELETE FROM users WHERE id = ?`, id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
