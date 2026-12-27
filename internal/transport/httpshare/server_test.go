package httpshare

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/egress"
)

type stubShareGateway struct {
	view egress.PublicShareView
}

func (s stubShareGateway) ShareAuthCSRF(string) string       { return "csrf" }
func (s stubShareGateway) VerifyShareAuthCSRF(string, string) bool { return true }
func (s stubShareGateway) RenderPublicShareView(context.Context, string, string) (egress.PublicShareView, error) {
	return s.view, nil
}
func (s stubShareGateway) VerifyPasswordAndIssueCookie(context.Context, string, string, string) (egress.PublicShareMeta, string, error) {
	return egress.PublicShareMeta{}, "", nil
}
func (s stubShareGateway) GetPublicShareRaw(context.Context, string, string) (string, string, error) {
	return "", "", nil
}
func (s stubShareGateway) GetPublicShareAsset(context.Context, string, string, string) (egress.PublicShareAsset, error) {
	return egress.PublicShareAsset{}, nil
}

func TestShareHandlerSecurityHeadersAndFrameSrcPinning(t *testing.T) {
	hPinned := NewHandlerWithSandbox("https://share.example.com", "https://share-sbx.example.com", nil, nil, nil)
	rec := httptest.NewRecorder()
	hPinned.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "frame-src https://share-sbx.example.com") {
		t.Fatalf("expected frame-src pinned to share sandbox origin, got %q", csp)
	}
	if !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("expected frame-ancestors 'none', got %q", csp)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("expected X-Frame-Options: DENY, got %q", got)
	}

	// Root landing page returns 200 with minimal non-leaking content, while /api/* stays 404.
	rootRec := httptest.NewRecorder()
	hPinned.ServeHTTP(rootRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rootRec.Code != http.StatusOK || !strings.Contains(rootRec.Body.String(), "Budde Share") {
		t.Fatalf("expected 200 minimal root page, got %d %q", rootRec.Code, rootRec.Body.String())
	}
	apiRec := httptest.NewRecorder()
	hPinned.ServeHTTP(apiRec, httptest.NewRequest(http.MethodGet, "/api/v1/spaces", nil))
	if apiRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for /api/v1/spaces, got %d", apiRec.Code)
	}

	hNone := NewHandler("https://share.example.com", nil, nil, nil)
	rec2 := httptest.NewRecorder()
	hNone.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if !strings.Contains(rec2.Header().Get("Content-Security-Policy"), "frame-src 'none'") {
		t.Fatalf("expected frame-src 'none' when sandbox origin omitted, got %q", rec2.Header().Get("Content-Security-Policy"))
	}
}

func TestShareHandlerFullBleedHTMLArtifactAndCollapsiblePill(t *testing.T) {
	gw := stubShareGateway{
		view: egress.PublicShareView{
			ShareKey:        "demo-slug",
			Title:           "Interactive Demo",
			NodeKind:        "html_artifact",
			ArtifactURL:     "https://share-sbx.example.com/a/tok/index.html",
			ArtifactSandbox: "allow-scripts allow-downloads allow-popups allow-popups-to-escape-sandbox",
			UpdatedAt:       time.Date(2026, 12, 27, 4, 0, 0, 0, time.UTC),
		},
	}
	h := NewHandlerWithSandbox("https://share.example.com", "https://share-sbx.example.com", nil, gw, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/s/demo-slug", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="bd-artifact-full"`) {
		t.Fatalf("expected full-bleed artifact iframe class, got: %s", body)
	}
	if !strings.Contains(body, `class="bd-corner-pill"`) || !strings.Contains(body, `bd-badge-hide`) {
		t.Fatalf("expected pure-CSS collapsible corner pill, got: %s", body)
	}
	if strings.Contains(body, "<script") {
		t.Fatalf("share wrapper must remain 100%% script-free under strict CSP")
	}
}
