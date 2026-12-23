// Package deployments starts deployments, rollbacks, and migrations, and shows their history. The
// work itself is done by internal/runner.
package deployments

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
)

// Service starts deployments and reads their history.
type Service struct {
	db     *sql.DB
	runner *runner.Manager
}

// NewService returns a Service.
func NewService(database *sql.DB, run *runner.Manager) *Service {
	return &Service{db: database, runner: run}
}

// DeployInput selects what a manual deployment ships, and where.
type DeployInput struct {
	ImageTag string `json:"image_tag"`
	// Branch deploys to every target that follows it; empty means the primary target's branch.
	Branch string `json:"branch"`
	// TargetIDs deploys to these targets only.
	TargetIDs []int64 `json:"target_ids"`
}

// Deploy starts a release of a project.
func (s *Service) Deploy(ctx context.Context, projectID int64, in DeployInput) ([]db.Deployment, error) {
	started, err := s.runner.EnqueueRelease(ctx, runner.DeployRequest{
		ProjectID:   projectID,
		TriggerType: "manual",
		ImageTag:    strings.TrimSpace(in.ImageTag),
		Branch:      strings.TrimSpace(in.Branch),
		TargetIDs:   in.TargetIDs,
	})
	return started, StartError(err)
}

// RollbackInput names the version to go back to: that of a deployment, or an image tag.
type RollbackInput struct {
	DeploymentID int64  `json:"deployment_id"`
	ImageTag     string `json:"image_tag"`
}

// Rollback starts a release that brings a project back to an earlier version.
func (s *Service) Rollback(ctx context.Context, projectID int64, in RollbackInput) ([]db.Deployment, error) {
	tag := strings.TrimSpace(in.ImageTag)
	if in.DeploymentID <= 0 && tag == "" {
		return nil, apperr.Invalid("deployment_id or image_tag is required")
	}
	if in.DeploymentID > 0 {
		to, err := db.GetDeploymentByID(ctx, s.db, in.DeploymentID)
		if errors.Is(err, db.ErrNotFound) {
			return nil, apperr.NotFound("target deployment not found")
		}
		if err != nil {
			return nil, apperr.Internal("failed to verify target deployment", err)
		}
		if err := checkRollback(to, projectID); err != nil {
			return nil, err
		}
	}
	started, err := s.runner.EnqueueRelease(ctx, runner.DeployRequest{
		ProjectID:                  projectID,
		TriggerType:                "rollback",
		ImageTag:                   tag,
		RollbackTargetDeploymentID: in.DeploymentID,
	})
	return started, StartError(err)
}

// RetryRelease deploys a release again to the targets where it failed.
func (s *Service) RetryRelease(ctx context.Context, id int64) ([]db.Deployment, error) {
	started, err := s.runner.RetryRelease(ctx, id)
	return started, StartError(err)
}

// RollbackRelease brings every target of a release back to it.
func (s *Service) RollbackRelease(ctx context.Context, id int64) ([]db.Deployment, error) {
	started, err := s.runner.RollbackRelease(ctx, id)
	return started, StartError(err)
}

// Migrate runs the database migration of a project on one target.
func (s *Service) Migrate(ctx context.Context, targetID int64) ([]db.Deployment, error) {
	started, err := s.runner.EnqueueMigration(ctx, targetID)
	return started, StartError(err)
}

// List returns deployments of a project with their steps, newest first, and how many there are.
func (s *Service) List(ctx context.Context, projectID int64, page Page) ([]db.Deployment, int, error) {
	found, total, err := db.ListDeploymentsByProject(ctx, s.db, projectID, page.Limit, page.Offset)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]*db.Deployment, len(found))
	for i := range found {
		rows[i] = &found[i]
	}
	return found, total, db.LoadDeploymentSteps(ctx, s.db, rows)
}

// Get returns one deployment with its steps.
func (s *Service) Get(ctx context.Context, id int64) (*db.Deployment, error) {
	d, err := db.GetDeploymentByID(ctx, s.db, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.NotFound("deployment not found")
	}
	if err != nil {
		return nil, err
	}
	// Read after the deployment row: a finished deployment then always comes with its final steps.
	return d, db.LoadDeploymentSteps(ctx, s.db, []*db.Deployment{d})
}

// Release is a release with what can still be done with it.
type Release struct {
	db.Release
	// RetryCount is the number of failed targets that a retry would deploy to.
	RetryCount int `json:"retry_count"`
	// RollbackCount is the number of targets that a rollback to this release would change.
	RollbackCount int `json:"rollback_count"`
}

// ListReleases returns releases of a project, newest first, and how many there are.
func (s *Service) ListReleases(ctx context.Context, projectID int64, page Page) ([]Release, int, error) {
	found, total, err := db.ListReleases(ctx, s.db, projectID, page.Limit, page.Offset)
	if err != nil {
		return nil, 0, err
	}
	project, err := db.GetProjectByID(ctx, s.db, projectID)
	if err != nil {
		return nil, 0, err
	}
	latest, err := db.LatestDeploymentIDs(ctx, s.db, projectID)
	if err != nil {
		return nil, 0, err
	}
	var rows []*db.Deployment
	for i := range found {
		for k := range found[i].Deployments {
			rows = append(rows, &found[i].Deployments[k])
		}
	}
	if err := db.LoadDeploymentSteps(ctx, s.db, rows); err != nil {
		return nil, 0, err
	}

	releases := make([]Release, 0, len(found))
	for _, r := range found {
		releases = append(releases, Release{
			Release:       r,
			RetryCount:    len(r.Retryable(latest)),
			RollbackCount: len(r.Restorable(project.DeployMode)),
		})
	}
	return releases, total, nil
}
