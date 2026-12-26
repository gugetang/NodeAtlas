// Product tag library (admin-manageable).
//
// The library is the single vocabulary for product tags: admins add tags
// here and product editing only offers these tags as checkboxes — no
// free-text tags. It is stored in the settings table under "tag_library"
// (JSON array), like nav_tags.
//
// A library tag has one of three types:
//   - "nav" (follows a nav topic): bound to one topic nav tag by navId.
//     Its name tracks the topic's label — renaming the topic renames the
//     tag, deleting the topic deletes the tag. Checking a "nav" tag on a
//     product puts the product into that topic (see applyTopicFilter).
//     At most one "nav" tag follows each topic, and it cannot be renamed
//     here — rename the nav topic instead. Nav tags are not shown on the
//     library page (they are managed in Navigation settings); they are
//     auto-created by syncNavTagChanges when a topic has none, and still
//     appear in the product tag picker.
//   - "custom": stands on its own, follows no nav topic. Checking only
//     custom tags puts a product into no nav topic.
//   - "location" (位置库): a datacenter/region name. Checking it on a
//     product sets one of the product's locations (products.locations),
//     not its tags. Rename/delete propagate to product locations the
//     same way custom tags propagate to product tags. A location is
//     classified on three levels — continent (洲) → country (国家) →
//     region (地区, the name itself). The continent/country are
//     grouping attributes only; products store just the region name, so
//     changing a grouping never touches any product.
//
// Rename/delete propagate server-side so no dirty data is left behind:
// every product carrying the tag is updated, and so is every topic
// (nav-tags) whose match.tags reference it — topics match products by
// exact tag value, so a stale name would silently stop matching.
// Location renames/deletes only touch product locations, never tags.
//
// Old libraries stored plain strings; they are read back as "custom"
// entries, so existing data keeps working.
package main

import (
	"database/sql"
	"net/http"
	"strings"
)

const tagLibraryKey = "tag_library"

const (
	// tagTypeNav follows a nav topic; tagTypeCustom stands alone;
	// tagTypeLocation is a datacenter/region name for product locations.
	tagTypeNav      = "nav"
	tagTypeCustom   = "custom"
	tagTypeLocation = "location"
)

// tagEntry is one library tag. Continent/Country are only meaningful
// for "location" entries (洲 → 国家 → 地区); they are dropped for the
// other types.
type tagEntry struct {
	Name      string `json:"name"`
	Type      string `json:"type"` // "nav" | "custom" | "location"
	NavID     string `json:"navId,omitempty"`
	Continent string `json:"continent,omitempty"`
	Country   string `json:"country,omitempty"`
	State     string `json:"state,omitempty"`
}

// getTagLibrary returns the canonical tag list, trimmed, de-duplicated,
// in saved order. Plain-string entries from older versions are read as
// "custom" tags.
func getTagLibrary() []tagEntry {
	v := getSetting(tagLibraryKey, nil)
	if v == nil {
		return []tagEntry{}
	}
	arr, ok := v.([]any)
	if !ok {
		return []tagEntry{}
	}
	out := []tagEntry{}
	seen := map[string]bool{}
	for _, e := range arr {
		var ent tagEntry
		switch t := e.(type) {
		case string:
			ent = tagEntry{Name: strings.TrimSpace(t), Type: tagTypeCustom}
		case map[string]any:
			name, _ := t["name"].(string)
			typ, _ := t["type"].(string)
			navID, _ := t["navId"].(string)
			continent, _ := t["continent"].(string)
			country, _ := t["country"].(string)
			state, _ := t["state"].(string)
			ent = tagEntry{Name: strings.TrimSpace(name), Type: typ, NavID: strings.TrimSpace(navID), Continent: strings.TrimSpace(continent), Country: strings.TrimSpace(country), State: strings.TrimSpace(state)}
			if ent.Type != tagTypeNav && ent.Type != tagTypeCustom && ent.Type != tagTypeLocation {
				ent.Type = tagTypeCustom
			}
			if ent.Type != tagTypeNav {
				ent.NavID = ""
			}
			// Grouping is a location-only attribute; old data has no
			// such fields, so they read as empty.
			if ent.Type != tagTypeLocation {
				ent.Continent = ""
				ent.Country = ""
				ent.State = ""
			}
		default:
			continue
		}
		if ent.Name == "" || seen[ent.Name] {
			continue
		}
		seen[ent.Name] = true
		out = append(out, ent)
	}
	return out
}

func setTagLibrary(tags []tagEntry) {
	if tags == nil {
		tags = []tagEntry{}
	}
	setSetting(tagLibraryKey, tags)
}

func findTagEntry(tags []tagEntry, name string) *tagEntry {
	for i := range tags {
		if tags[i].Name == name {
			return &tags[i]
		}
	}
	return nil
}

// navBoundTagNames returns the names of library tags bound to one nav
// topic, in library order. Topic membership is computed from this binding
// at query time (see applyTopicFilter), never from stored match lists.
func navBoundTagNames(navID string) []string {
	out := []string{}
	for _, e := range getTagLibrary() {
		if e.Type == tagTypeNav && e.NavID == navID {
			out = append(out, e.Name)
		}
	}
	return out
}

// navBoundEntry returns the library tag following one nav topic, if any.
func navBoundEntry(navID string) *tagEntry {
	for _, e := range getTagLibrary() {
		if e.Type == tagTypeNav && e.NavID == navID {
			ent := e
			return &ent
		}
	}
	return nil
}

func containsStr(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// renameTagInList rewrites one tag name inside a tag list, de-duplicated.
func renameTagInList(ts []string, old, name string) []string {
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

// removeTagFromList drops one tag name from a tag list.
func removeTagFromList(ts []string, name string) []string {
	out := []string{}
	for _, t := range ts {
		if t != name {
			out = append(out, t)
		}
	}
	return out
}

// propagateTagRename renames a tag everywhere it is referenced (products
// and topic match lists) and returns how many of each actually changed.
func propagateTagRename(old, name string) (productsUpdated, topicsUpdated int) {
	productsUpdated = updateProductTags(func(ts []string) []string { return renameTagInList(ts, old, name) })
	topicsUpdated = updateTopicTags(func(ts []string) []string { return renameTagInList(ts, old, name) })
	return productsUpdated, topicsUpdated
}

// propagateTagDelete removes a tag everywhere it is referenced (products
// and topic match lists) and returns how many of each actually changed.
func propagateTagDelete(name string) (productsUpdated, topicsUpdated int) {
	productsUpdated = updateProductTags(func(ts []string) []string { return removeTagFromList(ts, name) })
	topicsUpdated = updateTopicTags(func(ts []string) []string { return removeTagFromList(ts, name) })
	return productsUpdated, topicsUpdated
}

// propagateLocationRename renames a location everywhere it is used
// (product locations) and returns how many products actually changed.
// Locations never touch product tags or topic match lists.
func propagateLocationRename(old, name string) int {
	return updateProductLocations(func(ls []string) []string { return renameTagInList(ls, old, name) })
}

// propagateLocationDelete removes a location from every product that
// carries it and returns how many products actually changed.
func propagateLocationDelete(name string) int {
	return updateProductLocations(func(ls []string) []string { return removeTagFromList(ls, name) })
}

// updateProductLocations rewrites every product's locations with fn and
// returns the number of products whose locations actually changed.
// Mirrors updateProductTags, but on the locations column.
func updateProductLocations(fn func([]string) []string) int {
	rows, err := db.Query(`SELECT id, locations FROM products`)
	if err != nil {
		return 0
	}
	defer rows.Close()
	type change struct {
		id        int64
		locations string
	}
	var changes []change
	for rows.Next() {
		var id int64
		var locations sql.NullString
		if err := rows.Scan(&id, &locations); err != nil {
			continue
		}
		old := jsonStrSlice(locations.String)
		neu := fn(old)
		if strings.Join(old, "\x00") == strings.Join(neu, "\x00") {
			continue
		}
		changes = append(changes, change{id: id, locations: toJSONStr(neu)})
	}
	rows.Close()
	for _, c := range changes {
		_, _ = db.Exec(`UPDATE products SET locations = ?, updated_at = datetime('now') WHERE id = ?`, c.locations, c.id)
	}
	return len(changes)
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

// createTagEntry validates and appends one library tag. It returns the
// stored tag name, or "" plus an error code:
// "name_required", "tag_exists", "nav_not_found", "nav_not_topic",
// "nav_already_bound". A "location" tag is created like a "custom" one:
// name required, no navId, duplicate names rejected. Continent/country
// are kept only for locations (empty is allowed — unclassified).
func createTagEntry(name, typ, navID, continent, country string) (string, string) {
	name = strings.TrimSpace(name)
	typ = strings.TrimSpace(typ)
	if typ != tagTypeNav && typ != tagTypeLocation {
		typ = tagTypeCustom
	}
	if typ == tagTypeNav {
		navID = strings.TrimSpace(navID)
		nav := findNavTag(navID)
		if nav == nil {
			return "", "nav_not_found"
		}
		if nav.Kind != "topic" {
			return "", "nav_not_topic"
		}
		// The following tag's name tracks the topic's label.
		if nav.Label != nil && strings.TrimSpace(*nav.Label) != "" {
			name = strings.TrimSpace(*nav.Label)
		}
		if name == "" {
			return "", "name_required"
		}
		for _, e := range getTagLibrary() {
			if e.Type == tagTypeNav && e.NavID == navID {
				return "", "nav_already_bound"
			}
		}
	} else {
		navID = ""
		if name == "" {
			return "", "name_required"
		}
	}
	state := ""
	if typ != tagTypeLocation {
		continent = ""
		country = ""
	} else if canon, cont, ctry, st, ok := resolveLocationInput(name); ok {
		// 洛杉矶 -> Los Angeles, 美洲/美国/加利福尼亚; 东京 -> Tokyo, 亚洲/日本/东京都.
		name = canon
		if strings.TrimSpace(continent) == "" {
			continent = cont
		}
		if strings.TrimSpace(country) == "" {
			country = ctry
		}
		state = st
	}
	tags := getTagLibrary()
	if findTagEntry(tags, name) != nil {
		return "", "tag_exists"
	}
	tags = append(tags, tagEntry{Name: name, Type: typ, NavID: navID, Continent: strings.TrimSpace(continent), Country: strings.TrimSpace(country), State: state})
	setTagLibrary(tags)
	return name, ""
}

// syncNavTagChanges keeps library tags that follow nav topics in sync
// with an admin-saved nav list (call after the new list is stored):
// a renamed topic renames its following library tag (and the products and
// topics carrying it); a deleted topic deletes its following library tags
// (and strips them from products and topics).
func syncNavTagChanges(oldTags, newTags []navTag) {
	newByID := map[string]*navTag{}
	for i := range newTags {
		if newTags[i].Kind == "topic" {
			newByID[newTags[i].ID] = &newTags[i]
		}
	}
	lib := getTagLibrary()
	kept := []tagEntry{}
	libChanged := false
	names := map[string]bool{}
	for _, e := range lib {
		names[e.Name] = true
	}
	for _, ent := range lib {
		if ent.Type != tagTypeNav || ent.NavID == "" {
			kept = append(kept, ent)
			continue
		}
		nt, ok := newByID[ent.NavID]
		if !ok {
			// Nav topic deleted: the following tag goes with it.
			propagateTagDelete(ent.Name)
			delete(names, ent.Name)
			libChanged = true
			continue
		}
		if nt.Label != nil && strings.TrimSpace(*nt.Label) != "" && strings.TrimSpace(*nt.Label) != ent.Name {
			// Nav topic renamed: the following tag follows the new label,
			// unless another library tag already holds that name.
			newName := strings.TrimSpace(*nt.Label)
			if !names[newName] {
				propagateTagRename(ent.Name, newName)
				delete(names, ent.Name)
				names[newName] = true
				ent.Name = newName
				libChanged = true
			}
		}
		kept = append(kept, ent)
	}
	// Auto-create a following tag for any topic that has none. The
	// library page no longer offers creating "nav" tags by hand (they
	// are hidden there), so without this a topic created in Navigation
	// settings would never get a following tag for the product picker.
	// Name is the topic label; a name already held by another entry is
	// skipped silently, and a topic with no label gets no tag.
	for i := range newTags {
		nt := &newTags[i]
		if nt.Kind != "topic" {
			continue
		}
		label := ""
		if nt.Label != nil {
			label = strings.TrimSpace(*nt.Label)
		}
		if label == "" {
			continue
		}
		bound := false
		for _, e := range kept {
			if e.Type == tagTypeNav && e.NavID == nt.ID {
				bound = true
				break
			}
		}
		if bound || names[label] {
			continue
		}
		kept = append(kept, tagEntry{Name: label, Type: tagTypeNav, NavID: nt.ID})
		names[label] = true
		libChanged = true
	}
	if libChanged {
		setTagLibrary(kept)
	}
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
	typ := strings.TrimSpace(bodyStr(b, "type"))
	navID := strings.TrimSpace(bodyStr(b, "navId"))
	continent := strings.TrimSpace(bodyStr(b, "continent"))
	country := strings.TrimSpace(bodyStr(b, "country"))
	stored, errCode := createTagEntry(name, typ, navID, continent, country)
	if errCode != "" {
		writeErr(w, http.StatusBadRequest, errCode)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": stored, "tags": getTagLibrary()})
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
	ent := findTagEntry(tags, old)
	if ent == nil {
		writeErr(w, http.StatusNotFound, "tag_not_found")
		return
	}
	// A tag that follows a nav topic tracks that topic's label; rename
	// the nav topic in Settings -> Navigation instead.
	if ent.Type == tagTypeNav {
		writeErr(w, http.StatusBadRequest, "tag_follows_nav")
		return
	}
	if name != old && findTagEntry(tags, name) != nil {
		writeErr(w, http.StatusBadRequest, "tag_exists")
		return
	}
	// A location entry may also move groups (continent/country). The
	// grouping is carried only when the request includes the fields, so
	// a plain rename leaves it untouched; changing only the grouping
	// touches no product (products store just the region name).
	newContinent, newCountry := ent.Continent, ent.Country
	groupingChanged := false
	if ent.Type == tagTypeLocation {
		if _, ok := b["continent"]; ok {
			newContinent = strings.TrimSpace(bodyStr(b, "continent"))
		}
		if _, ok := b["country"]; ok {
			newCountry = strings.TrimSpace(bodyStr(b, "country"))
		}
		groupingChanged = newContinent != ent.Continent || newCountry != ent.Country
	}
	if name == old && !groupingChanged {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "tags": tags,
			"products_updated": 0, "topics_updated": 0,
		})
		return
	}
	for i := range tags {
		if tags[i].Name == old {
			tags[i].Name = name
			if ent.Type == tagTypeLocation {
				tags[i].Continent = newContinent
				tags[i].Country = newCountry
			}
		}
	}
	setTagLibrary(tags)
	// Location tags sync to product locations, never to tags/topics.
	if ent.Type == tagTypeLocation {
		productsUpdated := 0
		if name != old {
			productsUpdated = propagateLocationRename(old, name)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "tags": tags,
			"products_updated": productsUpdated, "topics_updated": 0,
		})
		return
	}
	productsUpdated, topicsUpdated := propagateTagRename(old, name)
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
	ent := findTagEntry(tags, name)
	if ent == nil {
		writeErr(w, http.StatusNotFound, "tag_not_found")
		return
	}
	kept := []tagEntry{}
	for _, t := range tags {
		if t.Name != name {
			kept = append(kept, t)
		}
	}
	setTagLibrary(kept)
	// Location tags sync to product locations, never to tags/topics.
	if ent.Type == tagTypeLocation {
		productsUpdated := propagateLocationDelete(name)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "tags": kept,
			"products_updated": productsUpdated, "topics_updated": 0,
		})
		return
	}
	productsUpdated, topicsUpdated := propagateTagDelete(name)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "tags": kept,
		"products_updated": productsUpdated, "topics_updated": topicsUpdated,
	})
}
