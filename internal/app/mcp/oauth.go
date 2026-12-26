package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
)

const (
	oauthClientIDPrefix    = "bdw_cli_"
	oauthAuthCodePrefix    = "bdw_code_"
	oauthRefreshPrefix     = "bdw_rt_"
	oauthAuthCodeTTL       = 10 * time.Minute
	oauthAccessTokenTTL    = 24 * time.Hour
	oauthRefreshTokenTTL   = 30 * 24 * time.Hour
	oauthAccessExpiresSecs = int(oauthAccessTokenTTL / time.Second)
)

var (
	customSchemeRe  = regexp.MustCompile(`^[a-z][a-z0-9+.-]{1,30}://`)
	codeChallengeRe = regexp.MustCompile(`^[A-Za-z0-9\-_]{43,128}$`)
)

// OAuthClientRegisterRequest implements RFC 7591 dynamic client registration.
type OAuthClientRegisterRequest struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// OAuthClientSummary is returned by DCR and consent context APIs.
type OAuthClientSummary struct {
	ClientID                string    `json:"client_id"`
	ClientName              string    `json:"client_name"`
	RedirectURIs            []string  `json:"redirect_uris"`
	GrantTypes              []string  `json:"grant_types"`
	TokenEndpointAuthMethod string    `json:"token_endpoint_auth_method"`
	ClientIDIssuedAt        int64     `json:"client_id_issued_at"`
	CreatedAt               time.Time `json:"-"`
}

// OAuthAuthorizeApproveRequest captures Owner's consent decision.
type OAuthAuthorizeApproveRequest struct {
	ClientID            string            `json:"client_id"`
	RedirectURI         string            `json:"redirect_uri"`
	CodeChallenge       string            `json:"code_challenge"`
	CodeChallengeMethod string            `json:"code_challenge_method"`
	Resource            string            `json:"resource"`
	Scope               string            `json:"scope"`
	TokenName           string            `json:"token_name"`
	SpaceScopes         []SpaceScopeGrant `json:"space_scopes"`
	GlobalCapabilities  []string          `json:"global_capabilities"`
	RateLimitTier       string            `json:"rate_limit_tier"`
}

// OAuthTokenResponse is the standard RFC 6749 token payload.
type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope,omitempty"`
}

// OAuthExchangeCodeRequest exchanges an authorization code + PKCE verifier for tokens.
type OAuthExchangeCodeRequest struct {
	Code         string
	ClientID     string
	RedirectURI  string
	CodeVerifier string
	Resource     string
}

// OAuthRefreshRequest exchanges a refresh token for a rotated access+refresh pair.
type OAuthRefreshRequest struct {
	RefreshToken string
	ClientID     string
}

// OAuthError carries RFC 6749 error_code + description for /oauth/token & /oauth/register.
type OAuthError struct {
	Code        string
	Description string
	HTTPStatus  int
}

func (e *OAuthError) Error() string {
	return e.Code + ": " + e.Description
}

func generatePrefixedSecret(prefix string, length int) (string, error) {
	var b strings.Builder
	b.WriteString(prefix)
	max := big.NewInt(int64(len(tokenAlphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(tokenAlphabet[n.Int64()])
	}
	return b.String(), nil
}

func isValidOAuthRedirectURI(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 512 {
		return false
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "file:") || strings.HasPrefix(lower, "vbscript:") ||
		strings.HasPrefix(lower, "blob:") || strings.HasPrefix(lower, "about:") {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Fragment != "" {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		h := strings.ToLower(u.Hostname())
		return h == "127.0.0.1" || h == "localhost" || h == "::1"
	case "https":
		return u.Host != ""
	default:
		return customSchemeRe.MatchString(lower)
	}
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

// redirectURIMatches enforces exact match, or RFC 8252 dynamic-port match for loopback HTTP URIs.
func redirectURIMatches(registered, requested string) bool {
	if registered == requested {
		return true
	}
	regU, err1 := url.Parse(registered)
	reqU, err2 := url.Parse(requested)
	if err1 != nil || err2 != nil {
		return false
	}
	if strings.EqualFold(regU.Scheme, "http") && strings.EqualFold(reqU.Scheme, "http") &&
		isLoopbackHost(regU.Hostname()) && isLoopbackHost(reqU.Hostname()) &&
		strings.EqualFold(regU.Hostname(), reqU.Hostname()) &&
		regU.Path == reqU.Path && regU.RawQuery == reqU.RawQuery {
		return true
	}
	return false
}

// VerifyPKCES256 validates RFC 7636 S256 code_verifier against code_challenge in constant time.
func VerifyPKCES256(verifier, challenge string) bool {
	v := strings.TrimSpace(verifier)
	c := strings.TrimSpace(challenge)
	if len(v) < 43 || len(v) > 128 || !codeChallengeRe.MatchString(c) {
		return false
	}
	sum := sha256.Sum256([]byte(v))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(computed), []byte(c)) == 1
}

func (s *Service) isAllowedOAuthResource(resource string) bool {
	res := strings.TrimRight(strings.TrimSpace(resource), "/")
	if res == "" {
		return true
	}
	origin := strings.TrimRight(strings.TrimSpace(s.appPublicOrigin), "/")
	if origin == "" {
		return true
	}
	return res == origin || res == origin+"/mcp"
}

// RegisterOAuthClient implements RFC 7591 dynamic client registration.
func (s *Service) RegisterOAuthClient(ctx context.Context, req OAuthClientRegisterRequest) (OAuthClientSummary, error) {
	name := strings.TrimSpace(req.ClientName)
	if name == "" {
		name = "MCP Client"
	}
	if len([]rune(name)) > 120 {
		name = string([]rune(name)[:120])
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > 10 {
		return OAuthClientSummary{}, &OAuthError{
			Code:        "invalid_redirect_uri",
			Description: "redirect_uris must contain 1..10 valid URIs",
			HTTPStatus:  400,
		}
	}
	cleanURIs := make([]string, 0, len(req.RedirectURIs))
	for _, raw := range req.RedirectURIs {
		u := strings.TrimSpace(raw)
		if !isValidOAuthRedirectURI(u) {
			return OAuthClientSummary{}, &OAuthError{
				Code:        "invalid_redirect_uri",
				Description: "unsupported redirect_uri: " + u,
				HTTPStatus:  400,
			}
		}
		cleanURIs = append(cleanURIs, u)
	}
	grants := []string{"authorization_code", "refresh_token"}
	if len(req.GrantTypes) > 0 {
		allowed := map[string]bool{"authorization_code": true, "refresh_token": true}
		filtered := make([]string, 0, 2)
		seen := map[string]bool{}
		for _, g := range req.GrantTypes {
			lg := strings.ToLower(strings.TrimSpace(g))
			if allowed[lg] && !seen[lg] {
				seen[lg] = true
				filtered = append(filtered, lg)
			}
		}
		if len(filtered) > 0 {
			grants = filtered
		}
	}
	clientID, err := generatePrefixedSecret(oauthClientIDPrefix, 24)
	if err != nil {
		return OAuthClientSummary{}, err
	}
	urisJSON, _ := json.Marshal(cleanURIs)
	grantsJSON, _ := json.Marshal(grants)
	var createdAt time.Time
	if err := s.txr.Pool().QueryRow(ctx, `
		INSERT INTO mcp_oauth_clients (client_id, client_name, redirect_uris, grant_types, token_endpoint_auth_method)
		VALUES ($1, $2, $3, $4, 'none')
		RETURNING created_at
	`, clientID, name, urisJSON, grantsJSON).Scan(&createdAt); err != nil {
		return OAuthClientSummary{}, err
	}
	return OAuthClientSummary{
		ClientID:                clientID,
		ClientName:              name,
		RedirectURIs:            cleanURIs,
		GrantTypes:              grants,
		TokenEndpointAuthMethod: "none",
		ClientIDIssuedAt:        createdAt.Unix(),
		CreatedAt:               createdAt,
	}, nil
}

// ValidateOAuthAuthorize checks that client_id exists and redirect_uri matches a registered URI.
func (s *Service) ValidateOAuthAuthorize(ctx context.Context, clientID, redirectURI string) (OAuthClientSummary, error) {
	cid := strings.TrimSpace(clientID)
	ruri := strings.TrimSpace(redirectURI)
	if cid == "" || ruri == "" {
		return OAuthClientSummary{}, errs.New(errs.ErrValidationFailed, "client_id and redirect_uri are required")
	}
	var out OAuthClientSummary
	var urisRaw, grantsRaw []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT client_id, client_name, redirect_uris, grant_types, token_endpoint_auth_method, created_at
		FROM mcp_oauth_clients WHERE client_id = $1
	`, cid).Scan(&out.ClientID, &out.ClientName, &urisRaw, &grantsRaw, &out.TokenEndpointAuthMethod, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return OAuthClientSummary{}, errs.New(errs.ErrNotFound, "unknown oauth client_id")
	}
	if err != nil {
		return OAuthClientSummary{}, err
	}
	_ = json.Unmarshal(urisRaw, &out.RedirectURIs)
	_ = json.Unmarshal(grantsRaw, &out.GrantTypes)
	out.ClientIDIssuedAt = out.CreatedAt.Unix()
	matched := false
	for _, reg := range out.RedirectURIs {
		if redirectURIMatches(reg, ruri) {
			matched = true
			break
		}
	}
	if !matched {
		return OAuthClientSummary{}, errs.New(errs.ErrValidationFailed, "redirect_uri does not match registered client")
	}
	return out, nil
}

// ApproveOAuthAuthorize mints a short-lived single-use authorization code bound to PKCE S256 and chosen scopes.
func (s *Service) ApproveOAuthAuthorize(ctx context.Context, req OAuthAuthorizeApproveRequest) (string, error) {
	if _, err := s.ValidateOAuthAuthorize(ctx, req.ClientID, req.RedirectURI); err != nil {
		return "", err
	}
	if !strings.EqualFold(strings.TrimSpace(req.CodeChallengeMethod), "S256") || !codeChallengeRe.MatchString(strings.TrimSpace(req.CodeChallenge)) {
		return "", errs.New(errs.ErrValidationFailed, "valid S256 code_challenge is required")
	}
	if !s.isAllowedOAuthResource(req.Resource) {
		return "", errs.New(errs.ErrValidationFailed, "invalid resource parameter")
	}
	name := strings.TrimSpace(req.TokenName)
	if name == "" || len([]rune(name)) > 64 {
		return "", errs.New(errs.ErrValidationFailed, "token_name must be 1..64 characters")
	}
	tier := strings.TrimSpace(req.RateLimitTier)
	if tier == "" {
		tier = "standard"
	}
	if tier != "restricted" && tier != "standard" && tier != "elevated" {
		return "", errs.New(errs.ErrValidationFailed, "invalid rate_limit_tier")
	}
	grants, err := validateScopeGrants(req.SpaceScopes)
	if err != nil {
		return "", err
	}
	globalCaps, err := validateGlobalCapabilities(req.GlobalCapabilities)
	if err != nil {
		return "", err
	}
	if len(grants) == 0 && len(globalCaps) == 0 {
		return "", errs.New(errs.ErrValidationFailed, "at least one space scope or global capability is required")
	}
	code, err := generatePrefixedSecret(oauthAuthCodePrefix, 36)
	if err != nil {
		return "", err
	}
	scopesJSON, _ := json.Marshal(grants)
	globalJSON, _ := json.Marshal(globalCaps)
	exp := time.Now().UTC().Add(oauthAuthCodeTTL)
	if _, err := s.txr.Pool().Exec(ctx, `
		INSERT INTO mcp_oauth_auth_codes (
			code_hash, client_id, redirect_uri, code_challenge, code_challenge_method,
			resource, scope, token_name, space_scopes, global_capabilities, rate_limit_tier, expires_at
		)
		VALUES ($1,$2,$3,$4,'S256',$5,$6,$7,$8,$9,$10,$11)
	`, hashToken(code), strings.TrimSpace(req.ClientID), strings.TrimSpace(req.RedirectURI),
		strings.TrimSpace(req.CodeChallenge), strings.TrimSpace(req.Resource), strings.TrimSpace(req.Scope),
		name, scopesJSON, globalJSON, tier, exp); err != nil {
		return "", err
	}
	return code, nil
}

// ExchangeOAuthCode atomically consumes an auth code, verifies PKCE S256, and issues a unified mcp_token + refresh token.
func (s *Service) ExchangeOAuthCode(ctx context.Context, req OAuthExchangeCodeRequest) (OAuthTokenResponse, error) {
	code := strings.TrimSpace(req.Code)
	if code == "" {
		return OAuthTokenResponse{}, &OAuthError{Code: "invalid_grant", Description: "missing authorization code", HTTPStatus: 400}
	}
	if !s.isAllowedOAuthResource(req.Resource) {
		return OAuthTokenResponse{}, &OAuthError{Code: "invalid_target", Description: "resource does not match server origin", HTTPStatus: 400}
	}
	var out OAuthTokenResponse
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var clientID, redirectURI, challenge, resource, scope, tokenName, tier string
		var scopesRaw, globalRaw []byte
		err := tx.QueryRow(ctx, `
			UPDATE mcp_oauth_auth_codes
			SET consumed_at = NOW()
			WHERE code_hash = $1 AND consumed_at IS NULL AND expires_at > NOW()
			RETURNING client_id, redirect_uri, code_challenge, resource, scope, token_name, space_scopes, global_capabilities, rate_limit_tier
		`, hashToken(code)).Scan(&clientID, &redirectURI, &challenge, &resource, &scope, &tokenName, &scopesRaw, &globalRaw, &tier)
		if errors.Is(err, pgx.ErrNoRows) {
			return &OAuthError{Code: "invalid_grant", Description: "invalid, expired, or already used authorization code", HTTPStatus: 400}
		}
		if err != nil {
			return err
		}
		if req.ClientID != "" && strings.TrimSpace(req.ClientID) != clientID {
			return &OAuthError{Code: "invalid_grant", Description: "client_id mismatch", HTTPStatus: 400}
		}
		if req.RedirectURI != "" && strings.TrimSpace(req.RedirectURI) != redirectURI {
			return &OAuthError{Code: "invalid_grant", Description: "redirect_uri mismatch", HTTPStatus: 400}
		}
		if resource != "" && req.Resource != "" && strings.TrimRight(req.Resource, "/") != strings.TrimRight(resource, "/") {
			return &OAuthError{Code: "invalid_target", Description: "resource mismatch", HTTPStatus: 400}
		}
		if !VerifyPKCES256(req.CodeVerifier, challenge) {
			return &OAuthError{Code: "invalid_grant", Description: "PKCE code_verifier verification failed", HTTPStatus: 400}
		}

		accessPlain, prefix, accessHash, err := generateBearerToken()
		if err != nil {
			return err
		}
		refreshPlain, err := generatePrefixedSecret(oauthRefreshPrefix, 40)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		accessExp := now.Add(oauthAccessTokenTTL)
		refreshExp := now.Add(oauthRefreshTokenTTL)
		tokenID := id.NewULID()
		refreshID := id.NewULID()

		if _, err := tx.Exec(ctx, `
			INSERT INTO mcp_tokens (
				id, name, token_prefix, token_hash, space_scopes, global_capabilities,
				rate_limit_tier, expires_at, auth_source, oauth_client_id
			)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'oauth',$9)
		`, tokenID, tokenName, prefix, accessHash, scopesRaw, globalRaw, tier, accessExp, clientID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO mcp_oauth_refresh_tokens (id, token_id, client_id, refresh_hash, expires_at)
			VALUES ($1,$2,$3,$4,$5)
		`, refreshID, tokenID, clientID, hashToken(refreshPlain), refreshExp); err != nil {
			return err
		}
		out = OAuthTokenResponse{
			AccessToken:  accessPlain,
			TokenType:    "Bearer",
			ExpiresIn:    oauthAccessExpiresSecs,
			RefreshToken: refreshPlain,
			Scope:        scope,
		}
		return nil
	})
	return out, err
}

// RefreshOAuthToken rotates both access_token and refresh_token, revoking the family on refresh replay.
func (s *Service) RefreshOAuthToken(ctx context.Context, req OAuthRefreshRequest) (OAuthTokenResponse, error) {
	rt := strings.TrimSpace(req.RefreshToken)
	if rt == "" {
		return OAuthTokenResponse{}, &OAuthError{Code: "invalid_grant", Description: "missing refresh_token", HTTPStatus: 400}
	}
	var out OAuthTokenResponse
	var revokedTokenID string
	var replayDetected bool

	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var rtID, tokenID, clientID string
		var expiresAt time.Time
		var rotatedAt, revokedAt *time.Time
		var parentRevokedAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT r.id, r.token_id, r.client_id, r.expires_at, r.rotated_at, r.revoked_at, t.revoked_at
			FROM mcp_oauth_refresh_tokens r
			JOIN mcp_tokens t ON t.id = r.token_id
			WHERE r.refresh_hash = $1
			FOR UPDATE OF r, t
		`, hashToken(rt)).Scan(&rtID, &tokenID, &clientID, &expiresAt, &rotatedAt, &revokedAt, &parentRevokedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return &OAuthError{Code: "invalid_grant", Description: "invalid refresh_token", HTTPStatus: 400}
		}
		if err != nil {
			return err
		}
		if req.ClientID != "" && strings.TrimSpace(req.ClientID) != clientID {
			return &OAuthError{Code: "invalid_grant", Description: "client_id mismatch", HTTPStatus: 400}
		}
		if rotatedAt != nil {
			// Refresh token replay: revoke parent token and entire refresh family.
			_, _ = tx.Exec(ctx, `UPDATE mcp_tokens SET revoked_at = NOW() WHERE id = $1 AND revoked_at IS NULL`, tokenID)
			_, _ = tx.Exec(ctx, `UPDATE mcp_oauth_refresh_tokens SET revoked_at = NOW() WHERE token_id = $1 AND revoked_at IS NULL`, tokenID)
			_, _ = tx.Exec(ctx, `DELETE FROM mcp_sessions WHERE token_id = $1`, tokenID)
			revokedTokenID = tokenID
			replayDetected = true
			return nil
		}
		if revokedAt != nil || parentRevokedAt != nil || time.Now().UTC().After(expiresAt) {
			return &OAuthError{Code: "invalid_grant", Description: "refresh_token expired or revoked", HTTPStatus: 400}
		}

		newAccess, newPrefix, newHash, err := generateBearerToken()
		if err != nil {
			return err
		}
		newRefresh, err := generatePrefixedSecret(oauthRefreshPrefix, 40)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		accessExp := now.Add(oauthAccessTokenTTL)
		refreshExp := now.Add(oauthRefreshTokenTTL)
		newRTID := id.NewULID()

		if _, err := tx.Exec(ctx, `
			UPDATE mcp_tokens SET token_prefix = $2, token_hash = $3, expires_at = $4 WHERE id = $1
		`, tokenID, newPrefix, newHash, accessExp); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE mcp_oauth_refresh_tokens SET rotated_at = NOW() WHERE id = $1
		`, rtID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO mcp_oauth_refresh_tokens (id, token_id, client_id, refresh_hash, expires_at)
			VALUES ($1,$2,$3,$4,$5)
		`, newRTID, tokenID, clientID, hashToken(newRefresh), refreshExp); err != nil {
			return err
		}
		revokedTokenID = tokenID
		out = OAuthTokenResponse{
			AccessToken:  newAccess,
			TokenType:    "Bearer",
			ExpiresIn:    oauthAccessExpiresSecs,
			RefreshToken: newRefresh,
		}
		return nil
	})
	if err != nil {
		return OAuthTokenResponse{}, err
	}
	if revokedTokenID != "" {
		s.evictTokenCacheByID(revokedTokenID)
	}
	if replayDetected {
		s.notifyRevoked(revokedTokenID)
		return OAuthTokenResponse{}, &OAuthError{Code: "invalid_grant", Description: "refresh_token replay detected; token family revoked", HTTPStatus: 400}
	}
	return out, nil
}
