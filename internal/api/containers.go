package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

type activeContainer struct {
	docker.ContainerInfo
	// Project is the Dockotter project that runs the container, or nil for any other container.
	Project *db.StackOwner `json:"project"`
}

// handleListContainers lists every container that is up on a node, not only those of projects.
func (s *Server) handleListContainers(w http.ResponseWriter, r *http.Request) {
	if s.exec == nil {
		writeError(w, http.StatusServiceUnavailable, "executor unavailable")
		return
	}
	nodeID, err := parseOptionalNodeID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := db.GetNodeByID(r.Context(), s.db, nodeID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "node not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to lookup node")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	containers, err := s.execForNode(nodeID).ListActiveContainers(ctx)
	switch {
	case errors.Is(err, agent.ErrAgentOffline):
		writeError(w, http.StatusServiceUnavailable, "remote node agent is offline")
		return
	case errors.Is(err, agent.ErrAgentOutdated):
		writeError(w, http.StatusServiceUnavailable, agent.ErrAgentOutdated.Error())
		return
	case err != nil:
		if s.logger != nil && !errors.Is(err, executor.ErrDockerUnavailable) {
			s.logger.Warn("list active containers failed", "node_id", nodeID, "error", err)
		}
		writeError(w, http.StatusServiceUnavailable, "docker is not available on this node")
		return
	}

	owners, err := db.StackOwners(r.Context(), s.db, nodeID)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list stack owners failed", "node_id", nodeID, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list containers")
		return
	}
	out := make([]activeContainer, 0, len(containers))
	for _, c := range containers {
		item := activeContainer{ContainerInfo: c}
		if owner, ok := owners[c.ComposeProject]; ok {
			item.Project = &owner
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"containers": out})
}
