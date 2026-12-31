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
	"context"
	"database/sql"
	"errors"
	"log"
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
	return parseTagLibraryValue(getSetting(tagLibraryKey, nil))
}

// getTagLibraryOn reads the library through a querier (e.g. the
// caller's transaction — reading via the global db while a tx is open
// would deadlock on the single pooled connection).
func getTagLibraryOn(q dbQuerier) ([]tagEntry, error) {
	var raw sql.NullString
	err := q.QueryRowContext(context.Background(),
		`SELECT value FROM settings WHERE key = ?`, tagLibraryKey).Scan(&raw)
	if err == sql.ErrNoRows {
		return []tagEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	return parseTagLibraryValue(parseJSONValue(raw.String, nil)), nil
}

func parseTagLibraryValue(v any) []tagEntry {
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

func setTagLibrary(tags []tagEntry) error {
	return setTagLibraryOn(db, tags)
}

func setTagLibraryOn(q dbQuerier, tags []tagEntry) error {
	if tags == nil {
		tags = []tagEntry{}
	}
	return setSettingOn(q, tagLibraryKey, tags)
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

// propagateTagRenameOn renames a tag everywhere it is referenced
// (products and topic match lists) through q and returns how many of
// each actually changed. Errors surface to the caller, whose
// transaction rolls the whole rename back.
func propagateTagRenameOn(q dbQuerier, old, name string) (productsUpdated, topicsUpdated int, err error) {
	productsUpdated, err = updateProductTagsOn(q, func(ts []string) []string { return renameTagInList(ts, old, name) })
	if err != nil {
		return 0, 0, err
	}
	topicsUpdated, err = updateTopicTagsOn(q, func(ts []string) []string { return renameTagInList(ts, old, name) })
	if err != nil {
		return 0, 0, err
	}
	return productsUpdated, topicsUpdated, nil
}

// propagateTagDeleteOn removes a tag everywhere it is referenced.
func propagateTagDeleteOn(q dbQuerier, name string) (productsUpdated, topicsUpdated int, err error) {
	productsUpdated, err = updateProductTagsOn(q, func(ts []string) []string { return removeTagFromList(ts, name) })
	if err != nil {
		return 0, 0, err
	}
	topicsUpdated, err = updateTopicTagsOn(q, func(ts []string) []string { return removeTagFromList(ts, name) })
	if err != nil {
		return 0, 0, err
	}
	return productsUpdated, topicsUpdated, nil
}

// propagateLocationRenameOn renames a location everywhere it is used
// (product locations). Locations never touch product tags or topics.
func propagateLocationRenameOn(q dbQuerier, old, name string) (int, error) {
	return updateProductLocationsOn(q, func(ls []string) []string { return renameTagInList(ls, old, name) })
}

// propagateLocationDeleteOn removes a location from every product.
func propagateLocationDeleteOn(q dbQuerier, name string) (int, error) {
	return updateProductLocationsOn(q, func(ls []string) []string { return removeTagFromList(ls, name) })
}

func updateProductLocationsOn(q dbQuerier, fn func([]string) []string) (int, error) {
	return updateProductStrListOn(q, "locations", fn)
}

func updateProductTagsOn(q dbQuerier, fn func([]string) []string) (int, error) {
	return updateProductStrListOn(q, "tags", fn)
}

// updateProductStrListOn rewrites every product's tags/locations JSON
// list with fn through q and returns how many products changed. The
// column is whitelisted; scan/exec errors abort instead of being
// counted as changed (the old code reported len(changes) even when
// every UPDATE failed).
func updateProductStrListOn(q dbQuerier, column string, fn func([]string) []string) (int, error) {
	if column != "tags" && column != "locations" {
		return 0, errInvalidTagColumn
	}
	rows, err := q.QueryContext(context.Background(), `SELECT id, `+column+` FROM products`)
	if err != nil {
		return 0, err
	}
	type change struct {
		id    int64
		value string
	}
	var changes []change
	for rows.Next() {
		var id int64
		var raw sql.NullString
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return 0, err
		}
		old := jsonStrSlice(raw.String)
		neu := fn(old)
		if strings.Join(old, "\x00") == strings.Join(neu, "\x00") {
			continue
		}
		changes = append(changes, change{id: id, value: toJSONStr(neu)})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	for _, c := range changes {
		if _, err := q.ExecContext(context.Background(),
			`UPDATE products SET `+column+` = ?, updated_at = datetime('now') WHERE id = ?`,
			c.value, c.id); err != nil {
			return 0, err
		}
	}
	return len(changes), nil
}

var errInvalidTagColumn = errors.New("invalid product list column")

// updateTopicTagsOn rewrites match.tags of topic nav items with fn
// through q and returns how many topics actually changed. The stored
// nav list is read through q so it sees the caller's transaction.
func updateTopicTagsOn(q dbQuerier, fn func([]string) []string) (int, error) {
	var raw sql.NullString
	err := q.QueryRowContext(context.Background(),
		`SELECT value FROM settings WHERE key = 'nav_tags'`).Scan(&raw)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	all, ok := parseNavTagsRaw(raw.String)
	if !ok {
		return 0, nil
	}
	changed := 0
	for i := range all {
		if all[i].Kind != "topic" || all[i].Match == nil {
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
		if err := setSettingOn(q, "nav_tags", cleanNavTags(all)); err != nil {
			return 0, err
		}
	}
	return changed, nil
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
	if typ != tagTypeLocation {
		continent = ""
		country = ""
	}
	tags := getTagLibrary()
	if findTagEntry(tags, name) != nil {
		return "", "tag_exists"
	}
	continent, country = strings.TrimSpace(continent), strings.TrimSpace(country)
	state := ""
	if typ == tagTypeLocation && continent == "" && country == "" {
		continent, country, state = autoLocationGroup(name)
	}
	tags = append(tags, tagEntry{Name: name, Type: typ, NavID: navID, Continent: continent, Country: country, State: state})
	if err := setTagLibrary(tags); err != nil {
		log.Printf("tags: create %q: %v", name, err)
		return "", "db_error"
	}
	return name, ""
}

// syncNavTagChanges keeps library tags that follow nav topics in sync
// with an admin-saved nav list (call after the new list is stored):
// a renamed topic renames its following library tag (and the products and
// topics carrying it); a deleted topic deletes its following library tags
// (and strips them from products and topics).
// syncNavTagChanges is the standalone (own-transaction) form used by
// tests; the admin nav PUT calls syncNavTagChangesTx inside its save
// transaction instead.
func syncNavTagChanges(oldTags, newTags []navTag) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := syncNavTagChangesTx(tx, oldTags, newTags); err != nil {
		return err
	}
	return tx.Commit()
}

func syncNavTagChangesTx(tx *sql.Tx, oldTags, newTags []navTag) error {
	newByID := map[string]*navTag{}
	for i := range newTags {
		if newTags[i].Kind == "topic" {
			newByID[newTags[i].ID] = &newTags[i]
		}
	}
	lib, err := getTagLibraryOn(tx)
	if err != nil {
		return err
	}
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
			if _, _, err := propagateTagDeleteOn(tx, ent.Name); err != nil {
				return err
			}
			delete(names, ent.Name)
			libChanged = true
			continue
		}
		if nt.Label != nil && strings.TrimSpace(*nt.Label) != "" && strings.TrimSpace(*nt.Label) != ent.Name {
			// Nav topic renamed: the following tag follows the new label,
			// unless another library tag already holds that name.
			newName := strings.TrimSpace(*nt.Label)
			if !names[newName] {
				if _, _, err := propagateTagRenameOn(tx, ent.Name, newName); err != nil {
					return err
				}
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
		if err := setTagLibraryOn(tx, kept); err != nil {
			return err
		}
	}
	return nil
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
		status := http.StatusBadRequest
		if errCode == "db_error" {
			status = http.StatusInternalServerError
		}
		writeErr(w, status, errCode)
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
	// Library save + propagation in one transaction: a failed
	// propagation must not leave the library renamed while products
	// still carry the old name (or vice versa).
	tx, err := db.Begin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer tx.Rollback()
	if err := setTagLibraryOn(tx, tags); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// Location tags sync to product locations, never to tags/topics.
	productsUpdated, topicsUpdated := 0, 0
	if ent.Type == tagTypeLocation {
		if name != old {
			productsUpdated, err = propagateLocationRenameOn(tx, old, name)
		}
	} else {
		productsUpdated, topicsUpdated, err = propagateTagRenameOn(tx, old, name)
	}
	if err != nil {
		log.Printf("tags: rename %q -> %q: %v", old, name, err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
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
	tx, err := db.Begin()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	defer tx.Rollback()
	if err := setTagLibraryOn(tx, kept); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	// Location tags sync to product locations, never to tags/topics.
	productsUpdated, topicsUpdated := 0, 0
	if ent.Type == tagTypeLocation {
		productsUpdated, err = propagateLocationDeleteOn(tx, name)
	} else {
		productsUpdated, topicsUpdated, err = propagateTagDeleteOn(tx, name)
	}
	if err != nil {
		log.Printf("tags: delete %q: %v", name, err)
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	if err := tx.Commit(); err != nil {
		writeErr(w, http.StatusInternalServerError, "db_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "tags": kept,
		"products_updated": productsUpdated, "topics_updated": topicsUpdated,
	})
}
