package projects

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/httpx"
)

// Handler serves the HTTP API of projects.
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
	r.Get("/api/projects", h.list)
	r.Post("/api/projects", h.create)
	r.Get("/api/projects/{id}", h.get)
	r.Put("/api/projects/{id}", h.update)
	r.Delete("/api/projects/{id}", h.delete)
	r.Post("/api/projects/{id}/actions/{action}", h.action)
}

// Response is a project as the API shows it, without its secrets except the webhook secret.
type Response struct {
	ID               int64                   `json:"id"`
	Name             string                  `json:"name"`
	Slug             string                  `json:"slug"`
	DeployMode       string                  `json:"deploy_mode"`
	WorkDir          string                  `json:"work_dir"`
	ComposeFile      string                  `json:"compose_file"`
	GitRepoURL       string                  `json:"git_repo_url"`
	GitBranch        string                  `json:"git_branch"`
	HasGitToken      bool                    `json:"has_git_token"`
	WebhookSecret    string                  `json:"webhook_secret"`
	RegistryURL      string                  `json:"registry_url"`
	RegistryUser     string                  `json:"registry_user"`
	HasRegistryPass  bool                    `json:"has_registry_pass"`
	RegistryID       int64                   `json:"registry_id"`
	ImageRef         string                  `json:"image_ref"`
	MigrateService   string                  `json:"migrate_service"`
	MigrateCommand   string                  `json:"migrate_command"`
	ComposeFromGit   bool                    `json:"compose_from_git"`
	CustomLogPath    string                  `json:"custom_log_path"`
	LogParserType    string                  `json:"log_parser_type"`
	NodeID           int64                   `json:"node_id"`
	Status           string                  `json:"status"`
	Containers       []docker.ContainerInfo  `json:"containers"`
	ContainerSummary docker.ContainerSummary `json:"container_summary"`
	CreatedAt        time.Time               `json:"created_at"`
	UpdatedAt        time.Time               `json:"updated_at"`
}

func toResponse(p *db.Project, containers []docker.ContainerInfo) Response {
	return Response{
		ID:               p.ID,
		Name:             p.Name,
		Slug:             p.Slug,
		DeployMode:       p.DeployMode,
		WorkDir:          p.WorkDir,
		ComposeFile:      p.ComposeFile,
		GitRepoURL:       p.GitRepoURL,
		GitBranch:        p.GitBranch,
		HasGitToken:      p.GitTokenEnc != "",
		WebhookSecret:    p.WebhookSecret,
		RegistryURL:      p.RegistryURL,
		RegistryUser:     p.RegistryUser,
		HasRegistryPass:  p.RegistryPassEnc != "",
		RegistryID:       p.RegistryID,
		ImageRef:         p.ImageRef,
		MigrateService:   p.MigrateService,
		MigrateCommand:   p.MigrateCommand,
		ComposeFromGit:   p.ComposeFromGit,
		CustomLogPath:    p.CustomLogPath,
		LogParserType:    p.LogParserType,
		NodeID:           p.NodeID,
		Status:           p.Status,
		Containers:       containers,
		ContainerSummary: docker.SummarizeContainers(containers),
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	projects, err := h.svc.List(r.Context())
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list projects")
		return
	}
	resp := make([]Response, 0, len(projects))
	for i := range projects {
		resp = append(resp, toResponse(&projects[i], h.svc.Containers(r.Context(), &projects[i])))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"projects": resp})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	project, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to create project")
		return
	}
	// A new project has not been deployed, so it has no containers to ask for.
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"project": toResponse(project, []docker.ContainerInfo{})})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	project, ok := h.load(w, r)
	if !ok {
		return
	}
	h.writeProject(w, r, project)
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
	project, err := h.svc.Update(r.Context(), existing, in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to update project")
		return
	}
	h.writeProject(w, r, project)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to delete project")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) action(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}
	action := chi.URLParam(r, "action")
	result, err := h.svc.RunAction(r.Context(), id, action)
	if failed := (*ActionError)(nil); errors.As(err, &failed) {
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]any{"error": failed.Error(), "output": failed.Output})
		return
	}
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to fetch project")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status":            result.Status,
		"action":            action,
		"containers":        result.Containers,
		"container_summary": docker.SummarizeContainers(result.Containers),
		"output":            result.Output,
	})
}

// load returns the project of the {id} parameter, writing the error response itself when it fails.
func (h *Handler) load(w http.ResponseWriter, r *http.Request) (*db.Project, bool) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return nil, false
	}
	project, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to fetch project")
		return nil, false
	}
	return project, true
}

func (h *Handler) writeProject(w http.ResponseWriter, r *http.Request, p *db.Project) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"project": toResponse(p, h.svc.Containers(r.Context(), p))})
}
