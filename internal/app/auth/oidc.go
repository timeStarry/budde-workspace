package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

const (
	defaultOIDCHTTPTimeout     = 10 * time.Second
	defaultOIDCDiscoveryTTL    = 1 * time.Hour
	defaultOIDCJWKSTTL         = 15 * time.Minute
	defaultJWKSRefreshCooldown = 10 * time.Second
	defaultOIDCClockSkewSec    = int64(30)
	maxOIDCResponseBytes       = 1 << 20 // 1 MiB cap for discovery, JWKS, and token responses
)

// OIDCErrorKind classifies Relying Party failures into safe, secret-free error codes.
type OIDCErrorKind string

const (
	OIDCErrProviderUnavailable OIDCErrorKind = "provider_unavailable"
	OIDCErrTokenExchange       OIDCErrorKind = "token_exchange_failed"
	OIDCErrInvalidIDToken      OIDCErrorKind = "invalid_id_token"
	OIDCErrIdentityNotAllowed  OIDCErrorKind = "identity_not_allowed"
)

// OIDCError wraps an OIDC Relying Party failure without exposing client secrets or raw token payloads.
type OIDCError struct {
	Kind   OIDCErrorKind
	Reason string
}

func (e *OIDCError) Error() string {
	return fmt.Sprintf("oidc %s: %s", e.Kind, e.Reason)
}

func newOIDCErr(kind OIDCErrorKind, reason string) error {
	return &OIDCError{Kind: kind, Reason: reason}
}

// OIDCConfig configures the pure-Go OIDC 1.0 Relying Party.
type OIDCConfig struct {
	IssuerURL           string
	ClientID            string
	ClientSecret        string
	RedirectURL         string
	AllowedSub          string
	AllowedEmail        string
	HTTPClient          *http.Client
	Now                 func() time.Time
	DiscoveryTTL        time.Duration
	JWKSTTL             time.Duration
	JWKSRefreshCooldown time.Duration
}

// OIDCVerifiedIdentity holds verified subject and email claims extracted from an ID token.
type OIDCVerifiedIdentity struct {
	Sub           string
	Email         string
	EmailVerified bool
	Name          string
}

type oidcDiscoveryDoc struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
	UserInfoEndpoint      string `json:"userinfo_endpoint"`
}

type oidcJWKSDoc struct {
	Keys []oidcJWK `json:"keys"`
}

type oidcJWK struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// OIDCRelyingParty implements OIDC 1.0 Discovery, RS256 JWKS caching, PKCE S256 authorization code flow,
// and ID token verification using only the Go standard library (CGO_ENABLED=0).
type OIDCRelyingParty struct {
	cfg             OIDCConfig
	client          *http.Client
	now             func() time.Time
	discoveryTTL    time.Duration
	jwksTTL         time.Duration
	refreshCooldown time.Duration

	mu              sync.Mutex
	discovery       *oidcDiscoveryDoc
	discoveryExp    time.Time
	jwksKeys        map[string]*rsa.PublicKey
	unnamedRSAKey   *rsa.PublicKey // populated only when JWKS contains exactly one RSA key without kid
	jwksExp         time.Time
	lastJWKSRefresh time.Time
}

// NewOIDCRelyingParty constructs an OIDC 1.0 Relying Party from validated configuration.
func NewOIDCRelyingParty(cfg OIDCConfig) *OIDCRelyingParty {
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultOIDCHTTPTimeout}
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	discTTL := cfg.DiscoveryTTL
	if discTTL <= 0 {
		discTTL = defaultOIDCDiscoveryTTL
	}
	jwksTTL := cfg.JWKSTTL
	if jwksTTL <= 0 {
		jwksTTL = defaultOIDCJWKSTTL
	}
	cooldown := cfg.JWKSRefreshCooldown
	if cooldown <= 0 {
		cooldown = defaultJWKSRefreshCooldown
	}
	cfg.IssuerURL = strings.TrimSpace(cfg.IssuerURL)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.ClientSecret = strings.TrimSpace(cfg.ClientSecret)
	cfg.RedirectURL = strings.TrimSpace(cfg.RedirectURL)
	cfg.AllowedSub = strings.TrimSpace(cfg.AllowedSub)
	cfg.AllowedEmail = strings.TrimSpace(cfg.AllowedEmail)

	return &OIDCRelyingParty{
		cfg:             cfg,
		client:          hc,
		now:             nowFn,
		discoveryTTL:    discTTL,
		jwksTTL:         jwksTTL,
		refreshCooldown: cooldown,
	}
}

// GenerateOIDCFlowParams generates a 24-byte random state, 24-byte random nonce,
// 32-byte random PKCE verifier, and its S256 code_challenge.
func GenerateOIDCFlowParams(returnTo string, now time.Time) (security.OIDCStateClaims, string, error) {
	var stateRaw [24]byte
	if _, err := rand.Read(stateRaw[:]); err != nil {
		return security.OIDCStateClaims{}, "", err
	}
	var nonceRaw [24]byte
	if _, err := rand.Read(nonceRaw[:]); err != nil {
		return security.OIDCStateClaims{}, "", err
	}
	var verifierRaw [32]byte
	if _, err := rand.Read(verifierRaw[:]); err != nil {
		return security.OIDCStateClaims{}, "", err
	}

	state := base64.RawURLEncoding.EncodeToString(stateRaw[:])
	nonce := base64.RawURLEncoding.EncodeToString(nonceRaw[:])
	verifier := base64.RawURLEncoding.EncodeToString(verifierRaw[:])
	challenge := PKCEChallengeS256(verifier)

	return security.OIDCStateClaims{
		State:    state,
		Nonce:    nonce,
		Verifier: verifier,
		ReturnTo: returnTo,
		Exp:      now.UTC().Add(security.MaxOIDCStateTTL).Unix(),
	}, challenge, nil
}

// PKCEChallengeS256 computes BASE64URL(SHA256(verifier)) per RFC 7636.
func PKCEChallengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// AuthorizationURL resolves OIDC Discovery and constructs the 302 redirect URL for the authorization endpoint.
func (rp *OIDCRelyingParty) AuthorizationURL(ctx context.Context, state, nonce, codeChallenge string) (string, error) {
	doc, err := rp.getDiscovery(ctx)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(doc.AuthorizationEndpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", newOIDCErr(OIDCErrProviderUnavailable, "invalid authorization_endpoint in discovery document")
	}
	q := u.Query()
	q.Set("client_id", rp.cfg.ClientID)
	q.Set("redirect_uri", rp.cfg.RedirectURL)
	q.Set("response_type", "code")
	q.Set("scope", "openid profile email")
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", codeChallenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ExchangeAndVerify exchanges an authorization code + PKCE verifier at the token endpoint
// and verifies the returned RS256 ID token against JWKS and configured identity constraints.
func (rp *OIDCRelyingParty) ExchangeAndVerify(ctx context.Context, code, codeVerifier, expectedNonce string) (OIDCVerifiedIdentity, error) {
	if strings.TrimSpace(code) == "" || strings.TrimSpace(codeVerifier) == "" || strings.TrimSpace(expectedNonce) == "" {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrTokenExchange, "missing code, verifier, or nonce")
	}
	doc, err := rp.getDiscovery(ctx)
	if err != nil {
		return OIDCVerifiedIdentity{}, err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", rp.cfg.RedirectURL)
	form.Set("code_verifier", codeVerifier)
	form.Set("client_id", rp.cfg.ClientID)
	form.Set("client_secret", rp.cfg.ClientSecret)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrProviderUnavailable, "failed to construct token request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := rp.client.Do(req)
	if err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrProviderUnavailable, "token endpoint unreachable")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOIDCResponseBytes))
	if err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrTokenExchange, "failed to read token response")
	}
	if resp.StatusCode != http.StatusOK {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrTokenExchange, fmt.Sprintf("token endpoint returned HTTP %d", resp.StatusCode))
	}

	var tokResp struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &tokResp); err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrTokenExchange, "malformed token endpoint JSON")
	}
	if strings.TrimSpace(tokResp.IDToken) == "" {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrTokenExchange, "token response missing id_token")
	}

	return rp.verifyIDToken(ctx, doc, tokResp.IDToken, tokResp.AccessToken, expectedNonce)
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

type jwtAudience []string

func (a *jwtAudience) UnmarshalJSON(b []byte) error {
	var single string
	if err := json.Unmarshal(b, &single); err == nil {
		*a = jwtAudience{single}
		return nil
	}
	var list []string
	if err := json.Unmarshal(b, &list); err == nil {
		*a = jwtAudience(list)
		return nil
	}
	return errors.New("aud must be string or array of strings")
}

type flexBool bool

func (fb *flexBool) UnmarshalJSON(b []byte) error {
	var v bool
	if err := json.Unmarshal(b, &v); err == nil {
		*fb = flexBool(v)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true":
			*fb = true
			return nil
		case "false":
			*fb = false
			return nil
		}
	}
	return errors.New("boolean claim must be true or false")
}

type idTokenClaims struct {
	Iss           string      `json:"iss"`
	Sub           string      `json:"sub"`
	Aud           jwtAudience `json:"aud"`
	Azp           string      `json:"azp"`
	Exp           int64       `json:"exp"`
	Nbf           int64       `json:"nbf"`
	Nonce         string      `json:"nonce"`
	Email         string      `json:"email"`
	EmailVerified *flexBool   `json:"email_verified"`
	Name          string      `json:"name"`
}

func (rp *OIDCRelyingParty) verifyIDToken(ctx context.Context, doc oidcDiscoveryDoc, rawJWT, accessToken, expectedNonce string) (OIDCVerifiedIdentity, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "malformed JWT structure")
	}
	headerB64, payloadB64, sigB64 := parts[0], parts[1], parts[2]

	headerBytes, err := decodeBase64URL(headerB64)
	if err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "invalid JWT header encoding")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "invalid JWT header JSON")
	}
	if hdr.Alg != "RS256" {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "unsupported JWT alg; RS256 is required")
	}

	pubKey, err := rp.resolveSigningKey(ctx, doc.JWKSURI, hdr.Kid)
	if err != nil {
		return OIDCVerifiedIdentity{}, err
	}

	sigBytes, err := decodeBase64URL(sigB64)
	if err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "invalid JWT signature encoding")
	}
	signingInput := headerB64 + "." + payloadB64
	digest := sha256.Sum256([]byte(signingInput))
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, digest[:], sigBytes); err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "JWT RSA signature verification failed")
	}

	payloadBytes, err := decodeBase64URL(payloadB64)
	if err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "invalid JWT payload encoding")
	}
	var claims idTokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "invalid JWT claims JSON")
	}

	// Exact issuer match against discovered authoritative issuer.
	if claims.Iss != doc.Issuer {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "ID token iss does not match discovery issuer")
	}
	if !slices.Contains([]string(claims.Aud), rp.cfg.ClientID) {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "ID token aud does not contain client_id")
	}
	if claims.Azp != "" && claims.Azp != rp.cfg.ClientID {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "ID token azp does not match client_id")
	}

	nowUnix := rp.now().UTC().Unix()
	if claims.Exp <= 0 || nowUnix > claims.Exp+defaultOIDCClockSkewSec {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "ID token is expired")
	}
	if claims.Nbf > 0 && nowUnix+defaultOIDCClockSkewSec < claims.Nbf {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "ID token is not yet valid")
	}

	if claims.Nonce == "" || subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(expectedNonce)) != 1 {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "ID token nonce mismatch")
	}
	if strings.TrimSpace(claims.Sub) == "" {
		return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrInvalidIDToken, "ID token sub claim is empty")
	}

	email := strings.TrimSpace(claims.Email)
	emailVerified := claims.EmailVerified == nil || bool(*claims.EmailVerified)

	// Optional fallback to userinfo_endpoint when AllowedEmail is configured and the OP omitted email from id_token.
	if rp.cfg.AllowedEmail != "" && email == "" && strings.TrimSpace(accessToken) != "" && strings.TrimSpace(doc.UserInfoEndpoint) != "" {
		uiEmail, uiVerified, uiErr := rp.fetchUserInfoEmail(ctx, doc.UserInfoEndpoint, accessToken, claims.Sub)
		if uiErr == nil && uiEmail != "" {
			email = uiEmail
			emailVerified = uiVerified
		}
	}

	if rp.cfg.AllowedSub != "" {
		if subtle.ConstantTimeCompare([]byte(claims.Sub), []byte(rp.cfg.AllowedSub)) != 1 {
			return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrIdentityNotAllowed, "ID token sub does not match BUDDE_OIDC_ALLOWED_SUB")
		}
	}
	if rp.cfg.AllowedEmail != "" {
		if email == "" || !emailVerified {
			return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrIdentityNotAllowed, "verified email claim is required by BUDDE_OIDC_ALLOWED_EMAIL")
		}
		if !strings.EqualFold(email, rp.cfg.AllowedEmail) {
			return OIDCVerifiedIdentity{}, newOIDCErr(OIDCErrIdentityNotAllowed, "ID token email does not match BUDDE_OIDC_ALLOWED_EMAIL")
		}
	}

	return OIDCVerifiedIdentity{
		Sub:           claims.Sub,
		Email:         email,
		EmailVerified: emailVerified,
		Name:          strings.TrimSpace(claims.Name),
	}, nil
}

func (rp *OIDCRelyingParty) fetchUserInfoEmail(ctx context.Context, endpoint, accessToken, expectedSub string) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := rp.client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false, errors.New("userinfo non-200")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOIDCResponseBytes))
	if err != nil {
		return "", false, err
	}
	var ui struct {
		Sub           string    `json:"sub"`
		Email         string    `json:"email"`
		EmailVerified *flexBool `json:"email_verified"`
	}
	if err := json.Unmarshal(body, &ui); err != nil {
		return "", false, err
	}
	if subtle.ConstantTimeCompare([]byte(ui.Sub), []byte(expectedSub)) != 1 {
		return "", false, errors.New("userinfo sub mismatch")
	}
	verified := ui.EmailVerified == nil || bool(*ui.EmailVerified)
	return strings.TrimSpace(ui.Email), verified, nil
}

func (rp *OIDCRelyingParty) getDiscovery(ctx context.Context) (oidcDiscoveryDoc, error) {
	now := rp.now().UTC()
	rp.mu.Lock()
	if rp.discovery != nil && now.Before(rp.discoveryExp) {
		doc := *rp.discovery
		rp.mu.Unlock()
		return doc, nil
	}
	rp.mu.Unlock()

	discURL := normalizeIssuer(rp.cfg.IssuerURL) + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discURL, nil)
	if err != nil {
		return oidcDiscoveryDoc{}, newOIDCErr(OIDCErrProviderUnavailable, "invalid OIDC discovery URL")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := rp.client.Do(req)
	if err != nil {
		return oidcDiscoveryDoc{}, newOIDCErr(OIDCErrProviderUnavailable, "OIDC discovery endpoint unreachable")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOIDCResponseBytes))
	if err != nil || resp.StatusCode != http.StatusOK {
		return oidcDiscoveryDoc{}, newOIDCErr(OIDCErrProviderUnavailable, fmt.Sprintf("OIDC discovery returned HTTP %d", resp.StatusCode))
	}

	var doc oidcDiscoveryDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return oidcDiscoveryDoc{}, newOIDCErr(OIDCErrProviderUnavailable, "malformed OIDC discovery JSON")
	}
	if normalizeIssuer(doc.Issuer) == "" || normalizeIssuer(doc.Issuer) != normalizeIssuer(rp.cfg.IssuerURL) {
		return oidcDiscoveryDoc{}, newOIDCErr(OIDCErrProviderUnavailable, "discovery issuer does not match BUDDE_OIDC_ISSUER_URL")
	}
	if strings.TrimSpace(doc.AuthorizationEndpoint) == "" || strings.TrimSpace(doc.TokenEndpoint) == "" || strings.TrimSpace(doc.JWKSURI) == "" {
		return oidcDiscoveryDoc{}, newOIDCErr(OIDCErrProviderUnavailable, "discovery document missing required endpoints")
	}

	rp.mu.Lock()
	rp.discovery = &doc
	rp.discoveryExp = now.Add(rp.discoveryTTL)
	rp.mu.Unlock()
	return doc, nil
}

func (rp *OIDCRelyingParty) resolveSigningKey(ctx context.Context, jwksURI, kid string) (*rsa.PublicKey, error) {
	now := rp.now().UTC()

	rp.mu.Lock()
	cacheValid := rp.jwksKeys != nil && now.Before(rp.jwksExp)
	if cacheValid {
		if key := lookupRSAKey(rp.jwksKeys, rp.unnamedRSAKey, kid); key != nil {
			rp.mu.Unlock()
			return key, nil
		}
		// Unknown kid while cache is still fresh: enforce short refresh cooldown.
		if !rp.lastJWKSRefresh.IsZero() && now.Sub(rp.lastJWKSRefresh) < rp.refreshCooldown {
			rp.mu.Unlock()
			return nil, newOIDCErr(OIDCErrInvalidIDToken, "unknown JWKS kid (refresh cooldown active)")
		}
	}
	rp.mu.Unlock()

	keys, unnamed, err := rp.fetchJWKS(ctx, jwksURI)
	if err != nil {
		return nil, err
	}

	rp.mu.Lock()
	rp.jwksKeys = keys
	rp.unnamedRSAKey = unnamed
	rp.jwksExp = now.Add(rp.jwksTTL)
	rp.lastJWKSRefresh = now
	key := lookupRSAKey(rp.jwksKeys, rp.unnamedRSAKey, kid)
	rp.mu.Unlock()

	if key == nil {
		return nil, newOIDCErr(OIDCErrInvalidIDToken, "JWT kid not found in JWKS")
	}
	return key, nil
}

func lookupRSAKey(keys map[string]*rsa.PublicKey, unnamed *rsa.PublicKey, kid string) *rsa.PublicKey {
	if kid != "" {
		return keys[kid]
	}
	return unnamed
}

func (rp *OIDCRelyingParty) fetchJWKS(ctx context.Context, jwksURI string) (map[string]*rsa.PublicKey, *rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return nil, nil, newOIDCErr(OIDCErrProviderUnavailable, "invalid jwks_uri")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := rp.client.Do(req)
	if err != nil {
		return nil, nil, newOIDCErr(OIDCErrProviderUnavailable, "JWKS endpoint unreachable")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxOIDCResponseBytes))
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil, nil, newOIDCErr(OIDCErrProviderUnavailable, fmt.Sprintf("JWKS endpoint returned HTTP %d", resp.StatusCode))
	}

	var doc oidcJWKSDoc
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, nil, newOIDCErr(OIDCErrProviderUnavailable, "malformed JWKS JSON")
	}

	byKid := make(map[string]*rsa.PublicKey)
	var unnamedKeys []*rsa.PublicKey
	for _, k := range doc.Keys {
		if k.Kty != "RSA" {
			continue
		}
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		if k.Alg != "" && k.Alg != "RS256" {
			continue
		}
		pub, parseErr := parseRSAPublicJWK(k.N, k.E)
		if parseErr != nil {
			continue
		}
		if k.Kid != "" {
			byKid[k.Kid] = pub
		} else {
			unnamedKeys = append(unnamedKeys, pub)
		}
	}
	var singleUnnamed *rsa.PublicKey
	if len(unnamedKeys) == 1 && len(byKid) == 0 {
		singleUnnamed = unnamedKeys[0]
	}
	return byKid, singleUnnamed, nil
}

func parseRSAPublicJWK(nB64, eB64 string) (*rsa.PublicKey, error) {
	nBytes, err := decodeBase64URL(nB64)
	if err != nil || len(nBytes) == 0 {
		return nil, errors.New("invalid RSA modulus")
	}
	eBytes, err := decodeBase64URL(eB64)
	if err != nil || len(eBytes) == 0 || len(eBytes) > 8 {
		return nil, errors.New("invalid RSA exponent")
	}
	n := new(big.Int).SetBytes(nBytes)
	if n.Sign() <= 0 || n.BitLen() < 2048 {
		return nil, errors.New("RSA key modulus shorter than 2048 bits")
	}
	var eUint uint64
	for _, b := range eBytes {
		eUint = (eUint << 8) | uint64(b)
	}
	if eUint < 3 || eUint%2 == 0 || eUint > 1<<31-1 {
		return nil, errors.New("invalid RSA public exponent value")
	}
	return &rsa.PublicKey{
		N: n,
		E: int(eUint),
	}, nil
}

func normalizeIssuer(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func decodeBase64URL(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
