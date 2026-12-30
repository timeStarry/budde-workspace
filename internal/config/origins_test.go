package config

import "testing"

func TestValidateOriginIsolation(t *testing.T) {
	cases := []struct {
		name    string
		profile Profile
		app     string
		share   string
		sandbox string
		wantErr bool
	}{
		{"Profile A distinct loopback ports", ProfileA, "http://127.0.0.1:8080", "http://127.0.0.1:8081", "http://127.0.0.1:8082", false},
		{"Profile A same app and share port rejected", ProfileA, "http://127.0.0.1:8080", "http://127.0.0.1:8080", "http://127.0.0.1:8082", true},
		{"Profile A same share and sandbox port rejected", ProfileA, "http://127.0.0.1:8080", "http://127.0.0.1:8082", "http://127.0.0.1:8082", true},
		{"Profile A same loopback port rejected", ProfileA, "http://127.0.0.1:8080", "", "http://127.0.0.1:8080", true},
		{"Profile A wildcard sandbox.localhost", ProfileA, "http://127.0.0.1:8080", "http://127.0.0.1:8081", "http://*.sandbox.localhost:8082", false},
		{"Profile B independent wildcard root", ProfileB, "https://app.example.com", "https://share.example.com", "https://*.sandbox.example.net", false},
		{"Profile B sibling subdomain", ProfileB, "https://app.example.com", "https://share.example.com", "https://*.sandbox.example.com", false},
		{"Profile B reject sandbox child of share", ProfileB, "https://app.example.com", "https://share.example.com", "https://*.sandbox.share.example.com", true},
		{"Profile B reject sandbox child of app", ProfileB, "https://app.example.com", "https://share.example.com", "https://sandbox.app.example.com", true},
		{"Profile B reject share child of app", ProfileB, "https://app.example.com", "https://share.app.example.com", "https://*.sandbox.example.net", true},
		{"Profile C reject plain HTTP app", ProfileC, "http://app.example.com", "https://share.example.com", "https://*.sandbox.example.net", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOriginIsolation(tc.profile, tc.app, tc.share, tc.sandbox)
			if (err != nil) != tc.wantErr {
				t.Fatalf("got err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestResolveCookieSecurity(t *testing.T) {
	httpsCfg := ResolveCookieSecurity("https://app.example.com")
	if !httpsCfg.Secure || httpsCfg.SessionCookieName != "__Host-budde_session" || httpsCfg.ShareCookiePrefix != "__Secure-budde_share_" {
		t.Fatalf("unexpected HTTPS cookie config: %+v", httpsCfg)
	}

	httpCfg := ResolveCookieSecurity("http://127.0.0.1:8080")
	if httpCfg.Secure || httpCfg.SessionCookieName != "budde_session" || httpCfg.ShareCookiePrefix != "budde_share_" {
		t.Fatalf("unexpected HTTP cookie config: %+v", httpCfg)
	}
}

func TestValidateOriginIsolationWithShareSandbox(t *testing.T) {
	cases := []struct {
		name         string
		profile      Profile
		app          string
		share        string
		sandbox      string
		shareSandbox string
		wantErr      bool
	}{
		{"Profile B split-horizon sibling share sandbox", ProfileB, "https://app.example.com", "https://share.example.com", "https://sbx.example.com", "https://share-sbx.example.com", false},
		{"Profile B share sandbox equals sandbox", ProfileB, "https://app.example.com", "https://share.example.com", "https://sbx.example.com", "https://sbx.example.com", false},
		{"Profile B reject share sandbox child of share", ProfileB, "https://app.example.com", "https://share.example.com", "https://sbx.example.com", "https://sbx.share.example.com", true},
		{"Profile B reject share sandbox child of app", ProfileB, "https://app.example.com", "https://share.example.com", "https://sbx.example.com", "https://sbx.app.example.com", true},
		{"Profile B reject share sandbox equal to share", ProfileB, "https://app.example.com", "https://share.example.com", "https://sbx.example.com", "https://share.example.com", true},
		{"Profile B reject plain HTTP share sandbox", ProfileB, "https://app.example.com", "https://share.example.com", "https://sbx.example.com", "http://share-sbx.example.com", true},
		{"Profile C reject parent overlap with share", ProfileC, "https://app.example.com", "https://s.example.com", "https://sbx.example.com", "https://example.com", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOriginIsolationWithShareSandbox(tc.profile, tc.app, tc.share, tc.sandbox, tc.shareSandbox)
			if (err != nil) != tc.wantErr {
				t.Fatalf("got err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestLoadFromEnv_OIDCAndPasswordPolicy(t *testing.T) {
	t.Setenv("BUDDE_PROFILE", "profile_a")
	t.Setenv("BUDDE_APP_PUBLIC_ORIGIN", "http://127.0.0.1:8080/")
	t.Setenv("BUDDE_SHARE_PUBLIC_ORIGIN", "http://127.0.0.1:8081")
	t.Setenv("BUDDE_SANDBOX_PUBLIC_ORIGIN", "http://127.0.0.1:8082")
	t.Setenv("BUDDE_OIDC_ISSUER_URL", "")
	t.Setenv("BUDDE_OIDC_CLIENT_ID", "")
	t.Setenv("BUDDE_OIDC_CLIENT_SECRET", "")
	t.Setenv("BUDDE_OIDC_REDIRECT_URL", "")
	t.Setenv("BUDDE_OIDC_DISPLAY_NAME", "")
	t.Setenv("BUDDE_AUTH_DISABLE_PASSWORD", "true")

	cfgDisabled, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv disabled OIDC: %v", err)
	}
	if cfgDisabled.OIDCEnabled() {
		t.Fatal("expected OIDCEnabled()=false when credentials are empty")
	}
	if !cfgDisabled.PasswordLoginEnabled() {
		t.Fatal("PasswordLoginEnabled() must remain true when OIDC is disabled even if BUDDE_AUTH_DISABLE_PASSWORD=true")
	}
	if got := cfgDisabled.EffectiveOIDCRedirectURL(); got != "http://127.0.0.1:8080/api/v1/auth/oidc/callback" {
		t.Fatalf("unexpected default redirect URL: %q", got)
	}
	if got := cfgDisabled.EffectiveOIDCDisplayName(); got != "Single Sign-On" {
		t.Fatalf("unexpected default display name: %q", got)
	}

	t.Setenv("BUDDE_OIDC_ISSUER_URL", "https://idp.example.com")
	t.Setenv("BUDDE_OIDC_CLIENT_ID", "budde-client")
	t.Setenv("BUDDE_OIDC_CLIENT_SECRET", "top-secret-value")
	t.Setenv("BUDDE_OIDC_DISPLAY_NAME", "Corporate SSO")
	t.Setenv("BUDDE_OIDC_ALLOWED_SUB", "user-123")
	t.Setenv("BUDDE_OIDC_ALLOWED_EMAIL", "owner@example.com")

	cfgEnabled, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv enabled OIDC: %v", err)
	}
	if !cfgEnabled.OIDCEnabled() {
		t.Fatal("expected OIDCEnabled()=true when issuer, client_id, and client_secret are set")
	}
	if cfgEnabled.PasswordLoginEnabled() {
		t.Fatal("expected PasswordLoginEnabled()=false when OIDC is enabled and BUDDE_AUTH_DISABLE_PASSWORD=true")
	}
	if cfgEnabled.EffectiveOIDCDisplayName() != "Corporate SSO" {
		t.Fatalf("unexpected display name: %q", cfgEnabled.EffectiveOIDCDisplayName())
	}
	if cfgEnabled.OIDCAllowedSub != "user-123" || cfgEnabled.OIDCAllowedEmail != "owner@example.com" {
		t.Fatalf("unexpected allowed claims: sub=%q email=%q", cfgEnabled.OIDCAllowedSub, cfgEnabled.OIDCAllowedEmail)
	}

	t.Setenv("BUDDE_AUTH_DISABLE_PASSWORD", "not-a-bool")
	if _, err := LoadFromEnv(); err == nil {
		t.Fatal("expected invalid BUDDE_AUTH_DISABLE_PASSWORD to fail LoadFromEnv")
	}
}
