package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	"github.com/timeStarry/budde-workspace/internal/domain/revision"
	"github.com/timeStarry/budde-workspace/internal/domain/search"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

// ListRevisions returns immutable revision summaries for a node, newest first.
func (s *NodeService) ListRevisions(ctx context.Context, nodeID string) ([]NodeRevisionSummary, error) {
	var exists bool
	if err := s.txr.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM nodes WHERE id = $1)`, nodeID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, errs.New(errs.ErrNotFound, "node not found")
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT nr.id, nr.node_id, nr.revision_number, nr.previous_revision, nr.is_checkpoint,
		       nr.change_source, nr.author_type, nr.author_id, nr.summary, nr.created_at,
		       t.id, COALESCE(t.name, ''), COALESCE(t.token_prefix, ''), COALESCE(t.display_name, ''),
		       COALESCE(t.avatar_kind, 'initials'), COALESCE(t.avatar_emoji, ''),
		       COALESCE(t.avatar_color_token, 'blue'), COALESCE(t.avatar_blob_hash, '')
		FROM node_revisions nr
		LEFT JOIN mcp_tokens t ON nr.author_type = 'agent' AND t.id = nr.author_id
		WHERE nr.node_id = $1
		ORDER BY nr.revision_number DESC
	`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]NodeRevisionSummary, 0)
	for rows.Next() {
		var r NodeRevisionSummary
		var tokID *string
		var tokName, tokPrefix, dispName, avKind, avEmoji, avColor, avHash string
		if err := rows.Scan(&r.ID, &r.NodeID, &r.RevisionNumber, &r.PreviousRevision, &r.IsCheckpoint,
			&r.ChangeSource, &r.AuthorType, &r.AuthorID, &r.Summary, &r.CreatedAt,
			&tokID, &tokName, &tokPrefix, &dispName, &avKind, &avEmoji, &avColor, &avHash); err != nil {
			return nil, err
		}
		if r.AuthorType == "agent" && tokID != nil && *tokID != "" {
			prof := &RevisionAuthorProfile{
				DisplayName: dispName,
				TokenName:   tokName,
				TokenPrefix: tokPrefix,
				AvatarKind:  avKind,
				AvatarEmoji: avEmoji,
				ColorToken:  avColor,
			}
			if avKind == "image" && avHash != "" {
				ver := avHash
				if len(ver) > 12 {
					ver = ver[:12]
				}
				prof.AvatarURL = "/api/v1/mcp/tokens/" + *tokID + "/avatar?v=" + ver
			}
			if avKind != "emoji" {
				prof.AvatarEmoji = ""
			}
			r.AuthorProfile = prof
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRevision fetches a single immutable revision snapshot.
func (s *NodeService) GetRevision(ctx context.Context, nodeID string, revNum int) (NodeRevisionDetail, error) {
	var d NodeRevisionDetail
	var fm []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, node_id, revision_number, previous_revision, is_checkpoint,
		       change_source, author_type, author_id, summary, created_at,
		       title_snapshot, content_md_snapshot, frontmatter_snapshot, artifact_bundle_id
		FROM node_revisions
		WHERE node_id = $1 AND revision_number = $2
	`, nodeID, revNum).Scan(
		&d.ID, &d.NodeID, &d.RevisionNumber, &d.PreviousRevision, &d.IsCheckpoint,
		&d.ChangeSource, &d.AuthorType, &d.AuthorID, &d.Summary, &d.CreatedAt,
		&d.TitleSnapshot, &d.ContentMDSnapshot, &fm, &d.ArtifactBundleID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, errs.New(errs.ErrNotFound, "revision not found")
	}
	if err != nil {
		return d, err
	}
	d.FrontmatterJSON = json.RawMessage(fm)
	return d, nil
}

// DiffRevisions returns a unified line diff between two revisions of a markdown node.
func (s *NodeService) DiffRevisions(ctx context.Context, nodeID string, fromRev, toRev int) (string, error) {
	a, err := s.GetRevision(ctx, nodeID, fromRev)
	if err != nil {
		return "", err
	}
	b, err := s.GetRevision(ctx, nodeID, toRev)
	if err != nil {
		return "", err
	}
	oldText := ""
	if a.ContentMDSnapshot != nil {
		oldText = *a.ContentMDSnapshot
	}
	newText := ""
	if b.ContentMDSnapshot != nil {
		newText = *b.ContentMDSnapshot
	}
	return revision.UnifiedDiff(oldText, newText), nil
}

// RevertNode non-destructively reverts a node to target_revision by appending a new rollback checkpoint.
func (s *NodeService) RevertNode(ctx context.Context, nodeID string, req RevertNodeRequest, actor Actor) (NodeDetail, error) {
	if req.ExpectedRevision < 1 || req.TargetRevision < 1 {
		return NodeDetail{}, errs.New(errs.ErrValidationFailed, "expected_revision and target_revision must be >= 1")
	}

	target, err := s.GetRevision(ctx, nodeID, req.TargetRevision)
	if err != nil {
		return NodeDetail{}, err
	}
	var analysis node.MarkdownAnalysis
	if target.ContentMDSnapshot != nil {
		analysis = node.AnalyzeMarkdown(*target.ContentMDSnapshot)
	}

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, encMode string
		var spaceStatus space.Status
		var curRev int
		var deletedAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.node_kind, n.encryption_mode, n.current_revision, n.deleted_at, s.status
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1
			FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &nodeKind, &encMode, &curRev, &deletedAt, &spaceStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		if err != nil {
			return err
		}
		if spaceStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be reverted")
		}
		if encMode != "none" && encMode != "" {
			return errs.New(errs.ErrNodeSealed, "sealed notes cannot be reverted directly; unseal or edit in unlocked view")
		}
		if curRev != req.ExpectedRevision {
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision does not match current_revision", map[string]any{
				"node_id":           nodeID,
				"expected_revision": req.ExpectedRevision,
				"current_revision":  curRev,
				"latest_revision":   curRev,
			})
		}

		newRev := curRev + 1
		revID := id.NewULID()
		summary := "Reverted to r" + itoa(req.TargetRevision)

		if nodeKind == "markdown" {
			if target.ContentMDSnapshot == nil {
				return errs.New(errs.ErrValidationFailed, "target revision has no markdown snapshot")
			}
			if _, err := tx.Exec(ctx, `
				UPDATE nodes
				SET title = $2, content_md = $3, frontmatter_json = $4, content_hash = $5,
				    word_count = $6, current_revision = $7, updated_at = NOW()
				WHERE id = $1
			`, nodeID, target.TitleSnapshot, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, analysis.WordCount, newRev); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO node_revisions (
					id, node_id, revision_number, previous_revision, title_snapshot,
					content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint,
					change_source, author_type, author_id, summary
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE, 'rollback', $9, $10, $11)
			`, revID, nodeID, newRev, curRev, target.TitleSnapshot, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actor.Type, actor.ID, summary); err != nil {
				return err
			}
			if err := syncNodeLinksTx(ctx, tx, spaceID, nodeID, analysis.Links); err != nil {
				return err
			}
			if err := syncNodeAssetRefsTx(ctx, tx, spaceID, nodeID, newRev, analysis.AssetRefs); err != nil {
				return err
			}
			if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, nodeKind, target.TitleSnapshot, analysis.PlainText, analysis.PlainExcerpt, newRev); err != nil {
				return err
			}
		} else {
			if target.ArtifactBundleID == nil {
				return errs.New(errs.ErrValidationFailed, "target revision has no artifact bundle")
			}
			var manifestSHA string
			if err := tx.QueryRow(ctx, `SELECT manifest_sha256 FROM html_artifact_bundles WHERE id = $1 AND space_id = $2`, *target.ArtifactBundleID, spaceID).Scan(&manifestSHA); err != nil {
				return errs.Wrap(errs.ErrNotFound, "target artifact bundle not found in space", err)
			}
			if _, err := tx.Exec(ctx, `
				UPDATE nodes
				SET title = $2, active_artifact_bundle_id = $3, content_hash = $4,
				    current_revision = $5, updated_at = NOW()
				WHERE id = $1
			`, nodeID, target.TitleSnapshot, *target.ArtifactBundleID, manifestSHA, newRev); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO node_revisions (
					id, node_id, revision_number, previous_revision, title_snapshot,
					artifact_bundle_id, content_hash, is_checkpoint,
					change_source, author_type, author_id, summary
				) VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE, 'rollback', $8, $9, $10)
			`, revID, nodeID, newRev, curRev, target.TitleSnapshot, *target.ArtifactBundleID, manifestSHA, actor.Type, actor.ID, summary); err != nil {
				return err
			}
			if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, nodeKind, target.TitleSnapshot, "", "", newRev); err != nil {
				return err
			}
		}

		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":          nodeID,
				"current_revision": newRev,
				"change_source":    "rollback",
			})
		}
		return nil
	})
	if err != nil {
		return NodeDetail{}, err
	}
	return s.GetNode(ctx, nodeID)
}

// GetNodeLinks fetches outbound links and active-source inbound backlinks for nodeID.
func (s *NodeService) GetNodeLinks(ctx context.Context, nodeID string) (NodeLinksResponse, error) {
	res := NodeLinksResponse{
		Outbound: make([]OutboundLink, 0),
		Inbound:  make([]InboundLink, 0),
	}
	outRows, err := s.txr.Pool().Query(ctx, `
		SELECT target_node_id, target_state, display_alias, heading_anchor
		FROM node_links
		WHERE source_node_id = $1
		ORDER BY occurrence_index ASC, id ASC
	`, nodeID)
	if err != nil {
		return res, err
	}
	defer outRows.Close()
	for outRows.Next() {
		var l OutboundLink
		if err := outRows.Scan(&l.TargetNodeID, &l.TargetState, &l.DisplayAlias, &l.HeadingAnchor); err != nil {
			return res, err
		}
		res.Outbound = append(res.Outbound, l)
	}
	if err := outRows.Err(); err != nil {
		return res, err
	}

	inRows, err := s.txr.Pool().Query(ctx, `
		SELECT nl.source_node_id, n.title, nl.context_snippet
		FROM node_links nl
		JOIN nodes n ON n.id = nl.source_node_id
		WHERE nl.target_node_id = $1 AND n.deleted_at IS NULL
		ORDER BY n.updated_at DESC, nl.id ASC
		LIMIT 200
	`, nodeID)
	if err != nil {
		return res, err
	}
	defer inRows.Close()
	for inRows.Next() {
		var l InboundLink
		if err := inRows.Scan(&l.SourceNodeID, &l.Title, &l.ContextSnippet); err != nil {
			return res, err
		}
		res.Inbound = append(res.Inbound, l)
	}
	return res, inRows.Err()
}

// Search executes two-stage index-backed CJK+Latin full-text search across authorized spaces.
// Stage 1 uses the GIN tsv_document index with ts_rank (avoiding BitmapOr cardinality distortion
// that triggers sequential scans on high-match queries). Stage 2 queries the pg_trgm GIN index
// strictly as a fallback when Stage 1 returns fewer than limit hits and len(runes) >= 3.
func (s *NodeService) Search(ctx context.Context, rawQuery, spaceID string, includeArchived bool, limit int) (SearchResponse, error) {
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		return SearchResponse{Items: []SearchHit{}}, nil
	}
	if len(q) > 512 {
		q = q[:512]
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	tokens := search.TokenizeQuery(q)
	if tokens == "" {
		return SearchResponse{Items: []SearchHit{}}, nil
	}
	var spaceFilter *string
	if strings.TrimSpace(spaceID) != "" {
		sid := strings.TrimSpace(spaceID)
		spaceFilter = &sid
	}

	items := make([]SearchHit, 0, limit)
	rows, err := s.txr.Pool().Query(ctx, `
		WITH q AS (SELECT plainto_tsquery('simple', $1) AS tsq)
		SELECT nsi.node_id, nsi.space_id, nsi.node_kind, nsi.title_trgm, nsi.plain_excerpt,
		       ts_rank(nsi.tsv_document, q.tsq) AS score
		FROM node_search_index nsi
		CROSS JOIN q
		JOIN spaces s ON s.id = nsi.space_id
		WHERE nsi.deleted_at IS NULL
		  AND s.status <> 'trashed'
		  AND ($3 OR s.status = 'active')
		  AND ($2::char(26) IS NULL OR nsi.space_id = $2::char(26))
		  AND nsi.tsv_document @@ q.tsq
		ORDER BY score DESC, nsi.updated_at DESC
		LIMIT $4
	`, tokens, spaceFilter, includeArchived, limit)
	if err != nil {
		return SearchResponse{}, err
	}
	seenIDs := make([]string, 0, limit)
	for rows.Next() {
		var h SearchHit
		if err := rows.Scan(&h.NodeID, &h.SpaceID, &h.NodeKind, &h.Title, &h.Snippet, &h.Score); err != nil {
			rows.Close()
			return SearchResponse{}, err
		}
		items = append(items, h)
		seenIDs = append(seenIDs, h.NodeID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return SearchResponse{}, err
	}

	// Stage 2: fuzzy trigram fallback only when FTS didn't fill the page.
	if len(items) < limit && len([]rune(q)) >= 3 {
		remaining := limit - len(items)
		trgmRows, err := s.txr.Pool().Query(ctx, `
			SELECT nsi.node_id, nsi.space_id, nsi.node_kind, nsi.title_trgm, nsi.plain_excerpt,
			       similarity(nsi.title_trgm, $1) * 0.5 AS score
			FROM node_search_index nsi
			JOIN spaces s ON s.id = nsi.space_id
			WHERE nsi.deleted_at IS NULL
			  AND s.status <> 'trashed'
			  AND ($3 OR s.status = 'active')
			  AND ($2::char(26) IS NULL OR nsi.space_id = $2::char(26))
			  AND nsi.title_trgm % $1
			  AND NOT (nsi.node_id = ANY($4))
			ORDER BY score DESC, nsi.updated_at DESC
			LIMIT $5
		`, q, spaceFilter, includeArchived, seenIDs, remaining)
		if err != nil {
			return SearchResponse{}, err
		}
		for trgmRows.Next() {
			var h SearchHit
			if err := trgmRows.Scan(&h.NodeID, &h.SpaceID, &h.NodeKind, &h.Title, &h.Snippet, &h.Score); err != nil {
				trgmRows.Close()
				return SearchResponse{}, err
			}
			items = append(items, h)
		}
		trgmRows.Close()
		if err := trgmRows.Err(); err != nil {
			return SearchResponse{}, err
		}
	}

	return SearchResponse{
		Total: len(items),
		Items: items,
	}, nil
}

// SyncMarkdownDerivedTx updates node_links, node_asset_refs, and node_search_index
// inside an active write transaction after a markdown node revision is committed.
func SyncMarkdownDerivedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID, title string, rev int, analysis node.MarkdownAnalysis) error {
	if err := syncNodeLinksTx(ctx, tx, spaceID, nodeID, analysis.Links); err != nil {
		return err
	}
	if err := syncNodeAssetRefsTx(ctx, tx, spaceID, nodeID, rev, analysis.AssetRefs); err != nil {
		return err
	}
	return upsertSearchIndexTx(ctx, tx, nodeID, spaceID, "markdown", title, analysis.PlainText, analysis.PlainExcerpt, rev)
}

func upsertSearchIndexTx(ctx context.Context, tx pgx.Tx, nodeID, spaceID, nodeKind, title, plainText, excerpt string, rev int) error {
	tokTitle := search.Tokenize(title)
	tokBody := search.Tokenize(plainText)
	_, err := tx.Exec(ctx, `
		INSERT INTO node_search_index (node_id, space_id, node_kind, title_trgm, plain_excerpt, tsv_document, indexed_rev, deleted_at, updated_at)
		VALUES (
			$1, $2, $3, $4, $5,
			setweight(to_tsvector('simple', $6), 'A') || setweight(to_tsvector('simple', $7), 'B'),
			$8, NULL, NOW()
		)
		ON CONFLICT (node_id) DO UPDATE SET
			space_id      = EXCLUDED.space_id,
			node_kind     = EXCLUDED.node_kind,
			title_trgm    = EXCLUDED.title_trgm,
			plain_excerpt = EXCLUDED.plain_excerpt,
			tsv_document  = EXCLUDED.tsv_document,
			indexed_rev   = EXCLUDED.indexed_rev,
			deleted_at    = NULL,
			updated_at    = NOW()
	`, nodeID, spaceID, nodeKind, title, excerpt, tokTitle, tokBody, rev)
	return err
}

func syncNodeLinksTx(ctx context.Context, tx pgx.Tx, sourceSpaceID, sourceNodeID string, links []node.ExtractedLink) error {
	if _, err := tx.Exec(ctx, `DELETE FROM node_links WHERE source_node_id = $1`, sourceNodeID); err != nil {
		return err
	}
	for _, l := range links {
		var targetState string
		var deletedAt *time.Time
		err := tx.QueryRow(ctx, `SELECT deleted_at FROM nodes WHERE id = $1`, l.TargetNodeID).Scan(&deletedAt)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			targetState = "purged"
		case err != nil:
			return err
		case deletedAt != nil:
			targetState = "trashed"
		default:
			targetState = "active"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_links (id, source_space_id, source_node_id, target_node_id, target_state, display_alias, heading_anchor, context_snippet, occurrence_index)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (source_node_id, target_node_id, occurrence_index) DO NOTHING
		`, id.NewULID(), sourceSpaceID, sourceNodeID, l.TargetNodeID, targetState, l.DisplayAlias, l.HeadingAnchor, l.ContextSnippet, l.OccurrenceIndex); err != nil {
			return err
		}
	}
	return nil
}

func syncNodeAssetRefsTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, revisionNumber int, refs []node.ExtractedAssetRef) error {
	if _, err := tx.Exec(ctx, `
		DELETE FROM node_asset_refs
		WHERE node_id = $1 AND revision_number IS NULL AND ref_source IN ('markdown_body', 'frontmatter')
	`, nodeID); err != nil {
		return err
	}
	for _, r := range refs {
		var blobID string
		err := tx.QueryRow(ctx, `
			SELECT id FROM media_blobs
			WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting'
			LIMIT 1
		`, spaceID, r.SHA256).Scan(&blobID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		// Revive unreferenced blob if newly referenced.
		_, _ = tx.Exec(ctx, `
			UPDATE media_blobs
			SET gc_state = 'active', unreferenced_since = NULL, grace_until = NOW() + INTERVAL '24 hours'
			WHERE id = $1 AND gc_state = 'unreferenced'
		`, blobID)

		// Live ref (revision_number = NULL)
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_asset_refs (id, space_id, node_id, revision_number, blob_id, ref_source, logical_path)
			VALUES ($1, $2, $3, NULL, $4, $5, $6)
			ON CONFLICT (node_id, revision_number, blob_id, ref_source, logical_path) DO NOTHING
		`, id.NewULID(), spaceID, nodeID, blobID, r.RefSource, r.LogicalPath); err != nil {
			return err
		}
		// Historical ref pinned to revision_number
		if revisionNumber > 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO node_asset_refs (id, space_id, node_id, revision_number, blob_id, ref_source, logical_path)
				VALUES ($1, $2, $3, $4, $5, $6, $7)
				ON CONFLICT (node_id, revision_number, blob_id, ref_source, logical_path) DO NOTHING
			`, id.NewULID(), spaceID, nodeID, revisionNumber, blobID, r.RefSource, r.LogicalPath); err != nil {
				return err
			}
		}
	}
	return nil
}

// Keep unused import check satisfied if postgres package helpers are called from sibling files.
var _ = postgres.AcquireSpaceTreeLock

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
