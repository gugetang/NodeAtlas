package main

// Non-order links (Lang 2027-01-02): BGP/ASN lookup, Looking
// Glass, speedtest/status pages and whois/IP-lookup links are
// network evidence in a deal post, not a purchase entry point.
// Cloudnium's buy_url was captured as bgp.tools/as/25846, so the
// probe hit an ASN page, got blocked and reminded the admin to
// verify a domain that can never fix the product probe. Such
// links are never a probe target, never get a merchant browser
// session and never fire a blocked reminder. The LET extractor
// applies the same rule when picking the buy link; this side is
// the backstop for anything already stored or pushed by others.

import (
	"log"
	"net/url"
	"regexp"
	"strings"
)

var nonOrderHosts = []string{
	"bgp.tools", "bgp.he.net", "peeringdb.com", "whois.com",
	"who.is", "ipinfo.io", "ip-api.com", "whatismyip.com",
	"whatismyipaddress.com", "speedtest.net", "fast.com",
	"downforeveryoneorjustme.com", "isitdownrightnow.com",
}

var nonOrderHostLabels = map[string]bool{
	"lg": true, "lookingglass": true, "looking-glass": true,
	"speedtest": true, "status": true,
	"uptime": true, "whois": true, "bgp": true, "asn": true,
	"traceroute": true,
}

var (
	asnPathRe      = regexp.MustCompile(`(?i)/(as|asn)/\d+`)
	nonOrderPathRe = regexp.MustCompile(`(?i)looking[-_ ]?glass|speed[-_ ]?test|/whois|/lg(/|$)|/status(/|$)|network[-_ ]?status`)
)

// isNonOrderURL reports whether rawURL is a BGP/LG/speedtest/
// status/whois style link. A link carrying a clear order signal
// (cart/checkout/pid=/aff) is never excluded.
func isNonOrderURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" {
		return false
	}
	hay := strings.ToLower(rawURL)
	for _, kw := range []string{"cart.php", "checkout", "pid=", "aff.php", "aff=", "add&pid"} {
		if strings.Contains(hay, kw) {
			return false
		}
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range nonOrderHosts {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	for _, label := range strings.Split(host, ".") {
		if nonOrderHostLabels[label] {
			return true
		}
	}
	return asnPathRe.MatchString(u.Path) || nonOrderPathRe.MatchString(u.Path)
}

// cleanupNonOrderLinks clears stored non-order buy links and
// deletes browser sessions auto-created for such domains, so a
// wrong capture (Cloudnium/bgp.tools) stops probing, reminding
// and showing in the session list. Idempotent; runs at startup.
// Returns (products cleared, sessions deleted).
func cleanupNonOrderLinks() (int, int) {
	if db == nil {
		return 0, 0
	}
	cleared := 0
	rows, err := db.Query(`SELECT id, COALESCE(buy_url, '') FROM products WHERE COALESCE(buy_url, '') != ''`)
	if err == nil {
		var ids []int64
		for rows.Next() {
			var id int64
			var buy string
			if err := rows.Scan(&id, &buy); err == nil && isNonOrderURL(buy) {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, id := range ids {
			if _, err := db.Exec(`UPDATE products SET buy_url = NULL WHERE id = ?`, id); err == nil {
				cleared++
			}
		}
	}
	// Provider websites captured from a non-order buy link.
	if prows, err := db.Query(`SELECT id, COALESCE(website, '') FROM providers WHERE COALESCE(website, '') != ''`); err == nil {
		var ids []int64
		for prows.Next() {
			var id int64
			var ws string
			if err := prows.Scan(&id, &ws); err == nil && isNonOrderURL(ws) {
				ids = append(ids, id)
			}
		}
		prows.Close()
		for _, id := range ids {
			_, _ = db.Exec(`UPDATE providers SET website = NULL WHERE id = ?`, id)
		}
	}
	deleted := 0
	for _, s := range listBrowserSessions() {
		if isNonOrderURL("https://"+s.Host+"/") || isNonOrderURL(s.LoginURL) || isNonOrderURL(s.ProbeURL) {
			if _, err := db.Exec(`DELETE FROM browser_sessions WHERE id = ?`, s.ID); err == nil {
				deleted++
			}
		}
	}
	if cleared > 0 || deleted > 0 {
		log.Printf("non-order link cleanup: cleared buy_url on %d products, deleted %d browser sessions", cleared, deleted)
	}
	return cleared, deleted
}
