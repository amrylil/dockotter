package api

import (
	"github.com/amrylil/dockpilot/internal/httpx"
	"net/http"
)

func (s *Server) handleHostMetrics(w http.ResponseWriter, r *http.Request) {
	if s.exec == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "executor unavailable")
		return
	}

	nodeID, err := parseOptionalNodeID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if nodeID > 1 {
		s.respondNodeMetrics(w, r, nodeID)
		return
	}

	snap, err := s.exec.HostMetrics(r.Context())
	if err != nil {
		s.fail(w, r, err, "failed to collect host metrics")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, snap)
}
