// Package targets manages the servers that a project is deployed to.
package targets

import (
	"context"
	"database/sql"
	"errors"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/domains"
)

// Service carries out changes to targets.
type Service struct {
	db      *sql.DB
	cfg     *config.Config
	domains *domains.Manager
}

// NewService returns a Service.
func NewService(database *sql.DB, cfg *config.Config, domainMgr *domains.Manager) *Service {
	return &Service{db: database, cfg: cfg, domains: domainMgr}
}

// List returns the targets of a project, the primary one first.
func (s *Service) List(ctx context.Context, projectID int64) ([]db.Target, error) {
	return db.ListTargets(ctx, s.db, projectID)
}

// Get returns one target.
func (s *Service) Get(ctx context.Context, id int64) (*db.Target, error) {
	t, err := db.GetTargetByID(ctx, s.db, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.NotFound("target not found")
	}
	if err != nil {
		return nil, apperr.Internal("failed to load target", err)
	}
	return t, nil
}

// Create adds a target to a project. Settings missing from in come from the project.
func (s *Service) Create(ctx context.Context, project *db.Project, in Input) (*db.Target, error) {
	t, err := s.prepare(ctx, in, newTarget(project))
	if err != nil {
		return nil, err
	}
	created, err := db.CreateTarget(ctx, s.db, t)
	return created, saveError(err)
}

// Update changes existing as in describes.
func (s *Service) Update(ctx context.Context, existing *db.Target, in Input) (*db.Target, error) {
	t, err := s.prepare(ctx, in, *existing)
	if err != nil {
		return nil, err
	}
	if existing.IsPrimary {
		if err := checkPrimary(*existing, *t); err != nil {
			return nil, err
		}
	}
	updated, err := db.UpdateTarget(ctx, s.db, t)
	return updated, saveError(err)
}

// Delete removes a target. The containers on its server keep running.
func (s *Service) Delete(ctx context.Context, id int64) error {
	return saveError(db.DeleteTarget(ctx, s.db, id))
}

// TestTunnel checks that the Cloudflare Tunnel of a target is connected.
func (s *Service) TestTunnel(ctx context.Context, id int64) (string, error) {
	return s.domains.TestTargetTunnel(ctx, id)
}

// prepare validates in on top of base and returns the target to save.
func (s *Service) prepare(ctx context.Context, in Input, base db.Target) (*db.Target, error) {
	placed, err := place(in, base)
	if err != nil {
		return nil, err
	}
	node, err := db.GetNodeByID(ctx, s.db, placed.NodeID)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Invalid("selected node does not exist")
	}
	if err != nil {
		return nil, apperr.Internal("failed to verify node", err)
	}
	if in.WorkDir == "" && (base.ID == 0 || placed.NodeID != base.NodeID) {
		in.WorkDir = placed.WorkDir // it may not be allowed on this node
	}
	t, err := configure(in, placed, node.AppsDir(s.cfg.AllowedBaseDir))
	if err != nil {
		return nil, err
	}
	if t.TunnelID != base.TunnelID || t.NodeID != base.NodeID {
		if err := s.domains.CheckTunnel(ctx, t); errors.Is(err, domains.ErrTunnelInUse) {
			return nil, apperr.Conflict(err.Error())
		} else if err != nil {
			return nil, apperr.Internal("failed to verify tunnel", err)
		}
	}
	return t, nil
}

// saveError explains why the database refused a change.
func saveError(err error) error {
	switch {
	case errors.Is(err, db.ErrNotFound):
		return apperr.NotFound("target not found")
	case errors.Is(err, db.ErrConflict):
		return apperr.Conflict("target with the same name already exists in this project")
	case errors.Is(err, db.ErrComposeNameInUse), errors.Is(err, db.ErrWorkDirInUse),
		errors.Is(err, db.ErrPrimaryTargetProtected), errors.Is(err, db.ErrTargetHasDomains):
		return apperr.Conflict(err.Error())
	default:
		return err
	}
}
