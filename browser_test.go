package main

import (
	"strings"
	"testing"
)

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

func TestChromiumArgsSharedBrowserIdentity(t *testing.T) {
	headed := strings.Join(chromiumArgs("/bin/true", "/tmp/profile", 0, true), " ")
	probe := strings.Join(chromiumArgs("/bin/true", "/tmp/profile", 0, false), " ")
	for _, want := range []string{
		"--user-data-dir=/tmp/profile",
		"--window-size=1440,900",
		"--lang=zh-CN",
		"--accept-lang=zh-CN,zh;q=0.9,en;q=0.8",
		"--user-agent=Mozilla/5.0 (X11; Linux x86_64)",
		"Chrome/",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
	} {
		if !strings.Contains(headed, want) || !strings.Contains(probe, want) {
			t.Fatalf("both modes must contain %q\nheaded: %s\nprobe: %s", want, headed, probe)
		}
	}
	if strings.Contains(headed, "HeadlessChrome") || strings.Contains(probe, "HeadlessChrome") {
		t.Fatalf("UA must not differ between login and probe: %s / %s", headed, probe)
	}
	if !strings.Contains(headed, "--test-type") || !strings.Contains(headed, "--start-maximized") {
		t.Fatalf("headed login window should hide the no-sandbox infobar and maximize: %s", headed)
	}
	if strings.Contains(probe, "--test-type") {
		t.Fatalf("probe should not carry headed-only flags: %s", probe)
	}
	if strings.Contains(headed, "--proxy-server") {
		t.Fatalf("no exit configured, no proxy arg expected: %s", headed)
	}
	env := strings.Join(browserEnv(t.TempDir()), " ")
	if !strings.Contains(env, "TZ=Asia/Hong_Kong") || !strings.Contains(env, "LANG=zh_CN.UTF-8") {
		t.Fatalf("browser env should match exit locale/timezone: %s", env)
	}
}
