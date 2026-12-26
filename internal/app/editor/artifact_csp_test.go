package editor

import (
	"strings"
	"testing"
)

func TestBuildSandboxCSPTrackBSandboxDirective(t *testing.T) {
	svc := &ArtifactService{
		appPublicOrigin:     "https://app.example.com",
		sharePublicOrigin:   "https://share.example.com",
		sandboxPublicOrigin: "https://sbx.example.com",
	}

	// Track B (non-wildcard) must enforce CSP sandbox directive so top-level tab access stays opaque null-origin.
	trackB := svc.buildSandboxCSP("strict_offline", "single_file", false, "text/html; charset=utf-8", "workspace_preview")
	if !strings.HasPrefix(trackB, "sandbox allow-scripts allow-downloads;") {
		t.Fatalf("expected Track B CSP to start with sandbox directive, got %q", trackB)
	}
	if !strings.Contains(trackB, "frame-ancestors https://app.example.com") {
		t.Fatalf("expected frame-ancestors to pin app origin, got %q", trackB)
	}

	// Track A (wildcard) multi-file uses ephemeral subdomain without CSP sandbox override so same-origin bundle fetch works.
	trackA := svc.buildSandboxCSP("strict_offline", "multi_file", true, "text/html; charset=utf-8", "workspace_preview")
	if strings.HasPrefix(trackA, "sandbox ") {
		t.Fatalf("did not expect CSP sandbox prefix for Track A multi_file, got %q", trackA)
	}
	if !strings.Contains(trackA, "connect-src 'self' data: blob:") {
		t.Fatalf("expected Track A multi_file connect-src, got %q", trackA)
	}

	// Public share audience pins frame-ancestors to sharePublicOrigin
	pubShare := svc.buildSandboxCSP("strict_offline", "single_file", false, "text/html; charset=utf-8", "public_share")
	if !strings.Contains(pubShare, "frame-ancestors https://share.example.com") {
		t.Fatalf("expected public_share frame-ancestors to pin share origin, got %q", pubShare)
	}
}
