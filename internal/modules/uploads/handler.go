package uploads

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/modules/projects"
)

const maxChunkBytes = 95 << 20 // 95 MiB (stays safely below Cloudflare's 100 MB limit)

// Handler serves the HTTP API of image uploads.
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
	r.Post("/api/projects/{id}/upload-image", h.upload)
	r.Post("/api/projects/{id}/upload-image/init", h.init)
	r.Put("/api/projects/{id}/upload-image/{uploadId}/chunk/{index}", h.chunk)
	r.Post("/api/projects/{id}/upload-image/{uploadId}/complete", h.complete)
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	project, ok := h.load(w, r, "upload-image")
	if !ok {
		return
	}
	filename, body, err := uploadedFile(r)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to read upload")
		return
	}
	d, err := h.svc.Upload(r.Context(), project, filename, body)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to enqueue upload deployment")
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"deployment": d})
}

// uploadedFile returns the file of a multipart form, or else the whole body as a file.
func uploadedFile(r *http.Request) (string, io.Reader, error) {
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
		name := r.URL.Query().Get("filename")
		if name == "" {
			name = r.Header.Get("X-Filename")
		}
		if name == "" {
			name = "image.tar"
		}
		return name, r.Body, nil
	}
	form, err := r.MultipartReader()
	if err != nil {
		return "", nil, apperr.Invalid("invalid multipart upload stream")
	}
	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			return "", nil, apperr.Invalid("multipart field 'file' is required")
		}
		if err != nil {
			return "", nil, apperr.Invalid("failed reading multipart stream")
		}
		if part.FormName() == "file" || part.FileName() != "" {
			return part.FileName(), part, nil
		}
	}
}

func (h *Handler) init(w http.ResponseWriter, r *http.Request) {
	project, ok := h.load(w, r, "chunked upload")
	if !ok {
		return
	}
	var in InitInput
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	id, err := h.svc.Init(project, in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to start upload")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"upload_id": id, "total_chunks": in.TotalChunks})
}

func (h *Handler) chunk(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	uploadID := chi.URLParam(r, "uploadId")
	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil {
		index = -1 // refused by the service, after it has looked for the upload
	}
	progress, err := h.svc.Chunk(projectID, uploadID, index, http.MaxBytesReader(w, r.Body, maxChunkBytes))
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to store chunk")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"upload_id":       uploadID,
		"index":           index,
		"received_chunks": progress.Received,
		"total_chunks":    progress.Total,
	})
}

func (h *Handler) complete(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	d, err := h.svc.Complete(r.Context(), projectID, chi.URLParam(r, "uploadId"))
	var incomplete *MissingChunksError
	if errors.As(err, &incomplete) {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"error": incomplete.Error(), "missing_chunks": incomplete.Missing})
		return
	}
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to enqueue chunked upload deployment")
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"deployment": d})
}

// load returns the project of the {id} parameter if it accepts uploads, writing the error response
// itself when it fails. what names the action in the error.
func (h *Handler) load(w http.ResponseWriter, r *http.Request, what string) (*db.Project, bool) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return nil, false
	}
	project, err := h.projects.Get(r.Context(), id)
	if err == nil {
		err = checkMode(project, what)
	}
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load project")
		return nil, false
	}
	return project, true
}
