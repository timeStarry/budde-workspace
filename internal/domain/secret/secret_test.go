package secret

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

func TestNormalizeSlug(t *testing.T) {
	valid := []string{"cf-token", "openai.api_key", "ab", "my_secret-01"}
	for _, s := range valid {
		if got, err := NormalizeSlug(s); err != nil || got != s {
			t.Fatalf("expected valid slug %q, got %q err=%v", s, got, err)
		}
	}
	invalid := []string{"", "a", "-bad", "bad-", "bad slug", "bad/slash", "bad:colon"}
	for _, s := range invalid {
		if _, err := NormalizeSlug(s); err == nil {
			t.Fatalf("expected invalid slug %q to fail", s)
		}
	}
}

func TestHostMatchesAllowlist(t *testing.T) {
	allowed := []string{"api.cloudflare.com", "*.github.com"}
	cases := []struct {
		host string
		want bool
	}{
		{"api.cloudflare.com", true},
		{"API.CLOUDFLARE.COM.", true},
		{"evil.api.cloudflare.com", false},
		{"api.github.com", true},
		{"uploads.sub.github.com", true},
		{"github.com", false},
		{"evil-github.com", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := HostMatchesAllowlist(tc.host, allowed); got != tc.want {
			t.Fatalf("HostMatchesAllowlist(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestNormalizeAndValidatePolicyRejectsWildcardAll(t *testing.T) {
	if _, err := NormalizeAndValidatePolicy(AgentPolicy{
		AllowAgentUse: true,
		AllowedHosts:  []string{"*"},
	}); err == nil {
		t.Fatal("expected wildcard '*' to be rejected")
	}
	if _, err := NormalizeAndValidatePolicy(AgentPolicy{
		AllowAgentUse: true,
		AllowedHosts:  nil,
	}); err == nil {
		t.Fatal("expected empty allowed_hosts with allow_agent_use=true to be rejected")
	}
	p, err := NormalizeAndValidatePolicy(AgentPolicy{
		AllowAgentUse: true,
		AllowedHosts:  []string{"API.OpenAI.com", "*.Cloudflare.com"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(p.AllowedSlots) != 1 || p.AllowedSlots[0] != "header" {
		t.Fatalf("expected default slot [header], got %v", p.AllowedSlots)
	}
}

func TestHandleExtractMaskReplace(t *testing.T) {
	src := "Auth: Bearer {{secret:cf-api-token}} and {{secret:db.pass}} again {{secret:cf-api-token}}"
	handles := ExtractHandles(src)
	if len(handles) != 2 || handles[0] != "cf-api-token" || handles[1] != "db.pass" {
		t.Fatalf("unexpected handles: %v", handles)
	}
	masked := MaskHandles(src)
	if strings.Contains(masked, "{{secret:") || !strings.Contains(masked, "[REDACTED:secret:cf-api-token]") {
		t.Fatalf("unexpected masked output: %s", masked)
	}
	replaced, err := ReplaceHandles(src, map[string]string{
		"cf-api-token": "tok_123456",
		"db.pass":      "p@ssword",
	})
	if err != nil {
		t.Fatalf("ReplaceHandles failed: %v", err)
	}
	if !strings.Contains(replaced, "Bearer tok_123456") || !strings.Contains(replaced, "p@ssword") {
		t.Fatalf("unexpected replaced output: %s", replaced)
	}
}

func TestRedactSecretsAllEncodings(t *testing.T) {
	rawVal := "sk-live-abc+123/xyz="
	b64 := base64.StdEncoding.EncodeToString([]byte(rawVal))
	rawB64 := base64.RawStdEncoding.EncodeToString([]byte(rawVal))
	urlEnc := url.QueryEscape(rawVal)
	body := []byte("plain=" + rawVal + " b64=" + b64 + " rawb64=" + rawB64 + " url=" + urlEnc)

	redacted, count := RedactSecrets(body, map[string]string{"openai": rawVal})
	if count < 4 {
		t.Fatalf("expected at least 4 redactions, got %d (%s)", count, string(redacted))
	}
	for _, leak := range []string{rawVal, b64, rawB64, urlEnc} {
		if strings.Contains(string(redacted), leak) {
			t.Fatalf("secret variant leaked in redacted body: %q -> %s", leak, string(redacted))
		}
	}
}

func TestValidateSealedPayload(t *testing.T) {
	valid := SealedPayload{
		Version:       1,
		Alg:           "AES-256-GCM",
		KDF:           "PBKDF2-SHA256",
		Iterations:    600000,
		SaltB64:       base64.StdEncoding.EncodeToString(make([]byte, 16)),
		NonceB64:      base64.StdEncoding.EncodeToString(make([]byte, 12)),
		CiphertextB64: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		Hint:          "Primary password manager",
	}
	if err := ValidateSealedPayload(valid); err != nil {
		t.Fatalf("expected valid payload, got %v", err)
	}
	badIter := valid
	badIter.Iterations = 100000
	if err := ValidateSealedPayload(badIter); err == nil {
		t.Fatal("expected weak PBKDF2 iteration count to be rejected")
	}
	badNonce := valid
	badNonce.NonceB64 = base64.StdEncoding.EncodeToString(make([]byte, 8))
	if err := ValidateSealedPayload(badNonce); err == nil {
		t.Fatal("expected short nonce to be rejected")
	}
}
