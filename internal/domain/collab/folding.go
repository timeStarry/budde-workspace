package collab

import "time"

// ActivityItem represents a single AgentActivity row for Inbox grouping.
type ActivityItem struct {
	ID                  string         `json:"id"`
	SpaceID             string         `json:"space_id"`
	NodeID              string         `json:"node_id"`
	TokenID             *string        `json:"token_id"`
	TokenNameSnapshot   string         `json:"token_name_snapshot"`
	TokenPrefixSnapshot string         `json:"token_prefix_snapshot"`
	ToolName            string         `json:"tool_name"`
	ActionType          string         `json:"action_type"`
	ProposalID          *string        `json:"proposal_id,omitempty"`
	ApprovalID          *string        `json:"approval_id,omitempty"`
	RevisionBefore      *int           `json:"revision_before"`
	RevisionAfter       *int           `json:"revision_after"`
	Summary             string         `json:"summary"`
	ChangedAnchors      []any          `json:"changed_anchors"`
	DiffStats           map[string]any `json:"diff_stats"`
	ReviewStatus        string         `json:"review_status"`
	CreatedAt           time.Time      `json:"created_at"`
	ReviewedAt          *time.Time     `json:"reviewed_at,omitempty"`
}

// InboxGroup holds either a single ActivityItem or a strictly contiguous same-token
// direct-commit folding group (PRD-04 §4.3).
type InboxGroup struct {
	GroupKey       string         `json:"group_key"`
	NodeID         string         `json:"node_id"`
	SpaceID        string         `json:"space_id"`
	TokenID        *string        `json:"token_id"`
	TokenName      string         `json:"token_name"`
	TokenPrefix    string         `json:"token_prefix"`
	IsFolded       bool           `json:"is_folded"`
	RevisionFrom   *int           `json:"revision_from"`
	RevisionTo     *int           `json:"revision_to"`
	LinesAdded     int            `json:"lines_added"`
	LinesRemoved   int            `json:"lines_removed"`
	UnreadCount    int            `json:"unread_count"`
	Items          []ActivityItem `json:"items"`
	LatestAt       time.Time      `json:"latest_at"`
}

func isFoldableAction(item ActivityItem) bool {
	if item.TokenID == nil || *item.TokenID == "" {
		return false
	}
	if item.ReviewStatus != "unread" && item.ReviewStatus != "read" {
		return false
	}
	if item.RevisionBefore == nil || item.RevisionAfter == nil {
		return false
	}
	switch item.ActionType {
	case "patched", "appended", "artifact_published":
		return *item.RevisionAfter > *item.RevisionBefore
	default:
		return false
	}
}

func statInt(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case float64:
		return int(v)
	case int64:
		return int(v)
	default:
		return 0
	}
}

// FoldActivities groups newest-first ActivityItem records strictly obeying the
// contiguous revision folding invariant: same token_id, same node_id, within window,
// both unresolved (unread/read), and exact revision continuity (older.RevisionAfter == newer.RevisionBefore).
// Any gap (owner edit or another token revision) forces a hard split.
func FoldActivities(items []ActivityItem, window time.Duration) []InboxGroup {
	if window <= 0 {
		window = 15 * time.Minute
	}
	groups := make([]InboxGroup, 0, len(items))
	for _, it := range items {
		added := statInt(it.DiffStats, "lines_added")
		removed := statInt(it.DiffStats, "lines_removed")
		unread := 0
		if it.ReviewStatus == "unread" {
			unread = 1
		}

		// Try appending to the most recent group if contiguous & same node/token.
		if len(groups) > 0 && isFoldableAction(it) {
			last := &groups[len(groups)-1]
			tail := last.Items[len(last.Items)-1]
			if isFoldableAction(tail) &&
				last.NodeID == it.NodeID &&
				last.TokenID != nil && it.TokenID != nil && *last.TokenID == *it.TokenID &&
				last.LatestAt.Sub(it.CreatedAt) <= window &&
				it.CreatedAt.Sub(last.LatestAt) <= window &&
				*it.RevisionAfter == *last.RevisionFrom {
				revFrom := *it.RevisionBefore
				last.RevisionFrom = &revFrom
				last.IsFolded = true
				last.LinesAdded += added
				last.LinesRemoved += removed
				last.UnreadCount += unread
				last.Items = append(last.Items, it)
				continue
			}
		}

		var revFrom, revTo *int
		if it.RevisionBefore != nil {
			v := *it.RevisionBefore
			revFrom = &v
		}
		if it.RevisionAfter != nil {
			v := *it.RevisionAfter
			revTo = &v
		}
		groups = append(groups, InboxGroup{
			GroupKey:     it.ID,
			NodeID:       it.NodeID,
			SpaceID:      it.SpaceID,
			TokenID:      it.TokenID,
			TokenName:    it.TokenNameSnapshot,
			TokenPrefix:  it.TokenPrefixSnapshot,
			IsFolded:     false,
			RevisionFrom: revFrom,
			RevisionTo:   revTo,
			LinesAdded:   added,
			LinesRemoved: removed,
			UnreadCount:  unread,
			Items:        []ActivityItem{it},
			LatestAt:     it.CreatedAt,
		})
	}
	return groups
}
