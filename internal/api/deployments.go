package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/runner"
)

type triggerDeployRequest struct {
	ImageTag string `json:"image_tag"`
	// Branch deploys to every target that follows it; empty means the primary target's branch.
	Branch string `json:"branch"`
	// TargetIDs deploys to these targets only.
	TargetIDs []int64 `json:"target_ids"`
}

// projectPage resolves the {id} parameter and the limit and offset of a list request, writing the
// error response itself when it fails.
func (s *Server) projectPage(w http.ResponseWriter, r *http.Request) (projectID int64, limit, offset int, ok bool) {
	projectID, ok = s.requireProject(w, r)
	if !ok {
		return 0, 0, 0, false
	}

	limit = 20
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid limit query parameter")
			return 0, 0, 0, false
		}
		limit = parsed
	}
	if rawOffset := strings.TrimSpace(r.URL.Query().Get("offset")); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil || parsed < 0 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid offset query parameter")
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
		s.fail(w, r, err, "failed to list deployments")
		return
	}

	rows := make([]*db.Deployment, len(items))
	for i := range items {
		rows[i] = &items[i]
	}
	if err := s.loadSteps(r.Context(), rows); err != nil {
		s.fail(w, r, err, "failed to list deployments")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"deployments": items,
		"total":       total,
		"limit":       limit,
		"offset":      offset,
	})
}

func (s *Server) handleGetDeployment(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "deployment")
	if !ok {
		return
	}

	dep, err := db.GetDeploymentByID(r.Context(), s.db, id)
	if err != nil {
		s.fail(w, r, err, "failed to fetch deployment", httpx.NotFound("deployment"))
		return
	}

	// Read after the deployment row: a finished deployment then always comes with its final steps.
	steps, err := db.ListDeploymentSteps(r.Context(), s.db, id)
	if err != nil {
		s.fail(w, r, err, "failed to fetch deployment")
		return
	}
	dep.Steps = steps[id]

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"deployment": dep,
	})
}

func (s *Server) handleTriggerDeploy(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}

	var req triggerDeployRequest
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &req); err != nil && !errors.Is(err, io.EOF) {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request payload")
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
	s.writeDeployments(w, r, deployments, err, "failed to enqueue deployment")
}

// writeDeployments answers a request that started deployments, or failed to.
func (s *Server) writeDeployments(w http.ResponseWriter, r *http.Request, deployments []db.Deployment, err error, fallback string) {
	if err != nil {
		s.fail(w, r, err, fallback,
			httpx.NotFound("project, release, or deployment"),
			httpx.On(runner.ErrInvalidDeployRequest, http.StatusBadRequest, ""),
			httpx.On(runner.ErrNothingToRetry, http.StatusConflict, ""))
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"deployment":  deployments[0],
		"deployments": deployments,
	})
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
