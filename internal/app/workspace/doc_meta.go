package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
)

const MaxDocMetaBytes = 16 * 1024

var (
	validDocTypes = map[string]bool{
		"document":      true,
		"note":          true,
		"spec":          true,
		"journal":       true,
		"artifact_page": true,
		"canvas":        true,
	}
	validCoverGradients = map[string]bool{
		"ocean":    true,
		"sunset":   true,
		"forest":   true,
		"slate":    true,
		"aurora":   true,
		"amber":    true,
		"rose":     true,
		"midnight": true,
	}
	coverAssetRefRE = regexp.MustCompile(`^assets/([0-9a-f]{2})/([0-9a-f]{64})\.[a-z0-9]{1,16}$`)
)

// ValidateDocType normalizes and checks a document type identifier.
func ValidateDocType(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if t == "" {
		return "document", nil
	}
	if !validDocTypes[t] {
		return "", errs.New(errs.ErrValidationFailed, "invalid doc_type; must be document, note, spec, journal, artifact_page, or canvas")
	}
	return t, nil
}

// ValidateCover validates a cover banner descriptor and returns its normalized copy plus asset SHA-256 (if type=asset).
func ValidateCover(c *DocumentCover) (*DocumentCover, string, error) {
	if c == nil {
		return nil, "", nil
	}
	out := &DocumentCover{
		Type:      strings.ToLower(strings.TrimSpace(c.Type)),
		Preset:    strings.ToLower(strings.TrimSpace(c.Preset)),
		AssetRef:  strings.TrimSpace(c.AssetRef),
		PositionY: c.PositionY,
	}
	if out.PositionY == 0 {
		out.PositionY = 50
	}
	if out.PositionY < 0 {
		out.PositionY = 0
	}
	if out.PositionY > 100 {
		out.PositionY = 100
	}

	switch out.Type {
	case "gradient":
		if !validCoverGradients[out.Preset] {
			return nil, "", errs.New(errs.ErrValidationFailed, "invalid cover gradient preset")
		}
		out.AssetRef = ""
		return out, "", nil
	case "asset":
		m := coverAssetRefRE.FindStringSubmatch(out.AssetRef)
		if m == nil {
			return nil, "", errs.New(errs.ErrValidationFailed, "invalid cover asset_ref format")
		}
		out.Preset = ""
		return out, m[2], nil
	default:
		return nil, "", errs.New(errs.ErrValidationFailed, "cover type must be gradient or asset")
	}
}

// ValidateMeta marshals and validates document meta_json (max 16 KiB, no NUL bytes).
func ValidateMeta(m map[string]any) ([]byte, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, errs.New(errs.ErrValidationFailed, "invalid meta JSON")
	}
	if len(b) > MaxDocMetaBytes {
		return nil, errs.New(errs.ErrValidationFailed, "meta exceeds 16 KiB limit")
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return nil, errs.New(errs.ErrValidationFailed, "meta contains disallowed NUL byte")
	}
	return b, nil
}

// syncCoverAssetRefTx maintains the live node_asset_refs entry with ref_source='cover'
// so GC, cross-space moves, public shares, sync mirrors, and portable exports all preserve cover images.
func syncCoverAssetRefTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, cover *DocumentCover) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM node_asset_refs
		WHERE node_id = $1 AND revision_number IS NULL AND ref_source = 'cover'
	`, nodeID); err != nil {
		return err
	}
	if cover == nil || cover.Type != "asset" || cover.AssetRef == "" {
		return nil
	}
	m := coverAssetRefRE.FindStringSubmatch(cover.AssetRef)
	if m == nil {
		return errs.New(errs.ErrValidationFailed, "invalid cover asset_ref format")
	}
	sha := m[2]
	var blobID string
	err := tx.QueryRow(ctx, `
		SELECT id FROM media_blobs
		WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting'
		LIMIT 1
	`, spaceID, sha).Scan(&blobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errs.New(errs.ErrValidationFailed, "cover image asset not found in this space")
	}
	if err != nil {
		return err
	}
	_, _ = tx.Exec(ctx, `
		UPDATE media_blobs
		SET gc_state = 'active', unreferenced_since = NULL, grace_until = NOW() + INTERVAL '24 hours'
		WHERE id = $1 AND gc_state = 'unreferenced'
	`, blobID)
	_, err = tx.Exec(ctx, `
		INSERT INTO node_asset_refs (id, space_id, node_id, revision_number, blob_id, ref_source, logical_path)
		VALUES ($1, $2, $3, NULL, $4, 'cover', $5)
		ON CONFLICT (node_id, revision_number, blob_id, ref_source, logical_path) DO NOTHING
	`, id.NewULID(), spaceID, nodeID, blobID, cover.AssetRef)
	return err
}
