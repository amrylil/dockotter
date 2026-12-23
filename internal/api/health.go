package api

import (
	"context"
	"net/http"
	"time"

	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/version"
)

type healthResponse struct {
	Status    string `json:"status"`
	Database  string `json:"database"`
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	v := version.Get()
	resp := healthResponse{
		Status:    "ok",
		Database:  "ok",
		Version:   v.Version,
		Commit:    v.Commit,
		BuildDate: v.BuildDate,
	}

	if s.db == nil {
		resp.Status = "degraded"
		resp.Database = "unavailable"
		httpx.WriteJSON(w, http.StatusServiceUnavailable, resp)
		return
	}

	if err := s.db.PingContext(ctx); err != nil {
		s.logger.Error("healthcheck database ping failed", "error", err)
		resp.Status = "degraded"
		resp.Database = "error"
		httpx.WriteJSON(w, http.StatusServiceUnavailable, resp)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, resp)
}
