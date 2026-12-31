package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Tag library three-type model ("nav" follows a nav topic, "custom" stands
// alone, "location" is a datacenter name for product locations) and
// tag-driven product classification (checking a "nav" tag puts
// a product into the bound topic; checking only custom tags puts it into
// no topic). Test data only, never production.

func callTagsHandler(t *testing.T, h http.HandlerFunc, method, target, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func createTagsAdmin(t *testing.T) string {
	t.Helper()
	res, err := db.Exec(`INSERT INTO users(email, password_hash, name, is_admin, email_verified) VALUES ('admin@test.local', 'x', 'Admin', 1, 1)`)
	if err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	id, _ := res.LastInsertId()
	return createSession(id)
}

func tagsJSON(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("bad json %q: %v", rec.Body.String(), err)
	}
	return out
}

func libNames(entries []tagEntry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name)
	}
	return out
}

// Old libraries stored plain strings; they come back as "custom" tags.
func TestTagLibraryMigrationFromStrings(t *testing.T) {
	openTestDB(t)
	setSetting(tagLibraryKey, []string{"a", "b", "a", " ", "c"})
	got := getTagLibrary()
	if len(got) != 3 {
		t.Fatalf("migrated library = %v, want 3 entries", libNames(got))
	}
	for _, e := range got {
		if e.Type != tagTypeCustom || e.NavID != "" {
			t.Fatalf("migrated entry %+v: want custom with no navId", e)
		}
	}
}

// A "nav" tag is bound to a topic at creation: its name tracks the topic
// label, a second tag cannot follow the same topic, and it cannot be
// renamed here (rename the nav topic instead).
func TestTagLibraryNavFollowCreate(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)

	// Unknown nav id.
	rec := callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"x","type":"nav","navId":"nope"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "nav_not_found" {
		t.Fatalf("unknown nav: status %d body %s, want 400 nav_not_found", rec.Code, rec.Body.String())
	}
	// Non-topic nav id.
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"x","type":"nav","navId":"home"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "nav_not_topic" {
		t.Fatalf("non-topic nav: status %d body %s, want 400 nav_not_topic", rec.Code, rec.Body.String())
	}
	// Bind to placeholder 特价优惠: name comes from the topic label.
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"type":"nav","navId":"default-tag-1"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("nav create: status %d body %s", rec.Code, rec.Body.String())
	}
	lib := getTagLibrary()
	if len(lib) != 1 || lib[0].Name != "特价优惠" || lib[0].Type != tagTypeNav || lib[0].NavID != "default-tag-1" {
		t.Fatalf("library after nav create = %+v, want one nav tag 特价优惠 bound to default-tag-1", lib)
	}
	// Same topic again: already bound.
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"type":"nav","navId":"default-tag-1"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "nav_already_bound" {
		t.Fatalf("second bind: status %d body %s, want 400 nav_already_bound", rec.Code, rec.Body.String())
	}
	// Custom tag with the same name: taken.
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"特价优惠","type":"custom"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "tag_exists" {
		t.Fatalf("duplicate name: status %d body %s, want 400 tag_exists", rec.Code, rec.Body.String())
	}
	// A "nav" tag cannot be renamed in the library.
	rec = callTagsHandler(t, handleAdminTagRename, "PUT", "/", token, `{"old":"特价优惠","name":"新名"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "tag_follows_nav" {
		t.Fatalf("rename nav tag: status %d body %s, want 400 tag_follows_nav", rec.Code, rec.Body.String())
	}
	// A custom tag can still be created and renamed.
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"自定义A","type":"custom"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("custom create: status %d body %s", rec.Code, rec.Body.String())
	}
	rec = callTagsHandler(t, handleAdminTagRename, "PUT", "/", token, `{"old":"自定义A","name":"自定义B"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("custom rename: status %d body %s", rec.Code, rec.Body.String())
	}
	if got := libNames(getTagLibrary()); len(got) != 2 || got[1] != "自定义B" {
		t.Fatalf("library after custom rename = %v, want [特价优惠 自定义B]", got)
	}
}

// A "location" tag is created like a "custom" one (name required, no
// navId, duplicate names rejected) and kept as its own type; an unknown
// type still normalizes to custom.
func TestLocationTagCreate(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	rec := callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"香港","type":"location"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("location create: status %d body %s", rec.Code, rec.Body.String())
	}
	lib := getTagLibrary()
	if len(lib) != 1 || lib[0].Name != "香港" || lib[0].Type != tagTypeLocation || lib[0].NavID != "" {
		t.Fatalf("library after location create = %+v, want one location tag 香港 with no navId", lib)
	}
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"香港","type":"location"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "tag_exists" {
		t.Fatalf("duplicate location: status %d body %s, want 400 tag_exists", rec.Code, rec.Body.String())
	}
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"  ","type":"location"}`)
	if rec.Code != http.StatusBadRequest || bindErrCode(t, rec) != "name_required" {
		t.Fatalf("empty location: status %d body %s, want 400 name_required", rec.Code, rec.Body.String())
	}
	// Unknown type normalizes to custom.
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"怪类型","type":"bogus"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bogus type create: status %d body %s", rec.Code, rec.Body.String())
	}
	if ent := findTagEntry(getTagLibrary(), "怪类型"); ent == nil || ent.Type != tagTypeCustom {
		t.Fatalf("bogus type entry = %+v, want custom", ent)
	}
}

// getTagLibrary keeps "location" entries (and drops a stray navId on
// them); only "nav" entries keep navId.
func TestGetTagLibraryKeepsLocation(t *testing.T) {
	openTestDB(t)
	setSetting(tagLibraryKey, []any{
		map[string]any{"name": "香港", "type": "location", "navId": "default-tag-1"},
		map[string]any{"name": "自定义A", "type": "custom"},
		map[string]any{"name": "未知类型", "type": "bogus"},
	})
	got := getTagLibrary()
	if len(got) != 3 {
		t.Fatalf("library = %v, want 3 entries", libNames(got))
	}
	if got[0].Type != tagTypeLocation || got[0].NavID != "" {
		t.Fatalf("location entry = %+v, want type location with no navId", got[0])
	}
	if got[1].Type != tagTypeCustom || got[2].Type != tagTypeCustom {
		t.Fatalf("entries = %+v, want custom/custom", got[1:])
	}
}

// Location grouping: continent/country are stored on create (trimmed,
// empty allowed), kept on read, and dropped for non-location entries.
// Old data without the fields reads as empty (unclassified).
func TestLocationGroupingCreateAndRead(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	rec := callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"香港","type":"location","continent":" 亚洲 ","country":" 中国 "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("grouped create: status %d body %s", rec.Code, rec.Body.String())
	}
	ent := findTagEntry(getTagLibrary(), "香港")
	if ent == nil || ent.Continent != "亚洲" || ent.Country != "中国" {
		t.Fatalf("grouped entry = %+v, want continent 亚洲 country 中国", ent)
	}
	rec = callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"东京","type":"location"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("plain location create: status %d body %s", rec.Code, rec.Body.String())
	}
	// 东京 auto-recognizes 亚洲/日本/东京都.
	if ent := findTagEntry(getTagLibrary(), "东京"); ent == nil || ent.Continent != "亚洲" || ent.Country != "日本" || ent.State != "东京都" {
		t.Fatalf("auto-grouped entry = %+v, want 亚洲/日本/东京都", ent)
	}
	// Old data (no grouping fields) reads as empty; stray grouping on
	// nav/custom entries is dropped on read.
	setSetting(tagLibraryKey, []any{
		map[string]any{"name": "老地区", "type": "location"},
		map[string]any{"name": "自定义B", "type": "custom", "continent": "亚洲", "country": "中国"},
		map[string]any{"name": "标签 1", "type": "nav", "navId": "default-tag-1", "continent": "亚洲"},
	})
	got := getTagLibrary()
	if got[0].Continent != "" || got[0].Country != "" {
		t.Fatalf("old location entry = %+v, want empty grouping", got[0])
	}
	if got[1].Continent != "" || got[1].Country != "" {
		t.Fatalf("custom entry = %+v, want grouping dropped", got[1])
	}
	if got[2].Continent != "" || got[2].Country != "" || got[2].NavID != "default-tag-1" {
		t.Fatalf("nav entry = %+v, want grouping dropped but navId kept", got[2])
	}
}

// Renaming a location keeps its grouping; changing only the grouping
// updates the library entry and touches no product (products store just
// the region name).
func TestLocationRenameKeepsGroupingAndGroupingOnlyChange(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	if _, err := db.Exec(`INSERT INTO providers(id, name, slug) VALUES(1, 'P', 'p')`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, locations) VALUES(1, '机', 'm', '["香港","东京"]')`); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	rec := callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"香港","type":"location","continent":"亚洲","country":"中国"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("grouped create: status %d body %s", rec.Code, rec.Body.String())
	}
	// Rename without grouping fields: grouping is kept, locations sync.
	rec = callTagsHandler(t, handleAdminTagRename, "PUT", "/", token, `{"old":"香港","name":"香港特别行政区"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename: status %d body %s", rec.Code, rec.Body.String())
	}
	ent := findTagEntry(getTagLibrary(), "香港特别行政区")
	if ent == nil || ent.Continent != "亚洲" || ent.Country != "中国" {
		t.Fatalf("renamed entry = %+v, want grouping 亚洲/中国 kept", ent)
	}
	var locs string
	if err := db.QueryRow(`SELECT locations FROM products WHERE id = 1`).Scan(&locs); err != nil || locs != `["香港特别行政区","东京"]` {
		t.Fatalf("product locations after rename = %q (err %v), want [\"香港特别行政区\",\"东京\"]", locs, err)
	}
	// Grouping-only change: same name, new grouping — no product touched.
	rec = callTagsHandler(t, handleAdminTagRename, "PUT", "/", token, `{"old":"香港特别行政区","name":"香港特别行政区","continent":"亚洲","country":"香港"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("grouping-only change: status %d body %s", rec.Code, rec.Body.String())
	}
	out := tagsJSON(t, rec)
	if out["products_updated"] != float64(0) || out["topics_updated"] != float64(0) {
		t.Fatalf("grouping-only counts = %v, want products_updated 0 topics_updated 0", out)
	}
	ent = findTagEntry(getTagLibrary(), "香港特别行政区")
	if ent == nil || ent.Continent != "亚洲" || ent.Country != "香港" {
		t.Fatalf("entry after grouping change = %+v, want country 香港", ent)
	}
	if err := db.QueryRow(`SELECT locations FROM products WHERE id = 1`).Scan(&locs); err != nil || locs != `["香港特别行政区","东京"]` {
		t.Fatalf("product locations after grouping change = %q (err %v), want unchanged", locs, err)
	}
	// Clearing the grouping (empty strings sent explicitly) works too.
	rec = callTagsHandler(t, handleAdminTagRename, "PUT", "/", token, `{"old":"香港特别行政区","name":"香港特别行政区","continent":"","country":""}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("grouping clear: status %d body %s", rec.Code, rec.Body.String())
	}
	ent = findTagEntry(getTagLibrary(), "香港特别行政区")
	if ent == nil || ent.Continent != "" || ent.Country != "" {
		t.Fatalf("entry after grouping clear = %+v, want empty grouping", ent)
	}
}

// Renaming/deleting a "location" tag syncs product locations only —
// product tags are untouched, and no topic is touched.
func TestLocationRenameDeleteSyncsProductLocations(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	if _, err := db.Exec(`INSERT INTO providers(id, name, slug) VALUES(1, 'P', 'p')`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, tags, locations) VALUES(1, '机', 'm', '["自定义A"]', '["香港","东京"]')`); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	rec := callTagsHandler(t, handleAdminTagCreate, "POST", "/", token, `{"name":"香港","type":"location"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("location create: status %d body %s", rec.Code, rec.Body.String())
	}
	rec = callTagsHandler(t, handleAdminTagRename, "PUT", "/", token, `{"old":"香港","name":"香港特别行政区"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("location rename: status %d body %s", rec.Code, rec.Body.String())
	}
	out := tagsJSON(t, rec)
	if out["products_updated"] != float64(1) || out["topics_updated"] != float64(0) {
		t.Fatalf("rename counts = %v, want products_updated 1 topics_updated 0", out)
	}
	var locs, tags string
	if err := db.QueryRow(`SELECT locations, tags FROM products WHERE id = 1`).Scan(&locs, &tags); err != nil {
		t.Fatalf("read product: %v", err)
	}
	if locs != `["香港特别行政区","东京"]` {
		t.Fatalf("product locations after rename = %q, want [\"香港特别行政区\",\"东京\"]", locs)
	}
	if tags != `["自定义A"]` {
		t.Fatalf("product tags after location rename = %q, want [\"自定义A\"] (locations must not touch tags)", tags)
	}
	rec = callTagsHandler(t, handleAdminTagDelete, "DELETE", "/?name=香港特别行政区", token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("location delete: status %d body %s", rec.Code, rec.Body.String())
	}
	out = tagsJSON(t, rec)
	if out["products_updated"] != float64(1) || out["topics_updated"] != float64(0) {
		t.Fatalf("delete counts = %v, want products_updated 1 topics_updated 0", out)
	}
	if err := db.QueryRow(`SELECT locations, tags FROM products WHERE id = 1`).Scan(&locs, &tags); err != nil {
		t.Fatalf("read product: %v", err)
	}
	if locs != `["东京"]` {
		t.Fatalf("product locations after delete = %q, want [\"东京\"]", locs)
	}
	if tags != `["自定义A"]` {
		t.Fatalf("product tags after location delete = %q, want [\"自定义A\"]", tags)
	}
}

// Saving nav settings auto-creates a following tag for a topic that has
// none (the library page no longer offers creating "nav" tags by hand);
// a second save creates no duplicate, and a name already held by another
// entry is skipped silently.
func TestSyncNavTagChangesAutoCreatesFollowTag(t *testing.T) {
	openTestDB(t)
	old := getNavTags()
	items := getNavTags()
	items = append(items, navTag{ID: "new-topic", Label: strPtr("新专题"), Kind: "topic", Match: emptyMatch()})
	syncNavTagChanges(old, items)
	ent := findTagEntry(getTagLibrary(), "新专题")
	if ent == nil || ent.Type != tagTypeNav || ent.NavID != "new-topic" {
		t.Fatalf("library after sync = %+v, want a nav tag 新专题 bound to new-topic", getTagLibrary())
	}
	// Second sync: still exactly one following tag for the topic.
	syncNavTagChanges(items, items)
	count := 0
	for _, e := range getTagLibrary() {
		if e.Type == tagTypeNav && e.NavID == "new-topic" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("following tags for new-topic = %d, want 1", count)
	}
}

// Name collision: a custom tag already holds the topic label, so no
// following tag is created for that topic.
func TestSyncNavTagChangesSkipsTakenName(t *testing.T) {
	openTestDB(t)
	if _, code := createTagEntry("新专题", tagTypeCustom, "", "", ""); code != "" {
		t.Fatalf("create custom tag: %s", code)
	}
	old := getNavTags()
	items := getNavTags()
	items = append(items, navTag{ID: "new-topic", Label: strPtr("新专题"), Kind: "topic", Match: emptyMatch()})
	syncNavTagChanges(old, items)
	ent := findTagEntry(getTagLibrary(), "新专题")
	if ent == nil || ent.Type != tagTypeCustom {
		t.Fatalf("library after sync = %+v, want the custom 新专题 untouched and no nav tag", getTagLibrary())
	}
	for _, e := range getTagLibrary() {
		if e.Type == tagTypeNav && e.NavID == "new-topic" {
			t.Fatalf("nav tag created for new-topic despite the name being taken: %+v", e)
		}
	}
}

// Renaming a nav topic renames its following library tag (and the products
// carrying it); deleting a nav topic deletes its following library tags.
func TestNavTopicRenameDeleteSyncsLibrary(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	// Library tag following 标签 1, on one product.
	if _, code := createTagEntry("", tagTypeNav, "default-tag-1", "", ""); code != "" {
		t.Fatalf("create nav tag: %s", code)
	}
	if _, err := db.Exec(`INSERT INTO providers(id, name, slug) VALUES(1, 'P', 'p')`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, tags) VALUES(1, '机', 'm', '["特价优惠"]')`); err != nil {
		t.Fatalf("insert product: %v", err)
	}

	// Rename the topic via the admin nav PUT.
	items := getNavTags()
	for i := range items {
		if items[i].ID == "default-tag-1" {
			items[i].Label = strPtr("超值专区")
		}
	}
	body, _ := json.Marshal(map[string]any{"items": items})
	rec := callTagsHandler(t, handleAdminNavTagsPut, "PUT", "/", token, string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("nav PUT rename: status %d body %s", rec.Code, rec.Body.String())
	}
	// The renamed tag follows the new label; the other four placeholder
	// topics had no following tag, so sync auto-creates theirs too.
	if got := libNames(getTagLibrary()); len(got) != 5 || got[0] != "超值专区" || got[1] != "KVM VPS" || got[4] != "洛杉矶" {
		t.Fatalf("library after topic rename = %v, want [超值专区 KVM VPS 大内存 高性能 洛杉矶]", got)
	}
	var tags string
	if err := db.QueryRow(`SELECT tags FROM products WHERE id = 1`).Scan(&tags); err != nil || tags != `["超值专区"]` {
		t.Fatalf("product tags after topic rename = %q (err %v), want [\"超值专区\"]", tags, err)
	}

	// Delete the topic via the admin nav PUT.
	items = getNavTags()
	kept := []navTag{}
	for _, tg := range items {
		if tg.ID != "default-tag-1" {
			kept = append(kept, tg)
		}
	}
	body, _ = json.Marshal(map[string]any{"items": kept})
	rec = callTagsHandler(t, handleAdminNavTagsPut, "PUT", "/", token, string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("nav PUT delete: status %d body %s", rec.Code, rec.Body.String())
	}
	// The deleted topic's following tag is gone; the auto-created tags
	// for the other four placeholders stay.
	if got := libNames(getTagLibrary()); len(got) != 4 || got[0] != "KVM VPS" || got[3] != "洛杉矶" {
		t.Fatalf("library after topic delete = %v, want [KVM VPS 大内存 高性能 洛杉矶]", got)
	}
	if err := db.QueryRow(`SELECT tags FROM products WHERE id = 1`).Scan(&tags); err != nil || tags != `[]` {
		t.Fatalf("product tags after topic delete = %q (err %v), want []", tags, err)
	}
}

// Products carrying a "nav" tag belong to the bound topic; products with
// only custom tags belong to no topic; legacy keyword rules only classify
// products with no tags at all; a topic with no rules classifies nothing.
// (There is no separate category column on products — classification is
// computed from tags at query time, so no stored data needs recomputing.)
func TestTopicFilterTagClassification(t *testing.T) {
	openTestDB(t)
	if _, err := db.Exec(`INSERT INTO providers(id, name, slug) VALUES(1, 'P', 'p')`); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	insertProduct := func(name, slug, tags string) int64 {
		t.Helper()
		res, err := db.Exec(`INSERT INTO products(provider_id, name, slug, tags) VALUES(1, ?, ?, ?)`, name, slug, tags)
		if err != nil {
			t.Fatalf("insert product %s: %v", name, err)
		}
		id, _ := res.LastInsertId()
		return id
	}
	pNav := insertProduct("普通机器", "p-nav", `["标签 1"]`)
	pCustom := insertProduct("普通机器2", "p-custom", `["自定义A"]`)
	pUntaggedKW := insertProduct("CN2 机器", "p-kw", `[]`)
	pNavKW := insertProduct("CN2 机器 pro", "p-nav-kw", `["标签 1","自定义A"]`)
	pUntagged := insertProduct("普通", "p-plain", `[]`)

	// Library: 标签 1 follows topic default-tag-1; 自定义A is custom.
	setTagLibrary([]tagEntry{
		{Name: "标签 1", Type: tagTypeNav, NavID: "default-tag-1"},
		{Name: "自定义A", Type: tagTypeCustom},
	})
	// Stored nav list: defaults plus one keyword topic.
	items := getNavTags()
	items = append(items, navTag{ID: "kw", Label: strPtr("关键词"), Kind: "topic", Match: &navMatch{Keywords: []string{"CN2"}, Tags: []string{}, Virtualizations: []string{}, CPUModels: []string{}, DiskTypes: []string{}}})
	setSetting("nav_tags", items)

	ids := func(topicID string) []int64 {
		t.Helper()
		var where []string
		var params []any
		applyTopicFilter(topicID, &where, &params)
		q := `SELECT id FROM products p`
		if len(where) > 0 {
			q += " WHERE " + strings.Join(where, " AND ")
		}
		rows, err := db.Query(q, params...)
		if err != nil {
			t.Fatalf("topic %s query %q: %v", topicID, q, err)
		}
		defer rows.Close()
		out := []int64{}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatalf("scan: %v", err)
			}
			out = append(out, id)
		}
		return out
	}
	sameIDs := func(got, want []int64) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	// Tag-driven: only products carrying 标签 1.
	if got := ids("default-tag-1"); !sameIDs(got, []int64{pNav, pNavKW}) {
		t.Fatalf("topic 标签 1 = %v, want [%d %d]", got, pNav, pNavKW)
	}
	// Empty placeholder topic: nothing.
	if got := ids("default-tag-2"); len(got) != 0 {
		t.Fatalf("topic 标签 2 = %v, want empty", got)
	}
	// Keyword topic: only the untagged CN2 product — the custom-tagged
	// and nav-tagged CN2 products are decided by their tags, not keywords.
	if got := ids("kw"); !sameIDs(got, []int64{pUntaggedKW}) {
		t.Fatalf("topic kw = %v, want [%d]", got, pUntaggedKW)
	}
	// Custom-only product is in no topic at all.
	for _, topic := range []string{"default-tag-1", "default-tag-2", "kw"} {
		for _, id := range ids(topic) {
			if id == pCustom {
				t.Fatalf("custom-only product %d appears in topic %s, want no topic", pCustom, topic)
			}
		}
	}
	// Untagged plain product is in no topic either.
	for _, topic := range []string{"default-tag-1", "default-tag-2", "kw"} {
		for _, id := range ids(topic) {
			if id == pUntagged {
				t.Fatalf("untagged product %d appears in topic %s, want no topic", pUntagged, topic)
			}
		}
	}
	// Unknown topic: nothing.
	if got := ids("no-such-topic"); len(got) != 0 {
		t.Fatalf("unknown topic = %v, want empty", got)
	}
}

// Regression (audit #9): rename counts come from RowsAffected, and a
// mid-rename failure rolls back library + products + topics together.
func TestTagRenameCountsAndRollback(t *testing.T) {
	openTestDB(t)
	token := createTagsAdmin(t)
	setTagLibrary([]tagEntry{{Name: "旧标签", Type: tagTypeCustom}})
	items := getNavTags()
	items = append(items, navTag{ID: "topic-x", Label: strPtr("专题X"), Kind: "topic",
		Match: &navMatch{Keywords: []string{}, Tags: []string{"旧标签"}, Virtualizations: []string{}, CPUModels: []string{}, DiskTypes: []string{}}})
	setSetting("nav_tags", items)
	if _, err := db.Exec(`INSERT INTO providers(id, name, slug) VALUES(1, 'P', 'p')`); err != nil {
		t.Fatal(err)
	}
	for i, tags := range []string{`["旧标签"]`, `["旧标签","其他"]`, `["其他"]`} {
		if _, err := db.Exec(`INSERT INTO products(provider_id, name, slug, tags) VALUES(1, ?, ?, ?)`,
			"机", "m"+string(rune('1'+i)), tags); err != nil {
			t.Fatal(err)
		}
	}
	rec := callTagsHandler(t, handleAdminTagRename, "POST", "/", token, `{"old":"旧标签","name":"新标签"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", rec.Code, rec.Body.String())
	}
	out := tagsJSON(t, rec)
	if out["products_updated"] != float64(2) || out["topics_updated"] != float64(1) {
		t.Fatalf("counts = %v/%v, want 2/1", out["products_updated"], out["topics_updated"])
	}

	// Force product updates to fail: the rename must roll back fully.
	if _, err := db.Exec(`CREATE TRIGGER fail_product_update BEFORE UPDATE ON products
		BEGIN SELECT RAISE(ABORT, 'boom'); END`); err != nil {
		t.Fatal(err)
	}
	rec = callTagsHandler(t, handleAdminTagRename, "POST", "/", token, `{"old":"新标签","name":"又改名"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("rename with failing product update: %d %s, want 500", rec.Code, rec.Body.String())
	}
	if findTagEntry(getTagLibrary(), "新标签") == nil || findTagEntry(getTagLibrary(), "又改名") != nil {
		t.Fatalf("library changed despite rollback: %+v", getTagLibrary())
	}
	var tags string
	if err := db.QueryRow(`SELECT tags FROM products WHERE slug='m1'`).Scan(&tags); err != nil || tags != `["新标签"]` {
		t.Fatalf("product tags changed despite rollback: %q err=%v", tags, err)
	}
	for _, tg := range getNavTags() {
		if tg.ID == "topic-x" && (len(tg.Match.Tags) != 1 || tg.Match.Tags[0] != "新标签") {
			t.Fatalf("topic tags changed despite rollback: %+v", tg.Match.Tags)
		}
	}
	// Delete under the same failure also rolls back.
	rec = callTagsHandler(t, handleAdminTagDelete, "DELETE", "/?name=新标签", token, "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("delete with failing product update: %d %s, want 500", rec.Code, rec.Body.String())
	}
	if findTagEntry(getTagLibrary(), "新标签") == nil {
		t.Fatalf("library lost tag despite delete rollback: %+v", getTagLibrary())
	}
}

// The location library seeds once from the datacenter-city catalog;
// deleted cities stay deleted on later starts.
func TestSeedLocationLibraryOnce(t *testing.T) {
	openTestDB(t)
	seedLocationLibrary()
	tags := getTagLibrary()
	locs := 0
	for _, e := range tags {
		if e.Type == tagTypeLocation {
			locs++
			if e.Continent == "" || e.Country == "" {
				t.Fatalf("seeded location %q missing grouping: %+v", e.Name, e)
			}
		}
	}
	if locs != len(locCityInfo) {
		t.Fatalf("seeded %d locations, want %d", locs, len(locCityInfo))
	}
	// Delete one, re-seed: it must not come back.
	kept := []tagEntry{}
	for _, e := range tags {
		if e.Name != "Los Angeles" {
			kept = append(kept, e)
		}
	}
	setTagLibrary(kept)
	seedLocationLibrary()
	for _, e := range getTagLibrary() {
		if e.Name == "Los Angeles" {
			t.Fatal("deleted location resurrected by re-seed")
		}
	}
}
