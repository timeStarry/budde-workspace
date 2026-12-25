package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/timeStarry/budde-workspace/internal/config"
	"github.com/timeStarry/budde-workspace/internal/infra/postgres"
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
		err = runUser(os.Args[2:])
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
	appSrv := &http.Server{Addr: cfg.AppListen, Handler: httpapp.NewHandler(), ReadHeaderTimeout: 10 * time.Second}
	sbxSrv := &http.Server{Addr: cfg.SandboxListen, Handler: httpsandbox.NewHandler(), ReadHeaderTimeout: 10 * time.Second}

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
		return nil
	case err := <-errCh:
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

func runUser(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: budde user <init|reset-password|disable-mfa>")
	}
	return fmt.Errorf("user subcommand %q is scheduled for M1 auth implementation slice", args[0])
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "usage: budde <serve|migrate|keys|user|version>")
}
