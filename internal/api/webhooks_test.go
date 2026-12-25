package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/modules/webhooks"
	"github.com/amrylil/dockpilot/internal/runner"
)

// TestWebhookFromWorkflow covers a CI workflow that builds the image itself: it sends the tag it
// pushed, then asks how the deployment went.
func TestWebhookFromWorkflow(t *testing.T) {
	env := setupTestEnv(t)
	newExec := func() *flakyExec {
		return &flakyExec{mockRunnerExecutor: mockRunnerExecutor{LocalExecutor: *executor.NewLocalExecutor(nil, metrics.NewCollector(env.cfg.DataDir, time.Second))}}
	}
	panel, remote := newExec(), newExec()
	resolver := executor.NewResolver(panel, func(int64) executor.Executor { return remote })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mgr := runner.NewManager(env.db, env.cfg, resolver, logger)
	mgr.SetVerifyWindow(50 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	env.srv = NewServer(env.db, env.cfg, resolver, mgr, logger)
	cookie := env.loginAsAdmin(t)

	create := func(slug, mode string) *db.Project {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(env.allowedBase, slug), 0o750); err != nil {
			t.Fatal(err)
		}
		rec := env.doRequest(t, "POST", "/api/projects", map[string]any{
			"name": slug, "slug": slug, "deploy_mode": mode, "work_dir": filepath.Join(env.allowedBase, slug), "git_branch": "main",
			"image_ref": "org/app", "git_repo_url": "https://example.com/org/app.git",
		}, cookie)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s = %d %s", slug, rec.Code, rec.Body.String())
		}
		project, err := db.GetProjectBySlug(t.Context(), env.db, slug)
		if err != nil {
			t.Fatal(err)
		}
		return project
	}
	app, other, built := create("app", "pull"), create("other", "pull"), create("built", "build")
	node, err := db.CreateNode(t.Context(), env.db, "pemda", "hash", "")
	if err != nil {
		t.Fatal(err)
	}
	pemdaDir := filepath.Join(env.allowedBase, "app-pemda")
	if err := os.MkdirAll(pemdaDir, 0o750); err != nil {
		t.Fatal(err)
	}
	pemda, err := db.CreateTarget(t.Context(), env.db, &db.Target{
		ProjectID: app.ID, Name: "Pemda A", NodeID: node.ID, Branch: "main", WorkDir: pemdaDir, ComposeFile: "docker-compose.yml", ComposeName: "app-pemda",
	})
	if err != nil {
		t.Fatal(err)
	}

	// send posts a body the way each provider authenticates it.
	send := func(provider string, project *db.Project, secret, suffix, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/webhooks/"+provider+"/"+project.Slug+suffix, strings.NewReader(body))
		if provider == "github" {
			mac := hmac.New(sha256.New, []byte(secret))
			_, _ = mac.Write([]byte(body))
			req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		} else {
			req.Header.Set("X-Gitlab-Token", secret)
		}
		rec := httptest.NewRecorder()
		env.srv.Router().ServeHTTP(rec, req)
		return rec
	}
	deploy := func(provider, tag string) (releaseID int64) {
		t.Helper()
		rec := send(provider, app, app.WebhookSecret, "", fmt.Sprintf(`{"ref":"refs/heads/main","image_tag":%q}`, tag))
		var resp struct {
			Deployments []db.Deployment `json:"deployments"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || rec.Code != http.StatusAccepted || len(resp.Deployments) != 2 {
			t.Fatalf("%s deploy = %d %s", provider, rec.Code, rec.Body.String())
		}
		for _, d := range resp.Deployments {
			if got := waitAPIDeployment(t, env.db, d.ID); got.ImageTag != tag {
				t.Errorf("%s recorded tag %q, want %q", provider, got.ImageTag, tag)
			}
		}
		return resp.Deployments[0].ReleaseID
	}
	type statusResponse struct {
		Status  string                  `json:"status"`
		Targets []webhooks.TargetStatus `json:"targets"`
	}
	expectStatus := func(provider string, releaseID int64, want statusResponse) {
		t.Helper()
		rec := send(provider, app, app.WebhookSecret, "/status", fmt.Sprintf(`{"release_id":%d}`, releaseID))
		wantBody, _ := json.Marshal(want)
		var got statusResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d %s", provider, rec.Code, rec.Body.String())
		}
		if gotBody, _ := json.Marshal(got); string(gotBody) != string(wantBody) {
			t.Errorf("%s status = %s, want %s", provider, gotBody, wantBody)
		}
		if strings.Contains(rec.Body.String(), "offline") || strings.Contains(rec.Body.String(), env.allowedBase) {
			t.Errorf("status exposes details of the server: %s", rec.Body.String())
		}
	}

	for _, provider := range []string{"github", "gitlab"} {
		tag := provider + "-abc123"
		id := deploy(provider, tag)
		expectStatus(provider, id, statusResponse{"success", []webhooks.TargetStatus{{Name: "primary", Status: "success"}, {Name: "Pemda A", Status: "success"}}})
		raw, err := os.ReadFile(filepath.Join(pemdaDir, ".env"))
		if err != nil || !strings.Contains(string(raw), tag) {
			t.Errorf("%s: .env = %q, %v; want tag %s", provider, raw, err, tag)
		}

		remote.offline.Store(true)
		failed := deploy(provider, tag)
		remote.offline.Store(false)
		expectStatus(provider, failed, statusResponse{"failed", []webhooks.TargetStatus{{Name: "primary", Status: "success"}, {Name: "Pemda A", Status: "failed", FailedStep: "pull"}}})

		// One failure is not the final outcome while another target is still working.
		setPrimary := func(status string) {
			if _, err := env.db.Exec(`UPDATE deployments SET status = ? WHERE release_id = ? AND target_id <> ?`, status, failed, pemda.ID); err != nil {
				t.Fatal(err)
			}
		}
		setPrimary("running")
		expectStatus(provider, failed, statusResponse{"running", []webhooks.TargetStatus{{Name: "primary", Status: "running"}, {Name: "Pemda A", Status: "failed", FailedStep: "pull"}}})
		setPrimary("success")

		// A retry replaces the failed attempt.
		retried, err := mgr.RetryRelease(t.Context(), failed)
		if err != nil || len(retried) != 1 {
			t.Fatalf("retry = %+v, %v", retried, err)
		}
		waitAPIDeployment(t, env.db, retried[0].ID)
		expectStatus(provider, failed, statusResponse{"success", []webhooks.TargetStatus{{Name: "primary", Status: "success"}, {Name: "Pemda A", Status: "success"}}})

		statusBody := fmt.Sprintf(`{"release_id":%d}`, id)
		for name, c := range map[string]struct {
			rec  *httptest.ResponseRecorder
			want int
		}{
			"wrong secret":            {send(provider, app, "wrong", "/status", statusBody), 401},
			"release of another app":  {send(provider, other, other.WebhookSecret, "/status", statusBody), 404},
			"unknown release":         {send(provider, app, app.WebhookSecret, "/status", `{"release_id":9999}`), 404},
			"no release":              {send(provider, app, app.WebhookSecret, "/status", `{}`), 400},
			"invalid tag":             {send(provider, app, app.WebhookSecret, "", `{"ref":"refs/heads/main","image_tag":"a b"}`), 400},
			"tag for a built project": {send(provider, built, built.WebhookSecret, "", `{"ref":"refs/heads/main","image_tag":"v1"}`), 400},
		} {
			if c.rec.Code != c.want {
				t.Errorf("%s: %s = %d %s, want %d", provider, name, c.rec.Code, c.rec.Body.String(), c.want)
			}
		}
	}
}
