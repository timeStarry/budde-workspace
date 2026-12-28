package node

import (
	"strings"
	"testing"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
)

func TestExtractOutlineSkipsFencedCodeAndDisambiguates(t *testing.T) {
	md := strings.Join([]string{
		"---",
		"title: Sample",
		"---",
		"# 阶段一",
		"",
		"## 备注",
		"第一处内容",
		"",
		"```python",
		"# 备注",
		"print('ignored')",
		"```",
		"",
		"# 阶段二",
		"",
		"## 备注",
		"第二处内容",
	}, "\n")

	outline := ExtractOutline(md)
	if len(outline) != 4 {
		t.Fatalf("expected 4 AST headings (code fence ignored), got %d: %+v", len(outline), outline)
	}
	if outline[1].Slug != "备注" || outline[3].Slug != "备注-2" {
		t.Fatalf("unexpected duplicate slugs: %q vs %q", outline[1].Slug, outline[3].Slug)
	}

	// Ambiguous heading without path/occurrence must fail with ERR_AMBIGUOUS_TARGET and 2 candidates.
	_, err := ApplyPatchOperations(md, []PatchOperation{
		{
			Op:      "replace_section",
			Target:  PatchTarget{Mode: "heading", HeadingAnchor: "备注"},
			Content: "updated",
		},
	})
	ae, ok := errs.AsAppError(err)
	if !ok || ae.Code != errs.ErrAmbiguousTarget {
		t.Fatalf("expected ERR_AMBIGUOUS_TARGET, got %v", err)
	}
	cands, _ := ae.Details["candidates"].([]map[string]any)
	if len(cands) != 2 {
		t.Fatalf("expected 2 candidates, got %d", len(cands))
	}
}

func TestApplyPatchBottomUpNoDriftAndOverlapRejected(t *testing.T) {
	md := "# Title\n\n## A\nlineA\n\n## B\nlineB\n"

	res, err := ApplyPatchOperations(md, []PatchOperation{
		{
			Op:      "append_to_section",
			Target:  PatchTarget{Mode: "heading", HeadingPath: []string{"Title", "A"}},
			Content: "extra1\nextra2\nextra3",
		},
		{
			Op:      "replace_section",
			Target:  PatchTarget{Mode: "heading", HeadingPath: []string{"Title", "B"}},
			Content: "newLineB",
		},
	})
	if err != nil {
		t.Fatalf("unexpected patch error: %v", err)
	}
	if !strings.Contains(res.UpdatedMD, "extra3") || !strings.Contains(res.UpdatedMD, "newLineB") || strings.Contains(res.UpdatedMD, "lineB") {
		t.Fatalf("unexpected patched markdown:\n%s", res.UpdatedMD)
	}

	// Overlapping line edits must be rejected atomically.
	_, err = ApplyPatchOperations(md, []PatchOperation{
		{Op: "replace_lines", Target: PatchTarget{Mode: "lines", StartLine: 2, EndLine: 4}, Content: "x"},
		{Op: "replace_lines", Target: PatchTarget{Mode: "lines", StartLine: 4, EndLine: 5}, Content: "y"},
	})
	ae, ok := errs.AsAppError(err)
	if !ok || ae.Code != errs.ErrValidationFailed {
		t.Fatalf("expected ERR_VALIDATION_FAILED on overlapping ranges, got %v", err)
	}
}

func TestAppendToSectionZeroHTMLComments(t *testing.T) {
	out, slug, err := AppendToSection("# 日报\n\n正文", "检查记录", true, "Morning Run", "一切正常")
	if err != nil {
		t.Fatalf("AppendToSection failed: %v", err)
	}
	if slug != "morning-run" {
		t.Fatalf("unexpected slug: %q", slug)
	}
	if strings.Contains(out, "<!--") {
		t.Fatalf("must not inject HTML comments into markdown: %s", out)
	}
	if !strings.Contains(out, "## 检查记录") || !strings.Contains(out, "### Morning Run") {
		t.Fatalf("missing appended sections:\n%s", out)
	}
}

func TestAppendToSectionHeadingLevels(t *testing.T) {
	// Default (AppendToSection and level 0) produces ### (H3).
	outDefault, _, err := AppendToSection("# Doc\n\n## Intro\nbody", "", false, "Default Entry", "details")
	if err != nil {
		t.Fatalf("AppendToSection failed: %v", err)
	}
	if !strings.Contains(outDefault, "\n### Default Entry\n\ndetails\n") {
		t.Fatalf("expected H3 default heading, got:\n%s", outDefault)
	}

	outZero, _, err := AppendToSectionWithLevel("# Doc\n\n## Intro\nbody", "", false, "Zero Entry", 0, "details")
	if err != nil {
		t.Fatalf("AppendToSectionWithLevel(0) failed: %v", err)
	}
	if !strings.Contains(outZero, "\n### Zero Entry\n\ndetails\n") {
		t.Fatalf("expected H3 when level=0, got:\n%s", outZero)
	}

	// Explicit H2 sibling section without targetHeading.
	outH2, slug, err := AppendToSectionWithLevel("# Doc\n\n## Intro\nbody", "", false, "Sibling Section", 2, "H2 body")
	if err != nil {
		t.Fatalf("AppendToSectionWithLevel(2) failed: %v", err)
	}
	if slug != "sibling-section" {
		t.Fatalf("unexpected slug: %q", slug)
	}
	if !strings.Contains(outH2, "\n## Sibling Section\n\nH2 body\n") || strings.Contains(outH2, "### Sibling Section") {
		t.Fatalf("expected H2 sibling heading, got:\n%s", outH2)
	}

	// Explicit H4 under H2 targetHeading.
	outH4, _, err := AppendToSectionWithLevel("# Doc\n\n## Intro\nbody", "Intro", false, "Deep Note", 4, "nested")
	if err != nil {
		t.Fatalf("AppendToSectionWithLevel(4) failed: %v", err)
	}
	if !strings.Contains(outH4, "\n#### Deep Note\n\nnested\n") {
		t.Fatalf("expected H4 nested heading, got:\n%s", outH4)
	}

	// Explicit H2 with empty body.
	outEmpty, _, err := AppendToSectionWithLevel("# Doc", "", false, "Only Heading", 2, "")
	if err != nil {
		t.Fatalf("AppendToSectionWithLevel(2, empty body) failed: %v", err)
	}
	if !strings.HasSuffix(outEmpty, "\n\n## Only Heading\n") {
		t.Fatalf("expected bare H2 heading, got:\n%q", outEmpty)
	}

	// Invalid levels rejected with ERR_VALIDATION_FAILED.
	for _, bad := range []int{-1, 7} {
		_, _, err := AppendToSectionWithLevel("# Doc", "", false, "Bad", bad, "body")
		ae, ok := errs.AsAppError(err)
		if !ok || ae.Code != errs.ErrValidationFailed {
			t.Fatalf("expected ERR_VALIDATION_FAILED for level %d, got %v", bad, err)
		}
	}
}
