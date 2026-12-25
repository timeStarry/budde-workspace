package collab

import (
	"testing"
	"time"
)

func strPtr(s string) *string { return &s }
func intPtr(i int) *int       { return &i }

func TestFoldActivitiesContiguousAndGapBreak(t *testing.T) {
	base := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)

	// Newest-first stream: T1 (14->15), T1 (13->14), [gap: owner edited 12->13], T1 (11->12)
	items := []ActivityItem{
		{
			ID: "A3", NodeID: "N1", SpaceID: "S1", TokenID: strPtr("T1"), TokenNameSnapshot: "Bot",
			ActionType: "patched", RevisionBefore: intPtr(14), RevisionAfter: intPtr(15),
			DiffStats: map[string]any{"lines_added": 5, "lines_removed": 1},
			ReviewStatus: "unread", CreatedAt: base.Add(3 * time.Minute),
		},
		{
			ID: "A2", NodeID: "N1", SpaceID: "S1", TokenID: strPtr("T1"), TokenNameSnapshot: "Bot",
			ActionType: "patched", RevisionBefore: intPtr(13), RevisionAfter: intPtr(14),
			DiffStats: map[string]any{"lines_added": 3, "lines_removed": 2},
			ReviewStatus: "read", CreatedAt: base.Add(2 * time.Minute),
		},
		{
			ID: "A1", NodeID: "N1", SpaceID: "S1", TokenID: strPtr("T1"), TokenNameSnapshot: "Bot",
			ActionType: "patched", RevisionBefore: intPtr(11), RevisionAfter: intPtr(12),
			DiffStats: map[string]any{"lines_added": 10, "lines_removed": 0},
			ReviewStatus: "unread", CreatedAt: base,
		},
	}

	groups := FoldActivities(items, 15*time.Minute)
	if len(groups) != 2 {
		t.Fatalf("expected 2 groups (gap at v12->v13 must break fold), got %d", len(groups))
	}
	if !groups[0].IsFolded || *groups[0].RevisionFrom != 13 || *groups[0].RevisionTo != 15 {
		t.Fatalf("unexpected group[0]: %+v", groups[0])
	}
	if groups[0].LinesAdded != 8 || groups[0].LinesRemoved != 3 || groups[0].UnreadCount != 1 {
		t.Fatalf("unexpected aggregated stats: %+v", groups[0])
	}
	if groups[1].IsFolded || *groups[1].RevisionFrom != 11 || *groups[1].RevisionTo != 12 {
		t.Fatalf("unexpected group[1]: %+v", groups[1])
	}

	// Window exceeded breaks folding even when revisions are contiguous.
	far := []ActivityItem{
		{
			ID: "B2", NodeID: "N1", SpaceID: "S1", TokenID: strPtr("T1"),
			ActionType: "appended", RevisionBefore: intPtr(2), RevisionAfter: intPtr(3),
			ReviewStatus: "unread", CreatedAt: base.Add(20 * time.Minute),
		},
		{
			ID: "B1", NodeID: "N1", SpaceID: "S1", TokenID: strPtr("T1"),
			ActionType: "appended", RevisionBefore: intPtr(1), RevisionAfter: intPtr(2),
			ReviewStatus: "unread", CreatedAt: base,
		},
	}
	if g := FoldActivities(far, 15*time.Minute); len(g) != 2 {
		t.Fatalf("expected 2 groups when exceeding 15m window, got %d", len(g))
	}
}
