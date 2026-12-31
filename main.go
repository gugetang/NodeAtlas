// NodeAtlas — Go backend.
// VPS deals directory with provider scraping, real-time stock monitoring and
// restock alerts. Single service: HTTP API + static SPA + stock monitor loop.
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// startedAt is the process start time (for uptime in system info).
var startedAt = time.Now()

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadDotEnv parses a .env file in the working directory (KEY=VALUE lines,
// # comments, optional quotes, optional `export ` prefix) and sets each key
// only when it is not already present in the process environment — real env
// vars (e.g. from docker-compose `environment:`) always win.
func loadDotEnv(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(line[7:])
		}
		i := strings.Index(line, "=")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		if key == "" {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}

func bootstrapAdmin() {
	var adminCount int64
	_ = db.QueryRow(`SELECT COUNT(*) FROM users WHERE is_admin = 1`).Scan(&adminCount)
	if adminCount > 0 {
		return
	}
	email := strings.ToLower(os.Getenv("ADMIN_EMAIL"))
	if email == "" {
		email = "admin"
	}
	pass := os.Getenv("ADMIN_PASSWORD")
	if pass == "" {
		pass = "admin"
	}
	var exists int
	if err := db.QueryRow(`SELECT id FROM users WHERE email = ?`, email).Scan(&exists); err == nil {
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), 10)
	if err != nil {
		return
	}
	// The bootstrapped admin is the site owner: always verified, so the
	// owner can never be locked out by the email-verification requirement.
	_, _ = db.Exec(`INSERT INTO users(email, password_hash, name, is_admin, email_verified) VALUES (?, ?, 'Admin', 1, 1)`,
		email, string(hash))
	log.Printf("[bootstrap] admin account created: %s", email)
}

func main() {
	loadDotEnv(".env")
	port := 9999
	if v := os.Getenv("PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			port = p
		}
	}
	host := getEnv("HOST", "0.0.0.0")
	dbPath := getEnv("DB_PATH", filepath.Join("data", "nodeatlas.db"))

	if err := openDB(dbPath); err != nil {
		log.Fatalf("open db: %v", err)
	}
	providers, products, skipped := seed()
	if skipped {
		log.Printf("[seed] catalog already present")
	} else {
		log.Printf("[seed] seeded %d providers, %d products", providers, products)
	}
	// One-time: append the 5 placeholder nav tags to a stored nav list
	// that predates them (fresh installs already get them as defaults).
	ensureDefaultNavTags()
	// Known providers get their initial scrape config (soutarmc excludes
	// /vps-hosting/; RackNerd/DMIT get their entry URL recorded).
	seedScrapeConfigs()
	bootstrapAdmin()
	seedExitProxiesFromEnv()
	go stockLoop()
	log.Printf("[stock] recheck every %ds (min 60s)", stockCheckIntervalSeconds())
	go fastStockLoop()
	go notifyRetryLoop()
	go dailyMaintenanceLoop()
	go cookieRefreshLoop()
	go letStreamLoop()
	go ensureProviderLogos()
	go ensurePromoLogos()
	log.Printf("[stock] WHMCS fast lane every %ds (min 15s), RackNerd specials discovery every 10 cycles", fastStockIntervalSeconds())

	mux := http.NewServeMux()
	registerRoutes(mux)

	addr := host + ":" + strconv.Itoa(port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
	}
	log.Printf("[server] NodeAtlas listening on http://%s", addr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatalf("listen: %v", err)
	}
}

func registerRoutes(mux *http.ServeMux) {
	// Public.
	mux.HandleFunc("/logos/", method("GET", handleProviderLogo))
	mux.HandleFunc("/api/config", method("GET", handleConfig))
	mux.HandleFunc("/api/stats", method("GET", handleStats))
	mux.HandleFunc("/api/nav-tags", method("GET", handleNavTags))
	mux.HandleFunc("/api/footer-contact", method("GET", handleFooterContact))
	mux.HandleFunc("/api/home", method("GET", handleHome))
	mux.HandleFunc("/api/stock-events", method("GET", handleStockEvents))
	mux.HandleFunc("/api/ingest/let", method("POST", handleIngestLET))
	mux.HandleFunc("/api/ingest/webhook", method("POST", handleIngestWebhook))
	mux.HandleFunc("/api/products", method("GET", handleProducts))
	mux.HandleFunc("/api/filters", method("GET", handleFilters))
	mux.HandleFunc("/api/search/suggest", method("GET", handleSearchSuggest))
	mux.HandleFunc("/api/products/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/click") && r.Method == http.MethodPost {
			handleProductClick(w, r)
			return
		}
		if r.Method == http.MethodGet {
			handleProductDetail(w, r)
			return
		}
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
	})
	mux.HandleFunc("/api/providers", method("GET", handleProviders))
	mux.HandleFunc("/api/providers/", method("GET", handleProviderDetail))

	// Auth.
	mux.HandleFunc("/api/auth/register", method("POST", handleRegister))
	mux.HandleFunc("/api/auth/verify-email", method("POST", handleVerifyEmail))
	mux.HandleFunc("/api/auth/resend-verification", method("POST", handleResendVerification))
	mux.HandleFunc("/api/auth/login", method("POST", handleLogin))
	mux.HandleFunc("/api/auth/forgot/code", method("POST", handleForgotCode))
	mux.HandleFunc("/api/auth/forgot/reset", method("POST", handleForgotReset))
	mux.HandleFunc("/api/auth/google", method("POST", handleGoogleAuth))
	mux.HandleFunc("/api/auth/telegram/start", method("POST", handleTelegramLoginStart))
	mux.HandleFunc("/api/auth/telegram/confirm", method("POST", handleTelegramLoginConfirm))
	mux.HandleFunc("/api/auth/logout", method("POST", handleLogout))
	mux.HandleFunc("/api/auth/me", method("GET", handleMe))

	// Account / subscriptions.
	mux.HandleFunc("/api/account", method("PUT", handleAccountUpdate))
	mux.HandleFunc("/api/account/email/code", method("POST", handleAccountEmailCode))
	mux.HandleFunc("/api/account/password/code", method("POST", handleAccountPasswordCode))
	mux.HandleFunc("/api/account/bindings", method("GET", handleBindingsStatus))
	mux.HandleFunc("/api/account/bind/code", method("POST", handleBindCode))
	mux.HandleFunc("/api/account/bind/google", method("POST", handleBindGoogle))
	mux.HandleFunc("/api/account/unbind/google", method("POST", handleUnbindGoogle))
	mux.HandleFunc("/api/account/bind/telegram/start", method("POST", handleBindTelegramStart))
	mux.HandleFunc("/api/account/bind/telegram/confirm", method("POST", handleBindTelegramConfirm))
	mux.HandleFunc("/api/account/unbind/telegram", method("POST", handleUnbindTelegram))
	mux.HandleFunc("/api/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleSubscriptionsList(w, r)
		case http.MethodPost:
			handleSubscriptionCreate(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/subscriptions/", method("DELETE", handleSubscriptionDelete))
	mux.HandleFunc("/api/guest-subscriptions", method("POST", handleGuestSubscriptionCreate))
	mux.HandleFunc("/api/messages", method("POST", handleGuestMessageCreate))
	mux.HandleFunc("/api/notifications", method("GET", handleNotifications))

	// Admin.
	mux.HandleFunc("/api/admin/settings", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminSettingsGet(w, r)
		case http.MethodPut:
			handleAdminSettingsPut(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/password", method("POST", handleChangePassword))
	mux.HandleFunc("/api/account/password", method("POST", handleChangePassword))
	mux.HandleFunc("/api/admin/backup", method("GET", handleAdminBackup))
	mux.HandleFunc("/api/admin/stats", method("GET", handleAdminVisitStats))
	mux.HandleFunc("/api/admin/stats/clear", method("POST", handleAdminStatsClear))
	mux.HandleFunc("/api/admin/cleanup", method("POST", handleAdminCleanup))
	mux.HandleFunc("/api/admin/users", method("GET", handleAdminUsersList))
	mux.HandleFunc("/api/admin/users/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminUserDetail(w, r)
		case http.MethodDelete:
			handleAdminUserDelete(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/restore", method("POST", handleAdminRestore))
	mux.HandleFunc("/api/admin/system-info", method("GET", handleAdminSystemInfo))
	mux.HandleFunc("/api/admin/nav-tags", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminNavTagsGet(w, r)
		case http.MethodPut:
			handleAdminNavTagsPut(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/tags", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminTagsGet(w, r)
		case http.MethodPost:
			handleAdminTagCreate(w, r)
		case http.MethodPut:
			handleAdminTagRename(w, r)
		case http.MethodDelete:
			handleAdminTagDelete(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/provider-templates", method("GET", handleAdminProviderTemplates))
	mux.HandleFunc("/api/admin/providers/from-template", method("POST", handleAdminProviderFromTemplate))
	mux.HandleFunc("/api/admin/products/from-url", method("POST", handleAdminProductFromURL))
	mux.HandleFunc("/api/admin/providers", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminProvidersList(w, r)
		case http.MethodPost:
			handleAdminProviderCreate(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/providers/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/scrape-config") {
			handleAdminProviderScrapeConfig(w, r)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/scrape-test") {
			handleAdminProviderScrapeTest(w, r)
			return
		}
		switch r.Method {
		case http.MethodPut:
			handleAdminProviderUpdate(w, r)
		case http.MethodDelete:
			handleAdminProviderDelete(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/products", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminProductsList(w, r)
		case http.MethodPost:
			handleAdminProductCreate(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/products/", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			handleAdminProductUpdate(w, r)
		case http.MethodDelete:
			handleAdminProductDelete(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/scrape", method("POST", handleAdminScrape))
	mux.HandleFunc("/api/admin/scrape/apply", method("POST", handleAdminScrapeApply))
	mux.HandleFunc("/api/admin/scrape-jobs", method("GET", handleAdminScrapeJobs))
	mux.HandleFunc("/api/admin/scrape-rules", handleAdminScrapeRules)
	mux.HandleFunc("/api/admin/scrape-library", method("GET", handleAdminScrapeLibrary))
	mux.HandleFunc("/api/admin/scrape-rules/", handleAdminScrapeRuleByID)
	mux.HandleFunc("/api/admin/stock-check", method("POST", handleAdminStockCheck))
	mux.HandleFunc("/api/rule-subscriptions", handleRuleSubscriptions)
	mux.HandleFunc("/api/rule-subscriptions/", method("DELETE", handleRuleSubscriptionDelete))
	mux.HandleFunc("/api/admin/probe-history", method("GET", handleAdminProbeHistory))
	mux.HandleFunc("/api/admin/cleanup-garbage", method("POST", handleAdminCleanupGarbage))
	mux.HandleFunc("/api/admin/messages", method("GET", handleAdminMessagesList))
	mux.HandleFunc("/api/admin/messages/unread", method("GET", handleAdminMessagesUnread))
	mux.HandleFunc("/api/admin/messages/read-all", method("POST", handleAdminMessagesReadAll))
	mux.HandleFunc("/api/admin/messages/", handleAdminMessageByID)
	mux.HandleFunc("/api/admin/exits", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminExitsList(w, r)
		case http.MethodPost:
			handleAdminExitCreate(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/exits/", handleAdminExitByID)
	mux.HandleFunc("/api/admin/cookies", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminCookiesList(w, r)
		case http.MethodPost:
			handleAdminCookieCreate(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/cookies/", handleAdminCookieByID)
	mux.HandleFunc("/api/admin/browser-sessions", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			handleAdminBrowserSessionsList(w, r)
		case http.MethodPost:
			handleAdminBrowserSessionCreate(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
		}
	})
	mux.HandleFunc("/api/admin/browser-sessions/", handleAdminBrowserSessionByID)

	// Static SPA + fallback (clean-path routing, e.g. /cooperation).
	mux.HandleFunc("/", serveSPA)
}

// method wraps a handler with a method check.
func method(m string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != m {
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed")
			return
		}
		h(w, r)
	}
}

// serveSPA serves files from public/ and falls back to index.html for any
// non-/api/ path, so clean-path routes (/cooperation, /product/1, ...)
// survive a direct visit or refresh. Missing static assets (known file
// extensions) 404 instead of returning HTML. Page loads are counted as
// site visits (static assets are not).
func serveSPA(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeErr(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method == http.MethodGet && isPageView(r) {
		recordVisit(r)
	}
	publicDir := "public"
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	full := filepath.Join(publicDir, filepath.Clean("/"+path))
	if info, err := os.Stat(full); err == nil && !info.IsDir() {
		// HTML must never be cached: it pins the app.js/style.css version,
		// a cached copy keeps loading stale assets after a deploy/restore.
		if strings.HasSuffix(strings.ToLower(path), ".html") {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		http.ServeFile(w, r, full)
		return
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".js", ".css", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".json", ".txt", ".xml", ".webp", ".woff", ".woff2":
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, filepath.Join(publicDir, "index.html"))
}
