package api

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/amrylil/dockpilot/internal/modules/projects"
)

func TestComposeFromGitSetting(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)
	rec := env.doRequest(t, "POST", "/api/registries", map[string]any{"name": "GHCR", "host": "ghcr.io", "push_user": "ci", "push_token": "t"}, cookie)
	var made struct {
		Registry struct {
			ID int64 `json:"id"`
		} `json:"registry"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || made.Registry.ID == 0 {
		t.Fatalf("create registry = %d %s", rec.Code, rec.Body.String())
	}

	url, method, wantStatus := "/api/projects", "POST", 201
	save := func(fields map[string]any) projects.Response {
		t.Helper()
		body := map[string]any{
			"name": "App", "slug": "app", "deploy_mode": "build", "work_dir": filepath.Join(env.allowedBase, "app"),
			"image_ref": "ghcr.io/org/app", "git_repo_url": "https://github.com/org/app.git", "registry_id": made.Registry.ID,
		}
		for k, v := range fields {
			body[k] = v
		}
		rec := env.doRequest(t, method, url, body, cookie)
		if rec.Code != wantStatus {
			t.Fatalf("%s %s %v = %d %s, want %d", method, url, fields, rec.Code, rec.Body.String(), wantStatus)
		}
		var res struct {
			Project projects.Response `json:"project"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		return res.Project
	}

	wantStatus = 400
	save(map[string]any{"compose_from_git": true, "deploy_mode": "pull"})
	save(map[string]any{"compose_from_git": true, "registry_id": 0})
	wantStatus = 201
	p := save(nil)
	if p.ComposeFromGit {
		t.Fatal("the option is on by default")
	}

	url, method, wantStatus = fmt.Sprintf("/api/projects/%d", p.ID), "PUT", 200
	if !save(map[string]any{"compose_from_git": true}).ComposeFromGit {
		t.Fatal("the option was not saved")
	}
	if !save(nil).ComposeFromGit {
		t.Fatal("an omitted option was turned off")
	}
	// A client that does not know the option can still change the mode.
	if save(map[string]any{"deploy_mode": "pull"}).ComposeFromGit || save(nil).ComposeFromGit {
		t.Fatal("the option survived a mode that cannot use it")
	}
}
