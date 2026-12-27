package editor

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/fracindex"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	"github.com/timeStarry/budde-workspace/internal/domain/search"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

const MaxArtifactTextPreviewBytes = 512 * 1024

// ArtifactService manages HTML artifact bundles, 2-phase ZIP staging, read-only inspection,
// sandbox session signing, and cookie-less live verification.
type ArtifactService struct {
	txr                      *postgres.TxRunner
	blobs                    *blobstore.LocalStore
	keys                     *security.KeyRing
	events                   workspace.EventPublisher
	stagingRoot              string
	sandboxPublicOrigin      string
	shareSandboxPublicOrigin string
	appPublicOrigin          string
	sharePublicOrigin        string
	outbox                   func(ctx context.Context, tx pgx.Tx, spaceID, entityType, entityID, eventType string) error
}

// SetOutboxHook registers a transactional sync outbox callback invoked on artifact mutations.
func (s *ArtifactService) SetOutboxHook(fn func(ctx context.Context, tx pgx.Tx, spaceID, entityType, entityID, eventType string) error) {
	s.outbox = fn
}

// SetSharePublicOrigin configures the isolated Share Gateway origin for dual-audience frame-ancestors.
func (s *ArtifactService) SetSharePublicOrigin(origin string) {
	s.sharePublicOrigin = strings.TrimRight(strings.TrimSpace(origin), "/")
}

// SetShareSandboxPublicOrigin configures an optional dedicated public-share sandbox origin
// (e.g., split-horizon deployments where workspace preview stays on Tailnet while public shares use a public edge).
func (s *ArtifactService) SetShareSandboxPublicOrigin(origin string) {
	s.shareSandboxPublicOrigin = strings.TrimRight(strings.TrimSpace(origin), "/")
}

func (s *ArtifactService) effectiveShareSandboxOrigin() string {
	if s.shareSandboxPublicOrigin != "" {
		return s.shareSandboxPublicOrigin
	}
	return s.sandboxPublicOrigin
}

// NewArtifactService constructs an ArtifactService.
func NewArtifactService(
	txr *postgres.TxRunner,
	blobs *blobstore.LocalStore,
	keys *security.KeyRing,
	events workspace.EventPublisher,
	stagingRoot, appPublicOrigin, sandboxPublicOrigin string,
) (*ArtifactService, error) {
	absStaging, err := filepath.Abs(strings.TrimSpace(stagingRoot))
	if err != nil {
		return nil, fmt.Errorf("resolve staging root: %w", err)
	}
	if err := os.MkdirAll(absStaging, 0o700); err != nil {
		return nil, fmt.Errorf("create staging root: %w", err)
	}
	return &ArtifactService{
		txr:                 txr,
		blobs:               blobs,
		keys:                keys,
		events:              events,
		stagingRoot:         absStaging,
		appPublicOrigin:     strings.TrimRight(strings.TrimSpace(appPublicOrigin), "/"),
		sandboxPublicOrigin: strings.TrimRight(strings.TrimSpace(sandboxPublicOrigin), "/"),
	}, nil
}

// ArtifactBundleInfo summarizes an immutable HTML artifact bundle.
type ArtifactBundleInfo struct {
	ID         string `json:"id"`
	BundleKind string `json:"bundle_kind"`
	EntryPath  string `json:"entry_path"`
	FileCount  int    `json:"file_count"`
	TotalBytes int64  `json:"total_bytes"`
	CSPProfile string `json:"csp_profile"`
}

// ArtifactUploadResponse matches api/openapi.yaml ArtifactUploadResponse.
type ArtifactUploadResponse struct {
	NodeID          string             `json:"node_id"`
	SpaceID         string             `json:"space_id"`
	ParentID        *string            `json:"parent_id"`
	NodeKind        string             `json:"node_kind"`
	Title           string             `json:"title"`
	CurrentRevision int                `json:"current_revision"`
	Bundle          ArtifactBundleInfo `json:"bundle"`
}

// ArtifactFileItem describes a single file entry inside an artifact bundle.
type ArtifactFileItem struct {
	RelativePath string `json:"relative_path"`
	MIMEType     string `json:"mime_type"`
	ByteSize     int64  `json:"byte_size"`
}

// ArtifactFilesResponse lists manifest entries for an artifact revision.
type ArtifactFilesResponse struct {
	BundleID  string             `json:"bundle_id"`
	EntryPath string             `json:"entry_path"`
	Files     []ArtifactFileItem `json:"files"`
}

// ArtifactFileContentResponse returns read-only text contents of a manifest entry.
type ArtifactFileContentResponse struct {
	RelativePath string `json:"relative_path"`
	MIMEType     string `json:"mime_type"`
	ByteSize     int64  `json:"byte_size"`
	Truncated    bool   `json:"truncated"`
	Content      string `json:"content"`
}

// ArtifactSessionResponse matches api/openapi.yaml ArtifactSessionResponse.
type ArtifactSessionResponse struct {
	NodeID         string    `json:"node_id"`
	RevisionNumber int       `json:"revision_number"`
	BundleKind     string    `json:"bundle_kind"`
	IsolationTrack string    `json:"isolation_track"`
	SandboxOrigin  string    `json:"sandbox_origin"`
	EntryURL       string    `json:"entry_url"`
	SandboxAttr    string    `json:"sandbox_attr"`
	CSPProfile     string    `json:"csp_profile"`
	DegradedReason *string   `json:"degraded_reason"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// SandboxAssetResponse is returned to the isolated :8082 sandbox transport.
type SandboxAssetResponse struct {
	Data         []byte
	MIMEType     string
	CSP          string
	CacheControl string
	ETag         string
	IsSVG        bool
	Attachment   bool
}

// CreateSingleFileArtifact creates a single-file .html artifact node.
func (s *ArtifactService) CreateSingleFileArtifact(
	ctx context.Context,
	spaceID string,
	parentID *string,
	title, cspProfile string,
	htmlData []byte,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	if int64(len(htmlData)) > security.MaxArtifactZipUploadBytes {
		return ArtifactUploadResponse{}, errs.New(errs.ErrPayloadTooLarge, "artifact exceeds size limit")
	}
	csp, err := validateCSPProfile(cspProfile, actor.Type)
	if err != nil {
		return ArtifactUploadResponse{}, err
	}
	entries := []security.ArtifactEntry{
		{RelativePath: "index.html", MIMEType: "text/html; charset=utf-8", Data: htmlData},
	}
	return s.commitNewArtifact(ctx, spaceID, parentID, title, "single_file", "index.html", csp, entries, actor)
}

// CreateMultiFileArtifact validates a .zip upload and either commits immediately or stages it
// (returning 422 ERR_ARTIFACT_AMBIGUOUS_ENTRY with staging_upload_id + candidate_entries).
func (s *ArtifactService) CreateMultiFileArtifact(
	ctx context.Context,
	spaceID string,
	parentID *string,
	title, explicitEntry, cspProfile string,
	zipData []byte,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	csp, err := validateCSPProfile(cspProfile, actor.Type)
	if err != nil {
		return ArtifactUploadResponse{}, err
	}
	parsed, err := security.ValidateAndExtractArtifactZip(zipData, explicitEntry)
	if err != nil {
		return ArtifactUploadResponse{}, err
	}
	if parsed.EntryPath == "" {
		stagingID, err := s.stageZip(ctx, spaceID, nil, zipData, parsed.CandidateEntries, parsed.TotalBytes)
		if err != nil {
			return ArtifactUploadResponse{}, err
		}
		return ArtifactUploadResponse{}, errs.WithDetails(errs.ErrArtifactAmbiguousEntry, "multiple HTML entry candidates found; select entry_path using staging_upload_id", map[string]any{
			"staging_upload_id": stagingID,
			"candidate_entries": parsed.CandidateEntries,
		})
	}
	return s.commitNewArtifact(ctx, spaceID, parentID, title, "multi_file", parsed.EntryPath, csp, parsed.Entries, actor)
}

// CreateFromEntries creates an html_artifact node from pre-validated bundle entries (e.g., MCP).
func (s *ArtifactService) CreateFromEntries(
	ctx context.Context,
	spaceID string,
	parentID *string,
	title, bundleKind, entryPath, cspProfile string,
	entries []security.ArtifactEntry,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	csp, err := validateCSPProfile(cspProfile, actor.Type)
	if err != nil {
		return ArtifactUploadResponse{}, err
	}
	return s.commitNewArtifact(ctx, spaceID, parentID, title, bundleKind, entryPath, csp, entries, actor)
}

// UpdateFromEntries updates an html_artifact node from pre-validated bundle entries with OCC (e.g., MCP).
func (s *ArtifactService) UpdateFromEntries(
	ctx context.Context,
	nodeID string,
	expectedRev int,
	bundleKind, entryPath string,
	entries []security.ArtifactEntry,
	changeSource, summary string,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	if expectedRev < 1 {
		return ArtifactUploadResponse{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	return s.commitUpdateArtifact(ctx, nodeID, expectedRev, bundleKind, entryPath, entries, changeSource, summary, actor)
}

// ConfirmStagedArtifact finalizes a previously staged 2-phase ZIP upload without re-upload.
func (s *ArtifactService) ConfirmStagedArtifact(
	ctx context.Context,
	spaceID string,
	stagingUploadID, entryPath, title string,
	parentID *string,
	cspProfile string,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	zipData, err := s.loadAndConsumeStaging(ctx, spaceID, stagingUploadID)
	if err != nil {
		return ArtifactUploadResponse{}, err
	}
	return s.CreateMultiFileArtifact(ctx, spaceID, parentID, title, entryPath, cspProfile, zipData, actor)
}

// UpdateSingleFileArtifact updates a single-file html_artifact with OCC expected_revision.
func (s *ArtifactService) UpdateSingleFileArtifact(
	ctx context.Context,
	nodeID string,
	expectedRev int,
	htmlData []byte,
	changeSource, summary string,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	if expectedRev < 1 {
		return ArtifactUploadResponse{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	entries := []security.ArtifactEntry{
		{RelativePath: "index.html", MIMEType: "text/html; charset=utf-8", Data: htmlData},
	}
	return s.commitUpdateArtifact(ctx, nodeID, expectedRev, "single_file", "index.html", entries, changeSource, summary, actor)
}

// UpdateMultiFileArtifact replaces an html_artifact bundle from a .zip with OCC expected_revision.
func (s *ArtifactService) UpdateMultiFileArtifact(
	ctx context.Context,
	nodeID string,
	expectedRev int,
	explicitEntry string,
	zipData []byte,
	summary string,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	if expectedRev < 1 {
		return ArtifactUploadResponse{}, errs.New(errs.ErrValidationFailed, "expected_revision must be >= 1")
	}
	var spaceID string
	if err := s.txr.Pool().QueryRow(ctx, `SELECT space_id FROM nodes WHERE id = $1`, nodeID).Scan(&spaceID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ArtifactUploadResponse{}, errs.New(errs.ErrNotFound, "node not found")
		}
		return ArtifactUploadResponse{}, err
	}
	parsed, err := security.ValidateAndExtractArtifactZip(zipData, explicitEntry)
	if err != nil {
		return ArtifactUploadResponse{}, err
	}
	if parsed.EntryPath == "" {
		stagingID, err := s.stageZip(ctx, spaceID, &nodeID, zipData, parsed.CandidateEntries, parsed.TotalBytes)
		if err != nil {
			return ArtifactUploadResponse{}, err
		}
		return ArtifactUploadResponse{}, errs.WithDetails(errs.ErrArtifactAmbiguousEntry, "multiple HTML entry candidates found; select entry_path using staging_upload_id", map[string]any{
			"staging_upload_id": stagingID,
			"candidate_entries": parsed.CandidateEntries,
		})
	}
	return s.commitUpdateArtifact(ctx, nodeID, expectedRev, "multi_file", parsed.EntryPath, parsed.Entries, "web_manual", summary, actor)
}

// ListFiles returns manifest entries for an artifact node revision (default active).
func (s *ArtifactService) ListFiles(ctx context.Context, nodeID string, revision *int) (ArtifactFilesResponse, error) {
	bundleID, entryPath, _, err := s.resolveBundle(ctx, nodeID, revision)
	if err != nil {
		return ArtifactFilesResponse{}, err
	}
	rows, err := s.txr.Pool().Query(ctx, `
		SELECT relative_path, mime_type, byte_size
		FROM artifact_file_entries
		WHERE bundle_id = $1
		ORDER BY relative_path ASC
	`, bundleID)
	if err != nil {
		return ArtifactFilesResponse{}, err
	}
	defer rows.Close()
	files := make([]ArtifactFileItem, 0)
	for rows.Next() {
		var f ArtifactFileItem
		if err := rows.Scan(&f.RelativePath, &f.MIMEType, &f.ByteSize); err != nil {
			return ArtifactFilesResponse{}, err
		}
		files = append(files, f)
	}
	return ArtifactFilesResponse{
		BundleID:  bundleID,
		EntryPath: entryPath,
		Files:     files,
	}, rows.Err()
}

// GetFileContent reads a single manifest entry as UTF-8 text (capped at 512 KiB).
func (s *ArtifactService) GetFileContent(ctx context.Context, nodeID, relPath string, revision *int) (ArtifactFileContentResponse, error) {
	clean, err := security.ValidateCleanRelativePath(relPath)
	if err != nil {
		return ArtifactFileContentResponse{}, err
	}
	bundleID, _, _, err := s.resolveBundle(ctx, nodeID, revision)
	if err != nil {
		return ArtifactFileContentResponse{}, err
	}
	var storageKey, mimeType string
	var byteSize int64
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT mb.storage_key, afe.mime_type, afe.byte_size
		FROM artifact_file_entries afe
		JOIN media_blobs mb ON mb.id = afe.blob_id
		WHERE afe.bundle_id = $1 AND afe.relative_path = $2
	`, bundleID, clean).Scan(&storageKey, &mimeType, &byteSize)
	if errors.Is(err, pgx.ErrNoRows) {
		return ArtifactFileContentResponse{}, errs.New(errs.ErrNotFound, "artifact file entry not found")
	}
	if err != nil {
		return ArtifactFileContentResponse{}, err
	}
	data, err := s.blobs.ReadAll(ctx, storageKey)
	if err != nil {
		return ArtifactFileContentResponse{}, errs.New(errs.ErrNotFound, "artifact file missing on disk")
	}
	truncated := false
	if len(data) > MaxArtifactTextPreviewBytes {
		data = data[:MaxArtifactTextPreviewBytes]
		truncated = true
	}
	return ArtifactFileContentResponse{
		RelativePath: clean,
		MIMEType:     mimeType,
		ByteSize:     byteSize,
		Truncated:    truncated,
		Content:      string(data),
	}, nil
}

// DownloadArtifact streams single-file HTML or generates an on-the-fly ZIP for multi-file bundles.
func (s *ArtifactService) DownloadArtifact(ctx context.Context, nodeID string, revision *int) (filename, contentType string, data []byte, err error) {
	bundleID, entryPath, bundleKind, err := s.resolveBundle(ctx, nodeID, revision)
	if err != nil {
		return "", "", nil, err
	}
	var title string
	_ = s.txr.Pool().QueryRow(ctx, `SELECT title FROM nodes WHERE id = $1`, nodeID).Scan(&title)
	safeTitle := sanitizeDownloadName(title)
	if safeTitle == "" {
		safeTitle = "artifact"
	}

	if bundleKind == "single_file" {
		var storageKey string
		if err := s.txr.Pool().QueryRow(ctx, `
			SELECT mb.storage_key
			FROM artifact_file_entries afe
			JOIN media_blobs mb ON mb.id = afe.blob_id
			WHERE afe.bundle_id = $1 AND afe.relative_path = $2
		`, bundleID, entryPath).Scan(&storageKey); err != nil {
			return "", "", nil, errs.New(errs.ErrNotFound, "artifact entry not found")
		}
		raw, err := s.blobs.ReadAll(ctx, storageKey)
		if err != nil {
			return "", "", nil, err
		}
		return safeTitle + ".html", "text/html; charset=utf-8", raw, nil
	}

	rows, err := s.txr.Pool().Query(ctx, `
		SELECT afe.relative_path, mb.storage_key
		FROM artifact_file_entries afe
		JOIN media_blobs mb ON mb.id = afe.blob_id
		WHERE afe.bundle_id = $1
		ORDER BY afe.relative_path ASC
	`, bundleID)
	if err != nil {
		return "", "", nil, err
	}
	defer rows.Close()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for rows.Next() {
		var rel, key string
		if err := rows.Scan(&rel, &key); err != nil {
			return "", "", nil, err
		}
		fileBytes, err := s.blobs.ReadAll(ctx, key)
		if err != nil {
			return "", "", nil, err
		}
		w, err := zw.Create(rel)
		if err != nil {
			return "", "", nil, err
		}
		if _, err := w.Write(fileBytes); err != nil {
			return "", "", nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return "", "", nil, err
	}
	if err := zw.Close(); err != nil {
		return "", "", nil, err
	}
	return safeTitle + ".zip", "application/zip", buf.Bytes(), nil
}

// UpdateSecurity updates csp_profile on the active artifact bundle with space policy enforcement.
func (s *ArtifactService) UpdateSecurity(ctx context.Context, nodeID, cspProfile string, confirmRisk bool, actor workspace.Actor) error {
	csp, err := validateCSPProfile(cspProfile, actor.Type)
	if err != nil {
		return err
	}
	if csp == "allow_https_static_media" && !confirmRisk {
		return errs.New(errs.ErrValidationFailed, "confirm_external_media_risk is required for allow_https_static_media")
	}
	return s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID string
		var bundleID *string
		var policyRaw []byte
		err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.active_artifact_bundle_id, s.egress_policy
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1 AND n.node_kind = 'html_artifact' AND n.deleted_at IS NULL
			FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &bundleID, &policyRaw)
		if errors.Is(err, pgx.ErrNoRows) || bundleID == nil {
			return errs.New(errs.ErrNotFound, "html artifact node not found")
		}
		if err != nil {
			return err
		}
		var pol space.EgressPolicy
		_ = json.Unmarshal(policyRaw, &pol)
		if csp == "allow_https_static_media" && !pol.AllowArtifactExternalMedia {
			return errs.New(errs.ErrSpaceEgressForbidden, "space egress_policy.allow_artifact_external_media is disabled")
		}
		if _, err := tx.Exec(ctx, `UPDATE html_artifact_bundles SET csp_profile = $2 WHERE id = $1`, *bundleID, csp); err != nil {
			return err
		}
		details, _ := json.Marshal(map[string]any{"csp_profile": csp, "bundle_id": *bundleID})
		_, err = tx.Exec(ctx, `
			INSERT INTO security_audit_logs (id, event_type, actor_type, actor_id, target_space_id, target_entity_id, outcome, details_json)
			VALUES ($1, 'artifact_csp_profile_updated', $2, $3, $4, $5, 'allowed', $6)
		`, id.NewULID(), actor.Type, actor.ID, spaceID, nodeID, details)
		return err
	})
}

// CreateArtifactSession issues a short-lived (15m) cookie-less sandbox render session.
func (s *ArtifactService) CreateArtifactSession(ctx context.Context, sessionID, nodeID string, revision *int) (ArtifactSessionResponse, error) {
	var spaceID, bundleID, bundleKind, entryPath, cspProfile string
	var revNum int
	var deletedAt *time.Time
	var spStatus space.Status

	if revision != nil && *revision >= 1 {
		err := s.txr.Pool().QueryRow(ctx, `
			SELECT n.space_id, n.deleted_at, s.status, b.id, b.bundle_kind, b.entry_path, b.csp_profile, r.revision_number
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			JOIN node_revisions r ON r.node_id = n.id AND r.revision_number = $2
			JOIN html_artifact_bundles b ON b.id = r.artifact_bundle_id
			WHERE n.id = $1 AND n.node_kind = 'html_artifact'
		`, nodeID, *revision).Scan(&spaceID, &deletedAt, &spStatus, &bundleID, &bundleKind, &entryPath, &cspProfile, &revNum)
		if errors.Is(err, pgx.ErrNoRows) {
			return ArtifactSessionResponse{}, errs.New(errs.ErrNotFound, "artifact revision not found")
		}
		if err != nil {
			return ArtifactSessionResponse{}, err
		}
	} else {
		err := s.txr.Pool().QueryRow(ctx, `
			SELECT n.space_id, n.deleted_at, s.status, b.id, b.bundle_kind, b.entry_path, b.csp_profile, n.current_revision
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			JOIN html_artifact_bundles b ON b.id = n.active_artifact_bundle_id
			WHERE n.id = $1 AND n.node_kind = 'html_artifact'
		`, nodeID).Scan(&spaceID, &deletedAt, &spStatus, &bundleID, &bundleKind, &entryPath, &cspProfile, &revNum)
		if errors.Is(err, pgx.ErrNoRows) {
			return ArtifactSessionResponse{}, errs.New(errs.ErrNotFound, "artifact node not found")
		}
		if err != nil {
			return ArtifactSessionResponse{}, err
		}
	}
	if deletedAt != nil || spStatus == space.StatusTrashed {
		return ArtifactSessionResponse{}, errs.New(errs.ErrNotFound, "artifact node is not active")
	}

	isWildcard := strings.Contains(s.sandboxPublicOrigin, "://*")
	isolationTrack := "opaque_null_origin"
	sandboxOrigin := s.sandboxPublicOrigin
	sandboxAttr := "allow-scripts allow-downloads"
	var degradedReason *string

	if isWildcard {
		isolationTrack = "ephemeral_subdomain"
		prefix := "s-" + randomBase32Short(12)
		sandboxOrigin = strings.Replace(s.sandboxPublicOrigin, "://*", "://"+prefix, 1)
		if bundleKind == "multi_file" {
			sandboxAttr = "allow-scripts allow-same-origin allow-downloads"
		}
	} else if bundleKind == "multi_file" {
		reason := "wildcard_sandbox_domain_required"
		degradedReason = &reason
	}

	u, err := url.Parse(sandboxOrigin)
	if err != nil {
		return ArtifactSessionResponse{}, fmt.Errorf("invalid sandbox origin: %w", err)
	}
	expiresAt := time.Now().UTC().Add(security.MaxSandboxTokenTTL)
	token, err := s.keys.SignRenderToken(security.SandboxRenderClaims{
		Aud:          "workspace_preview",
		SessionID:    sessionID,
		SpaceID:      spaceID,
		NodeID:       nodeID,
		BundleID:     bundleID,
		Revision:     revNum,
		ExpectedHost: strings.ToLower(u.Host),
		Exp:          expiresAt.Unix(),
	})
	if err != nil {
		return ArtifactSessionResponse{}, err
	}

	return ArtifactSessionResponse{
		NodeID:         nodeID,
		RevisionNumber: revNum,
		BundleKind:     bundleKind,
		IsolationTrack: isolationTrack,
		SandboxOrigin:  sandboxOrigin,
		EntryURL:       fmt.Sprintf("%s/a/%s/%s", sandboxOrigin, token, entryPath),
		SandboxAttr:    sandboxAttr,
		CSPProfile:     cspProfile,
		DegradedReason: degradedReason,
		ExpiresAt:      expiresAt,
	}, nil
}

// IssuePublicShareRenderSession issues a cookie-less sandbox render session bound to an active public share.
func (s *ArtifactService) IssuePublicShareRenderSession(ctx context.Context, shareID string, passwordVersion int, spaceID, nodeID string) (entryURL, sandboxAttr string, err error) {
	var bundleID, bundleKind, entryPath string
	var revNum int
	var deletedAt *time.Time
	var hasPassword bool
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT n.current_revision, n.active_artifact_bundle_id, n.deleted_at,
		       b.bundle_kind, b.entry_path, COALESCE((SELECT ps.password_hash IS NOT NULL FROM public_shares ps WHERE ps.id = $3), TRUE)
		FROM nodes n
		JOIN html_artifact_bundles b ON b.id = n.active_artifact_bundle_id
		WHERE n.id = $1 AND n.space_id = $2
	`, nodeID, spaceID, shareID).Scan(&revNum, &bundleID, &deletedAt, &bundleKind, &entryPath, &hasPassword)
	if err != nil || deletedAt != nil {
		return "", "", errs.New(errs.ErrShareGone, "shared artifact is unavailable")
	}
	baseOrigin := s.effectiveShareSandboxOrigin()
	isWildcard := strings.Contains(baseOrigin, "://*")
	sandboxOrigin := baseOrigin
	// Public shares allow user-initiated external citation links to open in new tabs while preserving null-origin isolation.
	sandboxAttr = "allow-scripts allow-downloads allow-popups allow-popups-to-escape-sandbox"
	if isWildcard {
		prefix := "s-" + randomBase32Short(12)
		sandboxOrigin = strings.Replace(baseOrigin, "://*", "://"+prefix, 1)
		if bundleKind == "multi_file" {
			sandboxAttr = "allow-scripts allow-same-origin allow-downloads allow-popups allow-popups-to-escape-sandbox"
		}
	}
	u, err := url.Parse(sandboxOrigin)
	if err != nil {
		return "", "", fmt.Errorf("invalid sandbox origin: %w", err)
	}
	expiresAt := time.Now().UTC().Add(security.MaxSandboxTokenTTL)
	if !hasPassword && !isWildcard {
		// Quantize expiry to 5-minute buckets (5m01s..10m00s TTL, strictly <= MaxSandboxTokenTTL)
		// so page refreshes reuse the identical render URL and benefit from short private browser cache
		// on slow links while /s/{key} continues live DB revocation checks on every visit.
		nowSec := time.Now().UTC().Unix()
		expiresAt = time.Unix(((nowSec/300)+2)*300, 0).UTC()
	}
	token, err := s.keys.SignRenderToken(security.SandboxRenderClaims{
		Aud:             "public_share",
		ShareID:         shareID,
		PasswordVersion: passwordVersion,
		SpaceID:         spaceID,
		NodeID:          nodeID,
		BundleID:        bundleID,
		Revision:        revNum,
		ExpectedHost:    strings.ToLower(u.Host),
		Exp:             expiresAt.Unix(),
	})
	if err != nil {
		return "", "", err
	}
	return fmt.Sprintf("%s/a/%s/%s", sandboxOrigin, token, entryPath), sandboxAttr, nil
}

// ResolveSandboxRequest verifies the signed render token, host match, live DB session/share/node state,
// and exact Manifest entry before returning bytes + CSP header for the isolated sandbox listener.
func (s *ArtifactService) ResolveSandboxRequest(ctx context.Context, reqHost, renderToken, cleanSubpath string) (SandboxAssetResponse, error) {
	claims, err := s.keys.VerifyRenderToken(renderToken)
	if err != nil {
		return SandboxAssetResponse{}, errs.New(errs.ErrUnauthorized, "invalid or expired render token")
	}
	if claims.ExpectedHost != "" && !strings.EqualFold(claims.ExpectedHost, strings.TrimSpace(reqHost)) {
		return SandboxAssetResponse{}, errs.New(errs.ErrUnauthorized, "render token host mismatch")
	}

	var bundleKind, cspProfile string
	var shareHasPassword bool
	switch claims.Aud {
	case "workspace_preview":
		// Live DB check on owner session (revoked or expired immediately returns 401).
		var sessActive bool
		if err := s.txr.Pool().QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM owner_sessions
				WHERE id = $1 AND revoked_at IS NULL AND expires_at > NOW()
			)
		`, claims.SessionID).Scan(&sessActive); err != nil {
			return SandboxAssetResponse{}, err
		}
		if !sessActive {
			return SandboxAssetResponse{}, errs.New(errs.ErrUnauthorized, "owner session revoked or expired")
		}
		// Live DB check on space, node, and bundle ownership (trashed/deleted/moved returns 404).
		err = s.txr.Pool().QueryRow(ctx, `
			SELECT b.bundle_kind, b.csp_profile
			FROM html_artifact_bundles b
			JOIN nodes n ON n.id = b.node_id AND n.space_id = b.space_id
			JOIN spaces s ON s.id = n.space_id
			WHERE b.id = $1 AND b.node_id = $2 AND b.space_id = $3
			  AND n.deleted_at IS NULL AND s.status <> 'trashed'
		`, claims.BundleID, claims.NodeID, claims.SpaceID).Scan(&bundleKind, &cspProfile)
		if errors.Is(err, pgx.ErrNoRows) {
			return SandboxAssetResponse{}, errs.New(errs.ErrNotFound, "artifact bundle is no longer available")
		}
		if err != nil {
			return SandboxAssetResponse{}, err
		}

	case "public_share":
		// Live DB check on public share, password_version, expiry, space policy, and node state (410 Gone immediately!).
		var polRaw []byte
		err = s.txr.Pool().QueryRow(ctx, `
			SELECT b.bundle_kind, b.csp_profile, s.egress_policy, (ps.password_hash IS NOT NULL)
			FROM public_shares ps
			JOIN spaces s ON s.id = ps.space_id
			JOIN nodes n ON n.id = $4 AND n.space_id = ps.space_id
			JOIN html_artifact_bundles b ON b.id = $5 AND b.node_id = n.id AND b.space_id = ps.space_id
			WHERE ps.id = $1
			  AND ps.status = 'active'
			  AND ps.password_version = $2
			  AND (ps.expires_at IS NULL OR ps.expires_at > NOW())
			  AND s.status = 'active'
			  AND n.deleted_at IS NULL
			  AND ($4 = ps.node_id OR $4 = ANY(ps.included_embedded_node_ids))
			  AND ps.space_id = $3
		`, claims.ShareID, claims.PasswordVersion, claims.SpaceID, claims.NodeID, claims.BundleID).Scan(&bundleKind, &cspProfile, &polRaw, &shareHasPassword)
		if errors.Is(err, pgx.ErrNoRows) {
			return SandboxAssetResponse{}, errs.New(errs.ErrShareGone, "shared artifact is no longer available")
		}
		if err != nil {
			return SandboxAssetResponse{}, err
		}
		var pol space.EgressPolicy
		_ = json.Unmarshal(polRaw, &pol)
		if !pol.AllowPublicShare {
			return SandboxAssetResponse{}, errs.New(errs.ErrShareGone, "public sharing disabled for this space")
		}

	default:
		return SandboxAssetResponse{}, errs.New(errs.ErrUnauthorized, "unsupported render token audience")
	}

	// Exact Manifest lookup (never joins host filesystem paths with URL path).
	var storageKey, mimeType, blobSHA256 string
	err = s.txr.Pool().QueryRow(ctx, `
		SELECT mb.storage_key, afe.mime_type, mb.sha256
		FROM artifact_file_entries afe
		JOIN media_blobs mb ON mb.id = afe.blob_id
		WHERE afe.bundle_id = $1 AND afe.relative_path = $2
	`, claims.BundleID, cleanSubpath).Scan(&storageKey, &mimeType, &blobSHA256)
	if errors.Is(err, pgx.ErrNoRows) {
		return SandboxAssetResponse{}, errs.New(errs.ErrNotFound, "artifact file not found in manifest")
	}
	if err != nil {
		return SandboxAssetResponse{}, err
	}

	data, err := s.blobs.ReadAll(ctx, storageKey)
	if err != nil {
		return SandboxAssetResponse{}, errs.New(errs.ErrNotFound, "artifact blob missing")
	}

	originForAud := s.sandboxPublicOrigin
	if claims.Aud == "public_share" {
		originForAud = s.effectiveShareSandboxOrigin()
	}
	isWildcard := strings.Contains(originForAud, "://*")
	csp := s.buildSandboxCSP(cspProfile, bundleKind, isWildcard, mimeType, claims.Aud)
	isSVG := mimeType == "image/svg+xml"
	attachment := !isInlineSafeArtifactMIME(mimeType)
	var cacheControl, etag string
	if claims.Aud == "public_share" && !shareHasPassword {
		// Allow brief private browser caching for passwordless public shares to avoid
		// re-downloading multi-megabyte HTML bundles on refresh; password-protected shares stay no-store.
		cacheControl = "private, max-age=300"
		if len(blobSHA256) >= 16 {
			etag = `"` + blobSHA256[:16] + `"`
		}
	}
	return SandboxAssetResponse{
		Data:         data,
		MIMEType:     mimeType,
		CSP:          csp,
		CacheControl: cacheControl,
		ETag:         etag,
		IsSVG:        isSVG,
		Attachment:   attachment,
	}, nil
}

func (s *ArtifactService) buildSandboxCSP(cspProfile, bundleKind string, isWildcard bool, mimeType, aud string) string {
	if mimeType == "image/svg+xml" {
		return "sandbox; default-src 'none'; style-src 'unsafe-inline'"
	}
	connectSrc := "'none'"
	if isWildcard && bundleKind == "multi_file" {
		connectSrc = "'self' data: blob:"
	}
	scriptSrc := "'self' 'unsafe-inline' 'unsafe-eval' blob: 'wasm-unsafe-eval'"
	if cspProfile == "strict_offline_no_eval" {
		scriptSrc = "'self' blob: 'wasm-unsafe-eval'"
	}
	styleSrc := "'self' 'unsafe-inline' data: blob:"
	imgSrc := "'self' data: blob:"
	fontSrc := "'self' data: blob:"
	if cspProfile == "allow_https_static_media" {
		styleSrc = "'self' 'unsafe-inline' https: data: blob:"
		imgSrc = "'self' https: data: blob:"
		fontSrc = "'self' https: data: blob:"
	}
	frameAncestors := "'self'"
	if aud == "public_share" && s.sharePublicOrigin != "" {
		frameAncestors = s.sharePublicOrigin
	} else if s.appPublicOrigin != "" {
		frameAncestors = s.appPublicOrigin
	}
	sandboxDirective := ""
	if !isWildcard {
		// Enforce opaque null origin at the HTTP header level too for Track B single-origin deployments,
		// so even direct top-level navigation to entry_url cannot share localStorage/IndexedDB across artifacts.
		if aud == "public_share" {
			sandboxDirective = "sandbox allow-scripts allow-downloads allow-popups allow-popups-to-escape-sandbox; "
		} else {
			sandboxDirective = "sandbox allow-scripts allow-downloads; "
		}
	}
	return fmt.Sprintf(
		"%sdefault-src 'none'; script-src %s; style-src %s; img-src %s; font-src %s; media-src 'self' data: blob:; connect-src %s; worker-src blob:; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors %s",
		sandboxDirective, scriptSrc, styleSrc, imgSrc, fontSrc, connectSrc, frameAncestors,
	)
}

func (s *ArtifactService) commitNewArtifact(
	ctx context.Context,
	spaceID string,
	parentID *string,
	title, bundleKind, entryPath, cspProfile string,
	entries []security.ArtifactEntry,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = "Untitled Artifact"
	}
	if len([]rune(cleanTitle)) > 255 {
		return ArtifactUploadResponse{}, errs.New(errs.ErrValidationFailed, "title exceeds 255 characters")
	}

	nodeID := id.NewULID()
	bundleID := id.NewULID()
	revID := id.NewULID()
	slugBase := node.Slugify(cleanTitle, nodeID)
	manifestSHA, totalBytes := computeManifestSHA(entries)

	var resp ArtifactUploadResponse
	var writtenKeys []string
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
		if parentID != nil && *parentID != "" {
			var pSpace string
			var pDeleted *time.Time
			if err := tx.QueryRow(ctx, `SELECT space_id, deleted_at FROM nodes WHERE id = $1`, *parentID).Scan(&pSpace, &pDeleted); err != nil {
				return errs.New(errs.ErrNotFound, "parent node not found")
			}
			if pSpace != spaceID || pDeleted != nil {
				return errs.New(errs.ErrCrossSpaceParentForbidden, "parent must be active in same space")
			}
		}

		finalSlug := node.DedupeSlug(slugBase, func(candidate string) bool {
			var exists bool
			_ = tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM nodes WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26) AND slug = $3 AND deleted_at IS NULL)
			`, spaceID, parentID, candidate).Scan(&exists)
			return exists
		})
		var maxSort string
		_ = tx.QueryRow(ctx, `SELECT COALESCE(MAX(sort_order), '') FROM nodes WHERE space_id = $1 AND parent_id IS NOT DISTINCT FROM $2::char(26) AND deleted_at IS NULL`, spaceID, parentID).Scan(&maxSort)
		sortOrder, err := fracindex.Between(maxSort, "")
		if err != nil {
			return err
		}

		// Insert node (active_artifact_bundle_id deferred FK validates at COMMIT).
		if _, err := tx.Exec(ctx, `
			INSERT INTO nodes (
				id, space_id, parent_id, node_kind, doc_type, title, slug, content_md,
				active_artifact_bundle_id, content_hash, sort_order, current_revision, word_count
			) VALUES ($1, $2, $3, 'html_artifact', 'artifact_page', $4, $5, NULL, $6, $7, $8, 1, 0)
		`, nodeID, spaceID, parentID, cleanTitle, finalSlug, bundleID, manifestSHA, sortOrder); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO html_artifact_bundles (id, space_id, node_id, bundle_kind, entry_path, total_bytes, file_count, manifest_sha256, csp_profile)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, bundleID, spaceID, nodeID, bundleKind, entryPath, totalBytes, len(entries), manifestSHA, cspProfile); err != nil {
			return err
		}

		keys, err := s.insertBundleEntriesTx(ctx, tx, spaceID, bundleID, entries)
		writtenKeys = append(writtenKeys, keys...)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				artifact_bundle_id, content_hash, is_checkpoint, change_source, author_type, author_id, summary
			) VALUES ($1, $2, 1, NULL, $3, $4, $5, TRUE, 'web_manual', $6, $7, 'Initial artifact')
		`, revID, nodeID, cleanTitle, bundleID, manifestSHA, actor.Type, actor.ID); err != nil {
			return err
		}

		if parentID != nil && *parentID != "" {
			_, _ = tx.Exec(ctx, `UPDATE nodes SET has_children = TRUE WHERE id = $1 AND space_id = $2`, *parentID, spaceID)
		}

		tokTitle := search.Tokenize(cleanTitle)
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_search_index (node_id, space_id, node_kind, title_trgm, plain_excerpt, tsv_document, indexed_rev, deleted_at)
			VALUES ($1, $2, 'html_artifact', $3, '', setweight(to_tsvector('simple', $4), 'A'), 1, NULL)
		`, nodeID, spaceID, cleanTitle, tokTitle); err != nil {
			return err
		}
		if s.outbox != nil {
			_ = s.outbox(ctx, tx, spaceID, "node", nodeID, "upsert")
		}

		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.created", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":   nodeID,
				"parent_id": parentID,
				"node_kind": "html_artifact",
				"title":     cleanTitle,
			})
		}

		resp = ArtifactUploadResponse{
			NodeID:          nodeID,
			SpaceID:         spaceID,
			ParentID:        parentID,
			NodeKind:        "html_artifact",
			Title:           cleanTitle,
			CurrentRevision: 1,
			Bundle: ArtifactBundleInfo{
				ID:         bundleID,
				BundleKind: bundleKind,
				EntryPath:  entryPath,
				FileCount:  len(entries),
				TotalBytes: totalBytes,
				CSPProfile: cspProfile,
			},
		}
		return nil
	})
	if err != nil {
		for _, k := range writtenKeys {
			_ = s.blobs.Delete(context.Background(), k)
		}
		return ArtifactUploadResponse{}, err
	}
	return resp, nil
}

func (s *ArtifactService) commitUpdateArtifact(
	ctx context.Context,
	nodeID string,
	expectedRev int,
	bundleKind, entryPath string,
	entries []security.ArtifactEntry,
	changeSource, summary string,
	actor workspace.Actor,
) (ArtifactUploadResponse, error) {
	if changeSource == "" {
		changeSource = "web_manual"
	}
	bundleID := id.NewULID()
	revID := id.NewULID()
	manifestSHA, totalBytes := computeManifestSHA(entries)

	var resp ArtifactUploadResponse
	var writtenKeys []string
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var spaceID, nodeKind, title, oldCSP string
		var parentID, oldBundleID *string
		var curRev int
		var deletedAt *time.Time
		var spStatus space.Status
		err := tx.QueryRow(ctx, `
			SELECT n.space_id, n.parent_id, n.node_kind, n.title, n.current_revision, n.active_artifact_bundle_id, n.deleted_at, s.status
			FROM nodes n
			JOIN spaces s ON s.id = n.space_id
			WHERE n.id = $1
			FOR UPDATE OF n
		`, nodeID).Scan(&spaceID, &parentID, &nodeKind, &title, &curRev, &oldBundleID, &deletedAt, &spStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.New(errs.ErrNotFound, "node not found")
		}
		if err != nil {
			return err
		}
		if spStatus != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}
		if deletedAt != nil {
			return errs.New(errs.ErrNodeTrashed, "trashed node cannot be updated")
		}
		if nodeKind != "html_artifact" {
			return errs.New(errs.ErrValidationFailed, "node is not an html_artifact")
		}
		if curRev != expectedRev {
			return errs.WithDetails(errs.ErrRevisionConflict, "expected_revision mismatch", map[string]any{
				"node_id":           nodeID,
				"expected_revision": expectedRev,
				"current_revision":  curRev,
				"latest_revision":   curRev,
			})
		}
		oldCSP = "strict_offline"
		if oldBundleID != nil {
			_ = tx.QueryRow(ctx, `SELECT csp_profile FROM html_artifact_bundles WHERE id = $1`, *oldBundleID).Scan(&oldCSP)
		}

		newRev := curRev + 1
		if _, err := tx.Exec(ctx, `
			INSERT INTO html_artifact_bundles (id, space_id, node_id, bundle_kind, entry_path, total_bytes, file_count, manifest_sha256, csp_profile)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, bundleID, spaceID, nodeID, bundleKind, entryPath, totalBytes, len(entries), manifestSHA, oldCSP); err != nil {
			return err
		}
		keys, err := s.insertBundleEntriesTx(ctx, tx, spaceID, bundleID, entries)
		writtenKeys = append(writtenKeys, keys...)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE nodes SET active_artifact_bundle_id = $2, content_hash = $3, current_revision = $4, updated_at = NOW()
			WHERE id = $1
		`, nodeID, bundleID, manifestSHA, newRev); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO node_revisions (
				id, node_id, revision_number, previous_revision, title_snapshot,
				artifact_bundle_id, content_hash, is_checkpoint, change_source, author_type, author_id, summary
			) VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE, $8, $9, $10, $11)
		`, revID, nodeID, newRev, expectedRev, title, bundleID, manifestSHA, changeSource, actor.Type, actor.ID, summary); err != nil {
			return err
		}
		if s.outbox != nil {
			_ = s.outbox(ctx, tx, spaceID, "node", nodeID, "upsert")
		}
		if s.events != nil {
			_, _ = s.events.PublishTx(ctx, tx, "node.revision_committed", &spaceID, actor.OriginClientID, actor.Type, map[string]any{
				"node_id":          nodeID,
				"current_revision": newRev,
				"change_source":    changeSource,
			})
		}
		resp = ArtifactUploadResponse{
			NodeID:          nodeID,
			SpaceID:         spaceID,
			ParentID:        parentID,
			NodeKind:        "html_artifact",
			Title:           title,
			CurrentRevision: newRev,
			Bundle: ArtifactBundleInfo{
				ID:         bundleID,
				BundleKind: bundleKind,
				EntryPath:  entryPath,
				FileCount:  len(entries),
				TotalBytes: totalBytes,
				CSPProfile: oldCSP,
			},
		}
		return nil
	})
	if err != nil {
		for _, k := range writtenKeys {
			_ = s.blobs.Delete(context.Background(), k)
		}
		return ArtifactUploadResponse{}, err
	}
	return resp, nil
}

func (s *ArtifactService) insertBundleEntriesTx(ctx context.Context, tx pgx.Tx, spaceID, bundleID string, entries []security.ArtifactEntry) ([]string, error) {
	var writtenKeys []string
	for _, e := range entries {
		sum := sha256.Sum256(e.Data)
		hashHex := hex.EncodeToString(sum[:])

		var blobID, gcState string
		err := tx.QueryRow(ctx, `
			SELECT id, gc_state FROM media_blobs
			WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting'
			LIMIT 1 FOR UPDATE
		`, spaceID, hashHex).Scan(&blobID, &gcState)
		if errors.Is(err, pgx.ErrNoRows) {
			blobID = id.NewULID()
			storageKey := blobstore.BuildStorageKey(spaceID, hashHex, blobID)
			if err := s.blobs.Put(ctx, storageKey, e.Data); err != nil {
				return writtenKeys, err
			}
			writtenKeys = append(writtenKeys, storageKey)
			ext := strings.TrimPrefix(strings.ToLower(path.Ext(e.RelativePath)), ".")
			if _, err := tx.Exec(ctx, `
				INSERT INTO media_blobs (id, space_id, sha256, byte_size, mime_type, detected_ext, original_filename, storage_key, gc_state, grace_until)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'active', NOW() + INTERVAL '24 hours')
			`, blobID, spaceID, hashHex, int64(len(e.Data)), e.MIMEType, ext, path.Base(e.RelativePath), storageKey); err != nil {
				return writtenKeys, err
			}
		} else if err != nil {
			return writtenKeys, err
		} else if gcState == "unreferenced" {
			_, _ = tx.Exec(ctx, `
				UPDATE media_blobs SET gc_state = 'active', unreferenced_since = NULL, grace_until = NOW() + INTERVAL '24 hours'
				WHERE id = $1
			`, blobID)
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO artifact_file_entries (bundle_id, space_id, relative_path, blob_id, mime_type, byte_size)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, bundleID, spaceID, e.RelativePath, blobID, e.MIMEType, int64(len(e.Data))); err != nil {
			return writtenKeys, err
		}
	}
	return writtenKeys, nil
}

func (s *ArtifactService) stageZip(ctx context.Context, spaceID string, targetNodeID *string, zipData []byte, candidates []string, totalBytes int64) (string, error) {
	stagingID := id.NewULID()
	stagingPath := filepath.Join(s.stagingRoot, stagingID+".zip")
	if err := os.WriteFile(stagingPath, zipData, 0o600); err != nil {
		return "", err
	}
	candJSON, _ := json.Marshal(candidates)
	_, err := s.txr.Pool().Exec(ctx, `
		INSERT INTO artifact_staging_uploads (id, space_id, target_node_id, staging_path, candidate_entries, total_bytes)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, stagingID, spaceID, targetNodeID, stagingPath, candJSON, totalBytes)
	if err != nil {
		_ = os.Remove(stagingPath)
		return "", err
	}
	return stagingID, nil
}

func (s *ArtifactService) loadAndConsumeStaging(ctx context.Context, spaceID, stagingID string) ([]byte, error) {
	var stagingPath string
	err := s.txr.Pool().QueryRow(ctx, `
		DELETE FROM artifact_staging_uploads
		WHERE id = $1 AND space_id = $2 AND expires_at > NOW()
		RETURNING staging_path
	`, stagingID, spaceID).Scan(&stagingPath)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.New(errs.ErrNotFound, "staging_upload_id not found or expired")
	}
	if err != nil {
		return nil, err
	}
	defer os.Remove(stagingPath)
	return os.ReadFile(stagingPath)
}

func (s *ArtifactService) resolveBundle(ctx context.Context, nodeID string, revision *int) (bundleID, entryPath, bundleKind string, err error) {
	if revision != nil && *revision >= 1 {
		err = s.txr.Pool().QueryRow(ctx, `
			SELECT b.id, b.entry_path, b.bundle_kind
			FROM node_revisions r
			JOIN html_artifact_bundles b ON b.id = r.artifact_bundle_id
			WHERE r.node_id = $1 AND r.revision_number = $2
		`, nodeID, *revision).Scan(&bundleID, &entryPath, &bundleKind)
	} else {
		err = s.txr.Pool().QueryRow(ctx, `
			SELECT b.id, b.entry_path, b.bundle_kind
			FROM nodes n
			JOIN html_artifact_bundles b ON b.id = n.active_artifact_bundle_id
			WHERE n.id = $1 AND n.node_kind = 'html_artifact'
		`, nodeID).Scan(&bundleID, &entryPath, &bundleKind)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", errs.New(errs.ErrNotFound, "artifact bundle not found")
	}
	return bundleID, entryPath, bundleKind, err
}

func validateCSPProfile(raw, actorType string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "strict_offline", nil
	}
	switch p {
	case "strict_offline", "strict_offline_no_eval":
		return p, nil
	case "allow_https_static_media":
		if actorType == "agent" {
			return "", errs.New(errs.ErrTokenScopeDenied, "MCP agents cannot enable allow_https_static_media")
		}
		return p, nil
	default:
		return "", errs.New(errs.ErrValidationFailed, "invalid csp_profile")
	}
}

func computeManifestSHA(entries []security.ArtifactEntry) (string, int64) {
	sorted := make([]security.ArtifactEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].RelativePath < sorted[j].RelativePath
	})
	h := sha256.New()
	var total int64
	for _, e := range sorted {
		sum := sha256.Sum256(e.Data)
		fmt.Fprintf(h, "%s\x00%s\x00%d\n", e.RelativePath, hex.EncodeToString(sum[:]), len(e.Data))
		total += int64(len(e.Data))
	}
	return hex.EncodeToString(h.Sum(nil)), total
}

func randomBase32Short(n int) string {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	enc := strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw[:]))
	if len(enc) > n {
		return enc[:n]
	}
	return enc
}

func sanitizeDownloadName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteByte('-')
		default:
			if r >= 32 {
				b.WriteRune(r)
			}
		}
	}
	return strings.Trim(b.String(), "-. ")
}

func isInlineSafeArtifactMIME(mimeType string) bool {
	base, _, _ := strings.Cut(strings.ToLower(mimeType), ";")
	base = strings.TrimSpace(base)
	switch {
	case strings.HasPrefix(base, "text/"),
		strings.HasPrefix(base, "image/"),
		strings.HasPrefix(base, "font/"),
		strings.HasPrefix(base, "audio/"),
		strings.HasPrefix(base, "video/"),
		base == "application/javascript",
		base == "application/json",
		base == "application/wasm":
		return true
	default:
		return false
	}
}
