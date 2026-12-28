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
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	dsec "github.com/timeStarry/budde-workspace/internal/domain/secret"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

// NodeService orchestrates recursive document tree CRUD, OCC saves, cross-space moves,
// trash/restore, bottom-up purge, revisions, backlinks, and search.
type NodeService struct {
	txr    *postgres.TxRunner
	events EventPublisher
	blobs  BlobCopier
	hooks  NodeMutationHooks
}

// NewNodeService constructs a NodeService.
func NewNodeService(txr *postgres.TxRunner, events EventPublisher, blobs BlobCopier, hooks NodeMutationHooks) *NodeService {
	if hooks == nil {
		hooks = NoopHooks{}
	}
	return &NodeService{txr: txr, events: events, blobs: blobs, hooks: hooks}
}

// GetTree returns the recursive document tree summary for a single space.
func (s *NodeService) GetTree(ctx context.Context, spaceID string, parentID *string, depth int) (TreeResponse, error) {
	var totalActive int
	if err := s.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM nodes WHERE space_id = $1 AND deleted_at IS NULL`, spaceID).Scan(&totalActive); err != nil {
		return TreeResponse{}, err
	}
	var exists bool
	var modRaw []byte
	if err := s.txr.Pool().QueryRow(ctx, `SELECT TRUE, enabled_modules FROM spaces WHERE id = $1 AND status <> 'trashed'`, spaceID).Scan(&exists, &modRaw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return TreeResponse{}, errs.New(errs.ErrNotFound, "space not found")
		}
		return TreeResponse{}, err
	}
	var mods space.EnabledModules
	_ = json.Unmarshal(modRaw, &mods)

	var rows pgx.Rows
	var err error
	if parentID == nil && depth <= 0 && totalActive <= 1000 {
		rows, err = s.txr.Pool().Query(ctx, `
			SELECT id, space_id, parent_id, node_kind, doc_type, item_type_id, title, slug, icon, sort_order,
			       current_revision, encryption_mode, has_children, updated_at
			FROM nodes
			WHERE space_id = $1 AND deleted_at IS NULL
			ORDER BY sort_order ASC, id ASC
		`, spaceID)
	} else {
		if depth <= 0 {
			depth = 2
		}
		if depth > node.MaxTreeDepth {
			depth = node.MaxTreeDepth
		}
		rows, err = s.txr.Pool().Query(ctx, `
			WITH RECURSIVE tree AS (
				SELECT id, space_id, parent_id, node_kind, doc_type, item_type_id, title, slug, icon, sort_order,
				       current_revision, encryption_mode, has_children, updated_at, 1 AS lvl
				FROM nodes
				WHERE space_id = $1 AND deleted_at IS NULL
				  AND (($2::char(26) IS NULL AND parent_id IS NULL) OR parent_id = $2::char(26))
				UNION ALL
				SELECT n.id, n.space_id, n.parent_id, n.node_kind, n.doc_type, n.item_type_id, n.title, n.slug, n.icon, n.sort_order,
				       n.current_revision, n.encryption_mode, n.has_children, n.updated_at, t.lvl + 1
				FROM nodes n
				JOIN tree t ON n.parent_id = t.id AND n.space_id = t.space_id
				WHERE n.deleted_at IS NULL AND t.lvl < $3
			)
			SELECT id, space_id, parent_id, node_kind, doc_type, item_type_id, title, slug, icon, sort_order,
			       current_revision, encryption_mode, has_children, updated_at
			FROM tree
			ORDER BY sort_order ASC, id ASC
		`, spaceID, parentID, depth)
	}
	if err != nil {
		return TreeResponse{}, err
	}
	defer rows.Close()

	items := make([]TreeNodeSummary, 0)
	for rows.Next() {
		var item TreeNodeSummary
		var iconRaw []byte
		if err := rows.Scan(
			&item.ID, &item.SpaceID, &item.ParentID, &item.NodeKind, &item.DocType, &item.ItemTypeID, &item.Title,
			&item.Slug, &iconRaw, &item.SortOrder, &item.CurrentRevision, &item.EncryptionMode, &item.HasChildren, &item.UpdatedAt,
		); err != nil {
			return TreeResponse{}, err
		}
		if len(iconRaw) > 0 && string(iconRaw) != "null" {
			var ic space.Icon
			if err := json.Unmarshal(iconRaw, &ic); err == nil {
				item.Icon = &ic
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return TreeResponse{}, err
	}
	_ = s.hooks.EnrichTreeNodes(ctx, spaceID, mods.Lifecycle, items)
	return TreeResponse{
		SpaceID:          spaceID,
		TotalActiveCount: totalActive,
		Items:            items,
	}, nil
}

// GetNode fetches full node detail, authoritative timestamps, last editor info, and ordered root->parent ancestors.
func (s *NodeService) GetNode(ctx context.Context, nodeID string) (NodeDetail, error) {
	var d NodeDetail
	var iconRaw, coverRaw, metaRaw, encPayloadRaw []byte
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, space_id, parent_id, node_kind, doc_type, item_type_id, title, slug, icon, sort_order,
		       current_revision, encryption_mode, has_children, created_at, updated_at,
		       content_md, encrypted_payload_json, content_hash, active_artifact_bundle_id, cover_json, meta_json, tags, word_count, deleted_at
		FROM nodes WHERE id = $1
	`, nodeID).Scan(
		&d.ID, &d.SpaceID, &d.ParentID, &d.NodeKind, &d.DocType, &d.ItemTypeID, &d.Title, &d.Slug, &iconRaw, &d.SortOrder,
		&d.CurrentRevision, &d.EncryptionMode, &d.HasChildren, &d.CreatedAt, &d.UpdatedAt,
		&d.ContentMD, &encPayloadRaw, &d.ContentHash, &d.ActiveArtifactBundleID, &coverRaw, &metaRaw, &d.Tags, &d.WordCount, &d.DeletedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, errs.New(errs.ErrNotFound, "node not found")
	}
	if err != nil {
		return d, err
	}
	if len(encPayloadRaw) > 0 && string(encPayloadRaw) != "null" {
		var sp dsec.SealedPayload
		if json.Unmarshal(encPayloadRaw, &sp) == nil {
			d.EncryptedPayload = &sp
		}
	}
	if len(iconRaw) > 0 && string(iconRaw) != "null" {
		var ic space.Icon
		if json.Unmarshal(iconRaw, &ic) == nil {
			d.Icon = &ic
		}
	}
	if len(coverRaw) > 0 && string(coverRaw) != "null" {
		var cv DocumentCover
		if json.Unmarshal(coverRaw, &cv) == nil {
			d.Cover = &cv
		}
	}
	d.Meta = make(map[string]any)
	if len(metaRaw) > 0 && string(metaRaw) != "null" {
		_ = json.Unmarshal(metaRaw, &d.Meta)
	}
	if d.Tags == nil {
		d.Tags = []string{}
	}
	// Resolve authoritative last editor from latest revision row.
	var leAuthorType, leAuthorID, userName, tokenDisplay, tokenName, tokenPrefix, avKind, avEmoji, avColor, avHash string
	qErr := s.txr.Pool().QueryRow(ctx, `
		SELECT r.author_type, COALESCE(r.author_id, ''),
		       COALESCE(u.display_name, ''),
		       COALESCE(mt.display_name, ''), COALESCE(mt.name, ''), COALESCE(mt.token_prefix, ''),
		       COALESCE(mt.avatar_kind, 'initials'), COALESCE(mt.avatar_emoji, ''),
		       COALESCE(mt.avatar_color_token, 'blue'), COALESCE(mt.avatar_blob_hash, '')
		FROM node_revisions r
		LEFT JOIN users u ON r.author_type = 'owner' AND u.id = r.author_id
		LEFT JOIN mcp_tokens mt ON r.author_type = 'agent' AND mt.id = r.author_id
		WHERE r.node_id = $1
		ORDER BY r.revision_number DESC
		LIMIT 1
	`, nodeID).Scan(&leAuthorType, &leAuthorID, &userName, &tokenDisplay, &tokenName, &tokenPrefix, &avKind, &avEmoji, &avColor, &avHash)
	if qErr != nil && !errors.Is(qErr, pgx.ErrNoRows) {
		return NodeDetail{}, qErr
	}
	if qErr == nil {
		info := &LastEditorInfo{AuthorType: leAuthorType, AuthorID: leAuthorID}
		if leAuthorType == "agent" {
			name := strings.TrimSpace(tokenDisplay)
			if name == "" {
				name = strings.TrimSpace(tokenName)
			}
			if name == "" {
				name = "Agent"
			}
			info.DisplayName = name
			info.TokenPrefix = tokenPrefix
			if avKind == "" {
				avKind = "initials"
			}
			if avColor == "" {
				avColor = "blue"
			}
			info.AvatarKind = avKind
			info.AvatarEmoji = avEmoji
			info.AvatarColorToken = avColor
			if avKind == "image" && avHash != "" && leAuthorID != "" {
				ver := avHash
				if len(ver) > 12 {
					ver = ver[:12]
				}
				info.AvatarURL = "/api/v1/mcp/tokens/" + leAuthorID + "/avatar?v=" + ver
			}
		} else if leAuthorType == "owner" {
			name := strings.TrimSpace(userName)
			if name == "" {
				name = "Owner"
			}
			info.DisplayName = name
		} else {
			info.DisplayName = "系统"
		}
		d.LastEditedBy = info
	}
	d.Ancestors = make([]AncestorRef, 0)
	if d.ParentID != nil && d.DeletedAt == nil {
		rows, err := s.txr.Pool().Query(ctx, `
			WITH RECURSIVE anc AS (
				SELECT id, parent_id, title, node_kind, 1 AS lvl
				FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
				UNION ALL
				SELECT n.id, n.parent_id, n.title, n.node_kind, a.lvl + 1
				FROM nodes n
				JOIN anc a ON n.id = a.parent_id AND n.space_id = $2
				WHERE n.deleted_at IS NULL AND a.lvl <= 32
			)
			SELECT id, title, node_kind FROM anc ORDER BY lvl DESC
		`, *d.ParentID, d.SpaceID)
		if err != nil {
			return d, err
		}
		defer rows.Close()
		for rows.Next() {
			var a AncestorRef
			if err := rows.Scan(&a.ID, &a.Title, &a.NodeKind); err != nil {
				return d, err
			}
			d.Ancestors = append(d.Ancestors, a)
		}
		if err := rows.Err(); err != nil {
			return d, err
		}
	}
	_ = s.hooks.EnrichNodeDetail(ctx, &d)
	return d, nil
}

// CreateNode creates a new markdown node under the space tree advisory lock.
func (s *NodeService) CreateNode(ctx context.Context, spaceID string, req CreateNodeRequest, actor Actor) (NodeDetail, error) {
	if len(req.ContentMD) > node.MaxMarkdownBytes {
		return NodeDetail{}, errs.New(errs.ErrPayloadTooLarge, "markdown content exceeds 2 MiB limit")
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Untitled"
	}
	if len([]rune(title)) > 255 {
		return NodeDetail{}, errs.New(errs.ErrValidationFailed, "title exceeds 255 characters")
	}
	docType, err := ValidateDocType(req.DocType)
	if err != nil {
		return NodeDetail{}, err
	}
	var iconRaw []byte
	if req.Icon != nil {
		validatedIcon, iErr := space.ValidateIcon(req.Icon, false)
		if iErr != nil {
			return NodeDetail{}, iErr
		}
		iconRaw, _ = json.Marshal(validatedIcon)
	}
	var coverVal *DocumentCover
	var coverRaw []byte
	if req.Cover != nil {
		validatedCover, _, cErr := ValidateCover(req.Cover)
		if cErr != nil {
			return NodeDetail{}, cErr
		}
		coverVal = validatedCover
		coverRaw, _ = json.Marshal(validatedCover)
	}
	metaRaw, err := ValidateMeta(req.Meta)
	if err != nil {
		return NodeDetail{}, err
	}
	tags := normalizeTags(req.Tags)
	analysis := node.AnalyzeMarkdown(req.ContentMD)
	nodeID := id.NewULID()
	revID := id.NewULID()

	var slug string
	if strings.TrimSpace(req.Slug) != "" {
		slug = strings.ToLower(strings.TrimSpace(req.Slug))
		if err := node.ValidateSlug(slug); err != nil {
			return NodeDetail{}, err
		}
	} else {
		slug = node.Slugify(title, nodeID)
	}

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := postgres.AcquireSpaceTreeLock(ctx, tx, spaceID); err != nil {
			return err
		}
		sp, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if sp.Status != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}

		parentDepth := 0
		if req.ParentID != nil && *req.ParentID != "" {
			var pSpace string
			var pDeleted *time.Time
			if err := tx.QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1`, *req.ParentID).Scan(&pSpace, &pDeleted); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errs.New(errs.ErrNotFound, "parent node not found")
				}
				return err
			}
			if pSpace != spaceID {
				return errs.New(errs.ErrCrossSpaceParentForbidden, "parent node belongs to a different space")
			}
			if pDeleted != nil {
				return errs.New(errs.ErrNodeTrashed, "cannot create child under trashed node")
			}
			parentDepth, err = computeNodeDepthTx(ctx, tx, spaceID, *req.ParentID)
			if err != nil {
				return err
			}
			if parentDepth+1 > node.MaxTreeDepth {
				return errs.New(errs.ErrNodeMaxDepthExceeded, "maximum tree depth (32) exceeded")
			}
		}

		// Dedupe sibling slug cleanly.
		finalSlug := dedupeSiblingSlugTx(ctx, tx, spaceID, req.ParentID, slug, "")
		sortOrder, err := nextEndSortOrderTx(ctx, tx, spaceID, req.ParentID)
		if err != nil {
			return err
		}

		if req.ItemTypeID != nil && strings.TrimSpace(*req.ItemTypeID) != "" {
			var validType bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM item_types WHERE id = $1 AND space_id = $2)`, strings.TrimSpace(*req.ItemTypeID), spaceID).Scan(&validType); err != nil {
				return err
			}
			if !validType {
				return errs.New(errs.ErrValidationFailed, "item_type_id not found in this space")
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO nodes (
				id, space_id, parent_id, node_kind, doc_type, item_type_id, title, slug, icon, cover_json, meta_json,
				content_md, frontmatter_json, content_hash, sort_order, current_revision, tags, word_count
			) VALUES ($1, $2, $3, 'markdown', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, 1, $15, $16)
		`, nodeID, spaceID, req.ParentID, docType, req.ItemTypeID, title, finalSlug, iconRaw, coverRaw, metaRaw,
			analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, sortOrder, tags, analysis.WordCount); err != nil {
			return err
		}
		if coverVal != nil {
			if err := syncCoverAssetRefTx(ctx, tx, spaceID, nodeID, coverVal); err != nil {
				return err
			}
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint,
				change_source, author_type, author_id, summary
			) VALUES ($1, $2, 1, NULL, $3, $4, $5, $6, TRUE, 'web_manual', $7, $8, 'Initial version')
		`, revID, nodeID, title, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actor.Type, actor.ID); err != nil {
			return err
		}

		if req.ParentID != nil {
			if err := refreshHasChildrenTx(ctx, tx, spaceID, *req.ParentID); err != nil {
				return err
			}
		}
		if err := s.hooks.OnNodeCreatedTx(ctx, tx, spaceID, nodeID, req.ParentID, actor); err != nil {
			return err
		}
		if err := syncNodeLinksTx(ctx, tx, spaceID, nodeID, analysis.Links); err != nil {
			return err
		}
		if err := syncNodeAssetRefsTx(ctx, tx, spaceID, nodeID, 1, analysis.AssetRefs); err != nil {
			return err
		}
		if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, "markdown", title, analysis.PlainText, analysis.PlainExcerpt, 1); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.created", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":   nodeID,
				"parent_id": req.ParentID,
				"node_kind": "markdown",
				"title":     title,
			})
		}
		return nil
	})
	if err != nil {
		return NodeDetail{}, err
	}
	return s.GetNode(ctx, nodeID)
}

// UpdateNodeContent saves markdown content with strict expected_revision OCC.
func (s *NodeService) UpdateNodeContent(ctx context.Context, nodeID string, req UpdateNodeRequest, actor Actor) (NodeDetail, error) {
	if req.ExpectedRevision < 1 {
		return NodeDetail{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	if len(req.ContentMD) > node.MaxMarkdownBytes {
		return NodeDetail{}, errs.New(errs.ErrPayloadTooLarge, "markdown content exceeds 2 MiB limit")
	}
	changeSource := strings.TrimSpace(req.ChangeSource)
	if changeSource == "" {
		changeSource = "web_manual"
	}
	isCheckpoint := true
	if req.IsCheckpoint != nil {
		isCheckpoint = *req.IsCheckpoint
	}
	if changeSource == "web_autosave" && req.IsCheckpoint == nil {
		isCheckpoint = false
	}

	// Pre-parse AST, links, assets, hash, and word count strictly outside DB locks.
	analysis := node.AnalyzeMarkdown(req.ContentMD)
	summary := strings.TrimSpace(req.Summary)
	if len([]rune(summary)) > 240 {
		summary = string([]rune(summary)[:240])
	}

	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, encMode, oldTitle, oldHash string
		var oldContent *string
		var curRev int
		var deletedAt, updatedAt *time.Time
		var spaceStatus space.Status
		err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.node_kind, n.encryption_mode, n.title, n.content_md, n.content_hash,
			       n.current_revision, n.deleted_at, n.updated_at, s.status
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1
			FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &nodeKind, &encMode, &oldTitle, &oldContent, &oldHash, &curRev, &deletedAt, &updatedAt, &spaceStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		if err != nil {
			return err
		}
		if spaceStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be edited")
		}
		if nodeKind != "markdown" {
			return errs.New(errs.ErrValidationFailed, "use artifact endpoint to update html_artifact nodes")
		}
		if encMode != dsec.EncryptionModeNone && encMode != "" {
			return errs.New(errs.ErrNodeSealed, "sealed node must be saved via sealed-content endpoint")
		}
		if curRev != req.ExpectedRevision {
			var latestAuthorType, latestAuthorID string
			_ = tx.QueryRow(ctx, `
				SELECT author_type, author_id FROM node_revisions
				WHERE node_id = $1 AND revision_number = $2
			`, nodeID, curRev).Scan(&latestAuthorType, &latestAuthorID)
			latestMD := ""
			if oldContent != nil {
				latestMD = *oldContent
			}
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision does not match current server revision", map[string]any{
				"node_id":             nodeID,
				"expected_revision":   req.ExpectedRevision,
				"current_revision":    curRev,
				"latest_revision":     curRev,
				"latest_content_md":   latestMD,
				"latest_content_hash": oldHash,
				"latest_author_type":  latestAuthorType,
				"latest_author_label": latestAuthorID,
				"latest_updated_at":   updatedAt,
			})
		}

		newTitle := oldTitle
		if strings.TrimSpace(req.Title) != "" {
			newTitle = strings.TrimSpace(req.Title)
			if len([]rune(newTitle)) > 255 {
				return errs.New(errs.ErrValidationFailed, "title exceeds 255 characters")
			}
		}

		// Idempotent no-op when neither title nor content hash changed.
		if newTitle == oldTitle && analysis.ContentHash == oldHash {
			return nil
		}

		newRev := curRev + 1
		if _, err := tx.Exec(ctx, `
			UPDATE nodes
			SET title = $2, content_md = $3, frontmatter_json = $4, content_hash = $5,
			    word_count = $6, current_revision = $7, updated_at = NOW()
			WHERE id = $1 AND current_revision = $8
		`, nodeID, newTitle, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, analysis.WordCount, newRev, req.ExpectedRevision); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint,
				change_source, author_type, author_id, summary
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		`, id.NewULID(), nodeID, newRev, req.ExpectedRevision, newTitle, analysis.NormalizedMD,
			analysis.FrontmatterJSON, analysis.ContentHash, isCheckpoint, changeSource, actor.Type, actor.ID, summary); err != nil {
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
		if err := s.hooks.OnNodeContentSavedTx(ctx, tx, spaceID, nodeID, analysis.ContentHash != oldHash); err != nil {
			return err
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":          nodeID,
				"current_revision": newRev,
				"change_source":    changeSource,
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

// UpdateNodeMetadata updates title, slug, icon, doc_type, cover, meta, or tags with OCC expected_revision.
func (s *NodeService) UpdateNodeMetadata(ctx context.Context, nodeID string, req UpdateNodeMetadataRequest, actor Actor) (TreeNodeSummary, error) {
	if req.ExpectedRevision < 1 {
		return TreeNodeSummary{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	if req.IconSet && req.Icon != nil {
		validated, err := space.ValidateIcon(req.Icon, false)
		if err != nil {
			return TreeNodeSummary{}, err
		}
		req.Icon = validated
	}
	if req.DocType != nil {
		vt, err := ValidateDocType(*req.DocType)
		if err != nil {
			return TreeNodeSummary{}, err
		}
		req.DocType = &vt
	}
	if req.CoverSet && req.Cover != nil {
		vc, _, err := ValidateCover(req.Cover)
		if err != nil {
			return TreeNodeSummary{}, err
		}
		req.Cover = vc
	}
	var validatedMetaRaw []byte
	if req.MetaSet {
		var err error
		validatedMetaRaw, err = ValidateMeta(req.Meta)
		if err != nil {
			return TreeNodeSummary{}, err
		}
	}
	if req.Slug != nil {
		normSlug := strings.ToLower(strings.TrimSpace(*req.Slug))
		if err := node.ValidateSlug(normSlug); err != nil {
			return TreeNodeSummary{}, err
		}
		req.Slug = &normSlug
	}

	var out TreeNodeSummary
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, encMode, oldDocType, oldTitle, oldSlug, contentHash string
		var parentID, bundleID, oldItemTypeID *string
		var contentMD *string
		var fmRaw, iconRaw, coverRaw, metaRaw, encPayloadRaw []byte
		var curRev int
		var oldTags []string
		var deletedAt *time.Time
		var spaceStatus space.Status

		err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.parent_id, n.node_kind, n.encryption_mode, n.doc_type, n.item_type_id, n.title, n.slug, n.icon,
			       n.cover_json, n.meta_json, n.content_md, n.encrypted_payload_json, n.frontmatter_json, n.active_artifact_bundle_id,
			       n.content_hash, n.current_revision, n.tags, n.deleted_at, s.status
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1
			FOR UPDATE OF n
		`, nodeID).Scan(
			&spaceID, &parentID, &nodeKind, &encMode, &oldDocType, &oldItemTypeID, &oldTitle, &oldSlug, &iconRaw,
			&coverRaw, &metaRaw, &contentMD, &encPayloadRaw, &fmRaw, &bundleID, &contentHash, &curRev, &oldTags, &deletedAt, &spaceStatus,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		if err != nil {
			return err
		}
		if spaceStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be updated")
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
		titleChanged := false
		if req.Title != nil {
			t := strings.TrimSpace(*req.Title)
			if t == "" || len([]rune(t)) > 255 {
				return errs.New(errs.ErrValidationFailed, "title must be 1..255 characters")
			}
			if t != oldTitle {
				newTitle = t
				titleChanged = true
			}
		}

		newSlug := oldSlug
		if req.Slug != nil && *req.Slug != oldSlug {
			if siblingSlugExistsTx(ctx, tx, spaceID, parentID, *req.Slug, nodeID) {
				return errs.New(errs.ErrPolicyVersionConflict, "sibling slug already exists")
			}
			newSlug = *req.Slug
		}

		newIconRaw := iconRaw
		if req.IconSet {
			if req.Icon == nil {
				newIconRaw = nil
			} else {
				newIconRaw, _ = json.Marshal(req.Icon)
			}
		}
		newDocType := oldDocType
		if req.DocType != nil {
			newDocType = *req.DocType
		}
		newItemTypeID := oldItemTypeID
		if req.ItemTypeIDSet {
			if req.ItemTypeID == nil || strings.TrimSpace(*req.ItemTypeID) == "" {
				newItemTypeID = nil
			} else {
				trimmed := strings.TrimSpace(*req.ItemTypeID)
				var exists bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM item_types WHERE id = $1 AND space_id = $2)`, trimmed, spaceID).Scan(&exists); err != nil {
					return err
				}
				if !exists {
					return errs.New(errs.ErrValidationFailed, "item_type_id not found in this space")
				}
				newItemTypeID = &trimmed
			}
		}
		newCoverRaw := coverRaw
		if req.CoverSet {
			if req.Cover == nil {
				newCoverRaw = nil
			} else {
				newCoverRaw, _ = json.Marshal(req.Cover)
			}
		}
		newMetaRaw := metaRaw
		if req.MetaSet {
			newMetaRaw = validatedMetaRaw
		}
		newTags := oldTags
		if req.TagsSet {
			newTags = normalizeTags(req.Tags)
		}

		newRev := curRev
		if titleChanged {
			newRev = curRev + 1
		}

		var updatedAt time.Time
		var hasChildren bool
		var sortOrder string
		if err := tx.QueryRow(ctx, `
			UPDATE nodes
			SET title = $2, slug = $3, icon = $4, tags = $5,
			    doc_type = $6, item_type_id = $7, cover_json = $8, meta_json = $9,
			    current_revision = $10, updated_at = NOW()
			WHERE id = $1
			RETURNING sort_order, has_children, updated_at
		`, nodeID, newTitle, newSlug, newIconRaw, newTags, newDocType, newItemTypeID, newCoverRaw, newMetaRaw, newRev).Scan(&sortOrder, &hasChildren, &updatedAt); err != nil {
			return err
		}
		if req.CoverSet {
			if err := syncCoverAssetRefTx(ctx, tx, spaceID, nodeID, req.Cover); err != nil {
				return err
			}
		}

		if titleChanged {
			if nodeKind == "markdown" && encMode != dsec.EncryptionModeNone && encMode != "" {
				if _, err := tx.Exec(ctx, `
					INSERT INTO node_revisions (
						id, node_id, revision_number, previous_revision, title_snapshot,
						content_md_snapshot, encrypted_payload_snapshot, frontmatter_snapshot, content_hash, is_checkpoint,
						change_source, author_type, author_id, summary
					) VALUES ($1, $2, $3, $4, $5, NULL, $6, '{}'::jsonb, $7, TRUE, 'metadata_title', $8, $9, 'Title updated')
				`, id.NewULID(), nodeID, newRev, curRev, newTitle, encPayloadRaw, contentHash, actor.Type, actor.ID); err != nil {
					return err
				}
				if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, nodeKind, newTitle, "", "[端到端加密文档]", newRev); err != nil {
					return err
				}
			} else if nodeKind == "markdown" {
				mdVal := ""
				if contentMD != nil {
					mdVal = *contentMD
				}
				if _, err := tx.Exec(ctx, `
					INSERT INTO node_revisions (
						id, node_id, revision_number, previous_revision, title_snapshot,
						content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint,
						change_source, author_type, author_id, summary
					) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, TRUE, 'metadata_title', $9, $10, 'Title updated')
				`, id.NewULID(), nodeID, newRev, curRev, newTitle, mdVal, fmRaw, contentHash, actor.Type, actor.ID); err != nil {
					return err
				}
				analysis := node.AnalyzeMarkdown(mdVal)
				if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, nodeKind, newTitle, analysis.PlainText, analysis.PlainExcerpt, newRev); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `
					INSERT INTO node_revisions (
						id, node_id, revision_number, previous_revision, title_snapshot,
						artifact_bundle_id, content_hash, is_checkpoint,
						change_source, author_type, author_id, summary
					) VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE, 'metadata_title', $8, $9, 'Title updated')
				`, id.NewULID(), nodeID, newRev, curRev, newTitle, bundleID, contentHash, actor.Type, actor.ID); err != nil {
					return err
				}
				if err := upsertSearchIndexTx(ctx, tx, nodeID, spaceID, nodeKind, newTitle, "", "", newRev); err != nil {
					return err
				}
			}
		}

		out = TreeNodeSummary{
			ID:              nodeID,
			SpaceID:         spaceID,
			ParentID:        parentID,
			NodeKind:        nodeKind,
			DocType:         newDocType,
			ItemTypeID:      newItemTypeID,
			Title:           newTitle,
			Slug:            newSlug,
			SortOrder:       sortOrder,
			CurrentRevision: newRev,
			EncryptionMode:  encMode,
			HasChildren:     hasChildren,
			UpdatedAt:       updatedAt,
		}
		if len(newIconRaw) > 0 && string(newIconRaw) != "null" {
			var ic space.Icon
			if json.Unmarshal(newIconRaw, &ic) == nil {
				out.Icon = &ic
			}
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.metadata_updated", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":          nodeID,
				"title":            newTitle,
				"current_revision": newRev,
			})
		}
		return nil
	})
	return out, err
}

// MovePreflight runs a read-only active-subtree impact inspection prior to MoveNode.
func (s *NodeService) MovePreflight(ctx context.Context, nodeID string, req MoveNodePreflightRequest) (MoveNodePreflightResponse, error) {
	var srcSpaceID string
	var deletedAt *time.Time
	if err := s.txr.Pool().QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1`, nodeID).Scan(&srcSpaceID, &deletedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MoveNodePreflightResponse{}, errs.New(errs.ErrNotFound, "node not found")
		}
		return MoveNodePreflightResponse{}, err
	}
	if deletedAt != nil {
		return MoveNodePreflightResponse{}, errs.New(errs.ErrNodeTrashed, "trashed node cannot be moved")
	}

	var activeCount, blobCount, bundleCount int
	if err := s.txr.Pool().QueryRow(ctx, `
		WITH RECURSIVE subtree AS (
			SELECT id FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
			UNION ALL
			SELECT n.id FROM nodes n JOIN subtree s ON n.parent_id = s.id AND n.space_id = $2
			WHERE n.deleted_at IS NULL
		)
		SELECT
			(SELECT COUNT(*) FROM subtree),
			(SELECT COUNT(DISTINCT blob_id) FROM (
				SELECT blob_id FROM node_asset_refs WHERE node_id IN (SELECT id FROM subtree)
				UNION
				SELECT afe.blob_id FROM artifact_file_entries afe
				JOIN html_artifact_bundles b ON b.id = afe.bundle_id
				WHERE b.node_id IN (SELECT id FROM subtree)
			) bl),
			(SELECT COUNT(*) FROM html_artifact_bundles WHERE node_id IN (SELECT id FROM subtree))
	`, nodeID, srcSpaceID).Scan(&activeCount, &blobCount, &bundleCount); err != nil {
		return MoveNodePreflightResponse{}, err
	}

	downgrades := make([]string, 0)
	if srcSpaceID != req.TargetSpaceID {
		srcSp, err := scanSpace(s.txr.Pool().QueryRow(ctx, `
			SELECT id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			       policy_version, enabled_modules, lifecycle_config_version, status,
			       archived_at, deleted_at, purge_after_at, created_at, updated_at
			FROM spaces WHERE id = $1
		`, srcSpaceID))
		if err != nil {
			return MoveNodePreflightResponse{}, err
		}
		dstSp, err := scanSpace(s.txr.Pool().QueryRow(ctx, `
			SELECT id, slug, name, description, icon, sort_order, policy_preset, egress_policy,
			       policy_version, enabled_modules, lifecycle_config_version, status,
			       archived_at, deleted_at, purge_after_at, created_at, updated_at
			FROM spaces WHERE id = $1
		`, req.TargetSpaceID))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return MoveNodePreflightResponse{}, errs.New(errs.ErrNotFound, "target space not found")
			}
			return MoveNodePreflightResponse{}, err
		}
		for _, w := range space.DetectDowngrade(srcSp.EgressPolicy, dstSp.EgressPolicy) {
			downgrades = append(downgrades, w.Field)
		}
	}

	lcInfo := MoveSubtreeLifecycleInfo{}
	activeShares := 0
	brokenEmbeds := 0
	if srcSpaceID != req.TargetSpaceID {
		var subIDs []string
		subIDSet := make(map[string]bool)
		subRows, subErr := s.txr.Pool().Query(ctx, `
			WITH RECURSIVE subtree AS (
				SELECT id FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
				UNION ALL
				SELECT n.id FROM nodes n JOIN subtree s ON n.parent_id = s.id AND n.space_id = $2
				WHERE n.deleted_at IS NULL
			)
			SELECT id FROM subtree
		`, nodeID, srcSpaceID)
		if subErr == nil {
			for subRows.Next() {
				var sid string
				if subRows.Scan(&sid) == nil {
					subIDs = append(subIDs, sid)
					subIDSet[sid] = true
				}
			}
			subRows.Close()
		}
		if len(subIDs) > 0 {
			mdRows, mErr := s.txr.Pool().Query(ctx, `
				SELECT content_md FROM nodes
				WHERE space_id = $1 AND id = ANY($2) AND node_kind = 'markdown' AND content_md IS NOT NULL
			`, srcSpaceID, subIDs)
			if mErr == nil {
				seenEmbed := make(map[string]bool)
				for mdRows.Next() {
					var body string
					if mdRows.Scan(&body) == nil {
						for _, eid := range node.ExtractEmbeddedNodeIDs(body) {
							if !subIDSet[eid] && !seenEmbed[eid] {
								seenEmbed[eid] = true
								brokenEmbeds++
							}
						}
					}
				}
				mdRows.Close()
			}
		}
		if info, infoErr := s.hooks.PreflightMoveSubtree(ctx, srcSpaceID, req.TargetSpaceID, subIDs); infoErr == nil {
			lcInfo = info
		}
		if sc, scErr := s.hooks.PreflightMoveShares(ctx, srcSpaceID, subIDs); scErr == nil {
			activeShares = sc
		}
	}

	return MoveNodePreflightResponse{
		ActiveNodeCount:             activeCount,
		EgressDowngradeFields:       downgrades,
		ActiveShareCount:            activeShares,
		LifecycleNodeCount:          lcInfo.Count,
		MediaBlobCount:              blobCount,
		ArtifactBundleCount:         bundleCount,
		BrokenEmbeddedArtifactCount: brokenEmbeds,
	}, nil
}

type blobRefRow struct {
	ID         string
	SHA256     string
	ByteSize   int64
	MIMEType   string
	Ext        string
	OrigName   string
	StorageKey string
}

// MoveNode moves a node and its active subtree within or across spaces using ascending
// dual advisory locks, cycle/depth checks, egress downgrade guards, and a 3-round
// pre-copy delta loop for zero-TOCTOU cross-space media cloning.
func (s *NodeService) MoveNode(ctx context.Context, nodeID string, req MoveNodeRequest, actor Actor) (MoveNodeResponse, error) {
	pos := strings.TrimSpace(req.Position)
	if pos == "" {
		pos = "inside"
	}
	if pos != "before" && pos != "inside" && pos != "after" {
		return MoveNodeResponse{}, errs.New(errs.ErrValidationFailed, "position must be before, inside, or after")
	}

	var srcSpaceID string
	var deletedAt *time.Time
	if err := s.txr.Pool().QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1`, nodeID).Scan(&srcSpaceID, &deletedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MoveNodeResponse{}, errs.New(errs.ErrNotFound, "node not found")
		}
		return MoveNodeResponse{}, err
	}
	if deletedAt != nil {
		return MoveNodeResponse{}, errs.New(errs.ErrNodeTrashed, "trashed node cannot be moved")
	}

	crossSpace := srcSpaceID != req.TargetSpaceID
	preCopied := make(map[string]blobRefRow) // sha256 -> newly prepared destination blob metadata

	const maxAttempts = 3
	for attempt := range maxAttempts {
		if crossSpace && s.blobs != nil {
			needed, err := s.collectSubtreeBlobs(ctx, srcSpaceID, nodeID)
			if err != nil {
				return MoveNodeResponse{}, err
			}
			for _, b := range needed {
				if _, already := preCopied[b.SHA256]; already {
					continue
				}
				var existingID string
				err := s.txr.Pool().QueryRow(ctx, `
					SELECT id FROM media_blobs WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting' LIMIT 1
				`, req.TargetSpaceID, b.SHA256).Scan(&existingID)
				if err == nil {
					continue
				}
				newBlobID := id.NewULID()
				newKey := blobstore.BuildStorageKey(req.TargetSpaceID, b.SHA256, newBlobID)
				if copyErr := s.blobs.Copy(ctx, b.StorageKey, newKey); copyErr != nil {
					return MoveNodeResponse{}, fmt.Errorf("pre-copy cross-space blob: %w", copyErr)
				}
				preCopied[b.SHA256] = blobRefRow{
					ID:         newBlobID,
					SHA256:     b.SHA256,
					ByteSize:   b.ByteSize,
					MIMEType:   b.MIMEType,
					Ext:        b.Ext,
					OrigName:   b.OrigName,
					StorageKey: newKey,
				}
			}
		}

		var resp MoveNodeResponse
		retryNeeded := false
		err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
			// Acquire advisory lock(s) in deterministic ascending int32 order.
			if crossSpace {
				if err := postgres.AcquireDualSpaceTreeLocks(ctx, tx, srcSpaceID, req.TargetSpaceID); err != nil {
					return err
				}
			} else {
				if err := postgres.AcquireSpaceTreeLock(ctx, tx, srcSpaceID); err != nil {
					return err
				}
			}

			// Lock space rows in deterministic ID order.
			var spaceIDs []string
			if crossSpace {
				if srcSpaceID < req.TargetSpaceID {
					spaceIDs = []string{srcSpaceID, req.TargetSpaceID}
				} else {
					spaceIDs = []string{req.TargetSpaceID, srcSpaceID}
				}
			} else {
				spaceIDs = []string{srcSpaceID}
			}
			lockedSpaces := make(map[string]space.Space, len(spaceIDs))
			for _, sid := range spaceIDs {
				sp, err := lockSpace(ctx, tx, sid)
				if err != nil {
					return err
				}
				if sp.Status != space.StatusActive {
					return errs.New(errs.ErrSpaceArchivedReadOnly, "space is not active")
				}
				lockedSpaces[sid] = sp
			}

			// Re-read moving node inside the lock.
			var curSpace, curSlug string
			var curParent *string
			var curDeleted *time.Time
			if err := tx.QueryRow(ctx, `SELECT space_id, parent_id, slug, deleted_at FROM nodes WHERE id = $1`, nodeID).Scan(&curSpace, &curParent, &curSlug, &curDeleted); err != nil {
				return errs.New(errs.ErrNotFound, "node not found")
			}
			if curDeleted != nil {
				return errs.New(errs.ErrNodeTrashed, "node was trashed")
			}
			if curSpace != srcSpaceID {
				retryNeeded = true
				return errs.New(errs.ErrRevisionConflict, "node moved concurrently")
			}

			// Resolve effective target parent from position + anchor.
			targetParentID := req.TargetParentID
			if pos == "before" || pos == "after" {
				if req.AnchorNodeID == nil || *req.AnchorNodeID == "" {
					return errs.New(errs.ErrValidationFailed, "anchor_node_id is required for before/after position")
				}
				var aSpace string
				var aParent *string
				var aDeleted *time.Time
				if err := tx.QueryRow(ctx, `SELECT space_id, parent_id, deleted_at FROM nodes WHERE id = $1`, *req.AnchorNodeID).Scan(&aSpace, &aParent, &aDeleted); err != nil {
					return errs.New(errs.ErrNotFound, "anchor node not found")
				}
				if aSpace != req.TargetSpaceID || aDeleted != nil {
					return errs.New(errs.ErrCrossSpaceParentForbidden, "anchor node must be active in target space")
				}
				targetParentID = aParent
			}

			// Self-parent check.
			if targetParentID != nil && *targetParentID == nodeID {
				return errs.New(errs.ErrNodeCycleDetected, "cannot move node into itself")
			}

			// Ancestor cycle & target parent depth check.
			targetParentDepth := 0
			if targetParentID != nil {
				var pSpace string
				var pDeleted *time.Time
				if err := tx.QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1`, *targetParentID).Scan(&pSpace, &pDeleted); err != nil {
					return errs.New(errs.ErrNotFound, "target parent not found")
				}
				if pSpace != req.TargetSpaceID {
					return errs.New(errs.ErrCrossSpaceParentForbidden, "target parent belongs to another space")
				}
				if pDeleted != nil {
					return errs.New(errs.ErrNodeTrashed, "cannot move node into trashed parent")
				}
				var cycleDetected bool
				if err := tx.QueryRow(ctx, `
					WITH RECURSIVE ancestors AS (
						SELECT id, parent_id, space_id, 1 AS depth
						FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
						UNION ALL
						SELECT n.id, n.parent_id, n.space_id, a.depth + 1
						FROM nodes n
						JOIN ancestors a ON n.id = a.parent_id AND n.space_id = a.space_id
						WHERE n.deleted_at IS NULL AND a.depth <= 33
					)
					SELECT COALESCE(MAX(depth), 0), COALESCE(BOOL_OR(id = $3), FALSE) FROM ancestors
				`, *targetParentID, req.TargetSpaceID, nodeID).Scan(&targetParentDepth, &cycleDetected); err != nil {
					return err
				}
				if cycleDetected {
					return errs.New(errs.ErrNodeCycleDetected, "cannot move node into its own descendant")
				}
			}

			// Collect active subtree IDs & relative max depth.
			subRows, err := tx.Query(ctx, `
				WITH RECURSIVE subtree AS (
					SELECT id, 1 AS rel_depth FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
					UNION ALL
					SELECT n.id, s.rel_depth + 1 FROM nodes n
					JOIN subtree s ON n.parent_id = s.id AND n.space_id = $2
					WHERE n.deleted_at IS NULL AND s.rel_depth <= 33
				)
				SELECT id, rel_depth FROM subtree
			`, nodeID, srcSpaceID)
			if err != nil {
				return err
			}
			var subtreeIDs []string
			maxRelDepth := 1
			for subRows.Next() {
				var sid string
				var rd int
				if err := subRows.Scan(&sid, &rd); err != nil {
					subRows.Close()
					return err
				}
				subtreeIDs = append(subtreeIDs, sid)
				if rd > maxRelDepth {
					maxRelDepth = rd
				}
			}
			subRows.Close()

			if targetParentDepth+maxRelDepth > node.MaxTreeDepth {
				return errs.New(errs.ErrNodeMaxDepthExceeded, "move would exceed maximum tree depth (32)")
			}

			// Egress policy downgrade guard for cross-space moves.
			if crossSpace {
				downgrades := space.DetectDowngrade(lockedSpaces[srcSpaceID].EgressPolicy, lockedSpaces[req.TargetSpaceID].EgressPolicy)
				if len(downgrades) > 0 && !req.ConfirmEgressDowngrade {
					fields := make([]string, 0, len(downgrades))
					for _, w := range downgrades {
						fields = append(fields, w.Field)
					}
					return errs.WithDetails(errs.ErrCrossSpaceEgressDowngrade, "cross-space move weakens egress policy; confirmation required", map[string]any{
						"egress_downgrade_fields": fields,
					})
				}

				// Verify all blobs currently referenced by subtree are available in target or preCopied.
				liveBlobs, err := collectSubtreeBlobsTx(ctx, tx, srcSpaceID, subtreeIDs)
				if err != nil {
					return err
				}
				blobMap := make(map[string]string, len(liveBlobs)) // oldBlobID -> targetBlobID
				for _, b := range liveBlobs {
					var targetBlobID string
					err := tx.QueryRow(ctx, `
						SELECT id FROM media_blobs WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting' LIMIT 1
					`, req.TargetSpaceID, b.SHA256).Scan(&targetBlobID)
					if err == nil {
						// Revive unreferenced blob in target space.
						_, _ = tx.Exec(ctx, `
							UPDATE media_blobs
							SET gc_state = 'active', unreferenced_since = NULL, grace_until = NOW() + INTERVAL '24 hours'
							WHERE id = $1 AND gc_state = 'unreferenced'
						`, targetBlobID)
						blobMap[b.ID] = targetBlobID
						continue
					}
					prep, ok := preCopied[b.SHA256]
					if !ok {
						// A concurrent upload happened between pre-copy and lock; trigger delta retry.
						retryNeeded = true
						return errs.New(errs.ErrRevisionConflict, "new media blob detected during cross-space move; retrying")
					}
					if _, err := tx.Exec(ctx, `
						INSERT INTO media_blobs (id, space_id, sha256, byte_size, mime_type, detected_ext, original_filename, storage_key, gc_state, grace_until)
						VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'active', NOW() + INTERVAL '24 hours')
					`, prep.ID, req.TargetSpaceID, prep.SHA256, prep.ByteSize, prep.MIMEType, prep.Ext, prep.OrigName, prep.StorageKey); err != nil {
						return err
					}
					blobMap[b.ID] = prep.ID
				}

				// 1. Update active subtree space_id (deferred FKs validate on COMMIT).
				if _, err := tx.Exec(ctx, `UPDATE nodes SET space_id = $2, item_type_id = NULL, updated_at = NOW() WHERE id = ANY($1)`, subtreeIDs, req.TargetSpaceID); err != nil {
					return err
				}
				_, _ = tx.Exec(ctx, `UPDATE canvas_scenes SET space_id = $2 WHERE node_id = ANY($1)`, subtreeIDs, req.TargetSpaceID)
				// 2. Rebind html_artifact_bundles, artifact_file_entries, node_asset_refs.
				if _, err := tx.Exec(ctx, `UPDATE html_artifact_bundles SET space_id = $2 WHERE node_id = ANY($1)`, subtreeIDs, req.TargetSpaceID); err != nil {
					return err
				}
				for oldBlobID, newBlobID := range blobMap {
					if _, err := tx.Exec(ctx, `
						UPDATE artifact_file_entries SET space_id = $2, blob_id = $3
						WHERE space_id = $4 AND blob_id = $5 AND bundle_id IN (SELECT id FROM html_artifact_bundles WHERE node_id = ANY($1))
					`, subtreeIDs, req.TargetSpaceID, newBlobID, srcSpaceID, oldBlobID); err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `
						UPDATE node_asset_refs SET space_id = $2, blob_id = $3
						WHERE node_id = ANY($1) AND blob_id = $4
					`, subtreeIDs, req.TargetSpaceID, newBlobID, oldBlobID); err != nil {
						return err
					}
				}
				// 3. Sync search index & outbound links source_space_id.
				if _, err := tx.Exec(ctx, `UPDATE node_search_index SET space_id = $2, updated_at = NOW() WHERE node_id = ANY($1)`, subtreeIDs, req.TargetSpaceID); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `UPDATE node_links SET source_space_id = $2 WHERE source_node_id = ANY($1)`, subtreeIDs, req.TargetSpaceID); err != nil {
					return err
				}
			}

			// Compute target sort_order and deduped slug.
			finalSlug := dedupeSiblingSlugTx(ctx, tx, req.TargetSpaceID, targetParentID, curSlug, nodeID)
			newSort, err := computeMoveSortOrderTx(ctx, tx, req.TargetSpaceID, targetParentID, nodeID, pos, req.AnchorNodeID)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				UPDATE nodes SET parent_id = $2, sort_order = $3, slug = $4, updated_at = NOW()
				WHERE id = $1
			`, nodeID, targetParentID, newSort, finalSlug); err != nil {
				return err
			}

			// Refresh has_children on old parent and new parent.
			if curParent != nil {
				if err := refreshHasChildrenTx(ctx, tx, srcSpaceID, *curParent); err != nil {
					return err
				}
			}
			if targetParentID != nil {
				if err := refreshHasChildrenTx(ctx, tx, req.TargetSpaceID, *targetParentID); err != nil {
					return err
				}
			}

			revokedShares := 0
			if crossSpace {
				evt := &NodeMovedEvent{
					NodeIDs:                   subtreeIDs,
					SourceSpaceID:             srcSpaceID,
					TargetSpaceID:             req.TargetSpaceID,
					ConfirmRevokeActiveShares: req.ConfirmRevokeActiveShares,
					LifecycleMigration:        req.LifecycleMigration,
					Actor:                     actor,
				}
				if err := s.hooks.OnNodeMovedTx(ctx, tx, evt); err != nil {
					return err
				}
				revokedShares = evt.RevokedShareCount
			}

			if s.events != nil {
				_, _ = s.events.PublishTx(ctx, tx, "tree.node_moved", &req.TargetSpaceID, actor.OriginClientID, actor.Type, map[string]any{
					"node_id":         nodeID,
					"source_space_id": srcSpaceID,
					"target_space_id": req.TargetSpaceID,
					"parent_id":       targetParentID,
					"sort_order":      newSort,
				})
			}

			resp = MoveNodeResponse{
				NodeID:            nodeID,
				SpaceID:           req.TargetSpaceID,
				ParentID:          targetParentID,
				SortOrder:         newSort,
				RevokedShareCount: revokedShares,
			}
			return nil
		})
		if err == nil {
			return resp, nil
		}
		if retryNeeded && attempt+1 < maxAttempts {
			continue
		}
		return MoveNodeResponse{}, err
	}
	return MoveNodeResponse{}, errs.New(errs.ErrRevisionConflict, "move retried too many times due to concurrent updates")
}

// DeleteNode soft-deletes a node via cascade_trash or reparent_children.
func (s *NodeService) DeleteNode(ctx context.Context, nodeID, mode string, actor Actor) (int, error) {
	if mode == "" {
		mode = "cascade_trash"
	}
	if mode != "cascade_trash" && mode != "reparent_children" {
		return 0, errs.New(errs.ErrValidationFailed, "mode must be cascade_trash or reparent_children")
	}

	var spaceID string
	if err := s.txr.Pool().QueryRow(ctx, `SELECT space_id FROM nodes WHERE id = $1`, nodeID).Scan(&spaceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, errs.New(errs.ErrNotFound, "node not found")
		}
		return 0, err
	}

	deletedCount := 0
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := postgres.AcquireSpaceTreeLock(ctx, tx, spaceID); err != nil {
			return err
		}
		sp, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if sp.Status != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		var origParent *string
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT parent_id, deleted_at FROM nodes WHERE id = $1 AND space_id = $2`, nodeID, spaceID).Scan(&origParent, &deletedAt); err != nil {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "node is already trashed")
		}

		var trashedIDs []string
		if mode == "cascade_trash" {
			rows, err := tx.Query(ctx, `
				WITH RECURSIVE active_subtree AS (
					SELECT id FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
					UNION ALL
					SELECT n.id FROM nodes n JOIN active_subtree s ON n.parent_id = s.id AND n.space_id = $2
					WHERE n.deleted_at IS NULL
				),
				updated_nodes AS (
					UPDATE nodes
					SET original_parent_id = CASE WHEN id = $1 THEN parent_id ELSE original_parent_id END,
					    parent_id          = CASE WHEN id = $1 THEN NULL      ELSE parent_id          END,
					    deleted_at         = NOW(),
					    deleted_root_id    = $1,
					    updated_at         = NOW()
					WHERE id IN (SELECT id FROM active_subtree)
					RETURNING id
				),
				hidden_search AS (
					UPDATE node_search_index SET deleted_at = NOW(), updated_at = NOW()
					WHERE node_id IN (SELECT id FROM updated_nodes)
				),
				marked_links AS (
					UPDATE node_links SET target_state = 'trashed'
					WHERE target_node_id IN (SELECT id FROM updated_nodes) AND target_state = 'active'
				)
				SELECT id FROM updated_nodes
			`, nodeID, spaceID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var tid string
				if err := rows.Scan(&tid); err != nil {
					rows.Close()
					return err
				}
				trashedIDs = append(trashedIDs, tid)
			}
			rows.Close()
			deletedCount = len(trashedIDs)
		} else {
			// reparent_children: lift direct active children to origParent preserving order.
			rows, err := tx.Query(ctx, `
				SELECT id, slug FROM nodes
				WHERE space_id = $1 AND parent_id = $2 AND deleted_at IS NULL
				ORDER BY sort_order ASC, id ASC
			`, spaceID, nodeID)
			if err != nil {
				return err
			}
			type childRow struct{ id, slug string }
			var children []childRow
			for rows.Next() {
				var c childRow
				if err := rows.Scan(&c.id, &c.slug); err != nil {
					rows.Close()
					return err
				}
				children = append(children, c)
			}
			rows.Close()

			for _, c := range children {
				newSlug := dedupeSiblingSlugTx(ctx, tx, spaceID, origParent, c.slug, c.id)
				sortOrder, err := nextEndSortOrderTx(ctx, tx, spaceID, origParent)
				if err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, `
					UPDATE nodes SET parent_id = $2, slug = $3, sort_order = $4, updated_at = NOW()
					WHERE id = $1
				`, c.id, origParent, newSlug, sortOrder); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `
				UPDATE nodes
				SET original_parent_id = parent_id, parent_id = NULL, deleted_at = NOW(),
				    deleted_root_id = $1, has_children = FALSE, updated_at = NOW()
				WHERE id = $1
			`, nodeID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE node_search_index SET deleted_at = NOW(), updated_at = NOW() WHERE node_id = $1`, nodeID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE node_links SET target_state = 'trashed' WHERE target_node_id = $1 AND target_state = 'active'`, nodeID); err != nil {
				return err
			}
			deletedCount = 1
			trashedIDs = []string{nodeID}
		}

		if len(trashedIDs) > 0 {
			if err := s.hooks.OnNodeTrashedTx(ctx, tx, spaceID, trashedIDs); err != nil {
				return err
			}
		}

		if origParent != nil {
			if err := refreshHasChildrenTx(ctx, tx, spaceID, *origParent); err != nil {
				return err
			}
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.deleted", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":       nodeID,
				"mode":          mode,
				"deleted_count": deletedCount,
			})
		}
		return nil
	})
	return deletedCount, err
}

// ListTrash lists trashed batch roots for a space.
func (s *NodeService) ListTrash(ctx context.Context, spaceID string) ([]TrashItem, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT n.id, n.space_id, n.node_kind, n.title, n.original_parent_id, n.deleted_at,
		       (SELECT COUNT(*) - 1 FROM nodes d WHERE d.space_id = n.space_id AND d.deleted_root_id = n.id) AS desc_count
		FROM nodes n
		WHERE n.space_id = $1 AND n.deleted_at IS NOT NULL AND n.deleted_root_id = n.id
		ORDER BY n.deleted_at DESC
	`, spaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TrashItem, 0)
	for rows.Next() {
		var it TrashItem
		if err := rows.Scan(&it.ID, &it.SpaceID, &it.NodeKind, &it.Title, &it.OriginalParentID, &it.DeletedAt, &it.DescendantCount); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// RestoreNode restores a trashed batch root with orphan fallback to space root.
func (s *NodeService) RestoreNode(ctx context.Context, nodeID string, actor Actor) (NodeDetail, bool, error) {
	var spaceID string
	if err := s.txr.Pool().QueryRow(ctx, `SELECT space_id FROM nodes WHERE id = $1`, nodeID).Scan(&spaceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return NodeDetail{}, false, errs.New(errs.ErrNotFound, "node not found")
		}
		return NodeDetail{}, false, err
	}

	fallbackToRoot := false
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := postgres.AcquireSpaceTreeLock(ctx, tx, spaceID); err != nil {
			return err
		}
		sp, err := lockSpace(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if sp.Status != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		var origParent, deletedRoot *string
		var slug string
		var deletedAt *time.Time
		if err := tx.QueryRow(ctx, `SELECT original_parent_id, deleted_root_id, slug, deleted_at FROM nodes WHERE id = $1 AND space_id = $2`, nodeID, spaceID).Scan(&origParent, &deletedRoot, &slug, &deletedAt); err != nil {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		if deletedAt == nil || deletedRoot == nil || *deletedRoot != nodeID {
			return errs.New(errs.ErrValidationFailed, "only trashed batch roots can be restored")
		}

		// Compute internal max depth of trashed batch.
		var batchDepth int
		if err := tx.QueryRow(ctx, `
			WITH RECURSIVE b AS (
				SELECT id, 1 AS d FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_root_id = $1
				UNION ALL
				SELECT n.id, b.d + 1 FROM nodes n JOIN b ON n.parent_id = b.id AND n.space_id = $2
				WHERE n.deleted_root_id = $1 AND b.d <= 33
			)
			SELECT COALESCE(MAX(d), 1) FROM b
		`, nodeID, spaceID).Scan(&batchDepth); err != nil {
			return err
		}

		var targetParent *string
		if origParent != nil && *origParent != "" {
			var pSpace string
			var pDeleted *time.Time
			err := tx.QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1`, *origParent).Scan(&pSpace, &pDeleted)
			if err == nil && pSpace == spaceID && pDeleted == nil {
				pDepth, dErr := computeNodeDepthTx(ctx, tx, spaceID, *origParent)
				if dErr == nil && pDepth+batchDepth <= node.MaxTreeDepth {
					targetParent = origParent
				} else {
					fallbackToRoot = true
				}
			} else {
				fallbackToRoot = true
			}
		}

		// Collect restored IDs.
		rows, err := tx.Query(ctx, `SELECT id FROM nodes WHERE space_id = $1 AND deleted_root_id = $2`, spaceID, nodeID)
		if err != nil {
			return err
		}
		var restoredIDs []string
		for rows.Next() {
			var rid string
			if err := rows.Scan(&rid); err != nil {
				rows.Close()
				return err
			}
			restoredIDs = append(restoredIDs, rid)
		}
		rows.Close()

		finalSlug := dedupeSiblingSlugTx(ctx, tx, spaceID, targetParent, slug, nodeID)
		sortOrder, err := nextEndSortOrderTx(ctx, tx, spaceID, targetParent)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE nodes SET deleted_at = NULL, deleted_root_id = NULL, updated_at = NOW()
			WHERE id = ANY($1)
		`, restoredIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE nodes SET parent_id = $2, original_parent_id = NULL, slug = $3, sort_order = $4
			WHERE id = $1
		`, nodeID, targetParent, finalSlug, sortOrder); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE node_search_index SET deleted_at = NULL, updated_at = NOW() WHERE node_id = ANY($1)`, restoredIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE node_links SET target_state = 'active' WHERE target_node_id = ANY($1) AND target_state = 'trashed'`, restoredIDs); err != nil {
			return err
		}
		if targetParent != nil {
			if err := refreshHasChildrenTx(ctx, tx, spaceID, *targetParent); err != nil {
				return err
			}
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.restored", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":           nodeID,
				"fallback_to_root":  fallbackToRoot,
			})
		}
		return nil
	})
	if err != nil {
		return NodeDetail{}, false, err
	}
	detail, err := s.GetNode(ctx, nodeID)
	return detail, fallbackToRoot, err
}

// PurgeNode permanently removes a trashed batch root using bottom-up FK-safe ordering.
func (s *NodeService) PurgeNode(ctx context.Context, nodeID string, actor Actor) (int, error) {
	var spaceID string
	if err := s.txr.Pool().QueryRow(ctx, `SELECT space_id FROM nodes WHERE id = $1`, nodeID).Scan(&spaceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, errs.New(errs.ErrNotFound, "node not found")
		}
		return 0, err
	}

	var purgeIDs []string
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := postgres.AcquireSpaceTreeLock(ctx, tx, spaceID); err != nil {
			return err
		}
		var deletedAt *time.Time
		var deletedRoot *string
		if err := tx.QueryRow(ctx, `SELECT deleted_at, deleted_root_id FROM nodes WHERE id = $1 AND space_id = $2`, nodeID, spaceID).Scan(&deletedAt, &deletedRoot); err != nil {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		if deletedAt == nil || deletedRoot == nil || *deletedRoot != nodeID {
			return errs.New(errs.ErrValidationFailed, "only trashed batch roots can be permanently purged")
		}

		rows, err := tx.Query(ctx, `SELECT id FROM nodes WHERE space_id = $1 AND deleted_root_id = $2 AND deleted_at IS NOT NULL`, spaceID, nodeID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var pid string
			if err := rows.Scan(&pid); err != nil {
				rows.Close()
				return err
			}
			purgeIDs = append(purgeIDs, pid)
		}
		rows.Close()

		// Bottom-up explicit purge order (zero SQLSTATE 23503 conflicts).
		if _, err := tx.Exec(ctx, `UPDATE node_links SET target_state = 'purged' WHERE target_node_id = ANY($1)`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_links WHERE source_node_id = ANY($1)`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE nodes SET active_artifact_bundle_id = NULL WHERE id = ANY($1)`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_revisions WHERE node_id = ANY($1)`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM artifact_file_entries WHERE bundle_id IN (SELECT id FROM html_artifact_bundles WHERE node_id = ANY($1))`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_asset_refs WHERE node_id = ANY($1)`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM html_artifact_bundles WHERE node_id = ANY($1)`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM node_search_index WHERE node_id = ANY($1)`, purgeIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM nodes WHERE id = ANY($1)`, purgeIDs); err != nil {
			return err
		}

		if err := s.hooks.OnNodePurgedTx(ctx, tx, NodePurgedEvent{NodeIDs: purgeIDs, SpaceID: spaceID}); err != nil {
			return err
		}
		return nil
	})
	return len(purgeIDs), err
}

func (s *NodeService) collectSubtreeBlobs(ctx context.Context, srcSpaceID, rootNodeID string) ([]blobRefRow, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		WITH RECURSIVE subtree AS (
			SELECT id FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
			UNION ALL
			SELECT n.id FROM nodes n JOIN subtree s ON n.parent_id = s.id AND n.space_id = $2
			WHERE n.deleted_at IS NULL
		)
		SELECT DISTINCT mb.id, mb.sha256, mb.byte_size, mb.mime_type, mb.detected_ext, mb.original_filename, mb.storage_key
		FROM media_blobs mb
		WHERE mb.space_id = $2 AND mb.id IN (
			SELECT blob_id FROM node_asset_refs WHERE node_id IN (SELECT id FROM subtree)
			UNION
			SELECT afe.blob_id FROM artifact_file_entries afe
			JOIN html_artifact_bundles b ON b.id = afe.bundle_id
			WHERE b.node_id IN (SELECT id FROM subtree)
		)
	`, rootNodeID, srcSpaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []blobRefRow
	for rows.Next() {
		var b blobRefRow
		if err := rows.Scan(&b.ID, &b.SHA256, &b.ByteSize, &b.MIMEType, &b.Ext, &b.OrigName, &b.StorageKey); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func collectSubtreeBlobsTx(ctx context.Context, tx pgx.Tx, srcSpaceID string, subtreeIDs []string) ([]blobRefRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT mb.id, mb.sha256, mb.byte_size, mb.mime_type, mb.detected_ext, mb.original_filename, mb.storage_key
		FROM media_blobs mb
		WHERE mb.space_id = $1 AND mb.id IN (
			SELECT blob_id FROM node_asset_refs WHERE node_id = ANY($2)
			UNION
			SELECT afe.blob_id FROM artifact_file_entries afe
			JOIN html_artifact_bundles b ON b.id = afe.bundle_id
			WHERE b.node_id = ANY($2)
		)
	`, srcSpaceID, subtreeIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []blobRefRow
	for rows.Next() {
		var b blobRefRow
		if err := rows.Scan(&b.ID, &b.SHA256, &b.ByteSize, &b.MIMEType, &b.Ext, &b.OrigName, &b.StorageKey); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func computeNodeDepthTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string) (int, error) {
	var depth int
	err := tx.QueryRow(ctx, `
		WITH RECURSIVE anc AS (
			SELECT id, parent_id, 1 AS d FROM nodes WHERE id = $1 AND space_id = $2 AND deleted_at IS NULL
			UNION ALL
			SELECT n.id, n.parent_id, a.d + 1 FROM nodes n JOIN anc a ON n.id = a.parent_id AND n.space_id = $2
			WHERE n.deleted_at IS NULL AND a.d <= 33
		)
		SELECT COALESCE(MAX(d), 0) FROM anc
	`, nodeID, spaceID).Scan(&depth)
	return depth, err
}

func refreshHasChildrenTx(ctx context.Context, tx pgx.Tx, spaceID, parentID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE nodes SET has_children = EXISTS(
			SELECT 1 FROM nodes WHERE space_id = $1 AND parent_id = $2 AND deleted_at IS NULL
		) WHERE id = $2 AND space_id = $1
	`, spaceID, parentID)
	return err
}

func siblingSlugExistsTx(ctx context.Context, tx pgx.Tx, spaceID string, parentID *string, slug, excludeID string) bool {
	var exists bool
	_ = tx.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM nodes
			WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26)
			  AND slug = $3 AND deleted_at IS NULL AND id <> $4
		)
	`, spaceID, parentID, slug, excludeID).Scan(&exists)
	return exists
}

func dedupeSiblingSlugTx(ctx context.Context, tx pgx.Tx, spaceID string, parentID *string, base, excludeID string) string {
	return node.DedupeSlug(base, func(candidate string) bool {
		return siblingSlugExistsTx(ctx, tx, spaceID, parentID, candidate, excludeID)
	})
}

func nextEndSortOrderTx(ctx context.Context, tx pgx.Tx, spaceID string, parentID *string) (string, error) {
	var maxSort string
	_ = tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(sort_order), '') FROM nodes
		WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26) AND deleted_at IS NULL
	`, spaceID, parentID).Scan(&maxSort)
	next, err := fracindex.Between(maxSort, "")
	if err != nil || len(next) > fracindex.MaxKeyLen {
		if err := rebalanceSiblingsTx(ctx, tx, spaceID, parentID); err != nil {
			return "", err
		}
		_ = tx.QueryRow(ctx, `
			SELECT COALESCE(MAX(sort_order), '') FROM nodes
			WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26) AND deleted_at IS NULL
		`, spaceID, parentID).Scan(&maxSort)
		return fracindex.Between(maxSort, "")
	}
	return next, nil
}

func computeMoveSortOrderTx(ctx context.Context, tx pgx.Tx, spaceID string, parentID *string, movingID, pos string, anchorID *string) (string, error) {
	if pos == "inside" {
		return nextEndSortOrderTx(ctx, tx, spaceID, parentID)
	}
	rows, err := tx.Query(ctx, `
		SELECT id, sort_order FROM nodes
		WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26)
		  AND deleted_at IS NULL AND id <> $3
		ORDER BY sort_order ASC, id ASC
	`, spaceID, parentID, movingID)
	if err != nil {
		return "", err
	}
	type sib struct{ id, sort string }
	var sibs []sib
	for rows.Next() {
		var r sib
		if err := rows.Scan(&r.id, &r.sort); err != nil {
			rows.Close()
			return "", err
		}
		sibs = append(sibs, r)
	}
	rows.Close()

	anchorIdx := -1
	if anchorID != nil {
		for i, r := range sibs {
			if r.id == *anchorID {
				anchorIdx = i
				break
			}
		}
	}
	if anchorIdx < 0 {
		return nextEndSortOrderTx(ctx, tx, spaceID, parentID)
	}

	var lower, upper string
	if pos == "before" {
		if anchorIdx > 0 {
			lower = sibs[anchorIdx-1].sort
		}
		upper = sibs[anchorIdx].sort
	} else {
		lower = sibs[anchorIdx].sort
		if anchorIdx+1 < len(sibs) {
			upper = sibs[anchorIdx+1].sort
		}
	}
	mid, err := fracindex.Between(lower, upper)
	if err != nil || len(mid) > fracindex.MaxKeyLen {
		if err := rebalanceSiblingsTx(ctx, tx, spaceID, parentID); err != nil {
			return "", err
		}
		return nextEndSortOrderTx(ctx, tx, spaceID, parentID)
	}
	return mid, nil
}

func rebalanceSiblingsTx(ctx context.Context, tx pgx.Tx, spaceID string, parentID *string) error {
	rows, err := tx.Query(ctx, `
		SELECT id FROM nodes
		WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26) AND deleted_at IS NULL
		ORDER BY sort_order ASC, id ASC
	`, spaceID, parentID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var nid string
		if err := rows.Scan(&nid); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, nid)
	}
	rows.Close()
	if len(ids) == 0 {
		return nil
	}
	keys := fracindex.Rebalance(len(ids))
	for i, nid := range ids {
		if _, err := tx.Exec(ctx, `UPDATE nodes SET sort_order = $2 WHERE id = $1`, nid, keys[i]); err != nil {
			return err
		}
	}
	return nil
}

func normalizeTags(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		t := strings.ToLower(strings.TrimSpace(raw))
		if t == "" || len([]rune(t)) > 48 {
			continue
		}
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
		if len(out) >= 32 {
			break
		}
	}
	return out
}
