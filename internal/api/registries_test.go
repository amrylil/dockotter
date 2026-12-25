package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/registries"
)

// loginExec records registry logins as "node:user" and accepts only tokens starting with "good".
type loginExec struct {
	executor.LocalExecutor
	node  int64
	calls *[]string
}

func (l *loginExec) RegistryLogin(_ context.Context, auth docker.RegistryAuth) error {
	*l.calls = append(*l.calls, fmt.Sprintf("%d:%s@%s", l.node, auth.Username, auth.Host))
	if !strings.HasPrefix(auth.Password, "good") {
		return errors.New("unauthorized")
	}
	return nil
}

func TestRegistriesAPI(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)
	var calls []string
	exec := executor.NewResolver(&loginExec{node: 1, calls: &calls}, func(id int64) executor.Executor {
		return &loginExec{node: id, calls: &calls}
	})
	env.srv = NewServer(env.db, env.cfg, exec, env.runner, nil)
	node, err := db.CreateNode(t.Context(), env.db, "pemda-a", "hash", "")
	if err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	// Every response is checked for token leaks.
	call := func(method, path string, body any, wantStatus int, out any) string {
		t.Helper()
		rec := env.doRequest(t, method, path, body, cookie)
		if rec.Code != wantStatus {
			t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body.String(), wantStatus)
		}
		if strings.Contains(rec.Body.String(), "good-") || strings.Contains(rec.Body.String(), "token_enc") {
			t.Fatalf("%s %s leaked a token: %s", method, path, rec.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
				t.Fatalf("decode %s: %v", rec.Body.String(), err)
			}
		}
		return rec.Body.String()
	}
	type m = map[string]any

	if rec := env.doRequest(t, "GET", "/api/registries", nil); rec.Code != 401 {
		t.Fatalf("registries without a session = %d, want 401", rec.Code)
	}
	for name, body := range map[string]m{
		"no name":       {"host": "ghcr.io", "pull_user": "u", "pull_token": "t"},
		"http host":     {"name": "x", "host": "http://ghcr.io", "pull_user": "u", "pull_token": "t"},
		"no login":      {"name": "x", "host": "ghcr.io"},
		"missing token": {"name": "x", "host": "ghcr.io", "push_user": "u"},
		"missing user":  {"name": "x", "host": "ghcr.io", "push_token": "t", "pull_user": "u", "pull_token": "t"},
	} {
		if rec := env.doRequest(t, "POST", "/api/registries", body, cookie); rec.Code != 400 {
			t.Errorf("%s = %d %s, want 400", name, rec.Code, rec.Body.String())
		}
	}

	var made struct {
		Registry registries.Response `json:"registry"`
	}
	full := m{"name": "GHCR", "host": "https://ghcr.io/", "push_user": "ci", "push_token": "good-push", "pull_user": "reader", "pull_token": "good-pull"}
	call("POST", "/api/registries", full, 201, &made)
	if r := made.Registry; r.Host != "ghcr.io" || !r.HasPushToken || !r.HasPullToken {
		t.Fatalf("created registry = %+v", r)
	}
	call("POST", "/api/registries", full, 409, nil)
	regURL := fmt.Sprintf("/api/registries/%d", made.Registry.ID)

	var stored string
	if err := env.db.QueryRow(`SELECT push_token_enc || pull_token_enc FROM registries`).Scan(&stored); err != nil || strings.Contains(stored, "good") {
		t.Fatalf("tokens not encrypted at rest: %q, err %v", stored, err)
	}

	// The push login never leaves the panel.
	var tested struct {
		Results []registries.TestResult `json:"results"`
	}
	call("POST", regURL+"/test", m{}, 200, &tested)
	call("POST", regURL+"/test", m{"node_id": node.ID}, 200, nil)
	if got, want := strings.Join(calls, " "), fmt.Sprintf("1:ci@ghcr.io 1:reader@ghcr.io %d:reader@ghcr.io", node.ID); got != want {
		t.Errorf("logins = %q, want %q", got, want)
	}
	if len(tested.Results) != 2 || !tested.Results[0].OK || !tested.Results[1].OK {
		t.Errorf("test results = %+v, want both accepted", tested.Results)
	}
	call("POST", regURL+"/test", m{"node_id": 999}, 400, nil)

	// Empty tokens are kept, and an empty user removes its login.
	call("PUT", regURL, m{"name": "GitHub", "host": "ghcr.io", "push_user": "ci", "pull_user": "reader", "pull_token": "bad"}, 200, &made)
	call("POST", regURL+"/test", m{}, 200, &tested)
	if !tested.Results[0].OK || tested.Results[1].OK || tested.Results[1].Error == "" {
		t.Errorf("after updating only the pull token = %+v", tested.Results)
	}
	call("PUT", regURL, m{"name": "GitHub", "host": "ghcr.io", "push_user": "ci"}, 200, &made)
	if made.Registry.HasPullToken || !made.Registry.HasPushToken {
		t.Errorf("after removing the pull login = %+v", made.Registry)
	}
	call("POST", regURL+"/test", m{"node_id": node.ID}, 400, nil)

	// Stored tokens are never offered to another host.
	call("PUT", regURL, m{"name": "GitHub", "host": "evil.example.com", "push_user": "ci"}, 400, nil)

	// Projects select a registry; omitting registry_id keeps the choice.
	project := m{"name": "App", "slug": "app", "deploy_mode": "pull", "work_dir": filepath.Join(env.allowedBase, "app"), "image_ref": "ghcr.io/org/app", "registry_id": made.Registry.ID}
	with := func(key string, value any) m {
		out := m{}
		for k, v := range project {
			out[k] = v
		}
		out[key] = value
		return out
	}
	call("POST", "/api/projects", with("registry_id", 999), 400, nil)
	if msg := call("POST", "/api/projects", with("image_ref", "org/app"), 400, nil); !strings.Contains(msg, "ghcr.io") {
		t.Errorf("wrong image host message = %s", msg)
	}
	var proj struct {
		Project projects.Response `json:"project"`
	}
	call("POST", "/api/projects", project, 201, &proj)
	projURL := fmt.Sprintf("/api/projects/%d", proj.Project.ID)
	delete(project, "registry_id")
	call("PUT", projURL, project, 200, &proj)
	if proj.Project.RegistryID != made.Registry.ID {
		t.Errorf("registry_id = %d after an update without it, want it kept", proj.Project.RegistryID)
	}

	call("DELETE", regURL, nil, 409, nil)
	call("PUT", regURL, m{"name": "GitHub", "host": "quay.io", "push_user": "ci", "push_token": "good-new"}, 409, nil)
	call("PUT", projURL, with("registry_id", 0), 200, &proj)
	if proj.Project.RegistryID != 0 {
		t.Errorf("registry_id = %d after clearing", proj.Project.RegistryID)
	}
	call("DELETE", regURL, nil, 200, nil)
	call("DELETE", regURL, nil, 404, nil)
}
