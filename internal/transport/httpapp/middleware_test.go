package httpapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/timeStarry/budde-workspace/internal/config"
)

func TestSecurityHeadersMiddleware(t *testing.T) {
	s := &Server{
		cfg: config.Config{
			Profile:             config.ProfileB,
			AppPublicOrigin:     "https://app.example.com",
			SandboxPublicOrigin: "https://sbx.example.com",
		},
	}
	handler := s.securityHeadersMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// API endpoint should receive strict headers + Cache-Control: no-store
	recAPI := httptest.NewRecorder()
	handler.ServeHTTP(recAPI, httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil))
	if got := recAPI.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options DENY, got %q", got)
	}
	if got := recAPI.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected X-Content-Type-Options nosniff, got %q", got)
	}
	if got := recAPI.Header().Get("Referrer-Policy"); got != "no-referrer" {
		t.Fatalf("expected Referrer-Policy no-referrer, got %q", got)
	}
	if !strings.Contains(recAPI.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("expected no-store Cache-Control on /api/, got %q", recAPI.Header().Get("Cache-Control"))
	}
	csp := recAPI.Header().Get("Content-Security-Policy")
	for _, want := range []string{"frame-ancestors 'none'", "frame-src 'self' https://sbx.example.com", "object-src 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("expected CSP to contain %q, got %q", want, csp)
		}
	}
	if strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("script-src must not allow unsafe-inline: %q", csp)
	}

	// OAuth endpoint must also disable caching
	recOAuth := httptest.NewRecorder()
	handler.ServeHTTP(recOAuth, httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil))
	if !strings.Contains(recOAuth.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("expected no-store Cache-Control on /oauth/, got %q", recOAuth.Header().Get("Cache-Control"))
	}
}
