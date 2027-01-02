package main

import "testing"

// Search auto-association: a query naming a city, a state, or a country
// expands to the stored English city names, so the full hierarchy
// (country -> state -> city) is searchable in Chinese or English.
func TestExpandSearchTermsHierarchy(t *testing.T) {
	contains := func(terms []string, s string) bool {
		for _, x := range terms {
			if x == s {
				return true
			}
		}
		return false
	}
	usCities := []string{"Los Angeles", "New York", "San Jose", "Seattle", "Chicago",
		"Dallas", "Miami", "Portland", "Salt Lake", "Tampa", "Detroit", "Ashburn",
		"Atlanta", "Buffalo"}

	// City (Chinese) -> stored English city name.
	if got := expandSearchTerms("洛杉矶"); !contains(got, "Los Angeles") {
		t.Errorf("expandSearchTerms(%q) = %v, want it to contain Los Angeles", "洛杉矶", got)
	}
	// City (English) -> itself plus the Chinese alias.
	if got := expandSearchTerms("Los Angeles"); !contains(got, "洛杉矶") {
		t.Errorf("expandSearchTerms(%q) = %v, want it to contain 洛杉矶", "Los Angeles", got)
	}
	// State (Chinese): California -> Los Angeles and San Jose only.
	{
		got := expandSearchTerms("加利福尼亚")
		for _, want := range []string{"Los Angeles", "San Jose"} {
			if !contains(got, want) {
				t.Errorf("expandSearchTerms(%q) = %v, want it to contain %s", "加利福尼亚", got, want)
			}
		}
		for _, notWant := range []string{"Seattle", "New York", "London"} {
			if contains(got, notWant) {
				t.Errorf("expandSearchTerms(%q) = %v, want it NOT to contain %s", "加利福尼亚", got, notWant)
			}
		}
	}
	// State (English): California -> Los Angeles and San Jose only.
	{
		got := expandSearchTerms("California")
		for _, want := range []string{"Los Angeles", "San Jose"} {
			if !contains(got, want) {
				t.Errorf("expandSearchTerms(%q) = %v, want it to contain %s", "California", got, want)
			}
		}
		if contains(got, "Seattle") {
			t.Errorf("expandSearchTerms(%q) = %v, want it NOT to contain Seattle", "California", got)
		}
	}
	// Country (Chinese): 美国 -> all 14 US cities, not London.
	{
		got := expandSearchTerms("美国")
		for _, want := range usCities {
			if !contains(got, want) {
				t.Errorf("expandSearchTerms(%q) = %v, want it to contain %s", "美国", got, want)
			}
		}
		if contains(got, "London") {
			t.Errorf("expandSearchTerms(%q) = %v, want it NOT to contain London", "美国", got)
		}
	}
	// Country (English): United States -> all 14 US cities, not London.
	{
		got := expandSearchTerms("United States")
		for _, want := range usCities {
			if !contains(got, want) {
				t.Errorf("expandSearchTerms(%q) = %v, want it to contain %s", "United States", got, want)
			}
		}
		if contains(got, "London") {
			t.Errorf("expandSearchTerms(%q) = %v, want it NOT to contain London", "United States", got)
		}
	}
	// Country (Chinese): 英国 -> London and Worcestershire, not Los Angeles.
	{
		got := expandSearchTerms("英国")
		for _, want := range []string{"London", "Worcestershire"} {
			if !contains(got, want) {
				t.Errorf("expandSearchTerms(%q) = %v, want it to contain %s", "英国", got, want)
			}
		}
		if contains(got, "Los Angeles") {
			t.Errorf("expandSearchTerms(%q) = %v, want it NOT to contain Los Angeles", "英国", got)
		}
	}
	// State (Chinese): 东京都 -> Tokyo only.
	{
		got := expandSearchTerms("东京都")
		if !contains(got, "Tokyo") {
			t.Errorf("expandSearchTerms(%q) = %v, want it to contain Tokyo", "东京都", got)
		}
		if contains(got, "Osaka") {
			t.Errorf("expandSearchTerms(%q) = %v, want it NOT to contain Osaka", "东京都", got)
		}
	}
	// Plain query with no location match is unchanged.
	if got := expandSearchTerms("vps"); len(got) != 1 || got[0] != "vps" {
		t.Errorf("expandSearchTerms(%q) = %v, want [vps]", "vps", got)
	}
}

// The frontend LOC_CITY map and the backend locCityInfo must cover the same
// cities, so display and search stay in sync.
func TestLocCityInfoCoversKnownCities(t *testing.T) {
	if len(locCityInfo) != len(knownCities) {
		t.Fatalf("locCityInfo has %d entries, knownCities has %d", len(locCityInfo), len(knownCities))
	}
	seen := map[string]bool{}
	for _, c := range locCityInfo {
		if seen[c.city] {
			t.Errorf("locCityInfo has duplicate city %q", c.city)
		}
		seen[c.city] = true
		if c.countryZh == "" || c.countryEn == "" {
			t.Errorf("locCityInfo %q is missing a country", c.city)
		}
	}
	for _, city := range knownCities {
		if !seen[city] {
			t.Errorf("locCityInfo is missing known city %q", city)
		}
	}
}

func TestCanonicalizeLocationAuto(t *testing.T) {
	cases := map[string]string{
		"Phoenix": "Phoenix", "phoenix, AZ": "Phoenix", "PHX": "Phoenix",
		"Denver, CO, USA": "Denver", "NYC": "New York", "Tokyo (Japan)": "Tokyo",
		"Unknownville":      "Unknownville",
		"Lithuania Vilnius": "Vilnius", "Poland Warsaw": "Warsaw",
		"UK Maidenhead": "Maidenhead", "US Philadelphia": "Philadelphia",
		"Vilnius, Lithuania": "Vilnius", "Maidenhead": "Maidenhead",
	}
	for in, want := range cases {
		if got := canonicalizeLocation(in); got != want {
			t.Errorf("canonicalizeLocation(%q) = %q, want %q", in, got, want)
		}
	}
	if got := letLocations("Phoenix, AZ / PHX / Denver"); len(got) != 2 || got[0] != "Phoenix" || got[1] != "Denver" {
		t.Errorf("letLocations dedupe/canonicalize = %v", got)
	}
}
