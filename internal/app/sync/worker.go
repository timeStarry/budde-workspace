package syncsvc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"filippo.io/age"
	"github.com/jackc/pgx/v5"
	"github.com/klauspost/compress/zstd"

	dp "github.com/timeStarry/budde-workspace/internal/domain/portability"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/infra/storage"
)

// TriggerRun executes a manual or scheduled sync/snapshot run under exclusive per-target lease.
func (s *Service) TriggerRun(ctx context.Context, targetID, trigger string) (SyncRunDTO, error) {
	if trigger == "" {
		trigger = "manual"
	}
	runID := id.NewULID()
	owner := "sync-" + id.NewShortCode(6)

	// Acquire exclusive target lease in sync_leases.
	acquired := false
	err := s.txr.WithTx(ctx, func(tx pgx.Tx) error {
		_, _ = tx.Exec(ctx, `DELETE FROM sync_leases WHERE target_id = $1 AND lease_expires_at < NOW()`, targetID)
		tag, err := tx.Exec(ctx, `
			INSERT INTO sync_leases (target_id, lease_owner, run_id, lease_expires_at)
			VALUES ($1, $2, $3, NOW() + INTERVAL '10 minutes')
			ON CONFLICT (target_id) DO NOTHING
		`, targetID, owner, runID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		acquired = true
		return nil
	})
	if err != nil {
		return SyncRunDTO{}, err
	}
	if !acquired {
		return SyncRunDTO{}, fmt.Errorf("sync target %s is currently locked by another run", targetID)
	}
	defer func() {
		_, _ = s.txr.Pool().Exec(context.Background(), `DELETE FROM sync_leases WHERE target_id = $1 AND run_id = $2`, targetID, runID)
	}()

	drv, ti, err := s.loadTargetDriver(ctx, targetID)
	if err != nil {
		return SyncRunDTO{}, err
	}
	defer drv.Close()

	// Record run start (R4 GC lock active for full_snapshot).
	gcLock := ti.Mode == "full_snapshot"
	started := time.Now().UTC()
	_, err = s.txr.Pool().Exec(ctx, `
		INSERT INTO sync_runs (id, target_id, trigger, status, started_at, gc_lock_active)
		VALUES ($1, $2, $3, 'running', $4, $5)
	`, runID, targetID, trigger, started, gcLock)
	if err != nil {
		return SyncRunDTO{}, err
	}
	_, _ = s.txr.Pool().Exec(ctx, `UPDATE sync_targets SET status = 'running', updated_at = NOW() WHERE id = $1`, targetID)

	var res SyncRunDTO
	var runErr error
	if ti.Mode == "readable_mirror" {
		res, runErr = s.runReadableMirror(ctx, runID, ti, drv)
	} else {
		res, runErr = s.runFullSnapshot(ctx, runID, ti, drv)
	}

	dur := int(time.Since(started).Milliseconds())
	fin := time.Now().UTC()
	res.ID = runID
	res.TargetID = targetID
	res.Trigger = trigger
	res.StartedAt = started
	res.FinishedAt = &fin
	res.DurationMS = &dur
	res.GCLockActive = false

	targetStatus := "idle"
	if runErr != nil {
		if errors.Is(runErr, storage.ErrAuthFailed) {
			targetStatus = "auth_error"
		} else {
			targetStatus = "degraded"
		}
		if res.Status == "" {
			res.Status = "failed"
		}
		res.ErrorSummary = truncateStr(runErr.Error(), 500)
		s.logSyncError(ctx, runID, targetID, "target", nil, "", errCodeForStorage(runErr), runErr.Error())
	} else if res.ErrorCount > 0 {
		targetStatus = "degraded"
		res.Status = "partial_failed"
	} else {
		res.Status = "succeeded"
	}

	_, _ = s.txr.Pool().Exec(ctx, `
		UPDATE sync_runs
		SET status=$2, finished_at=$3, duration_ms=$4, added_count=$5, updated_count=$6,
		    deleted_count=$7, skipped_count=$8, error_count=$9, bytes_transferred=$10,
		    gc_lock_active=FALSE, error_summary=$11
		WHERE id = $1
	`, runID, res.Status, fin, dur, res.AddedCount, res.UpdatedCount, res.DeletedCount,
		res.SkippedCount, res.ErrorCount, res.BytesTransferred, res.ErrorSummary)
	clearReconcile := targetStatus == "idle"
	if _, uErr := s.txr.Pool().Exec(ctx, `
		UPDATE sync_targets
		SET status=$2, last_run_at=$3, needs_full_reconcile=CASE WHEN $4 THEN FALSE ELSE needs_full_reconcile END, updated_at=NOW()
		WHERE id = $1
	`, targetID, targetStatus, fin, clearReconcile); uErr != nil && runErr == nil {
		runErr = uErr
	}

	return res, runErr
}

func (s *Service) runReadableMirror(ctx context.Context, runID string, ti targetInternal, drv storage.SyncTargetDriver) (SyncRunDTO, error) {
	var res SyncRunDTO
	maxPath := 200
	measureBytes := false
	if ti.DriverType == "s3_compatible" {
		maxPath = 900
		measureBytes = true
	}

	// Capture outbox high-watermark before scanning so events emitted during sync are never skipped.
	var maxOutboxID int64
	_ = s.txr.Pool().QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM sync_outbox_events`).Scan(&maxOutboxID)

	// Load prior remote states for target (entity_type:entity_id -> row).
	type prevState struct {
		RemoteKey string
		SHA256    string
	}
	prevMap := make(map[string]prevState)
	pRows, err := s.txr.Pool().Query(ctx, `
		SELECT entity_type, entity_id, remote_key, content_sha256
		FROM sync_remote_states WHERE target_id = $1
	`, ti.ID)
	if err != nil {
		return res, err
	}
	for pRows.Next() {
		var et, eid, rk, sha string
		if pRows.Scan(&et, &eid, &rk, &sha) == nil {
			prevMap[et+":"+eid] = prevState{RemoteKey: rk, SHA256: sha}
		}
	}
	pRows.Close()

	// Load target spaces.
	spaceRows, err := s.txr.Pool().Query(ctx, `
		SELECT id, slug, status FROM spaces
		WHERE status <> 'trashed'
		  AND ($1 = 'all_spaces' OR id = ANY($2))
		ORDER BY sort_order ASC, id ASC
	`, ti.ScopeMode, ti.SpaceIDs)
	if err != nil {
		return res, err
	}
	type spRow struct{ id, slug, status string }
	var spaces []spRow
	for spaceRows.Next() {
		var sp spRow
		if spaceRows.Scan(&sp.id, &sp.slug, &sp.status) == nil {
			spaces = append(spaces, sp)
		}
	}
	spaceRows.Close()

	desired := make(map[string]prevState)
	activeKeys := make(map[string]bool)

	// PHASE 1: Write all new/changed files FIRST (two-phase swap prevents transient data loss).
	for _, sp := range spaces {
		nRows, qErr := s.txr.Pool().Query(ctx, `
			SELECT n.id, n.parent_id, n.node_kind, n.doc_type, n.slug, n.title, n.icon, n.cover_json, n.meta_json,
			       n.content_md, n.encryption_mode, n.encrypted_payload_json, n.tags, n.sort_order, n.current_revision,
			       n.has_children, n.created_at, n.updated_at, COALESCE(b.bundle_kind, '')
			FROM nodes n
			LEFT JOIN html_artifact_bundles b ON b.id = n.active_artifact_bundle_id
			WHERE n.space_id = $1 AND n.deleted_at IS NULL
			ORDER BY n.created_at ASC, n.id ASC
		`, sp.id)
		if qErr != nil {
			return res, qErr
		}
		var treeInputs []dp.TreeNodeInput
		type fullNode struct {
			id, kind, docType, slug, title, sortOrder, bundleKind, encMode string
			iconRaw, coverRaw, metaRaw, encPayloadRaw                      []byte
			parentID                                                       *string
			contentMD                                                      *string
			tags                                                           []string
			rev                                                            int
			created, updated                                               time.Time
		}
		nodeMap := make(map[string]fullNode)
		for nRows.Next() {
			var fn fullNode
			var hasKids bool
			if err := nRows.Scan(&fn.id, &fn.parentID, &fn.kind, &fn.docType, &fn.slug, &fn.title,
				&fn.iconRaw, &fn.coverRaw, &fn.metaRaw, &fn.contentMD, &fn.encMode, &fn.encPayloadRaw,
				&fn.tags, &fn.sortOrder, &fn.rev, &hasKids, &fn.created, &fn.updated, &fn.bundleKind); err != nil {
				nRows.Close()
				return res, err
			}
			nodeMap[fn.id] = fn
			treeInputs = append(treeInputs, dp.TreeNodeInput{
				ID: fn.id, ParentID: fn.parentID, NodeKind: fn.kind, BundleKind: fn.bundleKind,
				Slug: fn.slug, Title: fn.title, HasChildren: hasKids, CreatedAt: fn.created,
			})
		}
		nRows.Close()

		mapped := dp.MapSpaceTree(sp.slug, treeInputs, maxPath, measureBytes)
		for nid, mp := range mapped {
			fn := nodeMap[nid]
			var payload []byte
			contentType := "text/markdown; charset=utf-8"
			if fn.kind == "markdown" {
				body := ""
				if fn.encMode != "none" && fn.encMode != "" {
					body = "# [End-to-End Encrypted Sealed Note]\n\n" +
						"This document is client-side encrypted (`" + fn.encMode + "`) and can only be decrypted in Budde Workspace with its passphrase.\n\n" +
						"```json\n" + strings.TrimSpace(string(fn.encPayloadRaw)) + "\n```\n"
				} else if fn.contentMD != nil {
					body = *fn.contentMD
				}
				pidStr := ""
				if fn.parentID != nil {
					pidStr = *fn.parentID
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
				payload, err = dp.MarshalMarkdownWithFrontmatter(dp.DocumentFrontmatter{
					BuddeID: fn.id, SpaceSlug: sp.slug, DocType: fn.docType, Title: fn.title, Slug: fn.slug,
					Icon: iconVal, Cover: coverVal, Meta: metaVal,
					ParentID: pidStr, SortOrder: fn.sortOrder, Tags: fn.tags, Revision: fn.rev,
					CreatedAt: fn.created, UpdatedAt: fn.updated,
				}, body)
				if err != nil {
					return res, err
				}
			} else {
				contentType = "text/html; charset=utf-8"
				var storageKey string
				if qErr := s.txr.Pool().QueryRow(ctx, `
					SELECT mb.storage_key FROM artifact_file_entries afe
					JOIN html_artifact_bundles b ON b.id = afe.bundle_id
					JOIN nodes n ON n.active_artifact_bundle_id = b.id
					JOIN media_blobs mb ON mb.id = afe.blob_id
					WHERE n.id = $1 AND afe.relative_path = b.entry_path LIMIT 1
				`, fn.id).Scan(&storageKey); qErr == nil {
					if data, rErr := s.blobs.ReadAll(ctx, storageKey); rErr == nil {
						payload = data
					}
				}
			}
			if payload == nil {
				continue
			}
			sha := sha256Hex(payload)
			stateKey := "node:" + nid
			desired[stateKey] = prevState{RemoteKey: mp.MainKey, SHA256: sha}
			activeKeys[mp.MainKey] = true

			prev, existed := prevMap[stateKey]
			if existed && prev.RemoteKey == mp.MainKey && prev.SHA256 == sha {
				res.SkippedCount++
				continue
			}
			etag, putErr := drv.Put(ctx, mp.MainKey, payload, sha, contentType)
			if putErr != nil {
				if errors.Is(putErr, storage.ErrAuthFailed) {
					return res, putErr
				}
				res.ErrorCount++
				s.logSyncError(ctx, runID, ti.ID, "node", &nid, mp.MainKey, "ERR_PUT_FAILED", putErr.Error())
				continue
			}
			res.BytesTransferred += int64(len(payload))
			if existed {
				res.UpdatedCount++
			} else {
				res.AddedCount++
			}
			_, _ = s.txr.Pool().Exec(ctx, `
				INSERT INTO sync_remote_states (target_id, entity_type, entity_id, space_id, remote_key, content_sha256, remote_etag, node_revision, synced_at)
				VALUES ($1,'node',$2,$3,$4,$5,$6,$7,NOW())
				ON CONFLICT (target_id, entity_type, entity_id) DO UPDATE
				SET space_id=EXCLUDED.space_id, remote_key=EXCLUDED.remote_key, content_sha256=EXCLUDED.content_sha256,
				    remote_etag=EXCLUDED.remote_etag, node_revision=EXCLUDED.node_revision, synced_at=NOW()
			`, ti.ID, nid, sp.id, mp.MainKey, sha, etag, fn.rev)
		}

		// Mirror referenced media blobs under <space_slug>/assets/<p2>/<sha256>.<ext>.
		aRows, aErr := s.txr.Pool().Query(ctx, `
			SELECT DISTINCT mb.id, mb.sha256, mb.detected_ext, mb.mime_type, mb.storage_key
			FROM media_blobs mb
			JOIN node_asset_refs nar ON nar.blob_id = mb.id
			JOIN nodes n ON n.id = nar.node_id
			WHERE mb.space_id = $1 AND n.deleted_at IS NULL AND mb.gc_state <> 'deleting'
		`, sp.id)
		if aErr == nil {
			for aRows.Next() {
				var bid, sha, ext, mime, key string
				if aRows.Scan(&bid, &sha, &ext, &mime, &key) != nil {
					continue
				}
				safeExt := strings.TrimPrefix(ext, ".")
				if safeExt == "" {
					safeExt = "bin"
				}
				remoteKey := path.Join(dp.SanitizeSegment(sp.slug, "space"), "assets", sha[:2], sha+"."+safeExt)
				stateKey := "asset:" + bid
				desired[stateKey] = prevState{RemoteKey: remoteKey, SHA256: sha}
				activeKeys[remoteKey] = true
				if prev, ok := prevMap[stateKey]; ok && prev.RemoteKey == remoteKey && prev.SHA256 == sha {
					res.SkippedCount++
					continue
				}
				data, rErr := s.blobs.ReadAll(ctx, key)
				if rErr != nil {
					continue
				}
				etag, putErr := drv.Put(ctx, remoteKey, data, sha, mime)
				if putErr != nil {
					if errors.Is(putErr, storage.ErrAuthFailed) {
						aRows.Close()
						return res, putErr
					}
					res.ErrorCount++
					continue
				}
				res.BytesTransferred += int64(len(data))
				res.AddedCount++
				_, _ = s.txr.Pool().Exec(ctx, `
					INSERT INTO sync_remote_states (target_id, entity_type, entity_id, space_id, remote_key, content_sha256, remote_etag, synced_at)
					VALUES ($1,'asset',$2,$3,$4,$5,$6,NOW())
					ON CONFLICT (target_id, entity_type, entity_id) DO UPDATE
					SET space_id=EXCLUDED.space_id, remote_key=EXCLUDED.remote_key, content_sha256=EXCLUDED.content_sha256,
					    remote_etag=EXCLUDED.remote_etag, synced_at=NOW()
				`, ti.ID, bid, sp.id, remoteKey, sha, etag)
			}
			aRows.Close()
		}
	}

	// PHASE 2: Delete stale/moved/trashed keys ONLY after all desired files succeeded.
	for stateKey, prev := range prevMap {
		if want, ok := desired[stateKey]; ok && want.RemoteKey == prev.RemoteKey {
			continue
		}
		if !activeKeys[prev.RemoteKey] {
			if delErr := drv.Delete(ctx, prev.RemoteKey); delErr != nil {
				if errors.Is(delErr, storage.ErrAuthFailed) {
					return res, delErr
				}
				res.ErrorCount++
				continue
			}
			res.DeletedCount++
		}
		if _, stillExists := desired[stateKey]; !stillExists {
			et, eid, _ := strings.Cut(stateKey, ":")
			_, _ = s.txr.Pool().Exec(ctx, `DELETE FROM sync_remote_states WHERE target_id=$1 AND entity_type=$2 AND entity_id=$3`, ti.ID, et, eid)
		}
	}
	if res.ErrorCount == 0 && maxOutboxID > 0 {
		_, _ = s.txr.Pool().Exec(ctx, `
			UPDATE sync_targets SET last_outbox_id = GREATEST(last_outbox_id, $2) WHERE id = $1
		`, ti.ID, maxOutboxID)
	}
	return res, nil
}

// LogicalDumpPayload is the repeatable-read logical snapshot envelope (compressed via zstd, optionally age-encrypted).
type LogicalDumpPayload struct {
	Format                 string                `json:"format"`
	SchemaMigrationVersion int64                 `json:"schema_migration_version"`
	ExportedAt             time.Time             `json:"exported_at"`
	Tables                 map[string][]json.RawMessage `json:"tables"`
}

var snapshotTables = []string{
	"users", "spaces", "nodes", "workspace_secrets", "canvas_scenes", "node_revisions", "media_blobs",
	"html_artifact_bundles", "artifact_file_entries", "node_asset_refs",
	"node_links", "item_types", "lifecycle_stages", "node_lifecycles",
	"lifecycle_batches", "lifecycle_events", "node_period_bindings", "node_append_dedupe",
	"public_shares", "retired_share_slugs", "publish_targets", "external_publications", "publish_delivery_logs",
	"mcp_oauth_clients", "mcp_tokens", "mcp_oauth_refresh_tokens", "agent_proposals", "pending_egress_approvals", "agent_activities", "inline_comments",
	"storage_endpoints", "sync_targets", "sync_remote_states", "sync_runs", "sync_error_logs",
	"import_plans", "import_batches", "import_batch_items", "import_source_mappings", "export_jobs",
	"mcp_audit_logs", "security_audit_logs",
}

func (s *Service) runFullSnapshot(ctx context.Context, runID string, ti targetInternal, drv storage.SyncTargetDriver) (SyncRunDTO, error) {
	var res SyncRunDTO
	var recipients []age.Recipient
	fp12 := ""
	if ti.EncPolicy.Mode == "age" {
		var err error
		recipients, fp12, err = parseAgeRecipients(ti.EncPolicy.Recipients)
		if err != nil {
			return res, err
		}
	}
	casPrefix := "snapshots/assets_cas/plain"
	ext := ".bin"
	if ti.EncPolicy.Mode == "age" {
		casPrefix = "snapshots/assets_cas/age_" + fp12
		ext = ".age"
	}

	// Capture outbox high-watermark BEFORE reading DB so edits made during upload are not skipped.
	var maxOutboxID int64
	_ = s.txr.Pool().QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM sync_outbox_events`).Scan(&maxOutboxID)

	// Load cached CAS upload state from sync_remote_states to avoid N sequential S3 HEAD calls.
	cachedCAS := make(map[string]string) // remote_key -> content_sha256
	if !ti.NeedsFullReconcile {
		if cRows, cErr := s.txr.Pool().Query(ctx, `
			SELECT remote_key, content_sha256
			FROM sync_remote_states
			WHERE target_id = $1 AND entity_type = 'asset'
		`, ti.ID); cErr == nil {
			for cRows.Next() {
				var rk, sha string
				if cRows.Scan(&rk, &sha) == nil {
					cachedCAS[rk] = sha
				}
			}
			cRows.Close()
		}
	}

	// Capture consistent PostgreSQL snapshot in a single REPEATABLE READ READ ONLY transaction.
	dump := LogicalDumpPayload{
		Format:                 "budde-logical-v1",
		SchemaMigrationVersion: s.schemaVersion,
		ExportedAt:             time.Now().UTC(),
		Tables:                 make(map[string][]json.RawMessage, len(snapshotTables)),
	}
	type blobRow struct {
		id         string
		spaceID    string
		sha256     string
		storageKey string
		byteSize   int64
	}
	var blobsToBack []blobRow

	tx, err := s.txr.Pool().BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, tbl := range snapshotTables {
		rows, qErr := tx.Query(ctx, fmt.Sprintf(`SELECT row_to_json(t)::text FROM %s t`, tbl))
		if qErr != nil {
			return res, fmt.Errorf("snapshot dump table %s: %w", tbl, qErr)
		}
		var items []json.RawMessage
		for rows.Next() {
			var line string
			if sErr := rows.Scan(&line); sErr != nil {
				rows.Close()
				return res, fmt.Errorf("scan snapshot table %s: %w", tbl, sErr)
			}
			items = append(items, json.RawMessage(line))
		}
		if rErr := rows.Err(); rErr != nil {
			rows.Close()
			return res, fmt.Errorf("iterate snapshot table %s: %w", tbl, rErr)
		}
		rows.Close()
		dump.Tables[tbl] = items
	}
	bRows, err := tx.Query(ctx, `SELECT DISTINCT ON (sha256) id, space_id, sha256, storage_key, byte_size FROM media_blobs WHERE gc_state <> 'deleting' ORDER BY sha256, created_at ASC`)
	if err != nil {
		return res, err
	}
	for bRows.Next() {
		var b blobRow
		if sErr := bRows.Scan(&b.id, &b.spaceID, &b.sha256, &b.storageKey, &b.byteSize); sErr != nil {
			bRows.Close()
			return res, fmt.Errorf("scan media_blobs for snapshot: %w", sErr)
		}
		blobsToBack = append(blobsToBack, b)
	}
	if rErr := bRows.Err(); rErr != nil {
		bRows.Close()
		return res, fmt.Errorf("iterate media_blobs for snapshot: %w", rErr)
	}
	bRows.Close()
	if cErr := tx.Commit(ctx); cErr != nil {
		return res, fmt.Errorf("commit repeatable-read snapshot tx: %w", cErr)
	}

	// Upload missing CAS blobs under generation-isolated prefix.
	manifest := SnapshotManifest{
		FormatVersion:          "1.0",
		SnapshotID:             runID,
		CreatedAt:              time.Now().UTC(),
		SchemaMigrationVersion: s.schemaVersion,
		EncryptionMode:         ti.EncPolicy.Mode,
		KeyFingerprint12:       fp12,
		AssetCASPrefix:         casPrefix,
		Assets:                 make([]SnapshotBlobRef, 0, len(blobsToBack)),
	}
	for _, b := range blobsToBack {
		casKey := path.Join(casPrefix, b.sha256[:2], b.sha256+ext)
		if cachedCAS[casKey] == b.sha256 {
			manifest.Assets = append(manifest.Assets, SnapshotBlobRef{SHA256: b.sha256, Key: casKey, ByteSize: b.byteSize})
			res.SkippedCount++
			continue
		}
		if _, hErr := drv.Head(ctx, casKey); hErr == nil {
			_, _ = s.txr.Pool().Exec(ctx, `
				INSERT INTO sync_remote_states (target_id, entity_type, entity_id, space_id, remote_key, content_sha256, synced_at)
				VALUES ($1,'asset',$2,$3,$4,$5,NOW())
				ON CONFLICT (target_id, entity_type, entity_id) DO UPDATE
				SET space_id=EXCLUDED.space_id, remote_key=EXCLUDED.remote_key, content_sha256=EXCLUDED.content_sha256, synced_at=NOW()
			`, ti.ID, b.id, b.spaceID, casKey, b.sha256)
			manifest.Assets = append(manifest.Assets, SnapshotBlobRef{SHA256: b.sha256, Key: casKey, ByteSize: b.byteSize})
			res.SkippedCount++
			continue
		}
		raw, rErr := s.blobs.ReadAll(ctx, b.storageKey)
		if rErr != nil {
			return res, fmt.Errorf("read local blob %s for snapshot: %w", b.storageKey, rErr)
		}
		outBytes := raw
		if ti.EncPolicy.Mode == "age" {
			var encErr error
			outBytes, encErr = encryptAge(raw, recipients)
			if encErr != nil {
				return res, encErr
			}
		}
		etag, err := drv.Put(ctx, casKey, outBytes, sha256Hex(outBytes), "application/octet-stream")
		if err != nil {
			return res, err
		}
		_, _ = s.txr.Pool().Exec(ctx, `
			INSERT INTO sync_remote_states (target_id, entity_type, entity_id, space_id, remote_key, content_sha256, remote_etag, synced_at)
			VALUES ($1,'asset',$2,$3,$4,$5,$6,NOW())
			ON CONFLICT (target_id, entity_type, entity_id) DO UPDATE
			SET space_id=EXCLUDED.space_id, remote_key=EXCLUDED.remote_key, content_sha256=EXCLUDED.content_sha256, remote_etag=EXCLUDED.remote_etag, synced_at=NOW()
		`, ti.ID, b.id, b.spaceID, casKey, b.sha256, etag)
		manifest.Assets = append(manifest.Assets, SnapshotBlobRef{SHA256: b.sha256, Key: casKey, ByteSize: b.byteSize})
		res.AddedCount++
		res.BytesTransferred += int64(len(outBytes))
	}

	// Compress (zstd) and optionally age-encrypt logical DB dump.
	rawDump, err := json.Marshal(dump)
	if err != nil {
		return res, err
	}
	enc, err := zstd.NewWriter(nil)
	if err != nil {
		return res, err
	}
	compressed := enc.EncodeAll(rawDump, nil)
	_ = enc.Close()

	dbDumpKey := path.Join("snapshots/runs", runID, "db.dump.json.zst")
	dumpPayload := compressed
	if ti.EncPolicy.Mode == "age" {
		dbDumpKey += ".age"
		dumpPayload, err = encryptAge(compressed, recipients)
		if err != nil {
			return res, err
		}
	}
	dumpSHA := sha256Hex(dumpPayload)
	if _, err := drv.Put(ctx, dbDumpKey, dumpPayload, dumpSHA, "application/octet-stream"); err != nil {
		return res, err
	}
	res.BytesTransferred += int64(len(dumpPayload))

	manifest.DBDumpKey = dbDumpKey
	manifest.DBDumpSHA256 = dumpSHA
	manifest.DBDumpBytes = int64(len(dumpPayload))

	manBytes, _ := json.MarshalIndent(manifest, "", "  ")
	manKey := path.Join("snapshots/runs", runID, "snapshot.manifest.json")
	if _, err := drv.Put(ctx, manKey, manBytes, sha256Hex(manBytes), "application/json"); err != nil {
		return res, err
	}

	// Atomically advance latest.json pointer ONLY after manifest & dump succeeded.
	latestBytes, _ := json.MarshalIndent(map[string]any{
		"snapshot_id":   runID,
		"manifest_key":  manKey,
		"created_at":    manifest.CreatedAt,
		"encryption":    ti.EncPolicy.Mode,
		"key_fp12":      fp12,
	}, "", "  ")
	if _, err := drv.Put(ctx, "snapshots/latest.json", latestBytes, sha256Hex(latestBytes), "application/json"); err != nil {
		return res, err
	}
	if ti.RetentionKeepLast > 0 {
		s.pruneOldSnapshots(ctx, drv, runID, ti.RetentionKeepLast)
	}
	if maxOutboxID > 0 {
		_, _ = s.txr.Pool().Exec(ctx, `
			UPDATE sync_targets SET last_outbox_id = GREATEST(last_outbox_id, $2) WHERE id = $1
		`, ti.ID, maxOutboxID)
	}
	res.AddedCount++
	return res, nil
}

// pruneOldSnapshots removes excess snapshot run directories beyond keepLast (plus current runID).
// It never touches snapshots/assets_cas/ or snapshots/latest.json.
func (s *Service) pruneOldSnapshots(ctx context.Context, drv storage.SyncTargetDriver, currentRunID string, keepLast int) {
	if keepLast <= 0 {
		return
	}
	objs, err := drv.List(ctx, "snapshots/runs/")
	if err != nil {
		return
	}
	seen := make(map[string][]string)
	for _, o := range objs {
		rest := strings.TrimPrefix(strings.TrimLeft(o.Key, "/"), "snapshots/runs/")
		rid, _, ok := strings.Cut(rest, "/")
		if !ok || rid == "" {
			continue
		}
		seen[rid] = append(seen[rid], o.Key)
	}
	if len(seen) <= keepLast {
		return
	}
	runIDs := make([]string, 0, len(seen))
	for rid := range seen {
		runIDs = append(runIDs, rid)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(runIDs)))

	kept := make(map[string]bool, keepLast+1)
	kept[currentRunID] = true
	for _, rid := range runIDs {
		if len(kept) >= keepLast && !kept[rid] {
			continue
		}
		kept[rid] = true
	}
	for _, rid := range runIDs {
		if kept[rid] {
			continue
		}
		for _, k := range seen[rid] {
			_ = drv.Delete(ctx, k)
		}
	}
}

func encryptAge(plain []byte, recipients []age.Recipient) ([]byte, error) {
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, recipients...)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(plain); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decryptAge(ciphertext []byte, identities []age.Identity) ([]byte, error) {
	r, err := age.Decrypt(bytes.NewReader(ciphertext), identities...)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if _, err := out.ReadFrom(r); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (s *Service) logSyncError(ctx context.Context, runID, targetID, entityType string, entityID *string, remoteKey, errCode, msg string) {
	_, _ = s.txr.Pool().Exec(ctx, `
		INSERT INTO sync_error_logs (id, run_id, target_id, entity_type, entity_id, remote_key, error_code, message_sanitized)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, id.NewULID(), runID, targetID, entityType, entityID, remoteKey, errCode, truncateStr(msg, 500))
}

func errCodeForStorage(err error) string {
	if errors.Is(err, storage.ErrAuthFailed) {
		return "ERR_AUTH_FAILED"
	}
	return "ERR_SYNC_FAILED"
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func truncateStr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
