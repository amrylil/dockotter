package webhooks

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/modules/deployments"
	"github.com/amrylil/dockpilot/internal/webhook"
)

const maxBodyBytes = 5 << 20 // 5 MiB

// Handler serves the webhook URLs of projects.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler returns a Handler for svc.
func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

// PublicRoutes adds the routes, which work without a session: every call is verified with the webhook
// secret of its project.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Post("/api/webhooks/github/{slug}", h.gitHubPush)
	r.Post("/api/webhooks/gitlab/{slug}", h.gitLabPush)
	r.Post("/api/webhooks/github/{slug}/status", h.status(h.readGitHub))
	r.Post("/api/webhooks/gitlab/{slug}/status", h.status(h.readGitLab))
}

// reader returns the project and the body of a call once its sender is verified. It writes the error
// response itself when that fails.
type reader func(w http.ResponseWriter, r *http.Request) (*db.Project, []byte, bool)

func (h *Handler) readGitHub(w http.ResponseWriter, r *http.Request) (*db.Project, []byte, bool) {
	project, ok := h.project(w, r)
	if !ok {
		return nil, nil, false
	}
	body, ok := readBody(w, r)
	if !ok {
		return nil, nil, false
	}
	if !webhook.VerifyGitHubSignature(project.WebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid webhook signature")
		return nil, nil, false
	}
	return project, body, true
}

func (h *Handler) readGitLab(w http.ResponseWriter, r *http.Request) (*db.Project, []byte, bool) {
	project, ok := h.project(w, r)
	if !ok {
		return nil, nil, false
	}
	if !webhook.VerifyGitLabToken(project.WebhookSecret, r.Header.Get("X-Gitlab-Token")) {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid gitlab webhook token")
		return nil, nil, false
	}
	body, ok := readBody(w, r)
	return project, body, ok
}

func (h *Handler) project(w http.ResponseWriter, r *http.Request) (*db.Project, bool) {
	project, err := h.svc.Project(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load project")
		return nil, false
	}
	return project, true
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "failed to read webhook body")
		return nil, false
	}
	return body, true
}

func (h *Handler) gitHubPush(w http.ResponseWriter, r *http.Request) {
	project, body, ok := h.readGitHub(w, r)
	if !ok {
		return
	}
	switch strings.ToLower(strings.TrimSpace(r.Header.Get("X-GitHub-Event"))) {
	case "ping":
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "pong"})
		return
	case "", "push":
	default:
		writeIgnored(w, "unsupported event")
		return
	}
	result, err := h.svc.GitHubPush(r.Context(), project, body)
	h.writePush(w, r, result, err, "failed to enqueue github webhook deployment")
}

func (h *Handler) gitLabPush(w http.ResponseWriter, r *http.Request) {
	project, body, ok := h.readGitLab(w, r)
	if !ok {
		return
	}
	result, err := h.svc.GitLabPush(r.Context(), project, body)
	h.writePush(w, r, result, err, "failed to enqueue gitlab webhook deployment")
}

func (h *Handler) writePush(w http.ResponseWriter, r *http.Request, result *PushResult, err error, fallback string) {
	switch {
	case err != nil:
		httpx.Fail(h.logger, w, r, err, fallback)
	case result.Ignored != "":
		writeIgnored(w, result.Ignored)
	default:
		deployments.WriteStarted(w, result.Started)
	}
}

func writeIgnored(w http.ResponseWriter, reason string) {
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ignored", "reason": reason})
}

// status tells the sender of a webhook how the release it started is doing.
func (h *Handler) status(read reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		project, body, ok := read(w, r)
		if !ok {
			return
		}
		var req struct {
			ReleaseID int64 `json:"release_id"`
		}
		if err := json.Unmarshal(body, &req); err != nil || req.ReleaseID <= 0 {
			httpx.WriteError(w, http.StatusBadRequest, "release_id is required")
			return
		}
		status, err := h.svc.ReleaseStatus(r.Context(), project, req.ReleaseID)
		if err != nil {
			httpx.Fail(h.logger, w, r, err, "failed to load release")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, status)
	}
}
