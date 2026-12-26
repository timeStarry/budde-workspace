package secret

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
)

type stubResolver struct {
	secrets      map[string]loadedSecret
	lastOutcome  string
	lastRedacted int
}

func (r *stubResolver) LoadForProxy(_ context.Context, _ string, slugs []string) (map[string]loadedSecret, error) {
	out := make(map[string]loadedSecret, len(slugs))
	for _, sl := range slugs {
		if sec, ok := r.secrets[sl]; ok {
			out[sl] = sec
		}
	}
	return out, nil
}

func (r *stubResolver) MarkUsedAndAudit(_ context.Context, _, _ string, _, _ []string, _, _ string, _, redactedCount, _ int, outcome string) {
	r.lastOutcome = outcome
	r.lastRedacted = redactedCount
}

func TestProxyHappyPathAndOutputRedaction(t *testing.T) {
	secretVal := "cf_live_SuperSecretToken_998877+abc/="
	var receivedAuth string
	var receivedBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		// Deliberately echo the secret back in raw, Base64, URL-encoded forms in both header & body!
		w.Header().Set("X-Echo-Secret", secretVal)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("raw=" + secretVal +
			" b64=" + base64.StdEncoding.EncodeToString([]byte(secretVal)) +
			" url=" + url.QueryEscape(secretVal)))
	}))
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	svc, err := NewService(nil, nil, []string{"127.0.0.1/32"})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	svc.allowPlainHTTP = true

	res := &stubResolver{
		secrets: map[string]loadedSecret{
			"cf-token": {
				ID:         "01TESTSECRET00000000000001",
				SpaceID:    "01SPACE0000000000000000001",
				Slug:       "cf-token",
				ValuePlain: secretVal,
				AgentPolicy: dsec.AgentPolicy{
					AllowAgentUse: true,
					AllowedHosts:  []string{u.Hostname()},
					AllowedSlots:  []string{"header", "body_json"},
				},
			},
		},
	}

	got, err := svc.invokeWithResolver(context.Background(), res, "tok_1", ProxyHTTPRequest{
		SpaceID: "01SPACE0000000000000000001",
		Method:  "POST",
		URL:     srv.URL + "/v1/echo",
		Headers: map[string]string{
			"Authorization": "Bearer {{secret:cf-token}}",
			"Content-Type":  "application/json",
		},
		Body: `{"api_key":"{{secret:cf-token}}"}`,
	})
	if err != nil {
		t.Fatalf("invokeWithResolver failed: %v", err)
	}
	if receivedAuth != "Bearer "+secretVal {
		t.Fatalf("upstream did not receive injected header: got %q", receivedAuth)
	}
	if !strings.Contains(receivedBody, secretVal) {
		t.Fatalf("upstream did not receive injected body: got %q", receivedBody)
	}
	if got.StatusCode != 200 || got.RedactedCount < 4 {
		t.Fatalf("unexpected response metadata: status=%d redacted=%d", got.StatusCode, got.RedactedCount)
	}
	if strings.Contains(got.Body, secretVal) ||
		strings.Contains(got.Body, base64.StdEncoding.EncodeToString([]byte(secretVal))) ||
		strings.Contains(got.Body, url.QueryEscape(secretVal)) {
		t.Fatalf("secret leaked in response body: %s", got.Body)
	}
	if strings.Contains(got.Headers["X-Echo-Secret"], secretVal) {
		t.Fatalf("secret leaked in response header: %s", got.Headers["X-Echo-Secret"])
	}
	if res.lastOutcome != "allowed" {
		t.Fatalf("expected audit outcome 'allowed', got %q", res.lastOutcome)
	}
}

func TestProxySecurityGuardrails(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)

	svc, _ := NewService(nil, nil, []string{"127.0.0.1/32"})
	svc.allowPlainHTTP = true

	res := &stubResolver{
		secrets: map[string]loadedSecret{
			"disabled": {
				ID:          "s1",
				Slug:        "disabled",
				ValuePlain:  "secret-1234",
				AgentPolicy: dsec.AgentPolicy{AllowAgentUse: false, AllowedHosts: []string{u.Hostname()}, AllowedSlots: []string{"header"}},
			},
			"header-only": {
				ID:          "s2",
				Slug:        "header-only",
				ValuePlain:  "secret-5678",
				AgentPolicy: dsec.AgentPolicy{AllowAgentUse: true, AllowedHosts: []string{"api.cloudflare.com"}, AllowedSlots: []string{"header"}},
			},
			"local-header-only": {
				ID:          "s3",
				Slug:        "local-header-only",
				ValuePlain:  "secret-9012",
				AgentPolicy: dsec.AgentPolicy{AllowAgentUse: true, AllowedHosts: []string{u.Hostname()}, AllowedSlots: []string{"header"}},
			},
			"needs-approval": {
				ID:          "s4",
				Slug:        "needs-approval",
				ValuePlain:  "secret-3456",
				AgentPolicy: dsec.AgentPolicy{AllowAgentUse: true, AllowedHosts: []string{u.Hostname()}, AllowedSlots: []string{"header"}, RequireApproval: true},
			},
		},
	}

	// 1. Secret in URL query must be denied.
	if _, err := svc.invokeWithResolver(context.Background(), res, "tok", ProxyHTTPRequest{
		SpaceID: "sp", Method: "GET", URL: srv.URL + "/?token={{secret:local-header-only}}",
	}); !isErrCode(err, errs.ErrSecretEgressDenied) {
		t.Fatalf("expected ERR_SECRET_EGRESS_DENIED for URL query handle, got %v", err)
	}

	// 2. allow_agent_use=false must be denied.
	if _, err := svc.invokeWithResolver(context.Background(), res, "tok", ProxyHTTPRequest{
		SpaceID: "sp", Method: "GET", URL: srv.URL, Headers: map[string]string{"Authorization": "{{secret:disabled}}"},
	}); !isErrCode(err, errs.ErrSecretEgressDenied) {
		t.Fatalf("expected ERR_SECRET_EGRESS_DENIED for disabled secret, got %v", err)
	}

	// 3. Host mismatch must be denied without calling upstream.
	if _, err := svc.invokeWithResolver(context.Background(), res, "tok", ProxyHTTPRequest{
		SpaceID: "sp", Method: "GET", URL: srv.URL, Headers: map[string]string{"Authorization": "{{secret:header-only}}"},
	}); !isErrCode(err, errs.ErrSecretEgressDenied) {
		t.Fatalf("expected ERR_SECRET_EGRESS_DENIED for host mismatch, got %v", err)
	}

	// 4. Body slot denied when only header slot allowed.
	if _, err := svc.invokeWithResolver(context.Background(), res, "tok", ProxyHTTPRequest{
		SpaceID: "sp", Method: "POST", URL: srv.URL, Body: `{"k":"{{secret:local-header-only}}"}`,
	}); !isErrCode(err, errs.ErrSecretEgressDenied) {
		t.Fatalf("expected ERR_SECRET_EGRESS_DENIED for body_json slot denial, got %v", err)
	}

	// 5. RequireApproval returns ERR_SECRET_APPROVAL_REQUIRED.
	if _, err := svc.invokeWithResolver(context.Background(), res, "tok", ProxyHTTPRequest{
		SpaceID: "sp", Method: "GET", URL: srv.URL, Headers: map[string]string{"Authorization": "{{secret:needs-approval}}"},
	}); !isErrCode(err, errs.ErrSecretApprovalRequired) {
		t.Fatalf("expected ERR_SECRET_APPROVAL_REQUIRED, got %v", err)
	}

	if called {
		t.Fatal("upstream server must NEVER be contacted when any policy check fails")
	}

	// 6. Default SSRF dialer blocks loopback when AllowedCIDRs is empty.
	strictSvc, _ := NewService(nil, nil, nil)
	strictSvc.allowPlainHTTP = true
	if _, err := strictSvc.invokeWithResolver(context.Background(), res, "tok", ProxyHTTPRequest{
		SpaceID: "sp", Method: "GET", URL: srv.URL, Headers: map[string]string{"Authorization": "{{secret:local-header-only}}"},
	}); !isErrCode(err, errs.ErrSSRFBlocked) {
		t.Fatalf("expected ERR_SSRF_BLOCKED for loopback without allowedCIDRs, got %v", err)
	}
}

func TestProxyDoesNotFollowRedirects(t *testing.T) {
	evilHit := false
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer evil.Close()

	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, evil.URL, http.StatusFound)
	}))
	defer redir.Close()
	u, _ := url.Parse(redir.URL)

	svc, _ := NewService(nil, nil, []string{"127.0.0.1/32"})
	svc.allowPlainHTTP = true
	svc.clientFactory = func(timeout time.Duration) *http.Client {
		return svc.defaultHTTPClient(timeout)
	}
	res := &stubResolver{
		secrets: map[string]loadedSecret{
			"tok": {
				ID: "s1", Slug: "tok", ValuePlain: "super-secret-value",
				AgentPolicy: dsec.AgentPolicy{AllowAgentUse: true, AllowedHosts: []string{u.Hostname()}, AllowedSlots: []string{"header"}},
			},
		},
	}

	got, err := svc.invokeWithResolver(context.Background(), res, "agent-1", ProxyHTTPRequest{
		SpaceID: "sp", Method: "GET", URL: redir.URL, Headers: map[string]string{"Authorization": "Bearer {{secret:tok}}"},
	})
	if err != nil {
		t.Fatalf("unexpected error on 302: %v", err)
	}
	if got.StatusCode != http.StatusFound {
		t.Fatalf("expected raw 302 status, got %d", got.StatusCode)
	}
	if evilHit {
		t.Fatal("proxy MUST NOT follow redirects that could leak Authorization header to another host")
	}
}

func isErrCode(err error, want errs.Code) bool {
	if err == nil {
		return false
	}
	ae, ok := errs.AsAppError(err)
	return ok && ae.Code == want
}
