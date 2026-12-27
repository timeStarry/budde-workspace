package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// PendingApprovalDTO represents a high-sensitivity MCP egress request awaiting owner approval.
type PendingApprovalDTO struct {
	ID                    string          `json:"id"`
	SpaceID               string          `json:"space_id"`
	NodeID                string          `json:"node_id"`
	NodeTitle             string          `json:"node_title,omitempty"`
	TokenID               string          `json:"token_id"`
	TokenName             string          `json:"token_name,omitempty"`
	TokenPrefix           string          `json:"token_prefix,omitempty"`
	AgentProfile          *AgentProfile   `json:"agent_profile,omitempty"`
	ActionKind            string          `json:"action_kind"` // create_share_link | trigger_publish_target
	SnapshotRevision      int             `json:"snapshot_revision"`
	SnapshotContentSHA256 string          `json:"snapshot_content_sha256"`
	SanitizedParams       json.RawMessage `json:"sanitized_params"`
	HasPassword           bool            `json:"has_password"`
	Status                string          `json:"status"`
	ExpiresAt             time.Time       `json:"expires_at"`
	CreatedAt             time.Time       `json:"created_at"`
	DecidedAt             *time.Time      `json:"decided_at,omitempty"`
}

// SetEgressServices wires M3 ShareService and PublishService into MCP.
func (s *Service) SetEgressServices(shares *egress.ShareService, pub *egress.PublishService) {
	s.shares = shares
	s.publish = pub
}

// OnNodeTrashedTx invalidates pending proposals and egress approvals when nodes are trashed.
func (s *Service) OnNodeTrashedTx(ctx context.Context, tx pgx.Tx, trashedNodeIDs []string) error {
	if len(trashedNodeIDs) == 0 {
		return nil
	}
	_, _ = tx.Exec(ctx, `UPDATE agent_proposals SET status = 'invalidated', decided_at = NOW() WHERE node_id = ANY($1) AND status = 'pending'`, trashedNodeIDs)
	_, err := tx.Exec(ctx, `
		UPDATE pending_egress_approvals
		SET status = 'invalidated', share_password_hash = NULL, decided_at = NOW()
		WHERE node_id = ANY($1) AND status = 'pending'
	`, trashedNodeIDs)
	return err
}

func (s *Service) listPendingApprovals(ctx context.Context, spaceID string) ([]PendingApprovalDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT pa.id, pa.space_id, pa.node_id, n.title, pa.token_id, COALESCE(t.name, ''), COALESCE(t.token_prefix, ''),
		       pa.action_kind, pa.snapshot_revision, pa.snapshot_content_sha256, pa.sanitized_params,
		       (pa.share_password_hash IS NOT NULL), pa.status, pa.expires_at, pa.created_at, pa.decided_at
		FROM pending_egress_approvals pa
		JOIN nodes n ON n.id = pa.node_id
		LEFT JOIN mcp_tokens t ON t.id = pa.token_id
		WHERE pa.status = 'pending' AND pa.expires_at > NOW()
		  AND ($1 = '' OR pa.space_id = $1)
		ORDER BY pa.created_at DESC
	`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PendingApprovalDTO, 0)
	for rows.Next() {
		var a PendingApprovalDTO
		if err := rows.Scan(&a.ID, &a.SpaceID, &a.NodeID, &a.NodeTitle, &a.TokenID, &a.TokenName, &a.TokenPrefix,
			&a.ActionKind, &a.SnapshotRevision, &a.SnapshotContentSHA256, &a.SanitizedParams,
			&a.HasPassword, &a.Status, &a.ExpiresAt, &a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) toolCreateShareLink(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *string, string, error) {
	if s.shares == nil {
		return nil, nil, nil, "denied_egress_policy", errs.New(errs.ErrSpaceEgressForbidden, "share service unavailable")
	}
	var args struct {
		NodeID           string  `json:"node_id"`
		CustomSlug       *string `json:"custom_slug"`
		Password         *string `json:"password"`
		TTLHours         *int    `json:"ttl_hours"`
		ShowTOC          *bool   `json:"show_toc"`
		AllowRawDownload *bool   `json:"allow_raw_download"`
		Summary          string  `json:"summary"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	spID, _, _, curRev, deletedAt, err := s.resolveNodeSpace(ctx, args.NodeID)
	if err != nil || !p.HasRead(spID) {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "node not found")
	}
	nid := args.NodeID
	if !p.HasCap(spID, "share") {
		return nil, &spID, &nid, "denied_scope", errs.New(errs.ErrTokenScopeDenied, "missing share capability")
	}
	if deletedAt != nil {
		return nil, &spID, &nid, "conflict", errs.New(errs.ErrNodeTrashed, "node is in trash")
	}
	if err := s.checkNodeNotSealed(ctx, nid); err != nil {
		return nil, &spID, &nid, "denied_sealed", err
	}
	slug, spStatus, pol, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return nil, &spID, &nid, "internal_error", err
	}
	if spStatus != space.StatusActive {
		return nil, &spID, &nid, "denied_state", errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
	}
	if !pol.AllowPublicShare {
		return nil, &spID, &nid, "denied_egress_policy", errs.New(errs.ErrSpaceEgressForbidden, "public sharing is disabled in this space")
	}

	if pol.RequireHumanApprovalForMCPEgress {
		var contentHash string
		_ = s.txr.Pool().QueryRow(ctx, `SELECT content_hash FROM nodes WHERE id = $1`, nid).Scan(&contentHash)
		var pwHash *string
		if args.Password != nil && *args.Password != "" {
			if len(*args.Password) < 4 || len(*args.Password) > 128 {
				return nil, &spID, &nid, "validation_error", errs.New(errs.ErrValidationFailed, "share password must be 4..128 characters")
			}
			h, hErr := security.HashPassword(*args.Password)
			if hErr != nil {
				return nil, &spID, &nid, "internal_error", hErr
			}
			pwHash = &h
		}
		if pol.RequireSharePassword && pwHash == nil {
			return nil, &spID, &nid, "validation_error", errs.New(errs.ErrSharePasswordRequired, "this space requires a share password")
		}
		sanitizedParams, _ := json.Marshal(map[string]any{
			"custom_slug":        args.CustomSlug,
			"ttl_hours":          args.TTLHours,
			"show_toc":           args.ShowTOC,
			"allow_raw_download": args.AllowRawDownload,
			"has_password":       pwHash != nil,
		})
		approvalID := id.NewULID()
		var actID string
		sumText := strings.TrimSpace(args.Summary)
		if sumText == "" {
			sumText = "请求创建公开分享链接"
		}
		err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
			if _, e := tx.Exec(ctx, `
				INSERT INTO pending_egress_approvals (
					id, space_id, node_id, token_id, action_kind, snapshot_revision,
					snapshot_content_sha256, sanitized_params, share_password_hash, status
				) VALUES ($1,$2,$3,$4,'create_share_link',$5,$6,$7,$8,'pending')
			`, approvalID, spID, nid, p.ID, curRev, contentHash, sanitizedParams, pwHash); e != nil {
				return e
			}
			var e error
			actID, e = s.insertActivityTx(ctx, tx, p, spID, nid, "create_share_link", "egress_approval_required", nil, &approvalID, &curRev, nil, sumText, nil, nil)
			return e
		})
		if err != nil {
			return nil, &spID, &nid, "internal_error", err
		}
		return map[string]any{
			"status":            "approval_required",
			"approval_id":       approvalID,
			"agent_activity_id": actID,
			"deep_link":         s.deepLink(slug, nid, "approval="+approvalID, ""),
		}, &spID, &nid, "approval_required", nil
	}

	created, err := s.shares.CreateShare(ctx, nid, egress.CreateShareRequest{
		CustomSlug:       args.CustomSlug,
		Password:         args.Password,
		TTLHours:         args.TTLHours,
		ShowTOC:          args.ShowTOC,
		AllowRawDownload: args.AllowRawDownload,
	}, workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, &spID, &nid, "denied_egress_policy", err
	}
	var actID string
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spID, nid, "create_share_link", "egress_executed", nil, nil, &curRev, &curRev, "已创建公开分享链接", nil, nil)
		return e
	})
	return map[string]any{
		"status":            "created",
		"share":             created,
		"agent_activity_id": actID,
		"deep_link":         s.deepLink(slug, nid, "", ""),
	}, &spID, &nid, "success", nil
}

func (s *Service) toolRevokeShareLink(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *string, string, error) {
	if s.shares == nil {
		return nil, nil, nil, "denied_egress_policy", errs.New(errs.ErrSpaceEgressForbidden, "share service unavailable")
	}
	var args struct {
		ShareID string `json:"share_id"`
		NodeID  string `json:"node_id"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "invalid arguments")
	}
	shareID := strings.TrimSpace(args.ShareID)
	var spID, nid string
	if shareID == "" && args.NodeID != "" {
		err := s.txr.Pool().QueryRow(ctx, `
			SELECT id, space_id, node_id FROM public_shares WHERE node_id = $1 AND status = 'active' LIMIT 1
		`, args.NodeID).Scan(&shareID, &spID, &nid)
		if err != nil {
			return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "active share not found")
		}
	} else if shareID != "" {
		err := s.txr.Pool().QueryRow(ctx, `SELECT space_id, node_id FROM public_shares WHERE id = $1`, shareID).Scan(&spID, &nid)
		if err != nil {
			return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "share not found")
		}
	} else {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "share_id or node_id is required")
	}
	if !p.HasRead(spID) {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "share not found")
	}
	if !p.HasCap(spID, "share") {
		return nil, &spID, &nid, "denied_scope", errs.New(errs.ErrTokenScopeDenied, "missing share capability")
	}
	revoked, err := s.shares.RevokeShare(ctx, shareID, "manual", workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, &spID, &nid, "conflict", err
	}
	return map[string]any{"status": "revoked", "share": revoked}, &spID, &nid, "success", nil
}

func (s *Service) toolListShares(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	if s.shares == nil {
		return nil, errs.New(errs.ErrSpaceEgressForbidden, "share service unavailable")
	}
	var args struct {
		SpaceID string `json:"space_id"`
		Status  string `json:"status"`
		Query   string `json:"query"`
		Limit   int    `json:"limit"`
	}
	_ = json.Unmarshal(raw, &args)
	spaceFilter := strings.TrimSpace(args.SpaceID)
	if spaceFilter != "" && !p.HasRead(spaceFilter) {
		return nil, errs.New(errs.ErrNotFound, "space not found")
	}
	limit := args.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	all, err := s.shares.ListShares(ctx, spaceFilter, "", strings.TrimSpace(args.Status))
	if err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(args.Query))
	filtered := make([]egress.ShareDTO, 0, len(all))
	for _, sh := range all {
		if !p.HasRead(sh.SpaceID) {
			continue
		}
		if q != "" {
			slugStr := ""
			if sh.CustomSlug != nil {
				slugStr = *sh.CustomSlug
			}
			hay := strings.ToLower(sh.NodeTitle + " " + slugStr + " " + sh.ShortCode + " " + sh.NodeID + " " + sh.SpaceSlug)
			if !strings.Contains(hay, q) {
				continue
			}
		}
		filtered = append(filtered, sh)
	}
	total := len(filtered)
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return map[string]any{
		"items": filtered,
		"total": total,
	}, nil
}

func (s *Service) toolUpdateShareLink(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *string, string, error) {
	if s.shares == nil {
		return nil, nil, nil, "denied_egress_policy", errs.New(errs.ErrSpaceEgressForbidden, "share service unavailable")
	}
	var args struct {
		ShareID          string  `json:"share_id"`
		NodeID           string  `json:"node_id"`
		CustomSlug       *string `json:"custom_slug"`
		ClearCustomSlug  bool    `json:"clear_custom_slug"`
		Password         *string `json:"password"`
		ClearPassword    bool    `json:"clear_password"`
		TTLHours         *int    `json:"ttl_hours"`
		ClearExpiry      bool    `json:"clear_expiry"`
		ShowTOC          *bool   `json:"show_toc"`
		AllowRawDownload *bool   `json:"allow_raw_download"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "invalid arguments")
	}
	shareID := strings.TrimSpace(args.ShareID)
	var spID, nid string
	if shareID == "" && strings.TrimSpace(args.NodeID) != "" {
		err := s.txr.Pool().QueryRow(ctx, `
			SELECT id, space_id, node_id FROM public_shares WHERE node_id = $1 AND status = 'active' LIMIT 1
		`, strings.TrimSpace(args.NodeID)).Scan(&shareID, &spID, &nid)
		if err != nil {
			return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "active share not found")
		}
	} else if shareID != "" {
		err := s.txr.Pool().QueryRow(ctx, `SELECT space_id, node_id FROM public_shares WHERE id = $1`, shareID).Scan(&spID, &nid)
		if err != nil {
			return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "share not found")
		}
	} else {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "share_id or node_id is required")
	}
	if !p.HasRead(spID) {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "share not found")
	}
	if !p.HasCap(spID, "share") {
		return nil, &spID, &nid, "denied_scope", errs.New(errs.ErrTokenScopeDenied, "missing share capability")
	}
	slug, spStatus, pol, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return nil, &spID, &nid, "internal_error", err
	}
	if spStatus != space.StatusActive {
		return nil, &spID, &nid, "denied_state", errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
	}
	if !pol.AllowPublicShare {
		return nil, &spID, &nid, "denied_egress_policy", errs.New(errs.ErrSpaceEgressForbidden, "public sharing is disabled in this space")
	}
	if pol.RequireHumanApprovalForMCPEgress {
		return nil, &spID, &nid, "denied_egress_policy", errs.New(errs.ErrSpaceEgressForbidden, "space policy requires human approval for MCP share modifications")
	}

	req := egress.UpdateShareRequest{
		Password:         args.Password,
		ClearPassword:    args.ClearPassword,
		TTLHours:         args.TTLHours,
		ClearExpiry:      args.ClearExpiry,
		ShowTOC:          args.ShowTOC,
		AllowRawDownload: args.AllowRawDownload,
	}
	if args.ClearCustomSlug {
		req.CustomSlugSet = true
		req.CustomSlug = nil
	} else if args.CustomSlug != nil {
		req.CustomSlugSet = true
		req.CustomSlug = args.CustomSlug
	}
	updated, err := s.shares.UpdateShare(ctx, shareID, req, workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, &spID, &nid, "conflict", err
	}
	var curRev int
	_ = s.txr.Pool().QueryRow(ctx, `SELECT current_revision FROM nodes WHERE id = $1`, nid).Scan(&curRev)
	var actID string
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spID, nid, "update_share_link", "egress_executed", nil, nil, &curRev, &curRev, "已更新公开分享配置", nil, nil)
		return e
	})
	return map[string]any{
		"status":            "updated",
		"share":             updated,
		"agent_activity_id": actID,
		"deep_link":         s.deepLink(slug, nid, "", ""),
	}, &spID, &nid, "success", nil
}

// AuthorizeAgentHTTPWrite enforces write rate-limiting and space/node read+write authorization for
// Scoped MCP Bearer HTTP binary endpoints (e.g. multipart HTML artifact uploads).
func (s *Service) AuthorizeAgentHTTPWrite(ctx context.Context, p TokenPrincipal, spaceID string) (spaceSlug string, err error) {
	if _, err := s.checkRateLimit("write:"+p.ID, tierLimit(defaultWriteRPM, p.RateLimitTier), time.Minute); err != nil {
		return "", err
	}
	if !p.HasRead(spaceID) {
		return "", errs.New(errs.ErrNotFound, "space not found")
	}
	if !p.HasCap(spaceID, "write") {
		return "", errs.New(errs.ErrTokenScopeDenied, "missing write capability on space")
	}
	slug, spStatus, _, _, err := s.spaceSlugAndPolicy(ctx, spaceID)
	if err != nil {
		return "", err
	}
	if spStatus != space.StatusActive {
		return "", errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
	}
	return slug, nil
}

// ResolveAgentArtifactNodeSpace validates node existence, active state, and read+write scope for Agent HTTP updates.
func (s *Service) ResolveAgentArtifactNodeSpace(ctx context.Context, p TokenPrincipal, nodeID string) (spaceID, spaceSlug string, err error) {
	if _, err := s.checkRateLimit("write:"+p.ID, tierLimit(defaultWriteRPM, p.RateLimitTier), time.Minute); err != nil {
		return "", "", err
	}
	spID, nodeKind, _, _, deletedAt, err := s.resolveNodeSpace(ctx, nodeID)
	if err != nil || !p.HasRead(spID) || deletedAt != nil {
		return "", "", errs.New(errs.ErrNotFound, "node not found")
	}
	if !p.HasCap(spID, "write") {
		return "", "", errs.New(errs.ErrTokenScopeDenied, "missing write capability on space")
	}
	if nodeKind != "html_artifact" {
		return "", "", errs.New(errs.ErrValidationFailed, "target node is not an html_artifact")
	}
	slug, spStatus, _, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return "", "", err
	}
	if spStatus != space.StatusActive {
		return "", "", errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
	}
	return spID, slug, nil
}

// RecordAgentArtifactHTTP writes an agent_activities item + mcp_audit_logs record for multipart Agent uploads
// and returns the workspace deep link plus any active public share URL on the node.
func (s *Service) RecordAgentArtifactHTTP(
	ctx context.Context,
	p TokenPrincipal,
	spaceID, spaceSlug, nodeID, toolName, summary, clientIP string,
	revBefore *int,
	revAfter, fileCount, latencyMS int,
) (actID, deepLink, activeShareURL string) {
	ra := revAfter
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spaceID, nodeID, toolName, "artifact_published", nil, nil, revBefore, &ra, summary, nil, map[string]any{"files_changed": fileCount})
		return e
	})
	spPtr, ndPtr := &spaceID, &nodeID
	s.writeAudit(context.Background(), p, "", toolName, spPtr, ndPtr, nil, map[string]any{
		"file_count": fileCount,
		"summary":    summary,
	}, "success", nil, revBefore, &ra, latencyMS, clientIP)
	deepLink = s.deepLink(spaceSlug, nodeID, fmt.Sprintf("diff=%d&activity=%s", revAfter, actID), "")
	if s.shares != nil {
		if items, err := s.shares.ListShares(ctx, spaceID, nodeID, "active"); err == nil && len(items) > 0 {
			activeShareURL = items[0].ShareURL
		}
	}
	return actID, deepLink, activeShareURL
}

func (s *Service) toolTriggerPublishTarget(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *string, string, error) {
	if s.publish == nil {
		return nil, nil, nil, "denied_egress_policy", errs.New(errs.ErrPublishTargetNotAllowed, "publish service unavailable")
	}
	var args struct {
		NodeID         string `json:"node_id"`
		TargetID       string `json:"target_id"`
		TargetSlug     string `json:"target_slug"`
		Action         string `json:"action"` // draft | publish | unpublish
		IdempotencyKey string `json:"idempotency_key"`
		Summary        string `json:"summary"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	action := strings.TrimSpace(args.Action)
	if action == "" {
		action = "publish"
	}
	spID, _, _, curRev, deletedAt, err := s.resolveNodeSpace(ctx, args.NodeID)
	if err != nil || !p.HasRead(spID) {
		return nil, nil, nil, "validation_error", errs.New(errs.ErrNotFound, "node not found")
	}
	nid := args.NodeID
	if !p.HasCap(spID, "publish") {
		return nil, &spID, &nid, "denied_scope", errs.New(errs.ErrTokenScopeDenied, "missing publish capability")
	}
	if deletedAt != nil {
		return nil, &spID, &nid, "conflict", errs.New(errs.ErrNodeTrashed, "node is in trash")
	}
	if err := s.checkNodeNotSealed(ctx, nid); err != nil {
		return nil, &spID, &nid, "denied_sealed", err
	}
	targetID := strings.TrimSpace(args.TargetID)
	if targetID == "" && strings.TrimSpace(args.TargetSlug) != "" {
		_ = s.txr.Pool().QueryRow(ctx, `SELECT id FROM publish_targets WHERE slug = $1 AND deleted_at IS NULL`, strings.TrimSpace(args.TargetSlug)).Scan(&targetID)
	}
	if targetID == "" {
		return nil, &spID, &nid, "validation_error", errs.New(errs.ErrValidationFailed, "target_id or target_slug is required")
	}
	slug, spStatus, pol, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return nil, &spID, &nid, "internal_error", err
	}
	if spStatus != space.StatusActive {
		return nil, &spID, &nid, "denied_state", errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
	}
	allowed := false
	for _, tid := range pol.AllowedPublishTargets {
		if tid == targetID {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, &spID, &nid, "denied_egress_policy", errs.New(errs.ErrPublishTargetNotAllowed, "target is not in space allowed_publish_targets")
	}

	needsApproval := pol.RequireHumanApprovalForMCPEgress
	if action == "draft" && !pol.MCPDraftRequiresApproval {
		needsApproval = false
	}
	if needsApproval {
		var contentHash string
		_ = s.txr.Pool().QueryRow(ctx, `SELECT content_hash FROM nodes WHERE id = $1`, nid).Scan(&contentHash)
		sanitizedParams, _ := json.Marshal(map[string]any{
			"target_id":       targetID,
			"action":          action,
			"idempotency_key": args.IdempotencyKey,
		})
		approvalID := id.NewULID()
		var actID string
		sumText := strings.TrimSpace(args.Summary)
		if sumText == "" {
			sumText = fmt.Sprintf("请求外部发布操作：%s", action)
		}
		err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
			if _, e := tx.Exec(ctx, `
				INSERT INTO pending_egress_approvals (
					id, space_id, node_id, token_id, action_kind, snapshot_revision,
					snapshot_content_sha256, sanitized_params, status
				) VALUES ($1,$2,$3,$4,'trigger_publish_target',$5,$6,$7,'pending')
			`, approvalID, spID, nid, p.ID, curRev, contentHash, sanitizedParams); e != nil {
				return e
			}
			var e error
			actID, e = s.insertActivityTx(ctx, tx, p, spID, nid, "trigger_publish_target", "egress_approval_required", nil, &approvalID, &curRev, nil, sumText, nil, nil)
			return e
		})
		if err != nil {
			return nil, &spID, &nid, "internal_error", err
		}
		return map[string]any{
			"status":            "approval_required",
			"approval_id":       approvalID,
			"agent_activity_id": actID,
			"deep_link":         s.deepLink(slug, nid, "approval="+approvalID, ""),
		}, &spID, &nid, "approval_required", nil
	}

	pub, err := s.publish.TriggerPublish(ctx, nid, targetID, action, args.IdempotencyKey, workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, &spID, &nid, "denied_egress_policy", err
	}
	var actID string
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spID, nid, "trigger_publish_target", "egress_executed", nil, nil, &curRev, &curRev, "已触发外部发布："+action, nil, nil)
		return e
	})
	return map[string]any{
		"status":            "enqueued",
		"publication":       pub,
		"agent_activity_id": actID,
		"deep_link":         s.deepLink(slug, nid, "", ""),
	}, &spID, &nid, "success", nil
}

// ApproveEgressApproval re-verifies TOCTOU snapshot revision/hash and space egress policy,
// executes the approved action, and clears share_password_hash immediately.
func (s *Service) ApproveEgressApproval(ctx context.Context, approvalID string, actor workspace.Actor) (map[string]any, error) {
	var spaceID, nodeID, actionKind, snapHash, status string
	var snapRev int
	var paramsRaw []byte
	var pwHash *string
	var expiresAt time.Time

	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT space_id, node_id, action_kind, snapshot_revision, snapshot_content_sha256,
			       sanitized_params, share_password_hash, status, expires_at
			FROM pending_egress_approvals WHERE id = $1 FOR UPDATE
		`, approvalID).Scan(&spaceID, &nodeID, &actionKind, &snapRev, &snapHash, &paramsRaw, &pwHash, &status, &expiresAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "approval request not found")
			}
			return err
		}
		if status != "pending" {
			return errs.New(errs.ErrValidationFailed, "approval request is no longer pending")
		}
		if time.Now().UTC().After(expiresAt) {
			if _, uErr := tx.Exec(ctx, `UPDATE pending_egress_approvals SET status = 'expired', share_password_hash = NULL, decided_at = NOW() WHERE id = $1`, approvalID); uErr != nil {
				return uErr
			}
			return errs.New(errs.ErrValidationFailed, "approval request has expired")
		}
		// Re-check node revision & content SHA-256 under FOR SHARE lock (anti-TOCTOU!).
		var curSpace, curHash string
		var curRev int
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT space_id, current_revision, content_hash, deleted_at FROM nodes WHERE id = $1 FOR SHARE
		`, nodeID).Scan(&curSpace, &curRev, &curHash, &deletedAt); err != nil || deletedAt != nil || curSpace != spaceID {
			if _, uErr := tx.Exec(ctx, `UPDATE pending_egress_approvals SET status = 'invalidated', share_password_hash = NULL, decided_at = NOW() WHERE id = $1`, approvalID); uErr != nil {
				return uErr
			}
			return errs.New(errs.ErrValidationFailed, "node moved or deleted since approval was created")
		}
		if curRev != snapRev || (snapHash != "" && curHash != snapHash) {
			return errs.WithDetails(errs.ErrRevisionConflict, "node content changed after egress approval was requested", map[string]any{
				"snapshot_revision": snapRev,
				"current_revision":  curRev,
			})
		}
		// Atomically claim the approval and scrub share_password_hash BEFORE executing external action
		// so concurrent double-approvals can never execute twice.
		tag, cErr := tx.Exec(ctx, `
			UPDATE pending_egress_approvals
			SET status = 'approved', share_password_hash = NULL, decided_at = NOW()
			WHERE id = $1 AND status = 'pending'
		`, approvalID)
		if cErr != nil {
			return cErr
		}
		if tag.RowsAffected() != 1 {
			return errs.New(errs.ErrValidationFailed, "approval request is no longer pending")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	markInvalidated := func() {
		_, _ = s.txr.Pool().Exec(ctx, `
			UPDATE pending_egress_approvals SET status = 'invalidated', share_password_hash = NULL, decided_at = NOW()
			WHERE id = $1 AND status = 'approved'
		`, approvalID)
	}

	var result map[string]any
	switch actionKind {
	case "create_share_link":
		if s.shares == nil {
			markInvalidated()
			return nil, errs.New(errs.ErrSpaceEgressForbidden, "share service unavailable")
		}
		var params struct {
			CustomSlug       *string `json:"custom_slug"`
			TTLHours         *int    `json:"ttl_hours"`
			ShowTOC          *bool   `json:"show_toc"`
			AllowRawDownload *bool   `json:"allow_raw_download"`
		}
		_ = json.Unmarshal(paramsRaw, &params)
		created, execErr := s.shares.CreateShare(ctx, nodeID, egress.CreateShareRequest{
			CustomSlug:        params.CustomSlug,
			PreHashedPassword: pwHash,
			TTLHours:          params.TTLHours,
			ShowTOC:           params.ShowTOC,
			AllowRawDownload:  params.AllowRawDownload,
		}, actor)
		if execErr != nil {
			markInvalidated()
			return nil, execErr
		}
		result = map[string]any{"status": "approved", "action_kind": actionKind, "share": created}

	case "trigger_publish_target":
		if s.publish == nil {
			markInvalidated()
			return nil, errs.New(errs.ErrPublishTargetNotAllowed, "publish service unavailable")
		}
		var params struct {
			TargetID       string `json:"target_id"`
			Action         string `json:"action"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		_ = json.Unmarshal(paramsRaw, &params)
		pub, execErr := s.publish.TriggerPublish(ctx, nodeID, params.TargetID, params.Action, params.IdempotencyKey, actor)
		if execErr != nil {
			markInvalidated()
			return nil, execErr
		}
		result = map[string]any{"status": "approved", "action_kind": actionKind, "publication": pub}
	default:
		markInvalidated()
		return nil, errs.New(errs.ErrValidationFailed, "unsupported approval action_kind")
	}

	if _, uErr := s.txr.Pool().Exec(ctx, `
		UPDATE agent_activities SET review_status = 'approved', reviewed_at = NOW()
		WHERE approval_id = $1
	`, approvalID); uErr != nil {
		return nil, uErr
	}
	return result, nil
}

// RejectEgressApproval marks an approval rejected and immediately clears share_password_hash.
func (s *Service) RejectEgressApproval(ctx context.Context, approvalID string) error {
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE pending_egress_approvals
			SET status = 'rejected', share_password_hash = NULL, decided_at = NOW()
			WHERE id = $1 AND status = 'pending'
		`, approvalID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errs.New(errs.ErrNotFound, "pending egress approval not found")
		}
		_, _ = tx.Exec(ctx, `
			UPDATE agent_activities SET review_status = 'rejected', reviewed_at = NOW()
			WHERE approval_id = $1
		`, approvalID)
		return nil
	})
}
