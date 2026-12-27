package httpsandbox

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// AssetResolver verifies sandbox render tokens and resolves Manifest-backed artifact entries.
type AssetResolver interface {
	ResolveSandboxRequest(ctx context.Context, reqHost, renderToken, cleanSubpath string) (editor.SandboxAssetResponse, error)
}

// NewHandler constructs the strictly isolated, cookie-less HTML artifact sandbox handler.
func NewHandler(resolver AssetResolver) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("User-agent: *\nDisallow: /\n"))
	})
	mux.HandleFunc("GET /a/{rest...}", func(w http.ResponseWriter, r *http.Request) {
		if resolver == nil {
			http.NotFound(w, r)
			return
		}
		// Pre-decode check against raw escaped path to block %2e%2e, %5c, %00, %2f smuggling.
		rawEscaped := r.URL.EscapedPath()
		lowerEsc := strings.ToLower(rawEscaped)
		if strings.Contains(lowerEsc, "%2e%2e") || strings.Contains(lowerEsc, "%5c") ||
			strings.Contains(lowerEsc, "%00") || strings.Contains(lowerEsc, "%2f") ||
			strings.ContainsRune(rawEscaped, '\\') {
			http.Error(w, "invalid path", http.StatusBadRequest)
			return
		}
		rest := strings.TrimPrefix(r.PathValue("rest"), "/")
		token, subpath, ok := strings.Cut(rest, "/")
		if !ok || token == "" || subpath == "" {
			http.Error(w, "invalid sandbox path", http.StatusBadRequest)
			return
		}
		cleanSubpath, err := security.ValidateCleanRelativePath(subpath)
		if err != nil {
			http.Error(w, "invalid artifact subpath", http.StatusBadRequest)
			return
		}

		res, err := resolver.ResolveSandboxRequest(r.Context(), r.Host, token, cleanSubpath)
		if err != nil {
			if ae, ok := errs.AsAppError(err); ok {
				http.Error(w, ae.Message, ae.Code.HTTPStatus())
				return
			}
			http.Error(w, "sandbox error", http.StatusInternalServerError)
			return
		}

		h := w.Header()
		h.Set("Content-Type", res.MIMEType)
		if res.CSP != "" {
			h.Set("Content-Security-Policy", res.CSP)
		}
		if res.CacheControl != "" {
			h.Set("Cache-Control", res.CacheControl)
			h.Del("Pragma")
		}
		if res.ETag != "" {
			h.Set("ETag", res.ETag)
			if ifNoneMatchMatches(r.Header.Get("If-None-Match"), res.ETag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		if res.Attachment {
			h.Set("Content-Disposition", "attachment")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(res.Data)
	})
	return noCookieSecurityMiddleware(mux)
}

func ifNoneMatchMatches(header, etag string) bool {
	if strings.TrimSpace(header) == "" || etag == "" {
		return false
	}
	for _, part := range strings.Split(header, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" || cand == etag || strings.TrimPrefix(cand, "W/") == etag {
			return true
		}
	}
	return false
}

// noCookieSecurityMiddleware strips inbound Cookies, blocks Set-Cookie, and enforces strict baseline headers.
func noCookieSecurityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("Cookie")
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("Cache-Control", "no-store, private, max-age=0")
		h.Set("Pragma", "no-cache")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox; frame-ancestors 'none'")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), clipboard-read=(), clipboard-write=()")
		next.ServeHTTP(&noSetCookieWriter{ResponseWriter: w}, r)
	})
}

type noSetCookieWriter struct {
	http.ResponseWriter
}

func (w *noSetCookieWriter) WriteHeader(code int) {
	w.Header().Del("Set-Cookie")
	w.ResponseWriter.WriteHeader(code)
}
