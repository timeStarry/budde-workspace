package portability

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestMirrorMapper20LevelChineseDeepFoldingAndCollisions(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var nodes []TreeNodeInput
	var parentID *string
	for i := 1; i <= 20; i++ {
		nid := fmt.Sprintf("01JNODE00000000000000%04d", i)
		nodes = append(nodes, TreeNodeInput{
			ID:          nid,
			ParentID:    parentID,
			NodeKind:    "markdown",
			Slug:        fmt.Sprintf("深度架构设计文档节点第%02d层", i),
			Title:       fmt.Sprintf("第%02d层中文文档", i),
			HasChildren: i < 20,
			CreatedAt:   t0.Add(time.Duration(i) * time.Minute),
		})
		cp := nid
		parentID = &cp
	}

	mapped := MapSpaceTree("中文知识库", nodes, 200, false)
	deepCount := 0
	for _, mp := range mapped {
		if utf8.RuneCountInString(mp.MainKey) > 200 {
			t.Fatalf("path exceeded 200 runes: %s", mp.MainKey)
		}
		if mp.FoldedDeep {
			deepCount++
			if !strings.Contains(mp.MainKey, "/_deep/") {
				t.Fatalf("expected _deep prefix, got %s", mp.MainKey)
			}
		}
	}
	if deepCount == 0 {
		t.Fatal("expected deep 20-level Chinese tree to trigger _deep folding")
	}

	// Case-fold collision resolution
	coll := []TreeNodeInput{
		{ID: "01JCOLL0000000000000000001", NodeKind: "markdown", Slug: "Design", Title: "Design", CreatedAt: t0},
		{ID: "01JCOLL0000000000000000002", NodeKind: "markdown", Slug: "design", Title: "design", CreatedAt: t0.Add(time.Second)},
	}
	cm := MapSpaceTree("docs", coll, 200, false)
	if strings.EqualFold(cm[coll[0].ID].MainKey, cm[coll[1].ID].MainKey) {
		t.Fatalf("case-fold collision not resolved: %+v", cm)
	}

	// Reserved name escaping
	res := SanitizeSegment("CON", "01JRES00000000000000ABCDEF")
	if strings.EqualFold(res, "con") {
		t.Fatalf("reserved Windows name CON not escaped: %q", res)
	}
}

func TestFrontmatterRoundTrip(t *testing.T) {
	in := DocumentFrontmatter{
		BuddeID:   "01JDOC00000000000000000001",
		SpaceSlug: "personal",
		Title:     "测试文档",
		Tags:      []string{"go", "sync"},
		Revision:  3,
	}
	raw, err := MarshalMarkdownWithFrontmatter(in, "# 标题\n\n正文内容。")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out, body, ok := ParseMarkdownFrontmatter(raw)
	if !ok {
		t.Fatal("expected frontmatter parsed")
	}
	if out.BuddeID != in.BuddeID || out.Revision != 3 || !strings.Contains(body, "正文内容") {
		t.Fatalf("round-trip mismatch: %+v body=%q", out, body)
	}
}

func TestNormalizeWikiLinksAndRelativeAssets(t *testing.T) {
	resolver := map[string]string{
		"src-1":     "01ARZ3NDEKTSV4RRFFQ69G5FAV",
		"design":    "01ARZ3NDEKTSV4RRFFQ69G5FBW",
		"art-node1": "01ARZ3NDEKTSV4RRFFQ69G5FCX",
	}
	in := "See [[src-1#sec-2|Intro]], [[Design]], ![[art-node1|display=card,height=560]], [[01ARZ3NDEKTSV4RRFFQ69G5FDY]], and [[Missing]]."
	out, broken := NormalizeWikiLinks(in, resolver)
	for _, want := range []string{
		"[[01ARZ3NDEKTSV4RRFFQ69G5FAV#sec-2|Intro]]",
		"[[01ARZ3NDEKTSV4RRFFQ69G5FBW]]",
		"![[01ARZ3NDEKTSV4RRFFQ69G5FCX|display=card,height=560]]",
		"[[01ARZ3NDEKTSV4RRFFQ69G5FDY]]",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in %q", want, out)
		}
	}
	if len(broken) != 1 || broken[0] != "Missing" {
		t.Fatalf("expected only Missing broken link, got %+v", broken)
	}

	hash := strings.Repeat("a", 64)
	md := fmt.Sprintf("![pic](../../assets/aa/%s.png) and [doc](../assets/aa/%s.pdf)", hash, hash)
	norm := NormalizeRelativeAssetPaths(md)
	if strings.Contains(norm, "../assets/") {
		t.Fatalf("expected leading ../ stripped, got %q", norm)
	}
	if !strings.Contains(norm, fmt.Sprintf("assets/aa/%s.png", hash)) {
		t.Fatalf("expected canonical asset ref preserved, got %q", norm)
	}
}
