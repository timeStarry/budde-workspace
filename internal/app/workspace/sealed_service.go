package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
)

// SealNode converts a standard markdown node into a client-side end-to-end encrypted sealed note.
// It scrubs plaintext body/revisions/search-body/links and revokes any active public shares or pending publications.
func (s *NodeService) SealNode(ctx context.Context, nodeID string, req SealNodeRequest, actor Actor) (NodeDetail, error) {
	if req.ExpectedRevision < 1 {
		return NodeDetail{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	if err := dsec.ValidateSealedPayload(req.Payload); err != nil {
		return NodeDetail{}, err
	}
	payloadBytes, err := json.Marshal(req.Payload)
	if err != nil {
		return NodeDetail{}, err
	}
	sum := sha256.Sum256(payloadBytes)
	payloadHash := hex.EncodeToString(sum[:])

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, encMode, oldTitle string
		var curRev int
		var deletedAt *time.Time
		var spaceStatus space.Status
		if err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.node_kind, n.encryption_mode, n.title, n.current_revision, n.deleted_at, s.status
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1
			FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &nodeKind, &encMode, &oldTitle, &curRev, &deletedAt, &spaceStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "node not found")
			}
			return err
		}
		if spaceStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be sealed")
		}
		if nodeKind != "markdown" {
			return errs.New(errs.ErrValidationFailed, "only markdown nodes can be end-to-end encrypted")
		}
		if encMode != dsec.EncryptionModeNone && encMode != "" {
			return errs.New(errs.ErrNodeSealed, "node is already sealed")
		}
		if curRev != req.ExpectedRevision {
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{
				"node_id":           nodeID,
				"expected_revision": req.ExpectedRevision,
				"current_revision":  curRev,
				"latest_revision":   curRev,
			})
		}

		newTitle := oldTitle
		if t := strings.TrimSpace(req.Title); t != "" {
			if len([]rune(t)) > 255 {
				return errs.New(errs.ErrValidationFailed, "title exceeds 255 characters")
			}
			newTitle = t
		}
		newRev := curRev + 1
		if req.Payload.SealedRev != 0 && req.Payload.SealedRev != newRev {
			return errs.New(errs.ErrValidationFailed, "sealed_rev must match target revision")
		}
		if _, err := tx.Exec(ctx, `
			UPDATE public_shares SET status = 'revoked', revoked_at = NOW(), revoke_reason = 'node_sealed'
			WHERE node_id = $1 AND status IN ('active', 'suspended_by_policy')
		`, nodeID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE publish_delivery_logs SET is_aborted = TRUE WHERE node_id = $1
		`, nodeID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE external_publications
			SET delivery_state = 'idle', lease_owner = NULL, lease_expires_at = NULL, updated_at = NOW()
			WHERE node_id = $1 AND delivery_state = 'pending'
		`, nodeID); err != nil {
			return err
		}

		// Purge historical plaintext revision rows so zero plaintext remnants stay at rest
		// while respecting node_revisions' BEFORE UPDATE immutability trigger.
		if _, err := tx.Exec(ctx, `
			DELETE FROM node_revisions
			WHERE node_id = $1
		`, nodeID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE nodes
			SET title = $2,
			    encryption_mode = 'e2ee_passphrase',
			    content_md = NULL,
			    encrypted_payload_json = $3,
			    frontmatter_json = '{}'::jsonb,
			    content_hash = $4,
			    word_count = 0,
			    current_revision = $5,
			    updated_at = NOW()
			WHERE id = $1 AND current_revision = $6
		`, nodeID, newTitle, payloadBytes, payloadHash, newRev, req.ExpectedRevision); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				content_md_snapshot, encrypted_payload_snapshot, frontmatter_snapshot, content_hash,
				is_checkpoint, change_source, author_type, author_id, summary
			) VALUES ($1, $2, $3, $4, $5, NULL, $6, '{}'::jsonb, $7, TRUE, 'web_manual', $8, $9, 'Sealed with client-side E2EE')
		`, id.NewULID(), nodeID, newRev, curRev, newTitle, payloadBytes, payloadHash, actor.Type, actor.ID); err != nil {
			return err
		}

		if err := syncNodeLinksTx(ctx, tx, spaceID, nodeID, nil); err != nil {
			return err
		}
		if err := syncNodeAssetRefsTx(ctx, tx, spaceID, nodeID, newRev, nil); err != nil {
			return err
		}
		if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, "markdown", newTitle, "", "[端到端加密文档]", newRev); err != nil {
			return err
		}
		if err := s.hooks.OnNodeContentSavedTx(ctx, tx, spaceID, nodeID, true); err != nil {
			return err
		}
		auditDetails, _ := json.Marshal(map[string]any{"node_id": nodeID, "revision": newRev})
		if _, err := tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'node_sealed', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, auditDetails); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":          nodeID,
				"current_revision": newRev,
				"encryption_mode":  dsec.EncryptionModeE2EEPassphrase,
				"title":            newTitle,
			})
		}
		return nil
	})
	if err != nil {
		return NodeDetail{}, err
	}
	return s.GetNode(ctx, nodeID)
}

// UpdateSealedNode persists an updated client-encrypted payload under OCC expected_revision.
func (s *NodeService) UpdateSealedNode(ctx context.Context, nodeID string, req UpdateSealedNodeRequest, actor Actor) (NodeDetail, error) {
	if req.ExpectedRevision < 1 {
		return NodeDetail{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	if err := dsec.ValidateSealedPayload(req.Payload); err != nil {
		return NodeDetail{}, err
	}
	payloadBytes, err := json.Marshal(req.Payload)
	if err != nil {
		return NodeDetail{}, err
	}
	sum := sha256.Sum256(payloadBytes)
	payloadHash := hex.EncodeToString(sum[:])

	summary := strings.TrimSpace(req.Summary)
	if summary == "" {
		summary = "Updated encrypted content"
	}
	if len([]rune(summary)) > 240 {
		summary = string([]rune(summary)[:240])
	}

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, encMode, oldTitle string
		var curRev int
		var deletedAt *time.Time
		var spaceStatus space.Status
		if err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.node_kind, n.encryption_mode, n.title, n.current_revision, n.deleted_at, s.status
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1
			FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &nodeKind, &encMode, &oldTitle, &curRev, &deletedAt, &spaceStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "node not found")
			}
			return err
		}
		if spaceStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be edited")
		}
		if nodeKind != "markdown" || encMode != dsec.EncryptionModeE2EEPassphrase {
			return errs.New(errs.ErrValidationFailed, "node is not a sealed note")
		}
		if curRev != req.ExpectedRevision {
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{
				"node_id":           nodeID,
				"expected_revision": req.ExpectedRevision,
				"current_revision":  curRev,
				"latest_revision":   curRev,
			})
		}

		newTitle := oldTitle
		if t := strings.TrimSpace(req.Title); t != "" {
			if len([]rune(t)) > 255 {
				return errs.New(errs.ErrValidationFailed, "title exceeds 255 characters")
			}
			newTitle = t
		}
		newRev := curRev + 1
		if req.Payload.SealedRev != 0 && req.Payload.SealedRev != newRev {
			return errs.New(errs.ErrValidationFailed, "sealed_rev must match target revision")
		}

		if _, err := tx.Exec(ctx, `
			UPDATE nodes
			SET title = $2,
			    encrypted_payload_json = $3,
			    content_hash = $4,
			    current_revision = $5,
			    updated_at = NOW()
			WHERE id = $1 AND current_revision = $6
		`, nodeID, newTitle, payloadBytes, payloadHash, newRev, req.ExpectedRevision); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				content_md_snapshot, encrypted_payload_snapshot, frontmatter_snapshot, content_hash,
				is_checkpoint, change_source, author_type, author_id, summary
			) VALUES ($1, $2, $3, $4, $5, NULL, $6, '{}'::jsonb, $7, TRUE, 'web_manual', $8, $9, $10)
		`, id.NewULID(), nodeID, newRev, curRev, newTitle, payloadBytes, payloadHash, actor.Type, actor.ID, summary); err != nil {
			return err
		}
		if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, "markdown", newTitle, "", "[端到端加密文档]", newRev); err != nil {
			return err
		}
		if err := s.hooks.OnNodeContentSavedTx(ctx, tx, spaceID, nodeID, true); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":          nodeID,
				"current_revision": newRev,
				"encryption_mode":  dsec.EncryptionModeE2EEPassphrase,
				"title":            newTitle,
			})
		}
		return nil
	})
	if err != nil {
		return NodeDetail{}, err
	}
	return s.GetNode(ctx, nodeID)
}

// UnsealNode restores a sealed note back to a standard plaintext markdown node.
func (s *NodeService) UnsealNode(ctx context.Context, nodeID string, req UnsealNodeRequest, actor Actor) (NodeDetail, error) {
	if req.ExpectedRevision < 1 {
		return NodeDetail{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	if len(req.ContentMD) > node.MaxMarkdownBytes {
		return NodeDetail{}, errs.New(errs.ErrPayloadTooLarge, "markdown content exceeds 2 MiB limit")
	}
	analysis := node.AnalyzeMarkdown(req.ContentMD)

	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, encMode, oldTitle string
		var curRev int
		var deletedAt *time.Time
		var spaceStatus space.Status
		if err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.node_kind, n.encryption_mode, n.title, n.current_revision, n.deleted_at, s.status
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1
			FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &nodeKind, &encMode, &oldTitle, &curRev, &deletedAt, &spaceStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "node not found")
			}
			return err
		}
		if spaceStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be unsealed")
		}
		if nodeKind != "markdown" || encMode != dsec.EncryptionModeE2EEPassphrase {
			return errs.New(errs.ErrValidationFailed, "node is not sealed")
		}
		if curRev != req.ExpectedRevision {
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{
				"node_id":           nodeID,
				"expected_revision": req.ExpectedRevision,
				"current_revision":  curRev,
				"latest_revision":   curRev,
			})
		}

		newTitle := oldTitle
		if t := strings.TrimSpace(req.Title); t != "" {
			if len([]rune(t)) > 255 {
				return errs.New(errs.ErrValidationFailed, "title exceeds 255 characters")
			}
			newTitle = t
		}
		newRev := curRev + 1

		if _, err := tx.Exec(ctx, `
			UPDATE nodes
			SET title = $2,
			    encryption_mode = 'none',
			    encrypted_payload_json = NULL,
			    content_md = $3,
			    frontmatter_json = $4,
			    content_hash = $5,
			    word_count = $6,
			    current_revision = $7,
			    updated_at = NOW()
			WHERE id = $1 AND current_revision = $8
		`, nodeID, newTitle, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, analysis.WordCount, newRev, req.ExpectedRevision); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint,
				change_source, author_type, author_id, summary
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE, 'web_manual', $9, $10, 'Unsealed to standard markdown')
		`, id.NewULID(), nodeID, newRev, curRev, newTitle, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actor.Type, actor.ID); err != nil {
			return err
		}
		if err := syncNodeLinksTx(ctx, tx, spaceID, nodeID, analysis.Links); err != nil {
			return err
		}
		if err := syncNodeAssetRefsTx(ctx, tx, spaceID, nodeID, newRev, analysis.AssetRefs); err != nil {
			return err
		}
		if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, "markdown", newTitle, analysis.PlainText, analysis.PlainExcerpt, newRev); err != nil {
			return err
		}
		if err := s.hooks.OnNodeContentSavedTx(ctx, tx, spaceID, nodeID, true); err != nil {
			return err
		}
		auditDetails, _ := json.Marshal(map[string]any{"node_id": nodeID, "revision": newRev})
		if _, err := tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, outcome, details_json)
			VALUES ($1, 'node_unsealed', $2, $3, $4, 'allowed', $5)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, auditDetails); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":          nodeID,
				"current_revision": newRev,
				"encryption_mode":  dsec.EncryptionModeNone,
				"title":            newTitle,
			})
		}
		return nil
	})
	if err != nil {
		return NodeDetail{}, err
	}
	return s.GetNode(ctx, nodeID)
}
