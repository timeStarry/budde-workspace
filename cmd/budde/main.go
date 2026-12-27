package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/app/portability"
	secretapp "github.com/timeStarry/budde-workspace/internal/app/secret"
	syncsvc "github.com/timeStarry/budde-workspace/internal/app/sync"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/metrics"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/infra/storage"
	"github.com/timeStarry/budde-workspace/internal/transport/httpapp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpmcp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpops"
	"github.com/timeStarry/budde-workspace/internal/transport/httpsandbox"
	"github.com/timeStarry/budde-workspace/internal/transport/httpshare"
	"github.com/timeStarry/budde-workspace/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type compositeHooks struct {
	lifecycle *lifecycle.Service
	mcp       *mcp.Service
	shares    *egress.ShareService
	sync      *syncsvc.Service
}

func (h *compositeHooks) OnSpaceLifecycleEnabledTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.lifecycle != nil {
		return h.lifecycle.EnsureDefaultConfigTx(ctx, tx, spaceID)
	}
	return nil
}

func (h *compositeHooks) OnSpacePolicyUpdatingTx(ctx context.Context, tx pgx.Tx, ch workspace.SpacePolicyChange) error {
	if h.shares != nil {
		return h.shares.OnSpacePolicyUpdatingTx(ctx, tx, ch)
	}
	return nil
}

func (h *compositeHooks) OnSpaceArchivedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.shares != nil {
		return h.shares.OnSpaceArchivedTx(ctx, tx, spaceID)
	}
	return nil
}

func (h *compositeHooks) OnSpaceTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string) error {
	if h.shares != nil {
		if err := h.shares.OnSpaceTrashedTx(ctx, tx, spaceID); err != nil {
			return err
		}
	}
	if h.mcp != nil {
		if err := h.mcp.OnSpaceTrashedTx(ctx, tx, spaceID); err != nil {
			return err
		}
	}
	if h.sync != nil {
		_ = h.sync.EmitOutboxTx(ctx, tx, spaceID, nil, "space", spaceID, "space_trashed")
	}
	return nil
}

func (h *compositeHooks) OnNodeCreatedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, parentID *string, actor workspace.Actor) error {
	if h.sync != nil {
		_ = h.sync.EmitOutboxTx(ctx, tx, spaceID, nil, "node", nodeID, "upsert")
	}
	if h.lifecycle != nil {
		return h.lifecycle.OnNodeCreatedPromoteParentTx(ctx, tx, spaceID, nodeID, parentID, actor)
	}
	return nil
}

func (h *compositeHooks) OnNodeContentSavedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, contentHashChanged bool) error {
	if h.sync != nil && contentHashChanged {
		_ = h.sync.EmitOutboxTx(ctx, tx, spaceID, nil, "node", nodeID, "upsert")
	}
	if h.lifecycle != nil {
		return h.lifecycle.OnNodeContentSavedSilentRefreshTx(ctx, tx, spaceID, nodeID, contentHashChanged)
	}
	return nil
}

func (h *compositeHooks) OnNodeTrashedTx(ctx context.Context, tx pgx.Tx, spaceID string, trashedNodeIDs []string) error {
	if h.shares != nil {
		if err := h.shares.OnNodeTrashedTx(ctx, tx, spaceID, trashedNodeIDs); err != nil {
			return err
		}
	}
	if h.mcp != nil {
		if err := h.mcp.OnNodeTrashedTx(ctx, tx, trashedNodeIDs); err != nil {
			return err
		}
	}
	if h.sync != nil {
		for _, nid := range trashedNodeIDs {
			_ = h.sync.EmitOutboxTx(ctx, tx, spaceID, nil, "node", nid, "delete")
		}
	}
	return nil
}

func (h *compositeHooks) PreflightMoveSubtree(ctx context.Context, srcSpaceID, _ string, nodeIDs []string) (workspace.MoveSubtreeLifecycleInfo, error) {
	if h.lifecycle != nil {
		return h.lifecycle.PreflightMoveSubtree(ctx, srcSpaceID, nodeIDs)
	}
	return workspace.MoveSubtreeLifecycleInfo{}, nil
}

func (h *compositeHooks) PreflightMoveShares(ctx context.Context, srcSpaceID string, nodeIDs []string) (int, error) {
	if h.shares != nil {
		return h.shares.PreflightMoveShares(ctx, srcSpaceID, nodeIDs)
	}
	return 0, nil
}

func (h *compositeHooks) OnNodeMovedTx(ctx context.Context, tx pgx.Tx, evt *workspace.NodeMovedEvent) error {
	if h.shares != nil {
		if err := h.shares.OnNodeMovedTx(ctx, tx, evt); err != nil {
			return err
		}
	}
	if h.lifecycle != nil {
		if err := h.lifecycle.OnNodeMovedTx(ctx, tx, *evt); err != nil {
			return err
		}
	}
	if h.mcp != nil {
		if err := h.mcp.OnNodeMovedTx(ctx, tx, *evt); err != nil {
			return err
		}
	}
	if h.sync != nil && evt != nil {
		var srcPtr *string
		if evt.SourceSpaceID != evt.TargetSpaceID && evt.SourceSpaceID != "" {
			s := evt.SourceSpaceID
			srcPtr = &s
		}
		for _, nid := range evt.NodeIDs {
			_ = h.sync.EmitOutboxTx(ctx, tx, evt.TargetSpaceID, srcPtr, "node", nid, "reparent")
		}
	}
	return nil
}

func (h *compositeHooks) OnNodePurgedTx(context.Context, pgx.Tx, workspace.NodePurgedEvent) error {
	return nil
}

func (h *compositeHooks) EnrichTreeNodes(ctx context.Context, spaceID string, lifecycleEnabled bool, items []workspace.TreeNodeSummary) error {
	if h.lifecycle != nil {
		if err := h.lifecycle.EnrichTreeNodes(ctx, spaceID, lifecycleEnabled, items); err != nil {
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

func (h *compositeHooks) EnrichNodeDetail(ctx context.Context, detail *workspace.NodeDetail) error {
	if h.lifecycle != nil {
		return h.lifecycle.EnrichNodeDetail(ctx, detail)
	}
	return nil
}

var version = "0.1.0-dev"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "serve":
		err = runServe(ctx, logger)
	case "migrate":
		err = runMigrate(ctx, os.Args[2:])
	case "keys":
		err = runKeys(ctx, os.Args[2:])
	case "restore":
		err = runRestore(ctx, os.Args[2:])
	case "import-bundle":
		err = runImportBundle(ctx, os.Args[2:])
	case "user":
		err = runUser(ctx, os.Args[2:])
	case "version":
		fmt.Println("budde-workspace", version)
	default:
		printUsage()
		os.Exit(1)
	}
	if err != nil {
		logger.Error("command failed", "err", err)
		os.Exit(1)
	}
}

func runServe(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.LoadFromEnv()
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return errors.New("BUDDE_DATABASE_URL is required")
	}

	keys, err := security.LoadKeyRing(cfg.Profile, cfg.MasterKey, os.Getenv("BUDDE_MASTER_KEY_FILE"))
	if err != nil {
		return err
	}
	if keys.Ephemeral {
		logger.Warn("BUDDE_MASTER_KEY not set; using ephemeral development key")
	}

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	blobs, err := blobstore.NewLocalStore(cfg.BlobRoot)
	if err != nil {
		return err
	}

	txr := postgres.NewTxRunner(pool)
	reg := metrics.NewRegistry()
	reg.SetVersion(version)
	broker := realtime.NewBroker(pool, cfg.DatabaseURL, logger)
	hooks := &compositeHooks{}
	authSvc := auth.NewService(txr, keys)
	spaceSvc := workspace.NewSpaceService(txr, broker, hooks)
	nodeSvc := workspace.NewNodeService(txr, broker, blobs, hooks)
	mediaSvc := editor.NewMediaService(txr, blobs)
	artifactSvc, err := editor.NewArtifactService(txr, blobs, keys, broker, cfg.StagingRoot, cfg.AppPublicOrigin, cfg.SandboxPublicOrigin)
	if err != nil {
		return err
	}
	artifactSvc.SetSharePublicOrigin(cfg.SharePublicOrigin)
	artifactSvc.SetShareSandboxPublicOrigin(cfg.EffectiveShareSandboxOrigin())
	lifecycleSvc := lifecycle.NewService(txr, nodeSvc, broker)
	shareSvc := egress.NewShareService(txr, blobs, keys, broker, artifactSvc, reg, cfg.SharePublicOrigin)
	pubSvc, err := egress.NewPublishService(txr, blobs, keys, broker, reg, cfg.Profile, cfg.SharePublicOrigin, cfg.PublishAllowedCIDRs)
	if err != nil {
		return err
	}
	secretSvc, err := secretapp.NewService(txr, keys, cfg.PublishAllowedCIDRs)
	if err != nil {
		return err
	}
	canvasSvc := editor.NewCanvasService(txr, broker)
	mcpSvc := mcp.NewService(txr, spaceSvc, nodeSvc, artifactSvc, lifecycleSvc, broker, cfg.AppPublicOrigin)
	mcpSvc.SetBlobStore(blobs)
	mcpSvc.SetCanvasService(canvasSvc)
	mcpSvc.SetEgressServices(shareSvc, pubSvc)
	mcpSvc.SetSecretService(secretSvc)
	syncSvc, err := syncsvc.NewService(txr, blobs, keys, cfg.SyncAllowedCIDRs, cfg.AllowedLocalSyncRoots, migrations.LatestSchemaVersion)
	if err != nil {
		return err
	}
	exportSvc, err := portability.NewExportService(txr, blobs, cfg.StagingRoot)
	if err != nil {
		return err
	}
	importSvc, err := portability.NewImportService(txr, blobs, cfg.StagingRoot)
	if err != nil {
		return err
	}
	hooks.lifecycle = lifecycleSvc
	hooks.mcp = mcpSvc
	hooks.shares = shareSvc
	hooks.sync = syncSvc
	emitOutbox := func(c context.Context, tx pgx.Tx, spaceID, entityType, entityID, eventType string) error {
		return syncSvc.EmitOutboxTx(c, tx, spaceID, nil, entityType, entityID, eventType)
	}
	canvasSvc.SetOutboxHook(emitOutbox)
	artifactSvc.SetOutboxHook(emitOutbox)
	secretSvc.SetOutboxHook(emitOutbox)
	mcpHandler := httpmcp.NewHandler(mcpSvc, cfg.AppPublicOrigin)
	mcpHandler.SetTrustedProxies(cfg.TrustedProxyCIDRs)
	mcpHandler.SetMetrics(reg)

	listenCtx, listenCancel := context.WithCancel(ctx)
	defer listenCancel()
	go broker.RunListenLoop(listenCtx)
	go pubSvc.Run(listenCtx)
	go syncSvc.RunScheduler(listenCtx)

	var drained atomic.Bool
	appHandler := reg.InstrumentHTTP("app", httpapp.NewHandler(httpapp.Dependencies{
		Config:     cfg,
		Logger:     logger,
		Auth:       authSvc,
		Spaces:     spaceSvc,
		Nodes:      nodeSvc,
		Media:      mediaSvc,
		Artifacts:  artifactSvc,
		Canvas:     canvasSvc,
		Lifecycle:  lifecycleSvc,
		Shares:     shareSvc,
		Publish:    pubSvc,
		Secrets:    secretSvc,
		Sync:       syncSvc,
		Exports:    exportSvc,
		Imports:    importSvc,
		MCP:        mcpSvc,
		MCPHandler: mcpHandler,
		Broker:     broker,
		WebDist:    os.Getenv("BUDDE_WEB_DIST"),
	}))
	shareHandler := reg.InstrumentHTTP("share", httpshare.NewHandlerWithSandbox(cfg.SharePublicOrigin, cfg.EffectiveShareSandboxOrigin(), cfg.TrustedProxyCIDRs, shareSvc, pubSvc))
	sbxHandler := reg.InstrumentHTTP("sandbox", httpsandbox.NewHandler(artifactSvc))
	opsCollector := newOpsDomainCollector(pool)
	opsHandler := httpops.NewHandler(httpops.ReadinessChecker{
		Version:         version,
		PingDB:          func(c context.Context) error { return pool.Ping(c) },
		BlobRoot:        cfg.BlobRoot,
		Registry:        reg,
		IsDrained:       drained.Load,
		CollectSnapshot: opsCollector.Collect,
	})

	appSrv := &http.Server{
		Addr:              cfg.AppListen,
		Handler:           appHandler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	shareSrv := &http.Server{
		Addr:              cfg.ShareListen,
		Handler:           shareHandler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      180 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	sbxSrv := &http.Server{
		Addr:              cfg.SandboxListen,
		Handler:           sbxHandler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      180 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	opsSrv := &http.Server{
		Addr:              cfg.OpsListen,
		Handler:           opsHandler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 4)
	go func() {
		logger.Info("workspace listener started", "addr", cfg.AppListen, "profile", cfg.Profile)
		if err := appSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("app listener: %w", err)
		}
	}()
	go func() {
		logger.Info("share gateway listener started", "addr", cfg.ShareListen)
		if err := shareSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("share listener: %w", err)
		}
	}()
	go func() {
		logger.Info("sandbox listener started", "addr", cfg.SandboxListen)
		if err := sbxSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("sandbox listener: %w", err)
		}
	}()
	go func() {
		logger.Info("ops listener started", "addr", cfg.OpsListen)
		if err := opsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("ops listener: %w", err)
		}
	}()

	select {
	case <-ctx.Done():
		drained.Store(true)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = appSrv.Shutdown(shutdownCtx)
		_ = shareSrv.Shutdown(shutdownCtx)
		_ = sbxSrv.Shutdown(shutdownCtx)
		_ = opsSrv.Shutdown(shutdownCtx)
		listenCancel()
		return nil
	case err := <-errCh:
		drained.Store(true)
		listenCancel()
		return err
	}
}

func runMigrate(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: budde migrate <up|status>")
	}
	dsn := os.Getenv("BUDDE_DATABASE_URL")
	if dsn == "" {
		return errors.New("BUDDE_DATABASE_URL is required")
	}
	switch args[0] {
	case "up":
		return postgres.MigrateUp(ctx, dsn)
	case "status":
		return postgres.MigrateStatus(ctx, dsn)
	default:
		return fmt.Errorf("unknown migrate subcommand: %q", args[0])
	}
}

func runKeys(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: budde keys <generate|rotate>")
	}
	switch args[0] {
	case "generate":
		var key [32]byte
		if _, err := rand.Read(key[:]); err != nil {
			return err
		}
		fmt.Println(base64.StdEncoding.EncodeToString(key[:]))
		return nil
	case "rotate":
		fs := flag.NewFlagSet("keys rotate", flag.ContinueOnError)
		fromKEK := fs.String("from-kek", "", "source kek_id")
		toKEK := fs.String("to-kek", "", "target kek_id")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *fromKEK == "" || *toKEK == "" {
			return errors.New("both --from-kek and --to-kek are required")
		}
		profile := config.Profile(strings.TrimSpace(os.Getenv("BUDDE_PROFILE")))
		if profile == "" {
			profile = config.ProfileA
		}
		dbURL := strings.TrimSpace(os.Getenv("BUDDE_DATABASE_URL"))
		if dbURL == "" {
			return errors.New("BUDDE_DATABASE_URL is required")
		}
		keys, err := security.LoadKeyRing(profile, os.Getenv("BUDDE_MASTER_KEY"), os.Getenv("BUDDE_MASTER_KEY_FILE"))
		if err != nil {
			return err
		}
		if keys.Ephemeral {
			return errors.New("BUDDE_MASTER_KEY or BUDDE_MASTER_KEY_FILE is required for key rotation")
		}
		pool, err := postgres.NewPool(ctx, dbURL)
		if err != nil {
			return err
		}
		defer pool.Close()

		tx, err := pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()

		rotated := 0
		// Rewrap publish_targets secrets atomically.
		rows, err := tx.Query(ctx, `SELECT id, signing_secret_enc, bearer_token_enc FROM publish_targets FOR UPDATE`)
		if err != nil {
			return fmt.Errorf("query publish_targets: %w", err)
		}
		type ptRow struct {
			id   string
			s, b []byte
		}
		var ptList []ptRow
		for rows.Next() {
			var r ptRow
			if err := rows.Scan(&r.id, &r.s, &r.b); err != nil {
				rows.Close()
				return fmt.Errorf("scan publish_targets: %w", err)
			}
			ptList = append(ptList, r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("iterate publish_targets: %w", err)
		}
		rows.Close()
		for _, r := range ptList {
			if len(r.s) > 0 {
				nw, ch, e := keys.RewrapEnvelope("publish_targets", r.id, "signing_secret_enc", *fromKEK, *toKEK, r.s)
				if e != nil {
					return fmt.Errorf("rewrap publish_targets.%s.signing_secret_enc: %w", r.id, e)
				}
				if ch {
					if _, e := tx.Exec(ctx, `UPDATE publish_targets SET signing_secret_enc=$2, updated_at=NOW() WHERE id=$1`, r.id, nw); e != nil {
						return fmt.Errorf("update publish_targets.%s.signing_secret_enc: %w", r.id, e)
					}
					rotated++
				}
			}
			if len(r.b) > 0 {
				nw, ch, e := keys.RewrapEnvelope("publish_targets", r.id, "bearer_token_enc", *fromKEK, *toKEK, r.b)
				if e != nil {
					return fmt.Errorf("rewrap publish_targets.%s.bearer_token_enc: %w", r.id, e)
				}
				if ch {
					if _, e := tx.Exec(ctx, `UPDATE publish_targets SET bearer_token_enc=$2, updated_at=NOW() WHERE id=$1`, r.id, nw); e != nil {
						return fmt.Errorf("update publish_targets.%s.bearer_token_enc: %w", r.id, e)
					}
					rotated++
				}
			}
		}

		// Rewrap Layer-1 storage_endpoints configs atomically.
		epRows, err := tx.Query(ctx, `SELECT id, driver_config_encrypted FROM storage_endpoints FOR UPDATE`)
		if err != nil {
			return fmt.Errorf("query storage_endpoints: %w", err)
		}
		type epRow struct {
			id string
			c  []byte
		}
		var epList []epRow
		for epRows.Next() {
			var r epRow
			if err := epRows.Scan(&r.id, &r.c); err != nil {
				epRows.Close()
				return fmt.Errorf("scan storage_endpoints: %w", err)
			}
			epList = append(epList, r)
		}
		if err := epRows.Err(); err != nil {
			epRows.Close()
			return fmt.Errorf("iterate storage_endpoints: %w", err)
		}
		epRows.Close()
		for _, r := range epList {
			if len(r.c) > 1 {
				nw, ch, e := keys.RewrapEnvelope("storage_endpoints", r.id, "driver_config_encrypted", *fromKEK, *toKEK, r.c)
				if e != nil {
					return fmt.Errorf("rewrap storage_endpoints.%s.driver_config_encrypted: %w", r.id, e)
				}
				if ch {
					if _, e := tx.Exec(ctx, `UPDATE storage_endpoints SET driver_config_encrypted=$2, updated_at=NOW() WHERE id=$1`, r.id, nw); e != nil {
						return fmt.Errorf("update storage_endpoints.%s.driver_config_encrypted: %w", r.id, e)
					}
					rotated++
				}
			}
		}

		// Rewrap legacy sync_targets configs atomically.
		sRows, err := tx.Query(ctx, `SELECT id, driver_config_encrypted FROM sync_targets FOR UPDATE`)
		if err != nil {
			return fmt.Errorf("query sync_targets: %w", err)
		}
		type stRow struct {
			id string
			c  []byte
		}
		var stList []stRow
		for sRows.Next() {
			var r stRow
			if err := sRows.Scan(&r.id, &r.c); err != nil {
				sRows.Close()
				return fmt.Errorf("scan sync_targets: %w", err)
			}
			stList = append(stList, r)
		}
		if err := sRows.Err(); err != nil {
			sRows.Close()
			return fmt.Errorf("iterate sync_targets: %w", err)
		}
		sRows.Close()
		for _, r := range stList {
			if len(r.c) > 1 {
				nw, ch, e := keys.RewrapEnvelope("sync_targets", r.id, "driver_config_encrypted", *fromKEK, *toKEK, r.c)
				if e != nil {
					return fmt.Errorf("rewrap sync_targets.%s.driver_config_encrypted: %w", r.id, e)
				}
				if ch {
					if _, e := tx.Exec(ctx, `UPDATE sync_targets SET driver_config_encrypted=$2, updated_at=NOW() WHERE id=$1`, r.id, nw); e != nil {
						return fmt.Errorf("update sync_targets.%s.driver_config_encrypted: %w", r.id, e)
					}
					rotated++
				}
			}
		}

		// Rewrap workspace_secrets values atomically.
		wsRows, err := tx.Query(ctx, `SELECT id, value_encrypted FROM workspace_secrets FOR UPDATE`)
		if err != nil {
			return fmt.Errorf("query workspace_secrets: %w", err)
		}
		type wsRow struct {
			id string
			v  []byte
		}
		var wsList []wsRow
		for wsRows.Next() {
			var r wsRow
			if err := wsRows.Scan(&r.id, &r.v); err != nil {
				wsRows.Close()
				return fmt.Errorf("scan workspace_secrets: %w", err)
			}
			wsList = append(wsList, r)
		}
		if err := wsRows.Err(); err != nil {
			wsRows.Close()
			return fmt.Errorf("iterate workspace_secrets: %w", err)
		}
		wsRows.Close()
		for _, r := range wsList {
			if len(r.v) > 1 {
				nw, ch, e := keys.RewrapEnvelope("workspace_secrets", r.id, "value_encrypted", *fromKEK, *toKEK, r.v)
				if e != nil {
					return fmt.Errorf("rewrap workspace_secrets.%s.value_encrypted: %w", r.id, e)
				}
				if ch {
					if _, e := tx.Exec(ctx, `UPDATE workspace_secrets SET value_encrypted=$2, updated_at=NOW() WHERE id=$1`, r.id, nw); e != nil {
						return fmt.Errorf("update workspace_secrets.%s.value_encrypted: %w", r.id, e)
					}
					rotated++
				}
			}
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit key rotation: %w", err)
		}
		fmt.Printf("rewrapped %d envelope column(s) from %s to %s\n", rotated, *fromKEK, *toKEK)
		return nil
	default:
		return fmt.Errorf("unknown keys subcommand: %q", args[0])
	}
}

func runRestore(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: budde restore <verify|apply>")
	}
	fs := flag.NewFlagSet("restore "+args[0], flag.ContinueOnError)
	localRoot := fs.String("local-dir", "", "local snapshot root directory")
	manifestKey := fs.String("manifest", "", "optional manifest key")
	ageKeyFile := fs.String("age-identity-file", "", "optional age private identity file")
	masterKeyFile := fs.String("master-key-file", "", "master key file for lossless credential restore")
	resetCreds := fs.Bool("reset-encrypted-credentials", false, "wipe encrypted credentials and pause targets")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *localRoot == "" {
		return errors.New("--local-dir is required")
	}
	drv, err := storage.NewLocalFSDriver(*localRoot, []string{*localRoot})
	if err != nil {
		return err
	}
	defer drv.Close()
	opts := syncsvc.RestoreOptions{
		Driver:               drv,
		ManifestKey:          *manifestKey,
		AgeIdentityFile:      *ageKeyFile,
		CurrentSchemaVersion: migrations.LatestSchemaVersion,
		TargetDatabaseURL:    os.Getenv("BUDDE_DATABASE_URL"),
		MasterKeyFile:        *masterKeyFile,
		ResetEncryptedCreds:  *resetCreds,
	}
	switch args[0] {
	case "verify":
		man, _, err := syncsvc.VerifySnapshot(ctx, opts)
		if err != nil {
			return err
		}
		fmt.Printf("verified snapshot %s (schema=%d, encryption=%s, assets=%d)\n", man.SnapshotID, man.SchemaMigrationVersion, man.EncryptionMode, len(man.Assets))
		return nil
	case "apply":
		if opts.TargetDatabaseURL == "" {
			return errors.New("BUDDE_DATABASE_URL is required for restore apply")
		}
		blobs, err := blobstore.NewLocalStore(envDefault("BUDDE_BLOB_ROOT", "./data/blobs"))
		if err != nil {
			return err
		}
		opts.BlobStore = blobs
		man, err := syncsvc.ApplySnapshot(ctx, opts)
		if err != nil {
			return err
		}
		fmt.Printf("restored snapshot %s cleanly\n", man.SnapshotID)
		return nil
	default:
		return fmt.Errorf("unknown restore subcommand: %q", args[0])
	}
}

func envDefault(key, fb string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fb
}

func runUser(ctx context.Context, args []string) error {
	if len(args) < 1 {
		return errors.New("usage: budde user <init|reset-password>")
	}
	dsn := os.Getenv("BUDDE_DATABASE_URL")
	if dsn == "" {
		return errors.New("BUDDE_DATABASE_URL is required")
	}
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	keys, err := security.LoadKeyRing(config.ProfileA, os.Getenv("BUDDE_MASTER_KEY"), os.Getenv("BUDDE_MASTER_KEY_FILE"))
	if err != nil {
		return err
	}
	svc := auth.NewService(postgres.NewTxRunner(pool), keys)

	switch args[0] {
	case "init":
		fs := flag.NewFlagSet("user init", flag.ContinueOnError)
		email := fs.String("email", os.Getenv("BUDDE_OWNER_EMAIL"), "owner email")
		name := fs.String("name", os.Getenv("BUDDE_OWNER_NAME"), "owner display name")
		password := fs.String("password", os.Getenv("BUDDE_OWNER_PASSWORD"), "owner password")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *name == "" {
			*name = "Owner"
		}
		u, err := svc.InitUser(ctx, *email, *name, *password)
		if err != nil {
			return err
		}
		fmt.Printf("initialized owner %s (%s)\n", u.Email, u.ID)
		return nil
	case "reset-password":
		fs := flag.NewFlagSet("user reset-password", flag.ContinueOnError)
		email := fs.String("email", os.Getenv("BUDDE_OWNER_EMAIL"), "owner email")
		password := fs.String("password", os.Getenv("BUDDE_OWNER_PASSWORD"), "new owner password")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if err := svc.ResetPassword(ctx, *email, *password); err != nil {
			return err
		}
		fmt.Printf("password reset and active sessions revoked for %s\n", *email)
		return nil
	default:
		return fmt.Errorf("unknown user subcommand: %q", args[0])
	}
}

func runImportBundle(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("import-bundle", flag.ContinueOnError)
	dir := fs.String("dir", "", "local Portable Workspace Bundle directory path")
	importerType := fs.String("importer-type", "portable_bundle", "importer type: portable_bundle | markdown_folder")
	targetSpaceID := fs.String("target-space-id", "", "optional existing target space ULID (overrides bundle spaces)")
	conflictPolicy := fs.String("conflict-policy", "skip", "conflict policy: skip | rename_suffix | update_existing")
	idempotencyKey := fs.String("idempotency-key", "", "optional idempotency key for commit")
	commit := fs.Bool("commit", false, "commit the dry-run plan immediately after preflight succeeds")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*dir) == "" {
		return errors.New("--dir is required")
	}
	dsn := os.Getenv("BUDDE_DATABASE_URL")
	if dsn == "" {
		return errors.New("BUDDE_DATABASE_URL is required")
	}
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	blobs, err := blobstore.NewLocalStore(envDefault("BUDDE_BLOB_ROOT", "./data/blobs"))
	if err != nil {
		return err
	}
	stagingRoot := envDefault("BUDDE_STAGING_ROOT", "./data/staging")
	impSvc, err := portability.NewImportService(postgres.NewTxRunner(pool), blobs, stagingRoot)
	if err != nil {
		return err
	}

	var tgtPtr *string
	if t := strings.TrimSpace(*targetSpaceID); t != "" {
		tgtPtr = &t
	}
	report, err := impSvc.DryRunDir(ctx, *importerType, tgtPtr, *dir)
	if err != nil {
		return err
	}
	repBytes, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(repBytes))
	if !*commit {
		return nil
	}

	var ownerID string
	if err := pool.QueryRow(ctx, `SELECT id FROM users ORDER BY created_at ASC LIMIT 1`).Scan(&ownerID); err != nil {
		return fmt.Errorf("resolve owner user: %w", err)
	}
	batch, err := impSvc.Commit(ctx, portability.CommitRequest{
		PlanID:         report.PlanID,
		IdempotencyKey: strings.TrimSpace(*idempotencyKey),
		TargetSpaceID:  tgtPtr,
		ConflictPolicy: *conflictPolicy,
	}, ownerID)
	if err != nil {
		return err
	}
	batchBytes, _ := json.MarshalIndent(batch, "", "  ")
	fmt.Println(string(batchBytes))
	return nil
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: budde <serve|migrate|keys|restore|import-bundle|user|version>")
}

type opsDomainCollector struct {
	pool *pgxpool.Pool

	mu          sync.Mutex
	cachedAt    time.Time
	cachedStats metrics.ScrapeSnapshot
	hasCached   bool
}

func newOpsDomainCollector(pool *pgxpool.Pool) *opsDomainCollector {
	return &opsDomainCollector{pool: pool}
}

func (c *opsDomainCollector) Collect(ctx context.Context) metrics.ScrapeSnapshot {
	var snap metrics.ScrapeSnapshot
	if c == nil || c.pool == nil {
		return snap
	}
	st := c.pool.Stat()
	snap.HasDBPool = true
	snap.DBPoolAcquired = st.AcquiredConns()
	snap.DBPoolIdle = st.IdleConns()
	snap.DBPoolTotal = st.TotalConns()
	snap.DBPoolMax = st.MaxConns()

	c.mu.Lock()
	if c.hasCached && time.Since(c.cachedAt) < 30*time.Second {
		cached := c.cachedStats
		c.mu.Unlock()
		snap.HasDomain = true
		snap.SpacesActive = cached.SpacesActive
		snap.NodesMarkdown = cached.NodesMarkdown
		snap.NodesHTMLArtifact = cached.NodesHTMLArtifact
		snap.NodesSealed = cached.NodesSealed
		snap.MediaBlobsActive = cached.MediaBlobsActive
		snap.MediaBlobsBytes = cached.MediaBlobsBytes
		snap.SyncTargetsEnabled = cached.SyncTargetsEnabled
		snap.SyncTargetsDegraded = cached.SyncTargetsDegraded
		snap.SyncLastRunSuccess = cached.SyncLastRunSuccess
		snap.SyncLastSuccessUnix = cached.SyncLastSuccessUnix
		snap.SyncRunsFailed24h = cached.SyncRunsFailed24h
		return snap
	}
	c.mu.Unlock()

	qCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()

	var dom metrics.ScrapeSnapshot
	const q = `
SELECT
  (SELECT COUNT(*) FROM spaces WHERE status <> 'trashed'),
  (SELECT COUNT(*) FROM nodes WHERE deleted_at IS NULL AND node_kind = 'markdown'),
  (SELECT COUNT(*) FROM nodes WHERE deleted_at IS NULL AND node_kind = 'html_artifact'),
  (SELECT COUNT(*) FROM nodes WHERE deleted_at IS NULL AND encryption_mode <> 'none'),
  (SELECT COUNT(*) FROM media_blobs WHERE gc_state = 'active'),
  (SELECT COALESCE(SUM(byte_size), 0) FROM media_blobs WHERE gc_state = 'active'),
  (SELECT COUNT(*) FROM sync_targets WHERE enabled = TRUE),
  (SELECT COUNT(*) FROM sync_targets WHERE enabled = TRUE AND status IN ('degraded', 'auth_error')),
  (SELECT CASE WHEN EXISTS (
      SELECT 1 FROM sync_targets t
      CROSS JOIN LATERAL (
          SELECT status FROM sync_runs r
          WHERE r.target_id = t.id AND r.finished_at IS NOT NULL
          ORDER BY r.started_at DESC LIMIT 1
      ) latest
      WHERE t.enabled = TRUE AND latest.status IN ('failed', 'partial_failed')
  ) THEN 0 ELSE 1 END),
  (SELECT COALESCE(EXTRACT(EPOCH FROM MAX(finished_at))::double precision, 0) FROM sync_runs WHERE status = 'succeeded'),
  (SELECT COUNT(*) FROM sync_runs WHERE status IN ('failed', 'partial_failed') AND started_at >= NOW() - INTERVAL '24 hours')`

	err := c.pool.QueryRow(qCtx, q).Scan(
		&dom.SpacesActive,
		&dom.NodesMarkdown,
		&dom.NodesHTMLArtifact,
		&dom.NodesSealed,
		&dom.MediaBlobsActive,
		&dom.MediaBlobsBytes,
		&dom.SyncTargetsEnabled,
		&dom.SyncTargetsDegraded,
		&dom.SyncLastRunSuccess,
		&dom.SyncLastSuccessUnix,
		&dom.SyncRunsFailed24h,
	)
	if err == nil {
		c.mu.Lock()
		c.cachedStats = dom
		c.cachedAt = time.Now()
		c.hasCached = true
		c.mu.Unlock()

		snap.HasDomain = true
		snap.SpacesActive = dom.SpacesActive
		snap.NodesMarkdown = dom.NodesMarkdown
		snap.NodesHTMLArtifact = dom.NodesHTMLArtifact
		snap.NodesSealed = dom.NodesSealed
		snap.MediaBlobsActive = dom.MediaBlobsActive
		snap.MediaBlobsBytes = dom.MediaBlobsBytes
		snap.SyncTargetsEnabled = dom.SyncTargetsEnabled
		snap.SyncTargetsDegraded = dom.SyncTargetsDegraded
		snap.SyncLastRunSuccess = dom.SyncLastRunSuccess
		snap.SyncLastSuccessUnix = dom.SyncLastSuccessUnix
		snap.SyncRunsFailed24h = dom.SyncRunsFailed24h
	}
	return snap
}
