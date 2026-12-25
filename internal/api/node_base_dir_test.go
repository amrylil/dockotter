package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/modules/nodes"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/targets"
)

func TestNodeBaseDir(t *testing.T) {
	env := setupTestEnv(t)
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

	type access struct {
		Node    nodes.Response `json:"node"`
		Token   string         `json:"agent_token"`
		Command string         `json:"install_command"`
	}
	var plain, custom access
	call("POST", "/api/nodes", map[string]any{"name": "plain"}, 201, &plain)
	if plain.Node.BaseDir != env.allowedBase || !strings.Contains(plain.Command, "'"+env.allowedBase+":"+env.allowedBase+"'") {
		t.Fatalf("node without a folder = %+v, want the one of the panel", plain)
	}
	call("POST", "/api/nodes", map[string]any{"name": "bad", "base_dir": "/etc"}, 400, nil)
	call("POST", "/api/nodes", map[string]any{"name": "custom", "base_dir": "/www/wwwroot/"}, 201, &custom)
	if custom.Node.BaseDir != "/www/wwwroot" || !strings.Contains(custom.Command, "'/www/wwwroot:/www/wwwroot'") {
		t.Fatalf("node with a folder = %+v", custom)
	}

	// Each server accepts its own folder and refuses the one of the others.
	appDir := filepath.Join(env.allowedBase, "app")
	var proj struct {
		Project projects.Response `json:"project"`
	}
	call("POST", "/api/projects", map[string]any{"name": "App", "slug": "app", "deploy_mode": "build", "work_dir": appDir}, 201, &proj)
	targetsURL := fmt.Sprintf("/api/projects/%d/targets", proj.Project.ID)
	call("POST", targetsURL, map[string]any{"name": "a", "node_id": plain.Node.ID, "work_dir": "/www/wwwroot/app"}, 400, nil)
	call("POST", targetsURL, map[string]any{"name": "a", "node_id": custom.Node.ID, "work_dir": appDir}, 400, nil)
	call("POST", targetsURL, map[string]any{"name": "a", "node_id": custom.Node.ID, "work_dir": "/www/wwwroot/../../etc"}, 400, nil)
	call("POST", targetsURL, map[string]any{"name": "a", "node_id": custom.Node.ID}, 400, nil) // the folder of the project does not fit either

	var made struct {
		Target targets.Response `json:"target"`
	}
	call("POST", targetsURL, map[string]any{"name": "a", "node_id": custom.Node.ID, "work_dir": "/www/wwwroot/app"}, 201, &made)
	targetURL := fmt.Sprintf("/api/targets/%d", made.Target.ID)
	call("PUT", targetURL, map[string]any{"node_id": plain.Node.ID}, 400, nil)
	call("PUT", targetURL, map[string]any{"branch": "release"}, 200, nil)

	call("POST", "/api/projects", map[string]any{"name": "Remote", "slug": "remote", "deploy_mode": "pull", "work_dir": appDir, "node_id": custom.Node.ID}, 400, nil)
	call("POST", "/api/projects", map[string]any{
		"name": "Remote", "slug": "remote", "deploy_mode": "pull", "node_id": custom.Node.ID,
		"work_dir": "/www/wwwroot/remote", "custom_log_path": "/www/wwwroot/remote/app.log",
	}, 201, nil)

	// The folder cannot leave an app behind, and a change needs a new agent.
	customURL := fmt.Sprintf("/api/nodes/%d/base-dir", custom.Node.ID)
	if msg := call("PUT", customURL, map[string]any{"base_dir": "/srv/apps"}, 409, nil); !strings.Contains(msg, "/www/wwwroot/") {
		t.Errorf("refused change does not name the folder in use: %s", msg)
	}
	var moved access
	call("PUT", customURL, map[string]any{"base_dir": "/www"}, 200, &moved)
	if moved.Node.BaseDir != "/www" || !strings.Contains(moved.Command, "'/www:/www'") || moved.Token == "" || moved.Token == custom.Token {
		t.Errorf("changed folder = %+v", moved)
	}
	if _, err := db.GetNodeByTokenHash(t.Context(), env.db, crypto.HashToken(custom.Token)); err == nil {
		t.Error("the previous agent token still works")
	}
	if _, err := db.GetNodeByTokenHash(t.Context(), env.db, crypto.HashToken(moved.Token)); err != nil {
		t.Errorf("the new agent token does not work: %v", err)
	}

	call("PUT", fmt.Sprintf("/api/nodes/%d/base-dir", plain.Node.ID), map[string]any{"base_dir": "/srv/apps"}, 200, &moved)
	call("PUT", fmt.Sprintf("/api/nodes/%d/base-dir", plain.Node.ID), map[string]any{"base_dir": ""}, 200, &moved)
	if moved.Node.BaseDir != env.allowedBase {
		t.Errorf("cleared folder = %q, want the one of the panel", moved.Node.BaseDir)
	}
	call("PUT", "/api/nodes/1/base-dir", map[string]any{"base_dir": "/srv/apps"}, 400, nil)
	call("PUT", "/api/nodes/999/base-dir", map[string]any{"base_dir": "/srv/apps"}, 404, nil)
	if rec := env.doRequest(t, "PUT", customURL, map[string]any{"base_dir": "/srv"}); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d, want 401", rec.Code)
	}
}
