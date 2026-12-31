// Navigation tags (admin-manageable).
// kind: 'home' | 'topic' | 'providers' | 'ranking' | 'subscriptions'.
// There is no 'admin' kind any more: the 管理 link lives in the
// account-name dropdown (frontend renderAuthLinks), not the top nav, so
// defaults exclude it and stored lists still containing one have it
// filtered out on read (getNavTags) and dropped on save (cleanNavTags).
// A topic matches a product when ANY non-empty criterion group matches
// (keywords are checked against name/tags/cpu_model/disk_type/virtualization)
// AND the price bounds hold. Labels of built-in tags are i18n keys; a custom
// tag stores a raw label string instead.
package main

import (
	"encoding/json"
	"log"
	"strconv"
	"strings"
)

type navMatch struct {
	Keywords        []string `json:"keywords"`
	Tags            []string `json:"tags"`
	Virtualizations []string `json:"virtualizations"`
	CPUModels       []string `json:"cpuModels"`
	DiskTypes       []string `json:"diskTypes"`
	MinPrice        *float64 `json:"minPrice"`
	MaxPrice        *float64 `json:"maxPrice"`
}

type navTag struct {
	ID       string    `json:"id"`
	LabelKey *string   `json:"labelKey,omitempty"`
	Label    *string   `json:"label,omitempty"`
	Kind     string    `json:"kind"`
	TitleKey *string   `json:"titleKey,omitempty"`
	Title    *string   `json:"title,omitempty"`
	DescKey  *string   `json:"descKey,omitempty"`
	Desc     *string   `json:"desc,omitempty"`
	Match    *navMatch `json:"match,omitempty"`
}

func emptyMatch() *navMatch {
	return &navMatch{Keywords: []string{}, Tags: []string{}, Virtualizations: []string{}, CPUModels: []string{}, DiskTypes: []string{}}
}

func defaultNavTags() []navTag {
	// Defaults are 首页, the 5 placeholder topic tags ("标签 1".."标签 5"),
	// then 商家 and 排行 — providers/ranking always come after the tags.
	// There are no built-in keyword topics any more (budget/premium/
	// performance/dedicated/unlock/routes were removed): nav categories
	// are now driven by library tags bound to a topic, so a fresh install
	// starts with exactly 5 topic tags and the admin adds more by hand.
	// Stored nav lists are left untouched — an admin who saved the old
	// defaults can delete the topics they no longer want in Settings ->
	// Navigation. No "alerts" (myAlerts) entry here: the alerts link lives
	// in the account-name dropdown (renderAuthLinks), not the top nav, so
	// the top bar doesn't duplicate it. Stored nav_tags lists that still
	// contain a kind='subscriptions' item are filtered out in renderNav.
	// No "admin" entry either: 管理 lives in the account-name dropdown.
	tags := []navTag{
		{ID: "home", LabelKey: strPtr("home"), Kind: "home"},
	}
	tags = append(tags, defaultPlaceholderNavTags()...)
	tags = append(tags, []navTag{
		{ID: "providers", LabelKey: strPtr("providers"), Kind: "providers"},
	}...)
	return tags
}

// defaultPlaceholderNavTags are 5 placeholder topic tags shipped as
// defaults. The names are placeholders ("标签 1".."标签 5" — only the first
// two were given as examples, the rest follow the same pattern); the admin
// can rename, delete or reorder them in Settings -> Navigation like any
// custom topic tag. They carry an empty match (no filter): a placeholder
// topic lists only products carrying a library tag bound to it, so it
// starts empty until the admin binds a tag in the tag library and checks
// that tag on products.
func defaultPlaceholderNavTags() []navTag {
	labels := []string{"特价优惠", "KVM VPS", "大内存", "高性能", "洛杉矶"}
	tags := make([]navTag, 0, 5)
	for i := 1; i <= 5; i++ {
		label := labels[i-1]
		tags = append(tags, navTag{
			ID:    "default-tag-" + strconv.Itoa(i),
			Label: strPtr(label),
			Kind:  "topic",
			Match: emptyMatch(),
		})
	}
	return tags
}

// ensureDefaultNavTags appends the 5 placeholder tags to a stored nav_tags
// list that predates them (e.g. upgraded from an older version), exactly
// once. Fresh installs need no migration: defaultNavTags() already includes
// them while no list is stored. The "nav_default_tags_seeded" flag records
// that the one-time migration ran, so a placeholder the admin later deletes
// is not resurrected by the next restart; an explicit admin save of the nav
// list sets the same flag.
func ensureDefaultNavTags() {
	if v, ok := getSettingRaw("nav_default_tags_seeded"); ok && v == "1" {
		return
	}
	raw, ok := getSettingRaw("nav_tags")
	if !ok || strings.TrimSpace(raw) == "" {
		if err := setSettingChecked("nav_default_tags_seeded", "1"); err != nil {
			log.Printf("navtags: set seeded flag: %v", err)
		}
		return
	}
	var tags []navTag
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		// Corrupt stored list: getNavTags falls back to defaults.
		// Mark seeded so we do not retry (and re-log) every restart.
		log.Printf("navtags: stored nav_tags is not valid JSON: %v", err)
		if err := setSettingChecked("nav_default_tags_seeded", "1"); err != nil {
			log.Printf("navtags: set seeded flag: %v", err)
		}
		return
	}
	haveID := map[string]bool{}
	haveLabel := map[string]bool{}
	for _, t := range tags {
		haveID[t.ID] = true
		if t.Label != nil {
			haveLabel[*t.Label] = true
		}
	}
	changed := false
	for _, ph := range defaultPlaceholderNavTags() {
		if haveID[ph.ID] || haveLabel[*ph.Label] {
			continue
		}
		tags = append(tags, ph)
		changed = true
	}
	if changed {
		if err := setSettingChecked("nav_tags", tags); err != nil {
			// Leave the seeded flag unset so the migration retries
			// on the next restart instead of being lost.
			log.Printf("navtags: append default placeholders: %v", err)
			return
		}
	}
	if err := setSettingChecked("nav_default_tags_seeded", "1"); err != nil {
		log.Printf("navtags: set seeded flag: %v", err)
	}
}

// parseNavTagsRaw parses a stored nav_tags value, dropping legacy
// kind='admin' items (管理 moved to the account dropdown) and items
// with no id. ok=false when nothing usable remains, so callers fall
// back to defaults instead of rendering an empty nav.
func parseNavTagsRaw(raw string) ([]navTag, bool) {
	if strings.TrimSpace(raw) == "" {
		return nil, false
	}
	var tags []navTag
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return nil, false
	}
	kept := []navTag{}
	for _, t := range tags {
		if t.Kind == "admin" || strings.TrimSpace(t.ID) == "" {
			continue
		}
		kept = append(kept, t)
	}
	if len(kept) == 0 {
		return nil, false
	}
	return kept, true
}

// getNavTags returns the stored tags, or the default set when none are saved.
func getNavTags() []navTag {
	if v, ok := getSettingRaw("nav_tags"); ok {
		if tags, ok := parseNavTagsRaw(v); ok {
			out := []navTag{}
			for _, t := range tags {
				if t.Kind == "admin" || t.Kind == "ranking" {
					continue
				}
				out = append(out, t)
			}
			return out
		}
	}
	return defaultNavTags()
}

func navTagsCustomized() bool {
	if v, ok := getSettingRaw("nav_tags"); ok {
		_, ok := parseNavTagsRaw(v)
		return ok
	}
	return false
}

func findNavTag(id string) *navTag {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil
	}
	for _, t := range getNavTags() {
		if t.ID == id {
			tag := t
			return &tag
		}
	}
	return nil
}

// applyTopicFilter pushes SQL conditions for one topic tag into the product
// query builder.
//
// Classification is decided by the tags a product carries ("勾选标签自动
// 分类"):
//   - a product carrying a library tag bound to this topic (type "nav",
//     navId == topic id) belongs to the topic;
//   - a product carrying only custom tags belongs to no topic;
//   - the topic's legacy match rules (keywords, tag names, virtualization,
//     CPU/disk, price bounds) only apply to products that carry no tags at
//     all, so a tagged product is never pulled into extra topics by a
//     keyword its name happens to contain — tags win on conflict.
//
// A topic with neither bound tags nor legacy rules classifies nothing
// (previously an empty match listed every product).
func applyTopicFilter(topicID string, where *[]string, params *[]any) {
	tag := findNavTag(topicID)
	if tag == nil || tag.Kind != "topic" || tag.Match == nil {
		*where = append(*where, "1 = 0")
		return
	}
	m := tag.Match
	bound := navBoundTagNames(topicID)
	hasLegacy := len(m.Keywords) > 0 || len(m.Tags) > 0 || len(m.Virtualizations) > 0 ||
		len(m.CPUModels) > 0 || len(m.DiskTypes) > 0 || m.MinPrice != nil || m.MaxPrice != nil
	if len(bound) == 0 && !hasLegacy {
		*where = append(*where, "1 = 0")
		return
	}
	clauses := []string{}
	if len(bound) > 0 {
		qs := make([]string, len(bound))
		for i := range qs {
			qs[i] = "?"
		}
		clauses = append(clauses, `EXISTS (SELECT 1 FROM json_each(p.tags) WHERE value IN (`+strings.Join(qs, ",")+`))`)
		for _, n := range bound {
			*params = append(*params, n)
		}
	}
	if hasLegacy {
		if cond, lp := legacyTopicCondition(m); cond != "" {
			clauses = append(clauses, `(json_array_length(COALESCE(p.tags,'[]')) = 0 AND `+cond+`)`)
			*params = append(*params, lp...)
		}
	}
	if len(clauses) == 0 {
		// Legacy rules existed on paper but every criterion was
		// empty/invalid after filtering: classify nothing rather
		// than emitting "()" or matching everything.
		*where = append(*where, "1 = 0")
		return
	}
	*where = append(*where, "("+strings.Join(clauses, " OR ")+")")
}

// legacyTopicCondition builds the pre-tag-classification match for a topic
// (keywords, tag names, virtualizations, CPU models, disk types, plus price
// bounds) as a single SQL condition. It mirrors the old applyTopicFilter
// body; callers guard it so it only sees untagged products.
func legacyTopicCondition(m *navMatch) (string, []any) {
	ors := []string{}
	params := []any{}
	kwFields := `(p.name LIKE ? OR p.tags LIKE ? OR p.cpu_model LIKE ? OR p.disk_type LIKE ? OR p.virtualization LIKE ?)`
	for _, kw := range capStrs(m.Keywords, len(m.Keywords)) {
		ors = append(ors, kwFields)
		v := "%" + kw + "%"
		params = append(params, v, v, v, v, v)
	}
	if tags := capStrs(m.Tags, len(m.Tags)); len(tags) > 0 {
		parts := []string{}
		for range tags {
			parts = append(parts, `EXISTS (SELECT 1 FROM json_each(p.tags) WHERE value = ?)`)
		}
		ors = append(ors, "("+strings.Join(parts, " OR ")+")")
		for _, t := range tags {
			params = append(params, t)
		}
	}
	inClause := func(column string, values []string) {
		values = capStrs(values, len(values))
		if len(values) == 0 {
			return
		}
		qs := make([]string, len(values))
		for i := range qs {
			qs[i] = "?"
		}
		ors = append(ors, column+" IN ("+strings.Join(qs, ",")+")")
		for _, t := range values {
			params = append(params, t)
		}
	}
	inClause("p.virtualization", m.Virtualizations)
	inClause("p.cpu_model", m.CPUModels)
	inClause("p.disk_type", m.DiskTypes)
	conds := []string{}
	if len(ors) > 0 {
		conds = append(conds, "("+strings.Join(ors, " OR ")+")")
	}
	monthly := `COALESCE(p.price_month, p.price_year / 12.0)`
	if m.MinPrice != nil && validPricePtr(m.MinPrice) {
		conds = append(conds, monthly+" >= ?")
		params = append(params, *m.MinPrice)
	}
	if m.MaxPrice != nil && validPricePtr(m.MaxPrice) {
		conds = append(conds, monthly+" <= ?")
		params = append(params, *m.MaxPrice)
	}
	return strings.Join(conds, " AND "), params
}

// cleanNavTags mirrors the Node admin PUT cleaning: validate kinds, truncate
// fields, cap array sizes, keep ids unique, keep at least one home tag.
func cleanNavTags(items []navTag) []navTag {
	clean := []navTag{}
	validKinds := map[string]bool{"home": true, "topic": true, "providers": true, "subscriptions": true}
	for _, t := range items {
		// 'admin' is dropped on save too, so a stored 管理 item is gone
		// for good once the admin saves the nav settings.
		if t.Kind == "admin" || t.Kind == "ranking" {
			continue
		}
		kind := t.Kind
		if !validKinds[kind] {
			kind = "topic"
		}
		id := strings.TrimSpace(t.ID)
		if id == "" {
			lbl := ""
			if t.Label != nil {
				lbl = *t.Label
			}
			id = slugify(lbl)
			if id == "" {
				id = "tag"
			}
		}
		tag := navTag{ID: truncateRunes(id, 40), Kind: kind}
		if t.LabelKey != nil {
			tag.LabelKey = t.LabelKey
		}
		if t.Label != nil {
			tag.Label = strPtr(truncateRunes(strings.TrimSpace(*t.Label), 40))
		}
		if kind == "topic" {
			if t.TitleKey != nil {
				tag.TitleKey = t.TitleKey
			}
			if t.Title != nil {
				tag.Title = strPtr(truncateRunes(strings.TrimSpace(*t.Title), 60))
			}
			if t.DescKey != nil {
				tag.DescKey = t.DescKey
			}
			if t.Desc != nil {
				tag.Desc = strPtr(truncateRunes(strings.TrimSpace(*t.Desc), 200))
			}
			m := emptyMatch()
			if t.Match != nil {
				m.Keywords = capStrs(t.Match.Keywords, 20)
				m.Tags = capStrs(t.Match.Tags, 20)
				m.Virtualizations = capStrs(t.Match.Virtualizations, 10)
				m.CPUModels = capStrs(t.Match.CPUModels, 10)
				m.DiskTypes = capStrs(t.Match.DiskTypes, 10)
				// Drop non-finite/negative bounds; an inverted range
				// is swapped rather than matching nothing forever.
				if validPricePtr(t.Match.MinPrice) {
					m.MinPrice = t.Match.MinPrice
				}
				if validPricePtr(t.Match.MaxPrice) {
					m.MaxPrice = t.Match.MaxPrice
				}
				if m.MinPrice != nil && m.MaxPrice != nil && *m.MinPrice > *m.MaxPrice {
					m.MinPrice, m.MaxPrice = m.MaxPrice, m.MinPrice
				}
			}
			tag.Match = m
		}
		clean = append(clean, tag)
	}
	// Deterministic de-duplication (the old random suffix could itself
	// collide, and truncation above can make distinct ids equal).
	seen := map[string]bool{}
	for i := range clean {
		base := clean[i].ID
		id := base
		for n := 2; seen[id]; n++ {
			suffix := "-" + strconv.Itoa(n)
			id = truncateRunes(base, 40-len(suffix)) + suffix
		}
		clean[i].ID = id
		seen[id] = true
	}
	hasHome := false
	for _, t := range clean {
		if t.Kind == "home" {
			hasHome = true
		}
	}
	if !hasHome {
		clean = append([]navTag{{ID: "home", LabelKey: strPtr("home"), Kind: "home"}}, clean...)
	}
	return clean
}

// capStrs trims, drops empties, de-duplicates (first occurrence wins)
// and caps the list at n entries. Empty criteria must never reach the
// topic filter, where "" would LIKE-match every product.
func capStrs(in []string, n int) []string {
	out := []string{}
	if n <= 0 {
		return out
	}
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= n {
			break
		}
	}
	return out
}
