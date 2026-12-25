// Package logs streams the logs of deployments, containers, and applications.
package logs

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/validate"
)

// Service opens log streams.
type Service struct {
	db     *sql.DB
	cfg    *config.Config
	exec   executor.Executor
	runner *runner.Manager
}

// NewService returns a Service.
func NewService(database *sql.DB, cfg *config.Config, exec executor.Executor, run *runner.Manager) *Service {
	return &Service{db: database, cfg: cfg, exec: exec, runner: run}
}

// Send passes an event to the client: "log", then "done" or "error" as the last one. It fails once
// the client is gone.
type Send func(event string, payload any) error

// Stream sends a log until it ends or ctx is canceled. Opening a stream reports what is wrong with the
// request; what goes wrong afterwards is sent as an event.
type Stream func(ctx context.Context, send Send)

// Deployment opens the log of a deployment, which is still written to while the deployment runs.
func (s *Service) Deployment(ctx context.Context, id int64, opts logtail.Options) (Stream, error) {
	d, err := db.GetDeploymentByID(ctx, s.db, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.NotFound("deployment not found")
	}
	if err != nil {
		return nil, apperr.Internal("failed to load deployment", err)
	}
	return func(ctx context.Context, send Send) { s.followDeployment(ctx, d, opts, send) }, nil
}

// Container opens the log of a container of project, named by its ID, short ID, or name.
func (s *Service) Container(ctx context.Context, project *db.Project, container string, opts logtail.Options) (Stream, error) {
	exec := executor.ForNode(s.exec, project.NodeID)
	containers, err := exec.ListContainers(ctx, project.Slug)
	if errors.Is(err, executor.ErrDockerUnavailable) {
		return nil, apperr.Unavailable("docker engine unavailable")
	}
	if err != nil {
		return nil, apperr.Internal("failed to list project containers", err)
	}
	for _, c := range containers {
		if c.ID == container || c.ShortID == container || c.Name == container {
			return tail(func(ctx context.Context, onEvent func(logtail.LogEvent)) error {
				return exec.StreamContainerLogs(ctx, project.Slug, c.ID, opts, onEvent)
			}), nil
		}
	}
	return nil, apperr.NotFound("container not found for this project")
}

// App opens the log file that is configured for project.
func (s *Service) App(ctx context.Context, project *db.Project, opts logtail.Options) (Stream, error) {
	if strings.TrimSpace(project.CustomLogPath) == "" {
		return nil, apperr.Invalid("custom_log_path is not configured for this project")
	}
	node, err := db.GetNodeByID(ctx, s.db, project.NodeID)
	if err != nil {
		return nil, apperr.Internal("failed to load node", err)
	}
	path, err := validate.AllowedPath(node.AppsDir(s.cfg.AllowedBaseDir), project.CustomLogPath)
	if err != nil {
		return nil, apperr.Invalid("invalid custom_log_path: " + err.Error())
	}
	return tail(func(ctx context.Context, onEvent func(logtail.LogEvent)) error {
		return executor.ForNode(s.exec, project.NodeID).StreamFileLogs(ctx, path, project.LogParserType, opts, onEvent)
	}), nil
}

// tail returns a Stream of what read reports.
func tail(read func(context.Context, func(logtail.LogEvent)) error) Stream {
	return func(ctx context.Context, send Send) {
		err := read(ctx, func(ev logtail.LogEvent) { _ = send("log", ev) })
		switch {
		case ctx.Err() != nil: // the client is gone
		case err != nil:
			_ = send("error", map[string]string{"error": err.Error()})
		default:
			_ = send("done", map[string]string{"status": "eof"})
		}
	}
}
