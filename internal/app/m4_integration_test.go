package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/portability"
	syncsvc "github.com/timeStarry/budde-workspace/internal/app/sync"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/infra/storage"
	"github.com/timeStarry/budde-workspace/migrations"
)

func setupM4Env(t *testing.T) (txr *postgres.TxRunner, blobs *blobstore.LocalStore, keys *security.KeyRing, spaces *workspace.SpaceService, nodes *workspace.NodeService, syncS *syncsvc.Service, exports *portability.ExportService, imports *portability.ImportService, allowedRoot string, dsn string) {
	t.Helper()
	dsn = os.Getenv("BUDDE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BUDDE_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	if err := postgres.MigrateUp(ctx, dsn); err != nil {
		t.Fatalf("MigrateUp: %v", err)
	}
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPool: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, `
		TRUNCATE TABLE
			export_jobs, import_source_mappings, import_batch_items, import_batches, import_plans,
			sync_error_logs, sync_outbox_events, sync_remote_states, sync_runs, sync_leases, sync_targets,
			publish_delivery_logs, external_publications, publish_targets,
			retired_share_slugs, public_shares, pending_egress_approvals,
			inline_comments, agent_activities, agent_proposals, node_append_dedupe,
			node_period_bindings, mcp_audit_logs, mcp_idempotency_keys, mcp_sessions,
			mcp_tokens, lifecycle_events, lifecycle_batches, node_lifecycles,
			lifecycle_stages, item_types, node_search_index, node_links,
			node_asset_refs, artifact_file_entries, artifact_staging_uploads,
			node_revisions, html_artifact_bundles, nodes, media_blobs,
			pending_blob_deletions, security_audit_logs, workspace_events,
			owner_sessions, spaces, users
		CASCADE
	`); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	tmp := t.TempDir()
	allowedRoot = filepath.Join(tmp, "sync-allowed")
	_ = os.MkdirAll(allowedRoot, 0o755)
	blobs, err = blobstore.NewLocalStore(filepath.Join(tmp, "blobs"))
	if err != nil {
		t.Fatalf("blobstore: %v", err)
	}
	keys = security.NewKeyRingFromBytes([]byte("m4-integration-master-key-32byte"))
	txr = postgres.NewTxRunner(pool)
	spaces = workspace.NewSpaceService(txr, nil, nil)
	nodes = workspace.NewNodeService(txr, nil, blobs, nil)
	syncS, err = syncsvc.NewService(txr, blobs, keys, nil, []string{allowedRoot}, migrations.LatestSchemaVersion)
	if err != nil {
		t.Fatalf("syncSvc: %v", err)
	}
	exports, err = portability.NewExportService(txr, blobs, filepath.Join(tmp, "staging"))
	if err != nil {
		t.Fatalf("exportSvc: %v", err)
	}
	imports, err = portability.NewImportService(txr, blobs, filepath.Join(tmp, "staging"))
	if err != nil {
		t.Fatalf("importSvc: %v", err)
	}
	return
}

func TestM4LocalFSMirrorDeepFoldingAndCrossSpaceMove(t *testing.T) {
	_, _, _, spaces, nodes, syncS, _, _, allowedRoot, _ := setupM4Env(t)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	// Path outside allowlist must fail with 403 ERR_SYNC_ENDPOINT_FORBIDDEN.
	outsideCfg, _ := json.Marshal(storage.DriverConfig{RootPath: t.TempDir()})
	if _, err := syncS.CreateTarget(ctx, syncsvc.CreateSyncTargetRequest{
		Name: "Escape", DriverType: "local_fs", Mode: "readable_mirror", DriverConfig: outsideCfg,
	}, owner); err == nil {
		t.Fatal("expected ERR_SYNC_ENDPOINT_FORBIDDEN for path outside allowlist")
	}

	sp1, _ := spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{Name: "Space One", Slug: "space-one", PolicyPreset: space.PresetStrictPrivate}, owner)
	sp2, _ := spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{Name: "Space Two", Slug: "space-two", PolicyPreset: space.PresetStrictPrivate}, owner)

	var parentID *string
	var leafID string
	for i := 1; i <= 16; i++ {
		n, err := nodes.CreateNode(ctx, sp1.ID, workspace.CreateNodeRequest{
			ParentID:  parentID,
			Title:     fmt.Sprintf("中文深层文档第%02d层", i),
			ContentMD: fmt.Sprintf("# Level %d\n\nBody %d", i, i),
		}, owner)
		if err != nil {
			t.Fatalf("create level %d: %v", i, err)
		}
		cp := n.ID
		parentID = &cp
		leafID = n.ID
	}

	mirrorDir := filepath.Join(allowedRoot, "my-mirror")
	drvCfg, _ := json.Marshal(storage.DriverConfig{RootPath: mirrorDir})
	tgt, err := syncS.CreateTarget(ctx, syncsvc.CreateSyncTargetRequest{
		Name: "Local Mirror", DriverType: "local_fs", Mode: "readable_mirror", DriverConfig: drvCfg,
	}, owner)
	if err != nil {
		t.Fatalf("create mirror target: %v", err)
	}

	diag, err := syncS.TestConnection(ctx, tgt.ID)
	if err != nil || !diag.OK || len(diag.Steps) != 4 {
		t.Fatalf("expected 4-step TestConnection OK, got err=%v diag=%+v", err, diag)
	}

	run1, err := syncS.TriggerRun(ctx, tgt.ID, "manual")
	if err != nil || run1.Status != "succeeded" || run1.AddedCount != 16 {
		t.Fatalf("expected 16 added files, got err=%v run=%+v", err, run1)
	}

	// Second run must skip all 16 unchanged files!
	run2, err := syncS.TriggerRun(ctx, tgt.ID, "manual")
	if err != nil || run2.SkippedCount != 16 || run2.AddedCount != 0 {
		t.Fatalf("expected 16 skipped on second run, got err=%v run=%+v", err, run2)
	}

	// Move leaf across spaces -> reconcile must delete old key and write new space key!
	if _, err := nodes.MoveNode(ctx, leafID, workspace.MoveNodeRequest{TargetSpaceID: sp2.ID, Position: "inside"}, owner); err != nil {
		t.Fatalf("MoveNode: %v", err)
	}
	run3, err := syncS.TriggerRun(ctx, tgt.ID, "manual")
	if err != nil || run3.Status != "succeeded" || run3.UpdatedCount == 0 {
		t.Fatalf("expected mirror update after cross-space move, got err=%v run=%+v", err, run3)
	}
}

func TestM4AgeEncryptedSnapshotKeyRotationAndRestore(t *testing.T) {
	txr, blobs, _, spaces, nodes, syncS, _, _, allowedRoot, dsn := setupM4Env(t)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	id1, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("gen age key1: %v", err)
	}
	id2, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("gen age key2: %v", err)
	}

	sp, _ := spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{Name: "Backup Space", Slug: "backup-space", PolicyPreset: space.PresetStrictPrivate}, owner)
	mediaSvc := editor.NewMediaService(txr, blobs)
	up, err := mediaSvc.Upload(ctx, sp.ID, "dot.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\xcf\xc0\x00\x00\x03\x01\x01\x00\x18\xdd\x8d\xb0\x00\x00\x00\x00IEND\xaeB`\x82"), false)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := nodes.CreateNode(ctx, sp.ID, workspace.CreateNodeRequest{
		Title: "Snapshot Doc", ContentMD: fmt.Sprintf("# Vault\n\n![d](%s)\n", up.AssetRef),
	}, owner); err != nil {
		t.Fatalf("create doc: %v", err)
	}

	snapDir := filepath.Join(allowedRoot, "snapshots")
	drvCfg, _ := json.Marshal(storage.DriverConfig{RootPath: snapDir})
	tgt, err := syncS.CreateTarget(ctx, syncsvc.CreateSyncTargetRequest{
		Name: "Age Snap", DriverType: "local_fs", Mode: "full_snapshot",
		EncryptionPolicy: syncsvc.EncryptionPolicy{Mode: "age", Recipients: []string{id1.Recipient().String()}},
		DriverConfig:     drvCfg,
	}, owner)
	if err != nil {
		t.Fatalf("create snap target: %v", err)
	}
	r1, err := syncS.TriggerRun(ctx, tgt.ID, "manual")
	if err != nil || r1.Status != "succeeded" {
		t.Fatalf("snapshot run1 failed: err=%v run=%+v", err, r1)
	}

	// Rotate to age key2 -> must use a distinct CAS generation prefix!
	if _, err := syncS.UpdateTarget(ctx, tgt.ID, syncsvc.CreateSyncTargetRequest{
		EncryptionPolicy: syncsvc.EncryptionPolicy{Mode: "age", Recipients: []string{id2.Recipient().String()}},
	}); err != nil {
		t.Fatalf("rotate age key: %v", err)
	}
	r2, err := syncS.TriggerRun(ctx, tgt.ID, "manual")
	if err != nil || r2.Status != "succeeded" || r2.AddedCount < 2 {
		t.Fatalf("snapshot run2 after rotation should re-upload under new age generation: err=%v run=%+v", err, r2)
	}

	// Verify with wrong key fails, verify with id2 succeeds.
	drv, err := storage.NewLocalFSDriver(snapDir, []string{allowedRoot})
	if err != nil {
		t.Fatalf("open snap dir: %v", err)
	}
	defer drv.Close()
	if _, _, err := syncsvc.VerifySnapshot(ctx, syncsvc.RestoreOptions{Driver: drv, AgeIdentities: []age.Identity{id1}, CurrentSchemaVersion: migrations.LatestSchemaVersion}); err == nil {
		t.Fatal("expected VerifySnapshot with old key id1 to fail on latest key2 snapshot")
	}
	man, _, err := syncsvc.VerifySnapshot(ctx, syncsvc.RestoreOptions{Driver: drv, AgeIdentities: []age.Identity{id2}, CurrentSchemaVersion: migrations.LatestSchemaVersion})
	if err != nil || man.EncryptionMode != "age" || len(man.Assets) != 1 {
		t.Fatalf("VerifySnapshot failed: err=%v man=%+v", err, man)
	}

	// ApplySnapshot with --reset-encrypted-credentials restores docs cleanly & pauses sync target!
	restoredBlobs, _ := blobstore.NewLocalStore(filepath.Join(t.TempDir(), "restored-blobs"))
	if _, err := syncsvc.ApplySnapshot(ctx, syncsvc.RestoreOptions{
		Driver:               drv,
		AgeIdentities:        []age.Identity{id2},
		CurrentSchemaVersion: migrations.LatestSchemaVersion,
		TargetDatabaseURL:    dsn,
		BlobStore:            restoredBlobs,
		ResetEncryptedCreds:  true,
	}); err != nil {
		t.Fatalf("ApplySnapshot: %v", err)
	}
	var docCount int
	_ = txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM nodes WHERE title = 'Snapshot Doc'`).Scan(&docCount)
	var pausedCount int
	_ = txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM sync_targets WHERE status = 'paused' AND enabled = FALSE`).Scan(&pausedCount)
	if docCount != 1 || pausedCount != 1 {
		t.Fatalf("expected restored doc=1 and paused sync target=1, got doc=%d paused=%d", docCount, pausedCount)
	}
}

func TestM4TwoLayerEndpointsPoliciesSchedulerAndRetention(t *testing.T) {
	txr, _, _, spaces, nodes, syncS, _, _, allowedRoot, _ := setupM4Env(t)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	sp1, _ := spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{Name: "Tech Docs", Slug: "tech-docs", PolicyPreset: space.PresetStrictPrivate}, owner)
	sp2, _ := spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{Name: "Private Vault", Slug: "private-vault", PolicyPreset: space.PresetStrictPrivate}, owner)
	_, _ = nodes.CreateNode(ctx, sp1.ID, workspace.CreateNodeRequest{Title: "Public Spec", ContentMD: "# Spec"}, owner)
	_, _ = nodes.CreateNode(ctx, sp2.ID, workspace.CreateNodeRequest{Title: "Secret Note", ContentMD: "# Secret"}, owner)

	// Layer 1: create one shared endpoint.
	baseDir := filepath.Join(allowedRoot, "shared-root")
	epCfg, _ := json.Marshal(storage.DriverConfig{RootPath: baseDir})
	ep, err := syncS.CreateEndpoint(ctx, syncsvc.CreateStorageEndpointRequest{
		Name: "Shared NAS", DriverType: "local_fs", DriverConfig: epCfg,
	}, owner)
	if err != nil {
		t.Fatalf("CreateEndpoint: %v", err)
	}

	// Update endpoint name without re-sending driver_config preserves connection config.
	epUpd, err := syncS.UpdateEndpoint(ctx, ep.ID, syncsvc.UpdateStorageEndpointRequest{Name: "Shared NAS v2"}, owner)
	if err != nil || epUpd.Name != "Shared NAS v2" || epUpd.ConfigPreview.RootPath != baseDir {
		t.Fatalf("UpdateEndpoint failed: err=%v ep=%+v", err, epUpd)
	}

	// Layer 2: mount TWO policies onto the same endpoint with distinct sub_paths.
	mirrorPolicy, err := syncS.CreateTarget(ctx, syncsvc.CreateSyncTargetRequest{
		EndpointID:     ep.ID,
		SubPath:        "mirror/tech",
		Name:           "Tech Mirror",
		Mode:           "readable_mirror",
		ScopeMode:      "selected_spaces",
		SpaceIDs:       []string{sp1.ID},
		SchedulePreset: "on_change",
	}, owner)
	if err != nil {
		t.Fatalf("create mirrorPolicy: %v", err)
	}
	keep2 := 2
	snapPolicy, err := syncS.CreateTarget(ctx, syncsvc.CreateSyncTargetRequest{
		EndpointID:        ep.ID,
		SubPath:           "snapshots/full",
		Name:              "Daily Snap",
		Mode:              "full_snapshot",
		SchedulePreset:    "daily_03",
		RetentionKeepLast: &keep2,
	}, owner)
	if err != nil {
		t.Fatalf("create snapPolicy: %v", err)
	}

	// Deleting endpoint while referenced must return ERR_STORAGE_ENDPOINT_IN_USE (409).
	if err := syncS.DeleteEndpoint(ctx, ep.ID); err == nil {
		t.Fatal("expected ERR_STORAGE_ENDPOINT_IN_USE when policies reference endpoint")
	} else if ae, ok := errs.AsAppError(err); !ok || ae.Code != errs.ErrStorageEndpointInUse {
		t.Fatalf("expected ERR_STORAGE_ENDPOINT_IN_USE, got %v", err)
	}

	// Emit outbox event for sp1 and tick scheduler after debounce window.
	_, _ = txr.Pool().Exec(ctx, `INSERT INTO sync_outbox_events (space_id, entity_type, entity_id, event_type, occurred_at) VALUES ($1, 'node', $2, 'upsert', $3)`, sp1.ID, "01ARZ3NDEKTSV4RRFFQ69G5FA0", time.Now().UTC().Add(-60*time.Second))
	syncS.RunSchedulerTick(ctx, time.Now().UTC())

	// Only tech-docs should be mirrored under mirror/tech; private-vault must not be there.
	if _, err := os.Stat(filepath.Join(baseDir, "mirror", "tech", "tech-docs")); err != nil {
		t.Fatalf("expected tech-docs mirrored under mirror/tech: %v", err)
	}
	if _, err := os.Stat(filepath.Join(baseDir, "mirror", "tech", "private-vault")); !os.IsNotExist(err) {
		t.Fatalf("expected private-vault excluded from selected_spaces mirror, err=%v", err)
	}

	// Run 3 snapshots with retention_keep_last=2 -> only 2 run dirs remain, VerifySnapshot still passes.
	for i := 0; i < 3; i++ {
		if _, err := syncS.TriggerRun(ctx, snapPolicy.ID, "manual"); err != nil {
			t.Fatalf("snap run %d: %v", i, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	entries, err := os.ReadDir(filepath.Join(baseDir, "snapshots", "full", "snapshots", "runs"))
	if err != nil {
		t.Fatalf("readdir runs: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 retained snapshot run dirs, got %d", len(entries))
	}
	drv, err := storage.NewLocalFSDriver(filepath.Join(baseDir, "snapshots", "full"), []string{allowedRoot})
	if err != nil {
		t.Fatalf("open snap dir: %v", err)
	}
	defer drv.Close()
	if _, _, err := syncsvc.VerifySnapshot(ctx, syncsvc.RestoreOptions{Driver: drv, CurrentSchemaVersion: migrations.LatestSchemaVersion}); err != nil {
		t.Fatalf("VerifySnapshot after retention prune failed: %v", err)
	}

	// After deleting both policies, deleting endpoint succeeds.
	if err := syncS.DeleteTarget(ctx, mirrorPolicy.ID); err != nil {
		t.Fatalf("delete mirrorPolicy: %v", err)
	}
	if err := syncS.DeleteTarget(ctx, snapPolicy.ID); err != nil {
		t.Fatalf("delete snapPolicy: %v", err)
	}
	if err := syncS.DeleteEndpoint(ctx, ep.ID); err != nil {
		t.Fatalf("delete unreferenced endpoint: %v", err)
	}
}

func TestM4PortableBundleExportDryRunCommitAndRollback(t *testing.T) {
	_, _, _, spaces, nodes, _, exports, imports, _, _ := setupM4Env(t)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	sp, _ := spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{Name: "Port Source", Slug: "port-source", PolicyPreset: space.PresetPublishReady}, owner)
	_, _ = nodes.CreateNode(ctx, sp.ID, workspace.CreateNodeRequest{Title: "Alpha Note", ContentMD: "# Alpha\n\nLink to [[Beta Note]]"}, owner)
	_, _ = nodes.CreateNode(ctx, sp.ID, workspace.CreateNodeRequest{Title: "Beta Note", ContentMD: "# Beta\n\nHello"}, owner)

	job, err := exports.CreateExport(ctx, owner.ID, "single_space", &sp.ID, true)
	if err != nil || job.Status != "ready" || job.ZipSHA256 == nil {
		t.Fatalf("export failed: err=%v job=%+v", err, job)
	}
	zipPath, err := exports.GetDownloadPath(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetDownloadPath: %v", err)
	}
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}

	// Reject Zip Slip payload
	var slipBuf bytes.Buffer
	zw := zip.NewWriter(&slipBuf)
	w, _ := zw.Create("../evil.md")
	_, _ = w.Write([]byte("evil"))
	_ = zw.Close()
	if _, err := imports.DryRunZip(ctx, "markdown_folder", nil, slipBuf.Bytes()); err == nil {
		t.Fatal("expected Zip Slip traversal rejected")
	}

	// Commit without plan_id MUST return 422 ERR_IMPORT_DRY_RUN_REQUIRED
	if _, err := imports.Commit(ctx, portability.CommitRequest{}, owner.ID); err == nil {
		t.Fatal("expected ERR_IMPORT_DRY_RUN_REQUIRED")
	}

	// Dry-Run into a NEW space
	spDst, _ := spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{Name: "Port Dest", Slug: "port-dest", PolicyPreset: space.PresetStrictPrivate}, owner)
	rep, err := imports.DryRunZip(ctx, "portable_bundle", &spDst.ID, zipBytes)
	if err != nil || rep.NodeCount != 2 {
		t.Fatalf("DryRunZip failed: err=%v rep=%+v", err, rep)
	}

	batch, err := imports.Commit(ctx, portability.CommitRequest{
		PlanID: rep.PlanID, IdempotencyKey: "imp-idem-1", TargetSpaceID: &spDst.ID,
	}, owner.ID)
	if err != nil || batch.Status != "committed" {
		t.Fatalf("Commit failed: err=%v batch=%+v", err, batch)
	}
	// Idempotent replay returns same committed batch
	batchReplay, err := imports.Commit(ctx, portability.CommitRequest{
		PlanID: rep.PlanID, IdempotencyKey: "imp-idem-1", TargetSpaceID: &spDst.ID,
	}, owner.ID)
	if err != nil || batchReplay.ID != batch.ID {
		t.Fatalf("idempotent commit replay mismatch: err=%v id=%s", err, batchReplay.ID)
	}

	// Mutate one imported node -> safe rollback MUST fail with 409 ERR_ROLLBACK_CONFLICT!
	tree, _ := nodes.GetTree(ctx, spDst.ID, nil, 0)
	if len(tree.Items) != 2 {
		t.Fatalf("expected 2 imported nodes in dest space, got %d", len(tree.Items))
	}
	_, err = nodes.UpdateNodeContent(ctx, tree.Items[0].ID, workspace.UpdateNodeRequest{
		ExpectedRevision: 1, ContentMD: "# Edited post-import",
	}, owner)
	if err != nil {
		t.Fatalf("edit imported node: %v", err)
	}

	if _, err := imports.Rollback(ctx, batch.ID, "safe"); err == nil {
		t.Fatal("expected safe rollback conflict after post-import edit")
	} else if ae, ok := errs.AsAppError(err); !ok || ae.Code != errs.ErrRollbackConflict {
		t.Fatalf("expected ERR_ROLLBACK_CONFLICT, got %v", err)
	}

	// Force-trash rollback succeeds cleanly and removes imported docs!
	rb, err := imports.Rollback(ctx, batch.ID, "force_trash")
	if err != nil || rb.Status != "rolled_back" {
		t.Fatalf("force_trash rollback failed: err=%v rb=%+v", err, rb)
	}
	treeAfter, _ := nodes.GetTree(ctx, spDst.ID, nil, 0)
	if len(treeAfter.Items) != 0 {
		t.Fatalf("expected 0 active imported nodes after rollback, got %d", len(treeAfter.Items))
	}
	_ = strings.Contains("", "")
}
