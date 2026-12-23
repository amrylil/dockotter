package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/modules/domains"
	"github.com/amrylil/dockpilot/internal/modules/projects"
)

func TestDomainsProvidersCRUDAndPreview(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)

	// 1. Default providers summary lists cloudflare, caddy, nginx.
	provRec := env.doRequest(t, http.MethodGet, "/api/domains/providers", nil, cookie)
	if provRec.Code != http.StatusOK {
		t.Fatalf("GET /api/domains/providers = %d (%s)", provRec.Code, provRec.Body.String())
	}
	if !strings.Contains(provRec.Body.String(), `"cloudflare"`) ||
		!strings.Contains(provRec.Body.String(), `"caddy"`) ||
		!strings.Contains(provRec.Body.String(), `"nginx"`) {
		t.Fatalf("expected all 3 providers in summary: %s", provRec.Body.String())
	}

	// 2. Mock Cloudflare API server and save encrypted provider config.
	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/cfd_tunnel/tun-abc"):
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": "tun-abc", "name": "dock-tunnel", "status": "healthy"}})
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/configurations"):
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"config": map[string]any{"ingress": []any{}}}})
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/configurations"):
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{}})
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/dns_records"):
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": []any{}})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/dns_records"):
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": "dns-999"}})
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/dns_records/"):
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": "dns-999"}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer cfSrv.Close()

	saveCF := env.doRequest(t, http.MethodPut, "/api/domains/providers/cloudflare", map[string]any{
		"enabled":      true,
		"api_token":    "super-secret-cf-token",
		"account_id":   "acc-123",
		"tunnel_id":    "tun-abc",
		"zone_id":      "zone-123",
		"api_base_url": cfSrv.URL,
	}, cookie)
	if saveCF.Code != http.StatusOK {
		t.Fatalf("PUT cloudflare provider = %d (%s)", saveCF.Code, saveCF.Body.String())
	}
	if strings.Contains(saveCF.Body.String(), "super-secret-cf-token") {
		t.Fatal("raw api_token must never be echoed in provider response")
	}
	if !strings.Contains(saveCF.Body.String(), `"has_api_token":true`) {
		t.Fatalf("expected has_api_token:true in response: %s", saveCF.Body.String())
	}

	testCF := env.doRequest(t, http.MethodPost, "/api/domains/providers/cloudflare/test", nil, cookie)
	if testCF.Code != http.StatusOK || !strings.Contains(testCF.Body.String(), "dock-tunnel") {
		t.Fatalf("POST test cloudflare = %d (%s)", testCF.Code, testCF.Body.String())
	}

	// 3. Configure Nginx provider targeting a temp sites directory.
	nginxDir := filepath.Join(t.TempDir(), "nginx-sites")
	saveNginx := env.doRequest(t, http.MethodPut, "/api/domains/providers/nginx", map[string]any{
		"enabled":     true,
		"sites_dir":   nginxDir,
		"auto_reload": false,
	}, cookie)
	if saveNginx.Code != http.StatusOK {
		t.Fatalf("PUT nginx provider = %d (%s)", saveNginx.Code, saveNginx.Body.String())
	}

	// 4. Attach a Panel domain (project_id: null) using Cloudflare.
	panelDomRec := env.doRequest(t, http.MethodPost, "/api/domains", map[string]any{
		"project_id":        nil,
		"hostname":          "panel.example.com",
		"provider":          "cloudflare",
		"target_url":        "http://127.0.0.1:8080",
		"tls_mode":          "auto",
		"websocket_enabled": true,
		"sse_enabled":       true,
	}, cookie)
	if panelDomRec.Code != http.StatusCreated {
		t.Fatalf("POST panel domain = %d (%s)", panelDomRec.Code, panelDomRec.Body.String())
	}
	var panelDomResp struct {
		Domain domains.Response `json:"domain"`
	}
	_ = json.Unmarshal(panelDomRec.Body.Bytes(), &panelDomResp)
	if panelDomResp.Domain.Status != "active" || panelDomResp.Domain.ProviderRecordID != "dns-999" || panelDomResp.Domain.TargetLabel != "DockPilot Panel" {
		t.Fatalf("unexpected panel domain response: %+v", panelDomResp.Domain)
	}

	// Duplicate hostname fails with 409 Conflict.
	dupRec := env.doRequest(t, http.MethodPost, "/api/domains", map[string]any{
		"hostname":   "PANEL.EXAMPLE.COM",
		"provider":   "nginx",
		"target_url": "http://127.0.0.1:8080",
	}, cookie)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate hostname, got %d", dupRec.Code)
	}

	// 5. Create a project and attach an Nginx domain to it.
	projRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "Web App",
		"slug":        "web-app",
		"deploy_mode": "pull",
		"work_dir":    filepath.Join(env.allowedBase, "web-app"),
	}, cookie)
	if projRec.Code != http.StatusCreated {
		t.Fatalf("POST project = %d", projRec.Code)
	}
	var projResp struct {
		Project projects.Response `json:"project"`
	}
	_ = json.Unmarshal(projRec.Body.Bytes(), &projResp)

	appDomRec := env.doRequest(t, http.MethodPost, "/api/domains", map[string]any{
		"project_id":        projResp.Project.ID,
		"hostname":          "web.example.com",
		"provider":          "nginx",
		"target_url":        "http://127.0.0.1:3000",
		"tls_mode":          "off",
		"websocket_enabled": true,
		"sse_enabled":       true,
	}, cookie)
	if appDomRec.Code != http.StatusCreated {
		t.Fatalf("POST nginx domain = %d (%s)", appDomRec.Code, appDomRec.Body.String())
	}
	var appDomResp struct {
		Domain domains.Response `json:"domain"`
	}
	_ = json.Unmarshal(appDomRec.Body.Bytes(), &appDomResp)

	// Verify Nginx vhost file was written to disk.
	vhostPath := filepath.Join(nginxDir, "web.example.com.conf")
	vhostRaw, err := os.ReadFile(vhostPath)
	if err != nil || !strings.Contains(string(vhostRaw), "proxy_pass http://127.0.0.1:3000;") {
		t.Fatalf("expected written nginx vhost file at %s, err=%v", vhostPath, err)
	}

	// 6. Preview & filter list endpoints work cleanly.
	prevRec := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/domains/%d/preview", appDomResp.Domain.ID), nil, cookie)
	if prevRec.Code != http.StatusOK || !strings.Contains(prevRec.Body.String(), "web.example.com") {
		t.Fatalf("GET preview = %d (%s)", prevRec.Code, prevRec.Body.String())
	}

	listByProj := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/domains?project_id=%d", projResp.Project.ID), nil, cookie)
	if listByProj.Code != http.StatusOK || !strings.Contains(listByProj.Body.String(), "web.example.com") || strings.Contains(listByProj.Body.String(), "panel.example.com") {
		t.Fatalf("filtered GET /api/domains unexpected: %s", listByProj.Body.String())
	}

	// 7. Deleting the project cleans up its external Nginx vhost and cascades DB row.
	delProj := env.doRequest(t, http.MethodDelete, fmt.Sprintf("/api/projects/%d", projResp.Project.ID), nil, cookie)
	if delProj.Code != http.StatusOK {
		t.Fatalf("DELETE project = %d", delProj.Code)
	}
	if _, err := os.Stat(vhostPath); !os.IsNotExist(err) {
		t.Fatalf("expected project delete to remove %s", vhostPath)
	}

	// Delete panel domain cleanly.
	delPanelDom := env.doRequest(t, http.MethodDelete, fmt.Sprintf("/api/domains/%d", panelDomResp.Domain.ID), nil, cookie)
	if delPanelDom.Code != http.StatusOK {
		t.Fatalf("DELETE panel domain = %d (%s)", delPanelDom.Code, delPanelDom.Body.String())
	}
}
