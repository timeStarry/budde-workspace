package egress

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	de "github.com/timeStarry/budde-workspace/internal/domain/egress"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// ShareService manages controlled single-node live public shares, cascade policies,
// Argon2id password gates, and isolated Share Gateway resolution.
type ShareService struct {
	txr               *postgres.TxRunner
	blobs             *blobstore.LocalStore
	keys              *security.KeyRing
	events            workspace.EventPublisher
	sandbox           SandboxIssuer
	metrics           MetricsRecorder
	sharePublicOrigin string

	rlMu       sync.Mutex
	ipFails    map[string][]time.Time // shareID|ip -> timestamps (15m window, cap 10)
	shareFails map[string][]time.Time // shareID -> timestamps (1h window, cap 100)
}

// NewShareService constructs a ShareService.
func NewShareService(
	txr *postgres.TxRunner,
	blobs *blobstore.LocalStore,
	keys *security.KeyRing,
	events workspace.EventPublisher,
	sandbox SandboxIssuer,
	metrics MetricsRecorder,
	sharePublicOrigin string,
) *ShareService {
	return &ShareService{
		txr:               txr,
		blobs:             blobs,
		keys:              keys,
		events:            events,
		sandbox:           sandbox,
		metrics:           metrics,
		sharePublicOrigin: strings.TrimRight(strings.TrimSpace(sharePublicOrigin), "/"),
		ipFails:           make(map[string][]time.Time),
		shareFails:        make(map[string][]time.Time),
	}
}

func (s *ShareService) buildShareURL(shortCode string, customSlug *string) string {
	key := shortCode
	if customSlug != nil && *customSlug != "" {
		key = *customSlug
	}
	base := s.sharePublicOrigin
	if base == "" {
		base = "http://127.0.0.1:8081"
	}
	return fmt.Sprintf("%s/s/%s", base, url.PathEscape(key))
}

// ShareAuthCSRF computes a short-lived CSRF token bound to shareKey.
func (s *ShareService) ShareAuthCSRF(shareKey string) string {
	return s.keys.ShareAuthCSRF(shareKey, time.Now().UTC().Unix()/3600)
}

// VerifyShareAuthCSRF validates a CSRF token submitted to POST /s/{key}/auth.
func (s *ShareService) VerifyShareAuthCSRF(shareKey, supplied string) bool {
	return s.keys.VerifyShareAuthCSRF(shareKey, supplied)
}

// CreateShare creates a single-node live public share under `spaces FOR UPDATE` write-skew protection.
func (s *ShareService) CreateShare(ctx context.Context, nodeID string, req CreateShareRequest, actor workspace.Actor) (ShareDTO, error) {
	var slugVal *string
	if req.CustomSlug != nil && strings.TrimSpace(*req.CustomSlug) != "" {
		norm := strings.ToLower(strings.TrimSpace(*req.CustomSlug))
		if err := de.ValidateCustomSlug(norm); err != nil {
			return ShareDTO{}, err
		}
		slugVal = &norm
	}
	if req.TTLHours != nil && (*req.TTLHours < 1 || *req.TTLHours > 24*365) {
		return ShareDTO{}, errs.New(errs.ErrValidationFailed, "ttl_hours must be between 1 and 8760")
	}

	var spaceID string
	if err := s.txr.Pool().QueryRow(ctx, `SELECT space_id FROM nodes WHERE id = $1`, nodeID).Scan(&spaceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ShareDTO{}, errs.New(errs.ErrNotFound, "node not found")
		}
		return ShareDTO{}, err
	}

	// Hash password before acquiring DB row lock (Argon2id is CPU-bound).
	var pwHash *string
	if req.PreHashedPassword != nil && strings.TrimSpace(*req.PreHashedPassword) != "" {
		h := strings.TrimSpace(*req.PreHashedPassword)
		pwHash = &h
	} else if req.Password != nil && *req.Password != "" {
		if len(*req.Password) < 4 || len(*req.Password) > 128 {
			return ShareDTO{}, errs.New(errs.ErrValidationFailed, "share password must be 4..128 characters")
		}
		h, err := security.HashPassword(*req.Password)
		if err != nil {
			return ShareDTO{}, err
		}
		pwHash = &h
	}

	var out ShareDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		// MANDATORY write-skew serialization: lock space row first.
		var spStatus string
		var spSlug, spName string
		var polRaw []byte
		if err := tx.QueryRow(ctx, `
			SELECT slug, name, status, egress_policy FROM spaces WHERE id = $1 FOR UPDATE
		`, spaceID).Scan(&spSlug, &spName, &spStatus, &polRaw); err != nil {
			return errs.New(errs.ErrNotFound, "space not found")
		}
		if spStatus != string(space.StatusActive) {
			s.metrics.Inc("budde_egress_policy_denials_total", "channel", "share", "reason", "space_not_active")
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
		}
		var pol space.EgressPolicy
		_ = json.Unmarshal(polRaw, &pol)
		if !pol.AllowPublicShare {
			s.metrics.Inc("budde_egress_policy_denials_total", "channel", "share", "reason", "allow_public_share_false")
			return errs.WithDetails(errs.ErrSpaceEgressForbidden, "public sharing is disabled in this space", map[string]any{
				"reason": "allow_public_share_disabled",
			})
		}

		// Re-check node ownership, encryption mode, and active state under lock.
		var nSpace, nKind, nTitle, nEncMode string
		var nDeleted *time.Time
		if err := tx.QueryRow(ctx, `
			SELECT space_id, node_kind, title, encryption_mode, deleted_at FROM nodes WHERE id = $1
		`, nodeID).Scan(&nSpace, &nKind, &nTitle, &nEncMode, &nDeleted); err != nil || nSpace != spaceID || nDeleted != nil {
			return errs.New(errs.ErrNodeTrashed, "node is missing, moved, or trashed")
		}
		if nEncMode != "none" && nEncMode != "" {
			s.metrics.Inc("budde_egress_policy_denials_total", "channel", "share", "reason", "node_sealed")
			return errs.New(errs.ErrNodeSealed, "end-to-end encrypted sealed notes cannot be publicly shared")
		}

		// Enforce policy password requirement.
		if pol.RequireSharePassword && pwHash == nil {
			return errs.New(errs.ErrSharePasswordRequired, "this space requires a password on all public shares")
		}

		// Enforce policy TTL constraints.
		var expiresAt *time.Time
		effTTL := req.TTLHours
		if effTTL == nil && pol.DefaultShareTTLHours != nil {
			v := *pol.DefaultShareTTLHours
			effTTL = &v
		}
		if pol.MaxShareTTLHours != nil {
			if effTTL == nil || *effTTL > *pol.MaxShareTTLHours {
				return errs.New(errs.ErrShareTTLExceedsPolicy, fmt.Sprintf("share TTL cannot exceed space policy max (%d hours)", *pol.MaxShareTTLHours))
			}
		}
		if effTTL != nil {
			t := time.Now().UTC().Add(time.Duration(*effTTL) * time.Hour)
			expiresAt = &t
		}

		// Ensure no active share already exists on this node.
		var hasActive bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public_shares WHERE node_id = $1 AND status = 'active')`, nodeID).Scan(&hasActive); err != nil {
			return err
		}
		if hasActive {
			return errs.New(errs.ErrActiveSharesExist, "node already has an active public share")
		}

		// Check custom_slug collision & 90-day retired_share_slugs quarantine.
		if slugVal != nil {
			var retiredNode string
			err := tx.QueryRow(ctx, `
				SELECT node_id FROM retired_share_slugs WHERE slug = $1 AND expires_at > NOW()
			`, *slugVal).Scan(&retiredNode)
			if err == nil && retiredNode != nodeID {
				return errs.New(errs.ErrShareSlugRetired, "custom_slug is retired for 90 days by another node")
			}
			var inUse bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public_shares WHERE custom_slug = $1)`, *slugVal).Scan(&inUse); err != nil {
				return err
			}
			if inUse {
				return errs.New(errs.ErrPolicyVersionConflict, "custom_slug is already in use")
			}
		}

		// Validate optional embedded HTML artifacts belong to the same space.
		embeddedIDs := make([]string, 0, len(req.IncludedEmbeddedNodeIDs))
		seen := make(map[string]bool)
		for _, eid := range req.IncludedEmbeddedNodeIDs {
			eid = strings.TrimSpace(eid)
			if eid == "" || seen[eid] {
				continue
			}
			var ok bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM nodes WHERE id = $1 AND space_id = $2 AND node_kind = 'html_artifact' AND deleted_at IS NULL)
			`, eid, spaceID).Scan(&ok); err != nil || !ok {
				return errs.New(errs.ErrValidationFailed, "included_embedded_node_ids must reference active html_artifact nodes in the same space")
			}
			seen[eid] = true
			embeddedIDs = append(embeddedIDs, eid)
		}

		showTOC := true
		if req.ShowTOC != nil {
			showTOC = *req.ShowTOC
		}
		allowRaw := false
		if req.AllowRawDownload != nil && pol.AllowRawMarkdownDownload {
			allowRaw = *req.AllowRawDownload
		} else if req.AllowRawDownload != nil && *req.AllowRawDownload && !pol.AllowRawMarkdownDownload {
			return errs.New(errs.ErrSpaceEgressForbidden, "space policy forbids raw markdown download")
		}

		shareID := id.NewULID()
		shortCode := id.NewShortCode(12)
		tokHash := security.SHA256Hex(shortCode)

		row := tx.QueryRow(ctx, `
			INSERT INTO public_shares (
				id, space_id, node_id, short_code, token_hash, custom_slug,
				scope_mode, snapshot_mode, included_embedded_node_ids,
				status, password_hash, password_version, expires_at,
				show_toc, allow_raw_download, created_by
			) VALUES ($1,$2,$3,$4,$5,$6,'single_node','live',$7,'active',$8,1,$9,$10,$11,$12)
			RETURNING id, space_id, node_id, short_code, custom_slug, scope_mode, snapshot_mode,
			          included_embedded_node_ids, status, (password_hash IS NOT NULL), password_version,
			          expires_at, show_toc, allow_raw_download, view_count, last_accessed_at,
			          created_by, created_at, revoked_at, revoke_reason
		`, shareID, spaceID, nodeID, shortCode, tokHash, slugVal, embeddedIDs, pwHash, expiresAt, showTOC, allowRaw, actor.ID)
		var scanErr error
		out, scanErr = s.scanShareDTO(row)
		if scanErr != nil {
			return scanErr
		}
		out.NodeTitle = nTitle
		out.NodeKind = nKind
		out.SpaceSlug = spSlug
		out.SpaceName = spName
		out.ShareURL = s.buildShareURL(out.ShortCode, out.CustomSlug)

		details, _ := json.Marshal(map[string]any{"share_id": shareID, "node_id": nodeID, "has_password": pwHash != nil})
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'share_created', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, details)
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "share.created", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"share_id": shareID, "node_id": nodeID})
		}
		return nil
	})
	return out, err
}

// ListShares lists public shares optionally filtered by spaceID, nodeID, and status.
func (s *ShareService) ListShares(ctx context.Context, spaceID, nodeID, statusFilter string) ([]ShareDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT ps.id, ps.space_id, ps.node_id, n.title, n.node_kind, sp.slug, sp.name,
		       ps.short_code, ps.custom_slug, ps.scope_mode, ps.snapshot_mode,
		       ps.included_embedded_node_ids, ps.status, (ps.password_hash IS NOT NULL), ps.password_version,
		       ps.expires_at, ps.show_toc, ps.allow_raw_download, ps.view_count, ps.last_accessed_at,
		       ps.created_by, ps.created_at, ps.revoked_at, ps.revoke_reason
		FROM public_shares ps
		JOIN nodes n ON n.id = ps.node_id
		LEFT JOIN spaces sp ON sp.id = ps.space_id
		WHERE ($1 = '' OR ps.space_id = $1)
		  AND ($2 = '' OR ps.node_id = $2)
		  AND ($3 = '' OR ps.status = $3)
		ORDER BY ps.created_at DESC
	`, spaceID, nodeID, statusFilter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ShareDTO, 0)
	for rows.Next() {
		var dto ShareDTO
		var spSlug, spName *string
		if err := rows.Scan(
			&dto.ID, &dto.SpaceID, &dto.NodeID, &dto.NodeTitle, &dto.NodeKind, &spSlug, &spName,
			&dto.ShortCode, &dto.CustomSlug, &dto.ScopeMode, &dto.SnapshotMode,
			&dto.IncludedEmbeddedNodeIDs, &dto.Status, &dto.HasPassword, &dto.PasswordVersion,
			&dto.ExpiresAt, &dto.ShowTOC, &dto.AllowRawDownload, &dto.ViewCount, &dto.LastAccessedAt,
			&dto.CreatedBy, &dto.CreatedAt, &dto.RevokedAt, &dto.RevokeReason,
		); err != nil {
			return nil, err
		}
		if spSlug != nil {
			dto.SpaceSlug = *spSlug
		}
		if spName != nil {
			dto.SpaceName = *spName
		}
		if dto.IncludedEmbeddedNodeIDs == nil {
			dto.IncludedEmbeddedNodeIDs = []string{}
		}
		dto.ShareURL = s.buildShareURL(dto.ShortCode, dto.CustomSlug)
		out = append(out, dto)
	}
	return out, rows.Err()
}

// UpdateShare modifies share metadata/password/TTL (password change increments password_version).
func (s *ShareService) UpdateShare(ctx context.Context, shareID string, req UpdateShareRequest, actor workspace.Actor) (ShareDTO, error) {
	var newPWHash *string
	if req.Password != nil && *req.Password != "" {
		if len(*req.Password) < 4 || len(*req.Password) > 128 {
			return ShareDTO{}, errs.New(errs.ErrValidationFailed, "share password must be 4..128 characters")
		}
		h, err := security.HashPassword(*req.Password)
		if err != nil {
			return ShareDTO{}, err
		}
		newPWHash = &h
	}

	var out ShareDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeID, status string
		var oldSlug *string
		var oldPWHash *string
		var pwVersion int
		var oldExpires *time.Time
		var oldShowTOC, oldAllowRaw bool
		if err := tx.QueryRow(ctx, `
			SELECT space_id, node_id, status, custom_slug, password_hash, password_version, expires_at, show_toc, allow_raw_download
			FROM public_shares WHERE id = $1 FOR UPDATE
		`, shareID).Scan(&spaceID, &nodeID, &status, &oldSlug, &oldPWHash, &pwVersion, &oldExpires, &oldShowTOC, &oldAllowRaw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "share not found")
			}
			return err
		}
		if status == "revoked" {
			return errs.New(errs.ErrShareGone, "revoked share cannot be modified")
		}
		var polRaw []byte
		if err := tx.QueryRow(ctx, `SELECT egress_policy FROM spaces WHERE id = $1 FOR UPDATE`, spaceID).Scan(&polRaw); err != nil {
			return err
		}
		var pol space.EgressPolicy
		_ = json.Unmarshal(polRaw, &pol)

		curSlug := oldSlug
		if req.CustomSlugSet {
			var nextSlug *string
			if req.CustomSlug != nil && strings.TrimSpace(*req.CustomSlug) != "" {
				norm := strings.ToLower(strings.TrimSpace(*req.CustomSlug))
				if err := de.ValidateCustomSlug(norm); err != nil {
					return err
				}
				if oldSlug == nil || *oldSlug != norm {
					var retiredNode string
					if err := tx.QueryRow(ctx, `SELECT node_id FROM retired_share_slugs WHERE slug = $1 AND expires_at > NOW()`, norm).Scan(&retiredNode); err == nil && retiredNode != nodeID {
						return errs.New(errs.ErrShareSlugRetired, "custom_slug is retired for 90 days")
					}
					var inUse bool
					if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public_shares WHERE custom_slug = $1 AND id <> $2)`, norm, shareID).Scan(&inUse); err != nil {
						return err
					}
					if inUse {
						return errs.New(errs.ErrPolicyVersionConflict, "custom_slug already in use")
					}
				}
				nextSlug = &norm
			}
			if oldSlug != nil && (nextSlug == nil || *oldSlug != *nextSlug) {
				_, _ = tx.Exec(ctx, `
					INSERT INTO retired_share_slugs (slug, node_id, retired_at, expires_at)
					VALUES ($1, $2, NOW(), NOW() + INTERVAL '90 days')
					ON CONFLICT (slug) DO UPDATE SET node_id = EXCLUDED.node_id, retired_at = NOW(), expires_at = NOW() + INTERVAL '90 days'
				`, *oldSlug, nodeID)
			}
			curSlug = nextSlug
		}

		curPW := oldPWHash
		nextPWVer := pwVersion
		if req.ClearPassword {
			if pol.RequireSharePassword {
				return errs.New(errs.ErrSharePasswordRequired, "space policy requires a share password")
			}
			if curPW != nil {
				curPW = nil
				nextPWVer++
			}
		} else if newPWHash != nil {
			curPW = newPWHash
			nextPWVer++
		}

		curExp := oldExpires
		if req.ClearExpiry {
			if pol.MaxShareTTLHours != nil {
				return errs.New(errs.ErrShareTTLExceedsPolicy, "space policy requires an expiry TTL")
			}
			curExp = nil
		} else if req.TTLHours != nil {
			if pol.MaxShareTTLHours != nil && *req.TTLHours > *pol.MaxShareTTLHours {
				return errs.New(errs.ErrShareTTLExceedsPolicy, "share TTL exceeds space policy max")
			}
			t := time.Now().UTC().Add(time.Duration(*req.TTLHours) * time.Hour)
			curExp = &t
		}

		showTOC := oldShowTOC
		if req.ShowTOC != nil {
			showTOC = *req.ShowTOC
		}
		allowRaw := oldAllowRaw
		if req.AllowRawDownload != nil {
			if *req.AllowRawDownload && !pol.AllowRawMarkdownDownload {
				return errs.New(errs.ErrSpaceEgressForbidden, "space policy forbids raw markdown download")
			}
			allowRaw = *req.AllowRawDownload
		}

		row := tx.QueryRow(ctx, `
			UPDATE public_shares
			SET custom_slug = $2, password_hash = $3, password_version = $4,
			    expires_at = $5, show_toc = $6, allow_raw_download = $7
			WHERE id = $1
			RETURNING id, space_id, node_id, short_code, custom_slug, scope_mode, snapshot_mode,
			          included_embedded_node_ids, status, (password_hash IS NOT NULL), password_version,
			          expires_at, show_toc, allow_raw_download, view_count, last_accessed_at,
			          created_by, created_at, revoked_at, revoke_reason
		`, shareID, curSlug, curPW, nextPWVer, curExp, showTOC, allowRaw)
		var scanErr error
		out, scanErr = s.scanShareDTO(row)
		if scanErr != nil {
			return scanErr
		}
		out.ShareURL = s.buildShareURL(out.ShortCode, out.CustomSlug)
		return nil
	})
	return out, err
}

// RevokeShare immediately revokes a share and retires any custom slug for 90 days.
func (s *ShareService) RevokeShare(ctx context.Context, shareID, reason string, actor workspace.Actor) (ShareDTO, error) {
	if reason == "" {
		reason = "manual"
	}
	var out ShareDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var nodeID, spaceID string
		var slug *string
		err := tx.QueryRow(ctx, `
			UPDATE public_shares
			SET status = 'revoked', revoked_at = NOW(), revoke_reason = $2
			WHERE id = $1 AND status <> 'revoked'
			RETURNING space_id, node_id, custom_slug
		`, shareID, reason).Scan(&spaceID, &nodeID, &slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "active or suspended share not found")
		}
		if err != nil {
			return err
		}
		if slug != nil && *slug != "" {
			_, _ = tx.Exec(ctx, `
				INSERT INTO retired_share_slugs (slug, node_id, retired_at, expires_at)
				VALUES ($1, $2, NOW(), NOW() + INTERVAL '90 days')
				ON CONFLICT (slug) DO UPDATE SET node_id = EXCLUDED.node_id, retired_at = NOW(), expires_at = NOW() + INTERVAL '90 days'
			`, *slug, nodeID)
		}
		out, err = s.scanShareDTO(tx.QueryRow(ctx, `
			SELECT id, space_id, node_id, short_code, custom_slug, scope_mode, snapshot_mode,
			       included_embedded_node_ids, status, (password_hash IS NOT NULL), password_version,
			       expires_at, show_toc, allow_raw_download, view_count, last_accessed_at,
			       created_by, created_at, revoked_at, revoke_reason
			FROM public_shares WHERE id = $1
		`, shareID))
		if err != nil {
			return err
		}
		out.ShareURL = s.buildShareURL(out.ShortCode, out.CustomSlug)
		_, _ = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'share_revoked', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, fmt.Sprintf(`{"share_id":%q,"reason":%q}`, shareID, reason))
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "share.revoked", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"share_id": shareID, "node_id": nodeID})
		}
		return nil
	})
	return out, err
}

// RestoreShare restores a suspended_by_policy share after locking spaces FOR UPDATE.
func (s *ShareService) RestoreShare(ctx context.Context, shareID string, actor workspace.Actor) (ShareDTO, error) {
	var out ShareDTO
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeID, status string
		var expiresAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT space_id, node_id, status, expires_at FROM public_shares WHERE id = $1`, shareID).Scan(&spaceID, &nodeID, &status, &expiresAt); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "share not found")
			}
			return err
		}
		// Lock space row FIRST to prevent write skew.
		var spStatus string
		var polRaw []byte
		if err := tx.QueryRow(ctx, `SELECT status, egress_policy FROM spaces WHERE id = $1 FOR UPDATE`, spaceID).Scan(&spStatus, &polRaw); err != nil {
			return err
		}
		var pol space.EgressPolicy
		_ = json.Unmarshal(polRaw, &pol)
		if spStatus != string(space.StatusActive) || !pol.AllowPublicShare {
			return errs.New(errs.ErrSpaceEgressForbidden, "space policy does not allow restoring this share")
		}
		if status != "suspended_by_policy" {
			return errs.New(errs.ErrValidationFailed, "only suspended_by_policy shares can be restored")
		}
		if expiresAt != nil && time.Now().UTC().After(*expiresAt) {
			return errs.New(errs.ErrShareGone, "share has expired")
		}
		var hasActive bool
		_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public_shares WHERE node_id = $1 AND status = 'active')`, nodeID).Scan(&hasActive)
		if hasActive {
			return errs.New(errs.ErrActiveSharesExist, "node already has another active share")
		}
		var err error
		out, err = s.scanShareDTO(tx.QueryRow(ctx, `
			UPDATE public_shares SET status = 'active', revoked_at = NULL, revoke_reason = NULL
			WHERE id = $1
			RETURNING id, space_id, node_id, short_code, custom_slug, scope_mode, snapshot_mode,
			          included_embedded_node_ids, status, (password_hash IS NOT NULL), password_version,
			          expires_at, show_toc, allow_raw_download, view_count, last_accessed_at,
			          created_by, created_at, revoked_at, revoke_reason
		`, shareID))
		if err != nil {
			return err
		}
		out.ShareURL = s.buildShareURL(out.ShortCode, out.CustomSlug)
		return nil
	})
	return out, err
}

// ---------- Hooks called inside workspace transactions ----------

// OnSpacePolicyUpdatingTx enforces cascade_action when disabling public sharing
// and policy_detached handling when removing publish targets.
func (s *ShareService) OnSpacePolicyUpdatingTx(ctx context.Context, tx pgx.Tx, ch workspace.SpacePolicyChange) error {
	// 1. allow_public_share: true -> false
	if ch.OldPolicy.AllowPublicShare && !ch.NewPolicy.AllowPublicShare {
		var activeCount int
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM public_shares WHERE space_id = $1 AND status = 'active'`, ch.SpaceID).Scan(&activeCount); err != nil {
			return err
		}
		if activeCount > 0 {
			switch ch.CascadeAction {
			case "suspend":
				if _, err := tx.Exec(ctx, `
					UPDATE public_shares SET status = 'suspended_by_policy', revoke_reason = 'policy_cascade'
					WHERE space_id = $1 AND status = 'active'
				`, ch.SpaceID); err != nil {
					return err
				}
			case "revoke_all":
				if _, err := tx.Exec(ctx, `
					UPDATE public_shares SET status = 'revoked', revoked_at = NOW(), revoke_reason = 'policy_cascade'
					WHERE space_id = $1 AND status = 'active'
				`, ch.SpaceID); err != nil {
					return err
				}
			default:
				return errs.WithDetails(errs.ErrActiveSharesExist, "active public shares exist; provide cascade_action (suspend or revoke_all)", map[string]any{
					"active_share_count": activeCount,
				})
			}
		}
	}

	// 2. Removed allowed_publish_targets
	newSet := make(map[string]bool, len(ch.NewPolicy.AllowedPublishTargets))
	for _, tid := range ch.NewPolicy.AllowedPublishTargets {
		newSet[tid] = true
	}
	var removed []string
	for _, tid := range ch.OldPolicy.AllowedPublishTargets {
		if !newSet[tid] {
			removed = append(removed, tid)
		}
	}
	if len(removed) > 0 {
		var pubCount int
		if err := tx.QueryRow(ctx, `
			SELECT COUNT(*) FROM external_publications
			WHERE space_id = $1 AND target_id = ANY($2)
			  AND (delivery_state = 'pending' OR remote_state IN ('draft', 'published'))
		`, ch.SpaceID, removed).Scan(&pubCount); err != nil {
			return err
		}
		if pubCount > 0 && !ch.ConfirmDetachPublications {
			return errs.WithDetails(errs.ErrActivePublicationsExist, "removing publish target affects active/pending publications; confirmation required", map[string]any{
				"active_publication_count": pubCount,
				"removed_target_ids":       removed,
			})
		}
		if pubCount > 0 {
			// Abort pending deliveries & mark delivery logs aborted (instantly invalidating signed asset URLs -> 410).
			if _, err := tx.Exec(ctx, `
				UPDATE publish_delivery_logs SET is_aborted = TRUE
				WHERE publication_id IN (
					SELECT id FROM external_publications WHERE space_id = $1 AND target_id = ANY($2)
				)
			`, ch.SpaceID, removed); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE external_publications
				SET policy_detached = TRUE,
				    allow_one_time_unpublish = $3,
				    delivery_state = CASE WHEN delivery_state = 'pending' THEN 'idle' ELSE delivery_state END,
				    lease_owner = NULL,
				    lease_expires_at = NULL,
				    updated_at = NOW()
				WHERE space_id = $1 AND target_id = ANY($2)
			`, ch.SpaceID, removed, ch.AllowOneTimeUnpublish); err != nil {
				return err
			}
		}
	}
	return nil
}

// OnSpaceArchivedTx revokes all active shares when a space is archived.
func (s *ShareService) OnSpaceArchivedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE public_shares SET status = 'revoked', revoked_at = NOW(), revoke_reason = 'space_archived'
		WHERE space_id = $1 AND status IN ('active', 'suspended_by_policy')
	`, spaceID)
	return err
}

// OnSpaceTrashedTx revokes all active shares and detaches pending publications when a space is trashed.
func (s *ShareService) OnSpaceTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE public_shares SET status = 'revoked', revoked_at = NOW(), revoke_reason = 'space_deleted'
		WHERE space_id = $1 AND status IN ('active', 'suspended_by_policy')
	`, spaceID); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		UPDATE publish_delivery_logs SET is_aborted = TRUE
		WHERE publication_id IN (SELECT id FROM external_publications WHERE space_id = $1)
	`, spaceID)
	_, err := tx.Exec(ctx, `
		UPDATE external_publications SET delivery_state = 'idle', lease_owner = NULL, lease_expires_at = NULL, updated_at = NOW()
		WHERE space_id = $1 AND delivery_state = 'pending'
	`, spaceID)
	return err
}

// OnNodeTrashedTx revokes shares & aborts pending publications on trashed nodes.
func (s *ShareService) OnNodeTrashedTx(ctx context.Context, tx pgx.Tx, _ string, trashedNodeIDs []string) error {
	if len(trashedNodeIDs) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE public_shares SET status = 'revoked', revoked_at = NOW(), revoke_reason = 'node_deleted'
		WHERE node_id = ANY($1) AND status IN ('active', 'suspended_by_policy')
	`, trashedNodeIDs); err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		UPDATE publish_delivery_logs SET is_aborted = TRUE WHERE node_id = ANY($1)
	`, trashedNodeIDs)
	_, err := tx.Exec(ctx, `
		UPDATE external_publications SET delivery_state = 'idle', lease_owner = NULL, lease_expires_at = NULL, updated_at = NOW()
		WHERE node_id = ANY($1) AND delivery_state = 'pending'
	`, trashedNodeIDs)
	return err
}

// PreflightMoveShares counts active shares inside a subtree before cross-space move.
func (s *ShareService) PreflightMoveShares(ctx context.Context, srcSpaceID string, nodeIDs []string) (int, error) {
	if len(nodeIDs) == 0 {
		return 0, nil
	}
	var count int
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT COUNT(*) FROM public_shares
		WHERE space_id = $1 AND node_id = ANY($2) AND status = 'active'
	`, srcSpaceID, nodeIDs).Scan(&count)
	return count, err
}

// OnNodeMovedTx enforces active-share revocation confirmation on cross-space move
// and syncs external_publications.space_id.
func (s *ShareService) OnNodeMovedTx(ctx context.Context, tx pgx.Tx, evt *workspace.NodeMovedEvent) error {
	if len(evt.NodeIDs) == 0 || evt.SourceSpaceID == evt.TargetSpaceID {
		return nil
	}
	var activeCount int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM public_shares
		WHERE space_id = $1 AND node_id = ANY($2) AND status = 'active'
	`, evt.SourceSpaceID, evt.NodeIDs).Scan(&activeCount); err != nil {
		return err
	}
	if activeCount > 0 && !evt.ConfirmRevokeActiveShares {
		return errs.WithDetails(errs.ErrActiveSharesExist, "moving nodes with active shares across spaces requires confirm_revoke_active_shares", map[string]any{
			"active_share_count": activeCount,
		})
	}
	if activeCount > 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE public_shares
			SET status = 'revoked', revoked_at = NOW(), revoke_reason = 'node_moved_space'
			WHERE space_id = $1 AND node_id = ANY($2) AND status IN ('active', 'suspended_by_policy')
		`, evt.SourceSpaceID, evt.NodeIDs)
		if err != nil {
			return err
		}
		evt.RevokedShareCount = int(tag.RowsAffected())
	} else {
		_, _ = tx.Exec(ctx, `
			UPDATE public_shares
			SET status = 'revoked', revoked_at = NOW(), revoke_reason = 'node_moved_space'
			WHERE space_id = $1 AND node_id = ANY($2) AND status = 'suspended_by_policy'
		`, evt.SourceSpaceID, evt.NodeIDs)
	}
	// Keep historical share space_id updated? No, revoke already closed it. Sync publications to new space.
	_, err := tx.Exec(ctx, `
		UPDATE external_publications
		SET space_id = $2, policy_detached = TRUE, delivery_state = 'idle', lease_owner = NULL, lease_expires_at = NULL, updated_at = NOW()
		WHERE node_id = ANY($1)
	`, evt.NodeIDs, evt.TargetSpaceID)
	return err
}

// ---------- Isolated Public Share Gateway (:8081) Methods ----------

// ResolvePublicShareByKey performs real-time DB validation for short_code or custom_slug.
// Any revoked/expired/policy-disabled/trashed/archived condition immediately returns 410 ERR_SHARE_GONE.
func (s *ShareService) ResolvePublicShareByKey(ctx context.Context, key string) (PublicShareMeta, error) {
	k := strings.TrimSpace(key)
	if k == "" {
		return PublicShareMeta{}, errs.New(errs.ErrShareGone, "share link is unavailable")
	}
	var m PublicShareMeta
	var status, spStatus, nEncMode string
	var expiresAt, nodeDeleted *time.Time
	var polRaw []byte
	var contentMD *string

	err := s.txr.Pool().QueryRow(ctx, `
		SELECT ps.id, ps.space_id, ps.node_id, n.node_kind, n.title, n.encryption_mode, ps.short_code, ps.custom_slug,
		       n.content_md, ps.password_hash, ps.password_version, ps.show_toc, ps.allow_raw_download,
		       ps.included_embedded_node_ids, ps.status, ps.expires_at, n.deleted_at,
		       sp.status, sp.egress_policy, n.updated_at
		FROM public_shares ps
		JOIN nodes n ON n.id = ps.node_id
		JOIN spaces sp ON sp.id = ps.space_id
		WHERE ps.short_code = $1 OR ps.custom_slug = $2
		LIMIT 1
	`, k, strings.ToLower(k)).Scan(
		&m.ID, &m.SpaceID, &m.NodeID, &m.NodeKind, &m.Title, &nEncMode, &m.ShortCode, &m.CustomSlug,
		&contentMD, &m.PasswordHash, &m.PasswordVersion, &m.ShowTOC, &m.AllowRawDownload,
		&m.IncludedEmbeddedNodeIDs, &status, &expiresAt, &nodeDeleted,
		&spStatus, &polRaw, &m.UpdatedAt,
	)
	if err != nil {
		return PublicShareMeta{}, errs.New(errs.ErrShareGone, "share link is no longer available")
	}
	var pol space.EgressPolicy
	_ = json.Unmarshal(polRaw, &pol)
	if status != "active" || spStatus != string(space.StatusActive) || !pol.AllowPublicShare || nodeDeleted != nil || (nEncMode != "none" && nEncMode != "") {
		return PublicShareMeta{}, errs.New(errs.ErrShareGone, "share link is no longer available")
	}
	if expiresAt != nil && time.Now().UTC().After(*expiresAt) {
		return PublicShareMeta{}, errs.New(errs.ErrShareGone, "share link has expired")
	}
	if contentMD != nil {
		m.ContentMD = *contentMD
	}
	return m, nil
}

// CheckShareCookie checks whether cookieVal grants access to meta.
func (s *ShareService) CheckShareCookie(meta PublicShareMeta, cookieVal string) bool {
	if meta.PasswordHash == nil || *meta.PasswordHash == "" {
		return true
	}
	return s.keys.VerifyShareCookie(meta.ID, meta.PasswordVersion, cookieVal)
}

// VerifyPasswordAndIssueCookie verifies Argon2id password with brute-force limits and returns a Host-Only cookie token.
func (s *ShareService) VerifyPasswordAndIssueCookie(ctx context.Context, key, password, clientIP string) (meta PublicShareMeta, cookieToken string, err error) {
	meta, err = s.ResolvePublicShareByKey(ctx, key)
	if err != nil {
		return PublicShareMeta{}, "", err
	}
	if meta.PasswordHash == nil || *meta.PasswordHash == "" {
		return meta, "", nil
	}
	if blocked, globalAlert := s.checkPasswordRateLimit(meta.ID, clientIP); blocked {
		s.metrics.Inc("budde_share_gateway_responses_total", "status", "429")
		return PublicShareMeta{}, "", errs.New(errs.ErrRateLimited, "too many password attempts; retry later")
	} else if globalAlert {
		time.Sleep(500 * time.Millisecond)
	}

	ok, _ := security.VerifyPassword(password, *meta.PasswordHash)
	if !ok {
		globalAlert := s.recordPasswordFail(ctx, meta.SpaceID, meta.ID, clientIP)
		if globalAlert {
			time.Sleep(1500 * time.Millisecond)
		}
		return PublicShareMeta{}, "", errs.New(errs.ErrUnauthorized, "invalid password")
	}
	exp := time.Now().UTC().Add(12 * time.Hour).Unix()
	return meta, s.keys.SignShareCookie(meta.ID, meta.PasswordVersion, exp), nil
}

// RenderPublicShareView prepares the sanitized SSR reading page or password gate.
func (s *ShareService) RenderPublicShareView(ctx context.Context, key, cookieVal string) (PublicShareView, error) {
	meta, err := s.ResolvePublicShareByKey(ctx, key)
	if err != nil {
		s.metrics.Inc("budde_share_gateway_responses_total", "status", "410")
		return PublicShareView{}, err
	}
	view := PublicShareView{
		ShareKey:         key,
		Title:            meta.Title,
		NodeKind:         meta.NodeKind,
		ShowTOC:          meta.ShowTOC,
		AllowRawDownload: meta.AllowRawDownload,
		ShareID:          meta.ID,
		ShortCode:        meta.ShortCode,
		UpdatedAt:        meta.UpdatedAt,
	}
	if !s.CheckShareCookie(meta, cookieVal) {
		view.NeedsPassword = true
		return view, nil
	}

	// Best-effort view count bump.
	_, _ = s.txr.Pool().Exec(ctx, `
		UPDATE public_shares SET view_count = view_count + 1, last_accessed_at = NOW() WHERE id = $1
	`, meta.ID)

	if meta.NodeKind == "html_artifact" && s.sandbox != nil {
		entryURL, sandboxAttr, err := s.sandbox.IssuePublicShareRenderSession(ctx, meta.ID, meta.PasswordVersion, meta.SpaceID, meta.NodeID)
		if err != nil {
			return PublicShareView{}, err
		}
		view.ArtifactURL = entryURL
		view.ArtifactSandbox = sandboxAttr
		s.metrics.Inc("budde_share_gateway_responses_total", "status", "200")
		return view, nil
	}

	allowed := make(map[string]bool, len(meta.IncludedEmbeddedNodeIDs))
	for _, eid := range meta.IncludedEmbeddedNodeIDs {
		allowed[eid] = true
	}
	sanitized, embeds := de.SanitizePublicMarkdown(meta.ContentMD, key, allowed)
	htmlBody, toc, err := de.RenderPublicHTML(sanitized)
	if err != nil {
		return PublicShareView{}, err
	}
	if len(embeds) > 0 && s.sandbox != nil {
		urlMap := make(map[string]struct{ URL, SandboxAttr, Title string }, len(embeds))
		for _, ref := range embeds {
			entryURL, sbxAttr, e := s.sandbox.IssuePublicShareRenderSession(ctx, meta.ID, meta.PasswordVersion, meta.SpaceID, ref.NodeID)
			if e == nil {
				var eTitle string
				_ = s.txr.Pool().QueryRow(ctx, `SELECT title FROM nodes WHERE id = $1`, ref.NodeID).Scan(&eTitle)
				urlMap[ref.NodeID] = struct{ URL, SandboxAttr, Title string }{URL: entryURL, SandboxAttr: sbxAttr, Title: eTitle}
			}
		}
		htmlBody = de.InjectEmbeddedIframes(htmlBody, embeds, urlMap)
	}
	view.HTMLBody = htmlBody
	view.TOC = toc
	s.metrics.Inc("budde_share_gateway_responses_total", "status", "200")
	return view, nil
}

// GetPublicShareRaw returns sanitized GFM Markdown if allow_raw_download is enabled.
func (s *ShareService) GetPublicShareRaw(ctx context.Context, key, cookieVal string) (string, string, error) {
	meta, err := s.ResolvePublicShareByKey(ctx, key)
	if err != nil {
		return "", "", err
	}
	if !s.CheckShareCookie(meta, cookieVal) {
		return "", "", errs.New(errs.ErrUnauthorized, "password required")
	}
	if !meta.AllowRawDownload || meta.NodeKind != "markdown" {
		return "", "", errs.New(errs.ErrSpaceEgressForbidden, "raw download is disabled for this share")
	}
	sanitized, _ := de.SanitizePublicMarkdown(meta.ContentMD, key, nil)
	return sanitized, sanitizeFilename(meta.Title) + ".md", nil
}

// GetPublicShareAsset serves an asset ONLY if strictly referenced by node_asset_refs for this node.
func (s *ShareService) GetPublicShareAsset(ctx context.Context, key, filename, cookieVal string) (PublicShareAsset, error) {
	meta, err := s.ResolvePublicShareByKey(ctx, key)
	if err != nil {
		return PublicShareAsset{}, err
	}
	if !s.CheckShareCookie(meta, cookieVal) {
		return PublicShareAsset{}, errs.New(errs.ErrUnauthorized, "password required")
	}
	// Accept either <sha256>.<ext> or bare <blob_id>.
	hashPart := strings.ToLower(strings.TrimSpace(filename))
	if dot := strings.IndexByte(hashPart, '.'); dot > 0 {
		hashPart = hashPart[:dot]
	}

	var storageKey, mimeType, origName string
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT mb.storage_key, mb.mime_type, mb.original_filename
		FROM node_asset_refs nar
		JOIN media_blobs mb ON mb.id = nar.blob_id
		WHERE nar.node_id = $1 AND nar.space_id = $2
		  AND nar.revision_number IS NULL
		  AND (mb.sha256 = $3 OR mb.id = $4)
		  AND mb.gc_state <> 'deleting'
		LIMIT 1
	`, meta.NodeID, meta.SpaceID, hashPart, strings.TrimSpace(filename)).Scan(&storageKey, &mimeType, &origName)
	if errors.Is(err, pgx.ErrNoRows) {
		return PublicShareAsset{}, errs.New(errs.ErrNotFound, "asset not shared by this document")
	}
	if err != nil {
		return PublicShareAsset{}, err
	}
	data, err := s.blobs.ReadAll(ctx, storageKey)
	if err != nil {
		return PublicShareAsset{}, errs.New(errs.ErrNotFound, "asset blob missing")
	}
	return PublicShareAsset{Data: data, MIMEType: mimeType, Filename: filepath.Base(origName)}, nil
}

func (s *ShareService) checkPasswordRateLimit(shareID, ip string) (blocked bool, globalElevated bool) {
	now := time.Now()
	s.rlMu.Lock()
	defer s.rlMu.Unlock()
	ipKey := shareID + "|" + ip
	var recentIP []time.Time
	for _, ts := range s.ipFails[ipKey] {
		if now.Sub(ts) < 15*time.Minute {
			recentIP = append(recentIP, ts)
		}
	}
	s.ipFails[ipKey] = recentIP
	if len(recentIP) >= 10 {
		return true, true
	}
	var recentGlobal []time.Time
	for _, ts := range s.shareFails[shareID] {
		if now.Sub(ts) < time.Hour {
			recentGlobal = append(recentGlobal, ts)
		}
	}
	s.shareFails[shareID] = recentGlobal
	return false, len(recentGlobal) >= 100
}

func (s *ShareService) recordPasswordFail(ctx context.Context, spaceID, shareID, ip string) bool {
	now := time.Now()
	s.rlMu.Lock()
	if len(s.ipFails) >= 4096 {
		for k, times := range s.ipFails {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= 15*time.Minute {
				delete(s.ipFails, k)
			}
		}
	}
	if len(s.shareFails) >= 4096 {
		for k, times := range s.shareFails {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= time.Hour {
				delete(s.shareFails, k)
			}
		}
	}
	ipKey := shareID + "|" + ip
	s.ipFails[ipKey] = append(s.ipFails[ipKey], now)
	s.shareFails[shareID] = append(s.shareFails[shareID], now)
	globalCount := len(s.shareFails[shareID])
	s.rlMu.Unlock()
	if globalCount == 100 {
		_, _ = s.txr.Pool().Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'share_bruteforce_alert', 'system', 'share_gateway', $2, 'alert', $3)
		`, id.NewULID(), spaceID, fmt.Sprintf(`{"share_id":%q,"fails_1h":%d}`, shareID, globalCount))
	}
	return globalCount >= 100
}

func (s *ShareService) scanShareDTO(row pgx.Row) (ShareDTO, error) {
	var dto ShareDTO
	err := row.Scan(
		&dto.ID, &dto.SpaceID, &dto.NodeID, &dto.ShortCode, &dto.CustomSlug, &dto.ScopeMode, &dto.SnapshotMode,
		&dto.IncludedEmbeddedNodeIDs, &dto.Status, &dto.HasPassword, &dto.PasswordVersion,
		&dto.ExpiresAt, &dto.ShowTOC, &dto.AllowRawDownload, &dto.ViewCount, &dto.LastAccessedAt,
		&dto.CreatedBy, &dto.CreatedAt, &dto.RevokedAt, &dto.RevokeReason,
	)
	if dto.IncludedEmbeddedNodeIDs == nil {
		dto.IncludedEmbeddedNodeIDs = []string{}
	}
	return dto, err
}

func sanitizeFilename(title string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(title) {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', '\r', '\n':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" {
		return "document"
	}
	return out
}
