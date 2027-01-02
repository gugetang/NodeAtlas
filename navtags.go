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
	"math/rand"
	"strconv"
	"strings"
)

type navMatch struct {
	Keywords        []string `json:"keywords"`
	Tags            []string `json:"tags"`
	Virtualizations []string `json:"virtualizations"`
	CPUModels       []string `json:"cpuModels"`
	DiskTypes       []string `json:"diskTypes"`
	Locations       []string `json:"locations,omitempty"`
	MinRAMMB        *int64   `json:"minRamMb,omitempty"`
	MinCPU          *int64   `json:"minCpu,omitempty"`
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
	Enabled  *bool     `json:"enabled,omitempty"`
	LabelI18n map[string]string `json:"labelI18n,omitempty"`
	TitleI18n map[string]string `json:"titleI18n,omitempty"`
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

// defaultPlaceholderNavTags are the 5 default topic tags. They carry
// real match rules so a fresh install's nav menu lists products
// immediately (the previous empty-match placeholders showed an empty
// page until an admin bound library tags by hand). The admin can
// rename, delete or reorder them in Settings -> Navigation.
func defaultPlaceholderNavTags() []navTag {
	mk := func(id, label string, m *navMatch) navTag {
		if m.Keywords == nil {
			m.Keywords = []string{}
		}
		if m.Tags == nil {
			m.Tags = []string{}
		}
		if m.Virtualizations == nil {
			m.Virtualizations = []string{}
		}
		if m.CPUModels == nil {
			m.CPUModels = []string{}
		}
		if m.DiskTypes == nil {
			m.DiskTypes = []string{}
		}
		return navTag{ID: id, Label: strPtr(label), Kind: "topic", Match: m}
	}
	ram4096 := int64(4096)
	cpu4 := int64(4)
	return []navTag{
		mk("default-tag-1", "特价优惠", &navMatch{Keywords: []string{"Special", "特价", "优惠"}, Tags: []string{"special", "restock-watch"}}),
		mk("default-tag-2", "KVM VPS", &navMatch{Virtualizations: []string{"KVM"}}),
		mk("default-tag-3", "大内存", &navMatch{MinRAMMB: &ram4096}),
		mk("default-tag-4", "高性能", &navMatch{MinCPU: &cpu4}),
		mk("default-tag-5", "洛杉矶", &navMatch{Locations: []string{"Los Angeles"}}),
	}
}

func navMatchEmpty(m *navMatch) bool {
	return m == nil || (len(m.Keywords) == 0 && len(m.Tags) == 0 && len(m.Virtualizations) == 0 &&
		len(m.CPUModels) == 0 && len(m.DiskTypes) == 0 && len(m.Locations) == 0 &&
		m.MinRAMMB == nil && m.MinCPU == nil && m.MinPrice == nil && m.MaxPrice == nil)
}

// ensureDefaultNavTags appends the 5 placeholder tags to a stored nav_tags
// list that predates them (e.g. upgraded from an older version), exactly
// once. Fresh installs need no migration: defaultNavTags() already includes
// them while no list is stored. The "nav_default_tags_seeded" flag records
// that the one-time migration ran, so a placeholder the admin later deletes
// is not resurrected by the next restart; an explicit admin save of the nav
// list sets the same flag.
func ensureDefaultNavTags() {
	// Upgrade stored empty-match placeholder topics to the real default
	// rules once: a nav item that lists nothing is a bug from the
	// user's seat. Custom labels are kept; only the match is filled.
	if v, ok := getSettingRaw("nav_topics_v2"); !ok || v != "1" {
		if raw, ok := getSettingRaw("nav_tags"); ok && strings.TrimSpace(raw) != "" {
			var tags []navTag
			if err := json.Unmarshal([]byte(raw), &tags); err == nil {
				defaults := map[string]navTag{}
				for _, d := range defaultPlaceholderNavTags() {
					defaults[d.ID] = d
				}
				changed := false
				for i := range tags {
					d, isDefault := defaults[tags[i].ID]
					if !isDefault || tags[i].Kind != "topic" || !navMatchEmpty(tags[i].Match) {
						continue
					}
					tags[i].Match = d.Match
					if tags[i].Label == nil || strings.TrimSpace(*tags[i].Label) == "" ||
						strings.HasPrefix(*tags[i].Label, "标签 ") {
						tags[i].Label = d.Label
					}
					changed = true
				}
				if changed {
					setSetting("nav_tags", tags)
				}
			}
		}
		setSetting("nav_topics_v2", "1")
	}
	if v, ok := getSettingRaw("nav_default_tags_seeded"); ok && v == "1" {
		return
	}
	raw, ok := getSettingRaw("nav_tags")
	if !ok || strings.TrimSpace(raw) == "" {
		setSetting("nav_default_tags_seeded", "1")
		return
	}
	var tags []navTag
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		setSetting("nav_default_tags_seeded", "1")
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
		setSetting("nav_tags", tags)
	}
	setSetting("nav_default_tags_seeded", "1")
}

// getNavTags returns the stored tags, or the default set when none are saved.
// A stored kind='admin' item is dropped on read: 管理 moved to the
// account-name dropdown, so the top nav no longer shows it even before
// the admin next saves the nav settings.
func getNavTags() []navTag {
	if v, ok := getSettingRaw("nav_tags"); ok && v != "" {
		var tags []navTag
		if err := json.Unmarshal([]byte(v), &tags); err == nil && len(tags) > 0 {
			kept := tags[:0]
			for _, t := range tags {
				if t.Kind != "admin" && t.Kind != "ranking" {
					kept = append(kept, t)
				}
			}
			return withLabelI18n(kept)
		}
	}
	return withLabelI18n(defaultNavTags())
}

func navTagsCustomized() bool {
	if v, ok := getSettingRaw("nav_tags"); ok && v != "" {
		var tags []navTag
		if err := json.Unmarshal([]byte(v), &tags); err == nil && len(tags) > 0 {
			return true
		}
	}
	return false
}

func findNavTag(id string) *navTag {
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
	hasLegacy := !navMatchEmpty(m)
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
			clauses = append(clauses, `(`+cond+`)`)
			*params = append(*params, lp...)
		}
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
	for _, kw := range m.Keywords {
		// Keywords only classify untagged products (tags win on
		// conflict); spec/location/tag criteria below apply to every
		// product, tagged or not.
		ors = append(ors, `(json_array_length(COALESCE(p.tags,'[]')) = 0 AND `+kwFields+`)`)
		v := "%" + kw + "%"
		params = append(params, v, v, v, v, v)
	}
	if len(m.Tags) > 0 {
		parts := []string{}
		for range m.Tags {
			parts = append(parts, `EXISTS (SELECT 1 FROM json_each(p.tags) WHERE value = ?)`)
		}
		ors = append(ors, "("+strings.Join(parts, " OR ")+")")
		for _, t := range m.Tags {
			params = append(params, t)
		}
	}
	if len(m.Virtualizations) > 0 {
		qs := make([]string, len(m.Virtualizations))
		for i := range qs {
			qs[i] = "?"
		}
		ors = append(ors, "p.virtualization IN ("+strings.Join(qs, ",")+")")
		for _, t := range m.Virtualizations {
			params = append(params, t)
		}
	}
	if len(m.CPUModels) > 0 {
		qs := make([]string, len(m.CPUModels))
		for i := range qs {
			qs[i] = "?"
		}
		ors = append(ors, "p.cpu_model IN ("+strings.Join(qs, ",")+")")
		for _, t := range m.CPUModels {
			params = append(params, t)
		}
	}
	if len(m.DiskTypes) > 0 {
		qs := make([]string, len(m.DiskTypes))
		for i := range qs {
			qs[i] = "?"
		}
		ors = append(ors, "p.disk_type IN ("+strings.Join(qs, ",")+")")
		for _, t := range m.DiskTypes {
			params = append(params, t)
		}
	}
	if len(m.Locations) > 0 {
		parts := []string{}
		for range m.Locations {
			parts = append(parts, `EXISTS (SELECT 1 FROM json_each(p.locations) WHERE value = ?)`)
		}
		ors = append(ors, "("+strings.Join(parts, " OR ")+")")
		for _, t := range m.Locations {
			params = append(params, t)
		}
	}
	conds := []string{}
	if len(ors) > 0 {
		conds = append(conds, "("+strings.Join(ors, " OR ")+")")
	}
	if m.MinRAMMB != nil {
		conds = append(conds, "p.ram_mb >= ?")
		params = append(params, *m.MinRAMMB)
	}
	if m.MinCPU != nil {
		conds = append(conds, "p.cpu >= ?")
		params = append(params, *m.MinCPU)
	}
	monthly := `COALESCE(p.price_month, p.price_year / 12.0)`
	if m.MinPrice != nil {
		conds = append(conds, monthly+" >= ?")
		params = append(params, *m.MinPrice)
	}
	if m.MaxPrice != nil {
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
		if t.Kind == "admin" {
			continue
		}
		kind := t.Kind
		if !validKinds[kind] {
			kind = "topic"
		}
		id := t.ID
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
		tag := navTag{ID: truncateRunes(id, 40), Kind: kind, Enabled: t.Enabled}
		if t.LabelKey != nil {
			tag.LabelKey = t.LabelKey
		}
		if t.Label != nil {
			tag.Label = strPtr(truncateRunes(*t.Label, 40))
		}
		if kind == "topic" {
			if t.TitleKey != nil {
				tag.TitleKey = t.TitleKey
			}
			if t.Title != nil {
				tag.Title = strPtr(truncateRunes(*t.Title, 60))
			}
			if t.DescKey != nil {
				tag.DescKey = t.DescKey
			}
			if t.Desc != nil {
				tag.Desc = strPtr(truncateRunes(*t.Desc, 200))
			}
			m := emptyMatch()
			if t.Match != nil {
				m.Keywords = capStrs(t.Match.Keywords, 20)
				m.Tags = capStrs(t.Match.Tags, 20)
				m.Virtualizations = capStrs(t.Match.Virtualizations, 10)
				m.CPUModels = capStrs(t.Match.CPUModels, 10)
				m.DiskTypes = capStrs(t.Match.DiskTypes, 10)
				// Locations / MinRAMMB / MinCPU carry the built-in
				// 大内存 / 高性能 / 洛杉矶 rules; dropping them here
				// silently destroyed those topics on any nav save.
				m.Locations = capStrs(t.Match.Locations, 20)
				if t.Match.MinRAMMB != nil && *t.Match.MinRAMMB >= 0 {
					v := *t.Match.MinRAMMB
					m.MinRAMMB = &v
				}
				if t.Match.MinCPU != nil && *t.Match.MinCPU >= 0 {
					v := *t.Match.MinCPU
					m.MinCPU = &v
				}
				m.MinPrice = t.Match.MinPrice
				m.MaxPrice = t.Match.MaxPrice
			}
			tag.Match = m
		}
		clean = append(clean, tag)
	}
	seen := map[string]bool{}
	for i := range clean {
		if seen[clean[i].ID] {
			clean[i].ID = clean[i].ID + "-" + strconv.Itoa(rand.Intn(1000))
		}
		seen[clean[i].ID] = true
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

func capStrs(in []string, n int) []string {
	out := []string{}
	if in == nil {
		return out
	}
	for _, s := range in {
		out = append(out, s)
		if len(out) >= n {
			break
		}
	}
	return out
}

func withLabelI18n(tags []navTag) []navTag {
	cache := getLabelTranslations()
	for i := range tags {
		if tags[i].Label != nil {
			if tr := cache[*tags[i].Label]; len(tr) > 0 { tags[i].LabelI18n = tr }
		}
		if tags[i].Title != nil {
			if tr := cache[*tags[i].Title]; len(tr) > 0 { tags[i].TitleI18n = tr }
		}
	}
	return tags
}
