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
