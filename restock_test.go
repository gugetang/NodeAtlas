package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// WHMCS probe: add-to-cart redirects to confproduct when in stock (and
// the location select lists orderable datacenters), serves an
// Out of Stock page when sold out, and a Cloudflare challenge must
// stay undetermined, never "out".
func TestProbeWHMCSStock(t *testing.T) {
	old := allowPrivateFetchForTest
	allowPrivateFetchForTest = true
	t.Cleanup(func() { allowPrivateFetchForTest = old })
	mux := http.NewServeMux()
	mux.HandleFunc("/cart.php", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("a") == "add" && q.Get("pid") == "952":
			http.Redirect(w, r, "/cart.php?a=confproduct&i=0", http.StatusFound)
		case q.Get("a") == "add" && q.Get("pid") == "999":
			_, _ = w.Write([]byte(`<html><body><h1>Out of Stock</h1><p>This product is currently out of stock.</p></body></html>`))
		case q.Get("a") == "add" && q.Get("pid") == "188":
			// DMIT-style: sold-out plan still redirects to the full
			// config page, banner included.
			http.Redirect(w, r, "/cart.php?a=confproduct&i=0&soldout=1", http.StatusFound)
		case q.Get("a") == "add" && q.Get("pid") == "777":
			_, _ = w.Write([]byte(`<html><head><title>Just a moment...</title></head><body>challenge-platform</body></html>`))
		case q.Get("a") == "confproduct" && q.Get("soldout") == "1":
			_, _ = w.Write([]byte(`<html><body><h1>Configure Product</h1><div class="alert">Out of Stock</div><form action="/cart.php?a=confproduct"><select name="configoption[1]"><option>Los Angeles</option></select></form><h2>Order Summary</h2></body></html>`))
		case q.Get("a") == "confproduct":
			_, _ = w.Write([]byte(`<html><body><form>
				<div class="form-group"><label for="loc">Server Location</label>
				<select id="loc" name="configoption[1]">
				<option value="">Select...</option>
				<option value="1">Los Angeles, CA</option>
				<option value="2">Chicago, IL</option>
				</select></div></form></body></html>`))
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	stock, locs := probeWHMCSStock(srv.URL + "/cart.php?a=add&pid=952")
	if stock != "in" {
		t.Fatalf("pid 952 stock = %q, want in", stock)
	}
	if len(locs) != 2 || locs[0] != "Los Angeles" || locs[1] != "Chicago" {
		t.Fatalf("pid 952 locations = %v, want [Los Angeles Chicago]", locs)
	}

	if stock, _ := probeWHMCSStock(srv.URL + "/cart.php?a=add&pid=999"); stock != "out" {
		t.Fatalf("pid 999 stock = %q, want out", stock)
	}
	if stock, _ := probeWHMCSStock(srv.URL + "/cart.php?a=add&pid=188"); stock != "out" {
		t.Fatalf("pid 188 config-page sold out stock = %q, want out", stock)
	}
	if stock, _ := probeWHMCSStock(srv.URL + "/cart.php?a=add&pid=777"); stock != "" {
		t.Fatalf("cloudflare challenge stock = %q, want undetermined", stock)
	}
	if stock, _ := probeWHMCSStock(srv.URL + "/kvm-vps"); stock != "" {
		t.Fatalf("non-WHMCS URL stock = %q, want undetermined", stock)
	}
}

func TestParseSpecialsPIDs(t *testing.T) {
	html := `<a href="https://my.racknerd.com/cart.php?a=add&amp;pid=952">1 GB</a>
		<a href="https://my.racknerd.com/cart.php?a=add&pid=953">2 GB</a>
		<a href="https://my.racknerd.com/cart.php?a=add&amp;pid=952">again</a>
		<a href="/kvm-vps">plans</a>`
	pids := parseSpecialsPIDs(html)
	if strings.Join(pids, ",") != "952,953" {
		t.Fatalf("pids = %v, want [952 953]", pids)
	}
}

func TestFastStockIntervalFloor(t *testing.T) {
	t.Setenv("FAST_STOCK_INTERVAL_SECONDS", "5")
	if got := fastStockIntervalSeconds(); got != 60 {
		t.Fatalf("interval = %d, want floored at 60", got)
	}
}
