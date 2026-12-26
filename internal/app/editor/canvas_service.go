package editor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/canvas"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/fracindex"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

const (
	MaxCanvasSceneBytes = 8 * 1024 * 1024
	MaxCanvasSVGBytes   = 2 * 1024 * 1024
)

// CanvasService manages Excalidraw canvas nodes, OCC scene saves, and Agent semantic diagram layouts.
type CanvasService struct {
	txr    *postgres.TxRunner
	events workspace.EventPublisher
	outbox func(ctx context.Context, tx pgx.Tx, spaceID, entityType, entityID, eventType string) error
}

// SetOutboxHook registers a transactional sync outbox callback invoked on canvas mutations.
func (s *CanvasService) SetOutboxHook(fn func(ctx context.Context, tx pgx.Tx, spaceID, entityType, entityID, eventType string) error) {
	s.outbox = fn
}

// NewCanvasService constructs a CanvasService.
func NewCanvasService(txr *postgres.TxRunner, events workspace.EventPublisher) *CanvasService {
	return &CanvasService{txr: txr, events: events}
}

// CanvasDetail returns the canvas scene, semantic spec, SVG preview, and OCC revision.
type CanvasDetail struct {
	NodeID        string          `json:"node_id"`
	SpaceID       string          `json:"space_id"`
	Title         string          `json:"title"`
	SchemaVersion int             `json:"schema_version"`
	SceneJSON     json.RawMessage `json:"scene_json"`
	SemanticJSON  json.RawMessage `json:"semantic_json,omitempty"`
	PreviewSVG    string          `json:"preview_svg"`
	Revision      int             `json:"revision"`
	UpdatedByType string          `json:"updated_by_type"`
	UpdatedByID   string          `json:"updated_by_id"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

// CreateCanvasRequest creates a blank canvas node in a space.
type CreateCanvasRequest struct {
	ParentID *string `json:"parent_id"`
	Title    string  `json:"title"`
}

// SaveCanvasRequest persists an Excalidraw scene with strict OCC on canvas_scenes.revision.
type SaveCanvasRequest struct {
	ExpectedRevision int             `json:"expected_revision"`
	SceneJSON        json.RawMessage `json:"scene_json"`
	PreviewSVG       string          `json:"preview_svg,omitempty"`
}

// UpsertSemanticDiagramRequest generates or incrementally updates a canvas from a semantic graph spec.
type UpsertSemanticDiagramRequest struct {
	NodeID            string                 `json:"node_id,omitempty"`
	ParentID          *string                `json:"parent_id,omitempty"`
	Title             string                 `json:"title,omitempty"`
	Diagram           canvas.SemanticDiagram `json:"diagram"`
	PreservePositions *bool                  `json:"preserve_positions,omitempty"` // default true
	ReplaceAll        bool                   `json:"replace_all,omitempty"`
}

// SemanticCanvasResult summarizes the created/updated canvas for both UI and MCP Agents.
type SemanticCanvasResult struct {
	NodeID         string `json:"node_id"`
	SpaceID        string `json:"space_id"`
	SpaceSlug      string `json:"space_slug"`
	Title          string `json:"title"`
	CanvasRevision int    `json:"canvas_revision"`
	ElementCount   int    `json:"element_count"`
	EmbedMarkdown  string `json:"embed_markdown"`
	PreviewSVG     string `json:"preview_svg"`
}

func defaultEmptyScene() json.RawMessage {
	return json.RawMessage(`{"type":"excalidraw","version":2,"source":"budde-workspace","elements":[],"appState":{"gridSize":20,"viewBackgroundColor":"#ffffff"},"files":{}}`)
}

func hashText(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// CreateCanvasNode creates a new canvas node (node_kind='markdown', doc_type='canvas') plus initial canvas_scenes row.
func (s *CanvasService) CreateCanvasNode(ctx context.Context, spaceID string, req CreateCanvasRequest, actor workspace.Actor) (CanvasDetail, error) {
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "未命名画板"
	}
	if len([]rune(title)) > 255 {
		return CanvasDetail{}, errs.New(errs.ErrValidationFailed, "title exceeds 255 characters")
	}

	nodeID := id.NewULID()
	slug := node.Slugify(title, nodeID)
	summaryMD := "# " + title + "\n\n（可交互画板文档）\n"
	contentHash := hashText(summaryMD)
	emptyScene := defaultEmptyScene()

	var out CanvasDetail
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		if err := postgres.AcquireSpaceTreeLock(ctx, tx, spaceID); err != nil {
			return err
		}
		var spStatus space.Status
		if err := tx.QueryRow(ctx, `SELECT status FROM spaces WHERE id = $1 FOR UPDATE`, spaceID).Scan(&spStatus); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "space not found")
			}
			return err
		}
		if spStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}

		if req.ParentID != nil && *req.ParentID != "" {
			var pSpace string
			var pDel *time.Time
			if err := tx.QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1`, *req.ParentID).Scan(&pSpace, &pDel); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return errs.New(errs.ErrNotFound, "parent node not found")
				}
				return err
			}
			if pSpace != spaceID {
				return errs.New(errs.ErrCrossSpaceParentForbidden, "parent belongs to different space")
			}
			if pDel != nil {
				return errs.New(errs.ErrNodeTrashed, "parent node is trashed")
			}
		}

		var lastOrder *string
		_ = tx.QueryRow(ctx, `
			SELECT sort_order FROM nodes
			WHERE space_id = $1 AND deleted_at IS NULL
			  AND (($2::char(26) IS NULL AND parent_id IS NULL) OR parent_id = $2::char(26))
			ORDER BY sort_order DESC LIMIT 1
		`, spaceID, req.ParentID).Scan(&lastOrder)
		prevKey := ""
		if lastOrder != nil {
			prevKey = *lastOrder
		}
		sortOrder, err := fracindex.Between(prevKey, "")
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO nodes (
				id, space_id, parent_id, node_kind, doc_type, title, slug,
				content_md, frontmatter_json, content_hash, sort_order, current_revision, tags, word_count
			) VALUES ($1, $2, $3, 'markdown', 'canvas', $4, $5, $6, '{}'::jsonb, $7, $8, 1, '{}', 0)
		`, nodeID, spaceID, req.ParentID, title, slug, summaryMD, contentHash, sortOrder); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint,
				change_source, author_type, author_id, summary
			) VALUES ($1, $2, 1, NULL, $3, $4, '{}'::jsonb, $5, TRUE, 'web_manual', $6, $7, 'Initial canvas')
		`, id.NewULID(), nodeID, title, summaryMD, contentHash, actor.Type, actor.ID); err != nil {
			return err
		}
		if req.ParentID != nil && *req.ParentID != "" {
			_, _ = tx.Exec(ctx, `UPDATE nodes SET has_children = TRUE WHERE id = $1`, *req.ParentID)
		}

		var createdAt, updatedAt time.Time
		if err := tx.QueryRow(ctx, `
			INSERT INTO canvas_scenes (node_id, space_id, schema_version, scene_json, preview_svg, revision, updated_by_type, updated_by_id)
			VALUES ($1, $2, 1, $3, '', 1, $4, $5)
			RETURNING created_at, updated_at
		`, nodeID, spaceID, emptyScene, actor.Type, actor.ID).Scan(&createdAt, &updatedAt); err != nil {
			return err
		}

		out = CanvasDetail{
			NodeID:        nodeID,
			SpaceID:       spaceID,
			Title:         title,
			SchemaVersion: 1,
			SceneJSON:     emptyScene,
			PreviewSVG:    "",
			Revision:      1,
			UpdatedByType: actor.Type,
			UpdatedByID:   actor.ID,
			CreatedAt:     createdAt,
			UpdatedAt:     updatedAt,
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.created", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":   nodeID,
				"parent_id": req.ParentID,
				"node_kind": "markdown",
				"doc_type":  "canvas",
				"title":     title,
			})
		}
		return nil
	})
	return out, err
}

// GetCanvas loads a canvas node's scene, semantic spec, SVG preview, and OCC revision.
func (s *CanvasService) GetCanvas(ctx context.Context, nodeID string) (CanvasDetail, error) {
	var out CanvasDetail
	var sceneRaw, semRaw []byte
	var deletedAt *time.Time
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT n.id, n.space_id, n.title, n.deleted_at,
		       COALESCE(c.schema_version, 1), COALESCE(c.scene_json, '{"type":"excalidraw","version":2,"elements":[],"appState":{},"files":{}}'::jsonb),
		       c.semantic_json, COALESCE(c.preview_svg, ''), COALESCE(c.revision, 1),
		       COALESCE(c.updated_by_type, 'owner'), COALESCE(c.updated_by_id, ''),
		       COALESCE(c.created_at, n.created_at), COALESCE(c.updated_at, n.updated_at)
		FROM nodes n
		LEFT JOIN canvas_scenes c ON c.node_id = n.id
		WHERE n.id = $1 AND n.doc_type = 'canvas'
	`, nodeID).Scan(
		&out.NodeID, &out.SpaceID, &out.Title, &deletedAt,
		&out.SchemaVersion, &sceneRaw, &semRaw, &out.PreviewSVG, &out.Revision,
		&out.UpdatedByType, &out.UpdatedByID, &out.CreatedAt, &out.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, errs.New(errs.ErrNotFound, "canvas node not found")
	}
	if err != nil {
		return out, err
	}
	if deletedAt != nil {
		return out, errs.New(errs.ErrNodeTrashed, "canvas node is in trash")
	}
	out.SceneJSON = json.RawMessage(sceneRaw)
	if len(semRaw) > 0 && string(semRaw) != "null" {
		out.SemanticJSON = json.RawMessage(semRaw)
	}
	return out, nil
}

// SaveCanvasScene saves an Excalidraw scene with strict OCC revision checking.
func (s *CanvasService) SaveCanvasScene(ctx context.Context, nodeID string, req SaveCanvasRequest, actor workspace.Actor) (CanvasDetail, error) {
	if req.ExpectedRevision < 1 {
		return CanvasDetail{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	if len(req.SceneJSON) > MaxCanvasSceneBytes {
		return CanvasDetail{}, errs.New(errs.ErrPayloadTooLarge, "canvas scene exceeds 8 MiB limit")
	}
	if len(req.PreviewSVG) > MaxCanvasSVGBytes {
		return CanvasDetail{}, errs.New(errs.ErrPayloadTooLarge, "canvas preview SVG exceeds 2 MiB limit")
	}
	if len(req.SceneJSON) == 0 || !json.Valid(req.SceneJSON) {
		return CanvasDetail{}, errs.New(errs.ErrValidationFailed, "invalid scene_json")
	}

	var out CanvasDetail
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, title, docType string
		var deletedAt *time.Time
		var spStatus space.Status
		err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.title, n.doc_type, n.deleted_at, s.status
			FROM nodes n JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1 FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &title, &docType, &deletedAt, &spStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "canvas node not found")
		}
		if err != nil {
			return err
		}
		if docType != "canvas" {
			return errs.New(errs.ErrValidationFailed, "node is not a canvas document")
		}
		if spStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "canvas node is trashed")
		}

		// Ensure row exists.
		_, _ = tx.Exec(ctx, `
			INSERT INTO canvas_scenes (node_id, space_id, schema_version, scene_json, revision, updated_by_type, updated_by_id)
			VALUES ($1, $2, 1, $3, 1, $4, $5)
			ON CONFLICT (node_id) DO NOTHING
		`, nodeID, spaceID, defaultEmptyScene(), actor.Type, actor.ID)

		var curRev int
		var semRaw []byte
		var createdAt time.Time
		if err := tx.QueryRow(ctx, `
			SELECT revision, semantic_json, created_at FROM canvas_scenes WHERE node_id = $1 FOR UPDATE
		`, nodeID).Scan(&curRev, &semRaw, &createdAt); err != nil {
			return err
		}
		if curRev != req.ExpectedRevision {
			return errs.WithDetails(errs.ErrRevisionConflict, "canvas revision mismatch", map[string]any{
				"node_id":           nodeID,
				"expected_revision": req.ExpectedRevision,
				"current_revision":  curRev,
			})
		}

		nextRev := curRev + 1
		var updatedAt time.Time
		if err := tx.QueryRow(ctx, `
			UPDATE canvas_scenes
			SET scene_json = $2,
			    preview_svg = CASE WHEN $3 <> '' THEN $3 ELSE preview_svg END,
			    revision = $4,
			    updated_by_type = $5,
			    updated_by_id = $6,
			    updated_at = NOW()
			WHERE node_id = $1
			RETURNING updated_at
		`, nodeID, req.SceneJSON, req.PreviewSVG, nextRev, actor.Type, actor.ID).Scan(&updatedAt); err != nil {
			return err
		}
		_, _ = tx.Exec(ctx, `UPDATE nodes SET updated_at = NOW() WHERE id = $1`, nodeID)
		if s.outbox != nil {
			_ = s.outbox(ctx, tx, spaceID, "node", nodeID, "upsert")
		}

		out = CanvasDetail{
			NodeID:        nodeID,
			SpaceID:       spaceID,
			Title:         title,
			SchemaVersion: 1,
			SceneJSON:     req.SceneJSON,
			PreviewSVG:    req.PreviewSVG,
			Revision:      nextRev,
			UpdatedByType: actor.Type,
			UpdatedByID:   actor.ID,
			CreatedAt:     createdAt,
			UpdatedAt:     updatedAt,
		}
		if len(semRaw) > 0 && string(semRaw) != "null" {
			out.SemanticJSON = json.RawMessage(semRaw)
		}
		return nil
	})
	return out, err
}

// UpsertSemanticDiagram deterministically lays out a semantic diagram into an Excalidraw scene + SVG + Markdown summary.
func (s *CanvasService) UpsertSemanticDiagram(ctx context.Context, spaceID string, req UpsertSemanticDiagramRequest, actor workspace.Actor) (SemanticCanvasResult, error) {
	diagram, err := canvas.ValidateDiagram(req.Diagram)
	if err != nil {
		return SemanticCanvasResult{}, err
	}
	preservePos := true
	if req.PreservePositions != nil {
		preservePos = *req.PreservePositions
	}

	targetNodeID := strings.TrimSpace(req.NodeID)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = strings.TrimSpace(diagram.Title)
	}
	if targetNodeID == "" {
		if title == "" {
			title = "架构画板"
		}
		created, cErr := s.CreateCanvasNode(ctx, spaceID, CreateCanvasRequest{
			ParentID: req.ParentID,
			Title:    title,
		}, actor)
		if cErr != nil {
			return SemanticCanvasResult{}, cErr
		}
		targetNodeID = created.NodeID
	}

	var out SemanticCanvasResult
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spID, spSlug, curTitle, docType string
		var deletedAt *time.Time
		var spStatus space.Status
		err := tx.QueryRow(ctx, `
			SELECT n.space_id, s.slug, n.title, n.doc_type, n.deleted_at, s.status
			FROM nodes n JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1 FOR UPDATE OF n
		`, targetNodeID).Scan(&spID, &spSlug, &curTitle, &docType, &deletedAt, &spStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "canvas node not found")
		}
		if err != nil {
			return err
		}
		if spaceID != "" && spID != spaceID {
			return errs.New(errs.ErrNotFound, "canvas node not found in space")
		}
		if docType != "canvas" {
			return errs.New(errs.ErrValidationFailed, "target node is not a canvas document")
		}
		if spStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "canvas node is trashed")
		}

		finalTitle := curTitle
		if title != "" {
			finalTitle = title
		}

		var existingSceneRaw []byte
		curRev := 0
		err = tx.QueryRow(ctx, `SELECT scene_json, revision FROM canvas_scenes WHERE node_id = $1 FOR UPDATE`, targetNodeID).Scan(&existingSceneRaw, &curRev)
		if errors.Is(err, pgx.ErrNoRows) {
			existingSceneRaw = defaultEmptyScene()
			curRev = 0
		} else if err != nil {
			return err
		}

		var preserved map[string]canvas.Rect
		if preservePos {
			preserved = canvas.ExtractPreservedNodeRects(existingSceneRaw)
		}
		layout := canvas.ComputeLayout(diagram, preserved)
		sceneRaw, elemCount, bErr := canvas.BuildExcalidrawScene(diagram, layout, existingSceneRaw, req.ReplaceAll)
		if bErr != nil {
			return bErr
		}
		previewSVG := canvas.RenderPreviewSVG(diagram, layout)
		summaryMD := canvas.RenderMarkdownSummary(finalTitle, diagram)
		semRaw, _ := json.Marshal(diagram)
		nextRev := curRev + 1

		if _, err := tx.Exec(ctx, `
			INSERT INTO canvas_scenes (node_id, space_id, schema_version, scene_json, semantic_json, preview_svg, revision, updated_by_type, updated_by_id)
			VALUES ($1, $2, 1, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (node_id) DO UPDATE SET
				scene_json = EXCLUDED.scene_json,
				semantic_json = EXCLUDED.semantic_json,
				preview_svg = EXCLUDED.preview_svg,
				revision = EXCLUDED.revision,
				updated_by_type = EXCLUDED.updated_by_type,
				updated_by_id = EXCLUDED.updated_by_id,
				updated_at = NOW()
		`, targetNodeID, spID, sceneRaw, semRaw, previewSVG, nextRev, actor.Type, actor.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE nodes SET title = $2, content_md = $3, content_hash = $4, updated_at = NOW()
			WHERE id = $1
		`, targetNodeID, finalTitle, summaryMD, hashText(summaryMD)); err != nil {
			return err
		}
		if s.outbox != nil {
			_ = s.outbox(ctx, tx, spID, "node", targetNodeID, "upsert")
		}

		out = SemanticCanvasResult{
			NodeID:         targetNodeID,
			SpaceID:        spID,
			SpaceSlug:      spSlug,
			Title:          finalTitle,
			CanvasRevision: nextRev,
			ElementCount:   elemCount,
			EmbedMarkdown:  fmt.Sprintf("![[%s|display=canvas,height=440]]", targetNodeID),
			PreviewSVG:     previewSVG,
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.content_updated", &spID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":         targetNodeID,
				"doc_type":        "canvas",
				"canvas_revision": nextRev,
			})
		}
		return nil
	})
	return out, err
}
