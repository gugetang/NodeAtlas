package main

// Custom label auto-translation with DB cache (settings key
// "label_translations": {text: {lang: translated}}). On save of nav
// tags / tag library, missing translations are fetched async from the
// free Google translate endpoint; failures keep the original text and
// never block saving. Startup backfills existing labels once.

import (
	"encoding/json"
	"regexp"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var labelLangs = []string{"en", "ja", "ko", "ru", "fa", "zh"}
var labelMu sync.Mutex


// Abbreviations / proper nouns (LET, CN2, CMIN2, GIA, 9929) are never
// translated — machine translation turned LET into a Chinese verb.
var abbrevRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9 ._-]*$`)

func isAbbreviation(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" || !abbrevRe.MatchString(t) {
		return false
	}
	for _, r := range t {
		if r >= 'A' && r <= 'Z' {
			return true
		}
	}
	return false
}

func getLabelTranslations() map[string]map[string]string {
	out := map[string]map[string]string{}
	if raw, ok := getSettingRaw("label_translations"); ok && raw != "" {
		_ = json.Unmarshal([]byte(raw), &out)
	}
	return out
}

func translateOne(text, target string) string {
	tl := target
	if tl == "zh" {
		tl = "zh-CN"
	}
	u := "https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=" +
		url.QueryEscape(tl) + "&dt=t&q=" + url.QueryEscape(text)
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return translateMyMemory(text, target)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != 200 {
		return translateMyMemory(text, target)
	}
	var parsed []any
	if json.Unmarshal(body, &parsed) != nil || len(parsed) == 0 {
		return ""
	}
	segs, _ := parsed[0].([]any)
	var sb strings.Builder
	for _, s := range segs {
		if arr, ok := s.([]any); ok && len(arr) > 0 {
			if str, ok := arr[0].(string); ok {
				sb.WriteString(str)
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func ensureLabelTranslations(texts []string) {
	labelMu.Lock()
	defer labelMu.Unlock()
	cache := getLabelTranslations()
	changed := false
	for _, text := range texts {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if cache[text] == nil {
			cache[text] = map[string]string{}
		}
		for _, lang := range labelLangs {
			if isAbbreviation(text) {
				if cache[text][lang] != text {
					cache[text][lang] = text
					changed = true
				}
				continue
			}
			if cache[text][lang] != "" {
				continue
			}
			if tr := translateOne(text, lang); tr != "" {
				cache[text][lang] = tr
				changed = true
			}
		}
	}
	if changed {
		setSetting("label_translations", cache)
	}
}

func queueLabelTranslations(texts []string) {
	go ensureLabelTranslations(texts)
}

func backfillLabelTranslations() {
	// Correct already-cached abbreviation mistranslations (LET etc.).
	labelMu.Lock()
	cache := getLabelTranslations()
	changed := false
	for text, langs := range cache {
		if !isAbbreviation(text) {
			continue
		}
		for lang, v := range langs {
			if v != text {
				langs[lang] = text
				changed = true
			}
		}
	}
	if changed {
		setSetting("label_translations", cache)
	}
	labelMu.Unlock()
	var texts []string
	for _, t := range getNavTags() {
		if t.Label != nil {
			texts = append(texts, *t.Label)
		}
		if t.Title != nil {
			texts = append(texts, *t.Title)
		}
	}
	for _, e := range getTagLibrary() {
		texts = append(texts, e.Name)
	}
	ensureLabelTranslations(texts)
}

func translateMyMemory(text, target string) string {
	src := "en"
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			src = "zh-CN"
			break
		}
	}
	tl := target
	if tl == "zh" {
		tl = "zh-CN"
	}
	if src == tl {
		return text
	}
	u := "https://api.mymemory.translated.net/get?q=" + url.QueryEscape(text) +
		"&langpair=" + url.QueryEscape(src+"|"+tl)
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Get(u)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var parsed struct {
		ResponseData struct {
			TranslatedText string `json:"translatedText"`
		} `json:"responseData"`
	}
	if json.NewDecoder(resp.Body).Decode(&parsed) != nil {
		return ""
	}
	return strings.TrimSpace(parsed.ResponseData.TranslatedText)
}
