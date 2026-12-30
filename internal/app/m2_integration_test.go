//go:build integration

package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	dl "github.com/timeStarry/budde-workspace/internal/domain/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/transport/httpapp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpmcp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpsandbox"
)

type m2Hooks struct {
	lc  *lifecycle.Service
	mcp *mcp.Service
}

func (h *m2Hooks) OnSpaceLifecycleEnabledTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.lc != nil {
		return h.lc.EnsureDefaultConfigTx(ctx, tx, spaceID)
	}
	return nil
}
func (h *m2Hooks) OnSpaceTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.mcp != nil {
		return h.mcp.OnSpaceTrashedTx(ctx, tx, spaceID)
	}
	return nil
}
func (h *m2Hooks) OnNodeCreatedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, parentID *string, actor workspace.Actor) error {
	if h.lc != nil {
		return h.lc.OnNodeCreatedPromoteParentTx(ctx, tx, spaceID, nodeID, parentID, actor)
	}
	return nil
}
func (h *m2Hooks) OnNodeContentSavedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, contentHashChanged bool) error {
	if h.lc != nil {
		return h.lc.OnNodeContentSavedSilentRefreshTx(ctx, tx, spaceID, nodeID, contentHashChanged)
	}
	return nil
}
func (h *m2Hooks) PreflightMoveSubtree(ctx context.Context, srcSpaceID, _ string, nodeIDs []string) (workspace.MoveSubtreeLifecycleInfo, error) {
	if h.lc != nil {
		return h.lc.PreflightMoveSubtree(ctx, srcSpaceID, nodeIDs)
	}
	return workspace.MoveSubtreeLifecycleInfo{}, nil
}
func (h *m2Hooks) OnSpacePolicyUpdatingTx(context.Context, pgx.Tx, workspace.SpacePolicyChange) error {
	return nil
}
func (h *m2Hooks) OnSpaceArchivedTx(context.Context, pgx.Tx, string) error { return nil }
func (h *m2Hooks) OnNodeTrashedTx(context.Context, pgx.Tx, string, []string) error {
	return nil
}
func (h *m2Hooks) PreflightMoveShares(context.Context, string, []string) (int, error) {
	return 0, nil
}
func (h *m2Hooks) OnNodeMovedTx(ctx context.Context, tx pgx.Tx, evt *workspace.NodeMovedEvent) error {
	if h.lc != nil {
		if err := h.lc.OnNodeMovedTx(ctx, tx, *evt); err != nil {
			return err
		}
	}
	if h.mcp != nil {
		if err := h.mcp.OnNodeMovedTx(ctx, tx, *evt); err != nil {
			return err
		}
	}
	return nil
}
func (h *m2Hooks) OnNodePurgedTx(context.Context, pgx.Tx, workspace.NodePurgedEvent) error {
	return nil
}
func (h *m2Hooks) EnrichTreeNodes(ctx context.Context, spaceID string, lifecycleEnabled bool, items []workspace.TreeNodeSummary) error {
	if h.lc != nil {
		if err := h.lc.EnrichTreeNodes(ctx, spaceID, lifecycleEnabled, items); err != nil {
			return err
		}
	}
	if h.mcp != nil {
		if err := h.mcp.EnrichUnreadFlags(ctx, spaceID, items); err != nil {
			return err
		}
	}
	return nil
}
func (h *m2Hooks) EnrichNodeDetail(ctx context.Context, detail *workspace.NodeDetail) error {
	if h.lc != nil {
		return h.lc.EnrichNodeDetail(ctx, detail)
	}
	return nil
}

type m2Env struct {
	*testEnv
	lcSvc      *lifecycle.Service
	mcpSvc     *mcp.Service
	mcpHandler *httpmcp.Handler
}

func newM2Env(t *testing.T) *m2Env {
	t.Helper()
	dsn := os.Getenv("BUDDE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BUDDE_TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err := postgres.MigrateUp(ctx, dsn); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		TRUNCATE TABLE
			inline_comments, agent_activities, pending_egress_approvals, agent_proposals,
			node_append_dedupe, node_period_bindings, mcp_audit_logs, mcp_idempotency_keys,
			mcp_oauth_refresh_tokens, mcp_oauth_auth_codes, mcp_oauth_clients,
			mcp_sessions, mcp_tokens, lifecycle_events, lifecycle_batches, node_lifecycles,
			lifecycle_stages, item_types,
			workspace_events, worker_checkpoints, node_links, node_asset_refs,
			node_revisions, artifact_staging_uploads, artifact_file_entries,
			node_search_index, pending_blob_deletions, media_blobs,
			security_audit_logs, owner_sessions, users, spaces
		CASCADE
	`); err != nil {
		pool.Close()
		t.Fatalf("truncate tables: %v", err)
	}

	tmpDir := t.TempDir()
	blobs, err := blobstore.NewLocalStore(filepath.Join(tmpDir, "blobs"))
	if err != nil {
		t.Fatalf("blob store: %v", err)
	}
	keys := security.NewKeyRingFromBytes([]byte("test-master-key-0123456789abcdef"))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	txr := postgres.NewTxRunner(pool)
	broker := realtime.NewBroker(pool, dsn, logger)
	go broker.RunListenLoop(ctx)
	time.Sleep(100 * time.Millisecond)

	hooks := &m2Hooks{}
	authSvc := auth.NewService(txr, keys)
	spaceSvc := workspace.NewSpaceService(txr, broker, hooks)
	nodeSvc := workspace.NewNodeService(txr, broker, blobs, hooks)
	mediaSvc := editor.NewMediaService(txr, blobs)
	lcSvc := lifecycle.NewService(txr, nodeSvc, broker)

	var artSvc *editor.ArtifactService
	var mcpSvc *mcp.Service
	var mcpHandler *httpmcp.Handler

	sbxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpsandbox.NewHandler(artSvc).ServeHTTP(w, r)
	}))
	var appSrv *httptest.Server
	var appHandler http.Handler
	appSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		appHandler.ServeHTTP(w, r)
	}))

	artSvc, err = editor.NewArtifactService(txr, blobs, keys, broker, filepath.Join(tmpDir, "staging"), appSrv.URL, sbxSrv.URL)
	if err != nil {
		t.Fatalf("artifact service: %v", err)
	}
	mcpSvc = mcp.NewService(txr, spaceSvc, nodeSvc, artSvc, lcSvc, broker, appSrv.URL)
	mcpSvc.SetBlobStore(blobs)
	hooks.lc = lcSvc
	hooks.mcp = mcpSvc
	mcpHandler = httpmcp.NewHandler(mcpSvc, appSrv.URL)

	cfg := config.Config{
		Profile:             config.ProfileA,
		AppPublicOrigin:     appSrv.URL,
		SandboxPublicOrigin: sbxSrv.URL,
	}
	appHandler = httpapp.NewHandler(httpapp.Dependencies{
		Config:     cfg,
		Logger:     logger,
		Auth:       authSvc,
		Spaces:     spaceSvc,
		Nodes:      nodeSvc,
		Media:      mediaSvc,
		Artifacts:  artSvc,
		Lifecycle:  lcSvc,
		MCP:        mcpSvc,
		MCPHandler: mcpHandler,
		Broker:     broker,
	})

	base := &testEnv{
		t: t, ctx: ctx, cancel: cancel, dsn: dsn, pool: pool, txr: txr,
		blobs: blobs, keys: keys, broker: broker, authSvc: authSvc,
		spaceSvc: spaceSvc, nodeSvc: nodeSvc, mediaSvc: mediaSvc, artSvc: artSvc,
		appSrv: appSrv, sbxSrv: sbxSrv,
	}
	t.Cleanup(func() {
		appSrv.Close()
		sbxSrv.Close()
		cancel()
		pool.Close()
	})
	base.setupOwner()
	return &m2Env{testEnv: base, lcSvc: lcSvc, mcpSvc: mcpSvc, mcpHandler: mcpHandler}
}

func (e *m2Env) enableLifecycle(spaceID string) lifecycle.ConfigResponse {
	e.t.Helper()
	on := true
	if _, err := e.spaceSvc.UpdateSpace(e.ctx, spaceID, workspace.UpdateSpaceRequest{
		EnabledModules: &space.EnabledModules{Lifecycle: on},
	}, e.ownerActor()); err != nil {
		e.t.Fatalf("enable lifecycle: %v", err)
	}
	cfg, err := e.lcSvc.GetConfig(e.ctx, spaceID, false)
	if err != nil {
		e.t.Fatalf("get lifecycle config: %v", err)
	}
	return cfg
}

func (e *m2Env) ownerActor() workspace.Actor {
	return workspace.Actor{Type: "owner", ID: e.ownerSess.User.ID}
}

func (e *m2Env) callMCP(bearer, sessionID, origin, toolName string, args map[string]any) (*http.Response, map[string]any, string) {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	})
	req, _ := http.NewRequestWithContext(e.ctx, http.MethodPost, e.appSrv.URL+"/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("mcp request: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	_ = json.Unmarshal(raw, &decoded)
	return resp, decoded, resp.Header.Get("Mcp-Session-Id")
}

func (e *m2Env) initMCP(bearer string) string {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      0,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": "2025-03-26", "clientInfo": map[string]any{"name": "m2-test"}},
	})
	req, _ := http.NewRequestWithContext(e.ctx, http.MethodPost, e.appSrv.URL+"/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatalf("mcp initialize: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		e.t.Fatalf("mcp initialize status=%d body=%s", resp.StatusCode, string(b))
	}
	sid := resp.Header.Get("Mcp-Session-Id")
	if sid == "" {
		e.t.Fatal("missing Mcp-Session-Id")
	}
	return sid
}

func mcpResultMap(t *testing.T, decoded map[string]any) (bool, map[string]any) {
	t.Helper()
	res, ok := decoded["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in RPC response: %+v", decoded)
	}
	isErr, _ := res["isError"].(bool)
	sc, _ := res["structuredContent"].(map[string]any)
	return isErr, sc
}

func TestM2_LifecycleZeroPollutionToggleAndArchiveFreeze(t *testing.T) {
	e := newM2Env(t)
	sp := e.defSpace

	// L0 pure node exists before lifecycle is enabled.
	pure, err := e.nodeSvc.CreateNode(e.ctx, sp.ID, workspace.CreateNodeRequest{Title: "Pure L0", ContentMD: "# Hello\n"}, e.ownerActor())
	if err != nil {
		t.Fatalf("create pure node: %v", err)
	}

	// Default disabled -> calling lifecycle API returns ERR_SPACE_MODULE_DISABLED.
	if _, err := e.lcSvc.ListItems(e.ctx, sp.ID, lifecycle.ListItemsQuery{View: "pool"}); err == nil {
		t.Fatal("expected module disabled error")
	} else if ae, ok := errs.AsAppError(err); !ok || ae.Code != errs.ErrSpaceModuleDisabled {
		t.Fatalf("expected ERR_SPACE_MODULE_DISABLED, got %v", err)
	}

	// Enable lifecycle -> seeds 3 neutral default ItemTypes automatically.
	cfg := e.enableLifecycle(sp.ID)
	if len(cfg.ItemTypes) != 3 {
		t.Fatalf("expected 3 seeded default item types, got %d", len(cfg.ItemTypes))
	}

	// Pure node still has zero lifecycle row.
	if _, err := e.lcSvc.GetNodeLifecycle(e.ctx, sp.ID, pure.ID); err == nil {
		t.Fatal("expected pure node to remain unenrolled")
	}

	// Capture new idea into pool -> creates L0 node + NodeLifecycle atomically.
	capNode, capLC, err := e.lcSvc.Capture(e.ctx, sp.ID, lifecycle.CaptureRequest{
		Title: "Raw Idea", Body: "quick spark", Target: dl.StatusPool, EntryPresentation: dl.PresentationCard,
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("capture idea: %v", err)
	}
	if capLC.Status != dl.StatusPool || capLC.EntryPresentation != dl.PresentationCard {
		t.Fatalf("unexpected capture state: %+v", capLC)
	}

	// Disable lifecycle -> data preserved; pure L0 tree unaffected.
	off := false
	if _, err := e.spaceSvc.UpdateSpace(e.ctx, sp.ID, workspace.UpdateSpaceRequest{
		EnabledModules: &space.EnabledModules{Lifecycle: off},
	}, e.ownerActor()); err != nil {
		t.Fatalf("disable lifecycle: %v", err)
	}
	tree, err := e.nodeSvc.GetTree(e.ctx, sp.ID, nil, 0)
	if err != nil || len(tree.Items) != 2 {
		t.Fatalf("expected both nodes preserved in tree, got %d (err=%v)", len(tree.Items), err)
	}
	for _, it := range tree.Items {
		if it.LifecycleBadge != nil {
			t.Fatalf("expected nil LifecycleBadge when module disabled, got %+v", it.LifecycleBadge)
		}
	}

	// Re-enable -> captured item is still intact!
	e.enableLifecycle(sp.ID)
	got, err := e.lcSvc.GetNodeLifecycle(e.ctx, sp.ID, capNode.ID)
	if err != nil || got.Status != dl.StatusPool {
		t.Fatalf("expected preserved pool lifecycle after toggle, got %+v err=%v", got, err)
	}

	// Create a second active space because archiving the last active space is forbidden.
	if _, err := e.spaceSvc.CreateSpace(e.ctx, workspace.CreateSpaceRequest{Name: "Backup Space", Slug: "backup-space"}, e.ownerActor()); err != nil {
		t.Fatalf("create backup space: %v", err)
	}
	// Archive space -> read-only freeze rejects mutations.
	if _, err := e.spaceSvc.ArchiveSpace(e.ctx, sp.ID, e.ownerActor()); err != nil {
		t.Fatalf("archive space: %v", err)
	}
	if _, err := e.lcSvc.Enroll(e.ctx, sp.ID, pure.ID, lifecycle.EnrollRequest{Status: dl.StatusPool}, e.ownerActor()); err == nil {
		t.Fatal("expected ERR_SPACE_ARCHIVED_READ_ONLY on archived space")
	} else if ae, ok := errs.AsAppError(err); !ok || ae.Code != errs.ErrSpaceArchivedReadOnly {
		t.Fatalf("expected ERR_SPACE_ARCHIVED_READ_ONLY, got %v", err)
	}
}

func TestM2_LifecycleStateMachineInPlaceGrowthAndSilentAutosaveRefresh(t *testing.T) {
	e := newM2Env(t)
	sp := e.defSpace
	cfg := e.enableLifecycle(sp.ID)
	itemType := cfg.ItemTypes[0]
	stage0 := itemType.Stages[0]

	// Capture as card in Pool.
	root, lc, err := e.lcSvc.Capture(e.ctx, sp.ID, lifecycle.CaptureRequest{
		Title: "Growing Idea", Body: "seed", Target: dl.StatusPool, EntryPresentation: dl.PresentationCard,
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("capture: %v", err)
	}

	// Adding first child auto-promotes EntryPresentation card -> expanded without changing ID.
	if _, err := e.nodeSvc.CreateNode(e.ctx, sp.ID, workspace.CreateNodeRequest{
		ParentID: &root.ID, Title: "Sub-note", ContentMD: "detail",
	}, e.ownerActor()); err != nil {
		t.Fatalf("create child: %v", err)
	}
	lc, err = e.lcSvc.GetNodeLifecycle(e.ctx, sp.ID, root.ID)
	if err != nil {
		t.Fatalf("get lc: %v", err)
	}
	if lc.EntryPresentation != dl.PresentationExpanded {
		t.Fatalf("expected auto-promotion to expanded, got %s", lc.EntryPresentation)
	}

	// Pool -> Active requires item_type_id & stage_id.
	active := dl.StatusActive
	lc, err = e.lcSvc.Update(e.ctx, sp.ID, root.ID, lifecycle.UpdateLifecycleRequest{
		ExpectedLifecycleVersion: lc.LifecycleVersion,
		Status:                   &active,
		ItemTypeID:               &itemType.ID,
		StageID:                  &stage0.ID,
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("promote to active: %v", err)
	}
	verBeforeSave := lc.LifecycleVersion

	// Backdate last_reviewed_at to 10 days ago so needs_review = true.
	if _, err := e.pool.Exec(e.ctx, `
		UPDATE node_lifecycles
		SET last_reviewed_at = NOW() - INTERVAL '10 days',
		    next_review_due_at = NOW() - INTERVAL '3 days'
		WHERE node_id = $1
	`, root.ID); err != nil {
		t.Fatalf("backdate review: %v", err)
	}

	// Autosave content change triggers silent review refresh WITHOUT incrementing lifecycle_version!
	if _, err := e.nodeSvc.UpdateNodeContent(e.ctx, root.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: root.CurrentRevision,
		Title:            root.Title,
		ContentMD:        "seed updated substantially",
		ChangeSource:     "web_autosave",
	}, e.ownerActor()); err != nil {
		t.Fatalf("autosave node: %v", err)
	}
	refreshed, err := e.lcSvc.GetNodeLifecycle(e.ctx, sp.ID, root.ID)
	if err != nil {
		t.Fatalf("get refreshed lc: %v", err)
	}
	if refreshed.LifecycleVersion != verBeforeSave {
		t.Fatalf("silent autosave must NOT increment lifecycle_version: before=%d after=%d", verBeforeSave, refreshed.LifecycleVersion)
	}
	if refreshed.NeedsReview {
		t.Fatal("expected needs_review cleared by silent autosave refresh")
	}

	// Archive -> Restore (previous) preserves prior active status & stage.
	arch := dl.StatusArchived
	archived, err := e.lcSvc.Update(e.ctx, sp.ID, root.ID, lifecycle.UpdateLifecycleRequest{
		ExpectedLifecycleVersion: refreshed.LifecycleVersion,
		Status:                   &arch,
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	restored, err := e.lcSvc.RestoreFromArchive(e.ctx, sp.ID, root.ID, lifecycle.RestoreArchiveRequest{
		ExpectedLifecycleVersion: archived.LifecycleVersion,
		Mode:                     "previous",
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("restore from archive: %v", err)
	}
	if restored.Status != dl.StatusActive || restored.Stage == nil || restored.Stage.ID != stage0.ID {
		t.Fatalf("expected restored to active+stage0, got %+v", restored)
	}
}

func TestM2_LifecycleAtomicStageTypeDeletionBatchArchiveUndoAndCrossSpaceMove(t *testing.T) {
	e := newM2Env(t)
	spA := e.defSpace
	cfgA := e.enableLifecycle(spA.ID)
	typeA := cfgA.ItemTypes[0]
	stage0 := typeA.Stages[0]
	stage1 := typeA.Stages[1]

	// Second space with lifecycle enabled for cross-space move migration.
	spB, err := e.spaceSvc.CreateSpace(e.ctx, workspace.CreateSpaceRequest{Name: "Second Space", Slug: "second-space"}, e.ownerActor())
	if err != nil {
		t.Fatalf("create space B: %v", err)
	}
	cfgB := e.enableLifecycle(spB.ID)
	typeB := cfgB.ItemTypes[0]
	stageB0 := typeB.Stages[0]

	// Create 2 active items in stage0.
	n1, _, err := e.lcSvc.Capture(e.ctx, spA.ID, lifecycle.CaptureRequest{
		Title: "Item 1", Target: dl.StatusActive, ItemTypeID: &typeA.ID, StageID: &stage0.ID,
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("capture n1: %v", err)
	}
	n2, lc2, err := e.lcSvc.Capture(e.ctx, spA.ID, lifecycle.CaptureRequest{
		Title: "Item 2", Target: dl.StatusActive, ItemTypeID: &typeA.ID, StageID: &stage0.ID,
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("capture n2: %v", err)
	}

	// Atomically delete stage0 migrating references -> stage1.
	cfgA, _ = e.lcSvc.GetConfig(e.ctx, spA.ID, false)
	affected, _, err := e.lcSvc.DeleteStageAtomic(e.ctx, spA.ID, stage0.ID, lifecycle.DeleteStageRequest{
		ExpectedConfigVersion: cfgA.ConfigVersion,
		TargetStageID:         stage1.ID,
	}, e.ownerActor())
	if err != nil || affected != 2 {
		t.Fatalf("delete stage atomic: affected=%d err=%v", affected, err)
	}
	afterDel, _ := e.lcSvc.GetNodeLifecycle(e.ctx, spA.ID, n1.ID)
	if afterDel.Stage == nil || afterDel.Stage.ID != stage1.ID {
		t.Fatalf("expected n1 migrated to stage1, got %+v", afterDel.Stage)
	}

	// Mark n1 done -> batch archive done -> undo batch within 24h!
	done := dl.StatusDone
	_, err = e.lcSvc.Update(e.ctx, spA.ID, n1.ID, lifecycle.UpdateLifecycleRequest{
		ExpectedLifecycleVersion: afterDel.LifecycleVersion, Status: &done,
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("mark done: %v", err)
	}
	batchID, archCount, _, err := e.lcSvc.BatchArchiveDone(e.ctx, spA.ID, lifecycle.BatchArchiveDoneRequest{
		NodeIDs: []string{n1.ID},
	}, e.ownerActor())
	if err != nil || archCount != 1 {
		t.Fatalf("batch archive done: count=%d err=%v", archCount, err)
	}
	restoredCount, _, err := e.lcSvc.UndoBatch(e.ctx, spA.ID, batchID, e.ownerActor())
	if err != nil || restoredCount != 1 {
		t.Fatalf("undo batch: restored=%d err=%v", restoredCount, err)
	}
	postUndo, _ := e.lcSvc.GetNodeLifecycle(e.ctx, spA.ID, n1.ID)
	if postUndo.Status != dl.StatusDone {
		t.Fatalf("expected n1 back to done after undo, got %s", postUndo.Status)
	}

	// Cross-space move n2 -> spB mapping to typeB/stageB0.
	_ = lc2
	if _, err := e.nodeSvc.MoveNode(e.ctx, n2.ID, workspace.MoveNodeRequest{
		TargetSpaceID: spB.ID,
		LifecycleMigration: &workspace.LifecycleMigrationPlan{
			Strategy:         "map_to_target",
			TargetItemTypeID: typeB.ID,
			TargetStageID:    stageB0.ID,
		},
	}, e.ownerActor()); err != nil {
		t.Fatalf("cross-space move with lifecycle migration: %v", err)
	}
	movedLC, err := e.lcSvc.GetNodeLifecycle(e.ctx, spB.ID, n2.ID)
	if err != nil || movedLC.SpaceID != spB.ID || movedLC.ItemType.ID != typeB.ID || movedLC.Stage.ID != stageB0.ID {
		t.Fatalf("unexpected moved lifecycle: %+v err=%v", movedLC, err)
	}
}

func TestM2_MCPTransportSecurityScopeAntiEnumRevokeAndRateLimit(t *testing.T) {
	e := newM2Env(t)
	spAllowed := e.defSpace
	spSecret, err := e.spaceSvc.CreateSpace(e.ctx, workspace.CreateSpaceRequest{Name: "Secret Space", Slug: "secret-space"}, e.ownerActor())
	if err != nil {
		t.Fatalf("create secret space: %v", err)
	}
	secretNode, err := e.nodeSvc.CreateNode(e.ctx, spSecret.ID, workspace.CreateNodeRequest{Title: "Top Secret", ContentMD: "hidden"}, e.ownerActor())
	if err != nil {
		t.Fatalf("create secret node: %v", err)
	}

	// Owner-cookie control plane: Bearer token MUST be rejected on /api/v1/mcp/tokens.
	req, _ := http.NewRequestWithContext(e.ctx, http.MethodGet, e.appSrv.URL+"/api/v1/mcp/tokens", nil)
	req.Header.Set("Authorization", "Bearer "+e.ownerSess.RawToken)
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for bearer on owner-cookie control plane, got %d", resp.StatusCode)
	}

	// Create scoped MCP token (read+write ONLY on spAllowed).
	createdTok, err := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name: "Scoped Agent",
		SpaceScopes: []mcp.SpaceScopeGrant{
			{SpaceID: spAllowed.ID, Capabilities: []string{"read", "write"}},
		},
		RateLimitTier: "standard",
	})
	if err != nil {
		t.Fatalf("create mcp token: %v", err)
	}
	if !strings.HasPrefix(createdTok.Plaintext, "bdw_mcp_") {
		t.Fatalf("unexpected token prefix: %s", createdTok.Plaintext)
	}

	// Sandbox isolation: /mcp MUST NOT exist on :8082 sandbox listener!
	sbxReq, _ := http.NewRequestWithContext(e.ctx, http.MethodPost, e.sbxSrv.URL+"/mcp", strings.NewReader(`{}`))
	sbxResp, err := http.DefaultClient.Do(sbxReq)
	if err != nil {
		t.Fatalf("sandbox /mcp request: %v", err)
	}
	sbxResp.Body.Close()
	if sbxResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on sandbox /mcp, got %d", sbxResp.StatusCode)
	}

	// Untrusted Origin -> 403.
	badOriginResp, _, _ := e.callMCP(createdTok.Plaintext, "", "https://evil.example", "list_spaces", map[string]any{})
	if badOriginResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for untrusted Origin, got %d", badOriginResp.StatusCode)
	}

	// Initialize session & test anti-enumeration on secretNode -> MUST be ERR_NOT_FOUND.
	sid := e.initMCP(createdTok.Plaintext)
	_, decoded, _ := e.callMCP(createdTok.Plaintext, sid, "", "get_node", map[string]any{"node_id": secretNode.ID})
	isErr, sc := mcpResultMap(t, decoded)
	if !isErr {
		t.Fatalf("expected error on unauthorized space node, got %+v", sc)
	}
	errObj := sc["error"].(map[string]any)
	if errObj["code"] != string(errs.ErrNotFound) {
		t.Fatalf("anti-enumeration requires ERR_NOT_FOUND, got %v", errObj["code"])
	}

	// Unknown or expired session with a valid token MUST return 404 (MCP 2025-03-26 re-init).
	missingSidResp, _, _ := e.callMCP(createdTok.Plaintext, "mcs_nonexistent_expired", "", "list_spaces", map[string]any{})
	if missingSidResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown/expired Mcp-Session-Id, got %d", missingSidResp.StatusCode)
	}

	// Session binding: another token CANNOT reuse sid.
	otherTok, _ := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{Name: "Other Agent", SpaceScopes: []mcp.SpaceScopeGrant{{SpaceID: spAllowed.ID, Capabilities: []string{"read"}}}})
	hijackResp, _, _ := e.callMCP(otherTok.Plaintext, sid, "", "list_spaces", map[string]any{})
	if hijackResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 when reusing another token's Mcp-Session-Id, got %d", hijackResp.StatusCode)
	}

	// Live SSE disconnect on synchronous token revocation.
	sseCtx, sseCancel := context.WithCancel(e.ctx)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, e.appSrv.URL+"/mcp", nil)
	sseReq.Header.Set("Authorization", "Bearer "+createdTok.Plaintext)
	sseReq.Header.Set("Mcp-Session-Id", sid)
	sseDone := make(chan struct{})
	go func() {
		defer close(sseDone)
		r, err := http.DefaultClient.Do(sseReq)
		if err != nil {
			return
		}
		defer r.Body.Close()
		_, _ = io.ReadAll(r.Body)
	}()
	time.Sleep(100 * time.Millisecond)
	if err := e.mcpSvc.RevokeToken(e.ctx, createdTok.Token.ID); err != nil {
		t.Fatalf("revoke token: %v", err)
	}
	select {
	case <-sseDone:
	case <-time.After(1 * time.Second):
		t.Fatal("expected SSE stream to disconnect immediately after token revocation")
	}

	// Revoked token rejected immediately.
	revResp, _, _ := e.callMCP(createdTok.Plaintext, sid, "", "list_spaces", map[string]any{})
	if revResp.StatusCode != http.StatusUnauthorized && revResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 401/403 after revoke, got %d", revResp.StatusCode)
	}

	// Restricted-tier rate limit: write bucket is 15/min; 16th write returns ERR_RATE_LIMITED with retry_after_ms.
	rlTok, err := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name:          "RateLimited Agent",
		SpaceScopes:   []mcp.SpaceScopeGrant{{SpaceID: spAllowed.ID, Capabilities: []string{"read", "write"}}},
		RateLimitTier: "restricted",
	})
	if err != nil {
		t.Fatalf("create rate-limited token: %v", err)
	}
	rlSID := e.initMCP(rlTok.Plaintext)
	rateLimited := false
	for i := 0; i < 17; i++ {
		_, rlDec, _ := e.callMCP(rlTok.Plaintext, rlSID, "", "create_node", map[string]any{
			"space_id":         spAllowed.ID,
			"title":            fmt.Sprintf("RL Node %d", i),
			"content_markdown": "body",
		})
		isErr, sc := mcpResultMap(t, rlDec)
		if isErr {
			eo, _ := sc["error"].(map[string]any)
			if eo["code"] == string(errs.ErrRateLimited) {
				if details, ok := eo["details"].(map[string]any); !ok || details["retry_after_ms"] == nil {
					t.Fatalf("expected retry_after_ms in ERR_RATE_LIMITED details, got %+v", eo)
				}
				rateLimited = true
				break
			}
			t.Fatalf("unexpected error before rate limit at i=%d: %+v", i, eo)
		}
	}
	if !rateLimited {
		t.Fatal("expected restricted-tier token to hit ERR_RATE_LIMITED on write burst")
	}
}

func TestM2_MCPPatchNodeASTPeriodicAppendConcurrencyArtifactAndProposals(t *testing.T) {
	e := newM2Env(t)
	sp := e.defSpace
	// Strict private (L4) requires human approval for MCP writes by default;
	// switch to standard (L3) for the direct-write assertions below.
	sp, err := e.spaceSvc.UpdateEgressPolicy(e.ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion: sp.PolicyVersion,
		PolicyPreset:          space.PresetStandard,
		EgressPolicy:          space.DefaultPolicy(space.PresetStandard),
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("set standard policy: %v", err)
	}
	tok, err := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name:        "Writer Agent",
		SpaceScopes: []mcp.SpaceScopeGrant{{SpaceID: sp.ID, Capabilities: []string{"read", "write"}}},
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	sid := e.initMCP(tok.Plaintext)

	// Create Markdown doc containing a fenced code block with a fake heading.
	doc, err := e.nodeSvc.CreateNode(e.ctx, sp.ID, workspace.CreateNodeRequest{
		Title:     "Patch Doc",
		ContentMD: "# Title\n\n```md\n## Summary\nfake inside code\n```\n\n## Summary\nold text\n",
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("create doc: %v", err)
	}

	// Direct patch_node targets the REAL AST heading, skipping code fence!
	_, patchDec, _ := e.callMCP(tok.Plaintext, sid, "", "patch_node", map[string]any{
		"node_id":           doc.ID,
		"expected_revision": doc.CurrentRevision,
		"idempotency_key":   "idem-patch-1",
		"summary":           "Update real summary section",
		"operations": []map[string]any{
			{
				"op":              "replace_section",
				"target":          map[string]any{"mode": "heading", "heading_anchor": "summary"},
				"include_heading": true,
				"content":         "## Summary\nnew real text\n",
			},
		},
	})
	isErr, patchSC := mcpResultMap(t, patchDec)
	if isErr {
		t.Fatalf("patch_node failed: %+v", patchSC)
	}
	patchedDoc, _ := e.nodeSvc.GetNode(e.ctx, doc.ID)
	if !strings.Contains(*patchedDoc.ContentMD, "fake inside code") || !strings.Contains(*patchedDoc.ContentMD, "new real text") {
		t.Fatalf("AST patch corrupted code fence or missed real heading:\n%s", *patchedDoc.ContentMD)
	}

	// Idempotency replay returns same result without bumping revision.
	_, replayDec, _ := e.callMCP(tok.Plaintext, sid, "", "patch_node", map[string]any{
		"node_id":           doc.ID,
		"expected_revision": doc.CurrentRevision,
		"idempotency_key":   "idem-patch-1",
		"summary":           "Update real summary section",
		"operations": []map[string]any{
			{
				"op":              "replace_section",
				"target":          map[string]any{"mode": "heading", "heading_anchor": "summary"},
				"include_heading": true,
				"content":         "## Summary\nnew real text\n",
			},
		},
	})
	_, replaySC := mcpResultMap(t, replayDec)
	if replaySC["idempotent_replay"] != true {
		t.Fatalf("expected idempotent_replay=true, got %+v", replaySC)
	}

	// Concurrent periodic_append for same period_key produces EXACTLY 1 node!
	var wg sync.WaitGroup
	nodeIDs := make([]string, 5)
	errsOut := make([]string, 5)
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, dec, _ := e.callMCP(tok.Plaintext, sid, "", "periodic_append", map[string]any{
				"space_id":                  sp.ID,
				"period_key":                "2026-12-25",
				"title_template":            "Daily 2026-12-25",
				"target_heading":            "## Logs",
				"create_heading_if_missing": true,
				"entry_markdown":            fmt.Sprintf("- concurrent entry %d", idx),
				"dedupe_key":                fmt.Sprintf("dk-%d", idx),
			})
			isErr, sc := mcpResultMap(t, dec)
			if isErr {
				errsOut[idx] = fmt.Sprintf("%+v", sc)
				return
			}
			if nid, ok := sc["node_id"].(string); ok {
				nodeIDs[idx] = nid
			}
		}(i)
	}
	wg.Wait()
	for i := 0; i < len(nodeIDs); i++ {
		if nodeIDs[i] == "" || nodeIDs[i] != nodeIDs[0] {
			t.Fatalf("concurrent periodic_append mismatch: nodeIDs=%v errs=%v", nodeIDs, errsOut)
		}
	}
	// Verify zero HTML comment pollution in node markdown.
	dailyDoc, _ := e.nodeSvc.GetNode(e.ctx, nodeIDs[0])
	if strings.Contains(*dailyDoc.ContentMD, "<!--") {
		t.Fatalf("periodic_append leaked HTML comment into markdown:\n%s", *dailyDoc.ContentMD)
	}

	// Verify periodic_append heading_level: explicit H2 sibling, default H3, invalid level rejection.
	_, h2Dec, _ := e.callMCP(tok.Plaintext, sid, "", "periodic_append", map[string]any{
		"node_id":        dailyDoc.ID,
		"entry_heading":  "Sibling Section",
		"heading_level":  2,
		"entry_markdown": "H2 body",
	})
	if h2Err, h2SC := mcpResultMap(t, h2Dec); h2Err {
		t.Fatalf("periodic_append heading_level=2 failed: %+v", h2SC)
	}
	_, h3Dec, _ := e.callMCP(tok.Plaintext, sid, "", "periodic_append", map[string]any{
		"node_id":        dailyDoc.ID,
		"entry_heading":  "Default Subheading",
		"entry_markdown": "H3 body",
	})
	if h3Err, h3SC := mcpResultMap(t, h3Dec); h3Err {
		t.Fatalf("periodic_append default heading_level failed: %+v", h3SC)
	}
	dailyDoc, _ = e.nodeSvc.GetNode(e.ctx, dailyDoc.ID)
	if !strings.Contains(*dailyDoc.ContentMD, "\n## Sibling Section\n\nH2 body") || strings.Contains(*dailyDoc.ContentMD, "### Sibling Section") {
		t.Fatalf("expected H2 sibling section in dailyDoc:\n%s", *dailyDoc.ContentMD)
	}
	if !strings.Contains(*dailyDoc.ContentMD, "\n### Default Subheading\n\nH3 body") {
		t.Fatalf("expected default H3 subheading in dailyDoc:\n%s", *dailyDoc.ContentMD)
	}
	_, badDec, _ := e.callMCP(tok.Plaintext, sid, "", "periodic_append", map[string]any{
		"node_id":        dailyDoc.ID,
		"entry_heading":  "Invalid",
		"heading_level":  7,
		"entry_markdown": "bad",
	})
	badIsErr, badSC := mcpResultMap(t, badDec)
	badErrObj, _ := badSC["error"].(map[string]any)
	if !badIsErr || badErrObj["code"] != "ERR_VALIDATION_FAILED" {
		t.Fatalf("expected ERR_VALIDATION_FAILED for heading_level=7, got isErr=%v sc=%+v", badIsErr, badSC)
	}

	// publish_html_artifact creates offline-strict bundle.
	_, artDec, _ := e.callMCP(tok.Plaintext, sid, "", "publish_html_artifact", map[string]any{
		"space_id":    sp.ID,
		"title":       "Agent Report",
		"entry_path":  "index.html",
		"csp_profile": "strict_offline",
		"files": []map[string]any{
			{"path": "index.html", "content": "<!doctype html><html><body><h1>OK</h1></body></html>"},
		},
	})
	artErr, artSC := mcpResultMap(t, artDec)
	if artErr || artSC["csp_profile"] != "strict_offline" {
		t.Fatalf("publish_html_artifact failed: isErr=%v sc=%+v", artErr, artSC)
	}

	// Proposal mode: turn on require_approval_for_mcp_writes -> patch creates proposal -> owner approves!
	reqApp := true
	if _, err := e.spaceSvc.UpdateEgressPolicy(e.ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion: sp.PolicyVersion,
		EgressPolicy:          space.EgressPolicy{RequireApprovalForMCPWrites: reqApp},
	}, e.ownerActor()); err != nil {
		t.Fatalf("update egress policy: %v", err)
	}
	cur, _ := e.nodeSvc.GetNode(e.ctx, doc.ID)
	_, propDec, _ := e.callMCP(tok.Plaintext, sid, "", "patch_node", map[string]any{
		"node_id":           doc.ID,
		"expected_revision": cur.CurrentRevision,
		"summary":           "Proposed tweak",
		"operations": []map[string]any{
			{
				"op":              "replace_section",
				"target":          map[string]any{"mode": "heading", "heading_anchor": "summary"},
				"include_heading": true,
				"content":         "## Summary\napproved proposal text\n",
			},
		},
	})
	pErr, pSC := mcpResultMap(t, propDec)
	if pErr || pSC["write_mode"] != "proposal_pending" {
		t.Fatalf("expected proposal_pending, got isErr=%v sc=%+v", pErr, pSC)
	}
	propID := pSC["proposal_id"].(string)
	approved, err := e.mcpSvc.ApproveProposal(e.ctx, propID, cur.CurrentRevision, e.ownerActor())
	if err != nil {
		t.Fatalf("approve proposal: %v", err)
	}
	if !strings.Contains(*approved.ContentMD, "approved proposal text") {
		t.Fatalf("expected approved text in node, got:\n%s", *approved.ContentMD)
	}

	// Verify SyncMarkdownDerivedTx indexed both periodic_append and ApproveProposal writes.
	for _, needle := range []string{"concurrent entry", "approved proposal text"} {
		_, srDec, _ := e.callMCP(tok.Plaintext, sid, "", "search_nodes", map[string]any{
			"space_id": sp.ID,
			"query":    needle,
		})
		sErr, sSC := mcpResultMap(t, srDec)
		if sErr {
			t.Fatalf("search_nodes(%q) failed: %+v", needle, sSC)
		}
		items, _ := sSC["items"].([]any)
		if len(items) == 0 {
			t.Fatalf("expected search_nodes(%q) to return indexed hit after SyncMarkdownDerivedTx", needle)
		}
	}
}

func TestM2_AgentInboxContiguousFoldingInlineCommentsAndSafeRevert(t *testing.T) {
	e := newM2Env(t)
	sp := e.defSpace
	// Switch to standard (L3) so direct MCP writes proceed without proposal gate.
	sp, err := e.spaceSvc.UpdateEgressPolicy(e.ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion: sp.PolicyVersion,
		PolicyPreset:          space.PresetStandard,
		EgressPolicy:          space.DefaultPolicy(space.PresetStandard),
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("set standard policy: %v", err)
	}
	tok, _ := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name:        "Inbox Agent",
		SpaceScopes: []mcp.SpaceScopeGrant{{SpaceID: sp.ID, Capabilities: []string{"read", "write"}}},
	})
	sid := e.initMCP(tok.Plaintext)

	doc, _ := e.nodeSvc.CreateNode(e.ctx, sp.ID, workspace.CreateNodeRequest{
		Title: "Collab Doc", ContentMD: "# Collab\n\n## Alpha\nv0\n",
	}, e.ownerActor())

	// Agent edits -> r2
	_, d1, _ := e.callMCP(tok.Plaintext, sid, "", "patch_node", map[string]any{
		"node_id": doc.ID, "expected_revision": 1, "summary": "Agent edit 1",
		"operations": []map[string]any{
			{"op": "replace_section", "target": map[string]any{"mode": "heading", "heading_anchor": "alpha"}, "include_heading": true, "content": "## Alpha\nv1-agent\n"},
		},
	})
	if isErr, sc := mcpResultMap(t, d1); isErr {
		t.Fatalf("agent edit 1 failed: %+v", sc)
	}
	// Owner edits in between -> r3 (breaks contiguous folding!)
	if _, err := e.nodeSvc.UpdateNodeContent(e.ctx, doc.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: 2, Title: doc.Title, ContentMD: "# Collab\n\n## Alpha\nv2-owner\n", ChangeSource: "web_manual",
	}, e.ownerActor()); err != nil {
		t.Fatalf("owner edit failed: %v", err)
	}
	// Agent edits again -> r4
	_, d2, _ := e.callMCP(tok.Plaintext, sid, "", "patch_node", map[string]any{
		"node_id": doc.ID, "expected_revision": 3, "summary": "Agent edit 2",
		"operations": []map[string]any{
			{"op": "replace_section", "target": map[string]any{"mode": "heading", "heading_anchor": "alpha"}, "include_heading": true, "content": "## Alpha\nv3-agent\n"},
		},
	})
	if isErr, sc := mcpResultMap(t, d2); isErr {
		t.Fatalf("agent edit 2 failed: %+v", sc)
	}

	inbox, err := e.mcpSvc.ListInbox(e.ctx, sp.ID, "", "", 50)
	if err != nil {
		t.Fatalf("list inbox: %v", err)
	}
	// Because owner edited at r3 (r1->r2, owner r3, r3->r4), the 2 agent activities MUST stay in 2 separate groups!
	if len(inbox.Groups) != 2 {
		t.Fatalf("expected 2 non-folded groups due to owner intervening edit, got %d", len(inbox.Groups))
	}

	// Create inline comment anchored to heading_section and resolve via AcceptActivity.
	actID := inbox.Groups[0].Items[0].ID
	cmt, err := e.mcpSvc.CreateComment(e.ctx, doc.ID, mcp.CreateCommentRequest{
		LinkedActivityID: &actID,
		AnchorRevision:   4,
		AnchorType:       "heading_section",
		AnchorPayload:    json.RawMessage(`{"heading_slug":"alpha"}`),
		BodyMarkdown:     "Looks great, ship it.",
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("create comment: %v", err)
	}
	if err := e.mcpSvc.AcceptActivity(e.ctx, actID); err != nil {
		t.Fatalf("accept activity: %v", err)
	}
	comments, _ := e.mcpSvc.ListComments(e.ctx, doc.ID)
	if len(comments) != 1 || comments[0].ID != cmt.ID || comments[0].Status != "resolved" {
		t.Fatalf("expected linked comment resolved on accept, got %+v", comments)
	}

	// Non-destructive revert to r1 creates r5 preserving history.
	revDoc, err := e.nodeSvc.RevertNode(e.ctx, doc.ID, workspace.RevertNodeRequest{ExpectedRevision: 4, TargetRevision: 1}, e.ownerActor())
	if err != nil || revDoc.CurrentRevision != 5 || !strings.Contains(*revDoc.ContentMD, "v0") {
		t.Fatalf("expected revert to create r5 with v0, got rev=%d err=%v", revDoc.CurrentRevision, err)
	}
}

func TestM2_MCPSpaceAdminCapabilityGroup(t *testing.T) {
	e := newM2Env(t)
	existingSpace := e.defSpace

	// Token WITHOUT global space_admin cannot create a new space.
	limitedTok, err := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name:        "Limited Agent",
		SpaceScopes: []mcp.SpaceScopeGrant{{SpaceID: existingSpace.ID, Capabilities: []string{"read", "write"}}},
	})
	if err != nil {
		t.Fatalf("create limited token: %v", err)
	}
	limitedSID := e.initMCP(limitedTok.Plaintext)
	_, denDec, _ := e.callMCP(limitedTok.Plaintext, limitedSID, "", "create_space", map[string]any{
		"name": "Unauthorized Space",
		"slug": "unauth-space",
	})
	if isErr, sc := mcpResultMap(t, denDec); !isErr {
		t.Fatalf("expected create_space denied without global space_admin, got %+v", sc)
	}

	// Token WITH global space_admin creates a strict_private space, auto-gains access to it,
	// updates & archives it, and remains blocked from existing ungranted spaces.
	adminTok, err := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name:               "Space Admin Agent",
		GlobalCapabilities: []string{"space_admin"},
	})
	if err != nil {
		t.Fatalf("create space_admin token: %v", err)
	}
	adminSID := e.initMCP(adminTok.Plaintext)

	// Cannot update ungranted existing space (anti-enumeration returns ERR_NOT_FOUND).
	_, ungrDec, _ := e.callMCP(adminTok.Plaintext, adminSID, "", "update_space", map[string]any{
		"space_id": existingSpace.ID,
		"name":     "Should Fail",
	})
	if isErr, sc := mcpResultMap(t, ungrDec); !isErr {
		t.Fatalf("expected update_space blocked on ungranted space, got %+v", sc)
	}

	// Create new space via MCP -> forced strict_private + auto-granted read/write/space_admin/lifecycle.
	_, crDec, _ := e.callMCP(adminTok.Plaintext, adminSID, "", "create_space", map[string]any{
		"name":             "MCP Workspace",
		"slug":             "mcp-workspace",
		"description":      "Created by agent",
		"enable_lifecycle": true,
	})
	crErr, crSC := mcpResultMap(t, crDec)
	if crErr {
		t.Fatalf("create_space failed: %+v", crSC)
	}
	if crSC["policy_preset"] != string(space.PresetStrictPrivate) {
		t.Fatalf("expected strict_private preset, got %+v", crSC["policy_preset"])
	}
	newSpaceID := crSC["space_id"].(string)

	// Immediately update metadata via update_space (cache evicted on create_space!).
	_, upDec, _ := e.callMCP(adminTok.Plaintext, adminSID, "", "update_space", map[string]any{
		"space_id":    newSpaceID,
		"name":        "MCP Workspace Renamed",
		"description": "Updated by agent",
	})
	if isErr, sc := mcpResultMap(t, upDec); isErr || sc["name"] != "MCP Workspace Renamed" {
		t.Fatalf("update_space failed: isErr=%v sc=%+v", isErr, sc)
	}

	// Archive and unarchive via archive_space.
	_, arDec, _ := e.callMCP(adminTok.Plaintext, adminSID, "", "archive_space", map[string]any{
		"space_id": newSpaceID,
		"archived": true,
	})
	if isErr, sc := mcpResultMap(t, arDec); isErr || sc["status"] != string(space.StatusArchived) {
		t.Fatalf("archive_space(true) failed: isErr=%v sc=%+v", isErr, sc)
	}
	_, unDec, _ := e.callMCP(adminTok.Plaintext, adminSID, "", "archive_space", map[string]any{
		"space_id": newSpaceID,
		"archived": false,
	})
	if isErr, sc := mcpResultMap(t, unDec); isErr || sc["status"] != string(space.StatusActive) {
		t.Fatalf("archive_space(false) failed: isErr=%v sc=%+v", isErr, sc)
	}
}

func TestM2_MCPAgentProfileAndAvatar(t *testing.T) {
	e := newM2Env(t)
	sp := e.defSpace
	tok, err := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name:        "Design Bot",
		SpaceScopes: []mcp.SpaceScopeGrant{{SpaceID: sp.ID, Capabilities: []string{"read", "write"}}},
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	sid := e.initMCP(tok.Plaintext)

	// 1. Reject reserved name & SVG avatar.
	_, resDec, _ := e.callMCP(tok.Plaintext, sid, "", "update_agent_profile", map[string]any{"display_name": "Owner"})
	if isErr, _ := mcpResultMap(t, resDec); !isErr {
		t.Fatalf("expected reserved name rejection")
	}
	_, svgDec, _ := e.callMCP(tok.Plaintext, sid, "", "update_agent_profile", map[string]any{
		"avatar_base64": "data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=",
	})
	if isErr, _ := mcpResultMap(t, svgDec); !isErr {
		t.Fatalf("expected SVG avatar rejection")
	}

	// 2. Update display name, color token, and valid PNG avatar via MCP.
	png1x1 := "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	_, okDec, _ := e.callMCP(tok.Plaintext, sid, "", "update_agent_profile", map[string]any{
		"display_name":       "Architect Agent",
		"avatar_color_token": "purple",
		"avatar_base64":      png1x1,
	})
	isErr, sc := mcpResultMap(t, okDec)
	if isErr {
		t.Fatalf("update_agent_profile failed: %+v", sc)
	}
	profMap := sc["agent_profile"].(map[string]any)
	avatarURL, _ := profMap["avatar_url"].(string)
	if profMap["display_name"] != "Architect Agent" || profMap["avatar_kind"] != "image" || avatarURL == "" {
		t.Fatalf("unexpected agent_profile: %+v", profMap)
	}

	// 3. Create node via MCP so Inbox and Revisions carry the AgentProfile.
	_, nodeDec, _ := e.callMCP(tok.Plaintext, sid, "", "create_node", map[string]any{
		"space_id":         sp.ID,
		"title":            "Profile Node",
		"content_markdown": "hello agent",
	})
	nErr, nSC := mcpResultMap(t, nodeDec)
	if nErr {
		t.Fatalf("create_node failed: %+v", nSC)
	}
	nodeID := nSC["node_id"].(string)

	inbox, err := e.mcpSvc.ListInbox(e.ctx, sp.ID, "", "", 20)
	if err != nil {
		t.Fatalf("ListInbox: %v", err)
	}
	if p, ok := inbox.AgentProfiles[tok.Token.ID]; !ok || p.DisplayName != "Architect Agent" || p.AvatarURL != avatarURL {
		t.Fatalf("expected inbox agent_profiles populated, got %+v", inbox.AgentProfiles)
	}
	revs, err := e.nodeSvc.ListRevisions(e.ctx, nodeID)
	if err != nil || len(revs) == 0 || revs[0].AuthorProfile == nil || revs[0].AuthorProfile.DisplayName != "Architect Agent" {
		t.Fatalf("expected revision author_profile populated, got %+v err=%v", revs, err)
	}

	// 4. Verify RotateToken preserves profile.
	rot, err := e.mcpSvc.RotateToken(e.ctx, tok.Token.ID, mcp.RotateTokenRequest{GracePeriodHours: 24})
	if err != nil {
		t.Fatalf("RotateToken: %v", err)
	}
	if rot.Token.AgentProfile.DisplayName != "Architect Agent" || rot.Token.AgentProfile.AvatarKind != "image" {
		t.Fatalf("expected rotated token to preserve profile, got %+v", rot.Token.AgentProfile)
	}

	// 5. Verify avatar HTTP response headers via Owner cookie.
	req, _ := http.NewRequest(http.MethodGet, e.appSrv.URL+avatarURL, nil)
	req.AddCookie(&http.Cookie{Name: "budde_session", Value: e.ownerSess.RawToken})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("fetch avatar: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected avatar response: status=%d ct=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
		t.Fatalf("missing security headers on avatar: nosniff=%q csp=%q", resp.Header.Get("X-Content-Type-Options"), resp.Header.Get("Content-Security-Policy"))
	}

	// 6. Owner locks profile -> MCP self-update denied with ERR_TOKEN_SCOPE_DENIED, Owner update still allowed.
	locked := true
	if _, err := e.mcpSvc.UpdateTokenProfile(e.ctx, tok.Token.ID, mcp.UpdateAgentProfileRequest{ProfileLocked: &locked}, true); err != nil {
		t.Fatalf("owner lock: %v", err)
	}
	_, lockDec, _ := e.callMCP(tok.Plaintext, sid, "", "update_agent_profile", map[string]any{"display_name": "Bypass"})
	if lErr, lSC := mcpResultMap(t, lockDec); !lErr || lSC["error"].(map[string]any)["code"] != "ERR_TOKEN_SCOPE_DENIED" {
		t.Fatalf("expected ERR_TOKEN_SCOPE_DENIED when locked, got isErr=%v sc=%+v", lErr, lSC)
	}
	newName := "Owner Override"
	ov, err := e.mcpSvc.UpdateTokenProfile(e.ctx, tok.Token.ID, mcp.UpdateAgentProfileRequest{DisplayName: &newName}, true)
	if err != nil || ov.AgentProfile.DisplayName != "Owner Override" {
		t.Fatalf("owner override failed: %v %+v", err, ov.AgentProfile)
	}
}

func TestM2_MCPOAuth21AndQuoteComments(t *testing.T) {
	e := newM2Env(t)

	// 1. Unauthenticated /mcp returns 401 with RFC 9728 WWW-Authenticate resource_metadata.
	unauthResp, err := http.Post(e.appSrv.URL+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`))
	if err != nil {
		t.Fatalf("unauth mcp: %v", err)
	}
	unauthResp.Body.Close()
	wwwAuth := unauthResp.Header.Get("WWW-Authenticate")
	if unauthResp.StatusCode != http.StatusUnauthorized || !strings.Contains(wwwAuth, ".well-known/oauth-protected-resource") {
		t.Fatalf("expected 401 + resource_metadata WWW-Authenticate, got status=%d hdr=%q", unauthResp.StatusCode, wwwAuth)
	}

	// 2. Protected resource & authorization server discovery documents.
	for _, p := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"} {
		r, err := http.Get(e.appSrv.URL + p)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("discovery %s failed: err=%v status=%v", p, err, r)
		}
		r.Body.Close()
	}

	// 3. Dynamic Client Registration (RFC 7591).
	regResp, err := http.Post(e.appSrv.URL+"/oauth/register", "application/json", strings.NewReader(`{
		"client_name": "Codex CLI Test",
		"redirect_uris": ["http://127.0.0.1/callback"]
	}`))
	if err != nil || regResp.StatusCode != http.StatusCreated {
		t.Fatalf("DCR failed: err=%v resp=%+v", err, regResp)
	}
	var reg mcp.OAuthClientSummary
	_ = json.NewDecoder(regResp.Body).Decode(&reg)
	regResp.Body.Close()
	if reg.ClientID == "" {
		t.Fatalf("empty client_id from DCR")
	}

	// 4. Approve via Owner cookie + CSRF (dynamic loopback port per RFC 8252).
	verifier := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	redirectURI := "http://127.0.0.1:54321/callback"
	decBody, _ := json.Marshal(map[string]any{
		"approve":               true,
		"client_id":             reg.ClientID,
		"redirect_uri":          redirectURI,
		"state":                 "xyz-state",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
		"resource":              e.appSrv.URL + "/mcp",
		"token_name":            "Codex OAuth",
		"space_scopes":          []mcp.SpaceScopeGrant{{SpaceID: e.defSpace.ID, Capabilities: []string{"read", "write"}}},
		"rate_limit_tier":       "standard",
	})
	decReq, _ := http.NewRequest(http.MethodPost, e.appSrv.URL+"/api/v1/oauth/authorize/decision", bytes.NewReader(decBody))
	decReq.Header.Set("Content-Type", "application/json")
	decReq.Header.Set("X-Budde-CSRF", e.ownerSess.CSRFToken)
	decReq.AddCookie(&http.Cookie{Name: "budde_session", Value: e.ownerSess.RawToken})
	decResp, err := http.DefaultClient.Do(decReq)
	if err != nil || decResp.StatusCode != http.StatusOK {
		t.Fatalf("authorize decision failed: err=%v resp=%+v", err, decResp)
	}
	var decJSON struct {
		RedirectURL string `json:"redirect_url"`
	}
	_ = json.NewDecoder(decResp.Body).Decode(&decJSON)
	decResp.Body.Close()
	parsedRedir, err := url.Parse(decJSON.RedirectURL)
	if err != nil || parsedRedir.Query().Get("state") != "xyz-state" || parsedRedir.Query().Get("code") == "" {
		t.Fatalf("unexpected redirect_url: %q", decJSON.RedirectURL)
	}
	authCode := parsedRedir.Query().Get("code")

	// 5. Exchange code + PKCE verifier via /oauth/token (form-encoded).
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {authCode},
		"client_id":     {reg.ClientID},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
		"resource":      {e.appSrv.URL + "/mcp"},
	}
	tokResp, err := http.PostForm(e.appSrv.URL+"/oauth/token", form)
	if err != nil || tokResp.StatusCode != http.StatusOK {
		t.Fatalf("token exchange failed: err=%v resp=%+v", err, tokResp)
	}
	var oauthTok mcp.OAuthTokenResponse
	_ = json.NewDecoder(tokResp.Body).Decode(&oauthTok)
	tokResp.Body.Close()
	if oauthTok.AccessToken == "" || oauthTok.RefreshToken == "" {
		t.Fatalf("missing access/refresh token: %+v", oauthTok)
	}

	// 6. Use OAuth Bearer token against /mcp.
	sid := e.initMCP(oauthTok.AccessToken)
	if sid == "" {
		t.Fatal("failed to initialize MCP session with OAuth access token")
	}

	// 7. Refresh token rotation works, and replaying old refresh token revokes the family.
	refForm := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {oauthTok.RefreshToken},
		"client_id":     {reg.ClientID},
	}
	refResp, err := http.PostForm(e.appSrv.URL+"/oauth/token", refForm)
	if err != nil || refResp.StatusCode != http.StatusOK {
		t.Fatalf("refresh failed: err=%v resp=%+v", err, refResp)
	}
	var rotated mcp.OAuthTokenResponse
	_ = json.NewDecoder(refResp.Body).Decode(&rotated)
	refResp.Body.Close()
	if rotated.AccessToken == "" || rotated.RefreshToken == oauthTok.RefreshToken {
		t.Fatalf("expected rotated tokens, got %+v", rotated)
	}
	replayResp, err := http.PostForm(e.appSrv.URL+"/oauth/token", refForm)
	if err != nil || replayResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected replay rejection 400, got err=%v resp=%+v", err, replayResp)
	}
	replayResp.Body.Close()

	// 8. Verify text_quote inline comment persists cleanly.
	doc, err := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{
		Title:     "Quote Comment Doc",
		ContentMD: "这是用于测试划线批注的一段正文内容。",
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("create doc: %v", err)
	}
	cmt, err := e.mcpSvc.CreateComment(e.ctx, doc.ID, mcp.CreateCommentRequest{
		AnchorRevision: doc.CurrentRevision,
		AnchorType:     "text_quote",
		AnchorPayload:  json.RawMessage(`{"quote":"划线批注","prefix":"测试","suffix":"的一段"}`),
		BodyMarkdown:   "请补充这里的设计细节",
	}, e.ownerActor())
	if err != nil || cmt.AnchorType != "text_quote" {
		t.Fatalf("expected text_quote comment created, got err=%v cmt=%+v", err, cmt)
	}
}

func TestM2_ProposalRebaseAndConflictMerge(t *testing.T) {
	e := newM2Env(t)
	sp := e.defSpace
	sp, err := e.spaceSvc.UpdateEgressPolicy(e.ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion: sp.PolicyVersion,
		PolicyPreset:          space.PresetStrictPrivate,
		EgressPolicy:          space.EgressPolicy{RequireApprovalForMCPWrites: true},
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("enable proposal gate: %v", err)
	}
	tok, err := e.mcpSvc.CreateToken(e.ctx, mcp.CreateTokenRequest{
		Name:        "Rebase Agent",
		SpaceScopes: []mcp.SpaceScopeGrant{{SpaceID: sp.ID, Capabilities: []string{"read", "write"}}},
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}
	sid := e.initMCP(tok.Plaintext)

	doc, err := e.nodeSvc.CreateNode(e.ctx, sp.ID, workspace.CreateNodeRequest{
		Title:     "Multi-Proposal Doc",
		ContentMD: "# Spec\n\n## Section A\nalpha-0\n\n## Section B\nbeta-0\n\n## Section C\ngamma-0\n",
	}, e.ownerActor())
	if err != nil {
		t.Fatalf("create doc: %v", err)
	}

	submitPatch := func(summary, anchor, heading, body string, expRev int) string {
		t.Helper()
		_, dec, _ := e.callMCP(tok.Plaintext, sid, "", "patch_node", map[string]any{
			"node_id":           doc.ID,
			"expected_revision": expRev,
			"summary":           summary,
			"operations": []map[string]any{
				{
					"op":              "replace_section",
					"target":          map[string]any{"mode": "heading", "heading_anchor": anchor},
					"include_heading": true,
					"content":         heading + "\n" + body + "\n",
				},
			},
		})
		isErr, sc := mcpResultMap(t, dec)
		if isErr || sc["write_mode"] != "proposal_pending" {
			t.Fatalf("expected proposal_pending for %s, got isErr=%v sc=%+v", summary, isErr, sc)
		}
		return sc["proposal_id"].(string)
	}

	// Submit two disjoint proposals against r1.
	prop1 := submitPatch("Update A", "section-a", "## Section A", "alpha-1", 1)
	prop2 := submitPatch("Update B", "section-b", "## Section B", "beta-1", 1)

	// Approve prop2 FIRST (r1 -> r2), simulating top-to-bottom inbox click order.
	if _, err := e.mcpSvc.ApproveProposalWithStrategy(e.ctx, prop2, 1, "strict", e.ownerActor()); err != nil {
		t.Fatalf("approve prop2 strict: %v", err)
	}

	inbox, err := e.mcpSvc.ListInbox(e.ctx, sp.ID, "", "", 50)
	if err != nil {
		t.Fatalf("list inbox: %v", err)
	}
	var foundProp1 *mcp.ProposalDTO
	for i := range inbox.PendingProposals {
		if inbox.PendingProposals[i].ID == prop1 {
			foundProp1 = &inbox.PendingProposals[i]
		}
	}
	if foundProp1 == nil || foundProp1.CurrentRevision != 2 || foundProp1.MergeStatus != "can_rebase" {
		t.Fatalf("expected prop1 can_rebase r1->r2, got %+v", foundProp1)
	}

	preview, err := e.mcpSvc.PreviewProposal(e.ctx, prop1)
	if err != nil {
		t.Fatalf("preview prop1: %v", err)
	}
	if preview.MergeStatus != "can_rebase" || !strings.Contains(preview.ProposalDiff, "alpha-1") || strings.Contains(preview.ProposalDiff, "beta-1") {
		t.Fatalf("unexpected prop1 proposal diff preview: %+v", preview)
	}
	if !strings.Contains(preview.ApplyDiff, "alpha-1") {
		t.Fatalf("expected apply_diff to include alpha-1, got: %s", preview.ApplyDiff)
	}

	// strict strategy must still reject drifted base_revision.
	if _, err := e.mcpSvc.ApproveProposalWithStrategy(e.ctx, prop1, 1, "strict", e.ownerActor()); err == nil {
		t.Fatal("expected strict approval to fail with ERR_REVISION_CONFLICT on drifted revision")
	}

	// rebase strategy merges cleanly (r2 -> r3) keeping BOTH Section A and Section B edits.
	mergedNode, err := e.mcpSvc.ApproveProposalWithStrategy(e.ctx, prop1, 2, "rebase", e.ownerActor())
	if err != nil {
		t.Fatalf("rebase approve prop1 failed: %v", err)
	}
	if mergedNode.CurrentRevision != 3 ||
		!strings.Contains(*mergedNode.ContentMD, "alpha-1") ||
		!strings.Contains(*mergedNode.ContentMD, "beta-1") {
		t.Fatalf("expected both alpha-1 and beta-1 in r3, got rev=%d md:\n%s", mergedNode.CurrentRevision, *mergedNode.ContentMD)
	}

	// Now submit two conflicting proposals editing the same line of Section A against r3.
	propC1 := submitPatch("Conflict A-1", "section-a", "## Section A", "alpha-c1", 3)
	propC2 := submitPatch("Conflict A-2", "section-a", "## Section A", "alpha-c2", 3)

	if _, err := e.mcpSvc.ApproveProposalWithStrategy(e.ctx, propC1, 3, "strict", e.ownerActor()); err != nil {
		t.Fatalf("approve propC1: %v", err)
	}

	conflictPreview, err := e.mcpSvc.PreviewProposal(e.ctx, propC2)
	if err != nil {
		t.Fatalf("preview propC2: %v", err)
	}
	if conflictPreview.MergeStatus != "conflict" || len(conflictPreview.Conflicts) < 1 {
		t.Fatalf("expected conflict preview for propC2, got %+v", conflictPreview)
	}
	if _, err := e.mcpSvc.ApproveProposalWithStrategy(e.ctx, propC2, 4, "rebase", e.ownerActor()); err == nil {
		t.Fatal("expected rebase approval to reject conflicting proposal")
	}

	// Explicit force_overwrite succeeds (r4 -> r5) while preserving r4 in node_revisions.
	overwritten, err := e.mcpSvc.ApproveProposalWithStrategy(e.ctx, propC2, 4, "force_overwrite", e.ownerActor())
	if err != nil {
		t.Fatalf("force_overwrite propC2 failed: %v", err)
	}
	if overwritten.CurrentRevision != 5 || !strings.Contains(*overwritten.ContentMD, "alpha-c2") {
		t.Fatalf("expected overwritten r5 with alpha-c2, got rev=%d md:\n%s", overwritten.CurrentRevision, *overwritten.ContentMD)
	}
	revs, err := e.nodeSvc.ListRevisions(e.ctx, doc.ID)
	if err != nil {
		t.Fatalf("list revisions: %v", err)
	}
	hasR4 := false
	for _, rv := range revs {
		if rv.RevisionNumber == 4 {
			hasR4 = true
		}
	}
	if !hasR4 {
		t.Fatalf("expected revision r4 to remain preserved for rollback, got %+v", revs)
	}
}
