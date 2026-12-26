package main

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// Default card fields include the four new toggles (ip, arch, cpu_model,
// virtualization) alongside the original seven, all enabled.
func TestCardFieldsDefaultIncludesNewToggles(t *testing.T) {
	openTestDB(t)
	got := cardFields()
	want := []string{"cpu", "ram", "storage", "traffic", "ip", "port_speed", "virtualization", "locations", "custom_tags", "price", "stock", "cpu_model", "arch"}
	if len(got) != len(want) {
		t.Fatalf("cardFields() = %v, want %v", got, want)
	}
	for i, k := range want {
		if got[i] != k {
			t.Fatalf("cardFields()[%d] = %q, want %q (full: %v)", i, got[i], k, got)
		}
	}
}

// A saved subset is honoured and unknown keys are dropped.
func TestCardFieldsSavedSubset(t *testing.T) {
	openTestDB(t)
	setSetting("card_fields", []string{"ip", "virtualization", "bogus-key"})
	got := cardFields()
	if len(got) != 2 || got[0] != "ip" || got[1] != "virtualization" {
		t.Fatalf("cardFields() = %v, want [ip virtualization]", got)
	}
}

// The saved order is the display order: cardFields() returns the stored
// array as-is (filtered), so the admin's drag order in Card Display is
// what the cards render.
func TestCardFieldsOrderPreserved(t *testing.T) {
	openTestDB(t)
	setSetting("card_fields", []string{"traffic", "cpu", "ip", "ram"})
	got := cardFields()
	want := []string{"traffic", "cpu", "ip", "ram"}
	if len(got) != len(want) {
		t.Fatalf("cardFields() = %v, want %v", got, want)
	}
	for i, k := range want {
		if got[i] != k {
			t.Fatalf("cardFields()[%d] = %q, want %q (full: %v)", i, got[i], k, got)
		}
	}
}

func parseBlockFromHTML(t *testing.T, body string) *ScrapedProduct {
	t.Helper()
	// One space-separated text run: goquery's Text() concatenates
	// element texts without separators, so tokens must already be
	// space-separated inside the text for the \b regexes to match.
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(
		`<div class="plan">Test VPS 2 vCPU 4GB RAM 50GB SSD 1TB Bandwidth 1 Dedicated IPv4 ` + body + ` $10/mo</div>`))
	if err != nil {
		t.Fatalf("goquery: %v", err)
	}
	return parseBlock(doc.Find(".plan"), "https://example.com/")
}

func archOf(t *testing.T, p *ScrapedProduct) string {
	t.Helper()
	if p == nil {
		t.Fatal("parseBlock returned nil")
	}
	if p.Arch == nil {
		return ""
	}
	return *p.Arch
}

// Spec text carrying an ARM token yields ARM64; x86 spellings yield
// x86_64; text with no architecture signal leaves arch blank (never
// guessed). CPU model extraction is unaffected.
func TestParseBlockArch(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"arm64 token", `ARM64`, "ARM64"},
		{"ampere", `Ampere Altra CPU`, "ARM64"},
		{"aarch64", `aarch64 processor`, "ARM64"},
		{"x86_64 token", `x86_64`, "x86_64"},
		{"amd64 token", `AMD64`, "x86_64"},
		{"no arch signal", `AMD Ryzen 9 7950X`, ""},
	}
	for _, c := range cases {
		p := parseBlockFromHTML(t, c.body)
		if got := archOf(t, p); got != c.want {
			t.Errorf("%s: arch = %q, want %q", c.name, got, c.want)
		}
	}
	// CPU model still extracted alongside arch.
	p := parseBlockFromHTML(t, `AMD Ryzen 9 7950X ARM64`)
	if p.CPUModel == nil || !strings.Contains(*p.CPUModel, "Ryzen") {
		t.Errorf("CPUModel = %v, want it to mention Ryzen", p.CPUModel)
	}
	if archOf(t, p) != "ARM64" {
		t.Errorf("arch = %q, want ARM64", archOf(t, p))
	}
}

func virtOf(t *testing.T, p *ScrapedProduct) string {
	t.Helper()
	if p == nil {
		t.Fatal("parseBlock returned nil")
	}
	if p.Virtualization == nil {
		return ""
	}
	return *p.Virtualization
}

// Spec text carrying a virtualization token (KVM / LXC / OpenVZ ...)
// yields it as the container type; text with no such signal leaves it
// blank (never guessed). This is the data source of the toggleable
// "virtualization" card field.
func TestParseBlockVirtualization(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"kvm token", `KVM VPS`, "KVM"},
		{"lxc token", `LXC container`, "LXC"},
		{"openvz token", `OpenVZ VPS`, "OpenVZ"},
		{"no virt signal", `AMD Ryzen 9 7950X`, ""},
	}
	for _, c := range cases {
		p := parseBlockFromHTML(t, c.body)
		if got := virtOf(t, p); got != c.want {
			t.Errorf("%s: virtualization = %q, want %q", c.name, got, c.want)
		}
	}
}

// arch survives a DB round trip through productCols/scanProductRow.
func TestProductArchRoundTrip(t *testing.T) {
	openTestDB(t)
	res, err := db.Exec(`INSERT INTO providers(name, slug) VALUES ('Arch Provider', 'arch-provider')`)
	if err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	providerID, _ := res.LastInsertId()
	_, err = db.Exec(`INSERT INTO products(provider_id, name, slug, cpu, arch, cpu_model, ipv4)
		VALUES (?, 'Arch Test', 'arch-test', 2, 'x86_64', 'AMD EPYC 7763', 1)`, providerID)
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	rows, err := db.Query(`SELECT ` + productCols + ` FROM products p WHERE p.slug = 'arch-test'`)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("no row returned")
	}
	p, err := scanProductRow(rows)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if p.Arch == nil || *p.Arch != "x86_64" {
		t.Errorf("arch = %v, want x86_64", p.Arch)
	}
	if p.CPUModel == nil || *p.CPUModel != "AMD EPYC 7763" {
		t.Errorf("cpu_model = %v, want AMD EPYC 7763", p.CPUModel)
	}
	if p.IPv4 == nil || *p.IPv4 != 1 {
		t.Errorf("ipv4 = %v, want 1", p.IPv4)
	}
}
