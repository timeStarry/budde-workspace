package httpshare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

// ShareGateway abstracts ShareService operations needed by httpshare.
type ShareGateway interface {
	ShareAuthCSRF(shareKey string) string
	VerifyShareAuthCSRF(shareKey, supplied string) bool
	RenderPublicShareView(ctx context.Context, key, cookieVal string) (egress.PublicShareView, error)
	VerifyPasswordAndIssueCookie(ctx context.Context, key, password, clientIP string) (egress.PublicShareMeta, string, error)
	GetPublicShareRaw(ctx context.Context, key, cookieVal string) (content, filename string, err error)
	GetPublicShareAsset(ctx context.Context, key, filename, cookieVal string) (egress.PublicShareAsset, error)
}

// SignedAssetGateway abstracts PublishService signed asset verification.
type SignedAssetGateway interface {
	VerifyAndReadSignedAsset(ctx context.Context, blobID, deliveryID string, exp int64, sig string) (egress.PublicShareAsset, error)
}

// NewHandler constructs the strictly isolated public share gateway listener (:8081).
// Allowlisted routes ONLY: /healthz, /robots.txt, /s/{key}, /s/{key}/auth, /s/{key}/raw,
// /s/{key}/assets/{filename}, and /internal-signed-assets/{blob_id}.
// NEVER mounts /api/*, /mcp, or /login.
func NewHandler(shareOrigin string, trustedProxyCIDRs []string, shares ShareGateway, pubAssets SignedAssetGateway) http.Handler {
	return NewHandlerWithSandbox(shareOrigin, "", trustedProxyCIDRs, shares, pubAssets)
}

// NewHandlerWithSandbox constructs the share gateway listener with frame-src strictly pinned
// to the configured sandbox origin (or 'none' when empty).
func NewHandlerWithSandbox(shareOrigin, sandboxOrigin string, trustedProxyCIDRs []string, shares ShareGateway, pubAssets SignedAssetGateway) http.Handler {
	cookieCfg := config.ResolveCookieSecurity(shareOrigin)
	normOrigin := strings.TrimRight(strings.TrimSpace(shareOrigin), "/")
	normSandbox := strings.TrimRight(strings.TrimSpace(sandboxOrigin), "/")
	var proxies []netip.Prefix
	for _, raw := range trustedProxyCIDRs {
		if pfx, err := netip.ParsePrefix(raw); err == nil {
			proxies = append(proxies, pfx)
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(renderShareRootHTML()))
	})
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

	// GET /s/{key}
	mux.HandleFunc("GET /s/{key}", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		cookieVal := findShareCookie(r, cookieCfg.ShareCookiePrefix, key)
		view, err := shares.RenderPublicShareView(r.Context(), key, cookieVal)
		if err != nil {
			renderShareError(w, err)
			return
		}
		if view.NeedsPassword {
			csrf := shares.ShareAuthCSRF(key)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(renderPasswordGateHTML(key, view.Title, csrf, "")))
			return
		}
		// Also bind short_code cookie if visitor used custom_slug.
		_ = cookieVal
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(renderPublicReadingHTML(view)))
	})

	// POST /s/{key}/auth
	mux.HandleFunc("POST /s/{key}/auth", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")))
		if sfs != "" && sfs != "same-origin" && sfs != "none" {
			http.Error(w, "cross-site request blocked", http.StatusForbidden)
			return
		}
		if origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/"); origin != "" && normOrigin != "" {
			// Referrer-Policy: no-referrer causes browsers to emit Origin: null on same-origin
			// form POSTs; accept it ONLY when Sec-Fetch-Site explicitly confirms same-origin.
			sameOriginNull := strings.EqualFold(origin, "null") && sfs == "same-origin"
			if !sameOriginNull && !strings.EqualFold(origin, normOrigin) {
				http.Error(w, "invalid origin", http.StatusForbidden)
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form submission", http.StatusBadRequest)
			return
		}
		csrf := r.PostFormValue("csrf")
		if !shares.VerifyShareAuthCSRF(key, csrf) {
			http.Error(w, "invalid CSRF token", http.StatusForbidden)
			return
		}
		password := r.FormValue("password")
		clientIP := resolveClientIP(r, proxies)
		meta, tok, err := shares.VerifyPasswordAndIssueCookie(r.Context(), key, password, clientIP)
		if err != nil {
			if ae, ok := errs.AsAppError(err); ok {
				if ae.Code == errs.ErrShareGone {
					renderShareError(w, err)
					return
				}
				if ae.Code == errs.ErrRateLimited {
					w.Header().Set("Retry-After", "60")
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte(renderPasswordGateHTML(key, "访问受限", shares.ShareAuthCSRF(key), "尝试次数过多，请稍后重试。")))
					return
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(renderPasswordGateHTML(key, "需要访问口令", shares.ShareAuthCSRF(key), "访问口令不正确，请重新输入。")))
			return
		}
		if tok != "" {
			// RFC 6265bis Host-Only cookie: NEVER set Domain.
			c := &http.Cookie{
				Name:     cookieCfg.ShareCookiePrefix + meta.ShortCode,
				Value:    tok,
				Path:     "/s/" + url.PathEscape(key),
				MaxAge:   12 * 3600,
				HttpOnly: true,
				Secure:   cookieCfg.Secure,
				SameSite: http.SameSiteLaxMode,
			}
			http.SetCookie(w, c)
			// Also store alias cookie keyed by the requested key if accessed via custom_slug.
			if key != meta.ShortCode {
				alias := *c
				alias.Name = cookieCfg.ShareCookiePrefix + key
				http.SetCookie(w, &alias)
			}
		}
		http.Redirect(w, r, "/s/"+url.PathEscape(key), http.StatusSeeOther)
	})

	// GET /s/{key}/raw
	mux.HandleFunc("GET /s/{key}/raw", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		cookieVal := findShareCookie(r, cookieCfg.ShareCookiePrefix, key)
		content, filename, err := shares.GetPublicShareRaw(r.Context(), key, cookieVal)
		if err != nil {
			renderShareError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+escapeQuotedHeader(filename)+`"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(content))
	})

	// GET /s/{key}/assets/{filename}
	mux.HandleFunc("GET /s/{key}/assets/{filename}", func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		filename := r.PathValue("filename")
		cookieVal := findShareCookie(r, cookieCfg.ShareCookiePrefix, key)
		asset, err := shares.GetPublicShareAsset(r.Context(), key, filename, cookieVal)
		if err != nil {
			renderShareError(w, err)
			return
		}
		w.Header().Set("Content-Type", asset.MIMEType)
		if strings.EqualFold(asset.MIMEType, "image/svg+xml") {
			w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
		} else if !strings.HasPrefix(strings.ToLower(asset.MIMEType), "image/") &&
			!strings.HasPrefix(strings.ToLower(asset.MIMEType), "audio/") &&
			!strings.HasPrefix(strings.ToLower(asset.MIMEType), "video/") {
			w.Header().Set("Content-Disposition", `attachment; filename="`+escapeQuotedHeader(asset.Filename)+`"`)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(asset.Data)
	})

	// GET /internal-signed-assets/{blob_id}?delivery=...&exp=...&sig=...
	mux.HandleFunc("GET /internal-signed-assets/{blob_id}", func(w http.ResponseWriter, r *http.Request) {
		if pubAssets == nil {
			http.Error(w, "gone", http.StatusGone)
			return
		}
		blobID := r.PathValue("blob_id")
		q := r.URL.Query()
		deliveryID := q.Get("delivery")
		exp, err := strconv.ParseInt(q.Get("exp"), 10, 64)
		sig := q.Get("sig")
		if err != nil || deliveryID == "" || sig == "" {
			http.Error(w, "gone", http.StatusGone)
			return
		}
		asset, err := pubAssets.VerifyAndReadSignedAsset(r.Context(), blobID, deliveryID, exp, sig)
		if err != nil {
			renderShareError(w, err)
			return
		}
		w.Header().Set("Content-Type", asset.MIMEType)
		lowerMIME := strings.ToLower(asset.MIMEType)
		if lowerMIME == "image/svg+xml" || strings.HasPrefix(lowerMIME, "text/html") {
			w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
		} else if !strings.HasPrefix(lowerMIME, "image/") &&
			!strings.HasPrefix(lowerMIME, "audio/") &&
			!strings.HasPrefix(lowerMIME, "video/") {
			w.Header().Set("Content-Disposition", `attachment; filename="`+escapeQuotedHeader(asset.Filename)+`"`)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(asset.Data)
	})

	return shareSecurityHeadersMiddleware(normSandbox, mux)
}

func findShareCookie(r *http.Request, prefix, key string) string {
	if c, err := r.Cookie(prefix + key); err == nil && c.Value != "" {
		return c.Value
	}
	return ""
}

func renderShareError(w http.ResponseWriter, err error) {
	status := http.StatusGone
	if ae, ok := errs.AsAppError(err); ok {
		status = ae.Code.HTTPStatus()
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if status == http.StatusGone {
		_, _ = w.Write([]byte(renderGoneHTML()))
		return
	}
	_, _ = w.Write([]byte(renderGenericErrorHTML(status, err.Error())))
}

func shareSecurityHeadersMiddleware(sandboxOrigin string, next http.Handler) http.Handler {
	frameSrc := "'none'"
	if sandboxOrigin != "" {
		frameSrc = sandboxOrigin
	}
	csp := "default-src 'none'; style-src 'unsafe-inline'; img-src 'self' data:; media-src 'self'; frame-src " + frameSrc + "; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store, private, max-age=0")
		h.Set("Pragma", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Content-Security-Policy", csp)
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), clipboard-read=(), clipboard-write=()")
		next.ServeHTTP(w, r)
	})
}

func resolveClientIP(r *http.Request, trusted []netip.Prefix) string {
	remote := r.RemoteAddr
	if idx := strings.LastIndex(remote, ":"); idx > 0 {
		remote = strings.Trim(remote[:idx], "[]")
	}
	peerIP, parseErr := netip.ParseAddr(remote)
	if parseErr != nil {
		return remote
	}
	isTrusted := false
	for _, pfx := range trusted {
		if pfx.Contains(peerIP.Unmap()) {
			isTrusted = true
			break
		}
	}
	if !isTrusted {
		return peerIP.Unmap().String()
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.TrimSpace(parts[i])
			if ip, e := netip.ParseAddr(cand); e == nil {
				u := ip.Unmap()
				hopTrusted := false
				for _, pfx := range trusted {
					if pfx.Contains(u) {
						hopTrusted = true
						break
					}
				}
				if !hopTrusted {
					return u.String()
				}
			}
		}
	}
	return peerIP.Unmap().String()
}

func escapeQuotedHeader(s string) string {
	return strings.NewReplacer(`"`, "", "\r", "", "\n", "", `\`, "").Replace(s)
}
