package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/agent"
)

func TestPublicURLServesOnlyWebhooksAndAgents(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)
	cfg := *env.cfg
	cfg.PublicURL = "https://hook.example.com"
	srv := NewServer(env.db, &cfg, env.srv.exec, env.runner, env.srv.logger)
	srv.SetAgentHub(agent.NewHub(env.db, env.srv.logger))

	do := func(method, host, path string, header map[string]string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader("{}"))
		req.Host = host
		req.AddCookie(cookie)
		for k, v := range header {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		srv.Router().ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}

	blocked := func(method, host, path string, header map[string]string) {
		t.Helper()
		if code, body := do(method, host, path, header); code != http.StatusNotFound || !strings.Contains(body, "only webhooks and agents") {
			t.Errorf("%s %s%s %v must be refused, got %d %.80s", method, host, path, header, code, body)
		}
	}
	// Even a valid session does not help.
	for _, path := range []string{
		"/", "/login", "/index.html", "/assets/x.js", "/api/health", "/api/auth/me", "/api/projects", "/api/settings",
		"/api/webhooks", "/api/webhooks/../projects", "/api/webhooks/%2e%2e/projects", "//api/projects", "/ws/agent/", "/api/webhooks/github/x",
	} {
		blocked(http.MethodGet, "hook.example.com", path, nil)
	}
	blocked(http.MethodPost, "hook.example.com", "/api/auth/login", nil)
	for _, host := range []string{"HOOK.example.com", "hook.example.com.", "hook.example.com:443", "hook.example.com.:8443"} {
		blocked(http.MethodGet, host, "/api/projects", nil)
	}
	for _, forwarded := range []string{"hook.example.com", "other.example.com, Hook.Example.com:443"} {
		blocked(http.MethodGet, "127.0.0.1:8080", "/api/projects", map[string]string{"X-Forwarded-Host": forwarded})
	}

	// Webhooks and agents work at both addresses, and still check who is calling.
	for _, host := range []string{"hook.example.com", "panel.tailnet.ts.net"} {
		if code, body := do(http.MethodPost, host, "/api/webhooks/github/nope", nil); code != http.StatusNotFound || !strings.Contains(body, "project not found") {
			t.Errorf("webhook at %s: %d %s", host, code, body)
		}
		if code, body := do(http.MethodGet, host, "/ws/agent", nil); code != http.StatusUnauthorized || !strings.Contains(body, "agent token") {
			t.Errorf("agent at %s: %d %s", host, code, body)
		}
	}
	for _, host := range []string{"panel.tailnet.ts.net", "127.0.0.1:8080", "nothook.example.com", "hook.example.com.evil.com"} {
		if code, _ := do(http.MethodGet, host, "/api/projects", nil); code != http.StatusOK {
			t.Errorf("the panel at %s: %d", host, code)
		}
	}

	if _, body := do(http.MethodGet, "127.0.0.1:8080", "/api/settings", nil); !strings.Contains(body, `"public_url":"https://hook.example.com"`) {
		t.Errorf("settings = %s", body)
	}
	// A new worker gets the public address, wherever the panel is open.
	req := httptest.NewRequest(http.MethodPost, "/api/nodes", strings.NewReader(`{"name":"w1"}`))
	req.Host = "panel.tailnet.ts.net"
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "--server='https://hook.example.com'") {
		t.Errorf("create node: %d %s", rec.Code, rec.Body.String())
	}
}
