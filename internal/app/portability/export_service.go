package portability

import (
	"archive/zip"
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
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	dp "github.com/timeStarry/budde-workspace/internal/domain/portability"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
)

const MaxConcurrentExports = 2

// ExportJobDTO describes an async Portable Workspace Bundle v1.0 export job.
type ExportJobDTO struct {
	ID           string     `json:"id"`
	RequestedBy  string     `json:"requested_by"`
	ScopeMode    string     `json:"scope_mode"` // single_space | all_spaces
	SpaceID      *string    `json:"space_id,omitempty"`
	Status       string     `json:"status"` // queued | running | ready | failed | expired
	ZipSHA256    *string    `json:"zip_sha256,omitempty"`
	TotalBytes   int64      `json:"total_bytes"`
	GCLockActive bool       `json:"gc_lock_active"`
	ExpiresAt    time.Time  `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
}

// ExportService builds Portable Workspace Bundle v1.0 zip archives with concurrency cap 2 & R4 GC lock.
type ExportService struct {
	txr         *postgres.TxRunner
	blobs       *blobstore.LocalStore
	stagingRoot string

	mu     sync.Mutex
	active int
}

// NewExportService constructs an ExportService.
func NewExportService(txr *postgres.TxRunner, blobs *blobstore.LocalStore, stagingRoot string) (*ExportService, error) {
	dir := filepath.Join(stagingRoot, "exports")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &ExportService{txr: txr, blobs: blobs, stagingRoot: dir}, nil
}

// CreateExport creates and runs an async export job (enforcing max 2 concurrent exports -> 429).
func (s *ExportService) CreateExport(ctx context.Context, requestedBy, scopeMode string, spaceID *string, runSync bool) (ExportJobDTO, error) {
	if scopeMode == "" {
		scopeMode = "all_spaces"
	}
	if scopeMode != "single_space" && scopeMode != "all_spaces" {
		return ExportJobDTO{}, errs.New(errs.ErrValidationFailed, "scope_mode must be single_space or all_spaces")
	}
	if scopeMode == "single_space" && (spaceID == nil || strings.TrimSpace(*spaceID) == "") {
		return ExportJobDTO{}, errs.New(errs.ErrValidationFailed, "space_id is required for single_space export")
	}

	s.mu.Lock()
	if s.active >= MaxConcurrentExports {
		s.mu.Unlock()
		return ExportJobDTO{}, errs.New(errs.ErrExportConcurrencyLimit, "maximum concurrent export limit (2) reached")
	}
	s.active++
	s.mu.Unlock()

	jobID := id.NewULID()
	expiresAt := time.Now().UTC().Add(1 * time.Hour)
	if _, err := s.txr.Pool().Exec(ctx, `
		INSERT INTO export_jobs (id, requested_by, scope_mode, space_id, status, gc_lock_active, expires_at)
		VALUES ($1, $2, $3, $4, 'running', TRUE, $5)
	`, jobID, requestedBy, scopeMode, spaceID, expiresAt); err != nil {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
		return ExportJobDTO{}, err
	}

	if runSync {
		s.runExport(context.Background(), jobID, scopeMode, spaceID)
		return s.GetJob(ctx, jobID)
	}
	go s.runExport(context.Background(), jobID, scopeMode, spaceID)
	return s.GetJob(ctx, jobID)
}

func (s *ExportService) runExport(ctx context.Context, jobID, scopeMode string, spaceID *string) {
	defer func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}()

	zipPath := filepath.Join(s.stagingRoot, jobID+".zip")
	f, err := os.Create(zipPath)
	if err != nil {
		s.failJob(ctx, jobID)
		return
	}
	zw := zip.NewWriter(f)

	type bundleManifestSpace struct {
		ID          string `json:"id"`
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
		NodeCount   int    `json:"node_count"`
		AssetCount  int    `json:"asset_count"`
	}
	manifest := struct {
		Format     string                `json:"format"`
		Version    string                `json:"version"`
		ExportedAt time.Time             `json:"exported_at"`
		ScopeMode  string                `json:"scope_mode"`
		Spaces     []bundleManifestSpace `json:"spaces"`
	}{
		Format:     "budde-portable-bundle",
		Version:    "1.0",
		ExportedAt: time.Now().UTC(),
		ScopeMode:  scopeMode,
	}

	var spFilter any
	if scopeMode == "single_space" && spaceID != nil {
		spFilter = *spaceID
	}
	sRows, err := s.txr.Pool().Query(ctx, `
		SELECT id, slug, name, description FROM spaces
		WHERE status <> 'trashed' AND ($1::char(26) IS NULL OR id = $1::char(26))
		ORDER BY sort_order ASC, id ASC
	`, spFilter)
	if err != nil {
		_ = zw.Close()
		_ = f.Close()
		s.failJob(ctx, jobID)
		return
	}
	type spMeta struct{ id, slug, name, desc string }
	var spaces []spMeta
	for sRows.Next() {
		var sp spMeta
		if sRows.Scan(&sp.id, &sp.slug, &sp.name, &sp.desc) == nil {
			spaces = append(spaces, sp)
		}
	}
	sRows.Close()

	for _, sp := range spaces {
		safeSp := dp.SanitizeSegment(sp.slug, sp.id)
		spYAML, _ := yaml.Marshal(map[string]any{
			"id":          sp.id,
			"slug":        sp.slug,
			"name":        sp.name,
			"description": sp.desc,
		})
		writeZipEntry(zw, path.Join(safeSp, "_space.yaml"), spYAML)

		nRows, qErr := s.txr.Pool().Query(ctx, `
			SELECT n.id, n.parent_id, n.node_kind, n.doc_type, n.slug, n.title, n.icon, n.cover_json, n.meta_json,
			       n.content_md, n.tags, n.sort_order, n.current_revision, n.has_children, n.created_at, n.updated_at,
			       COALESCE(b.bundle_kind, '')
			FROM nodes n
			LEFT JOIN html_artifact_bundles b ON b.id = n.active_artifact_bundle_id
			WHERE n.space_id = $1 AND n.deleted_at IS NULL
			ORDER BY n.created_at ASC, n.id ASC
		`, sp.id)
		if qErr != nil {
			continue
		}
		var treeInputs []dp.TreeNodeInput
		type fnRow struct {
			id, kind, docType, slug, title, sortOrder, bundleKind string
			iconRaw, coverRaw, metaRaw                            []byte
			parentID                                              *string
			contentMD                                             *string
			tags                                                  []string
			rev                                                   int
			created, updated                                      time.Time
		}
		nodeMap := make(map[string]fnRow)
		for nRows.Next() {
			var fn fnRow
			var hasKids bool
			if nRows.Scan(&fn.id, &fn.parentID, &fn.kind, &fn.docType, &fn.slug, &fn.title,
				&fn.iconRaw, &fn.coverRaw, &fn.metaRaw, &fn.contentMD,
				&fn.tags, &fn.sortOrder, &fn.rev, &hasKids, &fn.created, &fn.updated, &fn.bundleKind) == nil {
				nodeMap[fn.id] = fn
				treeInputs = append(treeInputs, dp.TreeNodeInput{
					ID: fn.id, ParentID: fn.parentID, NodeKind: fn.kind, BundleKind: fn.bundleKind,
					Slug: fn.slug, Title: fn.title, HasChildren: hasKids, CreatedAt: fn.created,
				})
			}
		}
		nRows.Close()

		mapped := dp.MapSpaceTree(safeSp, treeInputs, 200, false)
		for nid, mp := range mapped {
			fn := nodeMap[nid]
			if fn.kind == "markdown" {
				body := ""
				if fn.contentMD != nil {
					body = *fn.contentMD
				}
				pid := ""
				if fn.parentID != nil {
					pid = *fn.parentID
				}
				var iconVal, coverVal any
				if len(fn.iconRaw) > 0 && string(fn.iconRaw) != "null" {
					_ = json.Unmarshal(fn.iconRaw, &iconVal)
				}
				if len(fn.coverRaw) > 0 && string(fn.coverRaw) != "null" {
					_ = json.Unmarshal(fn.coverRaw, &coverVal)
				}
				var metaVal map[string]any
				if len(fn.metaRaw) > 0 && string(fn.metaRaw) != "null" {
					_ = json.Unmarshal(fn.metaRaw, &metaVal)
				}
				mdBytes, mErr := dp.MarshalMarkdownWithFrontmatter(dp.DocumentFrontmatter{
					BuddeID: fn.id, SpaceSlug: sp.slug, DocType: fn.docType, Title: fn.title, Slug: fn.slug,
					Icon: iconVal, Cover: coverVal, Meta: metaVal,
					ParentID: pid, SortOrder: fn.sortOrder, Tags: fn.tags, Revision: fn.rev,
					CreatedAt: fn.created, UpdatedAt: fn.updated,
				}, body)
				if mErr == nil {
					writeZipEntry(zw, mp.MainKey, mdBytes)
				}
			} else {
				var storageKey string
				if qErr := s.txr.Pool().QueryRow(ctx, `
					SELECT mb.storage_key FROM artifact_file_entries afe
					JOIN html_artifact_bundles b ON b.id = afe.bundle_id
					JOIN nodes n ON n.active_artifact_bundle_id = b.id
					JOIN media_blobs mb ON mb.id = afe.blob_id
					WHERE n.id = $1 AND afe.relative_path = b.entry_path LIMIT 1
				`, fn.id).Scan(&storageKey); qErr == nil {
					if data, rErr := s.blobs.ReadAll(ctx, storageKey); rErr == nil {
						writeZipEntry(zw, mp.MainKey, data)
					}
				}
			}
		}

		// Assets
		assetCount := 0
		aRows, aErr := s.txr.Pool().Query(ctx, `
			SELECT DISTINCT mb.sha256, mb.detected_ext, mb.storage_key
			FROM media_blobs mb
			JOIN node_asset_refs nar ON nar.blob_id = mb.id
			JOIN nodes n ON n.id = nar.node_id
			WHERE mb.space_id = $1 AND n.deleted_at IS NULL AND mb.gc_state <> 'deleting'
		`, sp.id)
		if aErr == nil {
			for aRows.Next() {
				var sha, ext, key string
				if aRows.Scan(&sha, &ext, &key) == nil {
					if data, rErr := s.blobs.ReadAll(ctx, key); rErr == nil {
						safeExt := strings.TrimPrefix(ext, ".")
						if safeExt == "" {
							safeExt = "bin"
						}
						writeZipEntry(zw, path.Join(safeSp, "assets", sha[:2], sha+"."+safeExt), data)
						assetCount++
					}
				}
			}
			aRows.Close()
		}

		manifest.Spaces = append(manifest.Spaces, bundleManifestSpace{
			ID: sp.id, Slug: sp.slug, Name: sp.name, Description: sp.desc,
			NodeCount: len(nodeMap), AssetCount: assetCount,
		})
	}

	manBytes, _ := json.MarshalIndent(manifest, "", "  ")
	writeZipEntry(zw, "bundle.manifest.json", manBytes)
	_ = zw.Close()
	_ = f.Close()

	// Compute zip_sha256 and total_bytes.
	zf, err := os.Open(zipPath)
	if err != nil {
		s.failJob(ctx, jobID)
		return
	}
	h := sha256.New()
	total, _ := io.Copy(h, zf)
	_ = zf.Close()
	shaHex := hex.EncodeToString(h.Sum(nil))

	_, _ = s.txr.Pool().Exec(ctx, `
		UPDATE export_jobs
		SET status = 'ready', artifact_path = $2, zip_sha256 = $3, total_bytes = $4,
		    gc_lock_active = FALSE, finished_at = NOW()
		WHERE id = $1
	`, jobID, zipPath, shaHex, total)
}

func (s *ExportService) failJob(ctx context.Context, jobID string) {
	_, _ = s.txr.Pool().Exec(ctx, `
		UPDATE export_jobs SET status = 'failed', gc_lock_active = FALSE, finished_at = NOW() WHERE id = $1
	`, jobID)
}

// GetJob returns status for one export job.
func (s *ExportService) GetJob(ctx context.Context, jobID string) (ExportJobDTO, error) {
	var j ExportJobDTO
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT id, requested_by, scope_mode, space_id, status, zip_sha256, total_bytes,
		       gc_lock_active, expires_at, created_at, finished_at
		FROM export_jobs WHERE id = $1
	`, jobID).Scan(&j.ID, &j.RequestedBy, &j.ScopeMode, &j.SpaceID, &j.Status, &j.ZipSHA256,
		&j.TotalBytes, &j.GCLockActive, &j.ExpiresAt, &j.CreatedAt, &j.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, errs.New(errs.ErrNotFound, "export job not found")
	}
	return j, err
}

// ListJobs lists recent export jobs.
func (s *ExportService) ListJobs(ctx context.Context) ([]ExportJobDTO, error) {
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT id, requested_by, scope_mode, space_id, status, zip_sha256, total_bytes,
		       gc_lock_active, expires_at, created_at, finished_at
		FROM export_jobs ORDER BY created_at DESC LIMIT 25
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ExportJobDTO, 0)
	for rows.Next() {
		var j ExportJobDTO
		if err := rows.Scan(&j.ID, &j.RequestedBy, &j.ScopeMode, &j.SpaceID, &j.Status, &j.ZipSHA256,
			&j.TotalBytes, &j.GCLockActive, &j.ExpiresAt, &j.CreatedAt, &j.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// GetDownloadPath returns the validated staging zip path for a ready export job.
func (s *ExportService) GetDownloadPath(ctx context.Context, jobID string) (string, error) {
	var status string
	var p *string
	err := s.txr.Pool().QueryRow(ctx, `SELECT status, artifact_path FROM export_jobs WHERE id = $1`, jobID).Scan(&status, &p)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errs.New(errs.ErrNotFound, "export job not found")
	}
	if err != nil {
		return "", err
	}
	if status != "ready" || p == nil || *p == "" {
		return "", errs.New(errs.ErrValidationFailed, "export job is not ready for download")
	}
	if _, err := os.Stat(*p); err != nil {
		return "", errs.New(errs.ErrNotFound, "export archive expired or missing")
	}
	return *p, nil
}

func writeZipEntry(zw *zip.Writer, name string, data []byte) {
	w, err := zw.Create(name)
	if err != nil {
		return
	}
	_, _ = w.Write(data)
}

var _ = fmt.Sprintf
