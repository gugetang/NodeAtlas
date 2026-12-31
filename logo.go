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
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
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
// Content is sniffed (never trusted from the filename alone) and
// served with nosniff + a sandbox CSP so a disguised HTML/SVG-script
// upload cannot execute same-origin.
func handleProviderLogo(w http.ResponseWriter, r *http.Request) {
	name := path.Base(r.URL.Path)
	if name == "" || name == "." || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	ext := strings.ToLower(path.Ext(name))
	if _, ok := logoExtByExt[ext]; !ok {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(providerLogoDir(), name)
	data, err := os.ReadFile(full)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sniffed, ok := sniffLogoExt(data)
	if !ok || sniffed != ext {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", logoExtByExt[ext])
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "public, max-age=604800")
	_, _ = w.Write(data)
}

var logoExtByExt = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".svg": "image/svg+xml", ".ico": "image/x-icon",
	".avif": "image/avif",
}

// sniffLogoExt identifies an image by magic bytes / structure only —
// the remote Content-Type is never trusted. SVG must look like SVG
// and carry no script/event-handler/javascript: payload.
func sniffLogoExt(data []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return ".png", true
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return ".jpg", true
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return ".gif", true
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return ".webp", true
	case bytes.HasPrefix(data, []byte{0, 0, 1, 0}), bytes.HasPrefix(data, []byte{0, 0, 2, 0}):
		return ".ico", true
	case len(data) >= 12 && string(data[4:8]) == "ftyp" &&
		(string(data[8:12]) == "avif" || string(data[8:12]) == "avis"):
		return ".avif", true
	}
	head := bytes.ToLower(data[:min(len(data), 4096)])
	trimmed := bytes.TrimSpace(head)
	if bytes.HasPrefix(trimmed, []byte("<svg")) || bytes.HasPrefix(trimmed, []byte("<?xml")) {
		full := bytes.ToLower(data)
		if !bytes.Contains(full, []byte("<svg")) {
			return "", false
		}
		for _, bad := range [][]byte{
			[]byte("<script"), []byte("javascript:"), []byte("<foreignobject"),
			[]byte("onload="), []byte("onerror="), []byte("onclick="),
			[]byte("<iframe"), []byte("<a "), []byte("xlink:href=\"http"),
		} {
			if bytes.Contains(full, bad) {
				return "", false
			}
		}
		return ".svg", true
	}
	return "", false
}

var logoExtByType = map[string]string{
	"image/png":                ".png",
	"image/jpeg":               ".jpg",
	"image/gif":                ".gif",
	"image/webp":               ".webp",
	"image/svg+xml":            ".svg",
	"image/x-icon":             ".ico",
	"image/vnd.microsoft.icon": ".ico",
	"image/avif":               ".avif",
}

// downloadLogo fetches one candidate image URL through the shared
// SSRF-safe client (DNS + redirect private-IP checks). It returns
// bytes+extension only for a real image (magic-byte sniffed, remote
// Content-Type ignored) of sane size.
func downloadLogo(rawURL, referer string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, _, err := validatePublicFetchURL(ctx, rawURL); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", scraperUA)
	req.Header.Set("Accept", "image/avif,image/webp,image/png,image/svg+xml,image/*,*/*;q=0.8")
	if referer != "" {
		if _, err := validateFetchURL(referer); err == nil {
			req.Header.Set("Referer", referer)
		}
	}
	client := safeHTTPClient()
	c := *client
	c.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) >= maxFetchRedirects {
			return fmt.Errorf("too many redirects fetching logo")
		}
		if _, _, err := validatePublicFetchURL(r.Context(), r.URL.String()); err != nil {
			return err
		}
		return nil
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (512<<10)+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > 512<<10 {
		return nil, "", fmt.Errorf("logo too large (%d bytes)", len(data))
	}
	if len(data) < 100 {
		return nil, "", fmt.Errorf("logo too small (%d bytes)", len(data))
	}
	ext, ok := sniffLogoExt(data)
	if !ok {
		return nil, "", fmt.Errorf("not an image (sniffed %s)", http.DetectContentType(data))
	}
	return data, ext, nil
}

// logoCandidates lists image URLs to try for a provider, best first.
func logoCandidates(website, currentLogo string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u != "" && !seen[u] && !strings.HasPrefix(u, "/logos/") {
			seen[u] = true
			out = append(out, u)
		}
	}
	add(currentLogo)
	if website != "" {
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
			name := promoLogoBase("https://"+p.slug+".invalid") + ext
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				break
			}
			if _, err := db.Exec(`UPDATE providers SET logo_url=? WHERE id=?`, "/logos/"+name, p.id); err == nil {
				log.Printf("[logo] %s localized from %s -> /logos/%s", p.slug, cand, name)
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
			log.Printf("[logo] promo %s localized -> /logos/%s%s", rawURL, base, ext)
		}
		return
	}
	log.Printf("[logo] promo %s: no fetchable logo (initial-letter fallback)", rawURL)
}

func ensurePromoLogos() {
	for _, it := range promoLinks() {
		_ = promoLogoURL(it.URL)
	}
}
