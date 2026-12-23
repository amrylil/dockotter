package registries

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
)

// Handler serves the HTTP API of registries.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler returns a Handler for svc.
func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

// Routes adds the routes to r, which must require a session.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/registries", h.list)
	r.Post("/api/registries", h.create)
	r.Put("/api/registries/{id}", h.update)
	r.Delete("/api/registries/{id}", h.delete)
	r.Post("/api/registries/{id}/test", h.test)
}

// Response is a registry as the API shows it, without its tokens.
type Response struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Host         string    `json:"host"`
	PushUser     string    `json:"push_user"`
	HasPushToken bool      `json:"has_push_token"`
	PullUser     string    `json:"pull_user"`
	HasPullToken bool      `json:"has_pull_token"`
	ProjectCount int       `json:"project_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func toResponse(r *db.Registry) Response {
	return Response{
		ID:           r.ID,
		Name:         r.Name,
		Host:         r.Host,
		PushUser:     r.PushUser,
		HasPushToken: r.PushTokenEnc != "",
		PullUser:     r.PullUser,
		HasPullToken: r.PullTokenEnc != "",
		ProjectCount: r.ProjectCount,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	registries, err := h.svc.List(r.Context())
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list registries")
		return
	}
	resp := make([]Response, 0, len(registries))
	for i := range registries {
		resp = append(resp, toResponse(&registries[i]))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"registries": resp})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	reg, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to create registry")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"registry": toResponse(reg)})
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
	reg, err := h.svc.Update(r.Context(), existing, in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to update registry")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"registry": toResponse(reg)})
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "registry")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to delete registry")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// test answers 200 even if a login is refused: the results say so.
func (h *Handler) test(w http.ResponseWriter, r *http.Request) {
	reg, ok := h.load(w, r)
	if !ok {
		return
	}
	var req struct {
		NodeID int64 `json:"node_id"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	results, err := h.svc.Test(r.Context(), reg, max(req.NodeID, 1))
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to test registry")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"results": results})
}

// load returns the registry of the {id} parameter, writing the error response itself when it fails.
func (h *Handler) load(w http.ResponseWriter, r *http.Request) (*db.Registry, bool) {
	id, ok := httpx.ReadID(w, r, "registry")
	if !ok {
		return nil, false
	}
	reg, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load registry")
		return nil, false
	}
	return reg, true
}
