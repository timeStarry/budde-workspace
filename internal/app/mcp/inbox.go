package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/collab"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
)

// ListInbox aggregates pending proposals, approvals, and strictly folded activity groups.
func (s *Service) ListInbox(ctx context.Context, spaceID, statusFilter, tokenID string, limit int) (InboxResponse, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var resp InboxResponse
	resp.PendingProposals = make([]ProposalDTO, 0)
	resp.PendingApprovals = make([]PendingApprovalDTO, 0)
	resp.Groups = make([]collab.InboxGroup, 0)
	resp.AgentProfiles = make(map[string]AgentProfile)

	_ = s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM agent_activities WHERE review_status = 'unread'`).Scan(&resp.UnreadCount)
	var propCount, apprCount int
	_ = s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM agent_proposals WHERE status = 'pending' AND expires_at > NOW()`).Scan(&propCount)
	_ = s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM pending_egress_approvals WHERE status = 'pending' AND expires_at > NOW()`).Scan(&apprCount)
	resp.PendingCount = propCount + apprCount
	if approvals, aErr := s.listPendingApprovals(ctx, spaceID); aErr == nil {
		resp.PendingApprovals = approvals
	}

	// Pinned pending proposals
	pRows, err := s.txr.Pool().Query(ctx, `
		SELECT ap.id, ap.space_id, ap.node_id, n.title, ap.token_id, COALESCE(t.name, ''), COALESCE(t.token_prefix, ''),
		       ap.tool_name, ap.base_revision, ap.proposed_operations, ap.proposed_content_snapshot,
		       ap.proposed_bundle_id, ap.summary, ap.status, ap.expires_at, ap.created_at, ap.decided_at
		FROM agent_proposals ap
		JOIN nodes n ON n.id = ap.node_id
		LEFT JOIN mcp_tokens t ON t.id = ap.token_id
		WHERE ap.status = 'pending' AND ap.expires_at > NOW()
		  AND ($1 = '' OR ap.space_id = $1)
		ORDER BY ap.created_at DESC
	`, spaceID)
	if err != nil {
		return resp, err
	}
	defer pRows.Close()
	for pRows.Next() {
		var pr ProposalDTO
		if err := pRows.Scan(&pr.ID, &pr.SpaceID, &pr.NodeID, &pr.NodeTitle, &pr.TokenID, &pr.TokenName, &pr.TokenPrefix,
			&pr.ToolName, &pr.BaseRevision, &pr.ProposedOperations, &pr.ProposedContentSnapshot,
			&pr.ProposedBundleID, &pr.Summary, &pr.Status, &pr.ExpiresAt, &pr.CreatedAt, &pr.DecidedAt); err != nil {
			return resp, err
		}
		resp.PendingProposals = append(resp.PendingProposals, pr)
	}

	// Activities (newest first) -> strictly contiguous folding
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, space_id, node_id, token_id, token_name_snapshot, token_prefix_snapshot,
		       tool_name, action_type, proposal_id, approval_id, revision_before, revision_after,
		       summary, changed_anchors, diff_stats, review_status, created_at, reviewed_at
		FROM agent_activities
		WHERE ($1 = '' OR space_id = $1)
		  AND ($2 = '' OR token_id = $2)
		  AND (
		      $3 = '' OR
		      ($3 = 'unread' AND review_status = 'unread') OR
		      ($3 = 'pending' AND review_status IN ('unread', 'read')) OR
		      ($3 = 'resolved' AND review_status IN ('accepted', 'reverted', 'approved', 'rejected', 'expired'))
		  )
		ORDER BY created_at DESC
		LIMIT $4
	`, spaceID, tokenID, statusFilter, limit)
	if err != nil {
		return resp, err
	}
	defer rows.Close()
	items := make([]collab.ActivityItem, 0)
	for rows.Next() {
		var it collab.ActivityItem
		var ancRaw, stRaw []byte
		if err := rows.Scan(&it.ID, &it.SpaceID, &it.NodeID, &it.TokenID, &it.TokenNameSnapshot, &it.TokenPrefixSnapshot,
			&it.ToolName, &it.ActionType, &it.ProposalID, &it.ApprovalID, &it.RevisionBefore, &it.RevisionAfter,
			&it.Summary, &ancRaw, &stRaw, &it.ReviewStatus, &it.CreatedAt, &it.ReviewedAt); err != nil {
			return resp, err
		}
		_ = json.Unmarshal(ancRaw, &it.ChangedAnchors)
		_ = json.Unmarshal(stRaw, &it.DiffStats)
		items = append(items, it)
	}
	resp.Groups = collab.FoldActivities(items, 15*time.Minute)
	if err := rows.Err(); err != nil {
		return resp, err
	}
	// Batch-load live AgentProfiles for all tokens referenced in the inbox response.
	tokIDs := make([]string, 0, len(resp.PendingProposals)+len(resp.PendingApprovals)+len(resp.Groups))
	for _, pr := range resp.PendingProposals {
		tokIDs = append(tokIDs, pr.TokenID)
	}
	for _, ap := range resp.PendingApprovals {
		tokIDs = append(tokIDs, ap.TokenID)
	}
	for _, g := range resp.Groups {
		if g.TokenID != nil {
			tokIDs = append(tokIDs, *g.TokenID)
		}
	}
	if profiles, pErr := s.loadTokenProfiles(ctx, tokIDs); pErr == nil {
		resp.AgentProfiles = profiles
		for i := range resp.PendingProposals {
			if prof, ok := profiles[resp.PendingProposals[i].TokenID]; ok {
				pCopy := prof
				resp.PendingProposals[i].AgentProfile = &pCopy
			}
		}
		for i := range resp.PendingApprovals {
			if prof, ok := profiles[resp.PendingApprovals[i].TokenID]; ok {
				pCopy := prof
				resp.PendingApprovals[i].AgentProfile = &pCopy
			}
		}
	}
	return resp, nil
}

// MarkActivityRead transitions an activity from unread -> read.
func (s *Service) MarkActivityRead(ctx context.Context, activityID string) error {
	tag, err := s.txr.Pool().Exec(ctx, `
		UPDATE agent_activities SET review_status = 'read', reviewed_at = NOW()
		WHERE id = $1 AND review_status = 'unread'
	`, activityID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		_ = s.txr.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_activities WHERE id = $1)`, activityID).Scan(&exists)
		if !exists {
			return errs.New(errs.ErrNotFound, "activity not found")
		}
	}
	return nil
}

// MarkAllRead marks all unread activities (optionally scoped to a space) as read.
func (s *Service) MarkAllRead(ctx context.Context, spaceID string) (int, error) {
	tag, err := s.txr.Pool().Exec(ctx, `
		UPDATE agent_activities SET review_status = 'read', reviewed_at = NOW()
		WHERE review_status = 'unread' AND ($1 = '' OR space_id = $1)
	`, spaceID)
	return int(tag.RowsAffected()), err
}

// AcceptActivity accepts and resolves an activity (and any open comments linked to it).
func (s *Service) AcceptActivity(ctx context.Context, activityID string) error {
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE agent_activities SET review_status = 'accepted', reviewed_at = NOW()
			WHERE id = $1 AND review_status IN ('unread', 'read')
		`, activityID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_activities WHERE id = $1)`, activityID).Scan(&exists)
			if !exists {
				return errs.New(errs.ErrNotFound, "activity not found")
			}
		}
		_, _ = tx.Exec(ctx, `
			UPDATE inline_comments SET status = 'resolved', resolved_at = NOW()
			WHERE linked_activity_id = $1 AND status = 'open'
		`, activityID)
		return nil
	})
}

// GetProposal returns a single AgentProposal detail.
func (s *Service) GetProposal(ctx context.Context, proposalID string) (ProposalDTO, error) {
	var pr ProposalDTO
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT ap.id, ap.space_id, ap.node_id, n.title, ap.token_id, COALESCE(t.name, ''),
		       ap.tool_name, ap.base_revision, ap.proposed_operations, ap.proposed_content_snapshot,
		       ap.proposed_bundle_id, ap.summary, ap.status, ap.expires_at, ap.created_at, ap.decided_at
		FROM agent_proposals ap
		JOIN nodes n ON n.id = ap.node_id
		LEFT JOIN mcp_tokens t ON t.id = ap.token_id
		WHERE ap.id = $1
	`, proposalID).Scan(&pr.ID, &pr.SpaceID, &pr.NodeID, &pr.NodeTitle, &pr.TokenID, &pr.TokenName,
		&pr.ToolName, &pr.BaseRevision, &pr.ProposedOperations, &pr.ProposedContentSnapshot,
		&pr.ProposedBundleID, &pr.Summary, &pr.Status, &pr.ExpiresAt, &pr.CreatedAt, &pr.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return pr, errs.New(errs.ErrNotFound, "proposal not found")
	}
	return pr, err
}

// ApproveProposal merges a pending proposal atomically if base_revision == current_revision.
func (s *Service) ApproveProposal(ctx context.Context, proposalID string, expectedRevision int, actor workspace.Actor) (workspace.NodeDetail, error) {
	var nodeID string
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var propSpaceID, status, summary string
		var baseRev int
		var snap *string
		var expiresAt time.Time
		err := tx.QueryRow(ctx, `
			SELECT space_id, node_id, base_revision, proposed_content_snapshot, summary, status, expires_at
			FROM agent_proposals WHERE id = $1 FOR UPDATE
		`, proposalID).Scan(&propSpaceID, &nodeID, &baseRev, &snap, &summary, &status, &expiresAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "proposal not found")
		}
		if err != nil {
			return err
		}
		if status != "pending" {
			return errs.New(errs.ErrValidationFailed, "proposal is no longer pending")
		}
		if time.Now().UTC().After(expiresAt) {
			_, _ = tx.Exec(ctx, `UPDATE agent_proposals SET status = 'expired', decided_at = NOW() WHERE id = $1`, proposalID)
			return errs.New(errs.ErrValidationFailed, "proposal has expired")
		}

		var nodeSpaceID, title string
		var curRev int
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT space_id, title, current_revision, deleted_at FROM nodes WHERE id = $1 FOR UPDATE
		`, nodeID).Scan(&nodeSpaceID, &title, &curRev, &deletedAt); err != nil {
			return err
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "target node is in trash")
		}
		if nodeSpaceID != propSpaceID {
			_, _ = tx.Exec(ctx, `UPDATE agent_proposals SET status = 'invalidated', decided_at = NOW() WHERE id = $1`, proposalID)
			return errs.New(errs.ErrValidationFailed, "proposal invalidated because node moved across spaces")
		}
		if expectedRevision > 0 && curRev != expectedRevision {
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{"current_revision": curRev})
		}
		if curRev != baseRev {
			return errs.WithDetails(errs.ErrRevisionConflict, "node changed since proposal base_revision", map[string]any{
				"base_revision":    baseRev,
				"current_revision": curRev,
			})
		}
		if snap == nil {
			return errs.New(errs.ErrValidationFailed, "proposal has no content snapshot")
		}

		analysis := node.AnalyzeMarkdown(*snap)
		newRev := curRev + 1
		if _, err := tx.Exec(ctx, `
			UPDATE nodes SET content_md=$2, frontmatter_json=$3, content_hash=$4, word_count=$5, current_revision=$6, updated_at=NOW()
			WHERE id = $1
		`, nodeID, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, analysis.WordCount, newRev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot, content_md_snapshot,
				frontmatter_snapshot, content_hash, is_checkpoint, change_source, author_type, author_id, summary
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,TRUE,'mcp_patch','owner',$9,$10)
		`, id.NewULID(), nodeID, newRev, curRev, title, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actor.ID, summary); err != nil {
			return err
		}
		if err := workspace.SyncMarkdownDerivedTx(ctx, tx, nodeSpaceID, nodeID, title, newRev, analysis); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE agent_proposals SET status = 'approved', decided_at = NOW() WHERE id = $1`, proposalID); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `UPDATE agent_activities SET review_status = 'accepted', revision_after = $2, reviewed_at = NOW() WHERE proposal_id = $1`, proposalID, newRev)
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &nodeSpaceID, actor.OriginClientID, actor.Type, map[string]any{"node_id": nodeID, "current_revision": newRev})
		}
		return nil
	})
	if err != nil {
		return workspace.NodeDetail{}, err
	}
	return s.nodes.GetNode(ctx, nodeID)
}

// RejectProposal marks a pending proposal rejected without touching the node.
func (s *Service) RejectProposal(ctx context.Context, proposalID string) error {
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE agent_proposals SET status = 'rejected', decided_at = NOW()
			WHERE id = $1 AND status = 'pending'
		`, proposalID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errs.New(errs.ErrNotFound, "pending proposal not found")
		}
		_, _ = tx.Exec(ctx, `UPDATE agent_activities SET review_status = 'rejected', reviewed_at = NOW() WHERE proposal_id = $1`, proposalID)
		return nil
	})
}

// ListComments lists inline comment threads for a node.
func (s *Service) ListComments(ctx context.Context, nodeID string) ([]CommentDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, space_id, node_id, thread_root_id, linked_activity_id, anchor_revision,
		       anchor_type, anchor_payload, author_type, author_label, body_markdown, status, created_at, resolved_at
		FROM inline_comments WHERE node_id = $1 ORDER BY created_at ASC
	`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]CommentDTO, 0)
	for rows.Next() {
		var c CommentDTO
		if err := rows.Scan(&c.ID, &c.SpaceID, &c.NodeID, &c.ThreadRootID, &c.LinkedActivityID,
			&c.AnchorRevision, &c.AnchorType, &c.AnchorPayload, &c.AuthorType, &c.AuthorLabel,
			&c.BodyMarkdown, &c.Status, &c.CreatedAt, &c.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func validateTextQuotePayload(raw json.RawMessage) error {
	var p struct {
		Quote  string `json:"quote"`
		Prefix string `json:"prefix"`
		Suffix string `json:"suffix"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return errs.New(errs.ErrValidationFailed, "invalid text_quote anchor_payload")
	}
	q := strings.TrimSpace(p.Quote)
	n := len([]rune(q))
	if n == 0 || n > 500 {
		return errs.New(errs.ErrValidationFailed, "text_quote anchor_payload.quote must be 1..500 characters")
	}
	return nil
}

// CreateComment inserts a new heading-, text-quote-, or artifact-file-anchored comment.
func (s *Service) CreateComment(ctx context.Context, nodeID string, req CreateCommentRequest, actor workspace.Actor) (CommentDTO, error) {
	body := strings.TrimSpace(req.BodyMarkdown)
	if body == "" {
		return CommentDTO{}, errs.New(errs.ErrValidationFailed, "body_markdown is required")
	}
	if req.AnchorType != "heading_section" && req.AnchorType != "artifact_file" && req.AnchorType != "text_quote" {
		return CommentDTO{}, errs.New(errs.ErrValidationFailed, "anchor_type must be heading_section, artifact_file, or text_quote")
	}
	if req.AnchorType == "text_quote" {
		if err := validateTextQuotePayload(req.AnchorPayload); err != nil {
			return CommentDTO{}, err
		}
	}
	spID, _, _, curRev, deletedAt, err := s.resolveNodeSpace(ctx, nodeID)
	if err != nil {
		return CommentDTO{}, err
	}
	if deletedAt != nil {
		return CommentDTO{}, errs.New(errs.ErrNodeTrashed, "cannot comment on trashed node")
	}
	ancRev := req.AnchorRevision
	if ancRev <= 0 {
		ancRev = curRev
	}
	payload := req.AnchorPayload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	cid := id.NewULID()
	rootID := cid
	if req.ThreadRootID != nil && *req.ThreadRootID != "" {
		rootID = *req.ThreadRootID
	}
	label := actor.ID
	if actor.Type == "owner" {
		label = "Owner"
	}
	var out CommentDTO
	err = s.txr.Pool().QueryRow(ctx, `
		INSERT INTO inline_comments (id, space_id, node_id, thread_root_id, linked_activity_id, anchor_revision, anchor_type, anchor_payload, author_type, author_label, body_markdown)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		RETURNING id, space_id, node_id, thread_root_id, linked_activity_id, anchor_revision, anchor_type, anchor_payload, author_type, author_label, body_markdown, status, created_at, resolved_at
	`, cid, spID, nodeID, rootID, req.LinkedActivityID, ancRev, req.AnchorType, payload, actor.Type, label, body).Scan(
		&out.ID, &out.SpaceID, &out.NodeID, &out.ThreadRootID, &out.LinkedActivityID,
		&out.AnchorRevision, &out.AnchorType, &out.AnchorPayload, &out.AuthorType, &out.AuthorLabel,
		&out.BodyMarkdown, &out.Status, &out.CreatedAt, &out.ResolvedAt,
	)
	return out, err
}

// ResolveComment marks an inline comment thread resolved.
func (s *Service) ResolveComment(ctx context.Context, commentID string) error {
	tag, err := s.txr.Pool().Exec(ctx, `
		UPDATE inline_comments SET status = 'resolved', resolved_at = NOW() WHERE id = $1
	`, commentID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errs.New(errs.ErrNotFound, "comment not found")
	}
	return nil
}

// --- Workspace Hooks (for MoveNode & Tree enrichment) ---

// OnNodeMovedTx updates space_id on agent_activities/inline_comments/node_period_bindings
// and invalidates pending proposals & approvals for moved nodes.
func (s *Service) OnNodeMovedTx(ctx context.Context, tx pgx.Tx, evt workspace.NodeMovedEvent) error {
	if _, err := tx.Exec(ctx, `UPDATE agent_activities SET space_id = $2 WHERE node_id = ANY($1)`, evt.NodeIDs, evt.TargetSpaceID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE inline_comments SET space_id = $2 WHERE node_id = ANY($1)`, evt.NodeIDs, evt.TargetSpaceID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE node_period_bindings SET deleted_at = NOW() WHERE node_id = ANY($1) AND deleted_at IS NULL`, evt.NodeIDs); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE agent_proposals SET status = 'invalidated', decided_at = NOW() WHERE node_id = ANY($1) AND status = 'pending'`, evt.NodeIDs); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE pending_egress_approvals SET status = 'invalidated', share_password_hash = NULL, decided_at = NOW() WHERE node_id = ANY($1) AND status = 'pending'`, evt.NodeIDs); err != nil {
		return err
	}
	return nil
}

// EnrichUnreadFlags sets HasUnreadAgentActivity on tree summaries in one grouped query.
func (s *Service) EnrichUnreadFlags(ctx context.Context, spaceID string, items []workspace.TreeNodeSummary) error {
	if len(items) == 0 {
		return nil
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT DISTINCT node_id FROM agent_activities
		WHERE space_id = $1 AND review_status = 'unread'
	`, spaceID)
	if err != nil {
		return err
	}
	defer rows.Close()
	unread := map[string]bool{}
	for rows.Next() {
		var nid string
		if rows.Scan(&nid) == nil {
			unread[nid] = true
		}
	}
	for i := range items {
		if unread[items[i].ID] {
			items[i].HasUnreadAgentActivity = true
		}
	}
	return nil
}
