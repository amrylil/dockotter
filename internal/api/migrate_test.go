package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/runner"
)

type migrateExec struct {
	mockRunnerExecutor
	mu  sync.Mutex
	ran []string
}

func (m *migrateExec) ComposeMigrate(_ context.Context, p *db.Project, service string, command, _ []string, _ func(string)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ran = append(m.ran, fmt.Sprintf("%s/%s %s", p.Slug, service, strings.Join(command, "|")))
	return nil
}

func TestMigrationAPI(t *testing.T) {
	env := setupTestEnv(t)
	exec := &migrateExec{mockRunnerExecutor: mockRunnerExecutor{LocalExecutor: *executor.NewLocalExecutor(nil, metrics.NewCollector(env.cfg.DataDir, time.Second))}}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mgr := runner.NewManager(env.db, env.cfg, exec, logger)
	mgr.SetVerifyWindow(50 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	env.srv = NewServer(env.db, env.cfg, exec, mgr, logger)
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
	with := func(fields map[string]any) map[string]any {
		body := map[string]any{"name": "App", "slug": "app", "deploy_mode": "pull", "work_dir": filepath.Join(env.allowedBase, "app"), "image_ref": "org/app"}
		for k, v := range fields {
			body[k] = v
		}
		return body
	}
	for name, fields := range map[string]map[string]any{
		"command without a service": {"migrate_command": "app migrate"},
		"service without a command": {"migrate_service": "web"},
		"flag as service":           {"migrate_service": "--entrypoint=sh", "migrate_command": "app migrate"},
		"unfinished quote":          {"migrate_service": "web", "migrate_command": `app "migrate`},
		"empty program":             {"migrate_service": "web", "migrate_command": `""`},
	} {
		if rec := env.doRequest(t, "POST", "/api/projects", with(fields), cookie); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s, want 400", name, rec.Code, rec.Body.String())
		}
	}

	if err := os.MkdirAll(filepath.Join(env.allowedBase, "app"), 0o750); err != nil {
		t.Fatal(err)
	}
	var proj struct {
		Project projects.Response `json:"project"`
	}
	call("POST", "/api/projects", with(nil), 201, &proj)
	projectURL := fmt.Sprintf("/api/projects/%d", proj.Project.ID)
	targets, err := db.ListTargets(t.Context(), env.db, proj.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	targetURL := fmt.Sprintf("/api/targets/%d", targets[0].ID)
	refused := func(reason string) {
		t.Helper()
		if msg := call("POST", targetURL+"/migrate", nil, 400, nil); !strings.Contains(msg, reason) {
			t.Fatalf("refusal = %s, want %q", msg, reason)
		}
	}
	refused("no migration command")
	call("PUT", projectURL, with(map[string]any{"migrate_service": "web", "migrate_command": "app migrate --all"}), 200, nil)
	call("PUT", projectURL, with(nil), 200, &proj) // omitted settings are kept
	if proj.Project.MigrateService != "web" || proj.Project.MigrateCommand != "app migrate --all" {
		t.Fatalf("project after an update without migration settings = %+v", proj.Project)
	}
	refused("turned off")
	call("PUT", targetURL, map[string]any{"migrate_mode": "manual"}, 200, nil)
	refused("deploy to this target")
	if rec := env.doRequest(t, "POST", targetURL+"/migrate", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("migration without a session = %d, want 401", rec.Code)
	}
	call("POST", "/api/targets/999/migrate", nil, 404, nil)

	var started struct {
		Deployment db.Deployment `json:"deployment"`
	}
	call("POST", projectURL+"/deploy", map[string]any{"image_tag": "v7"}, 202, &started)
	if d := waitAPIDeployment(t, env.db, started.Deployment.ID); d.Status != "success" || len(exec.ran) != 0 {
		t.Fatalf("deployment to a manual target = %+v, migrations %v; want success and none", d, exec.ran)
	}
	call("POST", targetURL+"/migrate", nil, 202, &started)
	done := waitAPIDeployment(t, env.db, started.Deployment.ID)
	exec.mu.Lock()
	defer exec.mu.Unlock()
	if done.Status != "success" || done.Kind != db.KindMigrate || done.ImageTag != "v7" || len(exec.ran) != 1 || exec.ran[0] != "app/web app|migrate|--all" {
		t.Fatalf("migration = %+v, ran %v", done, exec.ran)
	}

	call("PUT", projectURL, with(map[string]any{"migrate_service": "", "migrate_command": ""}), 200, &proj)
	if proj.Project.MigrateCommand != "" || proj.Project.MigrateService != "" {
		t.Fatalf("migration settings were not cleared: %+v", proj.Project)
	}
}
