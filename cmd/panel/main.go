package main

import (
	"context"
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

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/api"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/modules/auth"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/version"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version", "-v":
			fmt.Println(version.String())
			return
		case "agent":
			runAgent(os.Args[2:], logger)
			return
		case "server":
			runServer(logger)
			return
		case "reset-password":
			if err := runResetPassword(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			return
		default:
			// Starting a second server by mistake would interrupt the deployments of the first one.
			fmt.Fprintf(os.Stderr, "unknown command %q; use server, agent, reset-password, or version\n", os.Args[1])
			os.Exit(2)
		}
	}

	runServer(logger)
}

func runAgent(args []string, logger *slog.Logger) {
	fs := flag.NewFlagSet("agent", flag.ExitOnError)
	serverURL := fs.String("server", strings.TrimSpace(os.Getenv("DOCKPILOT_SERVER_URL")), "DockPilot server URL (e.g. https://panel.example.com)")
	token := fs.String("token", strings.TrimSpace(os.Getenv("DOCKPILOT_AGENT_TOKEN")), "Node agent token")
	name := fs.String("name", strings.TrimSpace(os.Getenv("DOCKPILOT_AGENT_NAME")), "Optional agent host name")
	dataDir := fs.String("data-dir", strings.TrimSpace(os.Getenv("DOCKPILOT_AGENT_DATA_DIR")), "Host disk path to monitor (default /)")
	_ = fs.Parse(args)

	if strings.TrimSpace(*serverURL) == "" || strings.TrimSpace(*token) == "" {
		logger.Error("both --server (or DOCKPILOT_SERVER_URL) and --token (or DOCKPILOT_AGENT_TOKEN) are required")
		os.Exit(2)
	}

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

	diskPath := strings.TrimSpace(*dataDir)
	if diskPath == "" {
		diskPath = "/"
	}
	collector := metrics.NewCollector(diskPath, 1500*time.Millisecond)
	localExec := executor.NewLocalExecutor(dockerClient, collector)

	client, err := agent.NewClient(agent.ClientConfig{
		ServerURL: *serverURL,
		Token:     *token,
		Name:      *name,
		Version:   version.Version,
		Exec:      localExec,
		Logger:    logger,
	})
	if err != nil {
		logger.Error("failed to configure agent client", "error", err)
		os.Exit(1)
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("starting dockpilot agent", "server", *serverURL, "version", version.Version, "commit", version.Commit)
	if err := client.Run(sigCtx); err != nil && !errors.Is(err, context.Canceled) {
		logger.Error("agent exited with error", "error", err)
		os.Exit(1)
	}
	logger.Info("dockpilot agent stopped cleanly")
}

// runResetPassword prints a new password for a user who cannot sign in anymore. It works while the
// server is running.
func runResetPassword(args []string) error {
	fs := flag.NewFlagSet("reset-password", flag.ExitOnError)
	username := fs.String("user", "", "User to reset (default: the only user)")
	disableTwoFactor := fs.Bool("disable-2fa", false, "Also turn off two-factor authentication, for a lost authenticator")
	_ = fs.Parse(args)
	if fs.NArg() > 0 {
		return errors.New("reset-password takes no arguments; the new password is generated")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// Opening a missing database would create an empty one.
	if _, err := os.Stat(cfg.DBPath); err != nil {
		return fmt.Errorf("panel database: %w", err)
	}
	database, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() { _ = database.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// This binary may be newer than the server that last used the database.
	if err := db.Migrate(ctx, database); err != nil {
		return err
	}
	res, err := auth.ResetPassword(ctx, database, *username, *disableTwoFactor)
	if err != nil {
		return err
	}
	fmt.Printf("New password for %s: %s\n", res.Username, res.Password)
	if res.TwoFactor {
		fmt.Println("Two-factor authentication is still on. If the authenticator and recovery codes are lost, run this again with --disable-2fa.")
	}
	fmt.Println("All sessions of this user have ended. Sign in, then choose your own password on the Account page.")
	return nil
}

func runServer(logger *slog.Logger) {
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
	if err := db.MarkRemoteNodesOffline(ctx, database); err != nil {
		logger.Warn("failed to reset remote node statuses on startup", "error", err)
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
	hub := agent.NewHub(database, logger)
	resolver := executor.NewResolver(localExec, func(nodeID int64) executor.Executor {
		return agent.NewRemoteExecutor(hub, nodeID)
	})
	runnerMgr := runner.NewManager(database, cfg, resolver, logger)

	recoverCtx, recoverCancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := runnerMgr.Recover(recoverCtx); err != nil {
		logger.Warn("failed to recover interrupted deployments", "error", err)
	}
	recoverCancel()

	apiServer := api.NewServer(database, cfg, resolver, runnerMgr, logger)
	apiServer.SetAgentHub(hub)

	if cfg.PublicURL != "" {
		logger.Info("only webhooks and agents are served at the public address", "public_url", cfg.PublicURL)
	}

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

	hub.CloseAll()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}

	if err := runnerMgr.Shutdown(shutdownCtx); err != nil {
		logger.Warn("deployment runner shutdown timed out", "error", err)
	}

	logger.Info("dockpilot server stopped cleanly")
}
