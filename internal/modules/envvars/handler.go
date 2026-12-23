package envvars

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/targets"
)

// Handler serves the HTTP API of environment variables.
type Handler struct {
	svc      *Service
	projects *projects.Service
	targets  *targets.Service
	logger   *slog.Logger
}

// NewHandler returns a Handler for svc.
func NewHandler(svc *Service, projectSvc *projects.Service, targetSvc *targets.Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, projects: projectSvc, targets: targetSvc, logger: logger}
}

// Routes adds the routes to r, which must require a session.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/projects/{id}/env", h.get(h.project))
	r.Put("/api/projects/{id}/env", h.put(h.project))
	r.Get("/api/targets/{id}/env", h.get(h.target))
	r.Put("/api/targets/{id}/env", h.put(h.target))
}

// ownerFunc resolves the {id} parameter, writing the error response itself when it fails.
type ownerFunc func(http.ResponseWriter, *http.Request) (Owner, bool)

func (h *Handler) project(w http.ResponseWriter, r *http.Request) (Owner, bool) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return Owner{}, false
	}
	if err := h.projects.Exists(r.Context(), id); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to verify project")
		return Owner{}, false
	}
	return OfProject(id), true
}

func (h *Handler) target(w http.ResponseWriter, r *http.Request) (Owner, bool) {
	id, ok := httpx.ReadID(w, r, "target")
	if !ok {
		return Owner{}, false
	}
	if _, err := h.targets.Get(r.Context(), id); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load target")
		return Owner{}, false
	}
	return OfTarget(id), true
}

func (h *Handler) get(owner ownerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		o, ok := owner(w, r)
		if !ok {
			return
		}
		vars, err := h.svc.List(r.Context(), o, r.URL.Query().Get("reveal") == "true")
		if err != nil {
			httpx.Fail(h.logger, w, r, err, "failed to list environment variables")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"env_vars": vars})
	}
}

func (h *Handler) put(owner ownerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		o, ok := owner(w, r)
		if !ok {
			return
		}
		var req struct {
			EnvVars []Var `json:"env_vars"`
		}
		if !httpx.ReadJSON(w, r, &req) {
			return
		}
		if err := h.svc.Replace(r.Context(), o, req.EnvVars); err != nil {
			httpx.Fail(h.logger, w, r, err, "failed to save environment variables")
			return
		}
		saved, err := h.svc.List(r.Context(), o, false)
		if err != nil {
			httpx.Fail(h.logger, w, r, err, "failed to reload environment variables")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"count": len(saved), "env_vars": saved})
	}
}
