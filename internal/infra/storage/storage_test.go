package storage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"testing"
)

func TestLocalFSDriverConfinementAndAtomicPut(t *testing.T) {
	allowed := t.TempDir()
	outside := t.TempDir()

	if _, err := NewLocalFSDriver(outside, []string{allowed}); err == nil {
		t.Fatal("expected local_fs driver to reject root_path outside allowed roots")
	}

	targetDir := filepath.Join(allowed, "mirror")
	drv, err := NewLocalFSDriver(targetDir, []string{allowed})
	if err != nil {
		t.Fatalf("NewLocalFSDriver: %v", err)
	}
	defer drv.Close()

	diag := drv.TestConnection(context.Background())
	if !diag.OK || len(diag.Steps) != 4 {
		t.Fatalf("expected 4-step diagnostic OK, got %+v", diag)
	}

	if _, err := drv.Put(context.Background(), "../escape.txt", []byte("x"), "", "text/plain"); err == nil {
		t.Fatal("expected path traversal rejection")
	}

	if _, err := drv.Put(context.Background(), "space/docs/hello.md", []byte("# Hello"), "", "text/markdown"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, err := drv.Get(context.Background(), "space/docs/hello.md")
	if err != nil || string(got) != "# Hello" {
		t.Fatalf("Get mismatch: %q %v", got, err)
	}
}

func TestS3DriverSSRFAndAuthFailFast(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("list-type") == "2" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	// Without allowed CIDR -> SSRF blocked
	blocked, err := NewS3Driver(DriverConfig{
		Endpoint: srv.URL, Bucket: "test", AccessKeyID: "ak", SecretAccessKey: "sk",
	}, nil)
	if err != nil {
		t.Fatalf("NewS3Driver: %v", err)
	}
	if _, err := blocked.List(context.Background(), ""); err == nil || errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected SSRF block error, got %v", err)
	}

	// With loopback CIDR -> 403 maps cleanly to ErrAuthFailed (Fail-Fast)
	allowed, err := NewS3Driver(DriverConfig{
		Endpoint: srv.URL, Bucket: "test", AccessKeyID: "ak", SecretAccessKey: "sk",
	}, []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	if err != nil {
		t.Fatalf("NewS3Driver allowed: %v", err)
	}
	if _, err := allowed.List(context.Background(), ""); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed on 403, got %v", err)
	}
}
