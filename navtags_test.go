package main

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"testing"
)

func openTestDB(t *testing.T) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	if err := openDB(path); err != nil {
		t.Fatalf("openDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
}

func placeholderLabels(tags []navTag) []string {
	var out []string
	for _, t := range tags {
		if t.Label != nil {
			out = append(out, *t.Label)
		}
	}
	return out
}

func countPlaceholders(tags []navTag) int {
	n := 0
	for _, t := range tags {
		if len(t.ID) > 12 && t.ID[:12] == "default-tag-" {
			n++
		}
	}
	return n
}

// Fresh install: no stored nav_tags, defaults already include the 5
// placeholders, and the one-time migration is a no-op (flag set, nothing
// written to nav_tags).
func TestDefaultNavTagsIncludePlaceholders(t *testing.T) {
	openTestDB(t)
	tags := getNavTags()
	if got := countPlaceholders(tags); got != 5 {
		t.Fatalf("defaults have %d placeholders, want 5", got)
	}
	want := []string{"标签 1", "标签 2", "标签 3", "标签 4", "标签 5"}
	got := placeholderLabels(tags)
	if len(got) != 5 {
		t.Fatalf("placeholder labels = %v, want %v", got, want)
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("placeholder %d label = %q, want %q", i, got[i], w)
		}
	}
	ensureDefaultNavTags()
	if v, ok := getSettingRaw("nav_tags"); ok && v != "" {
		t.Fatalf("fresh install wrote nav_tags = %q, want nothing stored", v)
	}
	if got := countPlaceholders(getNavTags()); got != 5 {
		t.Fatalf("after ensure: %d placeholders, want 5", got)
	}
}

// Stored list predating the placeholders: one ensure appends all 5, a
// second ensure (and a restart) adds no duplicates.
func TestEnsureDefaultNavTagsAppendsOnce(t *testing.T) {
	openTestDB(t)
	stored := []navTag{
		{ID: "home", LabelKey: strPtr("home"), Kind: "home"},
		{ID: "custom", Label: strPtr("自定义"), Kind: "topic", Match: emptyMatch()},
	}
	setSetting("nav_tags", stored)
	ensureDefaultNavTags()
	tags := getNavTags()
	if got := countPlaceholders(tags); got != 5 {
		t.Fatalf("after 1st ensure: %d placeholders, want 5", got)
	}
	if len(tags) != 7 {
		t.Fatalf("after 1st ensure: %d tags total, want 7", len(tags))
	}
	// Simulate a restart: a fresh process would call ensure again.
	ensureDefaultNavTags()
	tags = getNavTags()
	if got := countPlaceholders(tags); got != 5 {
		t.Fatalf("after 2nd ensure: %d placeholders, want 5", got)
	}
	if len(tags) != 7 {
		t.Fatalf("after 2nd ensure: %d tags total, want 7", len(tags))
	}
}

// Same name, different id: not rebuilt.
func TestEnsureDefaultNavTagsSkipsSameName(t *testing.T) {
	openTestDB(t)
	stored := []navTag{
		{ID: "home", LabelKey: strPtr("home"), Kind: "home"},
		{ID: "my-tag-1", Label: strPtr("标签 1"), Kind: "topic", Match: emptyMatch()},
	}
	setSetting("nav_tags", stored)
	ensureDefaultNavTags()
	tags := getNavTags()
	if got := countPlaceholders(tags); got != 4 {
		t.Fatalf("placeholders = %d, want 4 (标签 1 already exists by name)", got)
	}
	n := 0
	for _, tg := range tags {
		if tg.Label != nil && *tg.Label == "标签 1" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("tags named 标签 1 = %d, want 1", n)
	}
}

// A placeholder the admin deleted stays deleted across restarts.
func TestEnsureDefaultNavTagsDeleteSticks(t *testing.T) {
	openTestDB(t)
	setSetting("nav_tags", defaultNavTags())
	ensureDefaultNavTags()
	// Admin deletes 标签 3 via PUT (which also sets the seeded flag).
	var tags []navTag
	raw, _ := getSettingRaw("nav_tags")
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		t.Fatalf("unmarshal stored nav_tags: %v", err)
	}
	kept := tags[:0]
	for _, tg := range tags {
		if tg.ID != "default-tag-3" {
			kept = append(kept, tg)
		}
	}
	setSetting("nav_tags", kept)
	setSetting("nav_default_tags_seeded", "1")
	ensureDefaultNavTags()
	for _, tg := range getNavTags() {
		if tg.ID == "default-tag-3" {
			t.Fatal("deleted placeholder default-tag-3 was resurrected")
		}
	}
}

// Defaults ship exactly 5 topic tags — the placeholders — and no built-in
// keyword topics: nav categories are now driven by library tags bound to a
// topic, not by seeded keyword rules.
func TestDefaultNavTagsOnlyFiveTopics(t *testing.T) {
	openTestDB(t)
	tags := getNavTags()
	topics := []navTag{}
	for _, tg := range tags {
		if tg.Kind == "topic" {
			topics = append(topics, tg)
		}
	}
	if len(topics) != 5 {
		t.Fatalf("default topic tags = %d, want 5", len(topics))
	}
	for i, tg := range topics {
		want := "default-tag-" + strconv.Itoa(i+1)
		if tg.ID != want {
			t.Fatalf("default topic %d id = %q, want %q", i, tg.ID, want)
		}
	}
	for _, id := range []string{"budget", "premium", "performance", "dedicated", "unlock", "routes"} {
		if findNavTag(id) != nil {
			t.Fatalf("built-in topic %q still in defaults, want it gone", id)
		}
	}
}

// The alerts link (我的提醒) lives in the account-name dropdown, not the
// top nav: defaults must not contain a kind='subscriptions' tag.
func TestDefaultNavTagsExcludeAlerts(t *testing.T) {
	openTestDB(t)
	for _, tg := range getNavTags() {
		if tg.Kind == "subscriptions" {
			t.Fatalf("default nav tags contain kind=subscriptions item %q, want none (alerts moved to the account menu)", tg.ID)
		}
	}
	if findNavTag("alerts") != nil {
		t.Fatal("default nav tag \"alerts\" still present, want it gone")
	}
}
