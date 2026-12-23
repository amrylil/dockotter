package api

import (
	"encoding/json"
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

// webhookReader loads the project of a webhook request and returns the body once the sender is
// verified. It writes the error response itself when that fails.
type webhookReader func(w http.ResponseWriter, r *http.Request) (*db.Project, []byte, bool)

func (s *Server) readGitHubWebhook(w http.ResponseWriter, r *http.Request) (*db.Project, []byte, bool) {
	project, ok := s.webhookProject(w, r)
	if !ok {
		return nil, nil, false
	}
	body, ok := readWebhookBody(w, r)
	if !ok {
		return nil, nil, false
	}
	if !webhook.VerifyGitHubSignature(project.WebhookSecret, body, r.Header.Get("X-Hub-Signature-256")) {
		writeError(w, http.StatusUnauthorized, "invalid webhook signature")
		return nil, nil, false
	}
	return project, body, true
}

func (s *Server) readGitLabWebhook(w http.ResponseWriter, r *http.Request) (*db.Project, []byte, bool) {
	project, ok := s.webhookProject(w, r)
	if !ok {
		return nil, nil, false
	}
	if !webhook.VerifyGitLabToken(project.WebhookSecret, r.Header.Get("X-Gitlab-Token")) {
		writeError(w, http.StatusUnauthorized, "invalid gitlab webhook token")
		return nil, nil, false
	}
	body, ok := readWebhookBody(w, r)
	return project, body, ok
}

func (s *Server) webhookProject(w http.ResponseWriter, r *http.Request) (*db.Project, bool) {
	project, err := db.GetProjectBySlug(r.Context(), s.db, strings.TrimSpace(chi.URLParam(r, "slug")))
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "project not found")
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load project")
		return nil, false
	}
	return project, true
}

func readWebhookBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read webhook body")
		return nil, false
	}
	return body, true
}

func (s *Server) handleGitHubWebhook(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}
	project, body, ok := s.readGitHubWebhook(w, r)
	if !ok {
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

	push, err := webhook.ParseGitHubPush(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid github push payload")
		return
	}
	s.deployPush(w, r, "github", push.Ref, runner.DeployRequest{
		ProjectID: project.ID, CommitHash: push.CommitHash, CommitMessage: push.CommitMessage, ImageTag: push.ImageTag,
	})
}

func (s *Server) handleGitLabWebhook(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}
	project, body, ok := s.readGitLabWebhook(w, r)
	if !ok {
		return
	}

	push, err := webhook.ParseGitLabPush(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid gitlab push payload")
		return
	}
	s.deployPush(w, r, "gitlab", push.Ref, runner.DeployRequest{
		ProjectID: project.ID, CommitHash: push.CommitHash, CommitMessage: push.CommitMessage, ImageTag: push.ImageTag,
	})
}

// deployPush starts a release on every target that follows the pushed branch.
func (s *Server) deployPush(w http.ResponseWriter, r *http.Request, provider, ref string, req runner.DeployRequest) {
	branch := strings.TrimPrefix(strings.TrimSpace(ref), "refs/heads/")
	ignore := func(reason string) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored", "reason": reason})
	}
	switch {
	case branch == "" || strings.HasPrefix(branch, "refs/"):
		ignore("branch mismatch")
		return
	case len(req.CommitHash) >= 40 && strings.Trim(req.CommitHash, "0") == "":
		ignore("branch deleted")
		return
	}

	req.TriggerType, req.Branch = "webhook", branch
	deployments, err := s.runner.EnqueueRelease(r.Context(), req)
	if errors.Is(err, runner.ErrNoTargetForBranch) {
		ignore("branch mismatch")
		return
	}
	s.writeDeployments(w, deployments, err, "failed to enqueue "+provider+" webhook deployment")
}

// releaseTargetStatus is what a CI job learns about one part of a release. CI logs may be public, so
// it leaves out error messages and server paths.
type releaseTargetStatus struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	FailedStep string `json:"failed_step,omitempty"`
}

// handleWebhookStatus tells the sender of a webhook how the release it started is doing.
func (s *Server) handleWebhookStatus(read webhookReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		project, body, ok := read(w, r)
		if !ok {
			return
		}
		var req struct {
			ReleaseID int64 `json:"release_id"`
		}
		if err := json.Unmarshal(body, &req); err != nil || req.ReleaseID <= 0 {
			writeError(w, http.StatusBadRequest, "release_id is required")
			return
		}
		release, err := db.GetReleaseByID(r.Context(), s.db, req.ReleaseID)
		if errors.Is(err, db.ErrNotFound) || (err == nil && release.ProjectID != project.ID) {
			writeError(w, http.StatusNotFound, "release not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load release")
			return
		}

		latest := latestAttempts(release.Deployments)
		if err := s.loadSteps(r.Context(), latest); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load release")
			return
		}
		status := "success"
		if len(latest) == 0 { // Every target was deleted, so nothing is running this release.
			status = "failed"
		}
		targets := make([]releaseTargetStatus, 0, len(latest))
		for _, d := range latest {
			t := releaseTargetStatus{Name: d.TargetName, Status: d.Status}
			if d.Kind == db.KindBuild {
				t.Name = "build"
			}
			for _, step := range d.Steps {
				if step.Status == db.StepFailed {
					t.FailedStep = step.Name
				}
			}
			switch {
			case d.Status == "pending" || d.Status == "running":
				status = "running" // Even if another target failed: the outcome is not final yet.
			case d.Status != "success" && status != "running":
				status = "failed"
			}
			targets = append(targets, t)
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": status, "targets": targets})
	}
}

// latestAttempts returns the newest deployment of each target, and the newest build, in the order they
// were first started. Deployments of deleted targets are left out.
func latestAttempts(deployments []db.Deployment) []*db.Deployment {
	var latest []*db.Deployment
	index := make(map[int64]int) // by target ID, with 0 for the build
	for i := range deployments {
		d := &deployments[i]
		if d.Kind != db.KindBuild && (d.Kind != db.KindDeploy || d.TargetID == 0) {
			continue
		}
		if at, seen := index[d.TargetID]; seen {
			latest[at] = d
			continue
		}
		index[d.TargetID] = len(latest)
		latest = append(latest, d)
	}
	return latest
}
