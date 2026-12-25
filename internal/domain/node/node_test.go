package node

import (
	"strings"
	"testing"
)

func TestValidateSlugAndSlugify(t *testing.T) {
	if err := ValidateSlug("architecture-notes-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, bad := range []string{"assets", "_space", "index", "con", "bad--slug", "-lead", "trail-", "A1"} {
		if err := ValidateSlug(bad); err == nil {
			t.Errorf("expected slug %q invalid", bad)
		}
	}
	if got := Slugify("中文标题", "01JFQ8X2K9M4N5P6Q7R8S9T0VW"); got != "doc-r8s9t0vw" {
		t.Fatalf("unexpected fallback slug: %q", got)
	}
	if got := Slugify("Hello World! 2026", "01JFQ8X2K9M4N5P6Q7R8S9T0VW"); got != "hello-world-2026" {
		t.Fatalf("unexpected slugify: %q", got)
	}
}

func TestAnalyzeMarkdown_SkipsCodeAndExtractsLinksAndAssets(t *testing.T) {
	ulidA := "01JFQ8X2K9M4N5P6Q7R8S9T0VW"
	ulidB := "01JFQ8X2K9M4N5P6Q7R8S9T0VX"
	hash1 := strings.Repeat("a", 64)
	hash2 := strings.Repeat("b", 64)
	md := "---\r\ncover: assets/aa/" + hash1 + ".png\r\n---\r\n" +
		"# Title\r\n\r\n" +
		"See [[" + ulidA + "|Design]] and [[" + ulidA + "#sec-1]].\r\n" +
		"Escaped \\[[" + ulidB + "]] must be skipped.\r\n" +
		"Inline `[[" + ulidB + "]]` must be skipped.\r\n" +
		"![img](assets/bb/" + hash2 + ".png)\r\n\r\n" +
		"```md\r\n[[" + ulidB + "]]\r\n![fake](assets/bb/" + hash2 + ".jpg)\r\n```\r\n"

	res := AnalyzeMarkdown(md)
	if strings.Contains(res.NormalizedMD, "\r") {
		t.Fatal("expected LF normalization")
	}
	if len(res.Links) != 2 {
		t.Fatalf("expected 2 extracted links, got %d: %+v", len(res.Links), res.Links)
	}
	if res.Links[0].TargetNodeID != ulidA || res.Links[0].DisplayAlias == nil || *res.Links[0].DisplayAlias != "Design" {
		t.Fatalf("unexpected link 0: %+v", res.Links[0])
	}
	if res.Links[1].HeadingAnchor == nil || *res.Links[1].HeadingAnchor != "sec-1" || res.Links[1].OccurrenceIndex != 1 {
		t.Fatalf("unexpected link 1: %+v", res.Links[1])
	}
	if len(res.AssetRefs) != 2 {
		t.Fatalf("expected 2 asset refs (1 frontmatter, 1 body), got %d: %+v", len(res.AssetRefs), res.AssetRefs)
	}
	if res.WordCount == 0 {
		t.Fatal("expected positive word count")
	}
}
