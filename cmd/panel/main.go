package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/amrylil/dockpilot/internal/api"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/version"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Println(version.String())
			return
		}
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	if err := cfg.EnsureDirs(); err != nil {
		logger.Error("failed to prepare runtime directories", "error", err)
		os.Exit(1)
	}

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		logger.Error("failed to open database", "error", err, "path", cfg.DBPath)
		os.Exit(1)
	}
	defer func() {
		if err := database.Close(); err != nil {
			logger.Error("failed to close database", "error", err)
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := db.Migrate(ctx, database); err != nil {
		cancel()
		logger.Error("failed to run database migrations", "error", err)
		os.Exit(1)
	}
	if err := db.Seed(ctx, database, cfg.AdminUser, cfg.AdminPass, logger); err != nil {
		cancel()
		logger.Error("failed to seed database", "error", err)
		os.Exit(1)
	}
	cancel()

	dockerClient, err := docker.NewClient()
	if err != nil {
		logger.Warn("failed to initialize docker client; container operations disabled", "error", err)
		dockerClient = nil
	} else {
		defer func() {
			if closeErr := dockerClient.Close(); closeErr != nil {
				logger.Error("failed to close docker client", "error", closeErr)
			}
		}()
	}

	metricsCollector := metrics.NewCollector(cfg.DataDir, 1500*time.Millisecond)
	localExec := executor.NewLocalExecutor(dockerClient, metricsCollector)
	runnerMgr := runner.NewManager(database, cfg, localExec, logger)

	recoverCtx, recoverCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := runnerMgr.Recover(recoverCtx); err != nil {
		logger.Warn("failed to recover interrupted deployments", "error", err)
	}
	recoverCancel()

	apiServer := api.NewServer(database, cfg, localExec, runnerMgr, logger)
	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiServer.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		// Do not set a short WriteTimeout so long-lived SSE log streams stay open.
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting dockpilot server",
			"port", cfg.Port,
			"version", version.Version,
			"commit", version.Commit,
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("http server error", "error", err)
			os.Exit(1)
		}
	case <-sigCtx.Done():
		logger.Info("shutdown signal received, draining connections")
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}

	if err := runnerMgr.Shutdown(shutdownCtx); err != nil {
		logger.Warn("deployment runner shutdown timed out", "error", err)
	}

	logger.Info("dockpilot server stopped cleanly")
}
