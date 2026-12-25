package space

import (
	"testing"
)

func intPtr(v int) *int { return &v }

func TestDetectDowngrade_AllSixFields(t *testing.T) {
	src := EgressPolicy{
		AllowPublicShare:                 false,
		AllowedPublishTargets:            []string{"t1"},
		RequireSharePassword:             true,
		MaxShareTTLHours:                 intPtr(24),
		AllowRawMarkdownDownload:         false,
		RequireHumanApprovalForMCPEgress: true,
	}
	dst := EgressPolicy{
		AllowPublicShare:                 true,
		AllowedPublishTargets:            []string{"t1", "t2"},
		RequireSharePassword:             false,
		MaxShareTTLHours:                 intPtr(72),
		AllowRawMarkdownDownload:         true,
		RequireHumanApprovalForMCPEgress: false,
	}

	diff := DetectDowngrade(src, dst)
	if len(diff) != 6 {
		t.Fatalf("expected 6 weakened constraints, got %d: %+v", len(diff), diff)
	}

	// Stricter or equal destination must yield zero downgrades.
	if got := DetectDowngrade(dst, src); len(got) != 0 {
		t.Fatalf("expected 0 downgrades when tightening, got %+v", got)
	}

	// Removing MaxShareTTLHours (nil = unlimited) counts as downgrade.
	dstUnlimited := src
	dstUnlimited.MaxShareTTLHours = nil
	if got := DetectDowngrade(src, dstUnlimited); len(got) != 1 || got[0].Field != "max_share_ttl_hours" {
		t.Fatalf("expected max_share_ttl_hours downgrade for nil TTL, got %+v", got)
	}
}

func TestValidateSlugAndIcon(t *testing.T) {
	for _, ok := range []string{"personal", "my-space-1", "a1b"} {
		if err := ValidateSlug(ok); err != nil {
			t.Errorf("expected slug %q valid, got %v", ok, err)
		}
	}
	for _, bad := range []string{"ab", "A-space", "-bad", "bad-", "bad/slug", "bad..slug"} {
		if err := ValidateSlug(bad); err == nil {
			t.Errorf("expected slug %q invalid", bad)
		}
	}

	icon, err := ValidateIcon(&Icon{Type: "lucide", Value: "book-open", ColorToken: "accent-teal"}, true)
	if err != nil || icon.ColorToken != "teal" {
		t.Fatalf("expected normalized color teal, got %+v err=%v", icon, err)
	}
	if _, err := ValidateIcon(&Icon{Type: "emoji", Value: "🚀"}, false); err != nil {
		t.Fatalf("expected emoji valid, got %v", err)
	}
	if _, err := ValidateIcon(&Icon{Type: "emoji", Value: "<script>"}, false); err == nil {
		t.Fatal("expected HTML chars in emoji to fail")
	}
	if _, err := ValidateIcon(&Icon{Type: "lucide", Value: "bad icon!"}, true); err == nil {
		t.Fatal("expected invalid lucide name to fail")
	}
}
