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
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"gopkg.in/yaml.v3"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/fracindex"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	dp "github.com/timeStarry/budde-workspace/internal/domain/portability"
	"github.com/timeStarry/budde-workspace/internal/domain/search"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

const (
	maxImportTotalBytes = 4 * 1024 * 1024 * 1024 // 4 GiB
	maxImportFileCount  = 50000
	maxImportDepth      = 32
)

var validULIDRE = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)

// ImportDryRunReport summarizes a mandatory Dry-Run preflight scan.
type ImportDryRunReport struct {
	PlanID            string   `json:"plan_id"`
	ImporterType      string   `json:"importer_type"` // portable_bundle | markdown_folder
	BundleSHA256      string   `json:"bundle_sha256"`
	SpaceCount        int      `json:"space_count"`
	NodeCount         int      `json:"node_count"`
	ArtifactCount     int      `json:"artifact_count"`
	AssetCount        int      `json:"asset_count"`
	Collisions        []string `json:"collisions"`
	BrokenLinks       []string `json:"broken_links"`
	Warnings          []string `json:"warnings"`
	SafePolicyDefault bool     `json:"safe_policy_default"`
	ExpiresAt         string   `json:"expires_at"`
}

type stagedGraphNode struct {
	SourceKey         string         `json:"source_key"`
	SourceID          string         `json:"source_id"`
	ParentSourceID    string         `json:"parent_source_id,omitempty"`
	SpaceSlug         string         `json:"space_slug"`
	DocType           string         `json:"doc_type,omitempty"`
	Title             string         `json:"title"`
	Slug              string         `json:"slug"`
	NodeKind          string         `json:"node_kind"` // markdown | html_artifact
	ArtifactEntryPath string         `json:"artifact_entry_path,omitempty"`
	Icon              any            `json:"icon,omitempty"`
	Cover             any            `json:"cover,omitempty"`
	Meta              map[string]any `json:"meta,omitempty"`
	BodyMD            string         `json:"body_md,omitempty"`
	Tags              []string       `json:"tags,omitempty"`
	SortOrder         string         `json:"sort_order,omitempty"`
	CreatedAt         time.Time      `json:"created_at,omitempty"`
	UpdatedAt         time.Time      `json:"updated_at,omitempty"`
}

type stagedGraphAsset struct {
	SpaceSlug string `json:"space_slug"`
	EntryPath string `json:"entry_path"`
	Filename  string `json:"filename"`
	ByteSize  int64  `json:"byte_size"`
}

type stagedGraphSpace struct {
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Icon        *space.Icon `json:"icon,omitempty"`
}

type stagedGraph struct {
	Spaces []stagedGraphSpace `json:"spaces"`
	Nodes  []stagedGraphNode  `json:"nodes"`
	Assets []stagedGraphAsset `json:"assets,omitempty"`
}

type spaceMetaYAML struct {
	Slug        string      `yaml:"slug"`
	Name        string      `yaml:"name"`
	Description string      `yaml:"description"`
	Icon        *space.Icon `yaml:"icon"`
}

type artifactMetaYAML struct {
	BuddeID   string         `yaml:"budde_id"`
	SpaceSlug string         `yaml:"space_slug"`
	Title     string         `yaml:"title"`
	Slug      string         `yaml:"slug"`
	ParentID  string         `yaml:"parent_id"`
	SortOrder string         `yaml:"sort_order"`
	Tags      []string       `yaml:"tags"`
	Meta      map[string]any `yaml:"meta"`
	CreatedAt time.Time      `yaml:"created_at"`
	UpdatedAt time.Time      `yaml:"updated_at"`
}

type bundleEntry struct {
	CleanedPath string
	Size        int64
	ReadAll     func(limit int64) ([]byte, error)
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

	var entries []bundleEntry
	var totalBytes int64
	seenLower := make(map[string]bool)
	var collisions []string

	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "symbolic links are forbidden in import archive")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		cleaned, vErr := validateBundleRelativePath(f.Name)
		if vErr != nil {
			return ImportDryRunReport{}, vErr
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
		if int64(f.UncompressedSize64) > security.MaxAttachmentBytes {
			return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "single import archive entry exceeds attachment size limit")
		}
		totalBytes += int64(f.UncompressedSize64)
		if totalBytes > maxImportTotalBytes {
			return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "import archive exceeds 4 GiB total limit")
		}
		if totalBytes > 10*1024*1024 && len(zipData) > 0 && totalBytes/int64(len(zipData)) > 100 {
			return ImportDryRunReport{}, errs.New(errs.ErrPayloadTooLarge, "zip bomb compression ratio rejected")
		}

		zf := f
		entries = append(entries, bundleEntry{
			CleanedPath: cleaned,
			Size:        int64(zf.UncompressedSize64),
			ReadAll: func(limit int64) ([]byte, error) {
				rc, oErr := zf.Open()
				if oErr != nil {
					return nil, oErr
				}
				defer rc.Close()
				data, rErr := io.ReadAll(io.LimitReader(rc, limit+1))
				if rErr != nil {
					return nil, rErr
				}
				if int64(len(data)) > limit {
					return nil, errs.New(errs.ErrPayloadTooLarge, "archive entry exceeds size limit")
				}
				return data, nil
			},
		})
	}

	planID := id.NewULID()
	sum := sha256.Sum256(zipData)
	bundleSHA := hex.EncodeToString(sum[:])
	stagingPath := filepath.Join(s.stagingRoot, planID+".zip")
	if err := os.WriteFile(stagingPath, zipData, 0o600); err != nil {
		return ImportDryRunReport{}, err
	}
	report, err := s.scanAndStagePlan(ctx, planID, importerType, "uploaded_zip", stagingPath, bundleSHA, targetSpaceID, entries, collisions)
	if err != nil {
		_ = os.Remove(stagingPath)
		return ImportDryRunReport{}, err
	}
	return report, nil
}

// DryRunDir scans a local Portable Workspace Bundle directory without copying binary assets into RAM or Postgres.
func (s *ImportService) DryRunDir(ctx context.Context, importerType string, targetSpaceID *string, dirPath string) (ImportDryRunReport, error) {
	if importerType == "" {
		importerType = "portable_bundle"
	}
	if importerType != "portable_bundle" && importerType != "markdown_folder" {
		return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "importer_type must be portable_bundle or markdown_folder")
	}
	absDir, err := filepath.Abs(strings.TrimSpace(dirPath))
	if err != nil {
		return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "invalid bundle directory path")
	}
	st, err := os.Stat(absDir)
	if err != nil || !st.IsDir() {
		return ImportDryRunReport{}, errs.New(errs.ErrValidationFailed, "bundle path does not exist or is not a directory")
	}

	var entries []bundleEntry
	var totalBytes int64
	seenLower := make(map[string]bool)
	var collisions []string
	h := sha256.New()

	err = filepath.WalkDir(absDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == absDir {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errs.New(errs.ErrValidationFailed, "symbolic links are forbidden in import directory")
		}
		if d.IsDir() {
			return nil
		}
		rel, rErr := filepath.Rel(absDir, p)
		if rErr != nil {
			return rErr
		}
		cleaned, vErr := validateBundleRelativePath(filepath.ToSlash(rel))
		if vErr != nil {
			return vErr
		}
		info, iErr := d.Info()
		if iErr != nil {
			return iErr
		}
		if info.Size() > security.MaxAttachmentBytes {
			return errs.New(errs.ErrPayloadTooLarge, "single bundle file exceeds attachment size limit: "+cleaned)
		}
		totalBytes += info.Size()
		if totalBytes > maxImportTotalBytes {
			return errs.New(errs.ErrPayloadTooLarge, "import directory exceeds 4 GiB total limit")
		}
		if len(entries) >= maxImportFileCount {
			return errs.New(errs.ErrPayloadTooLarge, "import directory exceeds maximum file count")
		}
		low := strings.ToLower(cleaned)
		if seenLower[low] {
			collisions = append(collisions, cleaned)
		}
		seenLower[low] = true
		fmt.Fprintf(h, "%s:%d:%d\n", cleaned, info.Size(), info.ModTime().Unix())

		fullPath := p
		entries = append(entries, bundleEntry{
			CleanedPath: cleaned,
			Size:        info.Size(),
			ReadAll: func(limit int64) ([]byte, error) {
				f, oErr := os.Open(fullPath)
				if oErr != nil {
					return nil, oErr
				}
				defer f.Close()
				data, rdErr := io.ReadAll(io.LimitReader(f, limit+1))
				if rdErr != nil {
					return nil, rdErr
				}
				if int64(len(data)) > limit {
					return nil, errs.New(errs.ErrPayloadTooLarge, "bundle file exceeds size limit")
				}
				return data, nil
			},
		})
		return nil
	})
	if err != nil {
		return ImportDryRunReport{}, err
	}

	planID := id.NewULID()
	bundleSHA := hex.EncodeToString(h.Sum(nil))
	return s.scanAndStagePlan(ctx, planID, importerType, "local_dir", absDir, bundleSHA, targetSpaceID, entries, collisions)
}

func validateBundleRelativePath(rawName string) (string, error) {
	if strings.Contains(rawName, "\\") || strings.HasPrefix(rawName, "/") || strings.ContainsRune(rawName, 0) {
		return "", errs.New(errs.ErrValidationFailed, "forbidden path traversal entry in import bundle")
	}
	cleaned := path.Clean(rawName)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", errs.New(errs.ErrValidationFailed, "path traversal rejected in import bundle")
	}
	if len(strings.Split(cleaned, "/")) > maxImportDepth {
		return "", errs.New(errs.ErrValidationFailed, "archive nesting depth exceeds 32")
	}
	return cleaned, nil
}

func isImportableAssetExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".avif", ".svg",
		".pdf", ".zip", ".docx", ".xlsx", ".pptx",
		".mp3", ".ogg", ".wav", ".mp4", ".webm",
		".txt", ".csv", ".json":
		return true
	}
	return false
}

func (s *ImportService) scanAndStagePlan(
	ctx context.Context,
	planID, importerType, sourceRefType, stagingPath, bundleSHA string,
	targetSpaceID *string,
	entries []bundleEntry,
	collisions []string,
) (ImportDryRunReport, error) {
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].CleanedPath < entries[j].CleanedPath
	})

	// Pass 1: load _space.yaml and sidecar *.meta.yaml files first.
	spaceMetaByDir := make(map[string]spaceMetaYAML)
	artifactMetaByPath := make(map[string]artifactMetaYAML)
	for _, ent := range entries {
		base := path.Base(ent.CleanedPath)
		parts := strings.Split(ent.CleanedPath, "/")
		if base == "_space.yaml" && len(parts) == 2 {
			if raw, err := ent.ReadAll(64 * 1024); err == nil {
				var sm spaceMetaYAML
				if yaml.Unmarshal(raw, &sm) == nil {
					if sm.Slug == "" {
						sm.Slug = parts[0]
					}
					spaceMetaByDir[parts[0]] = sm
				}
			}
			continue
		}
		if strings.HasSuffix(base, ".meta.yaml") {
			if raw, err := ent.ReadAll(64 * 1024); err == nil {
				var am artifactMetaYAML
				if yaml.Unmarshal(raw, &am) == nil {
					artifactMetaByPath[ent.CleanedPath] = am
				}
			}
		}
	}

	graph := stagedGraph{}
	spaceSeen := make(map[string]bool)
	ensureSpace := func(spSlug, dirKey string) {
		if spaceSeen[spSlug] {
			return
		}
		spaceSeen[spSlug] = true
		gs := stagedGraphSpace{Slug: spSlug, Name: spSlug}
		if sm, ok := spaceMetaByDir[dirKey]; ok {
			if strings.TrimSpace(sm.Name) != "" {
				gs.Name = strings.TrimSpace(sm.Name)
			}
			gs.Description = strings.TrimSpace(sm.Description)
			gs.Icon = sm.Icon
		}
		graph.Spaces = append(graph.Spaces, gs)
	}

	var warnings, brokenLinks []string
	resolver := make(map[string]string)
	artifactCount := 0

	// Pass 2: stage markdown nodes, html_artifact nodes, and media assets.
	for _, ent := range entries {
		cleaned := ent.CleanedPath
		base := path.Base(cleaned)
		if base == "bundle.manifest.json" || base == "workspace.manifest.json" || base == "_space.yaml" || strings.HasSuffix(base, ".meta.yaml") {
			continue
		}
		parts := strings.Split(cleaned, "/")
		dirKey := "imported"
		if len(parts) > 1 {
			dirKey = parts[0]
		}
		ext := strings.ToLower(path.Ext(cleaned))

		// Assets under <space>/assets/... take priority over generic extension matching.
		inAssetsDir := len(parts) >= 3 && parts[1] == "assets"
		if inAssetsDir {
			if isImportableAssetExt(ext) {
				spSlug := dirKey
				if sm, ok := spaceMetaByDir[dirKey]; ok && sm.Slug != "" {
					spSlug = sm.Slug
				}
				ensureSpace(spSlug, dirKey)
				graph.Assets = append(graph.Assets, stagedGraphAsset{
					SpaceSlug: spSlug,
					EntryPath: cleaned,
					Filename:  base,
					ByteSize:  ent.Size,
				})
			}
			continue
		}

		switch ext {
		case ".md":
			data, err := ent.ReadAll(int64(node.MaxMarkdownBytes) + 64*1024)
			if err != nil {
				return ImportDryRunReport{}, err
			}
			fm, body, hasFM := dp.ParseMarkdownFrontmatter(data)
			if len(body) > node.MaxMarkdownBytes {
				warnings = append(warnings, fmt.Sprintf("markdown exceeds 2 MiB limit (%d bytes): %s", len(body), cleaned))
				continue
			}
			spSlug := dirKey
			if fm.SpaceSlug != "" {
				spSlug = fm.SpaceSlug
			} else if sm, ok := spaceMetaByDir[dirKey]; ok && sm.Slug != "" {
				spSlug = sm.Slug
			}
			ensureSpace(spSlug, dirKey)

			title := strings.TrimSpace(fm.Title)
			if title == "" {
				title = strings.TrimSuffix(base, path.Ext(base))
				if strings.EqualFold(title, "index") && len(parts) >= 2 {
					title = parts[len(parts)-2]
				}
			}
			title = clampRunes(title, 255)
			srcID := strings.TrimSpace(fm.BuddeID)
			if srcID == "" {
				srcID = cleaned
			}
			nodeSlug := strings.TrimSpace(fm.Slug)
			if nodeSlug == "" {
				nodeSlug = node.Slugify(title, srcID)
			}
			graph.Nodes = append(graph.Nodes, stagedGraphNode{
				SourceKey:      cleaned,
				SourceID:       srcID,
				ParentSourceID: strings.TrimSpace(fm.ParentID),
				SpaceSlug:      spSlug,
				DocType:        fm.DocType,
				Title:          title,
				Slug:           nodeSlug,
				NodeKind:       "markdown",
				Icon:           fm.Icon,
				Cover:          fm.Cover,
				Meta:           fm.Meta,
				BodyMD:         body,
				Tags:           fm.Tags,
				SortOrder:      strings.TrimSpace(fm.SortOrder),
				CreatedAt:      fm.CreatedAt,
				UpdatedAt:      fm.UpdatedAt,
			})
			resolver[srcID] = srcID
			resolver[strings.ToLower(srcID)] = srcID
			if _, ok := resolver[strings.ToLower(title)]; !ok {
				resolver[strings.ToLower(title)] = srcID
			}
			if !hasFM && importerType == "portable_bundle" {
				warnings = append(warnings, "missing frontmatter: "+cleaned)
			}

		case ".html":
			if _, vErr := security.ValidateCleanRelativePath(cleaned); vErr != nil {
				warnings = append(warnings, "skipped unsafe html path: "+cleaned)
				continue
			}
			// Skip private multi-file bundle sub-assets (_bundle/).
			if strings.Contains(cleaned, "/_bundle/") {
				continue
			}
			sidecarPath := strings.TrimSuffix(cleaned, ".html") + ".meta.yaml"
			if strings.EqualFold(base, "index.html") {
				sidecarPath = path.Join(path.Dir(cleaned), "_artifact.meta.yaml")
			}
			am, hasSidecar := artifactMetaByPath[sidecarPath]
			if !hasSidecar && importerType != "portable_bundle" {
				continue
			}
			spSlug := dirKey
			if am.SpaceSlug != "" {
				spSlug = am.SpaceSlug
			} else if sm, ok := spaceMetaByDir[dirKey]; ok && sm.Slug != "" {
				spSlug = sm.Slug
			}
			ensureSpace(spSlug, dirKey)

			title := strings.TrimSpace(am.Title)
			if title == "" {
				title = strings.TrimSuffix(base, path.Ext(base))
				if strings.EqualFold(title, "index") && len(parts) >= 2 {
					title = parts[len(parts)-2]
				}
			}
			title = clampRunes(title, 255)
			srcID := strings.TrimSpace(am.BuddeID)
			if srcID == "" {
				srcID = cleaned
			}
			nodeSlug := strings.TrimSpace(am.Slug)
			if nodeSlug == "" {
				nodeSlug = node.Slugify(title, srcID)
			}
			graph.Nodes = append(graph.Nodes, stagedGraphNode{
				SourceKey:         cleaned,
				SourceID:          srcID,
				ParentSourceID:    strings.TrimSpace(am.ParentID),
				SpaceSlug:         spSlug,
				DocType:           "artifact_page",
				Title:             title,
				Slug:              nodeSlug,
				NodeKind:          "html_artifact",
				ArtifactEntryPath: cleaned,
				Meta:              am.Meta,
				Tags:              am.Tags,
				SortOrder:         strings.TrimSpace(am.SortOrder),
				CreatedAt:         am.CreatedAt,
				UpdatedAt:         am.UpdatedAt,
			})
			resolver[srcID] = srcID
			resolver[strings.ToLower(srcID)] = srcID
			if _, ok := resolver[strings.ToLower(title)]; !ok {
				resolver[strings.ToLower(title)] = srcID
			}
			artifactCount++

		default:
			if isImportableAssetExt(ext) {
				spSlug := dirKey
				if sm, ok := spaceMetaByDir[dirKey]; ok && sm.Slug != "" {
					spSlug = sm.Slug
				}
				ensureSpace(spSlug, dirKey)
				graph.Assets = append(graph.Assets, stagedGraphAsset{
					SpaceSlug: spSlug,
					EntryPath: cleaned,
					Filename:  base,
					ByteSize:  ent.Size,
				})
			}
		}
	}

	// Check broken WikiLinks across staged nodes.
	for _, gn := range graph.Nodes {
		if gn.NodeKind != "markdown" {
			continue
		}
		_, broken := dp.NormalizeWikiLinks(gn.BodyMD, resolver)
		for _, b := range broken {
			if len(brokenLinks) < 50 {
				brokenLinks = append(brokenLinks, fmt.Sprintf("%s -> [[%s]]", gn.Title, b))
			}
		}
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
		ArtifactCount:     artifactCount,
		AssetCount:        len(graph.Assets),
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
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'plan_ready',$9)
	`, planID, importerType, sourceRefType, stagingPath, bundleSHA, tgt, repJSON, graphJSON, expiresAt); err != nil {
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

type stagedAssetReader struct {
	sourceRefType string
	stagingPath   string
	zr            *zip.ReadCloser
	zipEntries    map[string]*zip.File
}

func openStagedAssetReader(sourceRefType, stagingPath string) (*stagedAssetReader, error) {
	r := &stagedAssetReader{sourceRefType: sourceRefType, stagingPath: stagingPath}
	if sourceRefType == "uploaded_zip" && stagingPath != "" {
		zr, err := zip.OpenReader(stagingPath)
		if err != nil {
			return nil, err
		}
		r.zr = zr
		r.zipEntries = make(map[string]*zip.File, len(zr.File))
		for _, f := range zr.File {
			r.zipEntries[path.Clean(f.Name)] = f
		}
	}
	return r, nil
}

func (r *stagedAssetReader) Close() {
	if r != nil && r.zr != nil {
		_ = r.zr.Close()
	}
}

func (r *stagedAssetReader) Read(entryPath string, limit int64) ([]byte, error) {
	cleaned, err := validateBundleRelativePath(entryPath)
	if err != nil {
		return nil, err
	}
	if r.sourceRefType == "uploaded_zip" {
		zf, ok := r.zipEntries[cleaned]
		if !ok {
			return nil, os.ErrNotExist
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		data, err := io.ReadAll(io.LimitReader(rc, limit+1))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) > limit {
			return nil, errs.New(errs.ErrPayloadTooLarge, "archive entry exceeds size limit")
		}
		return data, nil
	}
	full := filepath.Join(r.stagingPath, filepath.FromSlash(cleaned))
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errs.New(errs.ErrPayloadTooLarge, "bundle file exceeds size limit")
	}
	return data, nil
}

// Commit executes idempotent import from a valid plan_id (missing -> 422 ERR_IMPORT_DRY_RUN_REQUIRED).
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

	var sourceRefType, stagingPath, planStatus string
	var graphRaw []byte
	var expiresAt time.Time
	var planTarget *string
	if err := s.txr.Pool().QueryRow(ctx, `
		SELECT source_ref_type, status, normalized_graph, expires_at, target_space_id, COALESCE(staging_path, '')
		FROM import_plans WHERE id = $1
	`, req.PlanID).Scan(&sourceRefType, &planStatus, &graphRaw, &expiresAt, &planTarget, &stagingPath); err != nil {
		return ImportBatchDTO{}, errs.New(errs.ErrImportDryRunRequired, "import plan not found")
	}
	if planStatus != "plan_ready" || time.Now().UTC().After(expiresAt) {
		return ImportBatchDTO{}, errs.New(errs.ErrImportDryRunRequired, "import plan expired or already consumed")
	}

	var graph stagedGraph
	if err := json.Unmarshal(graphRaw, &graph); err != nil {
		return ImportBatchDTO{}, err
	}

	assetReader, err := openStagedAssetReader(sourceRefType, stagingPath)
	if err != nil {
		return ImportBatchDTO{}, fmt.Errorf("open staged bundle: %w", err)
	}
	defer assetReader.Close()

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
	createdArtifacts := 0
	updatedNodes := 0
	skippedNodes := 0
	ingestedAssets := 0
	spaceIDBySlug := make(map[string]string)
	var writtenBlobKeys []string

	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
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
			pol.AllowPublicShare = false
			polJSON, _ := json.Marshal(pol)
			ic := space.Icon{Type: "lucide", Value: "book-open", ColorToken: "blue"}
			if gs.Icon != nil {
				if validated, vErr := space.ValidateIcon(gs.Icon, true); vErr == nil && validated != nil {
					ic = *validated
				}
			}
			iconJSON, _ := json.Marshal(ic)
			var maxSpSort string
			_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), '') FROM spaces WHERE status <> 'trashed'`).Scan(&maxSpSort)
			sortOrd, _ := fracindex.Between(maxSpSort, "")
			name := strings.TrimSpace(gs.Name)
			if name == "" {
				name = safeSlug
			}
			name = clampRunes(name, 80)
			desc := clampRunes(strings.TrimSpace(gs.Description), 500)
			if _, e := tx.Exec(ctx, `
				INSERT INTO spaces (id, slug, name, description, icon, sort_order, policy_preset, egress_policy)
				VALUES ($1,$2,$3,$4,$5,$6,'strict_private',$7)
			`, spID, safeSlug, name, desc, iconJSON, sortOrd, polJSON); e != nil {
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

		// 2. Ingest media assets into CAS blobstore & media_blobs per space (deduplicated by space_id + sha256).
		if s.blobs != nil {
			for _, ast := range graph.Assets {
				spID := spaceIDBySlug[ast.SpaceSlug]
				if spID == "" {
					continue
				}
				data, rErr := assetReader.Read(ast.EntryPath, security.MaxAttachmentBytes)
				if rErr != nil || len(data) == 0 {
					continue
				}
				detected, dErr := security.DetectAndValidateMedia(ast.Filename, data)
				if dErr != nil || int64(len(data)) > detected.MaxBytes {
					continue
				}
				sum := sha256.Sum256(data)
				hashHex := hex.EncodeToString(sum[:])

				var existingBlobID string
				qErr := tx.QueryRow(ctx, `
					SELECT id FROM media_blobs
					WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting'
					LIMIT 1
				`, spID, hashHex).Scan(&existingBlobID)
				if qErr == nil {
					continue
				}
				blobID := id.NewULID()
				storageKey := blobstore.BuildStorageKey(spID, hashHex, blobID)
				if pErr := s.blobs.Put(ctx, storageKey, data); pErr != nil {
					return fmt.Errorf("store imported asset %s: %w", ast.EntryPath, pErr)
				}
				writtenBlobKeys = append(writtenBlobKeys, storageKey)
				if _, iErr := tx.Exec(ctx, `
					INSERT INTO media_blobs (id, space_id, sha256, byte_size, mime_type, detected_ext, original_filename, storage_key, gc_state, grace_until)
					VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'active', NOW() + INTERVAL '24 hours')
				`, blobID, spID, hashHex, int64(len(data)), detected.MIME, detected.Ext, clampRunes(ast.Filename, 255), storageKey); iErr != nil {
					return iErr
				}
				ingestedAssets++
			}
		}

		// 3. Allocate unique ULIDs and build complete link/parent resolver across all staged nodes.
		nodeIDBySourceKey := make(map[string]string, len(graph.Nodes))
		nodeIDBySourceID := make(map[string]string, len(graph.Nodes))
		nodeSpaceBySourceID := make(map[string]string, len(graph.Nodes))
		resolver := make(map[string]string, len(graph.Nodes)*2)
		usedIDs := make(map[string]bool, len(graph.Nodes))

		for _, gn := range graph.Nodes {
			spID := spaceIDBySlug[gn.SpaceSlug]
			if spID == "" {
				continue
			}
			// Check existing mapping first so links to skipped/updated nodes resolve to their real ID.
			var mappedID string
			if tx.QueryRow(ctx, `
				SELECT node_id FROM import_source_mappings
				WHERE space_id = $1 AND source_system = 'portable_import' AND source_id = $2
			`, spID, gn.SourceID).Scan(&mappedID) == nil && mappedID != "" && policy != "rename_suffix" {
				nodeIDBySourceKey[gn.SourceKey] = mappedID
				nodeIDBySourceID[gn.SourceID] = mappedID
				nodeSpaceBySourceID[gn.SourceID] = spID
				resolver[gn.SourceID] = mappedID
				resolver[strings.ToLower(gn.SourceID)] = mappedID
				if _, ok := resolver[strings.ToLower(gn.Title)]; !ok {
					resolver[strings.ToLower(gn.Title)] = mappedID
				}
				usedIDs[mappedID] = true
				continue
			}

			nid := ""
			if validULIDRE.MatchString(gn.SourceID) && !usedIDs[gn.SourceID] {
				var existsInDB bool
				_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM nodes WHERE id = $1)`, gn.SourceID).Scan(&existsInDB)
				if !existsInDB {
					nid = gn.SourceID
				}
			}
			if nid == "" {
				nid = id.NewULID()
			}
			usedIDs[nid] = true
			nodeIDBySourceKey[gn.SourceKey] = nid
			nodeIDBySourceID[gn.SourceID] = nid
			nodeSpaceBySourceID[gn.SourceID] = spID
			resolver[gn.SourceID] = nid
			resolver[strings.ToLower(gn.SourceID)] = nid
			if _, ok := resolver[strings.ToLower(gn.Title)]; !ok {
				resolver[strings.ToLower(gn.Title)] = nid
			}
		}

		// 4. Resolve parent relationships (explicit frontmatter parent_id -> fallback directory index.md) & topologically order.
		orderedNodes, resolvedParentID := orderStagedNodesTopologically(graph.Nodes, spaceIDBySlug, nodeIDBySourceID, nodeSpaceBySourceID)

		type linkBatchItem struct {
			spaceID string
			nodeID  string
			links   []node.ExtractedLink
		}
		var pendingLinks []linkBatchItem
		parentIDsToMark := make(map[[2]string]struct{})
		now := time.Now().UTC()

		// 5. Insert/update nodes in parent-first topological order.
		for _, gn := range orderedNodes {
			spID := spaceIDBySlug[gn.SpaceSlug]
			if spID == "" {
				continue
			}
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
				if policy == "update_existing" && gn.NodeKind != "html_artifact" {
					var prevRev int
					if qErr := tx.QueryRow(ctx, `SELECT current_revision FROM nodes WHERE id = $1`, mappedNodeID).Scan(&prevRev); qErr != nil {
						return qErr
					}
					nextRev := prevRev + 1
					bodyRel := dp.NormalizeRelativeAssetPaths(gn.BodyMD)
					bodyNorm, _ := dp.NormalizeWikiLinks(bodyRel, resolver)
					analysis := node.AnalyzeMarkdown(bodyNorm)
					updAt := gn.UpdatedAt
					if updAt.IsZero() {
						updAt = now
					}
					if _, uErr := tx.Exec(ctx, `
						UPDATE nodes SET title=$2, content_md=$3, frontmatter_json=$4, content_hash=$5, word_count=$6, current_revision=$7, updated_at=$8
						WHERE id=$1
					`, mappedNodeID, gn.Title, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, analysis.WordCount, nextRev, updAt); uErr != nil {
						return uErr
					}
					if _, rErr := tx.Exec(ctx, `
						INSERT INTO node_revisions (id, node_id, revision_number, previous_revision, title_snapshot, content_md_snapshot, frontmatter_snapshot, content_hash, is_checkpoint, change_source, author_type, author_id, summary, created_at)
						VALUES ($1,$2,$3,$4,$5,$6,$7,$8,TRUE,'import_batch','owner',$9,'Imported update',$10)
					`, id.NewULID(), mappedNodeID, nextRev, prevRev, gn.Title, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actorID, updAt); rErr != nil {
						return rErr
					}
					if sErr := upsertImportedSearchIndexTx(ctx, tx, mappedNodeID, spID, "markdown", gn.Title, analysis.PlainText, analysis.PlainExcerpt, nextRev); sErr != nil {
						return sErr
					}
					if aErr := syncImportedAssetRefsTx(ctx, tx, spID, mappedNodeID, nextRev, analysis.AssetRefs); aErr != nil {
						return aErr
					}
					pendingLinks = append(pendingLinks, linkBatchItem{spaceID: spID, nodeID: mappedNodeID, links: analysis.Links})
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
			var parentPtr *string
			if pid := resolvedParentID[gn.SourceKey]; pid != "" && pid != nid {
				parentPtr = &pid
			}

			createdAt := gn.CreatedAt
			if createdAt.IsZero() {
				createdAt = now
			}
			updatedAt := gn.UpdatedAt
			if updatedAt.IsZero() {
				updatedAt = createdAt
			}

			slugBase := node.Slugify(gn.Title, nid)
			finalSlug := node.DedupeSlug(slugBase, func(cand string) bool {
				var ex bool
				_ = tx.QueryRow(ctx, `
					SELECT EXISTS(
						SELECT 1 FROM nodes
						WHERE space_id=$1 AND parent_id IS NOT DISTINCT FROM $2::char(26) AND slug=$3 AND deleted_at IS NULL
					)
				`, spID, parentPtr, cand).Scan(&ex)
				return ex
			})

			sortOrd := strings.TrimSpace(gn.SortOrder)
			if sortOrd == "" || len(sortOrd) > fracindex.MaxKeyLen {
				var maxSort string
				_ = tx.QueryRow(ctx, `
					SELECT COALESCE(MAX(sort_order), '') FROM nodes
					WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26) AND deleted_at IS NULL
				`, spID, parentPtr).Scan(&maxSort)
				var fErr error
				sortOrd, fErr = fracindex.Between(maxSort, "")
				if fErr != nil || sortOrd == "" {
					sortOrd = "a0"
				}
			}

			tags := normalizeImportedTags(gn.Tags)
			metaRaw := []byte("{}")
			if len(gn.Meta) > 0 {
				if mb, mErr := json.Marshal(gn.Meta); mErr == nil && len(mb) <= 16*1024 {
					metaRaw = mb
				}
			}

			if gn.NodeKind == "html_artifact" {
				if s.blobs == nil {
					continue
				}
				htmlBytes, rErr := assetReader.Read(gn.ArtifactEntryPath, security.MaxArtifactZipUploadBytes)
				if rErr != nil || len(htmlBytes) == 0 {
					continue
				}
				sum := sha256.Sum256(htmlBytes)
				hashHex := hex.EncodeToString(sum[:])
				mh := sha256.New()
				fmt.Fprintf(mh, "index.html\x00%s\x00%d\n", hashHex, len(htmlBytes))
				manifestSHA := hex.EncodeToString(mh.Sum(nil))
				bundleID := id.NewULID()

				if _, e := tx.Exec(ctx, `
					INSERT INTO nodes (
						id, space_id, parent_id, node_kind, doc_type, title, slug, meta_json,
						content_md, active_artifact_bundle_id, content_hash, sort_order,
						current_revision, word_count, tags, created_at, updated_at
					) VALUES ($1,$2,$3,'html_artifact','artifact_page',$4,$5,$6,NULL,$7,$8,$9,1,0,$10,$11,$12)
				`, nid, spID, parentPtr, gn.Title, finalSlug, metaRaw, bundleID, manifestSHA, sortOrd, tags, createdAt, updatedAt); e != nil {
					return e
				}
				if _, e := tx.Exec(ctx, `
					INSERT INTO html_artifact_bundles (id, space_id, node_id, bundle_kind, entry_path, total_bytes, file_count, manifest_sha256, csp_profile, created_at)
					VALUES ($1,$2,$3,'single_file','index.html',$4,1,$5,'strict_offline',$6)
				`, bundleID, spID, nid, int64(len(htmlBytes)), manifestSHA, createdAt); e != nil {
					return e
				}
				var blobID string
				if tx.QueryRow(ctx, `SELECT id FROM media_blobs WHERE space_id=$1 AND sha256=$2 AND gc_state <> 'deleting' LIMIT 1`, spID, hashHex).Scan(&blobID) != nil {
					blobID = id.NewULID()
					storageKey := blobstore.BuildStorageKey(spID, hashHex, blobID)
					if pErr := s.blobs.Put(ctx, storageKey, htmlBytes); pErr != nil {
						return pErr
					}
					writtenBlobKeys = append(writtenBlobKeys, storageKey)
					if _, e := tx.Exec(ctx, `
						INSERT INTO media_blobs (id, space_id, sha256, byte_size, mime_type, detected_ext, original_filename, storage_key, gc_state, grace_until)
						VALUES ($1,$2,$3,$4,'text/html; charset=utf-8','html','index.html',$5,'active', NOW() + INTERVAL '24 hours')
					`, blobID, spID, hashHex, int64(len(htmlBytes)), storageKey); e != nil {
						return e
					}
				}
				if _, e := tx.Exec(ctx, `
					INSERT INTO artifact_file_entries (bundle_id, space_id, relative_path, blob_id, mime_type, byte_size)
					VALUES ($1,$2,'index.html',$3,'text/html; charset=utf-8',$4)
				`, bundleID, spID, blobID, int64(len(htmlBytes))); e != nil {
					return e
				}
				if _, e := tx.Exec(ctx, `
					INSERT INTO node_revisions (
						id, node_id, revision_number, title_snapshot, artifact_bundle_id, content_hash,
						is_checkpoint, change_source, author_type, author_id, summary, created_at
					) VALUES ($1,$2,1,$3,$4,$5,TRUE,'import_batch','owner',$6,'Imported artifact',$7)
				`, id.NewULID(), nid, gn.Title, bundleID, manifestSHA, actorID, updatedAt); e != nil {
					return e
				}
				if sErr := upsertImportedSearchIndexTx(ctx, tx, nid, spID, "html_artifact", gn.Title, "", "", 1); sErr != nil {
					return sErr
				}
				createdArtifacts++
			} else {
				bodyRel := dp.NormalizeRelativeAssetPaths(gn.BodyMD)
				bodyNorm, _ := dp.NormalizeWikiLinks(bodyRel, resolver)
				analysis := node.AnalyzeMarkdown(bodyNorm)

				docType := strings.ToLower(strings.TrimSpace(gn.DocType))
				switch docType {
				case "document", "note", "spec", "journal", "artifact_page", "canvas":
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
				if _, e := tx.Exec(ctx, `
					INSERT INTO nodes (
						id, space_id, parent_id, node_kind, doc_type, title, slug, icon, cover_json, meta_json,
						content_md, frontmatter_json, content_hash, sort_order, current_revision, word_count, tags,
						created_at, updated_at
					) VALUES ($1,$2,$3,'markdown',$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,1,$14,$15,$16,$17)
				`, nid, spID, parentPtr, docType, gn.Title, finalSlug, iconRaw, coverRaw, metaRaw,
					analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, sortOrd,
					analysis.WordCount, tags, createdAt, updatedAt); e != nil {
					return e
				}
				if _, e := tx.Exec(ctx, `
					INSERT INTO node_revisions (
						id, node_id, revision_number, title_snapshot, content_md_snapshot, frontmatter_snapshot,
						content_hash, is_checkpoint, change_source, author_type, author_id, summary, created_at
					) VALUES ($1,$2,1,$3,$4,$5,$6,TRUE,'import_batch','owner',$7,'Imported node',$8)
				`, id.NewULID(), nid, gn.Title, analysis.NormalizedMD, analysis.FrontmatterJSON, analysis.ContentHash, actorID, updatedAt); e != nil {
					return e
				}
				if sErr := upsertImportedSearchIndexTx(ctx, tx, nid, spID, "markdown", gn.Title, analysis.PlainText, analysis.PlainExcerpt, 1); sErr != nil {
					return sErr
				}
				if aErr := syncImportedAssetRefsTx(ctx, tx, spID, nid, 1, analysis.AssetRefs); aErr != nil {
					return aErr
				}
				pendingLinks = append(pendingLinks, linkBatchItem{spaceID: spID, nodeID: nid, links: analysis.Links})
			}

			if parentPtr != nil {
				parentIDsToMark[[2]string{spID, *parentPtr}] = struct{}{}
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

		// 6. Refresh has_children on all parents touched in this batch.
		for pair := range parentIDsToMark {
			if _, e := tx.Exec(ctx, `UPDATE nodes SET has_children = TRUE WHERE id = $1 AND space_id = $2`, pair[1], pair[0]); e != nil {
				return e
			}
		}

		// 7. Second pass: populate node_links now that all target nodes exist in DB.
		for _, item := range pendingLinks {
			if lErr := syncImportedLinksTx(ctx, tx, item.spaceID, item.nodeID, item.links); lErr != nil {
				return lErr
			}
		}

		sumJSON, _ := json.Marshal(map[string]any{
			"created_spaces":    createdSpaces,
			"created_nodes":     createdNodes,
			"created_artifacts": createdArtifacts,
			"updated_nodes":     updatedNodes,
			"skipped_nodes":     skippedNodes,
			"ingested_assets":   ingestedAssets,
		})
		_, _ = tx.Exec(ctx, `UPDATE import_plans SET status='consumed' WHERE id=$1`, req.PlanID)
		_, _ = tx.Exec(ctx, `UPDATE import_batches SET status='committed', summary_json=$2, finished_at=NOW() WHERE id=$1`, batchID, sumJSON)
		return nil
	})
	if err != nil {
		for _, k := range writtenBlobKeys {
			_ = s.blobs.Delete(context.Background(), k)
		}
		_, _ = s.txr.Pool().Exec(ctx, `UPDATE import_batches SET status='commit_failed', error_message=$2, finished_at=NOW() WHERE id=$1`, batchID, clampRunes(err.Error(), 500))
		return ImportBatchDTO{}, err
	}
	if sourceRefType == "uploaded_zip" && stagingPath != "" {
		_ = os.Remove(stagingPath)
	}
	return s.GetBatch(ctx, batchID)
}

func orderStagedNodesTopologically(
	nodes []stagedGraphNode,
	spaceIDBySlug map[string]string,
	nodeIDBySourceID map[string]string,
	nodeSpaceBySourceID map[string]string,
) ([]stagedGraphNode, map[string]string) {
	// Map each directory that contains index.md to its owner source_id for implicit hierarchy fallback.
	dirIndexOwner := make(map[string]string)
	for _, gn := range nodes {
		if strings.EqualFold(path.Base(gn.SourceKey), "index.md") {
			dirIndexOwner[path.Dir(gn.SourceKey)] = gn.SourceID
		}
	}

	// Determine parentSourceID for each node (explicit frontmatter takes precedence over folder index.md).
	parentSourceOfKey := make(map[string]string, len(nodes))
	bySourceID := make(map[string]stagedGraphNode, len(nodes))
	for _, gn := range nodes {
		bySourceID[gn.SourceID] = gn
	}

	for _, gn := range nodes {
		spID := spaceIDBySlug[gn.SpaceSlug]
		if gn.ParentSourceID != "" && gn.ParentSourceID != gn.SourceID {
			if nodeSpaceBySourceID[gn.ParentSourceID] == spID {
				parentSourceOfKey[gn.SourceKey] = gn.ParentSourceID
				continue
			}
		}
		dir := path.Dir(gn.SourceKey)
		if strings.EqualFold(path.Base(gn.SourceKey), "index.md") {
			dir = path.Dir(dir)
		}
		for dir != "." && dir != "/" && dir != "" {
			if ownerSrcID, ok := dirIndexOwner[dir]; ok && ownerSrcID != gn.SourceID && nodeSpaceBySourceID[ownerSrcID] == spID {
				parentSourceOfKey[gn.SourceKey] = ownerSrcID
				break
			}
			nextDir := path.Dir(dir)
			if nextDir == dir {
				break
			}
			dir = nextDir
		}
	}

	resolvedParentNodeID := make(map[string]string, len(nodes))
	state := make(map[string]int, len(nodes)) // 0=unvisited, 1=visiting, 2=visited
	ordered := make([]stagedGraphNode, 0, len(nodes))

	var visit func(gn stagedGraphNode, depth int)
	visit = func(gn stagedGraphNode, depth int) {
		if state[gn.SourceKey] != 0 {
			return
		}
		state[gn.SourceKey] = 1
		if pSrcID := parentSourceOfKey[gn.SourceKey]; pSrcID != "" && depth < node.MaxTreeDepth-1 {
			if pNode, ok := bySourceID[pSrcID]; ok && state[pNode.SourceKey] != 1 {
				visit(pNode, depth+1)
				if pid := nodeIDBySourceID[pSrcID]; pid != "" {
					resolvedParentNodeID[gn.SourceKey] = pid
				}
			}
		}
		state[gn.SourceKey] = 2
		ordered = append(ordered, gn)
	}
	for _, gn := range nodes {
		visit(gn, 0)
	}
	return ordered, resolvedParentNodeID
}

func upsertImportedSearchIndexTx(ctx context.Context, tx pgx.Tx, nodeID, spaceID, nodeKind, title, plainText, excerpt string, rev int) error {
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

func syncImportedLinksTx(ctx context.Context, tx pgx.Tx, sourceSpaceID, sourceNodeID string, links []node.ExtractedLink) error {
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
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			ON CONFLICT (source_node_id, target_node_id, occurrence_index) DO NOTHING
		`, id.NewULID(), sourceSpaceID, sourceNodeID, l.TargetNodeID, targetState, l.DisplayAlias, l.HeadingAnchor, l.ContextSnippet, l.OccurrenceIndex); err != nil {
			return err
		}
	}
	return nil
}

func syncImportedAssetRefsTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, revisionNumber int, refs []node.ExtractedAssetRef) error {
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
		_, _ = tx.Exec(ctx, `
			UPDATE media_blobs
			SET gc_state = 'active', unreferenced_since = NULL, grace_until = NOW() + INTERVAL '24 hours'
			WHERE id = $1 AND gc_state = 'unreferenced'
		`, blobID)
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_asset_refs (id, space_id, node_id, revision_number, blob_id, ref_source, logical_path)
			VALUES ($1,$2,$3,NULL,$4,$5,$6)
			ON CONFLICT (node_id, revision_number, blob_id, ref_source, logical_path) DO NOTHING
		`, id.NewULID(), spaceID, nodeID, blobID, r.RefSource, r.LogicalPath); err != nil {
			return err
		}
		if revisionNumber > 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO node_asset_refs (id, space_id, node_id, revision_number, blob_id, ref_source, logical_path)
				VALUES ($1,$2,$3,$4,$5,$6,$7)
				ON CONFLICT (node_id, revision_number, blob_id, ref_source, logical_path) DO NOTHING
			`, id.NewULID(), spaceID, nodeID, revisionNumber, blobID, r.RefSource, r.LogicalPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func normalizeImportedTags(in []string) []string {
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

func clampRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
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
	for rows.Next() {
		var it item
		if rows.Scan(&it.et, &it.eid, &it.action, &it.impRev) == nil {
			items = append(items, it)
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
					_, _ = tx.Exec(ctx, `UPDATE public_shares SET status='revoked', revoked_at=NOW(), revoke_reason='node_deleted' WHERE node_id=$1 AND status IN ('active','suspended_by_policy')`, it.eid)
					_, _ = tx.Exec(ctx, `UPDATE nodes SET deleted_at=NOW(), deleted_root_id=$1, updated_at=NOW() WHERE id=$1 AND deleted_at IS NULL`, it.eid)
					_, _ = tx.Exec(ctx, `UPDATE node_search_index SET deleted_at=NOW(), updated_at=NOW() WHERE node_id=$1 AND deleted_at IS NULL`, it.eid)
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
