package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"testing"
)

func TestVerifyTelegramWidget(t *testing.T) {
	// tgToken reads settings/env; set via env for the test.
	t.Setenv("TG_BOT_TOKEN", "123456:test-token")
	fields := map[string]string{
		"id": "42", "first_name": "Ali", "username": "ali",
		"auth_date": "1767225600",
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+fields[k])
	}
	secret := sha256.Sum256([]byte("123456:test-token"))
	mac := hmac.New(sha256.New, secret[:])
	mac.Write([]byte(strings.Join(parts, "\n")))
	hash := hex.EncodeToString(mac.Sum(nil))
	if !verifyTelegramWidget(fields, hash) {
		t.Fatal("valid widget signature rejected")
	}
	fields["id"] = "43"
	if verifyTelegramWidget(fields, hash) {
		t.Fatal("tampered widget signature accepted")
	}
}
