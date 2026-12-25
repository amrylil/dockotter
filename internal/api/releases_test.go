package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/modules/deployments"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/runner"
)

// flakyExec is a server that can be taken offline.
type flakyExec struct {
	mockRunnerExecutor
	offline atomic.Bool
	pulls   atomic.Int32
}

func (f *flakyExec) ComposePull(ctx context.Context, p *db.Project, auth *docker.RegistryAuth, env []string, onLine func(string)) error {
	if f.offline.Load() {
		return errors.New("agent offline")
	}
	f.pulls.Add(1)
	return f.mockRunnerExecutor.ComposePull(ctx, p, auth, env, onLine)
}

func TestReleasesAPI(t *testing.T) {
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

	call := func(method, path string, body any, wantStatus int, out any) string {
		t.Helper()
		rec := env.doRequest(t, method, path, body, cookie)
		if rec.Code != wantStatus {
			t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body.String(), wantStatus)
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatalf("decode %s: %v", rec.Body.String(), err)
			}
		}
		return rec.Body.String()
	}
	node, err := db.CreateNode(t.Context(), env.db, "pemda", "hash", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"app", "app-A", "app-B"} {
		if err := os.MkdirAll(filepath.Join(env.allowedBase, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	var created struct {
		Project projects.Response `json:"project"`
	}
	call("POST", "/api/projects", map[string]any{
		"name": "App", "slug": "app", "deploy_mode": "pull", "work_dir": filepath.Join(env.allowedBase, "app"), "git_branch": "staging", "image_ref": "org/app",
	}, 201, &created)
	id := created.Project.ID
	for _, name := range []string{"A", "B"} {
		call("POST", fmt.Sprintf("/api/projects/%d/targets", id), map[string]any{
			"name": name, "node_id": node.ID, "branch": "main", "compose_name": "app-" + strings.ToLower(name), "work_dir": filepath.Join(env.allowedBase, "app-"+name),
		}, 201, nil)
	}

	push := func(ref, commit string, wantStatus int) (deps []db.Deployment, body string) {
		t.Helper()
		payload := fmt.Sprintf(`{"ref":%q,"checkout_sha":%q}`, ref, commit)
		req := httptest.NewRequest(http.MethodPost, "/api/webhooks/gitlab/app", strings.NewReader(payload))
		req.Header.Set("X-Gitlab-Token", created.Project.WebhookSecret)
		rec := httptest.NewRecorder()
		env.srv.Router().ServeHTTP(rec, req)
		if rec.Code != wantStatus {
			t.Fatalf("push %s = %d %s, want %d", ref, rec.Code, rec.Body.String(), wantStatus)
		}
		var resp struct {
			Deployment  db.Deployment   `json:"deployment"`
			Deployments []db.Deployment `json:"deployments"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if len(resp.Deployments) > 0 && resp.Deployment.ID != resp.Deployments[0].ID {
			t.Fatalf("deployment is not the first of deployments: %s", rec.Body.String())
		}
		for _, d := range resp.Deployments {
			waitAPIDeployment(t, env.db, d.ID)
		}
		return resp.Deployments, rec.Body.String()
	}

	remote.offline.Store(true)
	deps, body := push("refs/heads/main", "abc", 202)
	if len(deps) != 2 || deps[0].TargetName != "A" || deps[1].TargetName != "B" || deps[0].ReleaseID != deps[1].ReleaseID || panel.pulls.Load() != 0 {
		t.Fatalf("push to main started %s (panel pulled %d times)", body, panel.pulls.Load())
	}
	for ref, reason := range map[string]string{"refs/heads/feature": "branch mismatch", "refs/tags/main": "branch mismatch"} {
		if _, body := push(ref, "abc", 200); !strings.Contains(body, reason) {
			t.Fatalf("push to %s = %s, want %s", ref, body, reason)
		}
	}
	if _, body := push("refs/heads/main", strings.Repeat("0", 40), 200); !strings.Contains(body, "branch deleted") {
		t.Fatalf("branch deletion = %s", body)
	}

	// A deployment recorded before releases existed is still listed.
	if _, err := env.db.Exec(`INSERT INTO deployments (project_id, trigger_type, deploy_mode, status, commit_message) VALUES (?, 'manual', 'pull', 'success', 'old one')`, id); err != nil {
		t.Fatal(err)
	}
	if deps, _ := push("refs/heads/staging", "def", 202); len(deps) != 1 || deps[0].TargetName != "primary" || remote.pulls.Load() != 0 {
		t.Fatalf("push to staging started %+v", deps)
	}

	var list struct {
		Releases []deployments.Release `json:"releases"`
		Total    int                   `json:"total"`
	}
	releasesURL := fmt.Sprintf("/api/projects/%d/releases", id)
	call("GET", releasesURL, nil, 200, &list)
	if list.Total != 3 || len(list.Releases) != 3 {
		t.Fatalf("got %d of %d releases, want 3", len(list.Releases), list.Total)
	}
	// Nothing in the staging release can be rolled back to: the push did not say which image tag it shipped.
	staging, legacy, main := list.Releases[0], list.Releases[1], list.Releases[2]
	if staging.Branch != "staging" || staging.CommitHash != "def" || staging.RetryCount != 0 || staging.RollbackCount != 0 || len(staging.Deployments[0].Steps) != 5 {
		t.Fatalf("staging release = %+v", staging)
	}
	if legacy.ID != 0 || legacy.CommitMessage != "old one" || len(legacy.Deployments) != 1 {
		t.Fatalf("old deployment = %+v", legacy)
	}
	if main.Branch != "main" || main.RetryCount != 2 || main.RollbackCount != 0 || len(main.Deployments) != 2 {
		t.Fatalf("main release = %+v", main)
	}
	call("GET", releasesURL+"?limit=1&offset=2", nil, 200, &list)
	if list.Total != 3 || len(list.Releases) != 1 || list.Releases[0].ID != main.ID || len(list.Releases[0].Deployments) != 2 {
		t.Fatalf("last page = %+v", list)
	}

	retryURL, rollbackURL := fmt.Sprintf("/api/releases/%d/retry", main.ID), fmt.Sprintf("/api/releases/%d/rollback", main.ID)
	for _, url := range []string{retryURL, rollbackURL} {
		if rec := env.doRequest(t, "POST", url, nil); rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST %s without a session = %d, want 401", url, rec.Code)
		}
	}
	call("POST", rollbackURL, nil, 400, nil) // nothing succeeded yet
	remote.offline.Store(false)
	var started struct {
		Deployments []db.Deployment `json:"deployments"`
	}
	call("POST", retryURL, nil, 202, &started)
	for _, d := range started.Deployments {
		if got := waitAPIDeployment(t, env.db, d.ID); got.Status != "success" || got.ReleaseID != main.ID {
			t.Fatalf("retried deployment = %+v", got)
		}
	}
	if len(started.Deployments) != 2 {
		t.Fatalf("retry started %d deployments, want 2", len(started.Deployments))
	}
	call("POST", retryURL, nil, 409, nil)
	call("POST", "/api/releases/999/retry", nil, 404, nil)

	// Manual deployments can pick a branch or single targets.
	deployURL := fmt.Sprintf("/api/projects/%d/deploy", id)
	call("POST", deployURL, map[string]any{"target_ids": []int64{started.Deployments[1].TargetID}}, 202, &started)
	if len(started.Deployments) != 1 || started.Deployments[0].TargetName != "B" {
		t.Fatalf("deploy to B started %+v", started.Deployments)
	}
	call("POST", deployURL, map[string]any{"branch": "nope"}, 400, nil)
}
