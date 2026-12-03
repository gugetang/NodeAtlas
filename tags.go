// Product tag library (admin-manageable).
//
// The library is the single vocabulary for product tags: admins add tags
// here (e.g. a, b, c, d) and product editing only offers these tags as
// checkboxes — no free-text tags. It is stored in the settings table
// under "tag_library" (JSON array of strings), like nav_tags.
//
// Rename/delete propagate server-side so no dirty data is left behind:
// every product carrying the tag is updated, and so is every topic
// (nav-tags) whose match.tags reference it — topics match products by
// exact tag value, so a stale name would silently stop matching.
package main

import (
	"database/sql"
	"net/http"
	"strings"
)

const tagLibraryKey = "tag_library"

// getTagLibrary returns the canonical tag list, trimmed, de-duplicated,
// in saved order.
func getTagLibrary() []string {
	v := getSetting(tagLibraryKey, nil)
	if v == nil {
		return []string{}
	}
	arr, ok := v.([]any)
	if !ok {
		return []string{}
	}
	out := []string{}
	seen := map[string]bool{}
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			continue
		}
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func setTagLibrary(tags []string) {
	if tags == nil {
		tags = []string{}
	}
	setSetting(tagLibraryKey, tags)
}

func containsStr(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// updateProductTags rewrites every product's tags with fn and returns the
// number of products whose tags actually changed.
func updateProductTags(fn func([]string) []string) int {
	rows, err := db.Query(`SELECT id, tags FROM products`)
	if err != nil {
		return 0
	}
	defer rows.Close()
	type change struct {
		id   int64
		tags string
	}
	var changes []change
	for rows.Next() {
		var id int64
		var tags sql.NullString
		if err := rows.Scan(&id, &tags); err != nil {
			continue
		}
		old := jsonStrSlice(tags.String)
		neu := fn(old)
		if strings.Join(old, "\x00") == strings.Join(neu, "\x00") {
			continue
		}
		changes = append(changes, change{id: id, tags: toJSONStr(neu)})
	}
	rows.Close()
	for _, c := range changes {
		_, _ = db.Exec(`UPDATE products SET tags = ?, updated_at = datetime('now') WHERE id = ?`, c.tags, c.id)
	}
	return len(changes)
}

// updateTopicTags rewrites match.tags of topic nav items with fn and
// returns the number of topics whose match list actually changed.
func updateTopicTags(fn func([]string) []string) int {
	all := getNavTags()
	changed := 0
	for i := range all {
		if all[i].Kind != "topic" {
			continue
		}
		old := all[i].Match.Tags
		neu := fn(old)
		if strings.Join(old, "\x00") == strings.Join(neu, "\x00") {
			continue
		}
		all[i].Match.Tags = neu
		changed++
	}
	if changed > 0 {
		setSetting("nav_tags", cleanNavTags(all))
	}
	return changed
}

func handleAdminTagsGet(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": getTagLibrary()})
}

func handleAdminTagCreate(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	name := strings.TrimSpace(bodyStr(b, "name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name_required")
		return
	}
	tags := getTagLibrary()
	if containsStr(tags, name) {
		writeErr(w, http.StatusBadRequest, "tag_exists")
		return
	}
	tags = append(tags, name)
	setTagLibrary(tags)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tags": tags})
}

func handleAdminTagRename(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	b := decodeBody(r)
	old := strings.TrimSpace(bodyStr(b, "old"))
	name := strings.TrimSpace(bodyStr(b, "name"))
	if old == "" || name == "" {
		writeErr(w, http.StatusBadRequest, "name_required")
		return
	}
	tags := getTagLibrary()
	if !containsStr(tags, old) {
		writeErr(w, http.StatusNotFound, "tag_not_found")
		return
	}
	if name != old && containsStr(tags, name) {
		writeErr(w, http.StatusBadRequest, "tag_exists")
		return
	}
	for i, t := range tags {
		if t == old {
			tags[i] = name
		}
	}
	setTagLibrary(tags)
	rename := func(ts []string) []string {
		out := []string{}
		for _, t := range ts {
			if t == old {
				t = name
			}
			if !containsStr(out, t) {
				out = append(out, t)
			}
		}
		return out
	}
	productsUpdated := updateProductTags(rename)
	topicsUpdated := updateTopicTags(rename)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "tags": tags,
		"products_updated": productsUpdated, "topics_updated": topicsUpdated,
	})
}

func handleAdminTagDelete(w http.ResponseWriter, r *http.Request) {
	if requireAdmin(w, r) == nil {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		writeErr(w, http.StatusBadRequest, "name_required")
		return
	}
	tags := getTagLibrary()
	if !containsStr(tags, name) {
		writeErr(w, http.StatusNotFound, "tag_not_found")
		return
	}
	kept := []string{}
	for _, t := range tags {
		if t != name {
			kept = append(kept, t)
		}
	}
	setTagLibrary(kept)
	remove := func(ts []string) []string {
		out := []string{}
		for _, t := range ts {
			if t != name {
				out = append(out, t)
			}
		}
		return out
	}
	productsUpdated := updateProductTags(remove)
	topicsUpdated := updateTopicTags(remove)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "tags": kept,
		"products_updated": productsUpdated, "topics_updated": topicsUpdated,
	})
}
