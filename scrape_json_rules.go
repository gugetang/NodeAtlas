package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Generic structured-data rules: JSON-LD Product/Offer, Next.js
// __NEXT_DATA__, and embedded plan JSON in <script> tags. Each walks
// the JSON tree for plan-like objects (a name plus a price), flattens
// the object to text, and reuses parseProductText for specs/prices.

var (
	jsonLDRe     = regexp.MustCompile(`(?is)<script[^>]*type=["']application/ld\+json["'][^>]*>(.*?)</script>`)
	nextDataRe   = regexp.MustCompile(`(?is)<script[^>]*id=["']__NEXT_DATA__["'][^>]*>(.*?)</script>`)
	scriptJSONRe = regexp.MustCompile(`(?is)<script[^>]*>(.*?)</script>`)
)

func scrapeJSONRuleProducts(html, base, category, kind string, seen map[string]bool) []ScrapedProduct {
	var payloads []string
	switch kind {
	case ruleKindJSONLD:
		for _, m := range jsonLDRe.FindAllStringSubmatch(html, -1) {
			payloads = append(payloads, m[1])
		}
	case ruleKindNextData:
		for _, m := range nextDataRe.FindAllStringSubmatch(html, -1) {
			payloads = append(payloads, m[1])
		}
	case ruleKindEmbeddedJSON:
		for _, m := range scriptJSONRe.FindAllStringSubmatch(html, -1) {
			body := strings.TrimSpace(m[1])
			if strings.HasPrefix(body, "{") || strings.HasPrefix(body, "[") {
				payloads = append(payloads, body)
			}
		}
	}
	products := []ScrapedProduct{}
	for _, raw := range payloads {
		var v any
		if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &v); err != nil {
			continue
		}
		walkJSONPlans(v, 0, func(m map[string]any) {
			p := jsonPlanToProduct(m, base, category)
			if p == nil {
				return
			}
			key := scrapeDedupKey(category, p)
			if seen[key] {
				return
			}
			seen[key] = true
			products = append(products, *p)
		})
	}
	return products
}

func walkJSONPlans(v any, depth int, fn func(map[string]any)) {
	if depth > 12 {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		if isJSONPlan(t) {
			fn(t)
		}
		for _, child := range t {
			walkJSONPlans(child, depth+1, fn)
		}
	case []any:
		for _, child := range t {
			walkJSONPlans(child, depth+1, fn)
		}
	}
}

func jsonStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func jsonNum(m map[string]any, keys ...string) (float64, bool) {
	for _, k := range keys {
		switch n := m[k].(type) {
		case float64:
			if n > 0 {
				return n, true
			}
		case string:
			if f, err := strconv.ParseFloat(strings.TrimSpace(n), 64); err == nil && f > 0 {
				return f, true
			}
		}
	}
	return 0, false
}

func isJSONPlan(m map[string]any) bool {
	if jsonStr(m, "name", "title", "plan_name", "product_name") == "" {
		return false
	}
	if _, ok := jsonNum(m, "price", "price_month", "monthly_price", "amount"); ok {
		return true
	}
	// JSON-LD Product with offers.
	if offers, ok := m["offers"].(map[string]any); ok {
		_, ok := jsonNum(offers, "price", "lowPrice")
		return ok
	}
	if offers, ok := m["offers"].([]any); ok && len(offers) > 0 {
		if first, ok := offers[0].(map[string]any); ok {
			_, ok := jsonNum(first, "price", "lowPrice")
			return ok
		}
	}
	return false
}

func flattenJSONText(v any, depth int, parts *[]string) {
	if depth > 6 || len(*parts) > 200 {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			switch c := child.(type) {
			case string:
				*parts = append(*parts, k+" "+c)
			case float64:
				*parts = append(*parts, fmt.Sprintf("%s %v", k, c))
			default:
				flattenJSONText(child, depth+1, parts)
			}
		}
	case []any:
		for _, child := range t {
			flattenJSONText(child, depth+1, parts)
		}
	case string:
		*parts = append(*parts, t)
	}
}

func jsonPlanToProduct(m map[string]any, base, category string) *ScrapedProduct {
	name := jsonStr(m, "name", "title", "plan_name", "product_name")
	if name == "" || len(name) > 120 {
		return nil
	}
	price, hasPrice := jsonNum(m, "price_month", "monthly_price")
	priceYear, hasYear := jsonNum(m, "price_year", "yearly_price", "annual_price")
	if !hasPrice && !hasYear {
		if p, ok := jsonNum(m, "price", "amount"); ok {
			price, hasPrice = p, true
		}
	}
	if offers, ok := m["offers"].(map[string]any); ok && !hasPrice {
		price, hasPrice = jsonNum(offers, "price", "lowPrice")
	}
	if !hasPrice && !hasYear {
		return nil
	}
	var parts []string
	flattenJSONText(m, 0, &parts)
	text := strings.Join(parts, " \n ")
	buy := jsonStr(m, "url", "buy_url", "order_url", "link")
	var buyPtr *string
	if buy != "" {
		buyPtr = &buy
	}
	p := parseProductText(text, name, buyPtr, nil)
	if p == nil {
		p = &ScrapedProduct{Name: name, Stock: "unknown", Category: category, SourceURL: base}
	}
	p.Name = name
	p.Category = category
	p.SourceURL = base
	if hasPrice {
		p.PriceMonth = &price
	}
	if hasYear {
		p.PriceYear = &priceYear
	}
	if cur := jsonStr(m, "currency", "priceCurrency"); cur != "" {
		p.Currency = cur
	}
	if p.BuyURL == nil {
		p.BuyURL = buyPtr
	}
	return p
}
