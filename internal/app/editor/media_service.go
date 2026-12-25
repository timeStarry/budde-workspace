package editor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
)

// MediaService handles space-isolated CAS media preflight, deduplication, EXIF stripping, and reads.
type MediaService struct {
	txr   *postgres.TxRunner
	blobs *blobstore.LocalStore
}

// NewMediaService constructs a MediaService.
func NewMediaService(txr *postgres.TxRunner, blobs *blobstore.LocalStore) *MediaService {
	return &MediaService{txr: txr, blobs: blobs}
}

// MediaPreflightRequest checks space-scoped SHA-256 deduplication.
type MediaPreflightRequest struct {
	SHA256   string `json:"sha256"`
	ByteSize int64  `json:"byte_size"`
	Filename string `json:"filename"`
}

// MediaPreflightResponse reports whether a non-deleting blob exists in the space.
type MediaPreflightResponse struct {
	Exists   bool   `json:"exists"`
	BlobID   string `json:"blob_id,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`
	AssetRef string `json:"asset_ref,omitempty"`
}

// MediaUploadResponse describes an uploaded or deduplicated media asset.
type MediaUploadResponse struct {
	BlobID       string `json:"blob_id"`
	SHA256       string `json:"sha256"`
	MIMEType     string `json:"mime_type"`
	ByteSize     int64  `json:"byte_size"`
	AssetRef     string `json:"asset_ref"`
	Deduplicated bool   `json:"deduplicated"`
}

// MediaFile represents an open media blob ready for HTTP streaming.
type MediaFile struct {
	File     *os.File
	Info     os.FileInfo
	MIMEType string
	Ext      string
	OrigName string
	IsSVG    bool
}

// FormatAssetRef produces the canonical assets/<p2>/<sha256>.<ext> path.
func FormatAssetRef(sha256Hex, ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	if ext == "" {
		ext = "bin"
	}
	return fmt.Sprintf("assets/%s/%s.%s", sha256Hex[:2], sha256Hex, ext)
}

// Preflight checks if sha256 exists in spaceID (reviving unreferenced, ignoring deleting).
func (s *MediaService) Preflight(ctx context.Context, spaceID string, req MediaPreflightRequest) (MediaPreflightResponse, error) {
	hash := strings.ToLower(strings.TrimSpace(req.SHA256))
	if len(hash) != 64 {
		return MediaPreflightResponse{}, errs.New(errs.ErrValidationFailed, "invalid sha256")
	}
	var spExists bool
	if err := s.txr.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM spaces WHERE id = $1 AND status <> 'trashed')`, spaceID).Scan(&spExists); err != nil {
		return MediaPreflightResponse{}, err
	}
	if !spExists {
		return MediaPreflightResponse{}, errs.New(errs.ErrNotFound, "space not found")
	}

	var resp MediaPreflightResponse
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var blobID, mimeType, ext, gcState string
		err := tx.QueryRow(ctx, `
			SELECT id, mime_type, detected_ext, gc_state
			FROM media_blobs
			WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting'
			LIMIT 1
			FOR UPDATE
		`, spaceID, hash).Scan(&blobID, &mimeType, &ext, &gcState)
		if errors.Is(err, pgx.ErrNoRows) {
			resp = MediaPreflightResponse{Exists: false}
			return nil
		}
		if err != nil {
			return err
		}
		if gcState == "unreferenced" {
			if _, err := tx.Exec(ctx, `
				UPDATE media_blobs
				SET gc_state = 'active', unreferenced_since = NULL, grace_until = NOW() + INTERVAL '24 hours'
				WHERE id = $1
			`, blobID); err != nil {
				return err
			}
		}
		resp = MediaPreflightResponse{
			Exists:   true,
			BlobID:   blobID,
			SHA256:   hash,
			MIMEType: mimeType,
			AssetRef: FormatAssetRef(hash, ext),
		}
		return nil
	})
	return resp, err
}

// Upload validates magic bytes, optionally strips EXIF metadata before computing authoritative
// SHA-256, deduplicates within spaceID (ignoring deleting), and stores bytes atomically.
func (s *MediaService) Upload(ctx context.Context, spaceID, filename string, data []byte, stripEXIF bool) (MediaUploadResponse, error) {
	detected, err := security.DetectAndValidateMedia(filename, data)
	if err != nil {
		return MediaUploadResponse{}, err
	}
	if int64(len(data)) > detected.MaxBytes {
		return MediaUploadResponse{}, errs.New(errs.ErrPayloadTooLarge, "uploaded media exceeds maximum size for type")
	}
	if stripEXIF && detected.IsImage && !detected.IsSVG {
		data = security.StripEXIF(detected.MIME, data)
	}
	sum := sha256.Sum256(data)
	hashHex := hex.EncodeToString(sum[:])
	safeName := filepath.Base(strings.TrimSpace(filename))
	if len(safeName) > 255 {
		safeName = safeName[:255]
	}

	var resp MediaUploadResponse
	var needPutKey string
	err = s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		var status space.Status
		if err := tx.QueryRow(ctx, `SELECT status FROM spaces WHERE id = $1 FOR UPDATE`, spaceID).Scan(&status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errs.New(errs.ErrNotFound, "space not found")
			}
			return err
		}
		if status != space.StatusActive {
			return errs.New(errs.ErrSpaceArchivedReadOnly, "space is read-only")
		}

		// Dedup only against non-deleting rows in the SAME space.
		var existingID, existingMIME, existingExt, gcState string
		var existingSize int64
		err := tx.QueryRow(ctx, `
			SELECT id, mime_type, detected_ext, byte_size, gc_state
			FROM media_blobs
			WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting'
			LIMIT 1
			FOR UPDATE
		`, spaceID, hashHex).Scan(&existingID, &existingMIME, &existingExt, &existingSize, &gcState)
		if err == nil {
			if gcState == "unreferenced" {
				_, _ = tx.Exec(ctx, `
					UPDATE media_blobs
					SET gc_state = 'active', unreferenced_since = NULL, grace_until = NOW() + INTERVAL '24 hours'
					WHERE id = $1
				`, existingID)
			}
			resp = MediaUploadResponse{
				BlobID:       existingID,
				SHA256:       hashHex,
				MIMEType:     existingMIME,
				ByteSize:     existingSize,
				AssetRef:     FormatAssetRef(hashHex, existingExt),
				Deduplicated: true,
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		blobID := id.NewULID()
		storageKey := blobstore.BuildStorageKey(spaceID, hashHex, blobID)
		if err := s.blobs.Put(ctx, storageKey, data); err != nil {
			return fmt.Errorf("write blob: %w", err)
		}
		needPutKey = storageKey

		if _, err := tx.Exec(ctx, `
			INSERT INTO media_blobs (
				id, space_id, sha256, byte_size, mime_type, detected_ext, original_filename,
				storage_key, gc_state, grace_until
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'active', NOW() + INTERVAL '24 hours')
		`, blobID, spaceID, hashHex, int64(len(data)), detected.MIME, detected.Ext, safeName, storageKey); err != nil {
			return err
		}
		resp = MediaUploadResponse{
			BlobID:       blobID,
			SHA256:       hashHex,
			MIMEType:     detected.MIME,
			ByteSize:     int64(len(data)),
			AssetRef:     FormatAssetRef(hashHex, detected.Ext),
			Deduplicated: false,
		}
		return nil
	})
	if err != nil {
		if needPutKey != "" {
			_ = s.blobs.Delete(context.Background(), needPutKey)
		}
		return MediaUploadResponse{}, err
	}
	return resp, nil
}

// OpenByHash opens a non-deleting media blob strictly inside spaceID.
func (s *MediaService) OpenByHash(ctx context.Context, spaceID, sha256Hex string) (*MediaFile, error) {
	hash := strings.ToLower(strings.TrimSpace(sha256Hex))
	var storageKey, mimeType, ext, origName string
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT storage_key, mime_type, detected_ext, original_filename
		FROM media_blobs
		WHERE space_id = $1 AND sha256 = $2 AND gc_state <> 'deleting'
		LIMIT 1
	`, spaceID, hash).Scan(&storageKey, &mimeType, &ext, &origName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.New(errs.ErrNotFound, "media blob not found")
	}
	if err != nil {
		return nil, err
	}
	return s.openFile(ctx, storageKey, mimeType, ext, origName)
}

// OpenByID opens a non-deleting media blob by ID strictly inside spaceID.
func (s *MediaService) OpenByID(ctx context.Context, spaceID, blobID string) (*MediaFile, error) {
	var storageKey, mimeType, ext, origName string
	err := s.txr.Pool().QueryRow(ctx, `
		SELECT storage_key, mime_type, detected_ext, original_filename
		FROM media_blobs
		WHERE space_id = $1 AND id = $2 AND gc_state <> 'deleting'
		LIMIT 1
	`, spaceID, blobID).Scan(&storageKey, &mimeType, &ext, &origName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errs.New(errs.ErrNotFound, "media blob not found")
	}
	if err != nil {
		return nil, err
	}
	return s.openFile(ctx, storageKey, mimeType, ext, origName)
}

func (s *MediaService) openFile(ctx context.Context, storageKey, mimeType, ext, origName string) (*MediaFile, error) {
	f, info, err := s.blobs.Open(ctx, storageKey)
	if err != nil {
		return nil, errs.New(errs.ErrNotFound, "media file missing on disk")
	}
	return &MediaFile{
		File:     f,
		Info:     info,
		MIMEType: mimeType,
		Ext:      ext,
		OrigName: origName,
		IsSVG:    mimeType == "image/svg+xml",
	}, nil
}
