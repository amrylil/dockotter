package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
)

type triggerDeployRequest struct {
	ImageTag string `json:"image_tag"`
	// Branch deploys to every target that follows it; empty means the primary target's branch.
	Branch string `json:"branch"`
	// TargetIDs deploys to these targets only.
	TargetIDs []int64 `json:"target_ids"`
}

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

// projectPage resolves the {id} parameter and the limit and offset of a list request, writing the
// error response itself when it fails.
func (s *Server) projectPage(w http.ResponseWriter, r *http.Request) (projectID int64, limit, offset int, ok bool) {
	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return 0, 0, 0, false
	}

	exists, err := db.ProjectExists(r.Context(), s.db, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify project")
		return 0, 0, 0, false
	}
	if !exists {
		writeError(w, http.StatusNotFound, "project not found")
		return 0, 0, 0, false
	}

	limit = 20
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid limit query parameter")
			return 0, 0, 0, false
		}
		limit = parsed
	}
	if rawOffset := strings.TrimSpace(r.URL.Query().Get("offset")); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil || parsed < 0 {
			writeError(w, http.StatusBadRequest, "invalid offset query parameter")
			return 0, 0, 0, false
		}
		offset = parsed
	}
	if limit > 100 {
		limit = 100
	}
	return projectID, limit, offset, true
}

func (s *Server) handleListDeployments(w http.ResponseWriter, r *http.Request) {
	projectID, limit, offset, ok := s.projectPage(w, r)
	if !ok {
		return
	}

	items, total, err := db.ListDeploymentsByProject(r.Context(), s.db, projectID, limit, offset)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list deployments failed", "project_id", projectID, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list deployments")
		return
	}

	rows := make([]*db.Deployment, len(items))
	for i := range items {
		rows[i] = &items[i]
	}
	if err := s.loadSteps(r.Context(), rows); err != nil {
		if s.logger != nil {
			s.logger.Error("list deployment steps failed", "project_id", projectID, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list deployments")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"deployments": items,
		"total":       total,
		"limit":       limit,
		"offset":      offset,
	})
}

func (s *Server) handleGetDeployment(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}

	dep, err := db.GetDeploymentByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "deployment not found")
			return
		}
		if s.logger != nil {
			s.logger.Error("get deployment failed", "deployment_id", id, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch deployment")
		return
	}

	// Read after the deployment row: a finished deployment then always comes with its final steps.
	steps, err := db.ListDeploymentSteps(r.Context(), s.db, id)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("get deployment steps failed", "deployment_id", id, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch deployment")
		return
	}
	dep.Steps = steps[id]

	writeJSON(w, http.StatusOK, map[string]any{
		"deployment": dep,
	})
}

func (s *Server) handleTriggerDeploy(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	var req triggerDeployRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid request payload")
			return
		}
	}

	deployments, err := s.runner.EnqueueRelease(r.Context(), runner.DeployRequest{
		ProjectID:   projectID,
		TriggerType: "manual",
		ImageTag:    strings.TrimSpace(req.ImageTag),
		Branch:      strings.TrimSpace(req.Branch),
		TargetIDs:   req.TargetIDs,
	})
	s.writeDeployments(w, deployments, err, "failed to enqueue deployment")
}

// writeDeployments answers a request that started deployments, or failed to.
func (s *Server) writeDeployments(w http.ResponseWriter, deployments []db.Deployment, err error, fallback string) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusAccepted, map[string]any{
			"deployment":  deployments[0],
			"deployments": deployments,
		})
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "project, release, or deployment not found")
	case errors.Is(err, runner.ErrInvalidDeployRequest):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, runner.ErrNothingToRetry):
		writeError(w, http.StatusConflict, err.Error())
	default:
		if s.logger != nil {
			s.logger.Error(fallback, "error", err)
		}
		writeError(w, http.StatusInternalServerError, fallback)
	}
}

func (s *Server) handleRetryRelease(w http.ResponseWriter, r *http.Request) {
	s.repeatRelease(w, r, (*runner.Manager).RetryRelease, "failed to retry release")
}

func (s *Server) handleRollbackRelease(w http.ResponseWriter, r *http.Request) {
	s.repeatRelease(w, r, (*runner.Manager).RollbackRelease, "failed to roll back to release")
}

func (s *Server) handleRunMigration(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}
	target, ok := s.loadTarget(w, r)
	if !ok {
		return
	}
	deployments, err := s.runner.EnqueueMigration(r.Context(), target.ID)
	s.writeDeployments(w, deployments, err, "failed to start migration")
}

func (s *Server) repeatRelease(w http.ResponseWriter, r *http.Request, start func(*runner.Manager, context.Context, int64) ([]db.Deployment, error), fallback string) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid release id")
		return
	}
	deployments, err := start(s.runner, r.Context(), id)
	s.writeDeployments(w, deployments, err, fallback)
}

func (s *Server) handleListReleases(w http.ResponseWriter, r *http.Request) {
	projectID, limit, offset, ok := s.projectPage(w, r)
	if !ok {
		return
	}
	fail := func(err error) {
		if s.logger != nil {
			s.logger.Error("list releases failed", "project_id", projectID, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list releases")
	}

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
	writeJSON(w, http.StatusOK, map[string]any{"releases": resp, "total": total, "limit": limit, "offset": offset})
}

// loadSteps fills in the steps of deployments.
func (s *Server) loadSteps(ctx context.Context, deployments []*db.Deployment) error {
	ids := make([]int64, len(deployments))
	for i, d := range deployments {
		ids[i] = d.ID
	}
	steps, err := db.ListDeploymentSteps(ctx, s.db, ids...)
	if err != nil {
		return err
	}
	for _, d := range deployments {
		d.Steps = steps[d.ID]
	}
	return nil
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	var req rollbackRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ImageTag = strings.TrimSpace(req.ImageTag)
	if req.DeploymentID <= 0 && req.ImageTag == "" {
		writeError(w, http.StatusBadRequest, "deployment_id or image_tag is required")
		return
	}

	if req.DeploymentID > 0 {
		targetDep, err := db.GetDeploymentByID(r.Context(), s.db, req.DeploymentID)
		if err != nil {
			if errors.Is(err, db.ErrNotFound) {
				writeError(w, http.StatusNotFound, "target deployment not found")
				return
			}
			writeError(w, http.StatusInternalServerError, "failed to verify target deployment")
			return
		}
		if targetDep.ProjectID != projectID {
			writeError(w, http.StatusBadRequest, "target deployment does not belong to this project")
			return
		}
		if targetDep.Status != "success" {
			writeError(w, http.StatusBadRequest, "can only rollback to a successful deployment")
			return
		}
	}

	deployments, err := s.runner.EnqueueRelease(r.Context(), runner.DeployRequest{
		ProjectID:                  projectID,
		TriggerType:                "rollback",
		ImageTag:                   req.ImageTag,
		RollbackTargetDeploymentID: req.DeploymentID,
	})
	s.writeDeployments(w, deployments, err, "failed to enqueue rollback")
}
