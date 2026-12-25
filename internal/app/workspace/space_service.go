package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/fracindex"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

// SpaceService manages Space trust domains, egress policies, archiving, and safe deletion.
type SpaceService struct {
	txr    *postgres.TxRunner
	events EventPublisher
	hooks  NodeMutationHooks
}

// NewSpaceService constructs a SpaceService.
func NewSpaceService(txr *postgres.TxRunner, events EventPublisher, hooks NodeMutationHooks) *SpaceService {
	if hooks == nil {
		hooks = NoopHooks{}
	}
	return &SpaceService{txr: txr, events: events, hooks: hooks}
}

// CreateSpaceRequest defines input to create a Space.
type CreateSpaceRequest struct {
	Name         string             `json:"name"`
	Slug         string             `json:"slug"`
	Description  string             `json:"description"`
	PolicyPreset space.PolicyPreset `json:"policy_preset"`
	Icon         *space.Icon        `json:"icon"`
}

// UpdateSpaceRequest defines input to update Space metadata, ordering, or modules.
type UpdateSpaceRequest struct {
	Name           *string               `json:"name"`
	Description    *string               `json:"description"`
	SortOrder      *string               `json:"sort_order"`
	Icon           *space.Icon           `json:"icon"`
	EnabledModules *space.EnabledModules `json:"enabled_modules"`
}

// UpdateEgressPolicyRequest updates Space egress_policy under optimistic concurrency.
type UpdateEgressPolicyRequest struct {
	ExpectedPolicyVersion     int64              `json:"expected_policy_version"`
	PolicyPreset              space.PolicyPreset `json:"policy_preset,omitempty"`
	EgressPolicy              space.EgressPolicy `json:"egress_policy"`
	CascadeAction             string             `json:"cascade_action"` // "suspend" | "revoke_all"
	ConfirmDetachPublications bool               `json:"confirm_detach_publications"`
	AllowOneTimeUnpublish     bool               `json:"allow_one_time_unpublish"`
}

// ListSpaces lists all non-trashed spaces (or including trashed when requested).
func (s *SpaceService) ListSpaces(ctx context.Context, includeTrashed bool) ([]space.Space, error) {
	query := `
		SELECT id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
		       policy_version, enabled_modules, lifecycle_config_version, status,
		       archived_at, deleted_at, purge_after_at, created_at, updated_at
		FROM spaces
		WHERE ($1 OR status <> 'trashed')
		ORDER BY sort_order ASC, id ASC
	`
	rows, err := s.txr.Pool().Query(ctx, query, includeTrashed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]space.Space, 0)
	for rows.Next() {
		sp, err := scanSpace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// GetSpace loads a single space by ID.
func (s *SpaceService) GetSpace(ctx context.Context, spaceID string) (space.Space, error) {
	row := s.txr.Pool().QueryRow(ctx, `
		SELECT id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
		       policy_version, enabled_modules, lifecycle_config_version, status,
		       archived_at, deleted_at, purge_after_at, created_at, updated_at
		FROM spaces WHERE id = $1
	`, spaceID)
	sp, err := scanSpace(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return space.Space{}, errs.New(errs.ErrNotFound, "space not found")
	}
	return sp, err
}

// CreateSpace creates a new Space defaulting to strict_private policy.
func (s *SpaceService) CreateSpace(ctx context.Context, req CreateSpaceRequest, actor Actor) (space.Space, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" || len([]rune(name)) > 80 {
		return space.Space{}, errs.New(errs.ErrValidationFailed, "space name must be 1..80 characters")
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if err := space.ValidateSlug(slug); err != nil {
		return space.Space{}, err
	}
	desc := strings.TrimSpace(req.Description)
	if len([]rune(desc)) > 500 {
		return space.Space{}, errs.New(errs.ErrValidationFailed, "description exceeds 500 characters")
	}
	preset := req.PolicyPreset
	if preset == "" {
		preset = space.PresetStrictPrivate
	}
	if err := space.ValidatePreset(preset); err != nil {
		return space.Space{}, err
	}
	icon := &space.Icon{Type: "lucide", Value: "book-open", ColorToken: "blue"}
	if req.Icon != nil {
		validated, err := space.ValidateIcon(req.Icon, true)
		if err != nil {
			return space.Space{}, err
		}
		icon = validated
	}
	policy := space.DefaultPolicy(preset)
	policyJSON, _ := json.Marshal(policy)
	iconJSON, _ := json.Marshal(icon)
	spaceID := id.NewULID()

	var created space.Space
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var maxSort string
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), '') FROM spaces WHERE status <> 'trashed'`).Scan(&maxSort)
		nextSort, err := fracindex.Between(maxSort, "")
		if err != nil {
			return err
		}
		var slugExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spaces WHERE slug = $1 AND status <> 'trashed')`, slug).Scan(&slugExists); err != nil {
			return err
		}
		if slugExists {
			return errs.New(errs.ErrPolicyVersionConflict, "space slug already exists")
		}
		row := tx.QueryRow(ctx, `
			INSERT INTO spaces (id, slug, name, description, icon, sort_order, policy_preset, egress_policy)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			          policy_version, enabled_modules, lifecycle_config_version, status,
			          archived_at, deleted_at, purge_after_at, created_at, updated_at
		`, spaceID, slug, name, desc, iconJSON, nextSort, string(preset), policyJSON)
		created, err = scanSpace(row)
		if err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "space.created", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"space_id": spaceID, "slug": slug})
		}
		return nil
	})
	return created, err
}

// UpdateSpace updates metadata, ordering, icon, or enabled_modules.
func (s *SpaceService) UpdateSpace(ctx context.Context, spaceID string, req UpdateSpaceRequest, actor Actor) (space.Space, error) {
	var updated space.Space
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		cur, err := scanSpace(tx.QueryRow(ctx, `
			SELECT id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			       policy_version, enabled_modules, lifecycle_config_version, status,
			       archived_at, deleted_at, purge_after_at, created_at, updated_at
			FROM spaces WHERE id = $1 FOR UPDATE
		`, spaceID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "space not found")
			}
			return err
		}
		if cur.Status == space.StatusTrashed {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "trashed space cannot be modified")
		}
		if req.Name != nil {
			n := strings.TrimSpace(*req.Name)
			if n == "" || len([]rune(n)) > 80 {
				return errs.New(errs.ErrValidationFailed, "space name must be 1..80 characters")
			}
			cur.Name = n
		}
		if req.Description != nil {
			d := strings.TrimSpace(*req.Description)
			if len([]rune(d)) > 500 {
				return errs.New(errs.ErrValidationFailed, "description exceeds 500 characters")
			}
			cur.Description = d
		}
		if req.SortOrder != nil {
			so := strings.TrimSpace(*req.SortOrder)
			if so == "" || len(so) > 64 {
				return errs.New(errs.ErrValidationFailed, "invalid sort_order")
			}
			cur.SortOrder = so
		}
		if req.Icon != nil {
			validated, err := space.ValidateIcon(req.Icon, true)
			if err != nil {
				return err
			}
			cur.Icon = *validated
		}
		prevLifecycle := cur.EnabledModules.Lifecycle
		if req.EnabledModules != nil {
			cur.EnabledModules = *req.EnabledModules
		}
		iconJSON, _ := json.Marshal(cur.Icon)
		modJSON, _ := json.Marshal(cur.EnabledModules)
		updated, err = scanSpace(tx.QueryRow(ctx, `
			UPDATE spaces
			SET name = $2, description = $3, icon = $4, sort_order = $5,
			    enabled_modules = $6, updated_at = NOW()
			WHERE id = $1
			RETURNING id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			          policy_version, enabled_modules, lifecycle_config_version, status,
			          archived_at, deleted_at, purge_after_at, created_at, updated_at
		`, spaceID, cur.Name, cur.Description, iconJSON, cur.SortOrder, modJSON))
		if err != nil {
			return err
		}
		if !prevLifecycle && cur.EnabledModules.Lifecycle {
			if err := s.hooks.OnSpaceLifecycleEnabledTx(ctx, tx, spaceID); err != nil {
				return err
			}
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "space.updated", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"space_id": spaceID})
		}
		return nil
	})
	return updated, err
}

// UpdateEgressPolicy updates egress_policy with FOR UPDATE + policy_version OCC.
func (s *SpaceService) UpdateEgressPolicy(ctx context.Context, spaceID string, req UpdateEgressPolicyRequest, actor Actor) (space.Space, error) {
	targetPreset := space.PresetCustom
	if req.PolicyPreset != "" {
		if err := space.ValidatePreset(req.PolicyPreset); err != nil {
			return space.Space{}, err
		}
		targetPreset = req.PolicyPreset
	}
	normPolicy, err := space.NormalizePolicy(req.EgressPolicy)
	if err != nil {
		return space.Space{}, err
	}
	var updated space.Space
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		cur, err := scanSpace(tx.QueryRow(ctx, `
			SELECT id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			       policy_version, enabled_modules, lifecycle_config_version, status,
			       archived_at, deleted_at, purge_after_at, created_at, updated_at
			FROM spaces WHERE id = $1 FOR UPDATE
		`, spaceID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "space not found")
			}
			return err
		}
		if cur.Status == space.StatusTrashed {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "trashed space policy cannot be updated")
		}
		if cur.PolicyVersion != req.ExpectedPolicyVersion {
			return errs.WithDetails(errs.ErrPolicyVersionConflict, "policy_version mismatch", map[string]any{
				"expected_policy_version": req.ExpectedPolicyVersion,
				"current_policy_version":  cur.PolicyVersion,
			})
		}
		if err := s.hooks.OnSpacePolicyUpdatingTx(ctx, tx, SpacePolicyChange{
			SpaceID:                   spaceID,
			OldPolicy:                 cur.EgressPolicy,
			NewPolicy:                 normPolicy,
			CascadeAction:             req.CascadeAction,
			ConfirmDetachPublications: req.ConfirmDetachPublications,
			AllowOneTimeUnpublish:     req.AllowOneTimeUnpublish,
			Actor:                     actor,
		}); err != nil {
			return err
		}
		policyJSON, _ := json.Marshal(normPolicy)
		updated, err = scanSpace(tx.QueryRow(ctx, `
			UPDATE spaces
			SET egress_policy = $2, policy_preset = $3, policy_version = policy_version + 1, updated_at = NOW()
			WHERE id = $1
			RETURNING id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			          policy_version, enabled_modules, lifecycle_config_version, status,
			          archived_at, deleted_at, purge_after_at, created_at, updated_at
		`, spaceID, policyJSON, string(targetPreset)))
		if err != nil {
			return err
		}
		detailsJSON, _ := json.Marshal(map[string]any{
			"old_policy_version": cur.PolicyVersion,
			"new_policy_version": updated.PolicyVersion,
			"cascade_action":     req.CascadeAction,
		})
		_, err = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'egress_policy_changed', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, detailsJSON)
		return err
	})
	return updated, err
}

// ArchiveSpace transitions an active space to read-only archived state.
func (s *SpaceService) ArchiveSpace(ctx context.Context, spaceID string, actor Actor) (space.Space, error) {
	var updated space.Space
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		cur, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if cur.Status != space.StatusActive {
			return errs.New(errs.ErrValidationFailed, "only active spaces can be archived")
		}
		if err := ensureNotLastActiveSpace(ctx, tx); err != nil {
			return err
		}
		updated, err = scanSpace(tx.QueryRow(ctx, `
			UPDATE spaces SET status = 'archived', archived_at = NOW(), updated_at = NOW()
			WHERE id = $1
			RETURNING id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			          policy_version, enabled_modules, lifecycle_config_version, status,
			          archived_at, deleted_at, purge_after_at, created_at, updated_at
		`, spaceID))
		if err != nil {
			return err
		}
		if err := s.hooks.OnSpaceArchivedTx(ctx, tx, spaceID); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "space.archived", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"space_id": spaceID})
		}
		return nil
	})
	return updated, err
}

// UnarchiveSpace restores an archived space back to active state.
func (s *SpaceService) UnarchiveSpace(ctx context.Context, spaceID string, actor Actor) (space.Space, error) {
	var updated space.Space
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		cur, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if cur.Status != space.StatusArchived {
			return errs.New(errs.ErrValidationFailed, "space is not archived")
		}
		updated, err = scanSpace(tx.QueryRow(ctx, `
			UPDATE spaces SET status = 'active', archived_at = NULL, updated_at = NOW()
			WHERE id = $1
			RETURNING id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			          policy_version, enabled_modules, lifecycle_config_version, status,
			          archived_at, deleted_at, purge_after_at, created_at, updated_at
		`, spaceID))
		if err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "space.unarchived", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"space_id": spaceID})
		}
		return nil
	})
	return updated, err
}

// DeletePreflight inspects impact counts before space soft deletion.
func (s *SpaceService) DeletePreflight(ctx context.Context, spaceID string) (SpaceDeletePreflight, error) {
	res := SpaceDeletePreflight{SpaceID: spaceID}
	var exists bool
	if err := s.txr.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spaces WHERE id = $1)`, spaceID).Scan(&exists); err != nil {
		return res, err
	}
	if !exists {
		return res, errs.New(errs.ErrNotFound, "space not found")
	}
	_ = s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM nodes WHERE space_id = $1 AND deleted_at IS NULL`, spaceID).Scan(&res.ActiveNodeCount)
	_ = s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM nodes WHERE space_id = $1 AND deleted_at IS NOT NULL`, spaceID).Scan(&res.TrashedNodeCount)
	_ = s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM media_blobs WHERE space_id = $1 AND gc_state <> 'deleting'`, spaceID).Scan(&res.MediaBlobCount)
	return res, nil
}

// SoftDeleteSpace moves a space to trashed state after exact name confirmation.
func (s *SpaceService) SoftDeleteSpace(ctx context.Context, spaceID, confirmName string, actor Actor) (space.Space, error) {
	var updated space.Space
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		cur, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if cur.Status == space.StatusTrashed {
			return errs.New(errs.ErrValidationFailed, "space is already trashed")
		}
		if strings.TrimSpace(confirmName) != cur.Name {
			return errs.New(errs.ErrValidationFailed, "confirm_space_name does not match space name")
		}
		if cur.Status == space.StatusActive {
			if err := ensureNotLastActiveSpace(ctx, tx); err != nil {
				return err
			}
		}
		updated, err = scanSpace(tx.QueryRow(ctx, `
			UPDATE spaces
			SET status = 'trashed', archived_at = NULL, deleted_at = NOW(),
			    purge_after_at = NOW() + INTERVAL '30 days', updated_at = NOW()
			WHERE id = $1
			RETURNING id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			          policy_version, enabled_modules, lifecycle_config_version, status,
			          archived_at, deleted_at, purge_after_at, created_at, updated_at
		`, spaceID))
		if err != nil {
			return err
		}
		if err := s.hooks.OnSpaceTrashedTx(ctx, tx, spaceID); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "space.trashed", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"space_id": spaceID})
		}
		return nil
	})
	return updated, err
}

// RestoreSpace restores a trashed space, appending a deterministic suffix if its slug collides.
func (s *SpaceService) RestoreSpace(ctx context.Context, spaceID string, actor Actor) (space.Space, bool, error) {
	var updated space.Space
	renamed := false
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		cur, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if cur.Status != space.StatusTrashed {
			return errs.New(errs.ErrValidationFailed, "space is not trashed")
		}
		newSlug := cur.Slug
		var collision bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spaces WHERE slug = $1 AND status <> 'trashed' AND id <> $2)`, cur.Slug, spaceID).Scan(&collision); err != nil {
			return err
		}
		if collision {
			suffix := "-restored-" + strings.ToLower(id.NewShortCode(4))
			head := cur.Slug
			if len(head)+len(suffix) > 64 {
				head = strings.TrimRight(head[:64-len(suffix)], "-")
			}
			newSlug = head + suffix
			renamed = true
		}
		updated, err = scanSpace(tx.QueryRow(ctx, `
			UPDATE spaces
			SET slug = $2, status = 'active', archived_at = NULL, deleted_at = NULL, purge_after_at = NULL, updated_at = NOW()
			WHERE id = $1
			RETURNING id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			          policy_version, enabled_modules, lifecycle_config_version, status,
			          archived_at, deleted_at, purge_after_at, created_at, updated_at
		`, spaceID, newSlug))
		if err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "space.restored", &spaceID, actor.OriginClientID, actor.Type, map[string]any{"space_id": spaceID, "slug_renamed": renamed})
		}
		return nil
	})
	return updated, renamed, err
}

// PurgeSpace permanently deletes a space using the strict bottom-up ordering from DESIGN-05 §3.2.
// Inbound cross-space node_links are marked 'purged', and all space media storage keys are enqueued
// into pending_blob_deletions before deleting media_blobs and spaces.
func (s *SpaceService) PurgeSpace(ctx context.Context, spaceID, confirmName string, actor Actor) error {
	var purgedNodeIDs []string
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := postgres.AcquireSpaceTreeLock(ctx, tx, spaceID); err != nil {
			return err
		}
		cur, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if cur.Status != space.StatusTrashed {
			return errs.New(errs.ErrValidationFailed, "space must be trashed before permanent purge")
		}
		if strings.TrimSpace(confirmName) != cur.Name {
			return errs.New(errs.ErrValidationFailed, "confirm_space_name does not match space name")
		}

		// Collect node IDs belonging strictly to this space.
		rows, err := tx.Query(ctx, `SELECT id FROM nodes WHERE space_id = $1`, spaceID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var nid string
			if err := rows.Scan(&nid); err != nil {
				rows.Close()
				return err
			}
			purgedNodeIDs = append(purgedNodeIDs, nid)
		}
		rows.Close()

		// 1. Mark inbound cross-space links as purged and delete outbound links.
		if len(purgedNodeIDs) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE node_links SET target_state = 'purged' WHERE target_node_id = ANY($1)`, purgedNodeIDs); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM node_links WHERE source_node_id = ANY($1)`, purgedNodeIDs); err != nil {
				return err
			}
			// 2. Break circular FK nodes.active_artifact_bundle_id -> html_artifact_bundles.
			if _, err := tx.Exec(ctx, `UPDATE nodes SET active_artifact_bundle_id = NULL WHERE space_id = $1`, spaceID); err != nil {
				return err
			}
			// 3. Delete immutable revisions, artifact entries, asset refs, bundles, search index, nodes.
			if _, err := tx.Exec(ctx, `DELETE FROM node_revisions WHERE node_id = ANY($1)`, purgedNodeIDs); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM artifact_file_entries WHERE space_id = $1`, spaceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_asset_refs WHERE space_id = $1`, spaceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM html_artifact_bundles WHERE space_id = $1`, spaceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM artifact_staging_uploads WHERE space_id = $1`, spaceID); err != nil {
			return err
		}
		if len(purgedNodeIDs) > 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM node_search_index WHERE node_id = ANY($1)`, purgedNodeIDs); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM nodes WHERE space_id = $1`, spaceID); err != nil {
			return err
		}

		// 4. Enqueue physical storage keys for safe async deletion.
		blobRows, err := tx.Query(ctx, `SELECT storage_key FROM media_blobs WHERE space_id = $1`, spaceID)
		if err != nil {
			return err
		}
		var keys []string
		for blobRows.Next() {
			var k string
			if err := blobRows.Scan(&k); err != nil {
				blobRows.Close()
				return err
			}
			keys = append(keys, k)
		}
		blobRows.Close()
		for _, k := range keys {
			if _, err := tx.Exec(ctx, `
				INSERT INTO pending_blob_deletions (id, storage_key, space_id)
				VALUES ($1, $2, $3)
				ON CONFLICT (storage_key) DO NOTHING
			`, id.NewULID(), k, spaceID); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `DELETE FROM media_blobs WHERE space_id = $1`, spaceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM spaces WHERE id = $1`, spaceID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome)
			VALUES ($1, 'space_purged', $2, $3, $4, 'allowed')
		`, id.NewULID(), actor.Type, actor.ID, spaceID); err != nil {
			return err
		}
		if len(purgedNodeIDs) > 0 {
			if err := s.hooks.OnNodePurgedTx(ctx, tx, NodePurgedEvent{NodeIDs: purgedNodeIDs, SpaceID: spaceID}); err != nil {
				return err
			}
		}
		return nil
	})
	return err
}

func lockSpace(ctx context.Context, tx pgx.Tx, spaceID string) (space.Space, error) {
	sp, err := scanSpace(tx.QueryRow(ctx, `
		SELECT id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
		       policy_version, enabled_modules, lifecycle_config_version, status,
		       archived_at, deleted_at, purge_after_at, created_at, updated_at
		FROM spaces WHERE id = $1 FOR UPDATE
	`, spaceID))
	if errors.Is(err, pgx.ErrNoRows) {
		return space.Space{}, errs.New(errs.ErrNotFound, "space not found")
	}
	return sp, err
}

func ensureNotLastActiveSpace(ctx context.Context, tx pgx.Tx) error {
	var activeCount int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM spaces WHERE status = 'active'`).Scan(&activeCount); err != nil {
		return err
	}
	if activeCount <= 1 {
		return errs.New(errs.ErrPolicyVersionConflict, "cannot archive or delete the last active space")
	}
	return nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanSpace(row scannable) (space.Space, error) {
	var sp space.Space
	var iconRaw, policyRaw, modRaw []byte
	var preset string
	var status string
	var archivedAt, deletedAt, purgeAfterAt *time.Time
	err := row.Scan(
		&sp.ID, &sp.Slug, &sp.Name, &sp.Description, &iconRaw, &sp.SortOrder, &preset, &policyRaw,
		&sp.PolicyVersion, &modRaw, &sp.LifecycleConfigVersion, &status,
		&archivedAt, &deletedAt, &purgeAfterAt, &sp.CreatedAt, &sp.UpdatedAt,
	)
	if err != nil {
		return sp, err
	}
	sp.PolicyPreset = space.PolicyPreset(preset)
	sp.Status = space.Status(status)
	sp.ArchivedAt = archivedAt
	sp.DeletedAt = deletedAt
	sp.PurgeAfterAt = purgeAfterAt
	if err := json.Unmarshal(iconRaw, &sp.Icon); err != nil {
		return sp, fmt.Errorf("decode space icon: %w", err)
	}
	if err := json.Unmarshal(policyRaw, &sp.EgressPolicy); err != nil {
		return sp, fmt.Errorf("decode space egress_policy: %w", err)
	}
	if sp.EgressPolicy.AllowedPublishTargets == nil {
		sp.EgressPolicy.AllowedPublishTargets = []string{}
	}
	if err := json.Unmarshal(modRaw, &sp.EnabledModules); err != nil {
		return sp, fmt.Errorf("decode space enabled_modules: %w", err)
	}
	return sp, nil
}
