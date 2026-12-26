package httpapp

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
)

type ctxKey string

const (
	ctxRequestID ctxKey = "request_id"
	ctxClientIP  ctxKey = "client_ip"
	ctxSession   ctxKey = "session"
	ctxAuthVia   ctxKey = "auth_via" // "cookie" or "bearer"
)

func requestIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxRequestID).(string)
	return v
}

func clientIPFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxClientIP).(string)
	return v
}

func sessionFromContext(ctx context.Context) (auth.SessionInfo, bool) {
	v, ok := ctx.Value(ctxSession).(auth.SessionInfo)
	return v, ok
}

func actorFromRequest(r *http.Request) workspace.Actor {
	sess, _ := sessionFromContext(r.Context())
	return workspace.Actor{
		Type:           "owner",
		ID:             sess.User.ID,
		OriginClientID: strings.TrimSpace(r.Header.Get("X-Budde-Client-Id")),
	}
}

func (s *Server) requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if reqID == "" || len(reqID) > 64 {
			reqID = id.NewULID()
		}
		w.Header().Set("X-Request-Id", reqID)
		ctx := context.WithValue(r.Context(), ctxRequestID, reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) trustedProxyMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			remoteHost = r.RemoteAddr
		}
		clientIP := remoteHost
		if peer, parseErr := netip.ParseAddr(remoteHost); parseErr == nil && s.isTrustedProxy(peer.Unmap()) {
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				parts := strings.Split(xff, ",")
				for i := len(parts) - 1; i >= 0; i-- {
					cand := strings.TrimSpace(parts[i])
					if ip, err := netip.ParseAddr(cand); err == nil {
						if !s.isTrustedProxy(ip.Unmap()) {
							clientIP = ip.Unmap().String()
							break
						}
					}
				}
			}
		}
		ctx := context.WithValue(r.Context(), ctxClientIP, clientIP)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) isTrustedProxy(addr netip.Addr) bool {
	for _, pfx := range s.trustedProxies {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				s.logger.Error("http panic recovered", "path", r.URL.Path, "panic", rec, "request_id", requestIDFromContext(r.Context()))
				writeErrorCode(w, r, errs.Code("ERR_INTERNAL"), "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) securityHeadersMiddleware(next http.Handler) http.Handler {
	appCSP := s.buildAppCSP()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		h.Set("Content-Security-Policy", appCSP)
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/oauth/") {
			h.Set("Cache-Control", "no-store, private, max-age=0")
			h.Set("Pragma", "no-cache")
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) buildAppCSP() string {
	frameSrc := "'self'"
	if sbx := strings.TrimRight(strings.TrimSpace(s.cfg.SandboxPublicOrigin), "/"); sbx != "" {
		frameSrc = "'self' " + sbx
	}
	imgSrc := "'self' data: blob: https:"
	if s.cfg.Profile == "profile_a" {
		imgSrc = "'self' data: blob: https: http:"
	}
	return "default-src 'self'; " +
		"script-src 'self' 'wasm-unsafe-eval' blob:; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src " + imgSrc + "; " +
		"font-src 'self' data:; " +
		"media-src 'self' data: blob:; " +
		"connect-src 'self' data: blob:; " +
		"worker-src 'self' blob:; " +
		"frame-src " + frameSrc + "; " +
		"object-src 'none'; " +
		"base-uri 'self'; " +
		"form-action 'self'; " +
		"frame-ancestors 'none'"
}

func (s *Server) bodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Allow larger streaming limits for media, HTML artifact, canvas, MCP, and portable bundle dry-run uploads.
		limit := int64(4 * 1024 * 1024)
		p := r.URL.Path
		if strings.HasSuffix(p, "/media") || strings.HasSuffix(p, "/artifacts") || strings.HasSuffix(p, "/artifact") {
			limit = 520 * 1024 * 1024
		} else if strings.HasSuffix(p, "/import/dry-run") {
			limit = 520 * 1024 * 1024
		} else if p == "/mcp" {
			limit = 20 * 1024 * 1024
		} else if strings.HasSuffix(p, "/canvas") {
			limit = 12 * 1024 * 1024
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

// requireAuth rejects URL token parameters, verifies Bearer or Cookie session,
// and enforces Origin + stateless HMAC X-Budde-CSRF for cookie mutations.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Has("token") || q.Has("access_token") {
			writeErrorCode(w, r, errs.ErrUnauthorized, "tokens in URL query parameters are forbidden")
			return
		}

		var rawToken string
		authVia := ""
		if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
			rawToken = strings.TrimSpace(authz[7:])
			authVia = "bearer"
		} else if c, err := r.Cookie(s.cookieCfg.SessionCookieName); err == nil && c.Value != "" {
			rawToken = c.Value
			authVia = "cookie"
		}

		if rawToken == "" {
			writeErrorCode(w, r, errs.ErrUnauthorized, "authentication required")
			return
		}
		sess, err := s.auth.AuthenticateSession(r.Context(), rawToken)
		if err != nil {
			writeError(w, r, s.logger, err)
			return
		}

		if authVia == "cookie" && isMutatingMethod(r.Method) {
			if !s.checkOrigin(r) {
				writeErrorCode(w, r, errs.ErrUnauthorized, "cross-origin request rejected")
				return
			}
			csrfHeader := strings.TrimSpace(r.Header.Get("X-Budde-CSRF"))
			if !s.auth.VerifyCSRF(sess.SessionID, csrfHeader) {
				writeErrorCode(w, r, errs.ErrUnauthorized, "invalid or missing X-Budde-CSRF header")
				return
			}
		}

		ctx := context.WithValue(r.Context(), ctxSession, sess)
		ctx = context.WithValue(ctx, ctxAuthVia, authVia)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) checkOrigin(r *http.Request) bool {
	origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
	if origin != "" {
		return strings.EqualFold(origin, s.appOrigin)
	}
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs != "" {
		return sfs == "same-origin" || sfs == "none"
	}
	// Non-browser local CLI requests without Origin/Sec-Fetch-Site pass CSRF token check next.
	return true
}

func isMutatingMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

var _ = slog.Default
