package api

import (
	"errors"
	"net/http"
	"sync"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
)

const maxActionOutputLines = 500

func (s *Server) handleProjectAction(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	action := chi.URLParam(r, "action")
	if !docker.ValidAction(action) {
		writeError(w, http.StatusBadRequest, "unsupported action: must be start, stop, or restart")
		return
	}

	if s.exec == nil {
		writeError(w, http.StatusServiceUnavailable, "executor unavailable")
		return
	}

	project, err := db.GetProjectByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		if s.logger != nil {
			s.logger.Error("lookup project for action failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch project")
		return
	}

	if project.NodeID <= 1 {
		if err := docker.ValidateComposeWorkspace(project.WorkDir, project.ComposeFile); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	var mu sync.Mutex
	lines := make([]string, 0)
	collect := func(line string) {
		mu.Lock()
		defer mu.Unlock()
		if len(lines) < maxActionOutputLines {
			lines = append(lines, line)
		}
	}

	if err := s.execForNode(project.NodeID).ProjectAction(r.Context(), project, action, collect); err != nil {
		_ = db.UpdateProjectStatus(r.Context(), s.db, project.ID, "error")
		if s.logger != nil {
			s.logger.Error("project action failed", "project_id", project.ID, "action", action, "error", err)
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error":  "failed to execute " + action + ": " + err.Error(),
			"output": lines,
		})
		return
	}

	containers := s.listProjectContainersSafe(r.Context(), project.NodeID, project.Slug)
	newStatus := docker.DeriveProjectStatus(containers)
	if err := db.UpdateProjectStatus(r.Context(), s.db, project.ID, newStatus); err != nil && s.logger != nil {
		s.logger.Warn("failed to update project status after action", "project_id", project.ID, "error", err)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":            newStatus,
		"action":            action,
		"containers":        containers,
		"container_summary": docker.SummarizeContainers(containers),
		"output":            lines,
	})
}
