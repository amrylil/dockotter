package api

import (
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
}

type rollbackRequest struct {
	DeploymentID int64  `json:"deployment_id"`
	ImageTag     string `json:"image_tag"`
}

func (s *Server) handleListDeployments(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	exists, err := db.ProjectExists(r.Context(), s.db, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify project")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}

	limit := 20
	offset := 0
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid limit query parameter")
			return
		}
		limit = parsed
	}
	if rawOffset := strings.TrimSpace(r.URL.Query().Get("offset")); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil || parsed < 0 {
			writeError(w, http.StatusBadRequest, "invalid offset query parameter")
			return
		}
		offset = parsed
	}
	if limit > 100 {
		limit = 100
	}

	items, total, err := db.ListDeploymentsByProject(r.Context(), s.db, projectID, limit, offset)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list deployments failed", "project_id", projectID, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list deployments")
		return
	}

	ids := make([]int64, len(items))
	for i := range items {
		ids[i] = items[i].ID
	}
	steps, err := db.ListDeploymentSteps(r.Context(), s.db, ids...)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list deployment steps failed", "project_id", projectID, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list deployments")
		return
	}
	for i := range items {
		items[i].Steps = steps[items[i].ID]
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

	dep, err := s.runner.Enqueue(r.Context(), runner.DeployRequest{
		ProjectID:   projectID,
		TriggerType: "manual",
		ImageTag:    strings.TrimSpace(req.ImageTag),
	})
	if err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeError(w, http.StatusNotFound, "project not found")
		case errors.Is(err, runner.ErrInvalidDeployRequest):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			if s.logger != nil {
				s.logger.Error("enqueue deploy failed", "project_id", projectID, "error", err)
			}
			writeError(w, http.StatusInternalServerError, "failed to enqueue deployment")
		}
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"deployment": dep,
	})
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

	dep, err := s.runner.Enqueue(r.Context(), runner.DeployRequest{
		ProjectID:                  projectID,
		TriggerType:                "rollback",
		ImageTag:                   req.ImageTag,
		RollbackTargetDeploymentID: req.DeploymentID,
	})
	if err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeError(w, http.StatusNotFound, "project not found")
		case errors.Is(err, runner.ErrInvalidDeployRequest):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			if s.logger != nil {
				s.logger.Error("enqueue rollback failed", "project_id", projectID, "error", err)
			}
			writeError(w, http.StatusInternalServerError, "failed to enqueue rollback")
		}
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"deployment": dep,
	})
}
