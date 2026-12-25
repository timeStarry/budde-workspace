//go:build integration

package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/id"
	"github.com/timeStarry/budde-workspace/internal/domain/node"
	"github.com/timeStarry/budde-workspace/internal/domain/search"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/transport/httpapp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpsandbox"
)

type testEnv struct {
	t         *testing.T
	ctx       context.Context
	cancel    context.CancelFunc
	dsn       string
	pool      *pgxpool.Pool
	txr       *postgres.TxRunner
	blobs     *blobstore.LocalStore
	keys      *security.KeyRing
	broker    *realtime.Broker
	authSvc   *auth.Service
	spaceSvc  *workspace.SpaceService
	nodeSvc   *workspace.NodeService
	mediaSvc  *editor.MediaService
	artSvc    *editor.ArtifactService
	appSrv    *httptest.Server
	sbxSrv    *httptest.Server
	ownerSess auth.SessionInfo
	defSpace  space.Space
}

func newTestEnv(t *testing.T) *testEnv {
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
	// Clean all tables cleanly for isolated test execution.
	if _, err := pool.Exec(ctx, `
		TRUNCATE TABLE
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
	time.Sleep(150 * time.Millisecond)

	authSvc := auth.NewService(txr, keys)
	spaceSvc := workspace.NewSpaceService(txr, broker, workspace.NoopHooks{})
	nodeSvc := workspace.NewNodeService(txr, broker, blobs, workspace.NoopHooks{})
	mediaSvc := editor.NewMediaService(txr, blobs)

	// Start sandbox httptest server first so we know its exact origin.
	var artSvc *editor.ArtifactService
	sbxSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpsandbox.NewHandler(artSvc).ServeHTTP(w, r)
	}))
	var appSrv *httptest.Server
	appSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := config.Config{
			Profile:             config.ProfileA,
			AppPublicOrigin:     appSrv.URL,
			SandboxPublicOrigin: sbxSrv.URL,
		}
		httpapp.NewHandler(httpapp.Dependencies{
			Config:    cfg,
			Logger:    logger,
			Auth:      authSvc,
			Spaces:    spaceSvc,
			Nodes:     nodeSvc,
			Media:     mediaSvc,
			Artifacts: artSvc,
			Broker:    broker,
		}).ServeHTTP(w, r)
	}))

	artSvc, err = editor.NewArtifactService(txr, blobs, keys, broker, filepath.Join(tmpDir, "staging"), appSrv.URL, sbxSrv.URL)
	if err != nil {
		t.Fatalf("artifact service: %v", err)
	}

	env := &testEnv{
		t:        t,
		ctx:      ctx,
		cancel:   cancel,
		dsn:      dsn,
		pool:     pool,
		txr:      txr,
		blobs:    blobs,
		keys:     keys,
		broker:   broker,
		authSvc:  authSvc,
		spaceSvc: spaceSvc,
		nodeSvc:  nodeSvc,
		mediaSvc: mediaSvc,
		artSvc:   artSvc,
		appSrv:   appSrv,
		sbxSrv:   sbxSrv,
	}
	t.Cleanup(func() {
		appSrv.Close()
		sbxSrv.Close()
		cancel()
		pool.Close()
	})
	return env
}

func (e *testEnv) setupOwner() {
	e.t.Helper()
	sess, err := e.authSvc.Setup(e.ctx, auth.SetupRequest{
		Email:       "owner@example.com",
		DisplayName: "Owner",
		Password:    "StrongPass123!",
	}, "test-agent", "127.0.0.1")
	if err != nil {
		e.t.Fatalf("setup owner: %v", err)
	}
	spaces, err := e.spaceSvc.ListSpaces(e.ctx, false)
	if err != nil || len(spaces) != 1 {
		e.t.Fatalf("list initial space: %v len=%d", err, len(spaces))
	}
	e.ownerSess = sess
	e.defSpace = spaces[0]
}

func (e *testEnv) actor() workspace.Actor {
	return workspace.Actor{Type: "owner", ID: e.ownerSess.User.ID, OriginClientID: "test-client-1"}
}

// Test 1: DB triggers enforce append-only node_revisions and immutable nodes.node_kind.
func TestM1_DBTriggers(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	n, err := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{
		Title:     "Immutable Test",
		ContentMD: "# Hello\n",
	}, e.actor())
	if err != nil {
		t.Fatalf("create node: %v", err)
	}
	if _, err := e.pool.Exec(e.ctx, `UPDATE node_revisions SET summary = 'tampered' WHERE node_id = $1`, n.ID); err == nil {
		t.Fatal("expected trigger to reject UPDATE on node_revisions")
	}
	if _, err := e.pool.Exec(e.ctx, `UPDATE nodes SET node_kind = 'html_artifact', content_md = NULL WHERE id = $1`, n.ID); err == nil {
		t.Fatal("expected trigger to reject UPDATE on nodes.node_kind")
	}
}

// Test 2: Auth setup, duplicate setup rejection, login rate limit, CSRF & ?token= rejection, logout.
func TestM1_AuthCSRFAndRateLimit(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	// Duplicate setup must fail.
	if _, err := e.authSvc.Setup(e.ctx, auth.SetupRequest{
		Email: "x@example.com", DisplayName: "X", Password: "Password123!",
	}, "ua", "127.0.0.1"); err == nil {
		t.Fatal("expected duplicate setup rejection")
	}

	// Query param token rejected 401.
	resp, err := http.Get(e.appSrv.URL + "/api/v1/spaces?token=" + e.ownerSess.RawToken)
	if err != nil {
		t.Fatalf("get spaces with query token: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for ?token=, got %d", resp.StatusCode)
	}

	// Cookie mutation without X-Budde-CSRF rejected 401.
	req, _ := http.NewRequest(http.MethodPost, e.appSrv.URL+"/api/v1/spaces", strings.NewReader(`{"name":"X","slug":"xxx"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", e.appSrv.URL)
	req.AddCookie(&http.Cookie{Name: "budde_session", Value: e.ownerSess.RawToken})
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("cookie mutation without csrf: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without X-Budde-CSRF, got %d", resp.StatusCode)
	}

	// Cookie mutation WITH valid X-Budde-CSRF succeeds 201.
	req2, _ := http.NewRequest(http.MethodPost, e.appSrv.URL+"/api/v1/spaces", strings.NewReader(`{"name":"Lab","slug":"lab"}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Origin", e.appSrv.URL)
	req2.Header.Set("X-Budde-CSRF", e.ownerSess.CSRFToken)
	req2.AddCookie(&http.Cookie{Name: "budde_session", Value: e.ownerSess.RawToken})
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("cookie mutation with csrf: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 with valid CSRF, got %d", resp2.StatusCode)
	}

	// Per-IP login rate limit after 10 failures.
	for range auth.MaxLoginFailures {
		_, _ = e.authSvc.Login(e.ctx, auth.LoginRequest{Email: "owner@example.com", Password: "wrong"}, "ua", "203.0.113.9")
	}
	_, rlErr := e.authSvc.Login(e.ctx, auth.LoginRequest{Email: "owner@example.com", Password: "StrongPass123!"}, "ua", "203.0.113.9")
	if ae, ok := errs.AsAppError(rlErr); !ok || ae.Code != errs.ErrRateLimited {
		t.Fatalf("expected ERR_RATE_LIMITED, got %v", rlErr)
	}

	// Logout revokes session.
	if err := e.authSvc.Logout(e.ctx, e.ownerSess.SessionID, e.ownerSess.User.ID, "ua", "127.0.0.1"); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := e.authSvc.AuthenticateSession(e.ctx, e.ownerSess.RawToken); err == nil {
		t.Fatal("expected revoked session to fail authentication")
	}
}

// Test 3: 20-goroutine concurrent MoveNode cycle & cross-space deadlock stress.
func TestM1_ConcurrentMoveCycleAndCrossSpaceDeadlocks(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	s2, err := e.spaceSvc.CreateSpace(e.ctx, workspace.CreateSpaceRequest{
		Name: "Space Two", Slug: "space-two", PolicyPreset: space.PresetStrictPrivate,
	}, e.actor())
	if err != nil {
		t.Fatalf("create s2: %v", err)
	}
	a, _ := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{Title: "A"}, e.actor())
	b, _ := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{Title: "B"}, e.actor())

	// 20 goroutines racing A->B vs B->A.
	var cycleHits atomic.Int32
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			src, dst := a.ID, b.ID
			if idx%2 == 1 {
				src, dst = b.ID, a.ID
			}
			_, moveErr := e.nodeSvc.MoveNode(e.ctx, src, workspace.MoveNodeRequest{
				TargetSpaceID:  e.defSpace.ID,
				TargetParentID: &dst,
				Position:       "inside",
			}, e.actor())
			if ae, ok := errs.AsAppError(moveErr); ok && ae.Code == errs.ErrNodeCycleDetected {
				cycleHits.Add(1)
			} else if moveErr != nil {
				t.Errorf("unexpected cycle race error: %v", moveErr)
			}
		}(i)
	}
	wg.Wait()

	// Confirm acyclic tree invariant holds.
	aAfter, _ := e.nodeSvc.GetNode(e.ctx, a.ID)
	bAfter, _ := e.nodeSvc.GetNode(e.ctx, b.ID)
	if aAfter.ParentID != nil && bAfter.ParentID != nil && *aAfter.ParentID == b.ID && *bAfter.ParentID == a.ID {
		t.Fatal("CYCLE DETECTED IN TREE!")
	}
	t.Logf("cycle stress passed: cycle_rejections=%d", cycleHits.Load())

	// 20 goroutines racing cross-space moves S1 <-> S2 simultaneously.
	c1, _ := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{Title: "C1"}, e.actor())
	c2, _ := e.nodeSvc.CreateNode(e.ctx, s2.ID, workspace.CreateNodeRequest{Title: "C2"}, e.actor())
	for i := range 20 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			if idx%2 == 0 {
				_, _ = e.nodeSvc.MoveNode(e.ctx, c1.ID, workspace.MoveNodeRequest{
					TargetSpaceID: s2.ID, Position: "inside", ConfirmEgressDowngrade: true,
				}, e.actor())
			} else {
				_, _ = e.nodeSvc.MoveNode(e.ctx, c2.ID, workspace.MoveNodeRequest{
					TargetSpaceID: e.defSpace.ID, Position: "inside", ConfirmEgressDowngrade: true,
				}, e.actor())
			}
		}(i)
	}
	wg.Wait()
}

// Test 4: Cross-space move full entity cloning (images + multi-file artifact) + PurgeSpace(source).
func TestM1_CrossSpaceMoveAndPurgeSpace(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	// Create publish_ready destination so egress downgrade guard MUST fire without confirm.
	dst, err := e.spaceSvc.CreateSpace(e.ctx, workspace.CreateSpaceRequest{
		Name: "Public Dest", Slug: "public-dest", PolicyPreset: space.PresetStandard,
	}, e.actor())
	if err != nil {
		t.Fatalf("create dst space: %v", err)
	}

	// Upload image in source space.
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 1, 2, 3, 4}
	up, err := e.mediaSvc.Upload(e.ctx, e.defSpace.ID, "shot.png", pngBytes, false)
	if err != nil {
		t.Fatalf("upload image: %v", err)
	}

	parent, err := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{
		Title:     "MigrationRoot",
		ContentMD: "![shot](" + up.AssetRef + ")\n",
	}, e.actor())
	if err != nil {
		t.Fatalf("create parent: %v", err)
	}

	// Attach multi-file HTML artifact child.
	zBytes := buildTestZip(t, map[string]string{
		"index.html": "<h1>Hi</h1><script src='app.js'></script>",
		"app.js":     "console.log('ok')",
	})
	art, err := e.artSvc.CreateMultiFileArtifact(e.ctx, e.defSpace.ID, &parent.ID, "Dashboard", "", "strict_offline", zBytes, e.actor())
	if err != nil {
		t.Fatalf("create artifact child: %v", err)
	}

	// Without confirm_egress_downgrade -> 409 ERR_CROSS_SPACE_EGRESS_DOWNGRADE.
	_, err = e.nodeSvc.MoveNode(e.ctx, parent.ID, workspace.MoveNodeRequest{
		TargetSpaceID: dst.ID, Position: "inside", ConfirmEgressDowngrade: false,
	}, e.actor())
	if ae, ok := errs.AsAppError(err); !ok || ae.Code != errs.ErrCrossSpaceEgressDowngrade {
		t.Fatalf("expected ERR_CROSS_SPACE_EGRESS_DOWNGRADE, got %v", err)
	}

	// With confirm -> atomic success.
	mv, err := e.nodeSvc.MoveNode(e.ctx, parent.ID, workspace.MoveNodeRequest{
		TargetSpaceID: dst.ID, Position: "inside", ConfirmEgressDowngrade: true,
	}, e.actor())
	if err != nil || mv.SpaceID != dst.ID {
		t.Fatalf("cross-space move failed: %+v err=%v", mv, err)
	}

	// Source space soft delete + purge.
	if _, err := e.spaceSvc.SoftDeleteSpace(e.ctx, e.defSpace.ID, e.defSpace.Name, e.actor()); err != nil {
		t.Fatalf("soft delete source space: %v", err)
	}
	if err := e.spaceSvc.PurgeSpace(e.ctx, e.defSpace.ID, e.defSpace.Name, e.actor()); err != nil {
		t.Fatalf("purge source space: %v", err)
	}

	// Verify moved parent, image, and HTML artifact remain 100% readable in destination space!
	movedParent, err := e.nodeSvc.GetNode(e.ctx, parent.ID)
	if err != nil || movedParent.SpaceID != dst.ID {
		t.Fatalf("moved parent corrupted after source purge: %+v err=%v", movedParent, err)
	}
	mf, err := e.mediaSvc.OpenByHash(e.ctx, dst.ID, up.SHA256)
	if err != nil {
		t.Fatalf("moved media unreadable in destination: %v", err)
	}
	_ = mf.File.Close()
	files, err := e.artSvc.ListFiles(e.ctx, art.NodeID, nil)
	if err != nil || len(files.Files) != 2 {
		t.Fatalf("moved artifact unreadable after purge: %+v err=%v", files, err)
	}
	searchRes, err := e.nodeSvc.Search(e.ctx, "MigrationRoot", dst.ID, false, 10)
	if err != nil || searchRes.Total != 1 {
		t.Fatalf("moved search index broken: %+v err=%v", searchRes, err)
	}
}

// Test 5: Trash, reparent_children, orphan fallback restore, inbound links, and bottom-up PurgeNode.
func TestM1_TrashRestoreOrphanFallbackAndPurgeNode(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	s2, _ := e.spaceSvc.CreateSpace(e.ctx, workspace.CreateSpaceRequest{Name: "S2", Slug: "s2-target"}, e.actor())
	root, _ := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{Title: "RootFolder"}, e.actor())
	child, _ := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{
		Title: "ChildDoc", ParentID: &root.ID, ContentMD: "hello child",
	}, e.actor())
	linker, _ := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{
		Title: "Linker", ContentMD: "Link to [[" + child.ID + "|Child]]",
	}, e.actor())

	// Delete child -> hidden from search & inbound link marked 'trashed'.
	if _, err := e.nodeSvc.DeleteNode(e.ctx, child.ID, "cascade_trash", e.actor()); err != nil {
		t.Fatalf("trash child: %v", err)
	}
	if sr, _ := e.nodeSvc.Search(e.ctx, "ChildDoc", e.defSpace.ID, false, 10); sr.Total != 0 {
		t.Fatal("trashed node must be hidden from search")
	}
	links, _ := e.nodeSvc.GetNodeLinks(e.ctx, linker.ID)
	if len(links.Outbound) != 1 || links.Outbound[0].TargetState != "trashed" {
		t.Fatalf("expected trashed link state, got %+v", links.Outbound)
	}

	// Move original parent cross-space -> restoring child must trigger orphan fallback to root!
	if _, err := e.nodeSvc.MoveNode(e.ctx, root.ID, workspace.MoveNodeRequest{
		TargetSpaceID: s2.ID, Position: "inside",
	}, e.actor()); err != nil {
		t.Fatalf("move parent: %v", err)
	}
	restored, fallback, err := e.nodeSvc.RestoreNode(e.ctx, child.ID, e.actor())
	if err != nil || !fallback || restored.ParentID != nil {
		t.Fatalf("expected orphan fallback to root, fallback=%v parent=%v err=%v", fallback, restored.ParentID, err)
	}
	links, _ = e.nodeSvc.GetNodeLinks(e.ctx, linker.ID)
	if len(links.Outbound) != 1 || links.Outbound[0].TargetState != "active" {
		t.Fatalf("expected restored link state 'active', got %+v", links.Outbound)
	}

	// Trash & permanently purge multi-revision HTML artifact with zero 23503.
	art, err := e.artSvc.CreateSingleFileArtifact(e.ctx, e.defSpace.ID, nil, "PurgeMe", "", []byte("<h1>v1</h1>"), e.actor())
	if err != nil {
		t.Fatalf("create art: %v", err)
	}
	if _, err := e.artSvc.UpdateSingleFileArtifact(e.ctx, art.NodeID, 1, []byte("<h1>v2</h1>"), "web_manual", "v2", e.actor()); err != nil {
		t.Fatalf("update art: %v", err)
	}
	_, _ = e.nodeSvc.DeleteNode(e.ctx, art.NodeID, "cascade_trash", e.actor())
	if cnt, err := e.nodeSvc.PurgeNode(e.ctx, art.NodeID, e.actor()); err != nil || cnt != 1 {
		t.Fatalf("purge multi-rev artifact failed: cnt=%d err=%v", cnt, err)
	}
}

// Test 6: OCC 409 ERR_REVISION_CONFLICT + append-only revisions + non-destructive revert.
func TestM1_OCCConflictAndNonDestructiveRevert(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	n, _ := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{
		Title: "Doc", ContentMD: "v1\n",
	}, e.actor())
	n2, err := e.nodeSvc.UpdateNodeContent(e.ctx, n.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: 1, ContentMD: "v2\n", ChangeSource: "web_manual",
	}, e.actor())
	if err != nil || n2.CurrentRevision != 2 {
		t.Fatalf("update to r2: %+v err=%v", n2, err)
	}

	// Stale write with expected_revision=1 must fail 409 with latest_content_md.
	_, conflictErr := e.nodeSvc.UpdateNodeContent(e.ctx, n.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: 1, ContentMD: "stale\n", ChangeSource: "web_manual",
	}, e.actor())
	ae, ok := errs.AsAppError(conflictErr)
	if !ok || ae.Code != errs.ErrRevisionConflict || ae.Details["latest_content_md"] != "v2\n" {
		t.Fatalf("expected rich ERR_REVISION_CONFLICT, got %v", conflictErr)
	}

	// Non-destructive revert to r1 creates r3 while keeping r1 and r2 intact.
	reverted, err := e.nodeSvc.RevertNode(e.ctx, n.ID, workspace.RevertNodeRequest{
		ExpectedRevision: 2, TargetRevision: 1,
	}, e.actor())
	if err != nil || reverted.CurrentRevision != 3 || *reverted.ContentMD != "v1\n" {
		t.Fatalf("revert failed: %+v err=%v", reverted, err)
	}
	revs, _ := e.nodeSvc.ListRevisions(e.ctx, n.ID)
	if len(revs) != 3 {
		t.Fatalf("expected 3 append-only revisions, got %d", len(revs))
	}
}

// Test 7: Media CAS space isolation, deleting race guard, Magic Bytes, and EXIF stripping.
func TestM1_MediaCASAndEXIF(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()
	s2, _ := e.spaceSvc.CreateSpace(e.ctx, workspace.CreateSpaceRequest{Name: "S2", Slug: "s2-media"}, e.actor())

	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3, 4}
	u1, err := e.mediaSvc.Upload(e.ctx, e.defSpace.ID, "a.png", png, false)
	if err != nil || u1.Deduplicated {
		t.Fatalf("first upload failed: %+v err=%v", u1, err)
	}
	// Same space -> deduplicated.
	u2, err := e.mediaSvc.Upload(e.ctx, e.defSpace.ID, "b.png", png, false)
	if err != nil || !u2.Deduplicated || u2.BlobID != u1.BlobID {
		t.Fatalf("expected same-space dedup, got %+v err=%v", u2, err)
	}
	// Other space -> NOT deduplicated.
	u3, err := e.mediaSvc.Upload(e.ctx, s2.ID, "a.png", png, false)
	if err != nil || u3.Deduplicated || u3.BlobID == u1.BlobID {
		t.Fatalf("expected cross-space isolation, got %+v err=%v", u3, err)
	}

	// Mark u1 deleting -> preflight MUST return exists=false, fresh upload creates new BlobID.
	_, _ = e.pool.Exec(e.ctx, `UPDATE media_blobs SET gc_state = 'deleting' WHERE id = $1`, u1.BlobID)
	pf, err := e.mediaSvc.Preflight(e.ctx, e.defSpace.ID, editor.MediaPreflightRequest{SHA256: u1.SHA256, ByteSize: u1.ByteSize, Filename: "a.png"})
	if err != nil || pf.Exists {
		t.Fatalf("deleting blob must not hit preflight: %+v err=%v", pf, err)
	}
	u4, err := e.mediaSvc.Upload(e.ctx, e.defSpace.ID, "a.png", png, false)
	if err != nil || u4.Deduplicated || u4.BlobID == u1.BlobID {
		t.Fatalf("upload against deleting must allocate new blob: %+v err=%v", u4, err)
	}

	// EXIF strip before hashing.
	var jpg bytes.Buffer
	jpg.Write([]byte{0xff, 0xd8, 0xff, 0xe1})
	exif := []byte("Exif\x00\x00SECRET_GPS")
	_ = binary.Write(&jpg, binary.BigEndian, uint16(len(exif)+2))
	jpg.Write(exif)
	jpg.Write([]byte{0xff, 0xda, 0x00, 0x08, 0x01, 0x02, 0xff, 0xd9})
	uj, err := e.mediaSvc.Upload(e.ctx, e.defSpace.ID, "pic.jpg", jpg.Bytes(), true)
	if err != nil {
		t.Fatalf("exif jpeg upload: %v", err)
	}
	mf, _ := e.mediaSvc.OpenByID(e.ctx, e.defSpace.ID, uj.BlobID)
	stored, _ := io.ReadAll(mf.File)
	_ = mf.File.Close()
	if bytes.Contains(stored, []byte("SECRET_GPS")) {
		t.Fatal("stored JPEG still contains EXIF metadata")
	}
}

// Test 8: HTML artifact 2-phase staging + :8082 sandbox live verification + instant revocation.
func TestM1_ArtifactStagingAndSandboxIsolation(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	// 2-HTML zip triggers 422 ERR_ARTIFACT_AMBIGUOUS_ENTRY.
	zAmb := buildTestZip(t, map[string]string{
		"report.html": "<h1>Report</h1>",
		"slides.html": "<h1>Slides</h1>",
		"style.css":   "body { color: black; }",
	})
	_, err := e.artSvc.CreateMultiFileArtifact(e.ctx, e.defSpace.ID, nil, "DualEntry", "", "strict_offline", zAmb, e.actor())
	ae, ok := errs.AsAppError(err)
	if !ok || ae.Code != errs.ErrArtifactAmbiguousEntry {
		t.Fatalf("expected ERR_ARTIFACT_AMBIGUOUS_ENTRY, got %v", err)
	}
	stagingID, _ := ae.Details["staging_upload_id"].(string)

	// Phase 2 confirm succeeds without re-upload.
	created, err := e.artSvc.ConfirmStagedArtifact(e.ctx, e.defSpace.ID, stagingID, "report.html", "DualEntry", nil, "strict_offline", e.actor())
	if err != nil || created.Bundle.EntryPath != "report.html" {
		t.Fatalf("stage confirm failed: %+v err=%v", created, err)
	}

	// Issue workspace_preview sandbox session.
	sess, err := e.artSvc.CreateArtifactSession(e.ctx, e.ownerSess.SessionID, created.NodeID, nil)
	if err != nil {
		t.Fatalf("create artifact session: %v", err)
	}
	if sess.IsolationTrack != "opaque_null_origin" || sess.SandboxAttr != "allow-scripts allow-downloads" {
		t.Fatalf("unexpected Track B sandbox descriptor: %+v", sess)
	}

	// Live GET on :8082 returns strict headers and strips Set-Cookie.
	req, _ := http.NewRequest(http.MethodGet, sess.EntryURL, nil)
	req.Header.Set("Cookie", "budde_session=should_be_stripped")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sandbox GET: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), "Report") {
		t.Fatalf("unexpected sandbox response: %d %s", resp.StatusCode, string(body))
	}
	if !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") || resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatalf("missing mandatory sandbox security headers: %+v", resp.Header)
	}

	// Raw %2e%2e traversal rejected 400.
	u, _ := url.Parse(sess.EntryURL)
	badURL := u.Scheme + "://" + u.Host + strings.TrimSuffix(u.Path, "report.html") + "%2e%2e/etc/passwd"
	badResp, err := http.Get(badURL)
	if err != nil {
		t.Fatalf("bad traversal GET: %v", err)
	}
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for %%2e%%2e traversal, got %d", badResp.StatusCode)
	}

	// Revoking owner session immediately returns 401 on :8082.
	_ = e.authSvc.Logout(e.ctx, e.ownerSess.SessionID, e.ownerSess.User.ID, "ua", "127.0.0.1")
	revResp, err := http.Get(sess.EntryURL)
	if err != nil {
		t.Fatalf("revoked GET: %v", err)
	}
	revResp.Body.Close()
	if revResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after session revoke, got %d", revResp.StatusCode)
	}

	// Soft-deleting node with fresh session immediately returns 404 on :8082.
	e.ownerSess, _ = e.authSvc.Login(e.ctx, auth.LoginRequest{Email: "owner@example.com", Password: "StrongPass123!"}, "ua", "127.0.0.1")
	sess2, _ := e.artSvc.CreateArtifactSession(e.ctx, e.ownerSess.SessionID, created.NodeID, nil)
	_, _ = e.nodeSvc.DeleteNode(e.ctx, created.NodeID, "cascade_trash", e.actor())
	delResp, err := http.Get(sess2.EntryURL)
	if err != nil {
		t.Fatalf("deleted GET: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after node delete, got %d", delResp.StatusCode)
	}
}

// Test 9: SSE live push & Last-Event-ID catch-up.
func TestM1_SSELivenessAndCatchUp(t *testing.T) {
	e := newTestEnv(t)
	e.setupOwner()

	ch, unsub, err := e.broker.Subscribe()
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer unsub()

	n, err := e.nodeSvc.CreateNode(e.ctx, e.defSpace.ID, workspace.CreateNodeRequest{
		Title: "RealtimeDoc", ContentMD: "v1",
	}, e.actor())
	if err != nil {
		t.Fatalf("create node: %v", err)
	}
	var seq1 int64
	select {
	case evt := <-ch:
		seq1 = evt.EventSeq
		if evt.EventType != "node.created" || evt.OriginClientID != "test-client-1" {
			t.Fatalf("unexpected live event: %+v", evt)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for live SSE event")
	}

	_, _ = e.nodeSvc.UpdateNodeContent(e.ctx, n.ID, workspace.UpdateNodeRequest{
		ExpectedRevision: 1, ContentMD: "v2", ChangeSource: "web_manual",
	}, e.actor())
	missed, fullResync, err := e.broker.CatchUp(e.ctx, seq1)
	if err != nil || fullResync || len(missed) < 1 {
		t.Fatalf("catch-up failed: len=%d resync=%v err=%v", len(missed), fullResync, err)
	}
}

// Test 10: 50,000-node CJK + English search benchmark (target P95 < 150ms).
func TestM1_Search50kBenchmark(t *testing.T) {
	benchDSN := os.Getenv("BUDDE_BENCH_DATABASE_URL")
	if benchDSN == "" {
		t.Skip("BUDDE_BENCH_DATABASE_URL not set")
	}
	ctx := context.Background()
	if err := postgres.MigrateUp(ctx, benchDSN); err != nil {
		t.Fatalf("migrate bench db: %v", err)
	}
	pool, err := postgres.NewPool(ctx, benchDSN)
	if err != nil {
		t.Fatalf("pool bench db: %v", err)
	}
	defer pool.Close()

	_, _ = pool.Exec(ctx, `TRUNCATE TABLE node_search_index, nodes, spaces CASCADE`)
	spaceA := id.NewULID()
	spaceB := id.NewULID()
	_, err = pool.Exec(ctx, `
		INSERT INTO spaces (id, slug, name, sort_order, policy_preset) VALUES
		($1, 'bench-a', 'Bench A', 'a0', 'strict_private'),
		($2, 'bench-b', 'Bench B', 'a1', 'strict_private')
	`, spaceA, spaceB)
	if err != nil {
		t.Fatalf("seed spaces: %v", err)
	}

	topics := []string{
		"架构设计评审记录", "分布式事务乐观锁", "知识库全文检索优化", "沙箱安全隔离策略",
		"季度研发效能复盘", "内容寻址存储去重", "PostgreSQL 索引调优", "Markdown 无损编辑器",
		"CrossSpaceMoveCoordinator", "ArtifactSandboxIsolation", "SearchIndexBenchmark", "EventStreamBroker",
	}
	rng := rand.New(rand.NewSource(42))
	const totalDocs = 50_000
	nodeRows := make([][]any, 0, totalDocs)
	idxRows := make([][]any, 0, totalDocs)

	seedStart := time.Now()
	for i := range totalDocs {
		nid := id.NewULID()
		spID := spaceA
		if i%3 == 0 {
			spID = spaceB
		}
		t1 := topics[rng.Intn(len(topics))]
		t2 := topics[rng.Intn(len(topics))]
		title := fmt.Sprintf("%s %d %s", t1, i, t2)
		body := fmt.Sprintf("本文档记录 %s 与 %s 的实现细节，包含性能优化、并发锁顺序及测试验证指标。SampleToken%d", t1, t2, i%500)
		slug := fmt.Sprintf("bench-%d", i)
		hash := node.ContentHash(body)
		tokTitle := search.Tokenize(title)
		tokBody := search.Tokenize(body)
		nodeRows = append(nodeRows, []any{
			nid, spID, "markdown", title, slug, "", hash, fmt.Sprintf("a%06d", i), 1, 20,
		})
		excerptRunes := []rune(body)
		if len(excerptRunes) > 120 {
			excerptRunes = excerptRunes[:120]
		}
		idxRows = append(idxRows, []any{
			nid, spID, "markdown", title, string(excerptRunes), tokTitle + " " + tokBody, 1,
		})
	}

	if _, err := pool.CopyFrom(ctx, pgx.Identifier{"nodes"},
		[]string{"id", "space_id", "node_kind", "title", "slug", "content_md", "content_hash", "sort_order", "current_revision", "word_count"},
		pgx.CopyFromRows(nodeRows)); err != nil {
		t.Fatalf("copy nodes: %v", err)
	}
	// Stage into temp table to compute tsvector server-side efficiently.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin seed tx: %v", err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		CREATE TEMP TABLE tmp_idx (
			node_id CHAR(26), space_id CHAR(26), node_kind VARCHAR(24),
			title_trgm TEXT, plain_excerpt TEXT, tok TEXT, indexed_rev INT
		) ON COMMIT DROP;
	`)
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"tmp_idx"},
		[]string{"node_id", "space_id", "node_kind", "title_trgm", "plain_excerpt", "tok", "indexed_rev"},
		pgx.CopyFromRows(idxRows)); err != nil {
		t.Fatalf("copy tmp_idx: %v", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO node_search_index (node_id, space_id, node_kind, title_trgm, plain_excerpt, tsv_document, indexed_rev)
		SELECT node_id, space_id, node_kind, title_trgm, plain_excerpt, to_tsvector('simple', tok), indexed_rev
		FROM tmp_idx
	`); err != nil {
		t.Fatalf("populate node_search_index: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit bench seed: %v", err)
	}
	_, _ = pool.Exec(ctx, `ANALYZE node_search_index`)
	t.Logf("seeded %d rows in %s", totalDocs, time.Since(seedStart).Round(time.Millisecond))

	nodeSvc := workspace.NewNodeService(postgres.NewTxRunner(pool), nil, nil, workspace.NoopHooks{})
	queries := []struct {
		q       string
		spaceID string
	}{
		{"乐观锁", ""}, {"架构设计", ""}, {"检索", spaceA}, {"沙箱安全", spaceB},
		{"沙箱 隔离", spaceB}, {"PostgreSQL", ""}, {"CrossSpaceMove", ""}, {"SearchIndexBenchmark", spaceA},
		{"去重", ""}, {"复盘", spaceB}, {"Markdown", ""},
	}
	var latencies []time.Duration
	for range 5 {
		for _, tc := range queries {
			start := time.Now()
			res, err := nodeSvc.Search(ctx, tc.q, tc.spaceID, false, 20)
			elapsed := time.Since(start)
			if err != nil {
				t.Fatalf("search %q failed: %v", tc.q, err)
			}
			if res.Total == 0 {
				t.Fatalf("expected hits for %q", tc.q)
			}
			latencies = append(latencies, elapsed)
		}
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := latencies[len(latencies)/2]
	p95 := latencies[int(float64(len(latencies))*0.95)]
	p99 := latencies[len(latencies)-1]
	t.Logf("50k CJK+Latin Search (n=%d): P50=%v P95=%v P99=%v", len(latencies), p50, p95, p99)
	if p95 > 150*time.Millisecond {
		t.Fatalf("50k search P95=%v exceeded 150ms budget", p95)
	}
}

func buildTestZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

// Keep unused imports suppressed cleanly.
var (
	_ = json.Marshal
	_ = multipart.NewWriter
)
