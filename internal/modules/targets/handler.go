package targets

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/modules/projects"
)

// Handler serves the HTTP API of targets.
type Handler struct {
	svc      *Service
	projects *projects.Service
	logger   *slog.Logger
}

// NewHandler returns a Handler for svc.
func NewHandler(svc *Service, projectSvc *projects.Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, projects: projectSvc, logger: logger}
}

// Routes adds the routes to r, which must require a session.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/projects/{id}/targets", h.list)
	r.Post("/api/projects/{id}/targets", h.create)
	r.Put("/api/targets/{id}", h.update)
	r.Delete("/api/targets/{id}", h.delete)
	r.Post("/api/targets/{id}/tunnel/test", h.testTunnel)
}

// Response is a target as the API shows it.
type Response struct {
	ID          int64     `json:"id"`
	ProjectID   int64     `json:"project_id"`
	Name        string    `json:"name"`
	NodeID      int64     `json:"node_id"`
	Branch      string    `json:"branch"`
	WorkDir     string    `json:"work_dir"`
	ComposeFile string    `json:"compose_file"`
	ComposeName string    `json:"compose_name"`
	MigrateMode string    `json:"migrate_mode"`
	TunnelID    string    `json:"tunnel_id"`
	ZoneID      string    `json:"zone_id"`
	IsPrimary   bool      `json:"is_primary"`
	EnvCount    int       `json:"env_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toResponse(t *db.Target) Response {
	return Response{
		ID:          t.ID,
		ProjectID:   t.ProjectID,
		Name:        t.Name,
		NodeID:      t.NodeID,
		Branch:      t.Branch,
		WorkDir:     t.WorkDir,
		ComposeFile: t.ComposeFile,
		ComposeName: t.ComposeName,
		MigrateMode: t.MigrateMode,
		TunnelID:    t.TunnelID,
		ZoneID:      t.ZoneID,
		IsPrimary:   t.IsPrimary,
		EnvCount:    t.EnvCount,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	if err := h.projects.Exists(r.Context(), projectID); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to verify project")
		return
	}
	targets, err := h.svc.List(r.Context(), projectID)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list targets")
		return
	}
	resp := make([]Response, 0, len(targets))
	for i := range targets {
		resp = append(resp, toResponse(&targets[i]))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"targets": resp})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	project, err := h.projects.Get(r.Context(), projectID)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load project")
		return
	}
	var in Input
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	target, err := h.svc.Create(r.Context(), project, in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to create target")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"target": toResponse(target)})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	existing, ok := h.load(w, r)
	if !ok {
		return
	}
	var in Input
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	target, err := h.svc.Update(r.Context(), existing, in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to update target")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"target": toResponse(target)})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "target")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to delete target")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// testTunnel reports a failed check in the body, because the request itself worked.
func (h *Handler) testTunnel(w http.ResponseWriter, r *http.Request) {
	target, ok := h.load(w, r)
	if !ok {
		return
	}
	message, err := h.svc.TestTunnel(r.Context(), target.ID)
	if err != nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "message": message})
}

// load returns the target of the {id} parameter, writing the error response itself when it fails.
func (h *Handler) load(w http.ResponseWriter, r *http.Request) (*db.Target, bool) {
	id, ok := httpx.ReadID(w, r, "target")
	if !ok {
		return nil, false
	}
	target, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load target")
		return nil, false
	}
	return target, true
}
