package httpshare

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestShareHandlerSecurityHeadersAndFrameSrcPinning(t *testing.T) {
	hPinned := NewHandlerWithSandbox("https://share.example.com", "https://sbx.example.com", nil, nil, nil)
	rec := httptest.NewRecorder()
	hPinned.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-src https://sbx.example.com") {
		t.Fatalf("expected frame-src pinned to sandbox origin, got %q", csp)
	}
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("expected frame-ancestors 'none', got %q", csp)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options: DENY, got %q", got)
	}

	hNone := NewHandler("https://share.example.com", nil, nil, nil)
	rec2 := httptest.NewRecorder()
	hNone.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if !strings.Contains(rec2.Header().Get("Content-Security-Policy"), "frame-src 'none'") {
		t.Fatalf("expected frame-src 'none' when sandbox origin omitted, got %q", rec2.Header().Get("Content-Security-Policy"))
	}
}
