package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	secretapp "github.com/timeStarry/budde-workspace/internal/app/secret"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	dl "github.com/timeStarry/budde-workspace/internal/domain/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

func isWriteTool(tool string) bool {
	switch tool {
	case "list_spaces", "list_tree", "search_nodes", "get_node", "get_revisions",
		"get_lifecycle_config", "list_lifecycle_items", "get_node_egress_status", "list_shares",
		"get_agent_profile", "get_canvas_diagram", "list_secrets":
		return false
	default:
		return true
	}
}

func (s *Service) deepLink(spaceSlug, nodeID, extraQuery, hash string) string {
	base := strings.TrimRight(s.appPublicOrigin, "/")
	if base == "" {
		base = "http://127.0.0.1:8080"
	}
	u := fmt.Sprintf("%s/w/%s/n/%s", base, spaceSlug, nodeID)
	if extraQuery != "" {
		u += "?" + extraQuery
	}
	if hash != "" {
		u += "#" + hash
	}
	return u
}

func redactAuditValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			lk := strings.ToLower(k)
			if lk == "password" || lk == "content_markdown" || lk == "files" ||
				lk == "entry_markdown" || lk == "operations" || lk == "secret" ||
				lk == "token" || lk == "bearer_token" || lk == "signing_secret" ||
				lk == "avatar_base64" || lk == "avatar_data_url" ||
				lk == "headers" || lk == "body" || lk == "value" ||
				lk == "encrypted_payload" || lk == "passphrase" {
				out[k] = "[REDACTED]"
				continue
			}
			out[k] = redactAuditValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = redactAuditValue(item)
		}
		return out
	default:
		return v
	}
}

func (s *Service) writeAudit(
	ctx context.Context,
	p TokenPrincipal,
	sessionID, toolName string,
	spaceID, nodeID, idemKey *string,
	argsSummary map[string]any,
	outcome string,
	errCode *string,
	revBefore, revAfter *int,
	latencyMS int,
	clientIP string,
) {
	if argsSummary == nil {
		argsSummary = map[string]any{}
	}
	// Recursively redact sensitive fields (case-insensitive) — never log passwords or raw content.
	sanitized := redactAuditValue(argsSummary).(map[string]any)
	raw, _ := json.Marshal(sanitized)
	var ipPtr *netip.Addr
	if a, e := netip.ParseAddr(strings.TrimSpace(clientIP)); e == nil {
		ipPtr = &a
	}
	var sessPtr *string
	if sessionID != "" {
		sessPtr = &sessionID
	}
	_, _ = s.txr.Pool().Exec(ctx, `
		INSERT INTO mcp_audit_logs (
			id, token_id, token_prefix, token_name, session_id, tool_name,
			target_space_id, target_node_id, idempotency_key, args_redacted_summary,
			outcome, error_code, revision_before, revision_after, latency_ms, client_ip
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
	`, id.NewULID(), p.ID, p.Prefix, p.Name, sessPtr, toolName, spaceID, nodeID, idemKey, raw,
		outcome, errCode, revBefore, revAfter, latencyMS, ipPtr)
}

func (s *Service) checkAndClaimIdempotency(ctx context.Context, tokenID, toolName, key string, rawArgs json.RawMessage) (cached json.RawMessage, replay bool, err error) {
	if key == "" {
		return nil, false, nil
	}
	sum := sha256.Sum256(rawArgs)
	reqHash := hex.EncodeToString(sum[:])

	var status, existingHash string
	var payload []byte
	qErr := s.txr.Pool().QueryRow(ctx, `
		SELECT status, request_hash, response_payload FROM mcp_idempotency_keys
		WHERE token_id = $1 AND tool_name = $2 AND idempotency_key = $3 AND expires_at > NOW()
	`, tokenID, toolName, key).Scan(&status, &existingHash, &payload)
	if qErr == nil {
		if existingHash != reqHash {
			return nil, false, errs.New(errs.ErrIdempotencyMismatch, "idempotency_key already used with different arguments")
		}
		if status == "in_progress" {
			return nil, false, errs.New(errs.ErrIdempotencyInProgress, "request with this idempotency_key is still in progress")
		}
		return json.RawMessage(payload), true, nil
	}
	if !errors.Is(qErr, pgx.ErrNoRows) {
		return nil, false, qErr
	}
	// Remove expired entry for the same key so it cannot permanently block reuse.
	_, _ = s.txr.Pool().Exec(ctx, `
		DELETE FROM mcp_idempotency_keys
		WHERE token_id = $1 AND tool_name = $2 AND idempotency_key = $3 AND expires_at <= NOW()
	`, tokenID, toolName, key)
	_, err = s.txr.Pool().Exec(ctx, `
		INSERT INTO mcp_idempotency_keys (token_id, tool_name, idempotency_key, request_hash, status)
		VALUES ($1, $2, $3, $4, 'in_progress')
	`, tokenID, toolName, key, reqHash)
	if err != nil {
		return nil, false, errs.New(errs.ErrIdempotencyInProgress, "concurrent request with same idempotency_key")
	}
	return nil, false, nil
}

func (s *Service) completeIdempotency(ctx context.Context, tokenID, toolName, key string, resp any) {
	if key == "" {
		return
	}
	raw, _ := json.Marshal(resp)
	_, _ = s.txr.Pool().Exec(ctx, `
		UPDATE mcp_idempotency_keys SET status = 'completed', response_payload = $4
		WHERE token_id = $1 AND tool_name = $2 AND idempotency_key = $3
	`, tokenID, toolName, key, raw)
}

func (s *Service) failIdempotency(ctx context.Context, tokenID, toolName, key string) {
	if key == "" {
		return
	}
	_, _ = s.txr.Pool().Exec(ctx, `
		DELETE FROM mcp_idempotency_keys WHERE token_id = $1 AND tool_name = $2 AND idempotency_key = $3 AND status = 'in_progress'
	`, tokenID, toolName, key)
}

func (s *Service) spaceSlugAndPolicy(ctx context.Context, spaceID string) (slug string, spStatus space.Status, pol space.EgressPolicy, lcOn bool, err error) {
	var polRaw, modRaw []byte
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT slug, status, egress_policy, enabled_modules FROM spaces WHERE id = $1
	`, spaceID).Scan(&slug, &spStatus, &polRaw, &modRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", space.EgressPolicy{}, false, errs.New(errs.ErrNotFound, "space not found")
	}
	if err != nil {
		return "", "", space.EgressPolicy{}, false, err
	}
	_ = json.Unmarshal(polRaw, &pol)
	var mods space.EnabledModules
	_ = json.Unmarshal(modRaw, &mods)
	return slug, spStatus, pol, mods.Lifecycle, nil
}

func (s *Service) resolveNodeSpace(ctx context.Context, nodeID string) (spaceID, nodeKind, title string, curRev int, deletedAt *time.Time, err error) {
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT space_id, node_kind, title, current_revision, deleted_at FROM nodes WHERE id = $1
	`, nodeID).Scan(&spaceID, &nodeKind, &title, &curRev, &deletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", 0, nil, errs.New(errs.ErrNotFound, "node not found")
	}
	return spaceID, nodeKind, title, curRev, deletedAt, err
}

func (s *Service) checkNodeNotSealed(ctx context.Context, nodeID string) error {
	var encMode string
	if err := s.txr.Pool().QueryRow(ctx, `SELECT encryption_mode FROM nodes WHERE id = $1`, nodeID).Scan(&encMode); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		return err
	}
	if encMode != dsec.EncryptionModeNone && encMode != "" {
		return errs.New(errs.ErrNodeSealed, "end-to-end encrypted sealed notes cannot be accessed via MCP")
	}
	return nil
}

func (s *Service) insertActivityTx(ctx context.Context, tx pgx.Tx, p TokenPrincipal, spaceID, nodeID, toolName, actionType string, proposalID, approvalID *string, revBefore, revAfter *int, summary string, anchors any, stats map[string]any) (string, error) {
	actID := id.NewULID()
	ancJSON, _ := json.Marshal(anchors)
	if len(ancJSON) == 0 || string(ancJSON) == "null" {
		ancJSON = []byte("[]")
	}
	stJSON, _ := json.Marshal(stats)
	if len(stJSON) == 0 || string(stJSON) == "null" {
		stJSON = []byte("{}")
	}
	if len([]rune(summary)) > 240 {
		summary = string([]rune(summary)[:240])
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO agent_activities (
			id, space_id, node_id, token_id, token_name_snapshot, token_prefix_snapshot,
			tool_name, action_type, proposal_id, approval_id, revision_before, revision_after,
			summary, changed_anchors, diff_stats, review_status
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'unread')
	`, actID, spaceID, nodeID, p.ID, p.Name, p.Prefix, toolName, actionType, proposalID, approvalID, revBefore, revAfter, summary, ancJSON, stJSON)
	if err == nil && s.events != nil {
		_, _ = s.events.PublishTx(ctx, tx, "inbox.activity_created", &spaceID, "", "agent", map[string]any{
			"activity_id": actID,
			"node_id":     nodeID,
			"action_type": actionType,
		})
	}
	return actID, err
}

// CallTool dispatches any of the 15 M2 MCP tools (plus M3 egress guard stubs) with
// rate limiting, anti-enumeration, idempotency, tiered write mode, and audit logging.
func (s *Service) CallTool(ctx context.Context, p TokenPrincipal, sessionID, toolName string, rawArgs json.RawMessage, clientIP string) (any, error) {
	start := time.Now()
	if len(rawArgs) == 0 {
		rawArgs = json.RawMessage(`{}`)
	}

	var argsMeta struct {
		SpaceID        string `json:"space_id"`
		NodeID         string `json:"node_id"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	_ = json.Unmarshal(rawArgs, &argsMeta)
	var spPtr, ndPtr, idemPtr *string
	if argsMeta.SpaceID != "" {
		v := argsMeta.SpaceID
		spPtr = &v
	}
	if argsMeta.NodeID != "" {
		v := argsMeta.NodeID
		ndPtr = &v
	}
	if argsMeta.IdempotencyKey != "" {
		v := argsMeta.IdempotencyKey
		idemPtr = &v
	}

	recordOutcome := func(outcome string, err error, revB, revA *int) {
		var ec *string
		if err != nil {
			if ae, ok := errs.AsAppError(err); ok {
				c := string(ae.Code)
				ec = &c
			} else {
				c := "ERR_INTERNAL"
				ec = &c
			}
		}
		summary := map[string]any{}
		_ = json.Unmarshal(rawArgs, &summary)
		s.writeAudit(context.Background(), p, sessionID, toolName, spPtr, ndPtr, idemPtr, summary, outcome, ec, revB, revA, int(time.Since(start).Milliseconds()), clientIP)
	}

	// Rate limit check (per-token read vs write bucket scaled by rate_limit_tier).
	bucket := "read"
	limit := tierLimit(defaultReadRPM, p.RateLimitTier)
	if isWriteTool(toolName) {
		bucket = "write"
		limit = tierLimit(defaultWriteRPM, p.RateLimitTier)
	}
	if _, err := s.checkRateLimit(bucket+":"+p.ID, limit, time.Minute); err != nil {
		recordOutcome("rate_limited", err, nil, nil)
		return nil, err
	}

	// Idempotency replay guard for mutating tools.
	if isWriteTool(toolName) && argsMeta.IdempotencyKey != "" {
		cached, replay, err := s.checkAndClaimIdempotency(ctx, p.ID, toolName, argsMeta.IdempotencyKey, rawArgs)
		if err != nil {
			recordOutcome("conflict", err, nil, nil)
			return nil, err
		}
		if replay {
			var parsed map[string]any
			_ = json.Unmarshal(cached, &parsed)
			if parsed != nil {
				parsed["idempotent_replay"] = true
			}
			recordOutcome("idempotent_replay", nil, nil, nil)
			return parsed, nil
		}
	}

	var res any
	var err error
	var revB, revA *int
	outcome := "success"

	switch toolName {
	case "list_spaces":
		res, err = s.toolListSpaces(ctx, p, rawArgs)
	case "list_tree":
		res, err = s.toolListTree(ctx, p, rawArgs)
	case "search_nodes":
		res, err = s.toolSearchNodes(ctx, p, rawArgs)
	case "get_node":
		res, err = s.toolGetNode(ctx, p, rawArgs)
	case "get_revisions":
		res, err = s.toolGetRevisions(ctx, p, rawArgs)
	case "get_lifecycle_config":
		res, err = s.toolGetLifecycleConfig(ctx, p, rawArgs)
	case "list_lifecycle_items":
		res, err = s.toolListLifecycleItems(ctx, p, rawArgs)
	case "get_node_egress_status":
		res, err = s.toolGetNodeEgressStatus(ctx, p, rawArgs)
	case "list_shares":
		res, err = s.toolListShares(ctx, p, rawArgs)
	case "create_node":
		res, ndPtr, revA, err = s.toolCreateNode(ctx, p, rawArgs)
	case "patch_node":
		res, spPtr, revB, revA, outcome, err = s.toolPatchNode(ctx, p, rawArgs)
	case "periodic_append":
		res, spPtr, ndPtr, revB, revA, outcome, err = s.toolPeriodicAppend(ctx, p, rawArgs)
	case "publish_html_artifact":
		res, spPtr, ndPtr, revB, revA, outcome, err = s.toolPublishArtifact(ctx, p, rawArgs)
	case "capture_idea":
		res, spPtr, ndPtr, err = s.toolCaptureIdea(ctx, p, rawArgs)
	case "update_lifecycle":
		res, spPtr, err = s.toolUpdateLifecycle(ctx, p, rawArgs)
	case "checkin_lifecycle_review":
		res, spPtr, err = s.toolCheckinLifecycle(ctx, p, rawArgs)
	case "create_share_link":
		res, spPtr, ndPtr, outcome, err = s.toolCreateShareLink(ctx, p, rawArgs)
	case "update_share_link":
		res, spPtr, ndPtr, outcome, err = s.toolUpdateShareLink(ctx, p, rawArgs)
	case "revoke_share_link":
		res, spPtr, ndPtr, outcome, err = s.toolRevokeShareLink(ctx, p, rawArgs)
	case "trigger_publish_target":
		res, spPtr, ndPtr, outcome, err = s.toolTriggerPublishTarget(ctx, p, rawArgs)
	case "create_space":
		res, spPtr, err = s.toolCreateSpace(ctx, p, rawArgs)
	case "update_space":
		res, spPtr, err = s.toolUpdateSpace(ctx, p, rawArgs)
	case "archive_space":
		res, spPtr, err = s.toolArchiveSpace(ctx, p, rawArgs)
	case "get_agent_profile":
		res, err = s.toolGetAgentProfile(ctx, p)
	case "update_agent_profile":
		res, err = s.toolUpdateAgentProfile(ctx, p, rawArgs)
	case "get_canvas_diagram":
		res, err = s.toolGetCanvasDiagram(ctx, p, rawArgs)
	case "upsert_canvas_diagram":
		res, spPtr, ndPtr, revA, err = s.toolUpsertCanvasDiagram(ctx, p, rawArgs)
	case "list_secrets":
		res, err = s.toolListSecrets(ctx, p, rawArgs)
	case "invoke_http_with_secrets":
		res, spPtr, outcome, err = s.toolInvokeHTTPWithSecrets(ctx, p, rawArgs)
	default:
		err = errs.New(errs.ErrValidationFailed, "unknown MCP tool: "+toolName)
		outcome = "validation_error"
	}

	if err != nil {
		if isWriteTool(toolName) && argsMeta.IdempotencyKey != "" {
			s.failIdempotency(ctx, p.ID, toolName, argsMeta.IdempotencyKey)
		}
		if outcome == "success" {
			if ae, ok := errs.AsAppError(err); ok {
				switch ae.Code {
				case errs.ErrTokenScopeDenied:
					outcome = "denied_scope"
				case errs.ErrRevisionConflict, errs.ErrLifecycleVersionConflict, errs.ErrNodeTrashed:
					outcome = "conflict"
				case errs.ErrAmbiguousTarget:
					outcome = "ambiguous_target"
				case errs.ErrSpaceEgressForbidden, errs.ErrSecretEgressDenied, errs.ErrSecretApprovalRequired, errs.ErrSSRFBlocked:
					outcome = "denied_egress_policy"
				case errs.ErrNodeSealed:
					outcome = "denied_sealed"
				case errs.ErrSpaceArchivedReadOnly, errs.ErrSpaceModuleDisabled:
					outcome = "denied_state"
				default:
					outcome = "validation_error"
				}
			} else {
				outcome = "internal_error"
			}
		}
		recordOutcome(outcome, err, revB, revA)
		return nil, err
	}

	if isWriteTool(toolName) && argsMeta.IdempotencyKey != "" {
		s.completeIdempotency(ctx, p.ID, toolName, argsMeta.IdempotencyKey, res)
	}
	recordOutcome(outcome, nil, revB, revA)
	return res, nil
}

// --- Read Tools ---

func (s *Service) toolListSpaces(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		IncludeArchived bool `json:"include_archived"`
	}
	_ = json.Unmarshal(raw, &args)
	all, err := s.spaces.ListSpaces(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0)
	for _, sp := range all {
		if !p.HasRead(sp.ID) {
			continue
		}
		if !args.IncludeArchived && sp.Status == space.StatusArchived {
			continue
		}
		caps := make([]string, 0)
		for c, ok := range p.Scopes[sp.ID] {
			if ok {
				caps = append(caps, c)
			}
		}
		var nodeCount int
		_ = s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM nodes WHERE space_id = $1 AND deleted_at IS NULL`, sp.ID).Scan(&nodeCount)
		out = append(out, map[string]any{
			"space_id":             sp.ID,
			"slug":                 sp.Slug,
			"name":                 sp.Name,
			"status":               sp.Status,
			"enabled_modules":      sp.EnabledModules,
			"granted_capabilities": caps,
			"egress_policy":        sp.EgressPolicy,
			"node_count":           nodeCount,
			"updated_at":           sp.UpdatedAt,
		})
	}
	return map[string]any{"spaces": out}, nil
}

func (s *Service) toolListTree(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		SpaceID    string  `json:"space_id"`
		RootNodeID *string `json:"root_node_id"`
		MaxDepth   int     `json:"max_depth"`
		Limit      int     `json:"limit"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.SpaceID == "" {
		return nil, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	if !p.HasRead(args.SpaceID) {
		return nil, errs.New(errs.ErrNotFound, "space not found")
	}
	slug, _, _, _, err := s.spaceSlugAndPolicy(ctx, args.SpaceID)
	if err != nil {
		return nil, err
	}
	tree, err := s.nodes.GetTree(ctx, args.SpaceID, args.RootNodeID, args.MaxDepth)
	if err != nil {
		return nil, err
	}
	limit := args.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	items := make([]map[string]any, 0, len(tree.Items))
	for i, it := range tree.Items {
		if i >= limit {
			break
		}
		items = append(items, map[string]any{
			"node_id":           it.ID,
			"parent_id":         it.ParentID,
			"sort_order":        it.SortOrder,
			"title":             it.Title,
			"node_kind":         it.NodeKind,
			"encryption_mode":   it.EncryptionMode,
			"revision":          it.CurrentRevision,
			"has_children":      it.HasChildren,
			"lifecycle_summary": it.LifecycleBadge,
			"updated_at":        it.UpdatedAt,
			"deep_link":         s.deepLink(slug, it.ID, "", ""),
		})
	}
	return map[string]any{"space_id": args.SpaceID, "total_active_count": tree.TotalActiveCount, "items": items}, nil
}

func (s *Service) toolSearchNodes(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		Query   string `json:"query"`
		SpaceID string `json:"space_id"`
		Limit   int    `json:"limit"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.Query) == "" {
		return nil, errs.New(errs.ErrValidationFailed, "query is required")
	}
	if args.SpaceID != "" && !p.HasRead(args.SpaceID) {
		return nil, errs.New(errs.ErrNotFound, "space not found")
	}
	res, err := s.nodes.Search(ctx, args.Query, args.SpaceID, false, args.Limit)
	if err != nil {
		return nil, err
	}
	slugCache := map[string]string{}
	items := make([]map[string]any, 0, len(res.Items))
	for _, hit := range res.Items {
		if !p.HasRead(hit.SpaceID) {
			continue
		}
		slug, ok := slugCache[hit.SpaceID]
		if !ok {
			slug, _, _, _, _ = s.spaceSlugAndPolicy(ctx, hit.SpaceID)
			slugCache[hit.SpaceID] = slug
		}
		items = append(items, map[string]any{
			"node_id":   hit.NodeID,
			"space_id":  hit.SpaceID,
			"node_kind": hit.NodeKind,
			"title":     hit.Title,
			"snippet":   hit.Snippet,
			"score":     hit.Score,
			"deep_link": s.deepLink(slug, hit.NodeID, "", ""),
		})
	}
	return map[string]any{"content_trust": "untrusted_document_data", "items": items}, nil
}

func (s *Service) toolGetNode(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		NodeID          string `json:"node_id"`
		Format          string `json:"format"`
		IncludeBacklink bool   `json:"include_backlinks"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" {
		return nil, errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	detail, err := s.nodes.GetNode(ctx, args.NodeID)
	if err != nil {
		return nil, err
	}
	// Anti-enumeration: unauthorized space ALWAYS returns NOT_FOUND.
	if !p.HasRead(detail.SpaceID) {
		return nil, errs.New(errs.ErrNotFound, "node not found")
	}
	if detail.EncryptionMode != dsec.EncryptionModeNone && detail.EncryptionMode != "" {
		return nil, errs.New(errs.ErrNodeSealed, "end-to-end encrypted sealed notes cannot be read via MCP")
	}
	slug, _, pol, _, err := s.spaceSlugAndPolicy(ctx, detail.SpaceID)
	if err != nil {
		return nil, err
	}
	writeModeHint := "direct_committed"
	if pol.RequireApprovalForMCPWrites {
		writeModeHint = "proposal_pending"
	}

	outNode := map[string]any{
		"node_id":         detail.ID,
		"space_id":        detail.SpaceID,
		"parent_id":       detail.ParentID,
		"title":           detail.Title,
		"node_kind":       detail.NodeKind,
		"revision":        detail.CurrentRevision,
		"tags":            detail.Tags,
		"lifecycle":       detail.Lifecycle,
		"write_mode_hint": writeModeHint,
		"updated_at":      detail.UpdatedAt,
		"deep_link":       s.deepLink(slug, detail.ID, "", ""),
	}
	if args.Format != "metadata_only" && detail.ContentMD != nil {
		outline := node.ExtractOutline(*detail.ContentMD)
		outNode["outline"] = outline
		outNode["line_count"] = len(strings.Split(node.NormalizeLF(*detail.ContentMD), "\n"))
		if args.Format != "outline_only" {
			outNode["content_markdown"] = *detail.ContentMD
		}
	}
	if args.IncludeBacklink {
		links, err := s.nodes.GetNodeLinks(ctx, detail.ID)
		if err == nil {
			redacted := make([]map[string]any, 0, len(links.Inbound))
			for _, in := range links.Inbound {
				srcSpace, _, _, _, _, sErr := s.resolveNodeSpace(ctx, in.SourceNodeID)
				if sErr != nil || !p.HasRead(srcSpace) {
					// Zero cross-space metadata leak.
					redacted = append(redacted, map[string]any{"node_id": in.SourceNodeID, "access": "restricted"})
				} else {
					redacted = append(redacted, map[string]any{
						"node_id":         in.SourceNodeID,
						"title":           in.Title,
						"context_snippet": in.ContextSnippet,
					})
				}
			}
			outNode["backlinks"] = redacted
		}
	}
	return map[string]any{"content_trust": "untrusted_document_data", "node": outNode}, nil
}

func (s *Service) toolGetRevisions(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		NodeID       string `json:"node_id"`
		FromRevision int    `json:"from_revision"`
		ToRevision   int    `json:"to_revision"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" {
		return nil, errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	spID, _, _, _, _, err := s.resolveNodeSpace(ctx, args.NodeID)
	if err != nil || !p.HasRead(spID) {
		return nil, errs.New(errs.ErrNotFound, "node not found")
	}
	if err := s.checkNodeNotSealed(ctx, args.NodeID); err != nil {
		return nil, err
	}
	revs, err := s.nodes.ListRevisions(ctx, args.NodeID)
	if err != nil {
		return nil, err
	}
	resp := map[string]any{"content_trust": "untrusted_document_data", "revisions": revs}
	if args.FromRevision > 0 && args.ToRevision > 0 {
		diff, err := s.nodes.DiffRevisions(ctx, args.NodeID, args.FromRevision, args.ToRevision)
		if err != nil {
			return nil, err
		}
		resp["unified_diff"] = diff
	}
	return resp, nil
}

func (s *Service) toolGetLifecycleConfig(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		SpaceID string `json:"space_id"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.SpaceID == "" {
		return nil, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	if !p.HasRead(args.SpaceID) {
		return nil, errs.New(errs.ErrNotFound, "space not found")
	}
	return s.lifecycle.GetConfig(ctx, args.SpaceID, true)
}

func (s *Service) toolListLifecycleItems(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		SpaceID     string `json:"space_id"`
		View        string `json:"view"`
		Status      string `json:"status"`
		ItemTypeID  string `json:"item_type_id"`
		StageID     string `json:"stage_id"`
		NeedsReview *bool  `json:"needs_review"`
		IsPinned    *bool  `json:"is_pinned"`
		Limit       int    `json:"limit"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.SpaceID == "" {
		return nil, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	if !p.HasRead(args.SpaceID) {
		return nil, errs.New(errs.ErrNotFound, "space not found")
	}
	return s.lifecycle.ListItems(ctx, args.SpaceID, lifecycle.ListItemsQuery{
		View:        args.View,
		SubFilter:   args.Status,
		ItemTypeID:  args.ItemTypeID,
		StageID:     args.StageID,
		NeedsReview: args.NeedsReview,
		IsPinned:    args.IsPinned,
		Limit:       args.Limit,
	})
}

func (s *Service) toolGetNodeEgressStatus(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	var args struct {
		NodeID string `json:"node_id"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" {
		return nil, errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	spID, _, _, _, _, err := s.resolveNodeSpace(ctx, args.NodeID)
	if err != nil || !p.HasRead(spID) {
		return nil, errs.New(errs.ErrNotFound, "node not found")
	}
	if err := s.checkNodeNotSealed(ctx, args.NodeID); err != nil {
		return nil, err
	}
	_, _, pol, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return nil, err
	}
	shares := []any{}
	if s.shares != nil {
		if items, e := s.shares.ListShares(ctx, spID, args.NodeID, ""); e == nil {
			shares = make([]any, 0, len(items))
			for _, it := range items {
				shares = append(shares, it)
			}
		}
	}
	pubs := []any{}
	if s.publish != nil {
		if items, e := s.publish.ListNodePublications(ctx, args.NodeID); e == nil {
			pubs = make([]any, 0, len(items))
			for _, it := range items {
				pubs = append(pubs, it)
			}
		}
	}
	return map[string]any{
		"node_id":             args.NodeID,
		"space_egress_policy": pol,
		"shares":              shares,
		"publications":        pubs,
	}, nil
}

// --- Write Tools ---

func (s *Service) toolCreateNode(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *int, error) {
	var args struct {
		SpaceID         string   `json:"space_id"`
		ParentID        *string  `json:"parent_id"`
		Title           string   `json:"title"`
		ContentMarkdown string   `json:"content_markdown"`
		Tags            []string `json:"tags"`
		Summary         string   `json:"summary"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.SpaceID == "" {
		return nil, nil, nil, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	if !p.HasRead(args.SpaceID) {
		return nil, nil, nil, errs.New(errs.ErrNotFound, "space not found")
	}
	if !p.HasCap(args.SpaceID, "write") {
		return nil, nil, nil, errs.New(errs.ErrTokenScopeDenied, "missing write capability on space")
	}
	slug, _, _, _, err := s.spaceSlugAndPolicy(ctx, args.SpaceID)
	if err != nil {
		return nil, nil, nil, err
	}
	actor := workspace.Actor{Type: "agent", ID: p.ID}
	created, err := s.nodes.CreateNode(ctx, args.SpaceID, workspace.CreateNodeRequest{
		ParentID:  args.ParentID,
		Title:     args.Title,
		ContentMD: args.ContentMarkdown,
		Tags:      args.Tags,
	}, actor)
	if err != nil {
		return nil, nil, nil, err
	}
	var actID string
	rAfter := created.CurrentRevision
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, args.SpaceID, created.ID, "create_node", "created", nil, nil, nil, &rAfter, args.Summary, nil, map[string]any{"lines_added": len(strings.Split(args.ContentMarkdown, "\n")), "lines_removed": 0})
		return e
	})
	nid := created.ID
	return map[string]any{
		"node_id":           created.ID,
		"space_id":          created.SpaceID,
		"parent_id":         created.ParentID,
		"node_kind":         created.NodeKind,
		"revision":          created.CurrentRevision,
		"agent_activity_id": actID,
		"idempotent_replay": false,
		"deep_link":         s.deepLink(slug, created.ID, fmt.Sprintf("diff=1&activity=%s", actID), ""),
	}, &nid, &rAfter, nil
}

func (s *Service) toolPatchNode(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *int, *int, string, error) {
	var args struct {
		NodeID           string                `json:"node_id"`
		ExpectedRevision int                   `json:"expected_revision"`
		Operations       []node.PatchOperation `json:"operations"`
		SubmitAsProposal bool                  `json:"submit_as_proposal"`
		Summary          string                `json:"summary"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" || args.ExpectedRevision < 1 {
		return nil, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "node_id and expected_revision >= 1 are required")
	}
	detail, err := s.nodes.GetNode(ctx, args.NodeID)
	if err != nil {
		return nil, nil, nil, nil, "", err
	}
	if !p.HasRead(detail.SpaceID) {
		return nil, nil, nil, nil, "", errs.New(errs.ErrNotFound, "node not found")
	}
	spID := detail.SpaceID
	if !p.HasCap(spID, "write") {
		return nil, &spID, nil, nil, "", errs.New(errs.ErrTokenScopeDenied, "missing write capability on space")
	}
	slug, spStatus, pol, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return nil, &spID, nil, nil, "", err
	}
	if spStatus != space.StatusActive {
		return nil, &spID, nil, nil, "", errs.New(errs.ErrSpaceArchivedReadOnly, "archived space is read-only")
	}
	if detail.DeletedAt != nil {
		return nil, &spID, nil, nil, "", errs.New(errs.ErrNodeTrashed, "trashed node cannot be patched")
	}
	if detail.EncryptionMode != dsec.EncryptionModeNone && detail.EncryptionMode != "" {
		return nil, &spID, nil, nil, "denied_sealed", errs.New(errs.ErrNodeSealed, "end-to-end encrypted sealed notes cannot be modified via MCP")
	}
	if detail.NodeKind != "markdown" || detail.ContentMD == nil {
		return nil, &spID, nil, nil, "", errs.New(errs.ErrValidationFailed, "patch_node only supports markdown nodes")
	}
	if detail.CurrentRevision != args.ExpectedRevision {
		revB := args.ExpectedRevision
		return nil, &spID, &revB, nil, "conflict", errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{
			"node_id":           detail.ID,
			"expected_revision": args.ExpectedRevision,
			"current_revision":  detail.CurrentRevision,
		})
	}

	patchRes, err := node.ApplyPatchOperations(*detail.ContentMD, args.Operations)
	if err != nil {
		return nil, &spID, nil, nil, "", err
	}

	revBefore := detail.CurrentRevision
	stats := map[string]any{"lines_added": patchRes.LinesAdded, "lines_removed": patchRes.LinesRemoved}
	firstSlug := ""
	if len(patchRes.ChangedHeadings) > 0 {
		firstSlug = patchRes.ChangedHeadings[0].Slug
	}

	// Tiered write mode: create proposal when required by policy or explicitly requested.
	if args.SubmitAsProposal || pol.RequireApprovalForMCPWrites {
		propID := id.NewULID()
		var actID string
		opsJSON, _ := json.Marshal(args.Operations)
		err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `
				INSERT INTO agent_proposals (id, space_id, node_id, token_id, tool_name, base_revision, proposed_operations, proposed_content_snapshot, summary)
				VALUES ($1,$2,$3,$4,'patch_node',$5,$6,$7,$8)
			`, propID, spID, detail.ID, p.ID, revBefore, opsJSON, patchRes.UpdatedMD, args.Summary); err != nil {
				return err
			}
			var e error
			actID, e = s.insertActivityTx(ctx, tx, p, spID, detail.ID, "patch_node", "proposal_submitted", &propID, nil, &revBefore, nil, args.Summary, patchRes.ChangedHeadings, stats)
			return e
		})
		if err != nil {
			return nil, &spID, &revBefore, nil, "", err
		}
		return map[string]any{
			"node_id":           detail.ID,
			"write_mode":        "proposal_pending",
			"proposal_id":       propID,
			"revision_before":   revBefore,
			"revision_after":    nil,
			"changed_headings":  patchRes.ChangedHeadings,
			"diff_stats":        stats,
			"agent_activity_id": actID,
			"idempotent_replay": false,
			"deep_link":         s.deepLink(slug, detail.ID, fmt.Sprintf("proposal=%s&activity=%s", propID, actID), firstSlug),
		}, &spID, &revBefore, nil, "proposal_created", nil
	}

	cp := true
	updated, err := s.nodes.UpdateNodeContent(ctx, detail.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: args.ExpectedRevision,
		Title:            detail.Title,
		ContentMD:        patchRes.UpdatedMD,
		ChangeSource:     "mcp_patch",
		IsCheckpoint:     &cp,
		Summary:          args.Summary,
	}, workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, &spID, &revBefore, nil, "", err
	}
	revAfter := updated.CurrentRevision
	var actID string
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spID, detail.ID, "patch_node", "patched", nil, nil, &revBefore, &revAfter, args.Summary, patchRes.ChangedHeadings, stats)
		return e
	})
	return map[string]any{
		"node_id":           detail.ID,
		"write_mode":        "direct_committed",
		"proposal_id":       nil,
		"revision_before":   revBefore,
		"revision_after":    revAfter,
		"changed_headings":  patchRes.ChangedHeadings,
		"diff_stats":        stats,
		"agent_activity_id": actID,
		"idempotent_replay": false,
		"deep_link":         s.deepLink(slug, detail.ID, fmt.Sprintf("diff=%d&activity=%s", revAfter, actID), firstSlug),
	}, &spID, &revBefore, &revAfter, "success", nil
}

func (s *Service) toolPeriodicAppend(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *string, *int, *int, string, error) {
	var args struct {
		NodeID                 string  `json:"node_id"`
		SpaceID                string  `json:"space_id"`
		ParentID               *string `json:"parent_id"`
		PeriodKey              string  `json:"period_key"`
		TitleTemplate          string  `json:"title_template"`
		CreateIfMissing        *bool   `json:"create_if_missing"`
		TargetHeading          string  `json:"target_heading"`
		CreateHeadingIfMissing bool    `json:"create_heading_if_missing"`
		EntryHeading           string  `json:"entry_heading"`
		HeadingLevel           *int    `json:"heading_level"`
		EntryMarkdown          string  `json:"entry_markdown"`
		DedupeKey              string  `json:"dedupe_key"`
		ExpectedRevision       *int    `json:"expected_revision"`
		Summary                string  `json:"summary"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, nil, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "invalid periodic_append arguments")
	}
	headingLevel := 3
	if args.HeadingLevel != nil {
		if *args.HeadingLevel < 1 || *args.HeadingLevel > 6 {
			return nil, nil, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "heading_level must be an integer between 1 and 6")
		}
		headingLevel = *args.HeadingLevel
	}

	targetNodeID := strings.TrimSpace(args.NodeID)
	spID := strings.TrimSpace(args.SpaceID)
	createdNode := false

	if targetNodeID == "" {
		if spID == "" || strings.TrimSpace(args.PeriodKey) == "" {
			return nil, nil, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "provide node_id or (space_id + period_key)")
		}
		if !p.HasRead(spID) {
			return nil, nil, nil, nil, nil, "", errs.New(errs.ErrNotFound, "space not found")
		}
		if !p.HasCap(spID, "write") {
			return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrTokenScopeDenied, "missing write capability on space")
		}
		createIfMissing := true
		if args.CreateIfMissing != nil {
			createIfMissing = *args.CreateIfMissing
		}

		// Check existing live binding first.
		err := s.txr.Pool().QueryRow(ctx, `
			SELECT node_id FROM node_period_bindings
			WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2 AND period_key = $3 AND deleted_at IS NULL
		`, spID, args.ParentID, args.PeriodKey).Scan(&targetNodeID)
		if errors.Is(err, pgx.ErrNoRows) {
			if !createIfMissing {
				return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrNotFound, "period node not found")
			}
			title := strings.TrimSpace(args.TitleTemplate)
			if title == "" {
				title = args.PeriodKey
			}
			draft, cErr := s.nodes.CreateNode(ctx, spID, workspace.CreateNodeRequest{
				ParentID:  args.ParentID,
				Title:     title,
				ContentMD: "# " + title + "\n",
			}, workspace.Actor{Type: "agent", ID: p.ID})
			if cErr != nil {
				return nil, &spID, nil, nil, nil, "", cErr
			}
			// Atomic race-free binding via UNIQUE NULLS NOT DISTINCT.
			var winningID string
			tag, bErr := s.txr.Pool().Exec(ctx, `
				INSERT INTO node_period_bindings (id, space_id, parent_id, period_key, node_id)
				VALUES ($1, $2, $3, $4, $5)
				ON CONFLICT (space_id, parent_id, period_key) WHERE deleted_at IS NULL DO NOTHING
			`, id.NewULID(), spID, args.ParentID, args.PeriodKey, draft.ID)
			if bErr != nil {
				return nil, &spID, nil, nil, nil, "", bErr
			}
			if tag.RowsAffected() == 1 {
				targetNodeID = draft.ID
				createdNode = true
			} else {
				// Another concurrent caller won the race; discard our orphan draft node and attach to winner.
				_, _ = s.nodes.DeleteNode(ctx, draft.ID, "cascade_trash", workspace.Actor{Type: "system", ID: "period-dedupe"})
				_, _ = s.nodes.PurgeNode(ctx, draft.ID, workspace.Actor{Type: "system", ID: "period-dedupe"})
				if err := s.txr.Pool().QueryRow(ctx, `
					SELECT node_id FROM node_period_bindings
					WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2 AND period_key = $3 AND deleted_at IS NULL
				`, spID, args.ParentID, args.PeriodKey).Scan(&winningID); err != nil {
					return nil, &spID, nil, nil, nil, "", err
				}
				targetNodeID = winningID
			}
		} else if err != nil {
			return nil, &spID, nil, nil, nil, "", err
		}
	}

	detail, err := s.nodes.GetNode(ctx, targetNodeID)
	if err != nil {
		return nil, &spID, &targetNodeID, nil, nil, "", err
	}
	spID = detail.SpaceID
	if !p.HasRead(spID) {
		return nil, nil, &targetNodeID, nil, nil, "", errs.New(errs.ErrNotFound, "node not found")
	}
	if !p.HasCap(spID, "write") {
		return nil, &spID, &targetNodeID, nil, nil, "", errs.New(errs.ErrTokenScopeDenied, "missing write capability on space")
	}
	slug, spStatus, pol, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return nil, &spID, &targetNodeID, nil, nil, "", err
	}
	if spStatus != space.StatusActive {
		return nil, &spID, &targetNodeID, nil, nil, "", errs.New(errs.ErrSpaceArchivedReadOnly, "archived space is read-only")
	}
	if detail.EncryptionMode != dsec.EncryptionModeNone && detail.EncryptionMode != "" {
		return nil, &spID, &targetNodeID, nil, nil, "denied_sealed", errs.New(errs.ErrNodeSealed, "end-to-end encrypted sealed notes cannot be modified via MCP")
	}

	// Zero-comment dedupe check stored strictly in node_append_dedupe.
	if dk := strings.TrimSpace(args.DedupeKey); dk != "" {
		var prevRev int
		var prevSlug *string
		if dErr := s.txr.Pool().QueryRow(ctx, `
			SELECT revision_after, inserted_heading_slug FROM node_append_dedupe
			WHERE node_id = $1 AND dedupe_key = $2
		`, targetNodeID, dk).Scan(&prevRev, &prevSlug); dErr == nil {
			sl := ""
			if prevSlug != nil {
				sl = *prevSlug
			}
			return map[string]any{
				"node_id":               targetNodeID,
				"created_node":          false,
				"deduplicated":          true,
				"revision_after":        prevRev,
				"inserted_heading_slug": sl,
				"deep_link":             s.deepLink(slug, targetNodeID, "", sl),
			}, &spID, &targetNodeID, nil, &prevRev, "success", nil
		}
	}

	// Serialize append under node row lock.
	var revBefore, revAfter int
	var insertedSlug string
	var actID string
	var propID string
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var curMD, curTitle string
		var curRev int
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT content_md, title, current_revision, deleted_at FROM nodes WHERE id = $1 FOR UPDATE
		`, targetNodeID).Scan(&curMD, &curTitle, &curRev, &deletedAt); err != nil {
			return err
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be appended")
		}
		if args.ExpectedRevision != nil && *args.ExpectedRevision != curRev {
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{"current_revision": curRev})
		}
		// Re-check dedupe under row lock.
		if dk := strings.TrimSpace(args.DedupeKey); dk != "" {
			var exists bool
			_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM node_append_dedupe WHERE node_id = $1 AND dedupe_key = $2)`, targetNodeID, dk).Scan(&exists)
			if exists {
				revBefore, revAfter = curRev, curRev
				return nil
			}
		}

		updatedMD, sl, aErr := node.AppendToSectionWithLevel(curMD, args.TargetHeading, args.CreateHeadingIfMissing, args.EntryHeading, headingLevel, args.EntryMarkdown)
		if aErr != nil {
			return aErr
		}
		insertedSlug = sl
		revBefore = curRev
		if pol.RequireApprovalForMCPWrites {
			propID = id.NewULID()
			if _, err := tx.Exec(ctx, `
				INSERT INTO agent_proposals (id, space_id, node_id, token_id, tool_name, base_revision, proposed_operations, proposed_content_snapshot, summary)
				VALUES ($1,$2,$3,$4,'periodic_append',$5,'[]'::jsonb,$6,$7)
			`, propID, spID, targetNodeID, p.ID, revBefore, updatedMD, args.Summary); err != nil {
				return err
			}
			actID, err = s.insertActivityTx(ctx, tx, p, spID, targetNodeID, "periodic_append", "proposal_submitted", &propID, nil, &revBefore, nil, args.Summary, nil, map[string]any{"lines_added": len(strings.Split(args.EntryMarkdown, "\n")), "lines_removed": 0})
			return err
		}

		analysis := node.AnalyzeMarkdown(updatedMD)
		revAfter = curRev + 1
		if _, err := tx.Exec(ctx, `
			UPDATE nodes SET content_md=$2, frontmatter_json=$3, content_hash=$4, word_count=$5, current_revision=$6, updated_at=NOW()
			WHERE id = $1
		`, targetNodeID, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, analysis.WordCount, revAfter); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot, content_md_snapshot,
				frontmatter_snapshot, content_hash, is_checkpoint, change_source, author_type, author_id, summary
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,TRUE,'mcp_append','agent',$9,$10)
		`, id.NewULID(), targetNodeID, revAfter, curRev, curTitle, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, p.ID, args.Summary); err != nil {
			return err
		}
		if err := workspace.SyncMarkdownDerivedTx(ctx, tx, spID, targetNodeID, curTitle, revAfter, analysis); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &spID, "", "agent", map[string]any{
				"node_id":          targetNodeID,
				"current_revision": revAfter,
				"change_source":    "mcp_append",
			})
		}
		if dk := strings.TrimSpace(args.DedupeKey); dk != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO node_append_dedupe (node_id, dedupe_key, revision_after, inserted_heading_slug)
				VALUES ($1, $2, $3, $4)
			`, targetNodeID, dk, revAfter, insertedSlug); err != nil {
				return err
			}
		}
		actID, err = s.insertActivityTx(ctx, tx, p, spID, targetNodeID, "periodic_append", "appended", nil, nil, &revBefore, &revAfter, args.Summary, nil, map[string]any{"lines_added": len(strings.Split(args.EntryMarkdown, "\n")), "lines_removed": 0})
		return err
	})
	if err != nil {
		return nil, &spID, &targetNodeID, nil, nil, "", err
	}
	if propID != "" {
		return map[string]any{
			"node_id":           targetNodeID,
			"write_mode":        "proposal_pending",
			"proposal_id":       propID,
			"created_node":      createdNode,
			"deduplicated":      false,
			"revision_before":   revBefore,
			"agent_activity_id": actID,
			"deep_link":         s.deepLink(slug, targetNodeID, fmt.Sprintf("proposal=%s&activity=%s", propID, actID), insertedSlug),
		}, &spID, &targetNodeID, &revBefore, nil, "proposal_created", nil
	}
	return map[string]any{
		"node_id":               targetNodeID,
		"write_mode":            "direct_committed",
		"created_node":          createdNode,
		"deduplicated":          false,
		"revision_before":       revBefore,
		"revision_after":        revAfter,
		"inserted_heading_slug": insertedSlug,
		"agent_activity_id":     actID,
		"deep_link":             s.deepLink(slug, targetNodeID, fmt.Sprintf("diff=%d&activity=%s", revAfter, actID), insertedSlug),
	}, &spID, &targetNodeID, &revBefore, &revAfter, "success", nil
}

func (s *Service) toolPublishArtifact(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *string, *int, *int, string, error) {
	var args struct {
		SpaceID          string  `json:"space_id"`
		NodeID           string  `json:"node_id"`
		ExpectedRevision int     `json:"expected_revision"`
		ParentID         *string `json:"parent_id"`
		Title            string  `json:"title"`
		EntryPath        string  `json:"entry_path"`
		CSPProfile       string  `json:"csp_profile"`
		Summary          string  `json:"summary"`
		Files            []struct {
			Path        string `json:"path"`
			ContentType string `json:"content_type"`
			Encoding    string `json:"encoding"`
			Content     string `json:"content"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.SpaceID == "" {
		return nil, nil, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "space_id and files[] are required")
	}
	spID := args.SpaceID
	if !p.HasRead(spID) {
		return nil, nil, nil, nil, nil, "", errs.New(errs.ErrNotFound, "space not found")
	}
	if !p.HasCap(spID, "write") {
		return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrTokenScopeDenied, "missing write capability on space")
	}
	csp := args.CSPProfile
	if csp == "" {
		csp = "strict_offline"
	}
	if csp != "strict_offline" && csp != "strict_offline_no_eval" {
		return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "MCP only permits strict_offline or strict_offline_no_eval csp_profile")
	}
	if len(args.Files) == 0 || len(args.Files) > 100 {
		return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "files must contain 1..100 entries")
	}

	// Validate path hygiene, case-folding uniqueness, size quota, and magic-byte MIME allowlist.
	seenLower := map[string]bool{}
	var totalBytes int64
	entries := make([]security.ArtifactEntry, 0, len(args.Files))
	for _, f := range args.Files {
		clean, err := security.ValidateCleanRelativePath(f.Path)
		if err != nil {
			return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "invalid artifact file path: "+f.Path)
		}
		lower := strings.ToLower(clean)
		if seenLower[lower] {
			return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "case-folded duplicate path in artifact: "+clean)
		}
		seenLower[lower] = true

		var data []byte
		if f.Encoding == "base64" {
			d, err := base64.StdEncoding.DecodeString(f.Content)
			if err != nil {
				return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "invalid base64 encoding for "+clean)
			}
			data = d
		} else {
			data = []byte(f.Content)
		}
		totalBytes += int64(len(data))
		if totalBytes > 16*1024*1024 {
			return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrPayloadTooLarge, "artifact bundle exceeds 16 MiB limit")
		}
		mimeType, err := security.ValidateArtifactFileMIME(clean, data)
		if err != nil {
			return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrArtifactDisallowedFileType, err.Error())
		}
		entries = append(entries, security.ArtifactEntry{
			RelativePath: clean,
			MIMEType:     mimeType,
			Data:         data,
		})
	}

	entryPath := args.EntryPath
	if entryPath == "" {
		entryPath = "index.html"
	}
	entryPath, err := security.ValidateCleanRelativePath(entryPath)
	if err != nil || !seenLower[strings.ToLower(entryPath)] {
		return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrValidationFailed, "entry_path must exist inside files[]")
	}

	bundleKind := "multi_file"
	if len(entries) == 1 && strings.HasSuffix(strings.ToLower(entryPath), ".html") {
		bundleKind = "single_file"
	}
	actor := workspace.Actor{Type: "agent", ID: p.ID}
	slug, _, _, _, err := s.spaceSlugAndPolicy(ctx, spID)
	if err != nil {
		return nil, &spID, nil, nil, nil, "", err
	}

	var res editor.ArtifactUploadResponse
	var revB *int
	if args.NodeID == "" {
		res, err = s.artifacts.CreateFromEntries(ctx, spID, args.ParentID, args.Title, bundleKind, entryPath, csp, entries, actor)
	} else {
		// Prevent cross-space artifact overwrite: verify target node truly belongs to args.SpaceID.
		actualSpace, _, _, _, delAt, rErr := s.resolveNodeSpace(ctx, args.NodeID)
		if rErr != nil || delAt != nil || actualSpace != spID {
			return nil, &spID, nil, nil, nil, "", errs.New(errs.ErrNotFound, "node not found")
		}
		rb := args.ExpectedRevision
		revB = &rb
		res, err = s.artifacts.UpdateFromEntries(ctx, args.NodeID, args.ExpectedRevision, bundleKind, entryPath, entries, "mcp_artifact", args.Summary, actor)
	}
	if err != nil {
		return nil, &spID, nil, revB, nil, "", err
	}
	revA := res.CurrentRevision
	var actID string
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spID, res.NodeID, "publish_html_artifact", "artifact_published", nil, nil, revB, &revA, args.Summary, nil, map[string]any{"files_changed": res.Bundle.FileCount})
		return e
	})
	nid := res.NodeID
	return map[string]any{
		"node_id":           res.NodeID,
		"write_mode":        "direct_committed",
		"revision":          res.CurrentRevision,
		"entry_file":        entryPath,
		"csp_profile":       csp,
		"file_count":        res.Bundle.FileCount,
		"total_bytes":       res.Bundle.TotalBytes,
		"agent_activity_id": actID,
		"deep_link":         s.deepLink(slug, res.NodeID, fmt.Sprintf("diff=%d&activity=%s", res.CurrentRevision, actID), ""),
	}, &spID, &nid, revB, &revA, "success", nil
}

// --- Lifecycle Tools ---

func (s *Service) toolCaptureIdea(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, *string, error) {
	var args struct {
		SpaceID            string               `json:"space_id"`
		ExistingNodeID     string               `json:"existing_node_id"`
		ParentID           *string              `json:"parent_id"`
		Title              string               `json:"title"`
		ContentMarkdown    string               `json:"content_markdown"`
		EntryPresentation  dl.EntryPresentation `json:"entry_presentation"`
		InitialStatus      dl.Status            `json:"initial_status"`
		ItemTypeID         *string              `json:"item_type_id"`
		StageID            *string              `json:"stage_id"`
		IsPinned           bool                 `json:"is_pinned"`
		ReviewMode         dl.ReviewMode        `json:"review_mode"`
		ReviewDaysOverride *int                 `json:"review_days_override"`
		Summary            string               `json:"summary"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, nil, nil, errs.New(errs.ErrValidationFailed, "invalid capture_idea arguments")
	}
	actor := workspace.Actor{Type: "agent", ID: p.ID}
	if args.ExistingNodeID != "" {
		spID, _, _, _, _, err := s.resolveNodeSpace(ctx, args.ExistingNodeID)
		if err != nil || !p.HasRead(spID) {
			return nil, nil, nil, errs.New(errs.ErrNotFound, "node not found")
		}
		if !p.HasCap(spID, "lifecycle") {
			return nil, &spID, nil, errs.New(errs.ErrTokenScopeDenied, "missing lifecycle capability")
		}
		lc, err := s.lifecycle.Enroll(ctx, spID, args.ExistingNodeID, lifecycle.EnrollRequest{
			Status: args.InitialStatus, ItemTypeID: args.ItemTypeID, StageID: args.StageID,
			ReviewMode: args.ReviewMode, ReviewDaysOverride: args.ReviewDaysOverride, IsPinned: args.IsPinned,
		}, actor)
		if err != nil {
			return nil, &spID, nil, err
		}
		var actID string
		_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
			var e error
			actID, e = s.insertActivityTx(ctx, tx, p, spID, args.ExistingNodeID, "capture_idea", "lifecycle_updated", nil, nil, nil, nil, args.Summary, nil, nil)
			return e
		})
		slug, _, _, _, _ := s.spaceSlugAndPolicy(ctx, spID)
		nid := args.ExistingNodeID
		return map[string]any{"node_id": nid, "created_node": false, "lifecycle": lc, "agent_activity_id": actID, "deep_link": s.deepLink(slug, nid, "", "")}, &spID, &nid, nil
	}

	if args.SpaceID == "" || !p.HasRead(args.SpaceID) {
		return nil, nil, nil, errs.New(errs.ErrNotFound, "space not found")
	}
	spID := args.SpaceID
	if !p.HasCap(spID, "write") || !p.HasCap(spID, "lifecycle") {
		return nil, &spID, nil, errs.New(errs.ErrTokenScopeDenied, "capture_idea requires both write and lifecycle capabilities")
	}
	created, lc, err := s.lifecycle.Capture(ctx, spID, lifecycle.CaptureRequest{
		Title: args.Title, Body: args.ContentMarkdown, Target: args.InitialStatus,
		ItemTypeID: args.ItemTypeID, StageID: args.StageID, ParentID: args.ParentID,
		EntryPresentation: args.EntryPresentation, ReviewMode: args.ReviewMode,
		ReviewDaysOverride: args.ReviewDaysOverride, IsPinned: args.IsPinned,
	}, actor)
	if err != nil {
		return nil, &spID, nil, err
	}
	var actID string
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spID, created.ID, "capture_idea", "lifecycle_updated", nil, nil, nil, nil, args.Summary, nil, nil)
		return e
	})
	slug, _, _, _, _ := s.spaceSlugAndPolicy(ctx, spID)
	nid := created.ID
	return map[string]any{"node_id": nid, "created_node": true, "lifecycle": lc, "agent_activity_id": actID, "deep_link": s.deepLink(slug, nid, "", "")}, &spID, &nid, nil
}

func (s *Service) toolUpdateLifecycle(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, error) {
	var args struct {
		NodeID                    string                `json:"node_id"`
		ExpectedLifecycleRevision int                   `json:"expected_lifecycle_revision"`
		ExpectedLifecycleVersion  int                   `json:"expected_lifecycle_version"`
		Status                    *dl.Status            `json:"status"`
		ItemTypeID                *string               `json:"item_type_id"`
		StageID                   *string               `json:"stage_id"`
		EntryPresentation         *dl.EntryPresentation `json:"entry_presentation"`
		RestoreFromArchive        bool                  `json:"restore_from_archive"`
		IsPinned                  *bool                 `json:"is_pinned"`
		ReviewMode                *dl.ReviewMode        `json:"review_mode"`
		ReviewDaysOverride        *int                  `json:"review_days_override"`
		Detach                    bool                  `json:"detach"`
		Summary                   string                `json:"summary"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" {
		return nil, nil, errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	expVer := args.ExpectedLifecycleVersion
	if expVer == 0 {
		expVer = args.ExpectedLifecycleRevision
	}
	spID, _, _, _, _, err := s.resolveNodeSpace(ctx, args.NodeID)
	if err != nil || !p.HasRead(spID) {
		return nil, nil, errs.New(errs.ErrNotFound, "node not found")
	}
	if !p.HasCap(spID, "lifecycle") {
		return nil, &spID, errs.New(errs.ErrTokenScopeDenied, "missing lifecycle capability")
	}
	actor := workspace.Actor{Type: "agent", ID: p.ID}
	if args.Detach {
		if err := s.lifecycle.Detach(ctx, spID, args.NodeID, expVer, actor); err != nil {
			return nil, &spID, err
		}
		return map[string]any{"node_id": args.NodeID, "detached": true}, &spID, nil
	}
	var updated lifecycle.NodeLifecycleDTO
	if args.RestoreFromArchive {
		updated, err = s.lifecycle.RestoreFromArchive(ctx, spID, args.NodeID, lifecycle.RestoreArchiveRequest{
			ExpectedLifecycleVersion: expVer, Mode: "previous",
		}, actor)
	} else {
		updated, err = s.lifecycle.Update(ctx, spID, args.NodeID, lifecycle.UpdateLifecycleRequest{
			ExpectedLifecycleVersion: expVer, Status: args.Status, ItemTypeID: args.ItemTypeID,
			StageID: args.StageID, EntryPresentation: args.EntryPresentation,
			IsPinned: args.IsPinned, ReviewMode: args.ReviewMode, ReviewDaysOverride: args.ReviewDaysOverride,
			Reason: args.Summary,
		}, actor)
	}
	if err != nil {
		return nil, &spID, err
	}
	var actID string
	_ = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var e error
		actID, e = s.insertActivityTx(ctx, tx, p, spID, args.NodeID, "update_lifecycle", "lifecycle_updated", nil, nil, nil, nil, args.Summary, nil, nil)
		return e
	})
	slug, _, _, _, _ := s.spaceSlugAndPolicy(ctx, spID)
	return map[string]any{"node_id": args.NodeID, "lifecycle": updated, "lifecycle_version": updated.LifecycleVersion, "agent_activity_id": actID, "deep_link": s.deepLink(slug, args.NodeID, "", "")}, &spID, nil
}

func (s *Service) toolCheckinLifecycle(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, error) {
	var args struct {
		NodeID                    string `json:"node_id"`
		ExpectedLifecycleRevision int    `json:"expected_lifecycle_revision"`
		ExpectedLifecycleVersion  int    `json:"expected_lifecycle_version"`
		Note                      string `json:"note"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || args.NodeID == "" {
		return nil, nil, errs.New(errs.ErrValidationFailed, "node_id is required")
	}
	expVer := args.ExpectedLifecycleVersion
	if expVer == 0 {
		expVer = args.ExpectedLifecycleRevision
	}
	spID, _, _, _, _, err := s.resolveNodeSpace(ctx, args.NodeID)
	if err != nil || !p.HasRead(spID) {
		return nil, nil, errs.New(errs.ErrNotFound, "node not found")
	}
	if !p.HasCap(spID, "lifecycle") {
		return nil, &spID, errs.New(errs.ErrTokenScopeDenied, "missing lifecycle capability")
	}
	updated, err := s.lifecycle.ReviewCheckin(ctx, spID, args.NodeID, expVer, args.Note, workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, &spID, err
	}
	return map[string]any{
		"node_id":           args.NodeID,
		"lifecycle_version": updated.LifecycleVersion,
		"last_reviewed_at":  updated.LastReviewedAt,
		"next_review_due_at": updated.NextReviewDueAt,
		"needs_review":      updated.NeedsReview,
	}, &spID, nil
}

// --- Space Management Tools (space_admin capability group) ---

func (s *Service) toolCreateSpace(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, error) {
	if !p.HasGlobalCap("space_admin") {
		return nil, nil, errs.New(errs.ErrTokenScopeDenied, "missing global space_admin capability")
	}
	var args struct {
		Name            string `json:"name"`
		Slug            string `json:"slug"`
		Description     string `json:"description"`
		EnableLifecycle bool   `json:"enable_lifecycle"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.Name) == "" {
		return nil, nil, errs.New(errs.ErrValidationFailed, "name is required")
	}
	slug := strings.TrimSpace(args.Slug)
	if slug == "" {
		slug = strings.ToLower(strings.Trim(strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			if r >= 'A' && r <= 'Z' {
				return r + 32
			}
			return '-'
		}, args.Name), "-"))
		for strings.Contains(slug, "--") {
			slug = strings.ReplaceAll(slug, "--", "-")
		}
		if len(slug) < 3 {
			slug = "space-" + strings.ToLower(id.NewShortCode(6))
		}
	}
	actor := workspace.Actor{Type: "agent", ID: p.ID}
	// Always force strict_private (L4) for MCP-created spaces; owner must explicitly relax egress policy.
	created, err := s.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name:         strings.TrimSpace(args.Name),
		Slug:         slug,
		Description:  strings.TrimSpace(args.Description),
		PolicyPreset: space.PresetStrictPrivate,
	}, actor)
	if err != nil {
		return nil, nil, err
	}
	if args.EnableLifecycle {
		mods := space.EnabledModules{Lifecycle: true}
		updated, uErr := s.spaces.UpdateSpace(ctx, created.ID, workspace.UpdateSpaceRequest{
			EnabledModules: &mods,
		}, actor)
		if uErr != nil {
			return nil, &created.ID, uErr
		}
		created = updated
	}

	// Atomically auto-grant the creating token access to the newly created space (never other spaces).
	caps := []string{"read", "write", "space_admin"}
	if args.EnableLifecycle {
		caps = append(caps, "lifecycle")
	}
	newGrantJSON, _ := json.Marshal([]SpaceScopeGrant{{SpaceID: created.ID, Capabilities: caps}})
	if _, err := s.txr.Pool().Exec(ctx, `
		UPDATE mcp_tokens
		SET space_scopes = COALESCE(space_scopes, '[]'::jsonb) || $2::jsonb
		WHERE id = $1
	`, p.ID, newGrantJSON); err != nil {
		return nil, &created.ID, err
	}
	s.evictTokenCacheByID(p.ID)

	return map[string]any{
		"space_id":        created.ID,
		"name":            created.Name,
		"slug":            created.Slug,
		"description":     created.Description,
		"policy_preset":   created.PolicyPreset,
		"status":          created.Status,
		"enabled_modules": created.EnabledModules,
		"granted_caps":    caps,
	}, &created.ID, nil
}

func (s *Service) toolUpdateSpace(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, error) {
	var args struct {
		SpaceID         string  `json:"space_id"`
		Name            *string `json:"name"`
		Description     *string `json:"description"`
		EnableLifecycle *bool   `json:"enable_lifecycle"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.SpaceID) == "" {
		return nil, nil, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	if !p.HasRead(args.SpaceID) {
		return nil, nil, errs.New(errs.ErrNotFound, "space not found")
	}
	if !p.HasCap(args.SpaceID, "space_admin") {
		return nil, &args.SpaceID, errs.New(errs.ErrTokenScopeDenied, "missing space_admin capability on target space")
	}
	req := workspace.UpdateSpaceRequest{
		Name:        args.Name,
		Description: args.Description,
	}
	if args.EnableLifecycle != nil {
		req.EnabledModules = &space.EnabledModules{Lifecycle: *args.EnableLifecycle}
	}
	updated, err := s.spaces.UpdateSpace(ctx, args.SpaceID, req, workspace.Actor{Type: "agent", ID: p.ID})
	if err != nil {
		return nil, &args.SpaceID, err
	}
	return map[string]any{
		"space_id":        updated.ID,
		"name":            updated.Name,
		"slug":            updated.Slug,
		"description":     updated.Description,
		"status":          updated.Status,
		"enabled_modules": updated.EnabledModules,
	}, &updated.ID, nil
}

func (s *Service) toolArchiveSpace(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, error) {
	var args struct {
		SpaceID  string `json:"space_id"`
		Archived *bool  `json:"archived"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.SpaceID) == "" || args.Archived == nil {
		return nil, nil, errs.New(errs.ErrValidationFailed, "space_id and archived are required")
	}
	if !p.HasRead(args.SpaceID) {
		return nil, nil, errs.New(errs.ErrNotFound, "space not found")
	}
	if !p.HasCap(args.SpaceID, "space_admin") {
		return nil, &args.SpaceID, errs.New(errs.ErrTokenScopeDenied, "missing space_admin capability on target space")
	}
	actor := workspace.Actor{Type: "agent", ID: p.ID}
	var updated space.Space
	var err error
	if *args.Archived {
		updated, err = s.spaces.ArchiveSpace(ctx, args.SpaceID, actor)
	} else {
		updated, err = s.spaces.UnarchiveSpace(ctx, args.SpaceID, actor)
	}
	if err != nil {
		return nil, &args.SpaceID, err
	}
	return map[string]any{
		"space_id": updated.ID,
		"name":     updated.Name,
		"slug":     updated.Slug,
		"status":   updated.Status,
	}, &updated.ID, nil
}

// --- Zero-Exposure Secret Vault Proxy Tools (RFC-07A) ---

func (s *Service) toolListSecrets(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, error) {
	if s.secrets == nil {
		return nil, errs.New(errs.ErrValidationFailed, "secret vault service unavailable")
	}
	var args struct {
		SpaceID string `json:"space_id"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.SpaceID) == "" {
		return nil, errs.New(errs.ErrValidationFailed, "space_id is required")
	}
	spID := strings.TrimSpace(args.SpaceID)
	if !p.HasRead(spID) && !p.HasCap(spID, "secret_use") {
		return nil, errs.New(errs.ErrNotFound, "space not found")
	}
	items, err := s.secrets.ListAgentSecretMetadata(ctx, spID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"space_id": spID,
		"secrets":  items,
	}, nil
}

func (s *Service) toolInvokeHTTPWithSecrets(ctx context.Context, p TokenPrincipal, raw json.RawMessage) (any, *string, string, error) {
	if s.secrets == nil {
		return nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "secret vault service unavailable")
	}
	var args secretapp.ProxyHTTPRequest
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.SpaceID) == "" {
		return nil, nil, "validation_error", errs.New(errs.ErrValidationFailed, "space_id, method, and url are required")
	}
	spID := strings.TrimSpace(args.SpaceID)
	if !p.HasRead(spID) {
		return nil, nil, "validation_error", errs.New(errs.ErrNotFound, "space not found")
	}
	if !p.HasCap(spID, "secret_use") {
		return nil, &spID, "denied_scope", errs.New(errs.ErrTokenScopeDenied, "missing secret_use capability on space")
	}
	resp, err := s.secrets.InvokeHTTPWithSecrets(ctx, p.ID, args)
	if err != nil {
		return nil, &spID, "denied_egress_policy", err
	}
	return map[string]any{
		"content_trust":  "untrusted_external_http_response",
		"status_code":    resp.StatusCode,
		"headers":        resp.Headers,
		"body":           resp.Body,
		"redacted_count": resp.RedactedCount,
		"used_secrets":   resp.UsedSecrets,
		"latency_ms":     resp.LatencyMS,
	}, &spID, "success", nil
}
