package security

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestIsBlockedIPCoverage(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.5.4",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"::1",
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
		"64:ff9b::169.254.169.254",
		"64:ff9b:1::10.0.0.1",
		"2002:7f00:0001::",
		"fe80::1%eth0",
		"fc00::1",
		"fd12:3456::1",
	}
	for _, raw := range blocked {
		ip := netip.MustParseAddr(raw)
		if !IsBlockedIP(ip, nil) {
			t.Errorf("expected %s to be blocked", raw)
		}
	}

	allowedPublic := []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111"}
	for _, raw := range allowedPublic {
		ip := netip.MustParseAddr(raw)
		if IsBlockedIP(ip, nil) {
			t.Errorf("expected public IP %s to be allowed", raw)
		}
	}

	loopbackAllow := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}
	if IsBlockedIP(netip.MustParseAddr("127.0.0.1"), loopbackAllow) {
		t.Error("expected 127.0.0.1 to be allowed when explicitly in AllowedCIDRs")
	}
	if !IsBlockedIP(netip.MustParseAddr("10.0.0.1"), loopbackAllow) {
		t.Error("expected 10.0.0.1 to stay blocked")
	}
}

func TestSSRFSafeClientBlocksLoopbackAndAllowsCIDR(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/ok", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	blockedClient := NewSSRFSafeClient(SSRFTransportConfig{}, 3*time.Second)
	if _, err := blockedClient.Get(srv.URL + "/ok"); err == nil {
		t.Fatal("expected SSRF client to block loopback by default")
	}

	allowedClient := NewSSRFSafeClient(SSRFTransportConfig{
		AllowedCIDRs: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
	}, 3*time.Second)
	resp, err := allowedClient.Get(srv.URL + "/redirect")
	if err != nil {
		t.Fatalf("expected allowed request to succeed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("expected zero redirects (302 returned directly), got %d", resp.StatusCode)
	}
}
