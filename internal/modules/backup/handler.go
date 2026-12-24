package backup

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/modules/auth"
)

// Handler serves the HTTP API of backups.
type Handler struct {
	svc    *Service
	users  *auth.Handler
	logger *slog.Logger
}

// NewHandler returns a Handler for svc.
func NewHandler(svc *Service, users *auth.Handler, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, users: users, logger: logger}
}

// Routes adds the routes to r, which must require a session.
func (h *Handler) Routes(r chi.Router) {
	r.Post("/api/backup", h.create)
	r.Post("/api/backup/restore", h.restore)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password       string `json:"password"`
		BackupPassword string `json:"backup_password"`
	}
	if !httpx.ReadJSON(w, r, &req) || !h.users.ConfirmPassword(w, r, req.Password) {
		return
	}
	file, err := h.svc.Create(r.Context(), req.BackupPassword)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to create backup")
		return
	}
	h.logger.Info("backup created", "bytes", len(file))
	name := "dockotter-" + time.Now().UTC().Format("2006-01-02-1504") + ".backup"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(file)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(file)
}

func (h *Handler) restore(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxFileBytes+1<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpx.Fail(h.logger, w, r, errTooLarge, "")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid request payload")
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	if !h.users.ConfirmPassword(w, r, r.PostFormValue("password")) {
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "backup file is required")
		return
	}
	defer func() { _ = file.Close() }()
	sealed, err := io.ReadAll(file)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to read backup")
		return
	}
	previous, err := h.svc.Restore(r.Context(), sealed, r.PostFormValue("backup_password"))
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to restore backup")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "restored", "previous_data": previous})
}
