// No built-in merchants: the catalog starts empty and is filled only by
// admin-added providers and scraper imports. seed() is kept as a no-op so
// main.go needs no change; it never inserts anything.
package main

// seed does nothing now (built-in merchants removed).
// Returns (providers, products, skipped).
func seed() (int, int, bool) {
	return 0, 0, true
}
