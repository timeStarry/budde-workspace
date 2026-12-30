package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type mockOIDCProvider struct {
	t               *testing.T
	srv             *httptest.Server
	mu              sync.Mutex
	discoveryIssuer string
	activeKey       *rsa.PrivateKey
	activeKid       string
	jwksHits        atomic.Int32
	tokenStatus     int
	idTokenFactory  func(issuer string) string
}

func newMockOIDCProvider(t *testing.T) *mockOIDCProvider {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}
	m := &mockOIDCProvider{
		t:           t,
		activeKey:   priv,
		activeKid:   "key-1",
		tokenStatus: http.StatusOK,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		m.mu.Lock()
		iss := m.discoveryIssuer
		m.mu.Unlock()
		if iss == "" {
			iss = m.srv.URL
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 iss,
			"authorization_endpoint": m.srv.URL + "/authorize",
			"token_endpoint":         m.srv.URL + "/token",
			"jwks_uri":               m.srv.URL + "/jwks.json",
		})
	})
	mux.HandleFunc("GET /jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		m.jwksHits.Add(1)
		m.mu.Lock()
		pub := &m.activeKey.PublicKey
		kid := m.activeKid
		m.mu.Unlock()
		eBytes := big.NewInt(int64(pub.E)).Bytes()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{
					"kty": "RSA",
					"use": "sig",
					"alg": "RS256",
					"kid": kid,
					"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
					"e":   base64.RawURLEncoding.EncodeToString(eBytes),
				},
			},
		})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		m.mu.Lock()
		status := m.tokenStatus
		factory := m.idTokenFactory
		iss := m.discoveryIssuer
		m.mu.Unlock()
		if iss == "" {
			iss = m.srv.URL
		}
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		rawJWT := ""
		if factory != nil {
			rawJWT = factory(iss)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "opaque-access-token",
			"token_type":   "Bearer",
			"id_token":     rawJWT,
		})
	})
	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)
	return m
}

func signTestRS256JWT(t *testing.T, priv *rsa.PrivateKey, kid, alg string, claims map[string]any) string {
	t.Helper()
	hdrBytes, err := json.Marshal(map[string]string{
		"alg": alg,
		"kid": kid,
		"typ": "JWT",
	})
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}
	hEnc := base64.RawURLEncoding.EncodeToString(hdrBytes)
	pEnc := base64.RawURLEncoding.EncodeToString(payloadBytes)
	input := hEnc + "." + pEnc
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestOIDCRelyingParty_DiscoveryAuthorizationAndTokenVerification(t *testing.T) {
	idp := newMockOIDCProvider(t)
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	// Configure with trailing slash while discovery returns without trailing slash -> normalized match.
	rp := NewOIDCRelyingParty(OIDCConfig{
		IssuerURL:           idp.srv.URL + "/",
		ClientID:            "budde-client",
		ClientSecret:        "super-secret-do-not-leak",
		RedirectURL:         "http://127.0.0.1:8080/api/v1/auth/oidc/callback",
		AllowedSub:          "owner-sub-01",
		AllowedEmail:        "Owner@Example.com",
		Now:                 func() time.Time { return now },
		JWKSRefreshCooldown: 10 * time.Second,
	})

	flow, challenge, err := GenerateOIDCFlowParams("/oauth/authorize?client_id=mcp1", now)
	if err != nil {
		t.Fatalf("GenerateOIDCFlowParams: %v", err)
	}
	if len(flow.State) != 32 || len(flow.Nonce) != 32 || len(flow.Verifier) != 43 {
		t.Fatalf("unexpected encoded entropy lengths: state=%d nonce=%d verifier=%d", len(flow.State), len(flow.Nonce), len(flow.Verifier))
	}

	authURL, err := rp.AuthorizationURL(context.Background(), flow.State, flow.Nonce, challenge)
	if err != nil {
		t.Fatalf("AuthorizationURL: %v", err)
	}
	parsedAuth, err := url.Parse(authURL)
	if err != nil {
		t.Fatalf("parse authURL: %v", err)
	}
	q := parsedAuth.Query()
	if q.Get("client_id") != "budde-client" ||
		q.Get("response_type") != "code" ||
		q.Get("scope") != "openid profile email" ||
		q.Get("state") != flow.State ||
		q.Get("nonce") != flow.Nonce ||
		q.Get("code_challenge") != challenge ||
		q.Get("code_challenge_method") != "S256" {
		t.Fatalf("unexpected authorization query parameters: %v", q)
	}

	// 1. Valid callback with array aud and case-different email + 25s clock skew tolerance.
	idp.idTokenFactory = func(iss string) string {
		return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
			"iss":            iss,
			"sub":            "owner-sub-01",
			"aud":            []string{"other-aud", "budde-client"},
			"azp":            "budde-client",
			"exp":            now.Unix() - 25, // within 30s skew tolerance
			"nonce":          flow.Nonce,
			"email":          "owner@example.com",
			"email_verified": true,
			"name":           "Workspace Owner",
		})
	}

	ident, err := rp.ExchangeAndVerify(context.Background(), "code-123", flow.Verifier, flow.Nonce)
	if err != nil {
		t.Fatalf("expected valid ExchangeAndVerify, got: %v", err)
	}
	if ident.Sub != "owner-sub-01" || ident.Email != "owner@example.com" || !ident.EmailVerified {
		t.Fatalf("unexpected verified identity: %+v", ident)
	}
}

func TestOIDCRelyingParty_ClaimAndSignatureRejections(t *testing.T) {
	idp := newMockOIDCProvider(t)
	baseNow := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	otherPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate second RSA key: %v", err)
	}

	newRP := func(allowedSub, allowedEmail string) *OIDCRelyingParty {
		return NewOIDCRelyingParty(OIDCConfig{
			IssuerURL:    idp.srv.URL,
			ClientID:     "budde-client",
			ClientSecret: "secret-never-logged-998877",
			RedirectURL:  "http://127.0.0.1:8080/api/v1/auth/oidc/callback",
			AllowedSub:   allowedSub,
			AllowedEmail: allowedEmail,
			Now:          func() time.Time { return baseNow },
		})
	}

	cases := []struct {
		name         string
		allowedSub   string
		allowedEmail string
		buildToken   func(iss string) string
		wantKind     OIDCErrorKind
	}{
		{
			name: "wrong nonce rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":   iss,
					"sub":   "sub-1",
					"aud":   "budde-client",
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "wrong-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
		{
			name: "wrong string aud rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":   iss,
					"sub":   "sub-1",
					"aud":   "wrong-client",
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
		{
			name: "wrong array aud rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":   iss,
					"sub":   "sub-1",
					"aud":   []string{"other-a", "other-b"},
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
		{
			name: "empty sub rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":   iss,
					"sub":   "   ",
					"aud":   "budde-client",
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
		{
			name:       "mismatched AllowedSub rejected",
			allowedSub: "owner-sub",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":   iss,
					"sub":   "intruder-sub",
					"aud":   "budde-client",
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrIdentityNotAllowed,
		},
		{
			name:         "mismatched AllowedEmail rejected",
			allowedEmail: "owner@example.com",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":            iss,
					"sub":            "sub-1",
					"aud":            "budde-client",
					"exp":            baseNow.Add(5 * time.Minute).Unix(),
					"nonce":          "expected-nonce",
					"email":          "other@example.com",
					"email_verified": true,
				})
			},
			wantKind: OIDCErrIdentityNotAllowed,
		},
		{
			name:         "unverified email rejected when AllowedEmail set",
			allowedEmail: "owner@example.com",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":            iss,
					"sub":            "sub-1",
					"aud":            "budde-client",
					"exp":            baseNow.Add(5 * time.Minute).Unix(),
					"nonce":          "expected-nonce",
					"email":          "owner@example.com",
					"email_verified": false,
				})
			},
			wantKind: OIDCErrIdentityNotAllowed,
		},
		{
			name: "expired beyond 30s skew rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":   iss,
					"sub":   "sub-1",
					"aud":   "budde-client",
					"exp":   baseNow.Unix() - 31,
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
		{
			name: "non-RS256 alg rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "HS256", map[string]any{
					"iss":   iss,
					"sub":   "sub-1",
					"aud":   "budde-client",
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
		{
			name: "invalid RSA signature rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, otherPriv, idp.activeKid, "RS256", map[string]any{
					"iss":   iss,
					"sub":   "sub-1",
					"aud":   "budde-client",
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
		{
			name: "exact iss mismatch rejected",
			buildToken: func(iss string) string {
				return signTestRS256JWT(t, idp.activeKey, idp.activeKid, "RS256", map[string]any{
					"iss":   iss + "/",
					"sub":   "sub-1",
					"aud":   "budde-client",
					"exp":   baseNow.Add(5 * time.Minute).Unix(),
					"nonce": "expected-nonce",
				})
			},
			wantKind: OIDCErrInvalidIDToken,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idp.mu.Lock()
			idp.idTokenFactory = tc.buildToken
			idp.mu.Unlock()

			rp := newRP(tc.allowedSub, tc.allowedEmail)
			_, err := rp.ExchangeAndVerify(context.Background(), "code-1", "verifier-1", "expected-nonce")
			if err == nil {
				t.Fatalf("expected failure for %s", tc.name)
			}
			var oe *OIDCError
			if !errors.As(err, &oe) || oe.Kind != tc.wantKind {
				t.Fatalf("expected OIDCError(%s), got %v", tc.wantKind, err)
			}
			if strings.Contains(err.Error(), "secret-never-logged-998877") {
				t.Fatalf("client secret leaked in error string: %v", err)
			}
		})
	}
}

func TestOIDCRelyingParty_JWKSRotationCooldownAndDiscoveryIssuerCheck(t *testing.T) {
	idp := newMockOIDCProvider(t)
	curNow := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	rp := NewOIDCRelyingParty(OIDCConfig{
		IssuerURL:           idp.srv.URL,
		ClientID:            "budde-client",
		ClientSecret:        "top-secret",
		RedirectURL:         "http://127.0.0.1:8080/api/v1/auth/oidc/callback",
		Now:                 func() time.Time { return curNow },
		JWKSRefreshCooldown: 10 * time.Second,
	})

	// Initial verification populates JWKS cache (jwksHits = 1).
	idp.idTokenFactory = func(iss string) string {
		return signTestRS256JWT(t, idp.activeKey, "key-1", "RS256", map[string]any{
			"iss":   iss,
			"sub":   "sub-1",
			"aud":   "budde-client",
			"exp":   curNow.Add(10 * time.Minute).Unix(),
			"nonce": "n1",
		})
	}
	if _, err := rp.ExchangeAndVerify(context.Background(), "c1", "v1", "n1"); err != nil {
		t.Fatalf("initial verify: %v", err)
	}
	if got := idp.jwksHits.Load(); got != 1 {
		t.Fatalf("expected 1 JWKS fetch, got %d", got)
	}

	// Unknown kid within 10s cooldown must NOT re-fetch JWKS.
	curNow = curNow.Add(3 * time.Second)
	rotatedKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rotated RSA key: %v", err)
	}
	idp.mu.Lock()
	idp.activeKey = rotatedKey
	idp.activeKid = "key-2"
	idp.idTokenFactory = func(iss string) string {
		return signTestRS256JWT(t, rotatedKey, "key-2", "RS256", map[string]any{
			"iss":   iss,
			"sub":   "sub-1",
			"aud":   "budde-client",
			"exp":   curNow.Add(10 * time.Minute).Unix(),
			"nonce": "n2",
		})
	}
	idp.mu.Unlock()

	if _, err := rp.ExchangeAndVerify(context.Background(), "c2", "v2", "n2"); err == nil {
		t.Fatal("expected unknown kid during cooldown to fail without hitting JWKS")
	}
	if got := idp.jwksHits.Load(); got != 1 {
		t.Fatalf("expected cooldown to block JWKS fetch (hits=%d)", got)
	}

	// Advance past 10s cooldown -> unknown kid triggers JWKS refresh and succeeds.
	curNow = curNow.Add(11 * time.Second)
	if _, err := rp.ExchangeAndVerify(context.Background(), "c3", "v3", "n2"); err != nil {
		t.Fatalf("expected rotated key verification after cooldown, got %v", err)
	}
	if got := idp.jwksHits.Load(); got != 2 {
		t.Fatalf("expected 2 JWKS fetches after cooldown refresh, got %d", got)
	}

	// Discovery issuer mismatch rejected.
	idp.mu.Lock()
	idp.discoveryIssuer = "https://wrong-issuer.example.net"
	idp.mu.Unlock()
	badRP := NewOIDCRelyingParty(OIDCConfig{
		IssuerURL:    idp.srv.URL,
		ClientID:     "budde-client",
		ClientSecret: "top-secret",
		RedirectURL:  "http://127.0.0.1:8080/api/v1/auth/oidc/callback",
	})
	if _, err := badRP.AuthorizationURL(context.Background(), "st", "nc", "ch"); err == nil {
		t.Fatal("expected mismatched discovery issuer to fail")
	}
}
