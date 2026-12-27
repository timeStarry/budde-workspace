package httpsandbox

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
)

type stubResolver struct {
	res editor.SandboxAssetResponse
}

func (s stubResolver) ResolveSandboxRequest(_ context.Context, _, _, _ string) (editor.SandboxAssetResponse, error) {
	return s.res, nil
}

func TestSandboxCacheHeadersAndETag(t *testing.T) {
	// Passwordless public_share with short private cache + ETag -> 200 then 304.
	hCached := NewHandler(stubResolver{res: editor.SandboxAssetResponse{
		Data:         []byte("<h1>Public</h1>"),
		MIMEType:     "text/html; charset=utf-8",
		CSP:          "sandbox allow-scripts;",
		CacheControl: "private, max-age=300",
		ETag:         `"abcdef0123456789"`,
	}})

	req := httptest.NewRequest(http.MethodGet, "/a/tok/index.html", nil)
	req.Header.Set("Cookie", "session=leak")
	rec := httptest.NewRecorder()
	hCached.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, max-age=300" {
		t.Fatalf("expected private cache header, got %q", got)
	}
	if got := rec.Header().Get("Pragma"); got != "" {
		t.Fatalf("expected Pragma cleared when cacheable, got %q", got)
	}
	if got := rec.Header().Get("ETag"); got != `"abcdef0123456789"` {
		t.Fatalf("expected ETag header, got %q", got)
	}

	req304 := httptest.NewRequest(http.MethodGet, "/a/tok/index.html", nil)
	req304.Header.Set("If-None-Match", `"abcdef0123456789"`)
	rec304 := httptest.NewRecorder()
	hCached.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("expected 304 empty body, got %d (%d bytes)", rec304.Code, rec304.Body.Len())
	}

	// Default (workspace_preview or password-protected share) keeps strict no-store.
	hStrict := NewHandler(stubResolver{res: editor.SandboxAssetResponse{
		Data:     []byte("<h1>Private</h1>"),
		MIMEType: "text/html; charset=utf-8",
		CSP:      "sandbox allow-scripts;",
	}})
	recStrict := httptest.NewRecorder()
	hStrict.ServeHTTP(recStrict, httptest.NewRequest(http.MethodGet, "/a/tok/index.html", nil))
	if got := recStrict.Header().Get("Cache-Control"); got != "no-store, private, max-age=0" {
		t.Fatalf("expected strict no-store, got %q", got)
	}
}
