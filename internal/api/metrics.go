package api

import (
	"net/http"
)

func (s *Server) handleHostMetrics(w http.ResponseWriter, r *http.Request) {
	if s.exec == nil {
		writeError(w, http.StatusServiceUnavailable, "executor unavailable")
		return
	}

	nodeID, err := parseOptionalNodeID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if nodeID > 1 {
		s.respondNodeMetrics(w, r, nodeID)
		return
	}

	snap, err := s.exec.HostMetrics(r.Context())
	if err != nil {
		if s.logger != nil {
			s.logger.Error("collect host metrics failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to collect host metrics")
		return
	}

	writeJSON(w, http.StatusOK, snap)
}
