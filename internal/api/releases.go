package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/runner"
)

type releaseResponse struct {
	db.Release
	// RetryCount is the number of failed targets that a retry would deploy to.
	RetryCount int `json:"retry_count"`
	// RollbackCount is the number of targets that a rollback to this release would change.
	RollbackCount int `json:"rollback_count"`
}

type rollbackRequest struct {
	DeploymentID int64  `json:"deployment_id"`
	ImageTag     string `json:"image_tag"`
}

func (s *Server) handleListReleases(w http.ResponseWriter, r *http.Request) {
	projectID, limit, offset, ok := s.projectPage(w, r)
	if !ok {
		return
	}
	fail := func(err error) { s.fail(w, r, err, "failed to list releases") }

	releases, total, err := db.ListReleases(r.Context(), s.db, projectID, limit, offset)
	if err != nil {
		fail(err)
		return
	}
	project, err := db.GetProjectByID(r.Context(), s.db, projectID)
	if err != nil {
		fail(err)
		return
	}
	latest, err := db.LatestDeploymentIDs(r.Context(), s.db, projectID)
	if err != nil {
		fail(err)
		return
	}
	var all []*db.Deployment
	for i := range releases {
		for k := range releases[i].Deployments {
			all = append(all, &releases[i].Deployments[k])
		}
	}
	if err := s.loadSteps(r.Context(), all); err != nil {
		fail(err)
		return
	}

	resp := make([]releaseResponse, 0, len(releases))
	for i := range releases {
		resp = append(resp, releaseResponse{
			Release:       releases[i],
			RetryCount:    len(releases[i].Retryable(latest)),
			RollbackCount: len(releases[i].Restorable(project.DeployMode)),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"releases": resp, "total": total, "limit": limit, "offset": offset})
}

func (s *Server) handleRetryRelease(w http.ResponseWriter, r *http.Request) {
	s.repeatRelease(w, r, (*runner.Manager).RetryRelease, "failed to retry release")
}

func (s *Server) handleRollbackRelease(w http.ResponseWriter, r *http.Request) {
	s.repeatRelease(w, r, (*runner.Manager).RollbackRelease, "failed to roll back to release")
}

func (s *Server) handleRunMigration(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}
	id, ok := httpx.ReadID(w, r, "target")
	if !ok {
		return
	}
	target, err := s.targets.Get(r.Context(), id)
	if err != nil {
		s.fail(w, r, err, "failed to load target")
		return
	}
	deployments, err := s.runner.EnqueueMigration(r.Context(), target.ID)
	s.writeDeployments(w, r, deployments, err, "failed to start migration")
}

func (s *Server) repeatRelease(w http.ResponseWriter, r *http.Request, start func(*runner.Manager, context.Context, int64) ([]db.Deployment, error), fallback string) {
	if s.runner == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}
	id, ok := httpx.ReadID(w, r, "release")
	if !ok {
		return
	}
	deployments, err := start(s.runner, r.Context(), id)
	s.writeDeployments(w, r, deployments, err, fallback)
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}

	var req rollbackRequest
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	req.ImageTag = strings.TrimSpace(req.ImageTag)
	if req.DeploymentID <= 0 && req.ImageTag == "" {
		httpx.WriteError(w, http.StatusBadRequest, "deployment_id or image_tag is required")
		return
	}

	if req.DeploymentID > 0 {
		targetDep, err := db.GetDeploymentByID(r.Context(), s.db, req.DeploymentID)
		if err != nil {
			s.fail(w, r, err, "failed to verify target deployment", httpx.NotFound("target deployment"))
			return
		}
		if targetDep.ProjectID != projectID {
			httpx.WriteError(w, http.StatusBadRequest, "target deployment does not belong to this project")
			return
		}
		if targetDep.Status != "success" {
			httpx.WriteError(w, http.StatusBadRequest, "can only rollback to a successful deployment")
			return
		}
	}

	deployments, err := s.runner.EnqueueRelease(r.Context(), runner.DeployRequest{
		ProjectID:                  projectID,
		TriggerType:                "rollback",
		ImageTag:                   req.ImageTag,
		RollbackTargetDeploymentID: req.DeploymentID,
	})
	s.writeDeployments(w, r, deployments, err, "failed to enqueue rollback")
}
