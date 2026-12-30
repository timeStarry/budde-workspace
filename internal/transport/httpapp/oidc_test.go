package httpapp

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

type fakeAuthService struct {
	mu          sync.Mutex
	keys        *security.KeyRing
	initialized bool
	owner       auth.UserSummary
	sessions    map[string]auth.SessionInfo
}

func newFakeAuthService(initialized bool) *fakeAuthService {
	kr := security.NewKeyRingFromBytes([]byte("unit-test-master-key-0123456789a"))
	f := &fakeAuthService{
		keys:        kr,
		initialized: initialized,
		sessions:    make(map[string]auth.SessionInfo),
	}
	if initialized {
		f.owner = auth.UserSummary{
			ID:          "01ARZ3NDEKTSV4RRFFQ69G5FAV",
			Email:       "owner@example.com",
			DisplayName: "Owner",
		}
	}
	return f
}

func (f *fakeAuthService) KeyRing() *security.KeyRing { return f.keys }

func (f *fakeAuthService) Status(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.initialized, nil
}

func (f *fakeAuthService) Setup(_ context.Context, req auth.SetupRequest, _, _ string) (auth.SessionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.initialized {
		return auth.SessionInfo{}, errs.New(errs.ErrPolicyVersionConflict, "owner account is already initialized")
	}
	f.initialized = true
	f.owner = auth.UserSummary{
		ID:          "01ARZ3NDEKTSV4RRFFQ69G5FAV",
		Email:       strings.ToLower(strings.TrimSpace(req.Email)),
		DisplayName: strings.TrimSpace(req.DisplayName),
	}
	return f.issueSessionLocked(), nil
}

func (f *fakeAuthService) Login(_ context.Context, req auth.LoginRequest, _, _ string) (auth.SessionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.initialized || !strings.EqualFold(strings.TrimSpace(req.Email), f.owner.Email) || req.Password != "ValidPassword123!" {
		return auth.SessionInfo{}, errs.New(errs.ErrUnauthorized, "invalid email or password")
	}
	return f.issueSessionLocked(), nil
}

func (f *fakeAuthService) LoginOwnerOIDC(_ context.Context, sub, _, _, _ string) (auth.SessionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.TrimSpace(sub) == "" {
		return auth.SessionInfo{}, errs.New(errs.ErrUnauthorized, "missing sub")
	}
	if !f.initialized {
		return auth.SessionInfo{}, errs.New(errs.ErrForbidden, "owner account is not initialized")
	}
	return f.issueSessionLocked(), nil
}

func (f *fakeAuthService) AuthenticateSession(_ context.Context, rawToken string) (auth.SessionInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sess, ok := f.sessions[rawToken]
	if !ok {
		return auth.SessionInfo{}, errs.New(errs.ErrUnauthorized, "invalid session")
	}
	return sess, nil
}

func (f *fakeAuthService) VerifyCSRF(sessionID, token string) bool {
	return f.keys.VerifyCSRFToken(sessionID, token)
}

func (f *fakeAuthService) Logout(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (f *fakeAuthService) GetActivityHeatmap(context.Context, int, int) (auth.ActivityHeatmapResponse, error) {
	return auth.ActivityHeatmapResponse{}, nil
}

func (f *fakeAuthService) issueSessionLocked() auth.SessionInfo {
	tok, _ := security.NewOpaqueToken()
	sid := "01SESSION00000000000000001"
	sess := auth.SessionInfo{
		SessionID: sid,
		RawToken:  tok,
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
		CSRFToken: f.keys.CSRFToken(sid),
		User:      f.owner,
	}
	f.sessions[tok] = sess
	return sess
}

func TestSanitizeOIDCReturnTo(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", "/"},
		{"/", "/"},
		{"/w/personal/n/01ARZ3NDEKTSV4RRFFQ69G5FAV?diff=3#sec", "/w/personal/n/01ARZ3NDEKTSV4RRFFQ69G5FAV?diff=3#sec"},
		{"/oauth/authorize?response_type=code&client_id=c1&code_challenge=xyz&code_challenge_method=S256", "/oauth/authorize?response_type=code&client_id=c1&code_challenge=xyz&code_challenge_method=S256"},
		{"/oauth/consent?client_id=c1", "/oauth/consent?client_id=c1"},
		{"https://evil.example/phish", "/"},
		{"//evil.example/phish", "/"},
		{"/\\evil.example", "/"},
		{"/w/space\\evil", "/"},
		{"/w/space\r\nSet-Cookie: bad=1", "/"},
		{"/api/v1/auth/oidc/start", "/"},
		{"/api/v1/auth/logout", "/"},
		{"/api/v1/auth/../auth/oidc/start", "/"},
	}
	for _, tc := range cases {
		if got := SanitizeOIDCReturnTo(tc.in); got != tc.want {
			t.Errorf("SanitizeOIDCReturnTo(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestAuthStatusAndDisablePasswordEnforcement(t *testing.T) {
	fakeAuth := newFakeAuthService(false)
	cfg := config.Config{
		Profile:             config.ProfileA,
		AppPublicOrigin:     "http://127.0.0.1:8080",
		OIDCIssuerURL:       "https://idp.example.com",
		OIDCClientID:        "budde-client",
		OIDCClientSecret:    "secret-xyz",
		OIDCDisplayName:     "Enterprise SSO",
		AuthDisablePassword: true,
	}
	handler := NewHandler(Dependencies{
		Config: cfg,
		Auth:   fakeAuth,
	})

	// 1. Status reports uninitialized, oidc_enabled=true, password_login_enabled=false.
	recStatus := httptest.NewRecorder()
	handler.ServeHTTP(recStatus, httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil))
	if recStatus.Code != http.StatusOK {
		t.Fatalf("status code: %d", recStatus.Code)
	}
	var st authStatusResponse
	if err := json.Unmarshal(recStatus.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	if st.Initialized || st.Authenticated || !st.OIDCEnabled || st.OIDCDisplayName != "Enterprise SSO" || st.PasswordLoginEnabled {
		t.Fatalf("unexpected auth status payload: %+v", st)
	}

	// 2. First-run POST /api/v1/auth/setup MUST still succeed when uninitialized even with AuthDisablePassword=true.
	setupReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"email":"owner@example.com","display_name":"Owner","password":"ValidPassword123!"}`))
	setupReq.Header.Set("Origin", "http://127.0.0.1:8080")
	setupReq.Header.Set("Content-Type", "application/json")
	recSetup := httptest.NewRecorder()
	handler.ServeHTTP(recSetup, setupReq)
	if recSetup.Code != http.StatusCreated {
		t.Fatalf("expected setup 201 when uninitialized, got %d: %s", recSetup.Code, recSetup.Body.String())
	}

	// 3. POST /api/v1/auth/login MUST be rejected with 403 ERR_FORBIDDEN when password_login_enabled=false.
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"owner@example.com","password":"ValidPassword123!"}`))
	loginReq.Header.Set("Origin", "http://127.0.0.1:8080")
	loginReq.Header.Set("Content-Type", "application/json")
	recLogin := httptest.NewRecorder()
	handler.ServeHTTP(recLogin, loginReq)
	if recLogin.Code != http.StatusForbidden || !strings.Contains(recLogin.Body.String(), "ERR_FORBIDDEN") {
		t.Fatalf("expected 403 ERR_FORBIDDEN for disabled password login, got %d: %s", recLogin.Code, recLogin.Body.String())
	}
}

func TestOIDCStartAndCallbackEndToEnd(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate RSA key: %v", err)
	}

	const clientSecret = "confidential-oidc-secret-value"
	var (
		capturedChallenge string
		capturedNonce     string
		idpSrv            *httptest.Server
	)

	idpMux := http.NewServeMux()
	idpMux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 idpSrv.URL,
			"authorization_endpoint": idpSrv.URL + "/authorize",
			"token_endpoint":         idpSrv.URL + "/token",
			"jwks_uri":               idpSrv.URL + "/jwks",
		})
	})
	idpMux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{{
				"kty": "RSA",
				"use": "sig",
				"alg": "RS256",
				"kid": "k1",
				"n":   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
				"e":   base64.RawURLEncoding.EncodeToString(eBytes),
			}},
		})
	})
	idpMux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		if r.FormValue("client_id") != "budde-rp" || r.FormValue("client_secret") != clientSecret {
			http.Error(w, "unauthorized_client", http.StatusUnauthorized)
			return
		}
		if r.FormValue("code") != "valid-auth-code" {
			http.Error(w, "invalid_grant", http.StatusBadRequest)
			return
		}
		if auth.PKCEChallengeS256(r.FormValue("code_verifier")) != capturedChallenge {
			http.Error(w, "pkce_mismatch", http.StatusBadRequest)
			return
		}

		hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1", "typ": "JWT"})
		claims, _ := json.Marshal(map[string]any{
			"iss":            idpSrv.URL,
			"sub":            "owner-sub-42",
			"aud":            "budde-rp",
			"exp":            time.Now().UTC().Add(5 * time.Minute).Unix(),
			"nonce":          capturedNonce,
			"email":          "owner@example.com",
			"email_verified": true,
		})
		signingInput := base64.RawURLEncoding.EncodeToString(hdr) + "." + base64.RawURLEncoding.EncodeToString(claims)
		digest := sha256.Sum256([]byte(signingInput))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
		idToken := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "tok-1",
			"token_type":   "Bearer",
			"id_token":     idToken,
		})
	})
	idpSrv = httptest.NewServer(idpMux)
	defer idpSrv.Close()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	fakeAuth := newFakeAuthService(true)
	handler := NewHandler(Dependencies{
		Config: config.Config{
			Profile:          config.ProfileA,
			AppPublicOrigin:  "http://127.0.0.1:8080",
			OIDCIssuerURL:    idpSrv.URL,
			OIDCClientID:     "budde-rp",
			OIDCClientSecret: clientSecret,
			OIDCAllowedSub:   "owner-sub-42",
			OIDCAllowedEmail: "owner@example.com",
		},
		Logger: logger,
		Auth:   fakeAuth,
	})

	// Step 1: GET /api/v1/auth/oidc/start?return_to=/oauth/authorize?client_id=mcp_1
	startReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/start?return_to="+url.QueryEscape("/oauth/authorize?client_id=mcp_1"), nil)
	recStart := httptest.NewRecorder()
	handler.ServeHTTP(recStart, startReq)
	if recStart.Code != http.StatusFound {
		t.Fatalf("expected 302 from oidc/start, got %d", recStart.Code)
	}
	var stateCookie *http.Cookie
	for _, c := range recStart.Result().Cookies() {
		if c.Name == "budde_oidc_state" {
			stateCookie = c
		}
	}
	if stateCookie == nil || !stateCookie.HttpOnly || stateCookie.Path != "/api/v1/auth/oidc" || stateCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected OIDC state cookie attributes: %+v", stateCookie)
	}

	locURL, err := url.Parse(recStart.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect Location: %v", err)
	}
	capturedChallenge = locURL.Query().Get("code_challenge")
	capturedNonce = locURL.Query().Get("nonce")
	stateParam := locURL.Query().Get("state")

	// Step 2: Callback with wrong state -> clears cookie and redirects safely to /login?oidc_error=invalid_state.
	badCbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback?code=valid-auth-code&state=wrong-state", nil)
	badCbReq.AddCookie(stateCookie)
	recBadCb := httptest.NewRecorder()
	handler.ServeHTTP(recBadCb, badCbReq)
	if recBadCb.Code != http.StatusFound || recBadCb.Header().Get("Location") != "/login?oidc_error=invalid_state" {
		t.Fatalf("expected /login?oidc_error=invalid_state, got %d %q", recBadCb.Code, recBadCb.Header().Get("Location"))
	}

	// Step 3: Valid callback -> clears OIDC state cookie, sets budde_session, redirects to /oauth/authorize?client_id=mcp_1.
	cbReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/oidc/callback?code=valid-auth-code&state="+url.QueryEscape(stateParam), nil)
	cbReq.AddCookie(stateCookie)
	recCb := httptest.NewRecorder()
	handler.ServeHTTP(recCb, cbReq)
	if recCb.Code != http.StatusFound || recCb.Header().Get("Location") != "/oauth/authorize?client_id=mcp_1" {
		t.Fatalf("expected 302 to /oauth/authorize?client_id=mcp_1, got %d %q", recCb.Code, recCb.Header().Get("Location"))
	}

	var clearedState, sessionCookie *http.Cookie
	for _, c := range recCb.Result().Cookies() {
		switch c.Name {
		case "budde_oidc_state":
			clearedState = c
		case "budde_session":
			sessionCookie = c
		}
	}
	if clearedState == nil || clearedState.MaxAge >= 0 {
		t.Fatalf("expected OIDC state cookie to be cleared immediately, got %+v", clearedState)
	}
	if sessionCookie == nil || sessionCookie.Value == "" || !sessionCookie.HttpOnly {
		t.Fatalf("expected valid budde_session cookie, got %+v", sessionCookie)
	}

	// Step 4: Session cookie authenticates GET /api/v1/auth/session.
	sessReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	sessReq.AddCookie(sessionCookie)
	recSess := httptest.NewRecorder()
	handler.ServeHTTP(recSess, sessReq)
	if recSess.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/v1/auth/session, got %d", recSess.Code)
	}

	// Step 5: Verify client secret never appeared in logs or redirect URLs.
	if strings.Contains(logBuf.String(), clientSecret) {
		t.Fatalf("client secret leaked into server logs: %s", logBuf.String())
	}
}
