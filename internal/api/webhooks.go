package api

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/webhook"
)

const maxWebhookBodyBytes = 5 << 20 // 5 MiB

func (s *Server) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	project, err := db.GetProjectBySlug(r.Context(), s.db, slug)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load project")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read webhook body")
		return
	}

	sig := r.Header.Get("X-Hub-Signature-256")
	if !webhook.VerifyGitHubSignature(project.WebhookSecret, body, sig) {
		writeError(w, http.StatusUnauthorized, "invalid webhook signature")
		return
	}

	event := strings.ToLower(strings.TrimSpace(r.Header.Get("X-GitHub-Event")))
	if event == "ping" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "pong"})
		return
	}
	if event != "" && event != "push" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored", "reason": "unsupported event"})
		return
	}

	pushInfo, err := webhook.ParseGitHubPush(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid github push payload")
		return
	}

	targetBranch := project.GitBranch
	if targetBranch == "" {
		targetBranch = "main"
	}
	if !webhook.MatchesBranch(pushInfo.Ref, targetBranch) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "ignored",
			"reason": "branch mismatch",
		})
		return
	}

	dep, err := s.runner.Enqueue(r.Context(), runner.DeployRequest{
		ProjectID:     project.ID,
		TriggerType:   "webhook",
		CommitHash:    pushInfo.CommitHash,
		CommitMessage: pushInfo.CommitMessage,
	})
	if err != nil {
		if errors.Is(err, runner.ErrInvalidDeployRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if s.logger != nil {
			s.logger.Error("github webhook enqueue failed", "slug", slug, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to enqueue webhook deployment")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"deployment": dep,
	})
}

func (s *Server) handleGitLabWebhook(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	project, err := db.GetProjectBySlug(r.Context(), s.db, slug)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load project")
		return
	}

	token := r.Header.Get("X-Gitlab-Token")
	if !webhook.VerifyGitLabToken(project.WebhookSecret, token) {
		writeError(w, http.StatusUnauthorized, "invalid gitlab webhook token")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read webhook body")
		return
	}

	pushInfo, err := webhook.ParseGitLabPush(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid gitlab push payload")
		return
	}

	targetBranch := project.GitBranch
	if targetBranch == "" {
		targetBranch = "main"
	}
	if !webhook.MatchesBranch(pushInfo.Ref, targetBranch) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "ignored",
			"reason": "branch mismatch",
		})
		return
	}

	dep, err := s.runner.Enqueue(r.Context(), runner.DeployRequest{
		ProjectID:     project.ID,
		TriggerType:   "webhook",
		CommitHash:    pushInfo.CommitHash,
		CommitMessage: pushInfo.CommitMessage,
	})
	if err != nil {
		if errors.Is(err, runner.ErrInvalidDeployRequest) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if s.logger != nil {
			s.logger.Error("gitlab webhook enqueue failed", "slug", slug, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to enqueue webhook deployment")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"deployment": dep,
	})
}
