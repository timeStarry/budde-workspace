package httpapp

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

const (
	oidcCookiePath      = "/api/v1/auth/oidc"
	maxOIDCReturnToLen  = 2048
)

// SanitizeOIDCReturnTo validates a post-login redirect target as a local same-origin relative path.
// Preserves safe local paths and query strings (such as /oauth/authorize?... and /oauth/consent?...)
// while rejecting protocol-relative URLs, backslashes, control characters, and /api/v1/auth/ loops.
func SanitizeOIDCReturnTo(raw string) string {
	if raw == "" || len(raw) > maxOIDCReturnToLen {
		return "/"
	}
	if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsRune(raw, '\\') {
		return "/"
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return "/"
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil {
		return "/"
	}
	if !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return "/"
	}
	cleanLower := strings.ToLower(path.Clean(u.Path))
	rawLower := strings.ToLower(u.Path)
	if strings.HasPrefix(rawLower, "/api/v1/auth/") || rawLower == "/api/v1/auth" ||
		strings.HasPrefix(cleanLower, "/api/v1/auth/") || cleanLower == "/api/v1/auth" {
		return "/"
	}
	out := u.RequestURI()
	if u.Fragment != "" {
		out += "#" + u.Fragment
	}
	if !strings.HasPrefix(out, "/") || strings.HasPrefix(out, "//") {
		return "/"
	}
	return out
}

func (s *Server) oidcStateCookieName() string {
	if s.cookieCfg.Secure {
		return "__Secure-budde_oidc_state"
	}
	return "budde_oidc_state"
}

func (s *Server) setOIDCStateCookie(w http.ResponseWriter, value string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.oidcStateCookieName(),
		Value:    value,
		Path:     oidcCookiePath,
		Expires:  expiresAt,
		MaxAge:   int(security.MaxOIDCStateTTL / time.Second),
		HttpOnly: true,
		Secure:   s.cookieCfg.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearOIDCStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.oidcStateCookieName(),
		Value:    "",
		Path:     oidcCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieCfg.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func redirectOIDCError(w http.ResponseWriter, r *http.Request, errCode string) {
	q := url.Values{}
	q.Set("oidc_error", errCode)
	http.Redirect(w, r, "/login?"+q.Encode(), http.StatusFound)
}

func (s *Server) handleAuthOIDCStart(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.OIDCEnabled() || s.oidc == nil || s.keys == nil {
		writeErrorCode(w, r, errs.ErrNotFound, "OIDC single sign-on is not enabled")
		return
	}

	returnTo := SanitizeOIDCReturnTo(r.URL.Query().Get("return_to"))
	now := time.Now().UTC()
	stateClaims, challenge, err := auth.GenerateOIDCFlowParams(returnTo, now)
	if err != nil {
		s.logger.Error("oidc state generation failed", "request_id", requestIDFromContext(r.Context()))
		redirectOIDCError(w, r, "session_failed")
		return
	}
	signedState, err := s.keys.SignOIDCState(stateClaims)
	if err != nil {
		s.logger.Error("oidc state signing failed", "request_id", requestIDFromContext(r.Context()))
		redirectOIDCError(w, r, "session_failed")
		return
	}
	authURL, err := s.oidc.AuthorizationURL(r.Context(), stateClaims.State, stateClaims.Nonce, challenge)
	if err != nil {
		s.logger.Warn("oidc discovery failed on start", "reason", safeOIDCErrCode(err), "request_id", requestIDFromContext(r.Context()))
		redirectOIDCError(w, r, safeOIDCErrCode(err))
		return
	}

	s.setOIDCStateCookie(w, signedState, time.Unix(stateClaims.Exp, 0).UTC())
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleAuthOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.OIDCEnabled() || s.oidc == nil || s.keys == nil {
		writeErrorCode(w, r, errs.ErrNotFound, "OIDC single sign-on is not enabled")
		return
	}

	// Always clear the single-use OIDC state cookie immediately.
	s.clearOIDCStateCookie(w)

	q := r.URL.Query()
	if idpErr := strings.TrimSpace(q.Get("error")); idpErr != "" {
		if idpErr == "access_denied" {
			redirectOIDCError(w, r, "access_denied")
			return
		}
		redirectOIDCError(w, r, "idp_error")
		return
	}

	stateCookie, err := r.Cookie(s.oidcStateCookieName())
	if err != nil || strings.TrimSpace(stateCookie.Value) == "" {
		redirectOIDCError(w, r, "invalid_state")
		return
	}
	stateClaims, err := s.keys.VerifyOIDCState(stateCookie.Value)
	if err != nil {
		redirectOIDCError(w, r, "invalid_state")
		return
	}
	suppliedState := q.Get("state")
	if suppliedState == "" || subtle.ConstantTimeCompare([]byte(suppliedState), []byte(stateClaims.State)) != 1 {
		redirectOIDCError(w, r, "invalid_state")
		return
	}

	code := strings.TrimSpace(q.Get("code"))
	if code == "" {
		redirectOIDCError(w, r, "missing_code")
		return
	}

	ident, err := s.oidc.ExchangeAndVerify(r.Context(), code, stateClaims.Verifier, stateClaims.Nonce)
	if err != nil {
		errCode := safeOIDCErrCode(err)
		s.logger.Warn("oidc callback verification failed", "reason", errCode, "request_id", requestIDFromContext(r.Context()))
		redirectOIDCError(w, r, errCode)
		return
	}

	sess, err := s.auth.LoginOwnerOIDC(r.Context(), ident.Sub, ident.Email, r.UserAgent(), clientIPFromContext(r.Context()))
	if err != nil {
		if ae, ok := errs.AsAppError(err); ok && ae.Code == errs.ErrForbidden {
			redirectOIDCError(w, r, "uninitialized")
			return
		}
		s.logger.Error("oidc owner session creation failed", "request_id", requestIDFromContext(r.Context()))
		redirectOIDCError(w, r, "session_failed")
		return
	}

	s.setSessionCookie(w, sess.RawToken, sess.ExpiresAt)
	http.Redirect(w, r, SanitizeOIDCReturnTo(stateClaims.ReturnTo), http.StatusFound)
}

func safeOIDCErrCode(err error) string {
	var oe *auth.OIDCError
	if errors.As(err, &oe) {
		switch oe.Kind {
		case auth.OIDCErrProviderUnavailable,
			auth.OIDCErrTokenExchange,
			auth.OIDCErrInvalidIDToken,
			auth.OIDCErrIdentityNotAllowed:
			return string(oe.Kind)
		}
	}
	return string(auth.OIDCErrTokenExchange)
}
