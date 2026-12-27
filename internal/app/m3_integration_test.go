package app_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/domain/errs"
	"github.com/timeStarry/budde-workspace/internal/domain/space"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/metrics"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/transport/httpapp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpops"
	"github.com/timeStarry/budde-workspace/internal/transport/httpsandbox"
	"github.com/timeStarry/budde-workspace/internal/transport/httpshare"
)

type m3Hooks struct {
	lc     *lifecycle.Service
	mcp    *mcp.Service
	shares *egress.ShareService
}

func (h *m3Hooks) OnSpaceLifecycleEnabledTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.lc != nil {
		return h.lc.EnsureDefaultConfigTx(ctx, tx, spaceID)
	}
	return nil
}
func (h *m3Hooks) OnSpacePolicyUpdatingTx(ctx context.Context, tx pgx.Tx, ch workspace.SpacePolicyChange) error {
	if h.shares != nil {
		return h.shares.OnSpacePolicyUpdatingTx(ctx, tx, ch)
	}
	return nil
}
func (h *m3Hooks) OnSpaceArchivedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.shares != nil {
		return h.shares.OnSpaceArchivedTx(ctx, tx, spaceID)
	}
	return nil
}
func (h *m3Hooks) OnSpaceTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.shares != nil {
		if err := h.shares.OnSpaceTrashedTx(ctx, tx, spaceID); err != nil {
			return err
		}
	}
	if h.mcp != nil {
		return h.mcp.OnSpaceTrashedTx(ctx, tx, spaceID)
	}
	return nil
}
func (h *m3Hooks) OnNodeCreatedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, parentID *string, actor workspace.Actor) error {
	if h.lc != nil {
		return h.lc.OnNodeCreatedPromoteParentTx(ctx, tx, spaceID, nodeID, parentID, actor)
	}
	return nil
}
func (h *m3Hooks) OnNodeContentSavedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, changed bool) error {
	if h.lc != nil {
		return h.lc.OnNodeContentSavedSilentRefreshTx(ctx, tx, spaceID, nodeID, changed)
	}
	return nil
}
func (h *m3Hooks) OnNodeTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string, ids []string) error {
	if h.shares != nil {
		if err := h.shares.OnNodeTrashedTx(ctx, tx, spaceID, ids); err != nil {
			return err
		}
	}
	if h.mcp != nil {
		return h.mcp.OnNodeTrashedTx(ctx, tx, ids)
	}
	return nil
}
func (h *m3Hooks) PreflightMoveSubtree(ctx context.Context, src, _ string, ids []string) (workspace.MoveSubtreeLifecycleInfo, error) {
	if h.lc != nil {
		return h.lc.PreflightMoveSubtree(ctx, src, ids)
	}
	return workspace.MoveSubtreeLifecycleInfo{}, nil
}
func (h *m3Hooks) PreflightMoveShares(ctx context.Context, src string, ids []string) (int, error) {
	if h.shares != nil {
		return h.shares.PreflightMoveShares(ctx, src, ids)
	}
	return 0, nil
}
func (h *m3Hooks) OnNodeMovedTx(ctx context.Context, tx pgx.Tx, evt *workspace.NodeMovedEvent) error {
	if h.shares != nil {
		if err := h.shares.OnNodeMovedTx(ctx, tx, evt); err != nil {
			return err
		}
	}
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
func (h *m3Hooks) OnNodePurgedTx(context.Context, pgx.Tx, workspace.NodePurgedEvent) error {
	return nil
}
func (h *m3Hooks) EnrichTreeNodes(context.Context, string, bool, []workspace.TreeNodeSummary) error {
	return nil
}
func (h *m3Hooks) EnrichNodeDetail(context.Context, *workspace.NodeDetail) error { return nil }

type m3Env struct {
	txr       *postgres.TxRunner
	blobs     *blobstore.LocalStore
	keys      *security.KeyRing
	reg       *metrics.Registry
	spaces    *workspace.SpaceService
	nodes     *workspace.NodeService
	artifacts *editor.ArtifactService
	shares    *egress.ShareService
	publish   *egress.PublishService
	mcp       *mcp.Service
	shareSrv  *httptest.Server
	sbxSrv    *httptest.Server
	opsSrv    *httptest.Server
}

func setupM3Env(t *testing.T, publishAllowedCIDRs []string) *m3Env {
	t.Helper()
	dsn := os.Getenv("BUDDE_TEST_DATABASE_URL")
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

	// Reset tables cleanly
	if _, err := pool.Exec(ctx, `
		TRUNCATE TABLE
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
	blobs, err := blobstore.NewLocalStore(tmp + "/blobs")
	if err != nil {
		t.Fatalf("blobstore: %v", err)
	}
	keys := security.NewKeyRingFromBytes([]byte("m3-integration-master-key-32byte"))
	reg := metrics.NewRegistry()
	txr := postgres.NewTxRunner(pool)
	hooks := &m3Hooks{}
	spaces := workspace.NewSpaceService(txr, nil, hooks)
	nodes := workspace.NewNodeService(txr, nil, blobs, hooks)
	lc := lifecycle.NewService(txr, nodes, nil)

	var shareSrv *httptest.Server
	var sbxSrv *httptest.Server
	artifactSvc, err := editor.NewArtifactService(txr, blobs, keys, nil, tmp+"/staging", "http://127.0.0.1:8080", "http://127.0.0.1:8082")
	if err != nil {
		t.Fatalf("artifactSvc: %v", err)
	}
	sbxSrv = httptest.NewServer(httpsandbox.NewHandler(artifactSvc))
	t.Cleanup(sbxSrv.Close)

	// Re-create artifactSvc with actual sbxSrv.URL
	artifactSvc, err = editor.NewArtifactService(txr, blobs, keys, nil, tmp+"/staging", "http://127.0.0.1:8080", sbxSrv.URL)
	if err != nil {
		t.Fatalf("artifactSvc2: %v", err)
	}

	// Create placeholder share server URL after constructing services.
	shares := egress.NewShareService(txr, blobs, keys, nil, artifactSvc, reg, "http://127.0.0.1:8081")
	pub, err := egress.NewPublishService(txr, blobs, keys, nil, reg, config.ProfileA, "http://127.0.0.1:8081", publishAllowedCIDRs)
	if err != nil {
		t.Fatalf("publishSvc: %v", err)
	}
	shareSrv = httptest.NewServer(httpshare.NewHandlerWithSandbox("http://127.0.0.1:8081", sbxSrv.URL, nil, shares, pub))
	t.Cleanup(shareSrv.Close)

	// Rewire services with real shareSrv.URL so signed asset URLs & share_url work live.
	artifactSvc.SetSharePublicOrigin(shareSrv.URL)
	shares = egress.NewShareService(txr, blobs, keys, nil, artifactSvc, reg, shareSrv.URL)
	pub, err = egress.NewPublishService(txr, blobs, keys, nil, reg, config.ProfileA, shareSrv.URL, publishAllowedCIDRs)
	if err != nil {
		t.Fatalf("publishSvc2: %v", err)
	}
	shareSrv.Config.Handler = httpshare.NewHandlerWithSandbox(shareSrv.URL, sbxSrv.URL, nil, shares, pub)
	sbxSrv.Config.Handler = httpsandbox.NewHandler(artifactSvc)

	mcpSvc := mcp.NewService(txr, spaces, nodes, artifactSvc, lc, nil, "http://127.0.0.1:8080")
	mcpSvc.SetEgressServices(shares, pub)
	hooks.lc = lc
	hooks.mcp = mcpSvc
	hooks.shares = shares

	opsSrv := httptest.NewServer(httpops.NewHandler(httpops.ReadinessChecker{
		PingDB:   func(c context.Context) error { return pool.Ping(c) },
		BlobRoot: tmp + "/blobs",
		Registry: reg,
	}))
	t.Cleanup(opsSrv.Close)

	return &m3Env{
		txr:       txr,
		blobs:     blobs,
		keys:      keys,
		reg:       reg,
		spaces:    spaces,
		nodes:     nodes,
		artifacts: artifactSvc,
		shares:    shares,
		publish:   pub,
		mcp:       mcpSvc,
		shareSrv:  shareSrv,
		sbxSrv:    sbxSrv,
		opsSrv:    opsSrv,
	}
}

func TestM3ShareGatewayPasswordSanitizeDualSandboxAndInstant410(t *testing.T) {
	env := setupM3Env(t, []string{"127.0.0.1/32"})
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	// Create strict_private and publish_ready spaces.
	spPub, err := env.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name: "Public Blog", Slug: "public-blog", PolicyPreset: space.PresetPublishReady,
	}, owner)
	if err != nil {
		t.Fatalf("create pub space: %v", err)
	}
	spPriv, err := env.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name: "Secret Vault", Slug: "secret-vault", PolicyPreset: space.PresetStrictPrivate,
	}, owner)
	if err != nil {
		t.Fatalf("create priv space: %v", err)
	}

	// Secret doc must fail share creation in strict_private space.
	secretNode, err := env.nodes.CreateNode(ctx, spPriv.ID, workspace.CreateNodeRequest{
		Title: "Private Note", ContentMD: "# Confidential",
	}, owner)
	if err != nil {
		t.Fatalf("create secret node: %v", err)
	}
	if _, err := env.shares.CreateShare(ctx, secretNode.ID, egress.CreateShareRequest{}, owner); err == nil {
		t.Fatal("expected strict_private space to forbid public share creation")
	}

	// Create a public doc linking to the private doc + an HTML artifact.
	mdBody := fmt.Sprintf("# Hello Public\n\nSecret link: [[%s|Top Secret Title]]\n\n<script>alert(1)</script>\n", secretNode.ID)
	pubNode, err := env.nodes.CreateNode(ctx, spPub.ID, workspace.CreateNodeRequest{
		Title: "Welcome Guide", ContentMD: mdBody,
	}, owner)
	if err != nil {
		t.Fatalf("create pub node: %v", err)
	}
	pw := "budde-pass-2026"
	slug := "welcome-guide"
	rawDL := true
	sh, err := env.shares.CreateShare(ctx, pubNode.ID, egress.CreateShareRequest{
		CustomSlug:       &slug,
		Password:         &pw,
		AllowRawDownload: &rawDL,
	}, owner)
	if err != nil {
		t.Fatalf("create share: %v", err)
	}

	// Share gateway MUST NOT mount /api/* or /mcp.
	for _, forbidden := range []string{"/api/v1/spaces", "/mcp", "/login"} {
		resp, err := http.Get(env.shareSrv.URL + forbidden)
		if err != nil {
			t.Fatalf("GET %s: %v", forbidden, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404 on %s via httpshare, got %d", forbidden, resp.StatusCode)
		}
	}

	// Unauthenticated GET returns password gate HTML with no-store.
	resp, err := http.Get(env.shareSrv.URL + "/s/" + slug)
	if err != nil {
		t.Fatalf("GET share gate: %v", err)
	}
	gateBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(resp.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("missing no-store header: %q", resp.Header.Get("Cache-Control"))
	}
	if !strings.Contains(string(gateBytes), "访问口令") {
		t.Fatalf("expected password gate page, got: %s", gateBytes)
	}

	// Submit password via POST /s/{slug}/auth simulating browser Referrer-Policy: no-referrer (Origin: null + Sec-Fetch-Site: same-origin).
	csrf := env.shares.ShareAuthCSRF(slug)
	noRedirClient := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"csrf": {csrf}, "password": {pw}}

	// Cross-site Origin: null MUST be rejected with 403.
	crossReq, _ := http.NewRequest(http.MethodPost, env.shareSrv.URL+"/s/"+slug+"/auth", strings.NewReader(form.Encode()))
	crossReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	crossReq.Header.Set("Origin", "null")
	crossReq.Header.Set("Sec-Fetch-Site", "cross-site")
	crossResp, err := noRedirClient.Do(crossReq)
	if err != nil {
		t.Fatalf("POST cross-site auth: %v", err)
	}
	crossResp.Body.Close()
	if crossResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-site Origin: null, got %d", crossResp.StatusCode)
	}

	// Same-origin Origin: null MUST succeed with 303 + Host-Only cookie.
	authReq, _ := http.NewRequest(http.MethodPost, env.shareSrv.URL+"/s/"+slug+"/auth", strings.NewReader(form.Encode()))
	authReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	authReq.Header.Set("Origin", "null")
	authReq.Header.Set("Sec-Fetch-Site", "same-origin")
	authResp, err := noRedirClient.Do(authReq)
	if err != nil {
		t.Fatalf("POST auth: %v", err)
	}
	cookies := authResp.Cookies()
	authResp.Body.Close()
	if authResp.StatusCode != http.StatusSeeOther || len(cookies) == 0 {
		t.Fatalf("expected 303 + share cookie, got %d with %d cookies", authResp.StatusCode, len(cookies))
	}
	for _, c := range cookies {
		if c.Domain != "" {
			t.Fatalf("share cookie must be Host-Only (empty Domain), got %q", c.Domain)
		}
	}

	// Read sanitized page using cookie.
	req, _ := http.NewRequest(http.MethodGet, env.shareSrv.URL+"/s/"+slug, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	pageResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET share page: %v", err)
	}
	pageBytes, _ := io.ReadAll(pageResp.Body)
	pageResp.Body.Close()
	page := string(pageBytes)
	if !strings.Contains(page, "[关联文档]") {
		t.Fatal("expected sanitized [关联文档] marker")
	}
	if strings.Contains(page, "Top Secret Title") || strings.Contains(page, secretNode.ID) {
		t.Fatal("private node title or ULID leaked on public share page")
	}
	if strings.Contains(page, "<script>alert(1)</script>") {
		t.Fatal("unescaped <script> leaked on public share page")
	}

	// Rotate password -> old cookie must immediately stop granting access.
	newPW := "rotated-pass-2026"
	if _, err := env.shares.UpdateShare(ctx, sh.ID, egress.UpdateShareRequest{Password: &newPW}, owner); err != nil {
		t.Fatalf("rotate share password: %v", err)
	}
	req2, _ := http.NewRequest(http.MethodGet, env.shareSrv.URL+"/s/"+slug, nil)
	for _, c := range cookies {
		req2.AddCookie(c)
	}
	rotResp, _ := http.DefaultClient.Do(req2)
	rotBytes, _ := io.ReadAll(rotResp.Body)
	rotResp.Body.Close()
	if !strings.Contains(string(rotBytes), "访问口令") {
		t.Fatal("expected old share cookie invalidated after password_version bump")
	}

	// Create HTML artifact share and verify dual-audience sandbox token -> instant 410 on revoke!
	artResp, err := env.artifacts.CreateSingleFileArtifact(ctx, spPub.ID, nil, "Demo Chart", "strict_offline", []byte("<html><body><h1>Chart</h1></body></html>"), owner)
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	artShare, err := env.shares.CreateShare(ctx, artResp.NodeID, egress.CreateShareRequest{}, owner)
	if err != nil {
		t.Fatalf("create artifact share: %v", err)
	}
	entryURL, _, err := env.artifacts.IssuePublicShareRenderSession(ctx, artShare.ID, artShare.PasswordVersion, spPub.ID, artResp.NodeID)
	if err != nil {
		t.Fatalf("IssuePublicShareRenderSession: %v", err)
	}
	sbxOK, err := http.Get(entryURL)
	if err != nil {
		t.Fatalf("GET sandbox: %v", err)
	}
	sbxOK.Body.Close()
	if sbxOK.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on active public_share sandbox token, got %d", sbxOK.StatusCode)
	}
	// Revoke share -> BOTH Share Gateway AND Sandbox immediately return 410 Gone!
	if _, err := env.shares.RevokeShare(ctx, artShare.ID, "manual", owner); err != nil {
		t.Fatalf("revoke artifact share: %v", err)
	}
	sbxGone, _ := http.Get(entryURL)
	sbxGone.Body.Close()
	if sbxGone.StatusCode != http.StatusGone {
		t.Fatalf("expected instant 410 Gone on revoked public_share sandbox token, got %d", sbxGone.StatusCode)
	}
	gwGone, _ := http.Get(env.shareSrv.URL + "/s/" + artShare.ShortCode)
	gwGone.Body.Close()
	if gwGone.StatusCode != http.StatusGone || !strings.Contains(gwGone.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("expected 410 + no-store on revoked share gateway, got %d (%s)", gwGone.StatusCode, gwGone.Header.Get("Cache-Control"))
	}

	// Verify 90-day retired slug quarantine on another node.
	if _, err := env.shares.RevokeShare(ctx, sh.ID, "manual", owner); err != nil {
		t.Fatalf("revoke slug share: %v", err)
	}
	otherNode, _ := env.nodes.CreateNode(ctx, spPub.ID, workspace.CreateNodeRequest{Title: "Other", ContentMD: "x"}, owner)
	if _, err := env.shares.CreateShare(ctx, otherNode.ID, egress.CreateShareRequest{CustomSlug: &slug}, owner); err == nil {
		t.Fatal("expected ERR_SHARE_SLUG_RETIRED when another node claims retired slug")
	}

	// Verify ops listener endpoints.
	readyResp, err := http.Get(env.opsSrv.URL + "/readyz")
	if err != nil || readyResp.StatusCode != http.StatusOK {
		t.Fatalf("expected /readyz 200, got err=%v resp=%v", err, readyResp)
	}
	readyResp.Body.Close()
	metricsResp, err := http.Get(env.opsSrv.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics: %v", err)
	}
	mBody, _ := io.ReadAll(metricsResp.Body)
	metricsResp.Body.Close()
	if !strings.Contains(string(mBody), "budde_up 1") {
		t.Fatalf("unexpected /metrics body: %s", mBody)
	}
}

func TestM3WriteSkewConcurrencyPrevention(t *testing.T) {
	env := setupM3Env(t, nil)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	sp, err := env.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name: "Race Space", Slug: "race-space", PolicyPreset: space.PresetPublishReady,
	}, owner)
	if err != nil {
		t.Fatalf("create space: %v", err)
	}
	var nodeIDs []string
	for i := 0; i < 20; i++ {
		n, err := env.nodes.CreateNode(ctx, sp.ID, workspace.CreateNodeRequest{
			Title: fmt.Sprintf("Doc %d", i), ContentMD: "race test",
		}, owner)
		if err != nil {
			t.Fatalf("create node %d: %v", i, err)
		}
		nodeIDs = append(nodeIDs, n.ID)
	}

	var wg sync.WaitGroup
	for _, nid := range nodeIDs {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, _ = env.shares.CreateShare(ctx, id, egress.CreateShareRequest{}, owner)
		}(nid)
	}
	// Concurrently disable allow_public_share with revoke_all cascade.
	wg.Add(1)
	var policyErr error
	go func() {
		defer wg.Done()
		time.Sleep(5 * time.Millisecond)
		pol := sp.EgressPolicy
		pol.AllowPublicShare = false
		_, policyErr = env.spaces.UpdateEgressPolicy(ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
			ExpectedPolicyVersion: sp.PolicyVersion,
			EgressPolicy:          pol,
			CascadeAction:         "revoke_all",
		}, owner)
	}()
	wg.Wait()
	if policyErr != nil {
		t.Fatalf("UpdateEgressPolicy failed: %v", policyErr)
	}

	var activeShares int
	_ = env.txr.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM public_shares WHERE space_id = $1 AND status = 'active'`, sp.ID).Scan(&activeShares)
	if activeShares != 0 {
		t.Fatalf("WRITE SKEW DETECTED: %d active shares survived after allow_public_share=false", activeShares)
	}
}

func TestM3PublishWebhookHMACSignedAssetAndRetryMatrix(t *testing.T) {
	secret := "whsec_integration_test_9999"
	var mu sync.Mutex
	mode := "ok"
	var gotSig string
	var gotSignedAssetURL string
	var gotPayload map[string]any

	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		ts := r.Header.Get("X-Budde-Timestamp")
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = fmt.Fprintf(mac, "%s.", ts)
		_, _ = mac.Write(body)
		expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		mu.Lock()
		gotSig = r.Header.Get("X-Budde-Signature-256")
		curMode := mode
		mu.Unlock()
		if gotSig != expected {
			http.Error(w, "bad hmac", http.StatusUnauthorized)
			return
		}
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		mu.Lock()
		gotPayload = payload
		if arr, ok := payload["assets"].([]any); ok && len(arr) > 0 {
			if m, ok := arr[0].(map[string]any); ok {
				gotSignedAssetURL, _ = m["signed_url"].(string)
			}
		}
		mu.Unlock()

		switch curMode {
		case "bad_url":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"external_id":"bad-1","external_url":"javascript:alert(1)"}`))
		case "400":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid payload"}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"external_id":"ext-42","external_url":"https://blog.example.com/posts/42"}`))
		}
	}))
	defer webhook.Close()

	// 1. SSRF denial when CIDR allowlist is empty
	envBlocked := setupM3Env(t, nil)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}
	tgtBlocked, err := envBlocked.publish.CreateTarget(ctx, egress.CreatePublishTargetRequest{
		Name: "Blocked", Slug: "blocked-hook", EndpointURL: webhook.URL, AuthType: "hmac_sha256", SigningSecret: secret,
	}, owner)
	if err != nil {
		t.Fatalf("create blocked target: %v", err)
	}
	pingBlocked, _ := envBlocked.publish.PingTarget(ctx, tgtBlocked.ID)
	if pingBlocked.OK || pingBlocked.ErrorCode != string(errs.ErrPublishEndpointForbidden) {
		t.Fatalf("expected SSRF block on PingTarget, got %+v", pingBlocked)
	}

	// 2. Allowed loopback CIDR end-to-end delivery + asset signed URL revocation
	env := setupM3Env(t, []string{"127.0.0.1/32"})
	tgt, err := env.publish.CreateTarget(ctx, egress.CreatePublishTargetRequest{
		Name: "Mock Blog", Slug: "mock-blog", EndpointURL: webhook.URL, AuthType: "hmac_sha256", SigningSecret: secret,
	}, owner)
	if err != nil {
		t.Fatalf("create target: %v", err)
	}
	if strings.Contains(tgt.SecretFingerprint, secret) {
		t.Fatal("secret leaked in target DTO fingerprint")
	}
	pingRes, err := env.publish.PingTarget(ctx, tgt.ID)
	if err != nil || !pingRes.OK || pingRes.HTTPStatus != 200 {
		t.Fatalf("expected PingTarget OK, got err=%v res=%+v", err, pingRes)
	}

	sp, _ := env.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name: "Pub Space", Slug: "pub-space", PolicyPreset: space.PresetPublishReady,
	}, owner)
	pol := sp.EgressPolicy
	pol.AllowedPublishTargets = []string{tgt.ID}
	sp, err = env.spaces.UpdateEgressPolicy(ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion: sp.PolicyVersion, EgressPolicy: pol,
	}, owner)
	if err != nil {
		t.Fatalf("allow target on space: %v", err)
	}

	mediaSvc := editor.NewMediaService(env.txr, env.blobs)
	uploaded, err := mediaSvc.Upload(ctx, sp.ID, "cover.png", []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\xcf\xc0\x00\x00\x03\x01\x01\x00\x18\xdd\x8d\xb0\x00\x00\x00\x00IEND\xaeB`\x82"), false)
	if err != nil {
		t.Fatalf("upload image: %v", err)
	}
	n, err := env.nodes.CreateNode(ctx, sp.ID, workspace.CreateNodeRequest{
		Title: "Post With Image", ContentMD: fmt.Sprintf("# Hello\n\n![cover](%s)\n", uploaded.AssetRef),
	}, owner)
	if err != nil {
		t.Fatalf("create node: %v", err)
	}

	pub, err := env.publish.TriggerPublish(ctx, n.ID, tgt.ID, "publish", "idem-1", owner)
	if err != nil {
		t.Fatalf("TriggerPublish: %v", err)
	}
	if !env.publish.ProcessOnce(ctx, "test-worker") {
		t.Fatal("expected worker to claim and deliver publication")
	}
	_ = gotPayload
	if gotSignedAssetURL == "" {
		t.Fatal("expected webhook payload to include signed_url for node asset")
	}
	// Signed asset URL returns 200 while active.
	aOK, err := http.Get(gotSignedAssetURL)
	if err != nil || aOK.StatusCode != 200 {
		t.Fatalf("expected signed asset 200, got err=%v resp=%v", err, aOK)
	}
	aOK.Body.Close()

	pubs, _ := env.publish.ListNodePublications(ctx, n.ID)
	if len(pubs) != 1 || pubs[0].RemoteState != "published" || pubs[0].DeliveryState != "idle" || pubs[0].ExternalURL == nil {
		t.Fatalf("unexpected publication state: %+v", pubs)
	}

	// Non-2xx 400 fails delivery without mutating remote_state ('published' preserved!).
	mu.Lock()
	mode = "400"
	mu.Unlock()
	if _, err := env.publish.TriggerPublish(ctx, n.ID, tgt.ID, "publish", "idem-2", owner); err != nil {
		t.Fatalf("TriggerPublish 2: %v", err)
	}
	env.publish.ProcessOnce(ctx, "test-worker")
	pubs, _ = env.publish.ListNodePublications(ctx, n.ID)
	if pubs[0].RemoteState != "published" || pubs[0].DeliveryState != "failed" {
		t.Fatalf("expected orthogonal remote_state='published' x delivery_state='failed', got %+v", pubs[0])
	}

	// XSS external_url rejected.
	mu.Lock()
	mode = "bad_url"
	mu.Unlock()
	if _, err := env.publish.TriggerPublish(ctx, n.ID, tgt.ID, "publish", "idem-3", owner); err != nil {
		t.Fatalf("TriggerPublish 3: %v", err)
	}
	env.publish.ProcessOnce(ctx, "test-worker")
	pubs, _ = env.publish.ListNodePublications(ctx, n.ID)
	if pubs[0].DeliveryState != "failed" {
		t.Fatalf("expected javascript: external_url to fail delivery, got %+v", pubs[0])
	}

	// Detach target from space policy -> signed asset URL immediately returns 410 Gone!
	pol2 := sp.EgressPolicy
	pol2.AllowedPublishTargets = []string{}
	if _, err := env.spaces.UpdateEgressPolicy(ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion: sp.PolicyVersion, EgressPolicy: pol2,
	}, owner); err == nil {
		t.Fatal("expected ERR_ACTIVE_PUBLICATIONS_EXIST without confirm_detach_publications")
	}
	if _, err := env.spaces.UpdateEgressPolicy(ctx, sp.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion:     sp.PolicyVersion,
		EgressPolicy:              pol2,
		ConfirmDetachPublications: true,
		AllowOneTimeUnpublish:     true,
	}, owner); err != nil {
		t.Fatalf("detach target with confirm: %v", err)
	}
	aGone, err := http.Get(gotSignedAssetURL)
	if err != nil || aGone.StatusCode != http.StatusGone {
		t.Fatalf("expected signed asset 410 after policy detach, got err=%v resp=%v", err, aGone)
	}
	aGone.Body.Close()

	// Verify one-time unpublish works even after target removed from allowlist.
	mu.Lock()
	mode = "ok"
	mu.Unlock()
	if _, err := env.publish.TriggerPublish(ctx, n.ID, tgt.ID, "unpublish", "idem-unpub", owner); err != nil {
		t.Fatalf("expected allow_one_time_unpublish to succeed: %v", err)
	}
	env.publish.ProcessOnce(ctx, "test-worker")
	pubs, _ = env.publish.ListNodePublications(ctx, n.ID)
	if pubs[0].RemoteState != "unpublished" || pubs[0].AllowOneTimeUnpublish {
		t.Fatalf("expected remote_state='unpublished' and one-time flag consumed, got %+v", pubs[0])
	}
	_ = pub
}

func TestM3MCPEgressApprovalTOCTOUAndPasswordScrub(t *testing.T) {
	env := setupM3Env(t, nil)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	sp, _ := env.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name: "MCP Egress", Slug: "mcp-egress", PolicyPreset: space.PresetPublishReady,
	}, owner)
	n, _ := env.nodes.CreateNode(ctx, sp.ID, workspace.CreateNodeRequest{
		Title: "Draft Spec", ContentMD: "# Initial",
	}, owner)

	createdTok, err := env.mcp.CreateToken(ctx, mcp.CreateTokenRequest{
		Name: "egress-bot",
		SpaceScopes: []mcp.SpaceScopeGrant{{
			SpaceID: sp.ID, Capabilities: []string{"read", "share"},
		}},
		RateLimitTier: "standard",
	})
	if err != nil {
		t.Fatalf("create mcp token: %v", err)
	}
	principal, err := env.mcp.AuthenticateBearer(ctx, createdTok.Plaintext, "127.0.0.1")
	if err != nil {
		t.Fatalf("auth mcp token: %v", err)
	}

	rawArgs, _ := json.Marshal(map[string]any{
		"node_id":  n.ID,
		"password": "my-secret-pw-value",
		"summary":  "Share draft externally",
	})
	res, err := env.mcp.CallTool(ctx, principal, "sess-1", "create_share_link", rawArgs, "127.0.0.1")
	if err != nil {
		t.Fatalf("MCP create_share_link: %v", err)
	}
	resMap := res.(map[string]any)
	if resMap["status"] != "approval_required" {
		t.Fatalf("expected approval_required, got %+v", resMap)
	}
	approvalID := resMap["approval_id"].(string)

	// Verify ZERO plaintext password stored in pending_egress_approvals.
	var storedParams, storedHash string
	_ = env.txr.Pool().QueryRow(ctx, `SELECT sanitized_params::text, COALESCE(share_password_hash,'') FROM pending_egress_approvals WHERE id = $1`, approvalID).Scan(&storedParams, &storedHash)
	if strings.Contains(storedParams, "my-secret-pw-value") || storedHash == "my-secret-pw-value" || !strings.HasPrefix(storedHash, "$argon2id$") {
		t.Fatalf("password storage hygiene failed: params=%s hash=%s", storedParams, storedHash)
	}

	// Inbox must list the pending approval card.
	inbox, err := env.mcp.ListInbox(ctx, sp.ID, "", "", 50)
	if err != nil || len(inbox.PendingApprovals) != 1 {
		t.Fatalf("expected 1 pending approval in inbox, got err=%v len=%d", err, len(inbox.PendingApprovals))
	}

	// Approve -> creates real password-protected share and scrubs share_password_hash to NULL!
	apprRes, err := env.mcp.ApproveEgressApproval(ctx, approvalID, owner)
	if err != nil {
		t.Fatalf("ApproveEgressApproval: %v", err)
	}
	if apprRes["status"] != "approved" {
		t.Fatalf("unexpected approval result: %+v", apprRes)
	}
	var scrubbed *string
	_ = env.txr.Pool().QueryRow(ctx, `SELECT share_password_hash FROM pending_egress_approvals WHERE id = $1`, approvalID).Scan(&scrubbed)
	if scrubbed != nil {
		t.Fatal("share_password_hash MUST be scrubbed to NULL after approval")
	}
}

func TestM3AgentBinaryArtifactMCPShareToolsAndSplitSandboxCache(t *testing.T) {
	env := setupM3Env(t, nil)
	ctx := context.Background()
	owner := workspace.Actor{Type: "owner", ID: "owner-1"}

	// Dedicated share-sandbox server simulating split-horizon public edge sandbox.
	shareSbxSrv := httptest.NewServer(httpsandbox.NewHandler(env.artifacts))
	t.Cleanup(shareSbxSrv.Close)
	env.artifacts.SetShareSandboxPublicOrigin(shareSbxSrv.URL)
	env.shareSrv.Config.Handler = httpshare.NewHandlerWithSandbox(env.shareSrv.URL, shareSbxSrv.URL, nil, env.shares, env.publish)

	// App server exposing /api/v1/agent/* binary endpoints.
	appSrv := httptest.NewServer(httpapp.NewHandler(httpapp.Dependencies{
		Config: config.Config{
			Profile:                  config.ProfileA,
			AppPublicOrigin:          "http://127.0.0.1:8080",
			SharePublicOrigin:        env.shareSrv.URL,
			SandboxPublicOrigin:      env.sbxSrv.URL,
			ShareSandboxPublicOrigin: shareSbxSrv.URL,
		},
		Auth:      auth.NewService(env.txr, env.keys),
		Spaces:    env.spaces,
		Nodes:     env.nodes,
		Artifacts: env.artifacts,
		Shares:    env.shares,
		Publish:   env.publish,
		MCP:       env.mcp,
	}))
	t.Cleanup(appSrv.Close)

	// Create public space with direct MCP egress enabled + separate private space.
	spPub, err := env.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name: "Public Sites", Slug: "public-sites", PolicyPreset: space.PresetPublishReady,
	}, owner)
	if err != nil {
		t.Fatalf("create pub space: %v", err)
	}
	pol := spPub.EgressPolicy
	pol.RequireSharePassword = false
	pol.RequireHumanApprovalForMCPEgress = false
	if _, err := env.spaces.UpdateEgressPolicy(ctx, spPub.ID, workspace.UpdateEgressPolicyRequest{
		ExpectedPolicyVersion: spPub.PolicyVersion,
		EgressPolicy:          pol,
	}, owner); err != nil {
		t.Fatalf("update egress policy: %v", err)
	}
	spPriv, err := env.spaces.CreateSpace(ctx, workspace.CreateSpaceRequest{
		Name: "Private", Slug: "private-only", PolicyPreset: space.PresetStrictPrivate,
	}, owner)
	if err != nil {
		t.Fatalf("create priv space: %v", err)
	}

	tok, err := env.mcp.CreateToken(ctx, mcp.CreateTokenRequest{
		Name: "site-agent",
		SpaceScopes: []mcp.SpaceScopeGrant{{
			SpaceID: spPub.ID, Capabilities: []string{"read", "write", "share"},
		}},
		RateLimitTier: "standard",
	})
	if err != nil {
		t.Fatalf("create token: %v", err)
	}

	// 1. GET /api/v1/agent/auth/check -> 204 valid, 401 invalid.
	chkReq, _ := http.NewRequest(http.MethodGet, appSrv.URL+"/api/v1/agent/auth/check", nil)
	chkReq.Header.Set("Authorization", "Bearer "+tok.Plaintext)
	chkResp, err := http.DefaultClient.Do(chkReq)
	if err != nil || chkResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 on valid agent token, got err=%v resp=%v", err, chkResp)
	}
	chkResp.Body.Close()

	// 2. POST /api/v1/agent/spaces/{space_id}/artifacts -> 201 on authorized space, 404 on unauthorized space.
	multipartUpload := func(method, targetURL, bearer string, fields map[string]string, filename, content string) *http.Response {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = fw.Write([]byte(content))
		_ = mw.Close()
		req, _ := http.NewRequest(method, targetURL, &buf)
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, targetURL, err)
		}
		return resp
	}

	unauthResp := multipartUpload(http.MethodPost, appSrv.URL+"/api/v1/agent/spaces/"+spPriv.ID+"/artifacts", tok.Plaintext,
		map[string]string{"title": "Nope"}, "index.html", "<h1>No</h1>")
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 anti-enumeration on unauthorized space, got %d", unauthResp.StatusCode)
	}

	upResp := multipartUpload(http.MethodPost, appSrv.URL+"/api/v1/agent/spaces/"+spPub.ID+"/artifacts", tok.Plaintext,
		map[string]string{"title": "Interactive Report", "summary": "v1"}, "report.html", "<!doctype html><h1>Report v1</h1>")
	var upPayload struct {
		NodeID          string `json:"node_id"`
		CurrentRevision int    `json:"current_revision"`
	}
	_ = json.NewDecoder(upResp.Body).Decode(&upPayload)
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusCreated || upPayload.NodeID == "" || upPayload.CurrentRevision != 1 {
		t.Fatalf("expected 201 created artifact, got %d %+v", upResp.StatusCode, upPayload)
	}

	// 3. Create passwordless share via MCP with 16-hex custom_slug -> check split sandbox origin + private cache + ETag 304!
	principal, _ := env.mcp.AuthenticateBearer(ctx, tok.Plaintext, "127.0.0.1")
	shareArgs, _ := json.Marshal(map[string]any{
		"node_id":     upPayload.NodeID,
		"custom_slug": "2d8ef7f7112f3338",
	})
	crRes, err := env.mcp.CallTool(ctx, principal, "sess-agent", "create_share_link", shareArgs, "127.0.0.1")
	if err != nil {
		t.Fatalf("MCP create_share_link: %v", err)
	}
	crMap := crRes.(map[string]any)
	if crMap["status"] != "created" {
		t.Fatalf("expected direct created share, got %+v", crMap)
	}

	// GET share page verifies frame-src pinned to shareSbxSrv and full-bleed HTML artifact view.
	gwResp, err := http.Get(env.shareSrv.URL + "/s/2d8ef7f7112f3338")
	if err != nil {
		t.Fatalf("GET share page: %v", err)
	}
	gwBody, _ := io.ReadAll(gwResp.Body)
	gwResp.Body.Close()
	if !strings.Contains(gwResp.Header.Get("Content-Security-Policy"), "frame-src "+shareSbxSrv.URL) {
		t.Fatalf("expected httpshare frame-src pinned to share sandbox origin %q, got %q", shareSbxSrv.URL, gwResp.Header.Get("Content-Security-Policy"))
	}
	if !strings.Contains(string(gwBody), shareSbxSrv.URL+"/a/") || !strings.Contains(string(gwBody), `class="bd-artifact-full"`) {
		t.Fatalf("expected full-bleed iframe targeting shareSbxSrv, got: %s", gwBody)
	}

	// Passwordless public share sandbox asset returns private, max-age=300 + ETag -> 304 on If-None-Match!
	shDTO := crMap["share"].(egress.ShareDTO)
	entryURL, sbxAttr, err := env.artifacts.IssuePublicShareRenderSession(ctx, shDTO.ID, shDTO.PasswordVersion, spPub.ID, upPayload.NodeID)
	if err != nil {
		t.Fatalf("IssuePublicShareRenderSession: %v", err)
	}
	if !strings.HasPrefix(entryURL, shareSbxSrv.URL+"/a/") || !strings.Contains(sbxAttr, "allow-popups-to-escape-sandbox") {
		t.Fatalf("unexpected public share sandbox session: url=%q attr=%q", entryURL, sbxAttr)
	}
	sbxResp1, err := http.Get(entryURL)
	if err != nil {
		t.Fatalf("GET shareSbxSrv: %v", err)
	}
	sbxResp1.Body.Close()
	if sbxResp1.StatusCode != http.StatusOK || sbxResp1.Header.Get("Cache-Control") != "private, max-age=300" || sbxResp1.Header.Get("ETag") == "" {
		t.Fatalf("expected 200 + private cache + ETag on passwordless public share, got %d cc=%q etag=%q",
			sbxResp1.StatusCode, sbxResp1.Header.Get("Cache-Control"), sbxResp1.Header.Get("ETag"))
	}
	req304, _ := http.NewRequest(http.MethodGet, entryURL, nil)
	req304.Header.Set("If-None-Match", sbxResp1.Header.Get("ETag"))
	sbxResp304, _ := http.DefaultClient.Do(req304)
	sbxResp304.Body.Close()
	if sbxResp304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on ETag match, got %d", sbxResp304.StatusCode)
	}

	// 4. PUT /api/v1/agent/nodes/{node_id}/artifact replaces artifact while preserving active share URL!
	repResp := multipartUpload(http.MethodPut, appSrv.URL+"/api/v1/agent/nodes/"+upPayload.NodeID+"/artifact", tok.Plaintext,
		map[string]string{"expected_revision": "1", "summary": "v2"}, "report.html", "<!doctype html><h1>Report v2</h1>")
	var repPayload struct {
		CurrentRevision int    `json:"current_revision"`
		ActiveShareURL  string `json:"active_share_url"`
	}
	_ = json.NewDecoder(repResp.Body).Decode(&repPayload)
	repResp.Body.Close()
	if repResp.StatusCode != http.StatusOK || repPayload.CurrentRevision != 2 || !strings.HasSuffix(repPayload.ActiveShareURL, "/s/2d8ef7f7112f3338") {
		t.Fatalf("expected 200 rev=2 preserving active share URL, got %d %+v", repResp.StatusCode, repPayload)
	}

	// 5. MCP list_shares & update_share_link (setting password forces strict no-store!).
	listArgs, _ := json.Marshal(map[string]any{"query": "2d8ef7f7112f3338"})
	listRes, err := env.mcp.CallTool(ctx, principal, "sess-agent", "list_shares", listArgs, "127.0.0.1")
	if err != nil {
		t.Fatalf("MCP list_shares: %v", err)
	}
	listMap := listRes.(map[string]any)
	if listMap["total"].(int) != 1 {
		t.Fatalf("expected 1 matching share from list_shares, got %+v", listMap)
	}

	updArgs, _ := json.Marshal(map[string]any{"node_id": upPayload.NodeID, "password": "2468"})
	updRes, err := env.mcp.CallTool(ctx, principal, "sess-agent", "update_share_link", updArgs, "127.0.0.1")
	if err != nil {
		t.Fatalf("MCP update_share_link: %v", err)
	}
	updShare := updRes.(map[string]any)["share"].(egress.ShareDTO)
	if !updShare.HasPassword || updShare.PasswordVersion != 2 {
		t.Fatalf("expected password_version=2 after update_share_link, got %+v", updShare)
	}
	pwEntryURL, _, err := env.artifacts.IssuePublicShareRenderSession(ctx, updShare.ID, updShare.PasswordVersion, spPub.ID, upPayload.NodeID)
	if err != nil {
		t.Fatalf("IssuePublicShareRenderSession (pw): %v", err)
	}
	pwSbxResp, _ := http.Get(pwEntryURL)
	pwSbxResp.Body.Close()
	if !strings.Contains(pwSbxResp.Header.Get("Cache-Control"), "no-store") {
		t.Fatalf("expected strict no-store on password-protected share sandbox, got %q", pwSbxResp.Header.Get("Cache-Control"))
	}
}
