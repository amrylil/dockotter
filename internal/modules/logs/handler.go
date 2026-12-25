package logs

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/modules/projects"
)

// How many lines are sent at first if the client does not say.
const (
	deploymentTail = maxTail
	containerTail  = 200
	appTail        = 100
)

// Handler serves log streams as server-sent events.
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
	r.Get("/api/deployments/{id}/logs/stream", h.deployment)
	r.Get("/api/projects/{id}/containers/{containerId}/logs/stream", h.container)
	r.Get("/api/projects/{id}/applog/stream", h.app)
}

func (h *Handler) deployment(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "deployment")
	if !ok {
		return
	}
	opts, ok := h.readOptions(w, r, deploymentTail)
	if !ok {
		return
	}
	stream, err := h.svc.Deployment(r.Context(), id, opts)
	h.serve(w, r, stream, err)
}

func (h *Handler) container(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	container := strings.TrimSpace(chi.URLParam(r, "containerId"))
	if container == "" {
		httpx.WriteError(w, http.StatusBadRequest, "containerId is required")
		return
	}
	project, opts, ok := h.load(w, r, id, containerTail)
	if !ok {
		return
	}
	stream, err := h.svc.Container(r.Context(), project, container, opts)
	h.serve(w, r, stream, err)
}

func (h *Handler) app(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	project, opts, ok := h.load(w, r, id, appTail)
	if !ok {
		return
	}
	stream, err := h.svc.App(r.Context(), project, opts)
	h.serve(w, r, stream, err)
}

// load reads the options and the project of a request, writing the error response itself when it
// fails.
func (h *Handler) load(w http.ResponseWriter, r *http.Request, projectID int64, defaultTail int) (*db.Project, logtail.Options, bool) {
	opts, ok := h.readOptions(w, r, defaultTail)
	if !ok {
		return nil, opts, false
	}
	project, err := h.projects.Get(r.Context(), projectID)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load project")
		return nil, opts, false
	}
	return project, opts, true
}

func (h *Handler) readOptions(w http.ResponseWriter, r *http.Request, defaultTail int) (logtail.Options, bool) {
	opts, err := parseOptions(r.URL.Query(), defaultTail)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to read log options")
		return opts, false
	}
	return opts, true
}

// serve sends stream to the client, or the reason why it could not be opened.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, stream Stream, err error) {
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to open log")
		return
	}
	events, err := httpx.NewSSE(w)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer events.StartHeartbeat(r.Context())()
	stream(r.Context(), events.Send)
}
