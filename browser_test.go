package main

import "testing"

func TestClassifyBrowserDOM(t *testing.T) {
	if stock, status, _ := classifyBrowserDOM(`<html>Just a moment...</html>`); stock != "" || status != "need_login" {
		t.Fatalf("challenge: %q %q", stock, status)
	}
	if stock, status, _ := classifyBrowserDOM(`<form><input type="password"></form>`); stock != "" || status != "need_login" {
		t.Fatalf("login: %q %q", stock, status)
	}
	if stock, status, _ := classifyBrowserDOM(`<h1>Configure Product</h1><a href="cart.php?a=confproduct">x</a>`); stock != "in" || status != "ok" {
		t.Fatalf("in: %q %q", stock, status)
	}
	if stock, status, _ := classifyBrowserDOM(`<h1>Out of Stock</h1>`); stock != "out" || status != "ok" {
		t.Fatalf("out: %q %q", stock, status)
	}
}
