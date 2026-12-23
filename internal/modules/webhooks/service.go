// Package webhooks starts releases when GitHub, GitLab, or a CI job calls the panel. Checking and
// reading the calls themselves is the work of internal/webhook.
package webhooks

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/modules/deployments"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/webhook"
)

// Service handles calls whose sender is already verified.
type Service struct {
	db     *sql.DB
	runner *runner.Manager
}

// NewService returns a Service.
func NewService(database *sql.DB, run *runner.Manager) *Service {
	return &Service{db: database, runner: run}
}

// Project returns the project that a webhook URL belongs to.
func (s *Service) Project(ctx context.Context, slug string) (*db.Project, error) {
	project, err := db.GetProjectBySlug(ctx, s.db, strings.TrimSpace(slug))
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.NotFound("project not found")
	}
	if err != nil {
		return nil, apperr.Internal("failed to load project", err)
	}
	return project, nil
}

// PushResult is what a push led to: deployments, or the reason why there are none.
type PushResult struct {
	Started []db.Deployment
	Ignored string
}

// GitHubPush starts a release on every target that follows the pushed branch.
func (s *Service) GitHubPush(ctx context.Context, project *db.Project, body []byte) (*PushResult, error) {
	push, err := webhook.ParseGitHubPush(body)
	if err != nil {
		return nil, apperr.Invalid("invalid github push payload")
	}
	return s.deploy(ctx, project, push.Ref, runner.DeployRequest{
		CommitHash: push.CommitHash, CommitMessage: push.CommitMessage, ImageTag: push.ImageTag,
	})
}

// GitLabPush is GitHubPush for GitLab.
func (s *Service) GitLabPush(ctx context.Context, project *db.Project, body []byte) (*PushResult, error) {
	push, err := webhook.ParseGitLabPush(body)
	if err != nil {
		return nil, apperr.Invalid("invalid gitlab push payload")
	}
	return s.deploy(ctx, project, push.Ref, runner.DeployRequest{
		CommitHash: push.CommitHash, CommitMessage: push.CommitMessage, ImageTag: push.ImageTag,
	})
}

func (s *Service) deploy(ctx context.Context, project *db.Project, ref string, req runner.DeployRequest) (*PushResult, error) {
	branch, ignored := pushedBranch(ref, req.CommitHash)
	if ignored != "" {
		return &PushResult{Ignored: ignored}, nil
	}
	req.ProjectID, req.TriggerType, req.Branch = project.ID, "webhook", branch
	started, err := s.runner.EnqueueRelease(ctx, req)
	if errors.Is(err, runner.ErrNoTargetForBranch) {
		return &PushResult{Ignored: "branch mismatch"}, nil
	}
	if err != nil {
		return nil, deployments.StartError(err)
	}
	return &PushResult{Started: started}, nil
}

// ReleaseStatus tells how a release of project is doing.
func (s *Service) ReleaseStatus(ctx context.Context, project *db.Project, releaseID int64) (ReleaseStatus, error) {
	release, err := db.GetReleaseByID(ctx, s.db, releaseID)
	if errors.Is(err, db.ErrNotFound) || (err == nil && release.ProjectID != project.ID) {
		return ReleaseStatus{}, apperr.NotFound("release not found")
	}
	if err != nil {
		return ReleaseStatus{}, err
	}
	latest := latestAttempts(release.Deployments)
	if err := db.LoadDeploymentSteps(ctx, s.db, latest); err != nil {
		return ReleaseStatus{}, err
	}
	return summarize(latest), nil
}
