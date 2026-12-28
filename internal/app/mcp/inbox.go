package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/collab"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	"github.com/timeStarry/budde-workspace/internal/domain/revision"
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
		SELECT ap.id, ap.space_id, ap.node_id, n.title, n.current_revision, COALESCE(n.content_md, ''),
		       ap.token_id, COALESCE(t.name, ''), COALESCE(t.token_prefix, ''),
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
	type pendingPropRow struct {
		dto   ProposalDTO
		curMD string
	}
	pendingRows := make([]pendingPropRow, 0)
	for pRows.Next() {
		var row pendingPropRow
		pr := &row.dto
		if err := pRows.Scan(&pr.ID, &pr.SpaceID, &pr.NodeID, &pr.NodeTitle, &pr.CurrentRevision, &row.curMD,
			&pr.TokenID, &pr.TokenName, &pr.TokenPrefix,
			&pr.ToolName, &pr.BaseRevision, &pr.ProposedOperations, &pr.ProposedContentSnapshot,
			&pr.ProposedBundleID, &pr.Summary, &pr.Status, &pr.ExpiresAt, &pr.CreatedAt, &pr.DecidedAt); err != nil {
			return resp, err
		}
		pendingRows = append(pendingRows, row)
	}
	if err := pRows.Err(); err != nil {
		return resp, err
	}
	for _, row := range pendingRows {
		pr := row.dto
		if pr.Status == "pending" && pr.ProposedContentSnapshot != nil {
			if pr.CurrentRevision == pr.BaseRevision {
				pr.MergeStatus = "clean_ff"
			} else {
				baseMD, _ := s.loadRevisionContent(ctx, s.txr.Pool(), pr.NodeID, pr.BaseRevision)
				ev := evaluateProposalMerge(pr.ToolName, pr.BaseRevision, pr.CurrentRevision, baseMD, row.curMD, *pr.ProposedContentSnapshot, pr.ProposedOperations)
				pr.MergeStatus = ev.Status
				pr.MergeNote = ev.Note
			}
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
	var curMD string
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT ap.id, ap.space_id, ap.node_id, n.title, n.current_revision, COALESCE(n.content_md, ''),
		       ap.token_id, COALESCE(t.name, ''), COALESCE(t.token_prefix, ''),
		       ap.tool_name, ap.base_revision, ap.proposed_operations, ap.proposed_content_snapshot,
		       ap.proposed_bundle_id, ap.summary, ap.status, ap.expires_at, ap.created_at, ap.decided_at
		FROM agent_proposals ap
		JOIN nodes n ON n.id = ap.node_id
		LEFT JOIN mcp_tokens t ON t.id = ap.token_id
		WHERE ap.id = $1
	`, proposalID).Scan(&pr.ID, &pr.SpaceID, &pr.NodeID, &pr.NodeTitle, &pr.CurrentRevision, &curMD,
		&pr.TokenID, &pr.TokenName, &pr.TokenPrefix,
		&pr.ToolName, &pr.BaseRevision, &pr.ProposedOperations, &pr.ProposedContentSnapshot,
		&pr.ProposedBundleID, &pr.Summary, &pr.Status, &pr.ExpiresAt, &pr.CreatedAt, &pr.DecidedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return pr, errs.New(errs.ErrNotFound, "proposal not found")
	}
	if err != nil {
		return pr, err
	}
	if pr.Status == "pending" && pr.ProposedContentSnapshot != nil {
		if pr.CurrentRevision == pr.BaseRevision {
			pr.MergeStatus = "clean_ff"
		} else {
			baseMD, _ := s.loadRevisionContent(ctx, s.txr.Pool(), pr.NodeID, pr.BaseRevision)
			ev := evaluateProposalMerge(pr.ToolName, pr.BaseRevision, pr.CurrentRevision, baseMD, curMD, *pr.ProposedContentSnapshot, pr.ProposedOperations)
			pr.MergeStatus = ev.Status
			pr.MergeNote = ev.Note
		}
	}
	return pr, nil
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Service) loadRevisionContent(ctx context.Context, q queryRower, nodeID string, revNumber int) (*string, error) {
	var md string
	err := q.QueryRow(ctx, `
		SELECT content_md_snapshot FROM node_revisions
		WHERE node_id = $1 AND revision_number = $2
	`, nodeID, revNumber).Scan(&md)
	if err != nil {
		return nil, err
	}
	return &md, nil
}

type proposalMergeEval struct {
	Status       string // clean_ff | can_rebase | conflict
	Method       string // fast_forward | three_way | semantic_replay | none
	MergedMD     string
	ProposalDiff string
	ApplyDiff    string
	Conflicts    []revision.MergeConflict
	Note         string
}

func evaluateProposalMerge(toolName string, baseRev, curRev int, baseMD *string, curMD, proposedSnap string, rawOps json.RawMessage) proposalMergeEval {
	if curRev == baseRev {
		diff := revision.UnifiedDiff(curMD, proposedSnap)
		return proposalMergeEval{
			Status:       "clean_ff",
			Method:       "fast_forward",
			MergedMD:     proposedSnap,
			ProposalDiff: diff,
			ApplyDiff:    diff,
			Conflicts:    []revision.MergeConflict{},
		}
	}
	if baseMD == nil {
		return proposalMergeEval{
			Status:       "conflict",
			Method:       "none",
			ProposalDiff: "",
			ApplyDiff:    revision.UnifiedDiff(curMD, proposedSnap),
			Conflicts:    []revision.MergeConflict{},
			Note:         fmt.Sprintf("文档已从 r%d 更新至 r%d，且缺少基线快照，请确认是否覆盖或拒绝", baseRev, curRev),
		}
	}

	propDiff := revision.UnifiedDiff(*baseMD, proposedSnap)
	m := revision.Merge3(*baseMD, curMD, proposedSnap)
	if !m.HasConflict {
		return proposalMergeEval{
			Status:       "can_rebase",
			Method:       "three_way",
			MergedMD:     m.Merged,
			ProposalDiff: propDiff,
			ApplyDiff:    revision.UnifiedDiff(curMD, m.Merged),
			Conflicts:    []revision.MergeConflict{},
			Note:         fmt.Sprintf("文档已从 r%d 更新至 r%d，修改未重叠，可无冲突变基合并", baseRev, curRev),
		}
	}

	// Fallback: semantic heading replay when patch_node only targets untouched heading sections.
	if toolName == "patch_node" {
		if replayed, ok := trySemanticHeadingReplay(*baseMD, curMD, rawOps); ok {
			return proposalMergeEval{
				Status:       "can_rebase",
				Method:       "semantic_replay",
				MergedMD:     replayed,
				ProposalDiff: propDiff,
				ApplyDiff:    revision.UnifiedDiff(curMD, replayed),
				Conflicts:    []revision.MergeConflict{},
				Note:         fmt.Sprintf("文档已从 r%d 更新至 r%d，目标章节未变动，可无冲突变基合并", baseRev, curRev),
			}
		}
	}

	conflicts := m.Conflicts
	if conflicts == nil {
		conflicts = []revision.MergeConflict{}
	}
	return proposalMergeEval{
		Status:       "conflict",
		Method:       "none",
		ProposalDiff: propDiff,
		ApplyDiff:    revision.UnifiedDiff(curMD, proposedSnap),
		Conflicts:    conflicts,
		Note:         fmt.Sprintf("文档已从 r%d 更新至 r%d，存在 %d 处内容冲突", baseRev, curRev, max(1, len(conflicts))),
	}
}

func trySemanticHeadingReplay(baseMD, curMD string, rawOps json.RawMessage) (string, bool) {
	if len(rawOps) == 0 {
		return "", false
	}
	var ops []node.PatchOperation
	if err := json.Unmarshal(rawOps, &ops); err != nil || len(ops) == 0 {
		return "", false
	}
	baseLines := splitNormalizedLines(baseMD)
	curLines := splitNormalizedLines(curMD)
	baseOutline := node.ExtractOutline(strings.Join(baseLines, "\n"))
	curOutline := node.ExtractOutline(strings.Join(curLines, "\n"))

	for _, op := range ops {
		if op.Target.Mode != "heading" {
			return "", false
		}
		baseH, ok1 := resolveUniqueHeading(baseOutline, op.Target)
		curH, ok2 := resolveUniqueHeading(curOutline, op.Target)
		if !ok1 || !ok2 {
			return "", false
		}
		if !slices.Equal(sectionLines(baseLines, baseH), sectionLines(curLines, curH)) {
			return "", false
		}
	}

	res, err := node.ApplyPatchOperations(curMD, ops)
	if err != nil {
		return "", false
	}
	return res.UpdatedMD, true
}

func splitNormalizedLines(md string) []string {
	norm := node.NormalizeLF(md)
	if norm == "" {
		return []string{}
	}
	norm = strings.TrimSuffix(norm, "\n")
	return strings.Split(norm, "\n")
}

func sectionLines(lines []string, h node.OutlineHeading) []string {
	if len(lines) == 0 || h.StartLine < 1 || h.EndLine > len(lines) || h.StartLine > h.EndLine {
		return nil
	}
	return lines[h.StartLine-1 : h.EndLine]
}

func resolveUniqueHeading(outline []node.OutlineHeading, target node.PatchTarget) (node.OutlineHeading, bool) {
	var matches []node.OutlineHeading
	if len(target.HeadingPath) > 0 {
		for _, h := range outline {
			if len(h.HeadingPath) != len(target.HeadingPath) {
				continue
			}
			same := true
			for i := range h.HeadingPath {
				if !strings.EqualFold(strings.TrimSpace(h.HeadingPath[i]), strings.TrimSpace(target.HeadingPath[i])) {
					same = false
					break
				}
			}
			if same {
				matches = append(matches, h)
			}
		}
	} else if strings.TrimSpace(target.HeadingAnchor) != "" {
		want := strings.ToLower(strings.TrimSpace(target.HeadingAnchor))
		wantSlug := node.HeadingSlug(want)
		for _, h := range outline {
			if strings.ToLower(h.Text) == want || strings.ToLower(h.Slug) == want || h.Slug == wantSlug {
				matches = append(matches, h)
			}
		}
	} else {
		return node.OutlineHeading{}, false
	}
	if len(matches) == 1 {
		if target.Occurrence > 0 && target.Occurrence != 1 {
			return node.OutlineHeading{}, false
		}
		return matches[0], true
	}
	if target.Occurrence >= 1 && target.Occurrence <= len(matches) {
		return matches[target.Occurrence-1], true
	}
	return node.OutlineHeading{}, false
}

// PreviewProposal computes the merge status, original diff, apply diff, and conflicts against current node state.
func (s *Service) PreviewProposal(ctx context.Context, proposalID string) (ProposalPreviewDTO, error) {
	var nodeID, toolName, status, curMD string
	var baseRev, curRev int
	var rawOps json.RawMessage
	var snap *string
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT ap.node_id, ap.tool_name, ap.base_revision, ap.proposed_operations, ap.proposed_content_snapshot,
		       ap.status, n.current_revision, COALESCE(n.content_md, '')
		FROM agent_proposals ap
		JOIN nodes n ON n.id = ap.node_id
		WHERE ap.id = $1
	`, proposalID).Scan(&nodeID, &toolName, &baseRev, &rawOps, &snap, &status, &curRev, &curMD)
	if errors.Is(err, pgx.ErrNoRows) {
		return ProposalPreviewDTO{}, errs.New(errs.ErrNotFound, "proposal not found")
	}
	if err != nil {
		return ProposalPreviewDTO{}, err
	}
	if snap == nil {
		return ProposalPreviewDTO{}, errs.New(errs.ErrValidationFailed, "proposal has no content snapshot")
	}
	var baseMD *string
	if curRev != baseRev {
		baseMD, _ = s.loadRevisionContent(ctx, s.txr.Pool(), nodeID, baseRev)
	}
	ev := evaluateProposalMerge(toolName, baseRev, curRev, baseMD, curMD, *snap, rawOps)
	return ProposalPreviewDTO{
		ProposalID:      proposalID,
		NodeID:          nodeID,
		BaseRevision:    baseRev,
		CurrentRevision: curRev,
		MergeStatus:     ev.Status,
		MergeMethod:     ev.Method,
		ProposalDiff:    ev.ProposalDiff,
		ApplyDiff:       ev.ApplyDiff,
		Conflicts:       ev.Conflicts,
	}, nil
}

// ApproveProposal merges a pending proposal atomically if base_revision == current_revision (strict fast-forward).
func (s *Service) ApproveProposal(ctx context.Context, proposalID string, expectedRevision int, actor workspace.Actor) (workspace.NodeDetail, error) {
	return s.ApproveProposalWithStrategy(ctx, proposalID, expectedRevision, "strict", actor)
}

// ApproveProposalWithStrategy merges a pending proposal under strict fast-forward, 3-way/semantic rebase, or explicit force overwrite.
func (s *Service) ApproveProposalWithStrategy(ctx context.Context, proposalID string, expectedRevision int, mergeStrategy string, actor workspace.Actor) (workspace.NodeDetail, error) {
	strategy := strings.TrimSpace(mergeStrategy)
	if strategy == "" {
		strategy = "strict"
	}
	if strategy != "strict" && strategy != "rebase" && strategy != "force_overwrite" {
		return workspace.NodeDetail{}, errs.New(errs.ErrValidationFailed, "merge_strategy must be strict, rebase, or force_overwrite")
	}

	var nodeID string
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var propSpaceID, toolName, status, summary string
		var baseRev int
		var rawOps json.RawMessage
		var snap *string
		var expiresAt time.Time
		err := tx.QueryRow(ctx, `
			SELECT space_id, node_id, tool_name, base_revision, proposed_operations, proposed_content_snapshot, summary, status, expires_at
			FROM agent_proposals WHERE id = $1 FOR UPDATE
		`, proposalID).Scan(&propSpaceID, &nodeID, &toolName, &baseRev, &rawOps, &snap, &summary, &status, &expiresAt)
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

		var nodeSpaceID, title, curMD, curHash string
		var curRev int
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT space_id, title, COALESCE(content_md, ''), content_hash, current_revision, deleted_at
			FROM nodes WHERE id = $1 FOR UPDATE
		`, nodeID).Scan(&nodeSpaceID, &title, &curMD, &curHash, &curRev, &deletedAt); err != nil {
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
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{
				"base_revision":    baseRev,
				"current_revision": curRev,
			})
		}
		if snap == nil {
			return errs.New(errs.ErrValidationFailed, "proposal has no content snapshot")
		}

		finalMD := *snap
		switch strategy {
		case "strict":
			if curRev != baseRev {
				return errs.WithDetails(errs.ErrRevisionConflict, "node changed since proposal base_revision", map[string]any{
					"base_revision":    baseRev,
					"current_revision": curRev,
				})
			}
		case "rebase":
			if curRev != baseRev {
				baseMD, _ := s.loadRevisionContent(ctx, tx, nodeID, baseRev)
				ev := evaluateProposalMerge(toolName, baseRev, curRev, baseMD, curMD, *snap, rawOps)
				if ev.Status != "can_rebase" {
					return errs.WithDetails(errs.ErrRevisionConflict, "proposal conflicts with latest revision", map[string]any{
						"base_revision":    baseRev,
						"current_revision": curRev,
						"merge_status":     "conflict",
						"conflict_count":   len(ev.Conflicts),
					})
				}
				finalMD = ev.MergedMD
			}
		case "force_overwrite":
			finalMD = *snap
		}

		analysis := node.AnalyzeMarkdown(finalMD)
		if analysis.ContentHash == curHash {
			if _, err := tx.Exec(ctx, `UPDATE agent_proposals SET status = 'approved', decided_at = NOW() WHERE id = $1`, proposalID); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `UPDATE agent_activities SET review_status = 'accepted', revision_before = $2, revision_after = $2, reviewed_at = NOW() WHERE proposal_id = $1`, proposalID, curRev)
			return nil
		}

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
		_, _ = tx.Exec(ctx, `UPDATE agent_activities SET review_status = 'accepted', revision_before = $2, revision_after = $3, reviewed_at = NOW() WHERE proposal_id = $1`, proposalID, curRev, newRev)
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
