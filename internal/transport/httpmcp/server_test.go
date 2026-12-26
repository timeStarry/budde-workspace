package httpmcp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveClientIPTrustedProxies(t *testing.T) {
	h := NewHandler(nil, "https://app.example.com")
	h.SetTrustedProxies([]string{"192.0.2.5/32", "127.0.0.1/32"})

	// From trusted proxy with spoofed left-most hop + real client hop
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.RemoteAddr = "192.0.2.5:43210"
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.42")
	if got := h.resolveClientIP(req); got != "198.51.100.42" {
		t.Fatalf("expected rightmost untrusted IP 198.51.100.42, got %q", got)
	}

	// From untrusted peer -> ignore X-Forwarded-For completely
	reqUntrusted := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	reqUntrusted.RemoteAddr = "203.0.113.9:55555"
	reqUntrusted.Header.Set("X-Forwarded-For", "198.51.100.42")
	if got := h.resolveClientIP(reqUntrusted); got != "203.0.113.9" {
		t.Fatalf("expected direct peer IP 203.0.113.9, got %q", got)
	}
}
