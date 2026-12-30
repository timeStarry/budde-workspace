package httpapp

import (
	"net/http"
	"strconv"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

type authStatusResponse struct {
	Initialized          bool   `json:"initialized"`
	Authenticated        bool   `json:"authenticated"`
	OIDCEnabled          bool   `json:"oidc_enabled"`
	OIDCDisplayName      string `json:"oidc_display_name,omitempty"`
	PasswordLoginEnabled bool   `json:"password_login_enabled"`
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	initialized, err := s.auth.Status(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	authenticated := false
	if initialized {
		if c, cErr := r.Cookie(s.cookieCfg.SessionCookieName); cErr == nil && c.Value != "" {
			if _, aErr := s.auth.AuthenticateSession(r.Context(), c.Value); aErr == nil {
				authenticated = true
			}
		}
	}
	oidcEnabled := s.cfg.OIDCEnabled()
	displayName := ""
	if oidcEnabled {
		displayName = s.cfg.EffectiveOIDCDisplayName()
	}
	writeJSON(w, http.StatusOK, authStatusResponse{
		Initialized:          initialized,
		Authenticated:        authenticated,
		OIDCEnabled:          oidcEnabled,
		OIDCDisplayName:      displayName,
		PasswordLoginEnabled: s.cfg.PasswordLoginEnabled(),
	})
}

func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	if !s.checkOrigin(r) {
		writeErrorCode(w, r, errs.ErrUnauthorized, "cross-origin setup rejected")
		return
	}
	var req auth.SetupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	sess, err := s.auth.Setup(r.Context(), req, r.UserAgent(), clientIPFromContext(r.Context()))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	s.setSessionCookie(w, sess.RawToken, sess.ExpiresAt)
	writeJSON(w, http.StatusCreated, sess)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !s.checkOrigin(r) {
		writeErrorCode(w, r, errs.ErrUnauthorized, "cross-origin login rejected")
		return
	}
	if !s.cfg.PasswordLoginEnabled() {
		writeErrorCode(w, r, errs.ErrForbidden, "password login is disabled; sign in with single sign-on")
		return
	}
	var req auth.LoginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	sess, err := s.auth.Login(r.Context(), req, r.UserAgent(), clientIPFromContext(r.Context()))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	s.setSessionCookie(w, sess.RawToken, sess.ExpiresAt)
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFromContext(r.Context())
	if err := s.auth.Logout(r.Context(), sess.SessionID, sess.User.ID, r.UserAgent(), clientIPFromContext(r.Context())); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleAuthSession(w http.ResponseWriter, r *http.Request) {
	sess, _ := sessionFromContext(r.Context())
	writeJSON(w, http.StatusOK, sess)
}

func (s *Server) handleAuthActivityHeatmap(w http.ResponseWriter, r *http.Request) {
	days := 365
	if raw := r.URL.Query().Get("days"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			days = n
		}
	}
	tzOffset := 0
	if raw := r.URL.Query().Get("tz_offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			tzOffset = n
		}
	}
	res, err := s.auth.GetActivityHeatmap(r.Context(), days, tzOffset)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieCfg.SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   s.cookieCfg.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieCfg.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieCfg.Secure,
		SameSite: http.SameSiteLaxMode,
	})
}
