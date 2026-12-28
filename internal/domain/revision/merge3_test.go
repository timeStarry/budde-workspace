package revision

import (
	"slices"
	"testing"
)

func TestMerge3_FastPaths(t *testing.T) {
	base := "# Title\n\nline 1\nline 2\n"
	theirs := "# Title\n\nline 1 updated\nline 2\n"

	// ours == base -> theirs
	r := Merge3(base, base, theirs)
	if r.HasConflict || r.Merged != theirs {
		t.Fatalf("expected fast-forward to theirs, got %+v", r)
	}

	// theirs == base -> ours
	r = Merge3(base, theirs, base)
	if r.HasConflict || r.Merged != theirs {
		t.Fatalf("expected keep ours, got %+v", r)
	}

	// ours == theirs -> ours
	r = Merge3(base, theirs, theirs)
	if r.HasConflict || r.Merged != theirs {
		t.Fatalf("expected identical merge, got %+v", r)
	}
}

func TestMerge3_DisjointSectionEdits(t *testing.T) {
	base := "# Doc\n\n## A\nold A\n\n## B\nold B\n\n## C\nold C\n"
	ours := "# Doc\n\n## A\nold A\n\n## B\nnew B from ours\n\n## C\nold C\n"
	theirs := "# Doc\n\n## A\nnew A from theirs\n\n## B\nold B\n\n## C\nold C\n"

	r := Merge3(base, ours, theirs)
	if r.HasConflict || len(r.Conflicts) != 0 {
		t.Fatalf("expected clean merge, got conflicts: %+v", r.Conflicts)
	}
	want := "# Doc\n\n## A\nnew A from theirs\n\n## B\nnew B from ours\n\n## C\nold C\n"
	if r.Merged != want {
		t.Fatalf("unexpected merged output:\ngot:\n%q\nwant:\n%q", r.Merged, want)
	}
}

func TestMerge3_SameLineConflict(t *testing.T) {
	base := "# Doc\n\n## A\nshared line\n\n## B\nuntouched\n"
	ours := "# Doc\n\n## A\nours line\n\n## B\nuntouched\n"
	theirs := "# Doc\n\n## A\ntheirs line\n\n## B\nuntouched\n"

	r := Merge3(base, ours, theirs)
	if !r.HasConflict || len(r.Conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %+v", r)
	}
	c := r.Conflicts[0]
	if c.BaseStartLine != 4 || c.BaseEndLine != 4 {
		t.Fatalf("unexpected conflict line range: %+v", c)
	}
	if !slices.Equal(c.BaseLines, []string{"shared line"}) ||
		!slices.Equal(c.OursLines, []string{"ours line"}) ||
		!slices.Equal(c.TheirsLines, []string{"theirs line"}) {
		t.Fatalf("unexpected conflict lines: %+v", c)
	}
}

func TestMerge3_AdjacentLineEditConservativeConflict(t *testing.T) {
	base := "line1\nline2\nline3\nline4\n"
	ours := "line1\nline2-ours\nline3\nline4\n"
	theirs := "line1\nline2\nline3-theirs\nline4\n"

	r := Merge3(base, ours, theirs)
	if !r.HasConflict || len(r.Conflicts) != 1 {
		t.Fatalf("expected conservative conflict on adjacent lines, got %+v", r)
	}
	c := r.Conflicts[0]
	if c.BaseStartLine != 2 || c.BaseEndLine != 3 {
		t.Fatalf("unexpected adjacent conflict range: %+v", c)
	}
}

func TestMerge3_TransitiveOverlapCluster(t *testing.T) {
	base := "1\n2\n3\n4\n5\n6\n"
	ours := "1\n2-o\n3\n4-o\n5\n6\n"
	theirs := "1\n2\n3-t\n4\n5\n6\n"

	r := Merge3(base, ours, theirs)
	if !r.HasConflict || len(r.Conflicts) != 1 {
		t.Fatalf("expected single transitive conflict cluster, got %+v", r)
	}
	c := r.Conflicts[0]
	if c.BaseStartLine != 2 || c.BaseEndLine != 4 {
		t.Fatalf("expected cluster covering base lines 2..4, got %+v", c)
	}
}

func TestMerge3_PureInsertions(t *testing.T) {
	base := "a\nb\nc\nd\n"
	ours := "a\nINS-O\nb\nc\nd\n"
	theirs := "a\nb\nc\nINS-T\nd\n"

	r := Merge3(base, ours, theirs)
	if r.HasConflict {
		t.Fatalf("expected disjoint pure insertions to merge cleanly, got %+v", r)
	}
	want := "a\nINS-O\nb\nc\nINS-T\nd\n"
	if r.Merged != want {
		t.Fatalf("unexpected merged output:\ngot:\n%q\nwant:\n%q", r.Merged, want)
	}

	// Same insertion boundary, identical text -> no conflict.
	rSame := Merge3(base, ours, ours)
	if rSame.HasConflict || rSame.Merged != ours {
		t.Fatalf("expected identical insertions to merge cleanly, got %+v", rSame)
	}

	// Same insertion boundary, different text -> conflict.
	theirsSameSpot := "a\nINS-T\nb\nc\nd\n"
	rDiff := Merge3(base, ours, theirsSameSpot)
	if !rDiff.HasConflict || len(rDiff.Conflicts) != 1 {
		t.Fatalf("expected conflict for differing insertions at same boundary, got %+v", rDiff)
	}
}
