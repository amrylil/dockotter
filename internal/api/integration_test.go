package api

import (
	"bytes"
	"context"
	"database/sql"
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

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/metrics"
)

type testEnv struct {
	srv         *Server
	db          *sql.DB
	cfg         *config.Config
	allowedBase string
}

func setupTestEnv(t *testing.T) *testEnv {
	t.Helper()

	root := t.TempDir()
	allowedBase := filepath.Join(root, "www")
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(allowedBase, 0o750); err != nil {
		t.Fatalf("mkdir allowedBase: %v", err)
	}

	masterKey := bytes.Repeat([]byte{0x5a}, 32)
	cfg := &config.Config{
		Port:           "8080",
		DBPath:         filepath.Join(dataDir, "panel.db"),
		DataDir:        dataDir,
		MasterKey:      masterKey,
		AllowedBaseDir: allowedBase,
		AdminUser:      "admin",
		AdminPass:      "super-secret-pass",
		CookieSecure:   false,
		SessionTTL:     24 * time.Hour,
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	ctx := context.Background()
	if err := db.Migrate(ctx, database); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := db.Seed(ctx, database, cfg.AdminUser, cfg.AdminPass, logger); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}

	collector := metrics.NewCollector(cfg.DataDir, time.Second)
	srv := NewServer(database, cfg, collector, logger)

	return &testEnv{
		srv:         srv,
		db:          database,
		cfg:         cfg,
		allowedBase: allowedBase,
	}
}

func (e *testEnv) doRequest(t *testing.T, method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.RemoteAddr = "10.0.0.10:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.srv.Router().ServeHTTP(rec, req)
	return rec
}

func (e *testEnv) loginAsAdmin(t *testing.T) *http.Cookie {
	t.Helper()
	rec := e.doRequest(t, http.MethodPost, "/api/auth/login", map[string]string{
		"username": e.cfg.AdminUser,
		"password": e.cfg.AdminPass,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatal("expected session cookie on login")
	return nil
}

func TestAuthAndRateLimit(t *testing.T) {
	env := setupTestEnv(t)

	// Unauthenticated private routes must return 401.
	for _, route := range []string{"/api/auth/me", "/api/host/metrics", "/api/projects"} {
		rec := env.doRequest(t, http.MethodGet, route, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for unauthenticated GET %s, got %d", route, rec.Code)
		}
	}

	// Invalid password returns 401.
	bad := env.doRequest(t, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "admin",
		"password": "wrong-password",
	})
	if bad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad password, got %d", bad.Code)
	}

	// Valid login sets HttpOnly cookie and unlocks /api/auth/me.
	sessionCookie := env.loginAsAdmin(t)
	if !sessionCookie.HttpOnly {
		t.Fatal("expected session cookie to be HttpOnly")
	}

	meRec := env.doRequest(t, http.MethodGet, "/api/auth/me", nil, sessionCookie)
	if meRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/auth/me, got %d", meRec.Code)
	}
	if strings.Contains(meRec.Body.String(), "password_hash") {
		t.Fatal("/api/auth/me must not expose password_hash")
	}

	// Logout invalidates the session.
	logoutRec := env.doRequest(t, http.MethodPost, "/api/auth/logout", nil, sessionCookie)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", logoutRec.Code)
	}
	afterLogout := env.doRequest(t, http.MethodGet, "/api/auth/me", nil, sessionCookie)
	if afterLogout.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after logout, got %d", afterLogout.Code)
	}

	// Rate limiter returns 429 after 10 login attempts from the same IP.
	// Note: 2 attempts already ran above (bad + loginAsAdmin), so 9 more should hit 429.
	var hit429 bool
	for i := 0; i < 10; i++ {
		rec := env.doRequest(t, http.MethodPost, "/api/auth/login", map[string]string{
			"username": "admin",
			"password": "wrong",
		})
		if rec.Code == http.StatusTooManyRequests {
			hit429 = true
			break
		}
	}
	if !hit429 {
		t.Fatal("expected rate limiter to return 429 Too Many Requests")
	}
}

func TestHostMetricsEndpoint(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)

	rec := env.doRequest(t, http.MethodGet, "/api/host/metrics", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/host/metrics, got %d %s", rec.Code, rec.Body.String())
	}

	var snap metrics.Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode metrics json: %v", err)
	}
	if snap.CPUCores <= 0 || snap.Memory.TotalBytes == 0 || snap.DiskRoot.TotalBytes == 0 || snap.Hostname == "" {
		t.Fatalf("unexpected metrics snapshot: %+v", snap)
	}
}

func TestProjectsCRUDAndPathSecurity(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)

	// Empty list serializes [] instead of null.
	listEmpty := env.doRequest(t, http.MethodGet, "/api/projects", nil, cookie)
	if listEmpty.Code != http.StatusOK || !strings.Contains(listEmpty.Body.String(), `"projects":[]`) {
		t.Fatalf("expected empty array projects list, got %d %s", listEmpty.Code, listEmpty.Body.String())
	}

	appDir := filepath.Join(env.allowedBase, "my-laravel-app")
	logPath := filepath.Join(appDir, "storage", "logs", "laravel.log")

	// Create project with secrets.
	createRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":            "My Laravel App",
		"deploy_mode":     "build",
		"work_dir":        appDir,
		"git_repo_url":    "https://github.com/org/app.git",
		"git_token":       "ghp_secret_git_token_123",
		"registry_pass":   "reg_secret_pass_456",
		"custom_log_path": logPath,
		"log_parser_type": "laravel",
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", createRec.Code, createRec.Body.String())
	}
	bodyStr := createRec.Body.String()
	if strings.Contains(bodyStr, "ghp_secret_git_token_123") || strings.Contains(bodyStr, "reg_secret_pass_456") {
		t.Fatal("create response must never expose raw git_token or registry_pass")
	}

	var createResp struct {
		Project projectResponse `json:"project"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResp); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	created := createResp.Project
	if created.Slug != "my-laravel-app" {
		t.Fatalf("expected auto slug my-laravel-app, got %q", created.Slug)
	}
	if !created.HasGitToken || !created.HasRegistryPass {
		t.Fatalf("expected has_git_token and has_registry_pass to be true")
	}
	if len(created.WebhookSecret) != 64 {
		t.Fatalf("expected 64-char hex webhook_secret, got %q", created.WebhookSecret)
	}

	// Verify DB actually stored encrypted values, not plaintext.
	var dbGitToken, dbRegPass string
	if err := env.db.QueryRow(`SELECT git_token_enc, registry_pass_enc FROM projects WHERE id = ?`, created.ID).Scan(&dbGitToken, &dbRegPass); err != nil {
		t.Fatalf("query stored secrets: %v", err)
	}
	if dbGitToken == "ghp_secret_git_token_123" || dbRegPass == "reg_secret_pass_456" {
		t.Fatal("secrets in SQLite must be encrypted")
	}

	// Duplicate name/slug returns 409 Conflict.
	dupRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "My Laravel App",
		"deploy_mode": "pull",
		"work_dir":    filepath.Join(env.allowedBase, "other"),
	}, cookie)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate project, got %d %s", dupRec.Code, dupRec.Body.String())
	}

	// Update preserving secrets and rotating webhook_secret.
	updateRec := env.doRequest(t, http.MethodPut, fmt.Sprintf("/api/projects/%d", created.ID), map[string]any{
		"name":                  "My Laravel App",
		"slug":                  "my-laravel-app",
		"deploy_mode":           "build",
		"work_dir":              appDir,
		"git_repo_url":          "https://github.com/org/app.git",
		"git_branch":            "production",
		"log_parser_type":       "laravel",
		"rotate_webhook_secret": true,
	}, cookie)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("update project failed: %d %s", updateRec.Code, updateRec.Body.String())
	}
	var updateResp struct {
		Project projectResponse `json:"project"`
	}
	_ = json.Unmarshal(updateRec.Body.Bytes(), &updateResp)
	if !updateResp.Project.HasGitToken || !updateResp.Project.HasRegistryPass {
		t.Fatal("update with omitted secrets should preserve existing encrypted secrets")
	}
	if updateResp.Project.WebhookSecret == created.WebhookSecret {
		t.Fatal("expected rotate_webhook_secret to generate a new secret")
	}
	if updateResp.Project.GitBranch != "production" {
		t.Fatalf("expected updated branch production, got %q", updateResp.Project.GitBranch)
	}

	// Path traversal and symlink escape rejections.
	outsideDir := filepath.Join(filepath.Dir(env.allowedBase), "outside")
	_ = os.MkdirAll(outsideDir, 0o750)
	symlinkEscape := filepath.Join(env.allowedBase, "escape-link")
	if err := os.Symlink(outsideDir, symlinkEscape); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	badPayloads := []map[string]any{
		{
			"name":        "Bad Root",
			"deploy_mode": "build",
			"work_dir":    "/etc",
		},
		{
			"name":        "Bad Traversal",
			"deploy_mode": "build",
			"work_dir":    filepath.Join(env.allowedBase, "..", "outside"),
		},
		{
			"name":        "Bad Symlink",
			"deploy_mode": "build",
			"work_dir":    filepath.Join(symlinkEscape, "subapp"),
		},
		{
			"name":            "Bad Log Path",
			"deploy_mode":     "build",
			"work_dir":        filepath.Join(env.allowedBase, "ok-app"),
			"custom_log_path": "/etc/passwd",
		},
		{
			"name":         "Bad Compose",
			"deploy_mode":  "build",
			"work_dir":     filepath.Join(env.allowedBase, "ok-app"),
			"compose_file": "../docker-compose.yml",
		},
	}
	for _, payload := range badPayloads {
		rec := env.doRequest(t, http.MethodPost, "/api/projects", payload, cookie)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for payload %v, got %d %s", payload["name"], rec.Code, rec.Body.String())
		}
	}

	// Delete project and confirm 404 afterwards.
	delRec := env.doRequest(t, http.MethodDelete, fmt.Sprintf("/api/projects/%d", created.ID), nil, cookie)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete project failed: %d %s", delRec.Code, delRec.Body.String())
	}
	getAfterDel := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/projects/%d", created.ID), nil, cookie)
	if getAfterDel.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", getAfterDel.Code)
	}
}

func TestEncryptedEnvVarsVault(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)

	// Create a project first.
	createRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "Vault App",
		"deploy_mode": "pull",
		"work_dir":    filepath.Join(env.allowedBase, "vault-app"),
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Project projectResponse `json:"project"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	projectID := createResp.Project.ID

	// Reject invalid env key and duplicate keys.
	badKeyRec := env.doRequest(t, http.MethodPut, fmt.Sprintf("/api/projects/%d/env", projectID), map[string]any{
		"env_vars": []map[string]any{
			{"key": "123_BAD", "value": "val", "is_secret": true},
		},
	}, cookie)
	if badKeyRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid env key, got %d", badKeyRec.Code)
	}

	dupKeyRec := env.doRequest(t, http.MethodPut, fmt.Sprintf("/api/projects/%d/env", projectID), map[string]any{
		"env_vars": []map[string]any{
			{"key": "APP_ENV", "value": "prod", "is_secret": false},
			{"key": "APP_ENV", "value": "staging", "is_secret": false},
		},
	}, cookie)
	if dupKeyRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for duplicate env key, got %d", dupKeyRec.Code)
	}

	// Bulk save valid env vars.
	putRec := env.doRequest(t, http.MethodPut, fmt.Sprintf("/api/projects/%d/env", projectID), map[string]any{
		"env_vars": []map[string]any{
			{"key": "DB_PASSWORD", "value": "super_db_pass_99", "is_secret": true},
			{"key": "APP_ENV", "value": "production", "is_secret": false},
		},
	}, cookie)
	if putRec.Code != http.StatusOK {
		t.Fatalf("PUT env vars failed: %d %s", putRec.Code, putRec.Body.String())
	}

	// Verify DB contains encrypted ciphertext, not plaintext.
	var storedEnc string
	if err := env.db.QueryRow(`SELECT value_enc FROM env_vars WHERE project_id = ? AND key = 'DB_PASSWORD'`, projectID).Scan(&storedEnc); err != nil {
		t.Fatalf("query env_vars: %v", err)
	}
	if storedEnc == "super_db_pass_99" || strings.Contains(storedEnc, "super_db_pass_99") {
		t.Fatal("env_vars.value_enc in SQLite must be encrypted")
	}

	// Default GET masks secrets, keeps non-secrets plain.
	getMasked := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/env", projectID), nil, cookie)
	if getMasked.Code != http.StatusOK {
		t.Fatalf("GET env masked failed: %d %s", getMasked.Code, getMasked.Body.String())
	}
	var maskedBody struct {
		EnvVars []envVarItem `json:"env_vars"`
	}
	_ = json.Unmarshal(getMasked.Body.Bytes(), &maskedBody)
	if len(maskedBody.EnvVars) != 2 {
		t.Fatalf("expected 2 env vars, got %d", len(maskedBody.EnvVars))
	}
	// Ordered alphabetically: APP_ENV then DB_PASSWORD.
	if maskedBody.EnvVars[0].Key != "APP_ENV" || maskedBody.EnvVars[0].Value != "production" {
		t.Fatalf("unexpected non-secret item: %+v", maskedBody.EnvVars[0])
	}
	if maskedBody.EnvVars[1].Key != "DB_PASSWORD" || maskedBody.EnvVars[1].Value == "super_db_pass_99" || !strings.Contains(maskedBody.EnvVars[1].Value, "****") {
		t.Fatalf("expected masked secret, got %+v", maskedBody.EnvVars[1])
	}

	// GET ?reveal=true returns full decrypted plaintext.
	getReveal := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/env?reveal=true", projectID), nil, cookie)
	if getReveal.Code != http.StatusOK {
		t.Fatalf("GET env reveal failed: %d %s", getReveal.Code, getReveal.Body.String())
	}
	var revealBody struct {
		EnvVars []envVarItem `json:"env_vars"`
	}
	_ = json.Unmarshal(getReveal.Body.Bytes(), &revealBody)
	if revealBody.EnvVars[1].Value != "super_db_pass_99" {
		t.Fatalf("expected decrypted secret super_db_pass_99, got %q", revealBody.EnvVars[1].Value)
	}
}
