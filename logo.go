package main

// Provider logo localization: remote logo URLs break in the browser
// when the merchant hotlink-protects them (RackNerd's favicon on
// my.racknerd.com returns 403 with a foreign Referer, so cards fell
// back to the initial letter). Instead the server downloads each
// provider's logo once — existing logo_url first, then the homepage
// (og:image / twitter:image / apple-touch-icon / favicon /
// img[src*=logo] via extractProviderLogo), then /favicon.ico —
// stores it under <data>/logos/<slug>.<ext> and points logo_url at
// the local /logos/ path. Providers whose logo cannot be fetched
// keep whatever they had; the frontend shows the initial letter.

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
)

func providerLogoDir() string {
	dir := filepath.Dir(dbFilePath)
	if dir == "" || dir == "." {
		dir = "data"
	}
	return filepath.Join(dir, "logos")
}

// handleProviderLogo serves a localized logo from <data>/logos/.
// The stored bytes are re-validated on every serve: extension,
// magic bytes and Content-Type must agree, and a scriptable SVG is
// refused — a legacy/hostile file in the logo dir must not become
// same-origin HTML/JS (audit #5).
func handleProviderLogo(w http.ResponseWriter, r *http.Request) {
	name := path.Base(r.URL.Path)
	if name == "" || name == "." || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(path.Ext(name))
	if _, ok := logoContentTypeByExt[ext]; !ok {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(providerLogoDir(), name)
	data, err := os.ReadFile(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	detectedExt, contentType, ok := detectLogoType(data)
	if !ok || (detectedExt != ext && !(detectedExt == ".jpg" && ext == ".jpeg")) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	_, _ = w.Write(data)
}

var logoContentTypeByExt = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
	".ico":  "image/x-icon",
	".avif": "image/avif",
}

// detectLogoType identifies an image by magic bytes only — never by
// the server's claimed Content-Type or the URL extension. HTML error
// pages served as image/png are rejected; a real PNG served as
// octet-stream is accepted as .png.
func detectLogoType(data []byte) (ext, contentType string, ok bool) {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte("\x89PNG\r\n\x1a\n")):
		return ".png", "image/png", true
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return ".jpg", "image/jpeg", true
	case len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return ".gif", "image/gif", true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return ".webp", "image/webp", true
	case len(data) >= 4 && bytes.Equal(data[:4], []byte{0, 0, 1, 0}):
		return ".ico", "image/x-icon", true
	case len(data) >= 12 && string(data[4:8]) == "ftyp" &&
		(string(data[8:12]) == "avif" || string(data[8:12]) == "avis" || string(data[8:12]) == "mif1"):
		return ".avif", "image/avif", true
	case isSafeSVG(data):
		return ".svg", "image/svg+xml", true
	default:
		return "", "", false
	}
}

// isSafeSVG accepts only well-formed SVG with an <svg> root and no
// scriptable content: no <script>/<foreignObject>/embedding elements,
// no on* event attributes, no javascript:/data:text hrefs, no
// external-resource style imports, no entity declarations.
func isSafeSVG(data []byte) bool {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '<' {
		return false
	}
	lower := strings.ToLower(string(trimmed))
	if strings.Contains(lower, "<!entity") || strings.Contains(lower, "<script") {
		return false
	}
	dec := xml.NewDecoder(bytes.NewReader(trimmed))
	dec.Strict = false
	seenRoot := false
	for {
		tok, err := dec.Token()
		if err != nil {
			// io.EOF after a complete root is the only clean exit.
			return seenRoot && err == io.EOF
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if !seenRoot {
				if name != "svg" {
					return false
				}
				seenRoot = true
				continue
			}
			switch name {
			case "script", "foreignobject", "iframe", "object", "embed", "link", "meta", "base", "form", "audio", "video":
				return false
			}
			for _, attr := range t.Attr {
				an := strings.ToLower(attr.Name.Local)
				av := strings.ToLower(strings.TrimSpace(attr.Value))
				if strings.HasPrefix(an, "on") {
					return false
				}
				if (an == "href" || an == "src") &&
					(strings.HasPrefix(av, "javascript:") || strings.HasPrefix(av, "data:text") || strings.HasPrefix(av, "vbscript:")) {
					return false
				}
				if an == "style" && (strings.Contains(av, "expression(") || strings.Contains(av, "javascript:") || strings.Contains(av, "url(")) {
					return false
				}
			}
		case xml.CharData:
			// <style> bodies arrive as char data; block imports.
			text := strings.ToLower(string(t))
			if strings.Contains(text, "@import") || strings.Contains(text, "expression(") {
				return false
			}
		}
	}
}

// downloadLogo fetches one candidate image URL through the egress
// rotation (guarded direct first / exits per strategy), so logos
// neither bypass the configured exits nor reach private addresses.
// It returns bytes+extension only for a real image of sane size,
// identified by magic bytes; HTML error pages (hotlink 403s),
// scriptable SVGs and tracking pixels are rejected.
func downloadLogo(rawURL, referer string) ([]byte, string, error) {
	safeURL, ok := safeHTTPURL(rawURL)
	if !ok {
		return nil, "", fmt.Errorf("invalid logo url")
	}
	var lastErr error
	for _, attempt := range egressAttempts(false) {
		data, ext, err := downloadLogoWithClient(attempt.client, safeURL, referer)
		if err == nil {
			return data, ext, nil
		}
		if isSSRFBlockedError(err) {
			return nil, "", err
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no egress attempt available")
	}
	return nil, "", lastErr
}

func downloadLogoWithClient(client *http.Client, safeURL, referer string) ([]byte, string, error) {
	wrapped, mode := wrapClientForFetch(client)
	if err := validateFetchURL(safeURL, mode); err != nil {
		return nil, "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, safeURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("invalid logo url")
	}
	req.Header.Set("User-Agent", scraperUA)
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/svg+xml,image/*,*/*;q=0.8")
	if safeRef, ok := safeHTTPURL(referer); ok {
		req.Header.Set("Referer", safeRef)
	}
	resp, err := wrapped.Do(req)
	if err != nil {
		if isSSRFBlockedError(err) {
			return nil, "", errBlockedPrivateAddress
		}
		return nil, "", errors.New(redactErrorText(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	const maxLogoBytes = 512 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxLogoBytes+1))
	if err != nil {
		return nil, "", errors.New(redactErrorText(err))
	}
	if len(data) > maxLogoBytes {
		return nil, "", fmt.Errorf("logo too large (%d bytes)", len(data))
	}
	if len(data) < 100 {
		return nil, "", fmt.Errorf("logo too small (%d bytes)", len(data))
	}
	ext, _, ok := detectLogoType(data)
	if !ok {
		return nil, "", fmt.Errorf("not a recognized image")
	}
	return data, ext, nil
}

// logoCandidates lists image URLs to try for a provider, best first.
func logoCandidates(website, currentLogo string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(u string) {
		if safe, ok := safeHTTPURL(u); ok && !seen[safe] {
			seen[safe] = true
			out = append(out, safe)
		}
	}
	add(currentLogo)
	if safeSite, ok := safeHTTPURL(website); ok {
		website = safeSite
		if html, finalURL, err := fetchHTMLNoBrowser(website, 20*time.Second); err == nil {
			if doc, derr := goquery.NewDocumentFromReader(strings.NewReader(html)); derr == nil {
				if logo := extractProviderLogo(doc, finalURL); logo != nil {
					add(*logo)
				}
			}
		}
		if u, err := url.Parse(website); err == nil && u.Host != "" {
			add(u.Scheme + "://" + u.Host + "/favicon.ico")
			// WHMCS storefronts live on my./client. subdomains whose
			// favicon is hotlink-protected; the main site's is not.
			host := u.Hostname()
			for _, prefix := range []string{"my.", "client.", "billing.", "clients."} {
				if strings.HasPrefix(host, prefix) {
					main := strings.TrimPrefix(host, prefix)
					add(u.Scheme + "://" + main + "/favicon.ico")
					add(u.Scheme + "://www." + main + "/favicon.ico")
				}
			}
		}
	}
	return out
}

// ensureProviderLogos localizes every provider logo that is not
// already a local file. Safe to run repeatedly (startup + daily);
// providers already localized are skipped without network traffic.

// detectPaymentMethods scans a provider site for payment keywords.
// Only fills when payment_methods is empty (never overwrites manual).
var paymentKeywords = []struct {
	name string
	keys []string
}{
	{"PayPal", []string{"paypal"}},
	{"支付宝", []string{"alipay", "支付宝"}},
	{"微信", []string{"wechat pay", "wechatpay", "微信支付"}},
	{"Visa", []string{"visa"}},
	{"Mastercard", []string{"mastercard", "master card"}},
	{"USDT", []string{"usdt", "tether"}},
	{"银联", []string{"unionpay", "银联"}},
}

func detectPaymentMethods(providerID int64, website string) {
	if website == "" {
		return
	}
	var pay, company, telegram, contactEmail, refund *string
	var desc string
	var founded *int64
	_ = db.QueryRow(`SELECT payment_methods, COALESCE(description,''), company, founded, telegram, contact_email, refund_policy
		FROM providers WHERE id = ?`, providerID).Scan(&pay, &desc, &company, &founded, &telegram, &contactEmail, &refund)
	empty := func(p *string) bool { return p == nil || strings.TrimSpace(*p) == "" }
	needPay, needDesc := empty(pay), strings.TrimSpace(desc) == ""
	needTG, needEmail, needRefund := empty(telegram), empty(contactEmail), empty(refund)
	needFounded := founded == nil || *founded == 0
	if !needPay && !needDesc && !needTG && !needEmail && !needRefund && !needFounded {
		return
	}
	page, _, err := fetchHTML(website, 20*time.Second)
	if err != nil || page == "" {
		return
	}
	lower := strings.ToLower(page)
	if needPay {
		var found []string
		for _, pk := range paymentKeywords {
			for _, k := range pk.keys {
				if strings.Contains(lower, k) {
					found = append(found, pk.name)
					break
				}
			}
		}
		if len(found) > 0 {
			_, _ = db.Exec(`UPDATE providers SET payment_methods = ? WHERE id = ? AND COALESCE(payment_methods,'') = ''`,
				strings.Join(found, " "), providerID)
			log.Printf("[payment] provider %d detected %s", providerID, strings.Join(found, " "))
		}
	}
	if needDesc {
		if d := metaDescription(page); d != "" {
			_, _ = db.Exec(`UPDATE providers SET description = ? WHERE id = ? AND COALESCE(description,'') = ''`, d, providerID)
		}
	}
	if needTG {
		if m := tgLinkRe.FindStringSubmatch(page); m != nil {
			_, _ = db.Exec(`UPDATE providers SET telegram = ? WHERE id = ? AND COALESCE(telegram,'') = ''`, "@"+m[1], providerID)
		}
	}
	if needEmail {
		if m := mailtoRe.FindStringSubmatch(page); m != nil {
			_, _ = db.Exec(`UPDATE providers SET contact_email = ? WHERE id = ? AND COALESCE(contact_email,'') = ''`, m[1], providerID)
		}
	}
	if needFounded {
		if m := foundedRe.FindStringSubmatch(page); m != nil {
			if y, err := strconv.Atoi(m[1]); err == nil && y >= 1990 && y <= time.Now().Year() {
				_, _ = db.Exec(`UPDATE providers SET founded = ? WHERE id = ? AND COALESCE(founded,0) = 0`, y, providerID)
			}
		}
	}
	if needRefund {
		for _, kw := range []string{"money-back", "money back", "refund policy", "退款"} {
			if strings.Contains(lower, kw) {
				_, _ = db.Exec(`UPDATE providers SET refund_policy = ? WHERE id = ? AND COALESCE(refund_policy,'') = ''`,
					"官网有退款政策（自动识别，详见官网）", providerID)
				break
			}
		}
	}
}

var (
	tgLinkRe  = regexp.MustCompile(`(?i)(?:t\.me|telegram\.me)/([A-Za-z0-9_]{4,})`)
	mailtoRe  = regexp.MustCompile(`(?i)mailto:([A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,})`)
	foundedRe = regexp.MustCompile(`(?i)(?:since|founded in|established in|©|copyright)\s*(20[0-2][0-9]|19[9][0-9])`)
)

var metaDescRe = regexp.MustCompile(`(?is)<meta[^>]+(?:name|property)=["'](?:description|og:description)["'][^>]*content=["']([^"']+)["']|<meta[^>]+content=["']([^"']+)["'][^>]*(?:name|property)=["'](?:description|og:description)["']`)

func metaDescription(page string) string {
	m := metaDescRe.FindStringSubmatch(page)
	if m == nil {
		return ""
	}
	d := m[1]
	if d == "" {
		d = m[2]
	}
	d = strings.TrimSpace(html.UnescapeString(d))
	if len([]rune(d)) > 200 {
		d = string([]rune(d)[:200])
	}
	return d
}

func ensureProviderLogos() {
	rows, err := db.Query(`SELECT id, slug, COALESCE(website,''), COALESCE(logo_url,'') FROM providers`)
	if err != nil {
		return
	}
	type prov struct {
		id             int64
		slug, site, lg string
	}
	var provs []prov
	for rows.Next() {
		var p prov
		if rows.Scan(&p.id, &p.slug, &p.site, &p.lg) == nil {
			provs = append(provs, p)
		}
	}
	rows.Close()
	dir := providerLogoDir()
	for _, p := range provs {
		detectPaymentMethods(p.id, p.site)
		if strings.HasPrefix(p.lg, "/logos/") {
			if _, err := os.Stat(filepath.Join(dir, path.Base(p.lg))); err == nil {
				continue
			}
		}
		if p.site == "" && p.lg == "" {
			continue
		}
		done := false
		for _, cand := range logoCandidates(p.site, p.lg) {
			data, ext, err := downloadLogo(cand, p.site)
			if err != nil {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				break
			}
			name := p.slug + ext
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				break
			}
			if _, err := db.Exec(`UPDATE providers SET logo_url=? WHERE id=?`, "/logos/"+name, p.id); err == nil {
				log.Printf("[logo] %s localized from %s -> /logos/%s", p.slug, redactErrorText(errors.New(cand)), name)
				done = true
			}
			break
		}
		if !done {
			log.Printf("[logo] %s: no fetchable logo, keeping %q (initial-letter fallback)", p.slug, p.lg)
		}
	}
}

// --- promo link logos ---
var promoLogoTried sync.Map

func promoLogoBase(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	var b strings.Builder
	for _, r := range host {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return "promo-" + strings.Trim(b.String(), "-")
}

// promoLogoURL returns the localized logo path if already fetched;
// otherwise kicks off a one-time background fetch and returns "".
func promoLogoURL(rawURL string) string {
	base := promoLogoBase(rawURL)
	if base == "" {
		return ""
	}
	dir := providerLogoDir()
	for _, ext := range []string{".png", ".jpg", ".webp", ".svg", ".ico", ".gif", ".avif"} {
		if _, err := os.Stat(filepath.Join(dir, base+ext)); err == nil {
			return "/logos/" + base + ext
		}
	}
	if _, loaded := promoLogoTried.LoadOrStore(base, true); !loaded {
		go fetchPromoLogo(rawURL, base)
	}
	return ""
}

func fetchPromoLogo(rawURL, base string) {
	for _, cand := range logoCandidates(rawURL, "") {
		data, ext, err := downloadLogo(cand, rawURL)
		if err != nil {
			continue
		}
		dir := providerLogoDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return
		}
		if err := os.WriteFile(filepath.Join(dir, base+ext), data, 0o644); err == nil {
			log.Printf("[logo] promo %s localized -> /logos/%s%s", redactErrorText(errors.New(rawURL)), base, ext)
		}
		return
	}
	log.Printf("[logo] promo %s: no fetchable logo (initial-letter fallback)", redactErrorText(errors.New(rawURL)))
}

func ensurePromoLogos() {
	for _, it := range promoLinks() {
		_ = promoLogoURL(it.URL)
	}
}
