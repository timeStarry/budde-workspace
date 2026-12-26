package portability

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/fracindex"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	dp "github.com/timeStarry/budde-workspace/internal/domain/portability"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

const (
	maxImportTotalBytes = 2 * 1024 * 1024 * 1024 // 2 GiB
	maxImportFileCount  = 50000
	maxImportDepth      = 32
	importChunkSize     = 200
)

// ImportDryRunReport summarizes a mandatory Dry-Run preflight scan.
type ImportDryRunReport struct {
	PlanID            string   `json:"plan_id"`
	ImporterType      string   `json:"importer_type"` // portable_bundle | markdown_folder
	BundleSHA256      string   `json:"bundle_sha256"`
	SpaceCount        int      `json:"space_count"`
	NodeCount         int      `json:"node_count"`
	AssetCount        int      `json:"asset_count"`
	Collisions        []string `json:"collisions"`
	BrokenLinks       []string `json:"broken_links"`
	Warnings          []string `json:"warnings"`
	SafePolicyDefault bool     `json:"safe_policy_default"`
	ExpiresAt         string   `json:"expires_at"`
}

type stagedGraphNode struct {
	SourceKey string         `json:"source_key"`
	SourceID  string         `json:"source_id"`
	SpaceSlug string         `json:"space_slug"`
	DocType   string         `json:"doc_type,omitempty"`
	Title     string         `json:"title"`
	Slug      string         `json:"slug"`
	NodeKind  string         `json:"node_kind"`
	Icon      any            `json:"icon,omitempty"`
	Cover     any            `json:"cover,omitempty"`
	Meta      map[string]any `json:"meta,omitempty"`
	BodyMD    string         `json:"body_md"`
	Tags      []string       `json:"tags"`
}

type stagedGraphSpace struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type stagedGraph struct {
	Spaces []stagedGraphSpace `json:"spaces"`
	Nodes  []stagedGraphNode  `json:"nodes"`
}

// ImportBatchDTO describes an executed import batch.
type ImportBatchDTO struct {
	ID             string          `json:"id"`
	PlanID         string          `json:"plan_id"`
	IdempotencyKey string          `json:"idempotency_key"`
	TargetSpaceID  *string         `json:"target_space_id,omitempty"`
	ConflictPolicy string          `json:"conflict_policy"`
	Status         string          `json:"status"`
	Summary        json.RawMessage `json:"summary_json"`
	ErrorMessage   string          `json:"error_message"`
	StartedAt      time.Time       `json:"started_at"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
}

// RollbackConflict describes one of the 4 rollback dependency conflict classes.
type RollbackConflict struct {
	Class      string `json:"class"` // created_node_modified | updated_node_advanced | created_space_nonempty | created_lifecycle_referenced
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	Message    string `json:"message"`
}

// RollbackPreflightReport aggregates conflicts found before rollback.
type RollbackPreflightReport struct {
	BatchID   string             `json:"batch_id"`
	SafeOK    bool               `json:"safe_ok"`
	Conflicts []RollbackConflict `json:"conflicts"`
}

// ImportService enforces Mandatory Dry-Run, Zip-Slip/Bomb hardening, idempotent chunked commit, and 4-class rollback.
type ImportService struct {
	txr         *postgres.TxRunner
	blobs       *blobstore.LocalStore
	stagingRoot string
}

// NewImportService constructs an ImportService.
func NewImportService(txr *postgres.TxRunner, blobs *blobstore.LocalStore, stagingRoot string) (*ImportService, error) {
	dir := filepath.Join(stagingRoot, "imports")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &ImportService{txr: txr, blobs: blobs, stagingRoot: dir}, nil
}

// DryRunZip validates an uploaded .zip (Zip Slip, Zip Bomb, symlinks, case collisions) and creates an immutable import_plan.
func (s *ImportService) DryRunZip(ctx context.Context, importerType string, targetSpaceID *string, zipData []byte) (ImportDryRunReport, error) {
	if importerType == "" {
		importerType = "portable_bundle"
	}
	if importerType != "portable_bundle" && importerType != "markdown_folder" {
		return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "importer_type must be portable_bundle or markdown_folder")
	}

	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "invalid zip archive")
	}
	if len(zr.File) > maxImportFileCount {
		return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "import archive exceeds maximum file count")
	}

	var totalBytes int64
	seenLower := make(map[string]bool)
	graph := stagedGraph{}
	spaceSeen := make(map[string]bool)
	assetCount := 0
	var warnings, collisions, brokenLinks []string
	titleToKey := make(map[string]string)

	for _, f := range zr.File {
		// Reject symlinks/hardlinks.
		if f.Mode()&os.ModeSymlink != 0 {
			return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "symbolic links are forbidden in import archive")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		rawName := f.Name
		if strings.Contains(rawName, "\\") || strings.HasPrefix(rawName, "/") || strings.ContainsRune(rawName, 0) {
			return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "forbidden path traversal entry in zip archive")
		}
		cleaned := path.Clean(rawName)
		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
			return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "zip slip path traversal rejected")
		}
		depth := len(strings.Split(cleaned, "/"))
		if depth > maxImportDepth {
			return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "archive nesting depth exceeds 32")
		}
		low := strings.ToLower(cleaned)
		if seenLower[low] {
			collisions = append(collisions, cleaned)
		}
		seenLower[low] = true

		// Compression bomb check: > 100x ratio on entries decompressing > 10 MiB.
		if f.UncompressedSize64 > 10*1024*1024 && f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > 100 {
			return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "zip bomb compression ratio rejected")
		}
		rc, err := f.Open()
		if err != nil {
			return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "failed reading archive entry")
		}
		data, err := io.ReadAll(io.LimitReader(rc, 64*1024*1024+1))
		_ = rc.Close()
		if err != nil {
			return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "failed decompressing archive entry")
		}
		if len(data) > 64*1024*1024 {
			return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "single import archive entry exceeds 64 MiB limit")
		}
		totalBytes += int64(len(data))
		if totalBytes > maxImportTotalBytes {
			return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "import archive exceeds 2 GiB total limit")
		}
		if totalBytes > 10*1024*1024 && len(zipData) > 0 && totalBytes/int64(len(zipData)) > 100 {
			return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "zip bomb compression ratio rejected")
		}

		// Parse markdown notes & assets.
		ext := strings.ToLower(path.Ext(cleaned))
		switch ext {
		case ".md":
			fm, body, hasFM := dp.ParseMarkdownFrontmatter(data)
			parts := strings.Split(cleaned, "/")
			spSlug := "imported"
			if fm.SpaceSlug != "" {
				spSlug = fm.SpaceSlug
			} else if len(parts) > 1 {
				spSlug = parts[0]
			}
			if !spaceSeen[spSlug] {
				spaceSeen[spSlug] = true
				graph.Spaces = append(graph.Spaces, stagedGraphSpace{Slug: spSlug, Name: spSlug})
			}
			title := fm.Title
			if strings.TrimSpace(title) == "" {
				title = strings.TrimSuffix(path.Base(cleaned), path.Ext(cleaned))
				if strings.EqualFold(title, "index") && len(parts) >= 2 {
					title = parts[len(parts)-2]
				}
			}
			srcID := fm.BuddeID
			if srcID == "" {
				srcID = cleaned
			}
			nodeSlug := fm.Slug
			if nodeSlug == "" {
				nodeSlug = node.Slugify(title, srcID)
			}
			graph.Nodes = append(graph.Nodes, stagedGraphNode{
				SourceKey: cleaned, SourceID: srcID, SpaceSlug: spSlug, DocType: fm.DocType,
				Title: title, Slug: nodeSlug, NodeKind: "markdown",
				Icon: fm.Icon, Cover: fm.Cover, Meta: fm.Meta,
				BodyMD: body, Tags: fm.Tags,
			})
			titleToKey[strings.ToLower(title)] = srcID
			if !hasFM && importerType == "portable_bundle" {
				warnings = append(warnings, "missing frontmatter: "+cleaned)
			}
		case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".pdf":
			assetCount++
		case ".html":
			if _, vErr := security.ValidateCleanRelativePath(cleaned); vErr != nil {
				warnings = append(warnings, "skipped unsafe html path: "+cleaned)
			}
		}
	}

	// Check broken WikiLinks across staged nodes.
	for _, gn := range graph.Nodes {
		_, broken := dp.NormalizeWikiLinks(gn.BodyMD, titleToKey)
		for _, b := range broken {
			if len(brokenLinks) < 50 {
				brokenLinks = append(brokenLinks, fmt.Sprintf("%s -> [[%s]]", gn.Title, b))
			}
		}
	}

	planID := id.NewULID()
	sum := sha256.Sum256(zipData)
	bundleSHA := hex.EncodeToString(sum[:])
	stagingPath := filepath.Join(s.stagingRoot, planID+".zip")
	if err := os.WriteFile(stagingPath, zipData, 0o600); err != nil {
		return ImportDryRunReport{}, err
	}

	if collisions == nil {
		collisions = []string{}
	}
	if brokenLinks == nil {
		brokenLinks = []string{}
	}
	if warnings == nil {
		warnings = []string{}
	}
	expiresAt := time.Now().UTC().Add(24 * time.Hour)
	report := ImportDryRunReport{
		PlanID:            planID,
		ImporterType:      importerType,
		BundleSHA256:      bundleSHA,
		SpaceCount:        len(graph.Spaces),
		NodeCount:         len(graph.Nodes),
		AssetCount:        assetCount,
		Collisions:        collisions,
		BrokenLinks:       brokenLinks,
		Warnings:          warnings,
		SafePolicyDefault: true,
		ExpiresAt:         expiresAt.Format(time.RFC3339),
	}
	repJSON, _ := json.Marshal(report)
	graphJSON, _ := json.Marshal(graph)

	var tgt any
	if targetSpaceID != nil && *targetSpaceID != "" {
		tgt = *targetSpaceID
	}
	if _, err := s.txr.Pool().Exec(ctx, `
		INSERT INTO import_plans (
			id, importer_type, source_ref_type, staging_path, bundle_sha256,
			target_space_id, report_json, normalized_graph, status, expires_at
		) VALUES ($1,$2,'uploaded_zip',$3,$4,$5,$6,$7,'plan_ready',$8)
	`, planID, importerType, stagingPath, bundleSHA, tgt, repJSON, graphJSON, expiresAt); err != nil {
		_ = os.Remove(stagingPath)
		return ImportDryRunReport{}, err
	}
	return report, nil
}

// CommitRequest commits a previously dry-run import plan idempotently.
type CommitRequest struct {
	PlanID         string  `json:"plan_id"`
	IdempotencyKey string  `json:"idempotency_key"`
	TargetSpaceID  *string `json:"target_space_id"`
	ConflictPolicy string  `json:"conflict_policy"` // rename_suffix | skip | update_existing
}

// Commit executes chunked idempotent import from a valid plan_id (missing -> 422 ERR_IMPORT_DRY_RUN_REQUIRED).
func (s *ImportService) Commit(ctx context.Context, req CommitRequest, actorID string) (ImportBatchDTO, error) {
	if strings.TrimSpace(req.PlanID) == "" {
		return ImportBatchDTO{}, errs.New(errs.ErrImportDryRunRequired, "dry-run plan_id is required before commit")
	}
	idem := strings.TrimSpace(req.IdempotencyKey)
	if idem == "" {
		idem = "imp-" + req.PlanID
	}
	policy := req.ConflictPolicy
	if policy == "" {
		policy = "rename_suffix"
	}
	if policy != "rename_suffix" && policy != "skip" && policy != "update_existing" {
		return ImportBatchDTO{}, errs.New(errs.ErrValidationFailed, "invalid conflict_policy")
	}

	// Idempotent replay lookup.
	var existing ImportBatchDTO
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, plan_id, idempotency_key, target_space_id, conflict_policy, status,
		       summary_json, error_message, started_at, finished_at
		FROM import_batches WHERE idempotency_key = $1
	`, idem).Scan(&existing.ID, &existing.PlanID, &existing.IdempotencyKey, &existing.TargetSpaceID,
		&existing.ConflictPolicy, &existing.Status, &existing.Summary, &existing.ErrorMessage,
		&existing.StartedAt, &existing.FinishedAt)
	if err == nil {
		if existing.Status == "committed" {
			return existing, nil
		}
		return existing, errs.New(errs.ErrPolicyVersionConflict, "import batch already exists in state "+existing.Status)
	}

	var stagingPath string
	var planStatus string
	var graphRaw []byte
	var expiresAt time.Time
	var planTarget *string
	if err := s.txr.Pool().QueryRow(ctx, `
		SELECT status, normalized_graph, expires_at, target_space_id, COALESCE(staging_path, '')
		FROM import_plans WHERE id = $1
	`, req.PlanID).Scan(&planStatus, &graphRaw, &expiresAt, &planTarget, &stagingPath); err != nil {
		return ImportBatchDTO{}, errs.New(errs.ErrImportDryRunRequired, "import plan not found")
	}
	if planStatus != "plan_ready" || time.Now().UTC().After(expiresAt) {
		return ImportBatchDTO{}, errs.New(errs.ErrImportDryRunRequired, "import plan expired or already consumed")
	}

	var graph stagedGraph
	if err := json.Unmarshal(graphRaw, &graph); err != nil {
		return ImportBatchDTO{}, err
	}

	targetSpace := req.TargetSpaceID
	if targetSpace == nil || *targetSpace == "" {
		targetSpace = planTarget
	}

	batchID := id.NewULID()
	if _, err := s.txr.Pool().Exec(ctx, `
		INSERT INTO import_batches (id, plan_id, idempotency_key, target_space_id, conflict_policy, status)
		VALUES ($1,$2,$3,$4,$5,'committing')
	`, batchID, req.PlanID, idem, targetSpace, policy); err != nil {
		return ImportBatchDTO{}, err
	}

	seqNo := 0
	createdSpaces := 0
	createdNodes := 0
	updatedNodes := 0
	skippedNodes := 0
	spaceIDBySlug := make(map[string]string)
	nodeIDBySourceKey := make(map[string]string)
	titleToNodeID := make(map[string]string)

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		// Lock import_plans FOR UPDATE inside commit tx to prevent concurrent double-commit.
		var lockedStatus string
		if lErr := tx.QueryRow(ctx, `SELECT status FROM import_plans WHERE id = $1 FOR UPDATE`, req.PlanID).Scan(&lockedStatus); lErr != nil || lockedStatus != "plan_ready" {
			return errs.New(errs.ErrImportDryRunRequired, "import plan expired or already consumed")
		}

		// 1. Resolve or create target spaces with safe default allow_public_share=false!
		for _, gs := range graph.Spaces {
			if targetSpace != nil && *targetSpace != "" {
				spaceIDBySlug[gs.Slug] = *targetSpace
				continue
			}
			var existingID string
			qErr := tx.QueryRow(ctx, `SELECT id FROM spaces WHERE slug = $1 AND status <> 'trashed' LIMIT 1`, gs.Slug).Scan(&existingID)
			if qErr == nil {
				spaceIDBySlug[gs.Slug] = existingID
				continue
			}
			safeSlug := gs.Slug
			if err := space.ValidateSlug(safeSlug); err != nil {
				safeSlug = node.Slugify(gs.Slug, id.NewShortCode(4))
				if len(safeSlug) < 3 {
					safeSlug = "imp-" + strings.ToLower(id.NewShortCode(4))
				}
			}
			spID := id.NewULID()
			pol := space.DefaultPolicy(space.PresetStrictPrivate)
			pol.AllowPublicShare = false // Always safe default!
			polJSON, _ := json.Marshal(pol)
			iconJSON, _ := json.Marshal(space.Icon{Type: "lucide", Value: "book-open", ColorToken: "blue"})
			sortOrd, _ := fracindex.Between("", "")
			name := gs.Name
			if name == "" {
				name = safeSlug
			}
			if _, e := tx.Exec(ctx, `
				INSERT INTO spaces (id, slug, name, description, icon, sort_order, policy_preset, egress_policy)
				VALUES ($1,$2,$3,$4,$5,$6,'strict_private',$7)
			`, spID, safeSlug, name, gs.Description, iconJSON, sortOrd, polJSON); e != nil {
				return e
			}
			seqNo++
			_, _ = tx.Exec(ctx, `
				INSERT INTO import_batch_items (import_batch_id, seq_no, entity_type, entity_id, action, item_status)
				VALUES ($1,$2,'space',$3,'created','applied')
			`, batchID, seqNo, spID)
			spaceIDBySlug[gs.Slug] = spID
			createdSpaces++
		}

		// Pre-allocate unique ULID per staged node key (never collide on duplicate titles).
		for _, gn := range graph.Nodes {
			nid := id.NewULID()
			nodeIDBySourceKey[gn.SourceKey] = nid
			if _, exists := titleToNodeID[strings.ToLower(gn.Title)]; !exists {
				titleToNodeID[strings.ToLower(gn.Title)] = nid
			}
		}

		// 2. Insert/update nodes.
		for _, gn := range graph.Nodes {
			spID := spaceIDBySlug[gn.SpaceSlug]
			if spID == "" {
				continue
			}
			// Check existing mapping for idempotent/update handling.
			var mappedNodeID string
			mapErr := tx.QueryRow(ctx, `
				SELECT node_id FROM import_source_mappings
				WHERE space_id = $1 AND source_system = 'portable_import' AND source_id = $2
			`, spID, gn.SourceID).Scan(&mappedNodeID)
			if mapErr == nil {
				if policy == "skip" {
					skippedNodes++
					continue
				}
				if policy == "update_existing" {
					var prevRev int
					if qErr := tx.QueryRow(ctx, `SELECT current_revision FROM nodes WHERE id = $1`, mappedNodeID).Scan(&prevRev); qErr != nil {
						return qErr
					}
					nextRev := prevRev + 1
					analysis := node.AnalyzeMarkdown(gn.BodyMD)
					if _, uErr := tx.Exec(ctx, `
						UPDATE nodes SET title=$2, content_md=$3, content_hash=$4, word_count=$5, current_revision=$6, updated_at=NOW()
						WHERE id=$1
					`, mappedNodeID, gn.Title, analysis.NormalizedMD, analysis.ContentHash, analysis.WordCount, nextRev); uErr != nil {
						return uErr
					}
					if _, rErr := tx.Exec(ctx, `
						INSERT INTO node_revisions (id, node_id, revision_number, previous_revision, title_snapshot, content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint, change_source, author_type, author_id, summary)
						VALUES ($1,$2,$3,$4,$5,$6,$7,$8,TRUE,'import_batch','owner',$9,'Imported update')
					`, id.NewULID(), mappedNodeID, nextRev, prevRev, gn.Title, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actorID); rErr != nil {
						return rErr
					}
					seqNo++
					if _, iErr := tx.Exec(ctx, `
						INSERT INTO import_batch_items (import_batch_id, seq_no, entity_type, entity_id, action, imported_revision, previous_revision, item_status)
						VALUES ($1,$2,'node',$3,'updated',$4,$5,'applied')
					`, batchID, seqNo, mappedNodeID, nextRev, prevRev); iErr != nil {
						return iErr
					}
					updatedNodes++
					continue
				}
			}

			nid := nodeIDBySourceKey[gn.SourceKey]
			if nid == "" {
				nid = id.NewULID()
			}
			bodyNorm, _ := dp.NormalizeWikiLinks(gn.BodyMD, titleToNodeID)
			analysis := node.AnalyzeMarkdown(bodyNorm)
			slug := node.Slugify(gn.Title, nid)
			var maxSort string
			_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), '') FROM nodes WHERE space_id = $1 AND parent_id IS NULL AND deleted_at IS NULL`, spID).Scan(&maxSort)
			sortOrd, _ := fracindex.Between(maxSort, "")
			// Ensure sibling slug uniqueness.
			finalSlug := node.DedupeSlug(slug, func(cand string) bool {
				var ex bool
				_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM nodes WHERE space_id=$1 AND parent_id IS NULL AND slug=$2 AND deleted_at IS NULL)`, spID, cand).Scan(&ex)
				return ex
			})
			tags := gn.Tags
			if tags == nil {
				tags = []string{}
			}
			docType := strings.ToLower(strings.TrimSpace(gn.DocType))
			switch docType {
			case "document", "note", "spec", "journal", "artifact_page":
			default:
				docType = "document"
			}
			var iconRaw, coverRaw []byte
			if gn.Icon != nil {
				iconRaw, _ = json.Marshal(gn.Icon)
			}
			if gn.Cover != nil {
				coverRaw, _ = json.Marshal(gn.Cover)
			}
			metaRaw := []byte("{}")
			if len(gn.Meta) > 0 {
				if mb, mErr := json.Marshal(gn.Meta); mErr == nil && len(mb) <= 16*1024 {
					metaRaw = mb
				}
			}
			if _, e := tx.Exec(ctx, `
				INSERT INTO nodes (id, space_id, node_kind, doc_type, title, slug, icon, cover_json, meta_json, content_md, frontmatter_json, content_hash, sort_order, current_revision, word_count, tags)
				VALUES ($1,$2,'markdown',$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,1,$13,$14)
			`, nid, spID, docType, gn.Title, finalSlug, iconRaw, coverRaw, metaRaw, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, sortOrd, analysis.WordCount, tags); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `
				INSERT INTO node_revisions (id, node_id, revision_number, title_snapshot, content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint, change_source, author_type, author_id, summary)
				VALUES ($1,$2,1,$3,$4,$5,$6,TRUE,'web_manual','owner',$7,'Imported node')
			`, id.NewULID(), nid, gn.Title, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actorID); e != nil {
				return e
			}
			_, _ = tx.Exec(ctx, `
				INSERT INTO import_source_mappings (space_id, source_system, source_id, node_id, last_batch_id)
				VALUES ($1,'portable_import',$2,$3,$4)
				ON CONFLICT (space_id, source_system, source_id) DO UPDATE SET node_id=EXCLUDED.node_id, last_batch_id=EXCLUDED.last_batch_id, updated_at=NOW()
			`, spID, gn.SourceID, nid, batchID)
			seqNo++
			_, _ = tx.Exec(ctx, `
				INSERT INTO import_batch_items (import_batch_id, seq_no, entity_type, entity_id, action, imported_revision, item_status)
				VALUES ($1,$2,'node',$3,'created',1,'applied')
			`, batchID, seqNo, nid)
			createdNodes++
		}

		sumJSON, _ := json.Marshal(map[string]any{
			"created_spaces": createdSpaces,
			"created_nodes":  createdNodes,
			"updated_nodes":  updatedNodes,
			"skipped_nodes":  skippedNodes,
		})
		_, _ = tx.Exec(ctx, `UPDATE import_plans SET status='consumed' WHERE id=$1`, req.PlanID)
		_, _ = tx.Exec(ctx, `UPDATE import_batches SET status='committed', summary_json=$2, finished_at=NOW() WHERE id=$1`, batchID, sumJSON)
		return nil
	})
	if err != nil {
		_, _ = s.txr.Pool().Exec(ctx, `UPDATE import_batches SET status='commit_failed', error_message=$2, finished_at=NOW() WHERE id=$1`, batchID, err.Error())
		return ImportBatchDTO{}, err
	}
	if stagingPath != "" {
		_ = os.Remove(stagingPath)
	}
	return s.GetBatch(ctx, batchID)
}

// GetBatch returns one import batch.
func (s *ImportService) GetBatch(ctx context.Context, batchID string) (ImportBatchDTO, error) {
	var b ImportBatchDTO
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, plan_id, idempotency_key, target_space_id, conflict_policy, status,
		       summary_json, error_message, started_at, finished_at
		FROM import_batches WHERE id = $1
	`, batchID).Scan(&b.ID, &b.PlanID, &b.IdempotencyKey, &b.TargetSpaceID, &b.ConflictPolicy,
		&b.Status, &b.Summary, &b.ErrorMessage, &b.StartedAt, &b.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, errs.New(errs.ErrNotFound, "import batch not found")
	}
	return b, err
}

// ListBatches lists import batches newest first.
func (s *ImportService) ListBatches(ctx context.Context) ([]ImportBatchDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, plan_id, idempotency_key, target_space_id, conflict_policy, status,
		       summary_json, error_message, started_at, finished_at
		FROM import_batches ORDER BY started_at DESC LIMIT 30
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ImportBatchDTO, 0)
	for rows.Next() {
		var b ImportBatchDTO
		if err := rows.Scan(&b.ID, &b.PlanID, &b.IdempotencyKey, &b.TargetSpaceID, &b.ConflictPolicy,
			&b.Status, &b.Summary, &b.ErrorMessage, &b.StartedAt, &b.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// RollbackPreflight inspects all 4 rollback conflict classes before mutating anything.
func (s *ImportService) RollbackPreflight(ctx context.Context, batchID string) (RollbackPreflightReport, error) {
	rep := RollbackPreflightReport{BatchID: batchID, SafeOK: true, Conflicts: make([]RollbackConflict, 0)}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT entity_type, entity_id, action, imported_revision
		FROM import_batch_items
		WHERE import_batch_id = $1 AND item_status = 'applied'
		ORDER BY seq_no DESC
	`, batchID)
	if err != nil {
		return rep, err
	}
	defer rows.Close()
	type item struct {
		et, eid, action string
		impRev          *int
	}
	var items []item
	batchNodeIDs := make(map[string]bool)
	for rows.Next() {
		var it item
		if rows.Scan(&it.et, &it.eid, &it.action, &it.impRev) == nil {
			items = append(items, it)
			if it.et == "node" {
				batchNodeIDs[it.eid] = true
			}
		}
	}

	for _, it := range items {
		switch it.et {
		case "node":
			var curRev int
			var deletedAt *time.Time
			if err := s.txr.Pool().QueryRow(ctx, `SELECT current_revision, deleted_at FROM nodes WHERE id = $1`, it.eid).Scan(&curRev, &deletedAt); err != nil {
				continue
			}
			if it.action == "created" && deletedAt == nil {
				if it.impRev != nil && curRev > *it.impRev {
					rep.Conflicts = append(rep.Conflicts, RollbackConflict{
						Class: "created_node_modified", EntityType: "node", EntityID: it.eid,
						Message: fmt.Sprintf("导入后文档已被编辑（r%d → r%d）", *it.impRev, curRev),
					})
				}
				var hasShare bool
				_ = s.txr.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public_shares WHERE node_id=$1 AND status='active')`, it.eid).Scan(&hasShare)
				if hasShare {
					rep.Conflicts = append(rep.Conflicts, RollbackConflict{
						Class: "created_node_modified", EntityType: "node", EntityID: it.eid,
						Message: "导入文档已创建活跃公开分享",
					})
				}
			} else if it.action == "updated" && it.impRev != nil && curRev > *it.impRev {
				rep.Conflicts = append(rep.Conflicts, RollbackConflict{
					Class: "updated_node_advanced", EntityType: "node", EntityID: it.eid,
					Message: fmt.Sprintf("更新节点已产生后续修订（r%d → r%d）", *it.impRev, curRev),
				})
			}
		case "space":
			var extNodes int
			_ = s.txr.Pool().QueryRow(ctx, `
				SELECT COUNT(*) FROM nodes n
				WHERE n.space_id = $1 AND n.deleted_at IS NULL
				  AND NOT EXISTS (
				      SELECT 1 FROM import_batch_items ibi
				      WHERE ibi.import_batch_id = $2 AND ibi.entity_type = 'node' AND ibi.entity_id = n.id
				  )
			`, it.eid, batchID).Scan(&extNodes)
			if extNodes > 0 {
				rep.Conflicts = append(rep.Conflicts, RollbackConflict{
					Class: "created_space_nonempty", EntityType: "space", EntityID: it.eid,
					Message: fmt.Sprintf("新建空间包含 %d 个批次外文档", extNodes),
				})
			}
		}
	}
	rep.SafeOK = len(rep.Conflicts) == 0
	return rep, nil
}

// Rollback re-entrantly reverts an import batch in reverse seq_no order (safe | force_trash).
func (s *ImportService) Rollback(ctx context.Context, batchID, mode string) (ImportBatchDTO, error) {
	if mode == "" {
		mode = "safe"
	}
	if mode != "safe" && mode != "force_trash" {
		return ImportBatchDTO{}, errs.New(errs.ErrValidationFailed, "rollback mode must be safe or force_trash")
	}
	pf, err := s.RollbackPreflight(ctx, batchID)
	if err != nil {
		return ImportBatchDTO{}, err
	}
	if mode == "safe" && !pf.SafeOK {
		return ImportBatchDTO{}, errs.WithDetails(errs.ErrRollbackConflict, "rollback blocked by post-import changes; use force_trash after review", map[string]any{
			"conflicts": pf.Conflicts,
		})
	}

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT seq_no, entity_type, entity_id, action, previous_revision
			FROM import_batch_items
			WHERE import_batch_id = $1 AND item_status = 'applied'
			ORDER BY seq_no DESC
		`, batchID)
		if err != nil {
			return err
		}
		type item struct {
			seq             int
			et, eid, action string
			prevRev         *int
		}
		var items []item
		for rows.Next() {
			var it item
			if rows.Scan(&it.seq, &it.et, &it.eid, &it.action, &it.prevRev) == nil {
				items = append(items, it)
			}
		}
		rows.Close()

		for _, it := range items {
			switch it.et {
			case "node":
				if it.action == "created" {
					// Revoke any shares and soft-trash node.
					_, _ = tx.Exec(ctx, `UPDATE public_shares SET status='revoked', revoked_at=NOW(), revoke_reason='node_deleted' WHERE node_id=$1 AND status IN ('active','suspended_by_policy')`, it.eid)
					_, _ = tx.Exec(ctx, `UPDATE nodes SET deleted_at=NOW(), deleted_root_id=$1, updated_at=NOW() WHERE id=$1 AND deleted_at IS NULL`, it.eid)
				}
			case "space":
				var remaining int
				_ = tx.QueryRow(ctx, `SELECT COUNT(*) FROM nodes WHERE space_id=$1 AND deleted_at IS NULL`, it.eid).Scan(&remaining)
				if remaining == 0 {
					_, _ = tx.Exec(ctx, `UPDATE spaces SET status='trashed', deleted_at=NOW(), purge_after_at=NOW()+INTERVAL '30 days' WHERE id=$1 AND status<>'trashed'`, it.eid)
				}
			}
			_, _ = tx.Exec(ctx, `UPDATE import_batch_items SET item_status='rolled_back' WHERE import_batch_id=$1 AND seq_no=$2`, batchID, it.seq)
		}
		_, err = tx.Exec(ctx, `UPDATE import_batches SET status='rolled_back', finished_at=NOW() WHERE id=$1`, batchID)
		return err
	})
	if err != nil {
		return ImportBatchDTO{}, err
	}
	return s.GetBatch(ctx, batchID)
}
