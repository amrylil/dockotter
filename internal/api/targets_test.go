package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/targets"
)

func TestTargetsAPI(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)

	node, err := db.CreateNode(t.Context(), env.db, "pemda-a", "hash", "")
	if err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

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

	appDir := filepath.Join(env.allowedBase, "app")
	var proj struct {
		Project projects.Response `json:"project"`
	}
	projectBody := map[string]any{"name": "App", "slug": "app", "deploy_mode": "build", "work_dir": appDir, "git_branch": "staging"}
	call("POST", "/api/projects", projectBody, 201, &proj)
	targetsURL := fmt.Sprintf("/api/projects/%d/targets", proj.Project.ID)

	if rec := env.doRequest(t, "GET", targetsURL, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("targets without a session = %d, want 401", rec.Code)
	}

	var list struct {
		Targets []targets.Response `json:"targets"`
	}
	call("GET", targetsURL, nil, 200, &list)
	if len(list.Targets) != 1 || !list.Targets[0].IsPrimary || list.Targets[0].Branch != "staging" {
		t.Fatalf("new project targets = %+v, want one primary on staging", list.Targets)
	}
	primaryURL := fmt.Sprintf("/api/targets/%d", list.Targets[0].ID)

	for name, body := range map[string]map[string]any{
		"no name":       {"node_id": node.ID},
		"unknown node":  {"name": "x", "node_id": 999},
		"outside base":  {"name": "x", "node_id": node.ID, "work_dir": "/etc"},
		"escaping file": {"name": "x", "node_id": node.ID, "compose_file": "../x.yml"},
		"bad branch":    {"name": "x", "node_id": node.ID, "branch": "--upload-pack=x"},
		"bad migration": {"name": "x", "node_id": node.ID, "compose_name": "y", "migrate_mode": "yes"},
		"bad compose":   {"name": "x", "node_id": node.ID, "compose_name": "Bad Name"},
	} {
		if rec := env.doRequest(t, "POST", targetsURL, body, cookie); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s, want 400", name, rec.Code, rec.Body.String())
		}
	}
	if msg := call("POST", targetsURL, map[string]any{"name": "same place"}, 409, nil); !strings.Contains(msg, "already used") {
		t.Errorf("duplicate location message = %s", msg)
	}

	var made struct {
		Target targets.Response `json:"target"`
	}
	call("POST", targetsURL, map[string]any{"name": "Pemda A", "node_id": node.ID, "branch": "main"}, 201, &made)
	if got := made.Target; got.IsPrimary || got.MigrateMode != "off" || got.WorkDir != appDir || got.ComposeName != "app" || got.Branch != "main" {
		t.Fatalf("created target = %+v, want project defaults for omitted fields", got)
	}
	pemdaURL := fmt.Sprintf("/api/targets/%d", made.Target.ID)

	call("PUT", pemdaURL, map[string]any{"branch": "release"}, 200, &made)
	if made.Target.Name != "Pemda A" || made.Target.Branch != "release" {
		t.Errorf("partial update = %+v", made.Target)
	}
	call("PUT", primaryURL, map[string]any{"name": "Staging"}, 200, &made)
	if made.Target.Name != "Staging" || made.Target.Branch != "staging" {
		t.Errorf("renamed primary = %+v", made.Target)
	}
	call("PUT", primaryURL, map[string]any{"branch": "main"}, 400, nil)

	// The migration mode is set per target, the primary one included, and kept when omitted.
	call("PUT", primaryURL, map[string]any{"migrate_mode": "auto"}, 200, nil)
	call("PUT", pemdaURL, map[string]any{"migrate_mode": "manual"}, 200, nil)
	call("PUT", pemdaURL, map[string]any{"migrate_mode": "always"}, 400, nil)
	call("PUT", pemdaURL, map[string]any{"branch": "main"}, 200, nil)
	call("PUT", fmt.Sprintf("/api/projects/%d", proj.Project.ID), projectBody, 200, nil)
	call("GET", targetsURL, nil, 200, &list)
	if list.Targets[0].MigrateMode != "auto" || list.Targets[1].MigrateMode != "manual" {
		t.Errorf("migration modes = %+v", list.Targets)
	}
	call("DELETE", primaryURL, nil, 409, nil)

	// Overrides are stored encrypted, masked by default, and separate from the shared values.
	secret := "pemda-a-password"
	masked := call("PUT", pemdaURL+"/env", map[string]any{"env_vars": []map[string]any{{"key": "DB_PASSWORD", "value": secret, "is_secret": true}}}, 200, nil)
	masked += call("GET", pemdaURL+"/env", nil, 200, nil)
	if strings.Contains(masked, secret) {
		t.Errorf("secret override leaked: %s", masked)
	}
	if body := call("GET", pemdaURL+"/env?reveal=true", nil, 200, nil); !strings.Contains(body, secret) {
		t.Errorf("reveal did not return the override: %s", body)
	}
	if body := call("GET", fmt.Sprintf("/api/projects/%d/env?reveal=true", proj.Project.ID), nil, 200, nil); strings.Contains(body, "DB_PASSWORD") {
		t.Errorf("override appeared in the shared values: %s", body)
	}
	var stored string
	if err := env.db.QueryRow(`SELECT value_enc FROM target_env_vars`).Scan(&stored); err != nil || strings.Contains(stored, secret) {
		t.Errorf("override not encrypted at rest: %q, err %v", stored, err)
	}
	call("PUT", pemdaURL+"/env", map[string]any{"env_vars": []map[string]any{{"key": "BAD-KEY", "value": "x"}}}, 400, nil)
	call("GET", targetsURL, nil, 200, &list)
	if len(list.Targets) != 2 || list.Targets[1].EnvCount != 1 {
		t.Errorf("targets after a rejected save = %+v, want the earlier override kept", list.Targets)
	}

	// Moving the project onto a target's place is refused with a reason.
	projectBody["node_id"] = node.ID
	if msg := call("PUT", fmt.Sprintf("/api/projects/%d", proj.Project.ID), projectBody, 409, nil); !strings.Contains(msg, "already used") {
		t.Errorf("conflicting project move message = %s", msg)
	}

	call("DELETE", pemdaURL, nil, 200, nil)
	call("GET", pemdaURL+"/env", nil, 404, nil)
	call("GET", "/api/projects/999/targets", nil, 404, nil)
}
