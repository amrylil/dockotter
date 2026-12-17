package api

import (
	"net/http"
)

func (s *Server) handleHostMetrics(w http.ResponseWriter, r *http.Request) {
	if s.metrics == nil {
		writeError(w, http.StatusServiceUnavailable, "metrics collector unavailable")
		return
	}

	snap, err := s.metrics.Collect(r.Context())
	if err != nil {
		if s.logger != nil {
			s.logger.Error("collect host metrics failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to collect host metrics")
		return
	}

	writeJSON(w, http.StatusOK, snap)
}
