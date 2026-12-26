package storage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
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

func TestLocalFSDriverDeletePrunesEmptyParentDirs(t *testing.T) {
	allowed := t.TempDir()
	rootDir := filepath.Join(allowed, "snaps")
	drv, err := NewLocalFSDriver(rootDir, []string{allowed})
	if err != nil {
		t.Fatalf("NewLocalFSDriver: %v", err)
	}
	defer drv.Close()

	ctx := context.Background()
	if _, err := drv.Put(ctx, "snapshots/runs/old-run/manifest.json", []byte("1"), "", "application/json"); err != nil {
		t.Fatalf("Put old: %v", err)
	}
	if _, err := drv.Put(ctx, "snapshots/runs/keep-run/manifest.json", []byte("2"), "", "application/json"); err != nil {
		t.Fatalf("Put keep: %v", err)
	}

	if err := drv.Delete(ctx, "snapshots/runs/old-run/manifest.json"); err != nil {
		t.Fatalf("Delete old: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "snapshots", "runs", "old-run")); !os.IsNotExist(err) {
		t.Fatalf("expected empty old-run directory to be pruned, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(rootDir, "snapshots", "runs", "keep-run", "manifest.json")); err != nil {
		t.Fatalf("expected sibling keep-run to remain untouched: %v", err)
	}
	if _, err := os.Stat(rootDir); err != nil {
		t.Fatalf("expected rootDir to remain intact: %v", err)
	}
}

func TestResolvePathStyle(t *testing.T) {
	tTrue := true
	tFalse := false
	cases := []struct {
		endpoint string
		explicit *bool
		want     bool
	}{
		{"https://s3.example.com", nil, false},
		{"https://storage.custom.domain", nil, false},
		{"https://s3.example.com:9000", nil, false},
		{"http://127.0.0.1:9000", nil, true},
		{"http://[::1]:9000", nil, true},
		{"http://localhost:9000", nil, true},
		{"https://s3.example.com", &tTrue, true},
		{"http://127.0.0.1:9000", &tFalse, false},
	}
	for _, tc := range cases {
		if got := ResolvePathStyle(tc.endpoint, tc.explicit); got != tc.want {
			t.Fatalf("ResolvePathStyle(%q, %v) = %v, want %v", tc.endpoint, tc.explicit, got, tc.want)
		}
	}

	if _, err := NewS3Driver(DriverConfig{
		Endpoint: "https://s3.example.com", Bucket: "b", TimeoutSeconds: -1,
	}, nil); err == nil {
		t.Fatal("expected error for negative timeout_seconds")
	}
	if _, err := NewS3Driver(DriverConfig{
		Endpoint: "https://s3.example.com", Bucket: "b", TimeoutSeconds: 301,
	}, nil); err == nil {
		t.Fatal("expected error for timeout_seconds > 300")
	}
}

func TestS3ListWithPrefixTargetsBucketRoot(t *testing.T) {
	var seenPath, seenPrefix, seenHost string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenPrefix = r.URL.Query().Get("prefix")
		seenHost = r.Host
		w.Header().Set("Content-Type", "application/xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>budde/prod/a.md</Key><Size>12</Size><ETag>"abc"</ETag></Contents></ListBucketResult>`))
	}))
	defer srv.Close()

	drv, err := NewS3Driver(DriverConfig{
		Endpoint:        srv.URL,
		Bucket:          "my-bucket",
		Prefix:          "budde/prod",
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
	}, []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	if err != nil {
		t.Fatalf("NewS3Driver: %v", err)
	}
	items, err := drv.List(context.Background(), "")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if seenPath != "/my-bucket" {
		t.Fatalf("expected List path /my-bucket, got %q (host=%q)", seenPath, seenHost)
	}
	if seenPrefix != "budde/prod" {
		t.Fatalf("expected List prefix budde/prod, got %q", seenPrefix)
	}
	if len(items) != 1 || items[0].Key != "a.md" {
		t.Fatalf("unexpected relative key result: %+v", items)
	}
}

func TestS3DriverXMLErrorParsingAndEscape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>InvalidPathAccess</Code><Message>Forbidden path to access server.</Message></Error>`))
	}))
	defer srv.Close()

	drv, err := NewS3Driver(DriverConfig{
		Endpoint:        srv.URL,
		Bucket:          "budde-workspace",
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
	}, []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")})
	if err != nil {
		t.Fatalf("NewS3Driver: %v", err)
	}
	_, err = drv.List(context.Background(), "")
	if !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed, got %v", err)
	}
	if !strings.Contains(err.Error(), "InvalidPathAccess") || !strings.Contains(err.Error(), "Virtual-hosted-style") {
		t.Fatalf("expected XML code and Virtual-hosted-style hint in error, got %q", err.Error())
	}
	if got := s3Escape("a~b c/d"); got != "a~b%20c%2Fd" {
		t.Fatalf("s3Escape mismatch: got %q", got)
	}
}

func TestS3DriverRejectsUnsafeBucketNames(t *testing.T) {
	badBuckets := []string{
		"",
		"evil.com/path#",
		"bucket@attacker.com",
		"bucket:8443",
		"bad space",
		"../escape",
		"UPPERCASE",
		".leading-dot",
		"-leading-hyphen",
		"trailing-hyphen-",
	}
	for _, b := range badBuckets {
		if _, err := NewS3Driver(DriverConfig{
			Endpoint: "https://s3.example.com",
			Bucket:   b,
		}, nil); err == nil {
			t.Errorf("expected unsafe bucket %q to be rejected", b)
		}
	}
}
