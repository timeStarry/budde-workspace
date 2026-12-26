package mcp

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestVerifyPKCES256(t *testing.T) {
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	if !VerifyPKCES256(verifier, challenge) {
		t.Fatal("expected valid PKCE S256 verifier to pass")
	}
	if VerifyPKCES256(verifier+"x", challenge) {
		t.Fatal("expected tampered verifier to fail")
	}
	if VerifyPKCES256("short", challenge) {
		t.Fatal("expected short verifier to fail")
	}
}

func TestIsValidOAuthRedirectURI(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:43123/callback",
		"http://localhost/callback",
		"http://[::1]:8080/cb",
		"https://client.example.com/oauth/callback",
		"antigravity://oauth/callback",
		"vscode://example.mcp/callback",
	}
	for _, u := range valid {
		if !isValidOAuthRedirectURI(u) {
			t.Errorf("expected redirect URI valid: %s", u)
		}
	}
	invalid := []string{
		"",
		"http://evil.example.com/callback",
		"javascript:alert(1)",
		"data:text/html,hi",
		"vbscript:msgbox(1)",
		"blob:https://example.com/uuid",
		"about:blank",
		"file:///etc/passwd",
		"https://client.example.com/cb#frag",
	}
	for _, u := range invalid {
		if isValidOAuthRedirectURI(u) {
			t.Errorf("expected redirect URI invalid: %s", u)
		}
	}
}

func TestRedirectURIMatchesLoopbackDynamicPort(t *testing.T) {
	if !redirectURIMatches("http://127.0.0.1/callback", "http://127.0.0.1:54321/callback") {
		t.Fatal("expected RFC 8252 loopback dynamic port match")
	}
	if !redirectURIMatches("http://127.0.0.1:1234/cb", "http://127.0.0.1:5678/cb") {
		t.Fatal("expected loopback port change match")
	}
	if redirectURIMatches("http://127.0.0.1/cb", "http://127.0.0.1:5678/other") {
		t.Fatal("expected different loopback path to fail")
	}
	if redirectURIMatches("https://a.example.com/cb", "https://a.example.com:8443/cb") {
		t.Fatal("expected non-loopback port mismatch to fail")
	}
}

func TestValidateTextQuotePayload(t *testing.T) {
	okPayload, _ := json.Marshal(map[string]string{
		"quote":  "exact selected phrase",
		"prefix": "before ",
		"suffix": " after",
	})
	if err := validateTextQuotePayload(okPayload); err != nil {
		t.Fatalf("expected valid quote payload, got: %v", err)
	}
	if err := validateTextQuotePayload(json.RawMessage(`{"quote":"   "}`)); err == nil {
		t.Fatal("expected empty quote to fail")
	}
	longQuote, _ := json.Marshal(map[string]string{"quote": strings.Repeat("字", 501)})
	if err := validateTextQuotePayload(longQuote); err == nil {
		t.Fatal("expected overlong quote to fail")
	}
}
