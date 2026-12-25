package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/timeStarry/budde-workspace/internal/app/auth"
	"github.com/timeStarry/budde-workspace/internal/app/editor"
	"github.com/timeStarry/budde-workspace/internal/app/egress"
	"github.com/timeStarry/budde-workspace/internal/app/lifecycle"
	"github.com/timeStarry/budde-workspace/internal/app/mcp"
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/metrics"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/transport/httpapp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpmcp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpops"
	"github.com/timeStarry/budde-workspace/internal/transport/httpsandbox"
	"github.com/timeStarry/budde-workspace/internal/transport/httpshare"
	"github.com/jackc/pgx/v5"
)

type compositeHooks struct {
	lifecycle *lifecycle.Service
	mcp       *mcp.Service
	shares    *egress.ShareService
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
		return h.mcp.OnSpaceTrashedTx(ctx, tx, spaceID)
	}
	return nil
}

func (h *compositeHooks) OnNodeCreatedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, parentID *string, actor workspace.Actor) error {
	if h.lifecycle != nil {
		return h.lifecycle.OnNodeCreatedPromoteParentTx(ctx, tx, spaceID, nodeID, parentID, actor)
	}
	return nil
}

func (h *compositeHooks) OnNodeContentSavedTx(ctx context.Context, tx pgx.Tx, spaceID, nodeID string, contentHashChanged bool) error {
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
		err = runKeys(os.Args[2:])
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
	lifecycleSvc := lifecycle.NewService(txr, nodeSvc, broker)
	shareSvc := egress.NewShareService(txr, blobs, keys, broker, artifactSvc, reg, cfg.SharePublicOrigin)
	pubSvc, err := egress.NewPublishService(txr, blobs, keys, broker, reg, cfg.Profile, cfg.SharePublicOrigin, cfg.PublishAllowedCIDRs)
	if err != nil {
		return err
	}
	mcpSvc := mcp.NewService(txr, spaceSvc, nodeSvc, artifactSvc, lifecycleSvc, broker, cfg.AppPublicOrigin)
	mcpSvc.SetEgressServices(shareSvc, pubSvc)
	hooks.lifecycle = lifecycleSvc
	hooks.mcp = mcpSvc
	hooks.shares = shareSvc
	mcpHandler := httpmcp.NewHandler(mcpSvc, cfg.AppPublicOrigin)

	listenCtx, listenCancel := context.WithCancel(ctx)
	defer listenCancel()
	go broker.RunListenLoop(listenCtx)
	go pubSvc.Run(listenCtx)

	drained := false
	appHandler := httpapp.NewHandler(httpapp.Dependencies{
		Config:     cfg,
		Logger:     logger,
		Auth:       authSvc,
		Spaces:     spaceSvc,
		Nodes:      nodeSvc,
		Media:      mediaSvc,
		Artifacts:  artifactSvc,
		Lifecycle:  lifecycleSvc,
		Shares:     shareSvc,
		Publish:    pubSvc,
		MCP:        mcpSvc,
		MCPHandler: mcpHandler,
		Broker:     broker,
		WebDist:    os.Getenv("BUDDE_WEB_DIST"),
	})
	shareHandler := httpshare.NewHandler(cfg.SharePublicOrigin, cfg.TrustedProxyCIDRs, shareSvc, pubSvc)
	sbxHandler := httpsandbox.NewHandler(artifactSvc)
	opsHandler := httpops.NewHandler(httpops.ReadinessChecker{
		PingDB:    func(c context.Context) error { return pool.Ping(c) },
		BlobRoot:  cfg.BlobRoot,
		Registry:  reg,
		IsDrained: func() bool { return drained },
	})

	appSrv := &http.Server{Addr: cfg.AppListen, Handler: appHandler, ReadHeaderTimeout: 10 * time.Second}
	shareSrv := &http.Server{Addr: cfg.ShareListen, Handler: shareHandler, ReadHeaderTimeout: 10 * time.Second}
	sbxSrv := &http.Server{Addr: cfg.SandboxListen, Handler: sbxHandler, ReadHeaderTimeout: 10 * time.Second}
	opsSrv := &http.Server{Addr: cfg.OpsListen, Handler: opsHandler, ReadHeaderTimeout: 10 * time.Second}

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
		drained = true
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = appSrv.Shutdown(shutdownCtx)
		_ = shareSrv.Shutdown(shutdownCtx)
		_ = sbxSrv.Shutdown(shutdownCtx)
		_ = opsSrv.Shutdown(shutdownCtx)
		listenCancel()
		return nil
	case err := <-errCh:
		drained = true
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

func runKeys(args []string) error {
	if len(args) < 1 || args[0] != "generate" {
		return errors.New("usage: budde keys generate")
	}
	var key [32]byte
	if _, err := rand.Read(key[:]); err != nil {
		return err
	}
	fmt.Println(base64.StdEncoding.EncodeToString(key[:]))
	return nil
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

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: budde <serve|migrate|keys|user|version>")
}
