package portability

import (
	"testing"
)

func TestOrderStagedNodesTopologically(t *testing.T) {
	nodes := []stagedGraphNode{
		// Child listed before parent to verify topological ordering
		{SourceKey: "sp/root/child.md", SourceID: "src-child", ParentSourceID: "src-parent", SpaceSlug: "sp", Title: "Child"},
		{SourceKey: "sp/root/sub/leaf.md", SourceID: "src-leaf", SpaceSlug: "sp", Title: "Leaf"},
		{SourceKey: "sp/root/sub/index.md", SourceID: "src-sub", SpaceSlug: "sp", Title: "Sub"},
		{SourceKey: "sp/root/index.md", SourceID: "src-parent", SpaceSlug: "sp", Title: "Parent"},
	}
	spaceIDs := map[string]string{"sp": "01SPACE0000000000000000000"}
	nodeIDs := map[string]string{
		"src-parent": "01PARENT000000000000000000",
		"src-child":  "01CHILD0000000000000000000",
		"src-sub":    "01SUB000000000000000000000",
		"src-leaf":   "01LEAF00000000000000000000",
	}
	nodeSpaces := map[string]string{
		"src-parent": "01SPACE0000000000000000000",
		"src-child":  "01SPACE0000000000000000000",
		"src-sub":    "01SPACE0000000000000000000",
		"src-leaf":   "01SPACE0000000000000000000",
	}

	ordered, parentMap := orderStagedNodesTopologically(nodes, spaceIDs, nodeIDs, nodeSpaces)
	if len(ordered) != 4 {
		t.Fatalf("expected 4 ordered nodes, got %d", len(ordered))
	}
	pos := make(map[string]int, len(ordered))
	for i, n := range ordered {
		pos[n.SourceID] = i
	}
	if pos["src-parent"] > pos["src-child"] {
		t.Fatalf("parent must come before child: %+v", pos)
	}
	if pos["src-parent"] > pos["src-sub"] || pos["src-sub"] > pos["src-leaf"] {
		t.Fatalf("folder index.md hierarchy violated: %+v", pos)
	}
	if parentMap["sp/root/child.md"] != nodeIDs["src-parent"] {
		t.Fatalf("explicit parent_id mismatch: got %q", parentMap["sp/root/child.md"])
	}
	if parentMap["sp/root/sub/index.md"] != nodeIDs["src-parent"] {
		t.Fatalf("inferred sub-folder parent mismatch: got %q", parentMap["sp/root/sub/index.md"])
	}
	if parentMap["sp/root/sub/leaf.md"] != nodeIDs["src-sub"] {
		t.Fatalf("inferred leaf parent mismatch: got %q", parentMap["sp/root/sub/leaf.md"])
	}
}
