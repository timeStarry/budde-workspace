package mcp

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestValidateDisplayName(t *testing.T) {
	if got, err := validateDisplayName("  Architect Agent  "); err != nil || got != "Architect Agent" {
		t.Fatalf("expected trimmed name, got %q err=%v", got, err)
	}
	if got, err := validateDisplayName(""); err != nil || got != "" {
		t.Fatalf("empty name should reset to fallback, got %q err=%v", got, err)
	}
	for _, reserved := range []string{"Owner", "admin", "SYSTEM", "Budde", "所有者", "管理员", "系统"} {
		if _, err := validateDisplayName(reserved); err == nil {
			t.Fatalf("expected reserved name %q to be rejected", reserved)
		}
	}
	if _, err := validateDisplayName(strings.Repeat("甲", 33)); err == nil {
		t.Fatalf("expected >32 rune name to be rejected")
	}
	if _, err := validateDisplayName("bad\nname"); err == nil {
		t.Fatalf("expected control char name to be rejected")
	}
}

func TestValidateAndDetectRasterAvatar(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13}
	if mime, ext, hash, err := validateAndDetectRasterAvatar(pngBytes); err != nil || mime != "image/png" || ext != "png" || len(hash) != 64 {
		t.Fatalf("PNG failed: mime=%s ext=%s hash=%s err=%v", mime, ext, hash, err)
	}
	jpgBytes := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10}
	if mime, ext, _, err := validateAndDetectRasterAvatar(jpgBytes); err != nil || mime != "image/jpeg" || ext != "jpg" {
		t.Fatalf("JPEG failed: mime=%s ext=%s err=%v", mime, ext, err)
	}
	webpBytes := []byte("RIFF\x24\x00\x00\x00WEBP")
	if mime, ext, _, err := validateAndDetectRasterAvatar(webpBytes); err != nil || mime != "image/webp" || ext != "webp" {
		t.Fatalf("WebP failed: mime=%s ext=%s err=%v", mime, ext, err)
	}
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if _, _, _, err := validateAndDetectRasterAvatar(svgBytes); err == nil {
		t.Fatalf("expected SVG avatar to be rejected")
	}
	gifBytes := []byte("GIF89a\x01\x00\x01\x00")
	if _, _, _, err := validateAndDetectRasterAvatar(gifBytes); err == nil {
		t.Fatalf("expected GIF avatar to be rejected")
	}
	oversized := append(append([]byte{}, pngBytes...), make([]byte, MaxAgentAvatarBytes)...)
	if _, _, _, err := validateAndDetectRasterAvatar(oversized); err == nil {
		t.Fatalf("expected oversized avatar to be rejected")
	}
}

func TestDecodeAvatarBase64AndAuditRedaction(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3}
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	got, err := decodeAvatarBase64(dataURL)
	if err != nil || string(got) != string(pngBytes) {
		t.Fatalf("data URL decode failed: err=%v len=%d", err, len(got))
	}
	svgDataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg/>"))
	if _, err := decodeAvatarBase64(svgDataURL); err == nil {
		t.Fatalf("expected SVG data URL to be rejected")
	}
	redacted := redactAuditValue(map[string]any{
		"display_name":   "Architect",
		"avatar_base64":  "AAAA",
		"avatar_data_url": "data:image/png;base64,BBBB",
	}).(map[string]any)
	if redacted["avatar_base64"] != "[REDACTED]" || redacted["avatar_data_url"] != "[REDACTED]" || redacted["display_name"] != "Architect" {
		t.Fatalf("unexpected redaction result: %#v", redacted)
	}
}
