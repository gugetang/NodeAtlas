// Navigation tags (admin-manageable).
// kind: 'home' | 'topic' | 'providers' | 'ranking' | 'subscriptions' | 'admin'.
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
	mk := func(id, labelKey, titleKey, descKey string, match *navMatch) navTag {
		return navTag{ID: id, LabelKey: strPtr(labelKey), Kind: "topic", TitleKey: strPtr(titleKey), DescKey: strPtr(descKey), Match: match}
	}
	budget := emptyMatch()
	budget.MaxPrice = floatPtr(2)
	premium := emptyMatch()
	premium.Keywords = []string{"Premium CN", "High Value", "CN2", "9929"}
	performance := emptyMatch()
	performance.Keywords = []string{"EPYC", "Ryzen", "NVMe"}
	dedicated := emptyMatch()
	dedicated.Keywords = []string{"Dedicated", "独服"}
	unlock := emptyMatch()
	unlock.Keywords = []string{"Netflix", "Disney", "解锁", "Unlock", "流媒体"}
	routes := emptyMatch()
	routes.Keywords = []string{"CN2", "BGP", "9929", "CMIN2", "Premium CN"}
	base := []navTag{
		{ID: "home", LabelKey: strPtr("home"), Kind: "home"},
		mk("budget", "navBudget", "navBudget", "navBudgetDesc", budget),
		mk("premium", "navPremium", "navPremium", "navPremiumDesc", premium),
		mk("performance", "navPerformance", "navPerformance", "navPerformanceDesc", performance),
		mk("dedicated", "navDedicated", "navDedicated", "navDedicatedDesc", dedicated),
		mk("unlock", "navUnlock", "navUnlock", "navUnlockDesc", unlock),
		mk("routes", "navRoutes", "navRoutes", "navRoutesDesc", routes),
		{ID: "providers", LabelKey: strPtr("providers"), Kind: "providers"},
		{ID: "ranking", LabelKey: strPtr("ranking"), Kind: "ranking"},
		// No "alerts" (myAlerts) entry here: the alerts link lives in the
		// account-name dropdown (renderAuthLinks), not the top nav, so the
		// top bar doesn't duplicate it. Stored nav_tags lists that still
		// contain a kind='subscriptions' item are filtered out in renderNav.
		{ID: "admin", LabelKey: strPtr("admin"), Kind: "admin"},
	}
	return append(base, defaultPlaceholderNavTags()...)
}

// defaultPlaceholderNavTags are 5 placeholder topic tags shipped as
// defaults. The names are placeholders ("标签 1".."标签 5" — only the first
// two were given as examples, the rest follow the same pattern); the admin
// can rename, delete or reorder them in Settings -> Navigation like any
// custom topic tag. They carry an empty match (no filter), so a placeholder
// topic page lists all products until the admin sets match rules.
func defaultPlaceholderNavTags() []navTag {
	tags := make([]navTag, 0, 5)
	for i := 1; i <= 5; i++ {
		label := "标签 " + strconv.Itoa(i)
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
func getNavTags() []navTag {
	if v, ok := getSettingRaw("nav_tags"); ok && v != "" {
		var tags []navTag
		if err := json.Unmarshal([]byte(v), &tags); err == nil && len(tags) > 0 {
			return tags
		}
	}
	return defaultNavTags()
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
// query builder (mirrors Node's applyTopicFilter).
func applyTopicFilter(topicID string, where *[]string, params *[]any) {
	tag := findNavTag(topicID)
	if tag == nil || tag.Kind != "topic" || tag.Match == nil {
		*where = append(*where, "1 = 0")
		return
	}
	m := tag.Match
	ors := []string{}
	kwFields := `(p.name LIKE ? OR p.tags LIKE ? OR p.cpu_model LIKE ? OR p.disk_type LIKE ? OR p.virtualization LIKE ?)`
	for _, kw := range m.Keywords {
		ors = append(ors, kwFields)
		v := "%" + kw + "%"
		*params = append(*params, v, v, v, v, v)
	}
	if len(m.Tags) > 0 {
		parts := []string{}
		for range m.Tags {
			parts = append(parts, `EXISTS (SELECT 1 FROM json_each(p.tags) WHERE value = ?)`)
		}
		ors = append(ors, "("+strings.Join(parts, " OR ")+")")
		for _, t := range m.Tags {
			*params = append(*params, t)
		}
	}
	if len(m.Virtualizations) > 0 {
		qs := make([]string, len(m.Virtualizations))
		for i := range qs {
			qs[i] = "?"
		}
		ors = append(ors, "p.virtualization IN ("+strings.Join(qs, ",")+")")
		for _, t := range m.Virtualizations {
			*params = append(*params, t)
		}
	}
	if len(m.CPUModels) > 0 {
		qs := make([]string, len(m.CPUModels))
		for i := range qs {
			qs[i] = "?"
		}
		ors = append(ors, "p.cpu_model IN ("+strings.Join(qs, ",")+")")
		for _, t := range m.CPUModels {
			*params = append(*params, t)
		}
	}
	if len(m.DiskTypes) > 0 {
		qs := make([]string, len(m.DiskTypes))
		for i := range qs {
			qs[i] = "?"
		}
		ors = append(ors, "p.disk_type IN ("+strings.Join(qs, ",")+")")
		for _, t := range m.DiskTypes {
			*params = append(*params, t)
		}
	}
	if len(ors) > 0 {
		*where = append(*where, "("+strings.Join(ors, " OR ")+")")
	}
	monthly := `COALESCE(p.price_month, p.price_year / 12.0)`
	if m.MinPrice != nil {
		*where = append(*where, monthly+" >= ?")
		*params = append(*params, *m.MinPrice)
	}
	if m.MaxPrice != nil {
		*where = append(*where, monthly+" <= ?")
		*params = append(*params, *m.MaxPrice)
	}
}

// cleanNavTags mirrors the Node admin PUT cleaning: validate kinds, truncate
// fields, cap array sizes, keep ids unique, keep at least one home tag.
func cleanNavTags(items []navTag) []navTag {
	clean := []navTag{}
	validKinds := map[string]bool{"home": true, "topic": true, "providers": true, "ranking": true, "subscriptions": true, "admin": true}
	for _, t := range items {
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
		tag := navTag{ID: truncateRunes(id, 40), Kind: kind}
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
