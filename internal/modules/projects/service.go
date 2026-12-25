// Package projects manages the projects of the panel: what they are allowed to look like (rules.go),
// what happens when they change (service.go), and their HTTP API (handler.go).
package projects

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/domains"
	"github.com/amrylil/dockpilot/internal/executor"
)

const maxActionOutputLines = 500

// Service carries out changes to projects. Its errors are an apperr.Error if the user should see
// their message.
type Service struct {
	db      *sql.DB
	cfg     *config.Config
	exec    executor.Executor // nil without Docker
	domains *domains.Manager
	logger  *slog.Logger
}

// NewService returns a Service. exec can be nil, which disables everything that needs Docker.
func NewService(database *sql.DB, cfg *config.Config, exec executor.Executor, domainMgr *domains.Manager, logger *slog.Logger) *Service {
	return &Service{db: database, cfg: cfg, exec: exec, domains: domainMgr, logger: logger}
}

// List returns all projects.
func (s *Service) List(ctx context.Context) ([]db.Project, error) {
	return db.ListProjects(ctx, s.db)
}

// Get returns one project.
func (s *Service) Get(ctx context.Context, id int64) (*db.Project, error) {
	p, err := db.GetProjectByID(ctx, s.db, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.NotFound("project not found")
	}
	return p, err
}

// Exists returns an error if the project does not exist.
func (s *Service) Exists(ctx context.Context, id int64) error {
	exists, err := db.ProjectExists(ctx, s.db, id)
	if err != nil {
		return apperr.Internal("failed to verify project", err)
	}
	if !exists {
		return apperr.NotFound("project not found")
	}
	return nil
}

// Create saves a new project and generates its webhook secret.
func (s *Service) Create(ctx context.Context, in Input) (*db.Project, error) {
	p, err := s.prepare(ctx, in, db.Project{})
	if err != nil {
		return nil, err
	}
	if p.WebhookSecret, err = crypto.RandomHex(32); err != nil {
		return nil, apperr.Internal("failed to generate webhook secret", err)
	}
	created, err := db.CreateProject(ctx, s.db, p)
	return created, saveError(err)
}

// Update replaces the settings of existing with in.
func (s *Service) Update(ctx context.Context, existing *db.Project, in Input) (*db.Project, error) {
	p, err := s.prepare(ctx, in, *existing)
	if err != nil {
		return nil, err
	}
	if in.RotateWebhookSecret {
		if p.WebhookSecret, err = crypto.RandomHex(32); err != nil {
			return nil, apperr.Internal("failed to rotate webhook secret", err)
		}
	}
	updated, err := db.UpdateProject(ctx, s.db, p)
	return updated, saveError(err)
}

// Delete removes a project and its domains. A domain that cannot be removed from its provider does
// not stop this.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if list, err := db.ListDomains(ctx, s.db, &id); err == nil {
		for _, d := range list {
			_ = s.domains.RemoveDomain(ctx, d)
		}
	}
	return saveError(db.DeleteProject(ctx, s.db, id))
}

// prepare validates in and returns the project to save.
func (s *Service) prepare(ctx context.Context, in Input, existing db.Project) (*db.Project, error) {
	node, err := db.GetNodeByID(ctx, s.db, nodeID(in, existing))
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Invalid("selected node does not exist")
	}
	if err != nil {
		return nil, apperr.Internal("failed to verify node", err)
	}
	p, err := build(in, existing, node.AppsDir(s.cfg.AllowedBaseDir))
	if err != nil {
		return nil, err
	}
	if p.GitTokenEnc, err = s.secret(in.GitToken, in.ClearGitToken, p.GitTokenEnc); err != nil {
		return nil, apperr.Internal("failed to encrypt git_token", err)
	}
	if p.RegistryPassEnc, err = s.secret(in.RegistryPass, in.ClearRegistryPass, p.RegistryPassEnc); err != nil {
		return nil, apperr.Internal("failed to encrypt registry_pass", err)
	}

	if p.RegistryID > 0 {
		reg, err := db.GetRegistryByID(ctx, s.db, p.RegistryID)
		if errors.Is(err, db.ErrNotFound) {
			return nil, apperr.Invalid("selected registry does not exist")
		}
		if err != nil {
			return nil, apperr.Internal("failed to verify registry", err)
		}
		if err := checkImage(p, reg.Host); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// secret returns the encrypted value to store: none, a new one, or the current one.
func (s *Service) secret(value string, remove bool, current string) (string, error) {
	switch {
	case remove:
		return "", nil
	case value == "":
		return current, nil
	default:
		return crypto.Encrypt(value, s.cfg.MasterKey)
	}
}

// saveError explains why the database refused a change.
func saveError(err error) error {
	switch {
	case errors.Is(err, db.ErrNotFound):
		return apperr.NotFound("project not found")
	case errors.Is(err, db.ErrConflict):
		return apperr.Conflict("project with the same name or slug already exists")
	case errors.Is(err, db.ErrComposeNameInUse), errors.Is(err, db.ErrWorkDirInUse):
		return apperr.Conflict(err.Error())
	default:
		return err
	}
}

// Containers returns the containers of a project on its own node. It returns none if the node cannot
// be asked, so that a project can always be shown.
func (s *Service) Containers(ctx context.Context, p *db.Project) []docker.ContainerInfo {
	if s.exec == nil {
		return []docker.ContainerInfo{}
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	containers, err := executor.ForNode(s.exec, p.NodeID).ListContainers(ctx, p.Slug)
	if err != nil {
		s.logger.Warn("list project containers failed", "node_id", p.NodeID, "slug", p.Slug, "error", err)
	}
	if err != nil || containers == nil {
		return []docker.ContainerInfo{}
	}
	return containers
}

// ActionResult is the state of a project after an action, with the output of Compose.
type ActionResult struct {
	Status     string
	Containers []docker.ContainerInfo
	Output     []string
}

// ActionError is an action that Compose could not complete, with what it printed.
type ActionError struct {
	Action string
	Output []string
	Err    error
}

func (e *ActionError) Error() string { return "failed to execute " + e.Action + ": " + e.Err.Error() }
func (e *ActionError) Unwrap() error { return e.Err }

// RunAction starts, stops, or restarts the containers of a project.
func (s *Service) RunAction(ctx context.Context, id int64, action string) (*ActionResult, error) {
	if !docker.ValidAction(action) {
		return nil, apperr.Invalid("unsupported action: must be start, stop, or restart")
	}
	if s.exec == nil {
		return nil, apperr.Unavailable("executor unavailable")
	}
	p, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if p.NodeID <= 1 {
		if err := docker.ValidateComposeWorkspace(p.WorkDir, p.ComposeFile); err != nil {
			return nil, apperr.Invalid(err.Error())
		}
	}

	var mu sync.Mutex
	output := make([]string, 0)
	collect := func(line string) {
		mu.Lock()
		defer mu.Unlock()
		if len(output) < maxActionOutputLines {
			output = append(output, line)
		}
	}
	if err := executor.ForNode(s.exec, p.NodeID).ProjectAction(ctx, p, action, collect); err != nil {
		_ = db.UpdateProjectStatus(ctx, s.db, p.ID, "error")
		s.logger.Error("project action failed", "project_id", p.ID, "action", action, "error", err)
		return nil, &ActionError{Action: action, Output: output, Err: err}
	}

	containers := s.Containers(ctx, p)
	status := docker.DeriveProjectStatus(containers)
	if err := db.UpdateProjectStatus(ctx, s.db, p.ID, status); err != nil {
		s.logger.Warn("failed to update project status after action", "project_id", p.ID, "error", err)
	}
	return &ActionResult{Status: status, Containers: containers, Output: output}, nil
}
