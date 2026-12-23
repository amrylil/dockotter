package files

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/httpx"
)

// Handler serves the HTTP API of folders.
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
	r.Get("/api/fs/dirs", h.list)
	r.Post("/api/fs/dirs", h.create)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	hidden := r.URL.Query().Get("show_hidden")
	listing, err := h.svc.List(r.URL.Query().Get("path"), hidden == "true" || hidden == "1")
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list folders")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, listing)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ParentPath string `json:"parent_path"`
		Name       string `json:"name"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	folder, err := h.svc.Create(req.ParentPath, req.Name)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to create folder")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, folder)
}
