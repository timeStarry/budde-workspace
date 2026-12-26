package httpapp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func setOAuthCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Accept")
}

func (s *Server) oauthOrigin(r *http.Request) string {
	if s.appOrigin != "" {
		return s.appOrigin
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func writeOAuthError(w http.ResponseWriter, status int, code, desc string) {
	setOAuthCORS(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":             code,
		"error_description": desc,
	})
}

func (s *Server) handleOAuthProtectedResource(w http.ResponseWriter, r *http.Request) {
	setOAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	origin := s.oauthOrigin(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 origin + "/mcp",
		"authorization_servers":    []string{origin},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"mcp"},
	})
}

func (s *Server) handleOAuthAuthServerMetadata(w http.ResponseWriter, r *http.Request) {
	setOAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	origin := s.oauthOrigin(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                origin,
		"authorization_endpoint":                origin + "/oauth/authorize",
		"token_endpoint":                        origin + "/oauth/token",
		"registration_endpoint":                 origin + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                      []string{"mcp"},
	})
}

func (s *Server) handleOAuthRegister(w http.ResponseWriter, r *http.Request) {
	setOAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.mcp.CheckOAuthRateLimit("register", clientIPFromContext(r.Context()), 20, time.Hour); err != nil {
		w.Header().Set("Retry-After", "60")
		writeOAuthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many client registrations; retry later")
		return
	}
	var req mcp.OAuthClientRegisterRequest
	if err := decodeJSON(r, &req); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "invalid JSON payload")
		return
	}
	client, err := s.mcp.RegisterOAuthClient(r.Context(), req)
	if err != nil {
		var oe *mcp.OAuthError
		if errors.As(err, &oe) {
			writeOAuthError(w, oe.HTTPStatus, oe.Code, oe.Description)
			return
		}
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusCreated, client)
}

func (s *Server) handleOAuthAuthorizeRedirect(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("response_type") != "code" {
		writeOAuthError(w, http.StatusBadRequest, "unsupported_response_type", "only response_type=code is supported")
		return
	}
	if !strings.EqualFold(q.Get("code_challenge_method"), "S256") || strings.TrimSpace(q.Get("code_challenge")) == "" {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "PKCE S256 code_challenge is required")
		return
	}
	if _, err := s.mcp.ValidateOAuthAuthorize(r.Context(), q.Get("client_id"), q.Get("redirect_uri")); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	http.Redirect(w, r, "/oauth/consent?"+r.URL.RawQuery, http.StatusFound)
}

func (s *Server) handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	setOAuthCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.mcp.CheckOAuthRateLimit("token", clientIPFromContext(r.Context()), 60, time.Minute); err != nil {
		w.Header().Set("Retry-After", "60")
		writeOAuthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "too many token requests; retry later")
		return
	}
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	var grantType, code, clientID, redirectURI, verifier, resource, refreshToken string
	if strings.Contains(ct, "application/json") {
		var body struct {
			GrantType    string `json:"grant_type"`
			Code         string `json:"code"`
			ClientID     string `json:"client_id"`
			RedirectURI  string `json:"redirect_uri"`
			CodeVerifier string `json:"code_verifier"`
			Resource     string `json:"resource"`
			RefreshToken string `json:"refresh_token"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
			return
		}
		grantType = body.GrantType
		code = body.Code
		clientID = body.ClientID
		redirectURI = body.RedirectURI
		verifier = body.CodeVerifier
		resource = body.Resource
		refreshToken = body.RefreshToken
	} else {
		if err := r.ParseForm(); err != nil {
			writeOAuthError(w, http.StatusBadRequest, "invalid_request", "invalid form body")
			return
		}
		grantType = r.FormValue("grant_type")
		code = r.FormValue("code")
		clientID = r.FormValue("client_id")
		redirectURI = r.FormValue("redirect_uri")
		verifier = r.FormValue("code_verifier")
		resource = r.FormValue("resource")
		refreshToken = r.FormValue("refresh_token")
	}

	var (
		tok mcp.OAuthTokenResponse
		err error
	)
	switch grantType {
	case "authorization_code":
		tok, err = s.mcp.ExchangeOAuthCode(r.Context(), mcp.OAuthExchangeCodeRequest{
			Code:         code,
			ClientID:     clientID,
			RedirectURI:  redirectURI,
			CodeVerifier: verifier,
			Resource:     resource,
		})
	case "refresh_token":
		tok, err = s.mcp.RefreshOAuthToken(r.Context(), mcp.OAuthRefreshRequest{
			RefreshToken: refreshToken,
			ClientID:     clientID,
		})
	default:
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "supported grant types: authorization_code, refresh_token")
		return
	}
	if err != nil {
		var oe *mcp.OAuthError
		if errors.As(err, &oe) {
			writeOAuthError(w, oe.HTTPStatus, oe.Code, oe.Description)
			return
		}
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "token exchange failed")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeJSON(w, http.StatusOK, tok)
}

func (s *Server) handleOAuthConsentContext(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	client, err := s.mcp.ValidateOAuthAuthorize(r.Context(), q.Get("client_id"), q.Get("redirect_uri"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"client": client,
	})
}

func (s *Server) handleOAuthAuthorizeDecision(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Approve             bool                  `json:"approve"`
		ClientID            string                `json:"client_id"`
		RedirectURI         string                `json:"redirect_uri"`
		State               string                `json:"state"`
		CodeChallenge       string                `json:"code_challenge"`
		CodeChallengeMethod string                `json:"code_challenge_method"`
		Resource            string                `json:"resource"`
		Scope               string                `json:"scope"`
		TokenName           string                `json:"token_name"`
		SpaceScopes         []mcp.SpaceScopeGrant `json:"space_scopes"`
		GlobalCapabilities  []string              `json:"global_capabilities"`
		RateLimitTier       string                `json:"rate_limit_tier"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if _, err := s.mcp.ValidateOAuthAuthorize(r.Context(), req.ClientID, req.RedirectURI); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	target, err := url.Parse(strings.TrimSpace(req.RedirectURI))
	if err != nil {
		writeError(w, r, s.logger, errs.New(errs.ErrValidationFailed, "invalid redirect_uri"))
		return
	}
	params := target.Query()
	if req.State != "" {
		params.Set("state", req.State)
	}
	if !req.Approve {
		params.Set("error", "access_denied")
		params.Set("error_description", "The owner denied access")
		target.RawQuery = params.Encode()
		writeJSON(w, http.StatusOK, map[string]string{"redirect_url": target.String()})
		return
	}
	code, err := s.mcp.ApproveOAuthAuthorize(r.Context(), mcp.OAuthAuthorizeApproveRequest{
		ClientID:            req.ClientID,
		RedirectURI:         req.RedirectURI,
		CodeChallenge:       req.CodeChallenge,
		CodeChallengeMethod: req.CodeChallengeMethod,
		Resource:            req.Resource,
		Scope:               req.Scope,
		TokenName:           req.TokenName,
		SpaceScopes:         req.SpaceScopes,
		GlobalCapabilities:  req.GlobalCapabilities,
		RateLimitTier:       req.RateLimitTier,
	})
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	params.Set("code", code)
	target.RawQuery = params.Encode()
	writeJSON(w, http.StatusOK, map[string]string{"redirect_url": target.String()})
}
