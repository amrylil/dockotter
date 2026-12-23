package deployments

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/targets"
)

// Handler serves the HTTP API of deployments and releases.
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
	r.Post("/api/projects/{id}/deploy", h.deploy)
	r.Post("/api/projects/{id}/rollback", h.rollback)
	r.Get("/api/projects/{id}/deployments", h.list)
	r.Get("/api/deployments/{id}", h.get)

	r.Get("/api/projects/{id}/releases", h.listReleases)
	r.Post("/api/releases/{id}/retry", h.repeatRelease(h.svc.RetryRelease, "failed to retry release"))
	r.Post("/api/releases/{id}/rollback", h.repeatRelease(h.svc.RollbackRelease, "failed to roll back to release"))

	r.Post("/api/targets/{id}/migrate", h.migrate)
}

func (h *Handler) deploy(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	var in DeployInput
	if r.ContentLength != 0 { // without a body, everything has its default
		if err := httpx.DecodeJSON(w, r, &in); err != nil && !errors.Is(err, io.EOF) {
			httpx.WriteError(w, http.StatusBadRequest, "invalid request payload")
			return
		}
	}
	started, err := h.svc.Deploy(r.Context(), projectID, in)
	h.writeStarted(w, r, started, err, "failed to enqueue deployment")
}

func (h *Handler) rollback(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	var in RollbackInput
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	started, err := h.svc.Rollback(r.Context(), projectID, in)
	h.writeStarted(w, r, started, err, "failed to enqueue rollback")
}

func (h *Handler) repeatRelease(start func(context.Context, int64) ([]db.Deployment, error), fallback string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := httpx.ReadID(w, r, "release")
		if !ok {
			return
		}
		started, err := start(r.Context(), id)
		h.writeStarted(w, r, started, err, fallback)
	}
}

func (h *Handler) migrate(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "target")
	if !ok {
		return
	}
	if _, err := h.targets.Get(r.Context(), id); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load target")
		return
	}
	started, err := h.svc.Migrate(r.Context(), id)
	h.writeStarted(w, r, started, err, "failed to start migration")
}

func (h *Handler) writeStarted(w http.ResponseWriter, r *http.Request, started []db.Deployment, err error, fallback string) {
	if err != nil {
		httpx.Fail(h.logger, w, r, err, fallback)
		return
	}
	WriteStarted(w, started)
}

// WriteStarted answers a request that started deployments.
func WriteStarted(w http.ResponseWriter, started []db.Deployment) {
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"deployment": started[0], "deployments": started})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	projectID, page, ok := h.readPage(w, r)
	if !ok {
		return
	}
	found, total, err := h.svc.List(r.Context(), projectID, page)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list deployments")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deployments": found, "total": total, "limit": page.Limit, "offset": page.Offset})
}

func (h *Handler) listReleases(w http.ResponseWriter, r *http.Request) {
	projectID, page, ok := h.readPage(w, r)
	if !ok {
		return
	}
	releases, total, err := h.svc.ListReleases(r.Context(), projectID, page)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list releases")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"releases": releases, "total": total, "limit": page.Limit, "offset": page.Offset})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "deployment")
	if !ok {
		return
	}
	d, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to fetch deployment")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deployment": d})
}

// readPage reads the project and the page of a list request, writing the error response itself when
// it fails.
func (h *Handler) readPage(w http.ResponseWriter, r *http.Request) (int64, Page, bool) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return 0, Page{}, false
	}
	if err := h.projects.Exists(r.Context(), projectID); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to verify project")
		return 0, Page{}, false
	}
	page, err := parsePage(r.URL.Query())
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to read page")
		return 0, Page{}, false
	}
	return projectID, page, true
}
