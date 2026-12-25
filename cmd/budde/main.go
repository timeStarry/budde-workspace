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
	"github.com/timeStarry/budde-workspace/internal/app/workspace"
	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/infra/blobstore"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
	"github.com/timeStarry/budde-workspace/internal/infra/realtime"
	"github.com/timeStarry/budde-workspace/internal/infra/security"
	"github.com/timeStarry/budde-workspace/internal/transport/httpapp"
	"github.com/timeStarry/budde-workspace/internal/transport/httpsandbox"
)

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
	broker := realtime.NewBroker(pool, cfg.DatabaseURL, logger)
	authSvc := auth.NewService(txr, keys)
	spaceSvc := workspace.NewSpaceService(txr, broker, workspace.NoopHooks{})
	nodeSvc := workspace.NewNodeService(txr, broker, blobs, workspace.NoopHooks{})
	mediaSvc := editor.NewMediaService(txr, blobs)
	artifactSvc, err := editor.NewArtifactService(txr, blobs, keys, broker, cfg.StagingRoot, cfg.AppPublicOrigin, cfg.SandboxPublicOrigin)
	if err != nil {
		return err
	}

	listenCtx, listenCancel := context.WithCancel(ctx)
	defer listenCancel()
	go broker.RunListenLoop(listenCtx)

	appHandler := httpapp.NewHandler(httpapp.Dependencies{
		Config:    cfg,
		Logger:    logger,
		Auth:      authSvc,
		Spaces:    spaceSvc,
		Nodes:     nodeSvc,
		Media:     mediaSvc,
		Artifacts: artifactSvc,
		Broker:    broker,
		WebDist:   os.Getenv("BUDDE_WEB_DIST"),
	})
	sbxHandler := httpsandbox.NewHandler(artifactSvc)

	appSrv := &http.Server{Addr: cfg.AppListen, Handler: appHandler, ReadHeaderTimeout: 10 * time.Second}
	sbxSrv := &http.Server{Addr: cfg.SandboxListen, Handler: sbxHandler, ReadHeaderTimeout: 10 * time.Second}

	errCh := make(chan error, 2)
	go func() {
		logger.Info("workspace listener started", "addr", cfg.AppListen, "profile", cfg.Profile)
		if err := appSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("app listener: %w", err)
		}
	}()
	go func() {
		logger.Info("sandbox listener started", "addr", cfg.SandboxListen)
		if err := sbxSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("sandbox listener: %w", err)
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = appSrv.Shutdown(shutdownCtx)
		_ = sbxSrv.Shutdown(shutdownCtx)
		listenCancel()
		return nil
	case err := <-errCh:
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
