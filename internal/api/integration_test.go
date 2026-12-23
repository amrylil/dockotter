package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/modules/auth"
	"github.com/amrylil/dockpilot/internal/modules/envvars"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/runner"
)

type testEnv struct {
	srv         *Server
	db          *sql.DB
	cfg         *config.Config
	runner      *runner.Manager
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
	exec := executor.NewLocalExecutor(nil, collector)
	runnerMgr := runner.NewManager(database, cfg, exec, logger)
	runnerMgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = runnerMgr.Shutdown(context.Background()) })

	srv := NewServer(database, cfg, exec, runnerMgr, logger)

	return &testEnv{
		srv:         srv,
		db:          database,
		cfg:         cfg,
		runner:      runnerMgr,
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
		if c.Name == auth.CookieName {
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
		Project projects.Response `json:"project"`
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
		Project projects.Response `json:"project"`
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
		Project projects.Response `json:"project"`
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
		EnvVars []envvars.Var `json:"env_vars"`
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
		EnvVars []envvars.Var `json:"env_vars"`
	}
	_ = json.Unmarshal(getReveal.Body.Bytes(), &revealBody)
	if revealBody.EnvVars[1].Value != "super_db_pass_99" {
		t.Fatalf("expected decrypted secret super_db_pass_99, got %q", revealBody.EnvVars[1].Value)
	}
}

type mockExecutor struct {
	executor.LocalExecutor
	containers []docker.ContainerInfo
	lastAction string
	actionErr  error
}

func (m *mockExecutor) ListContainers(_ context.Context, _ string) ([]docker.ContainerInfo, error) {
	return m.containers, nil
}

func (m *mockExecutor) ProjectAction(_ context.Context, _ *db.Project, action string, onLine func(string)) error {
	m.lastAction = action
	if onLine != nil {
		onLine("mock executing " + action)
	}
	if m.actionErr != nil {
		return m.actionErr
	}
	if action == "stop" {
		m.containers = []docker.ContainerInfo{{ID: "c1", ShortID: "c1", Name: "web-1", Service: "web", State: "exited"}}
	} else {
		m.containers = []docker.ContainerInfo{{ID: "c1", ShortID: "c1", Name: "web-1", Service: "web", State: "running"}}
	}
	return nil
}

func TestProjectActionsValidationAndMockExecutor(t *testing.T) {
	env := setupTestEnv(t)
	mock := &mockExecutor{
		LocalExecutor: *executor.NewLocalExecutor(nil, metrics.NewCollector(env.cfg.DataDir, time.Second)),
	}
	env.srv = NewServer(env.db, env.cfg, mock, env.runner, slog.New(slog.NewTextHandler(io.Discard, nil)))
	cookie := env.loginAsAdmin(t)

	workDir := filepath.Join(env.allowedBase, "action-app")
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		t.Fatalf("mkdir workDir: %v", err)
	}

	createRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "Action App",
		"deploy_mode": "build",
		"work_dir":    workDir,
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Project projects.Response `json:"project"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	pid := createResp.Project.ID

	// Invalid action -> 400.
	badAction := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/destroy", pid), nil, cookie)
	if badAction.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid action, got %d", badAction.Code)
	}

	// Missing project -> 404.
	missingProj := env.doRequest(t, http.MethodPost, "/api/projects/9999/actions/start", nil, cookie)
	if missingProj.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing project, got %d", missingProj.Code)
	}

	// Missing compose file -> 400.
	missingCompose := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/start", pid), nil, cookie)
	if missingCompose.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing compose file, got %d %s", missingCompose.Code, missingCompose.Body.String())
	}

	// Create dummy docker-compose.yml and verify start -> stop -> restart.
	if err := os.WriteFile(filepath.Join(workDir, "docker-compose.yml"), []byte("services:\n  web:\n    image: alpine:3.20\n"), 0o644); err != nil {
		t.Fatalf("write compose file: %v", err)
	}

	startRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/start", pid), nil, cookie)
	if startRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on start, got %d %s", startRec.Code, startRec.Body.String())
	}
	if !strings.Contains(startRec.Body.String(), `"status":"running"`) || mock.lastAction != "start" {
		t.Fatalf("unexpected start response: %s", startRec.Body.String())
	}

	stopRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/stop", pid), nil, cookie)
	if stopRec.Code != http.StatusOK || !strings.Contains(stopRec.Body.String(), `"status":"idle"`) {
		t.Fatalf("unexpected stop response: %d %s", stopRec.Code, stopRec.Body.String())
	}

	restartRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/restart", pid), nil, cookie)
	if restartRec.Code != http.StatusOK || !strings.Contains(restartRec.Body.String(), `"status":"running"`) {
		t.Fatalf("expected restart -> running, got %d %s", restartRec.Code, restartRec.Body.String())
	}
}

type mockRunnerExecutor struct {
	executor.LocalExecutor
	loadedImages []string
}

func (m *mockRunnerExecutor) WriteEnvFile(_ context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	return docker.WriteEnvFileAtomic(workDir, vars)
}

func (m *mockRunnerExecutor) ListContainers(_ context.Context, _ string) ([]docker.ContainerInfo, error) {
	return []docker.ContainerInfo{{ID: "c1", ShortID: "c1", Name: "web-1", Service: "web", State: "running"}}, nil
}

func (m *mockRunnerExecutor) ComposePull(_ context.Context, _ *db.Project, _ *docker.RegistryAuth, _ []string, onLine func(string)) error {
	if onLine != nil {
		onLine("mock pull done")
	}
	return nil
}

func (m *mockRunnerExecutor) ComposeUp(_ context.Context, _ *db.Project, _ bool, _ []string, onLine func(string)) error {
	if onLine != nil {
		onLine("mock compose up done")
	}
	return nil
}

func (m *mockRunnerExecutor) LoadImage(_ context.Context, _ string, onLine func(string)) ([]string, error) {
	if onLine != nil {
		onLine("Loaded image: mock/app:v1")
	}
	return m.loadedImages, nil
}

func waitAPIDeployment(t *testing.T, database *sql.DB, id int64) *db.Deployment {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		dep, err := db.GetDeploymentByID(context.Background(), database, id)
		if err == nil && (dep.Status == "success" || dep.Status == "failed") {
			return dep
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for deployment #%d", id)
	return nil
}

func TestWebhooksDeployHistoryAndRollbackAPI(t *testing.T) {
	env := setupTestEnv(t)
	mockExec := &mockRunnerExecutor{
		LocalExecutor: *executor.NewLocalExecutor(nil, metrics.NewCollector(env.cfg.DataDir, time.Second)),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runnerMgr := runner.NewManager(env.db, env.cfg, mockExec, logger)
	runnerMgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = runnerMgr.Shutdown(context.Background()) })
	env.srv = NewServer(env.db, env.cfg, mockExec, runnerMgr, logger)

	cookie := env.loginAsAdmin(t)
	workDir := filepath.Join(env.allowedBase, "webhook-app")
	_ = os.MkdirAll(workDir, 0o750)

	createRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "Webhook App",
		"slug":        "webhook-app",
		"deploy_mode": "pull",
		"git_branch":  "main",
		"image_ref":   "ghcr.io/org/webhook-app:v1",
		"work_dir":    workDir,
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Project projects.Response `json:"project"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	proj := createResp.Project

	// 1. GitHub ping -> 200 OK.
	pingBody := []byte(`{"zen":"keep it logically awesome"}`)
	mac := hmac.New(sha256.New, []byte(proj.WebhookSecret))
	_, _ = mac.Write(pingBody)
	pingSig := "sha256=" + hex.EncodeToString(mac.Sum(nil))

	pingReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/github/"+proj.Slug, bytes.NewReader(pingBody))
	pingReq.Header.Set("X-GitHub-Event", "ping")
	pingReq.Header.Set("X-Hub-Signature-256", pingSig)
	pingRec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(pingRec, pingReq)
	if pingRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on github ping, got %d %s", pingRec.Code, pingRec.Body.String())
	}

	// 2. Invalid signature -> 401.
	badSigReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/github/"+proj.Slug, bytes.NewReader(pingBody))
	badSigReq.Header.Set("X-GitHub-Event", "push")
	badSigReq.Header.Set("X-Hub-Signature-256", "sha256=deadbeef")
	badSigRec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(badSigRec, badSigReq)
	if badSigRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid github signature, got %d", badSigRec.Code)
	}

	// 3. GitHub push on wrong branch -> 200 ignored.
	wrongBranchBody := []byte(`{"ref":"refs/heads/feature","head_commit":{"id":"123","message":"wip"}}`)
	mac2 := hmac.New(sha256.New, []byte(proj.WebhookSecret))
	_, _ = mac2.Write(wrongBranchBody)
	wrongReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/github/"+proj.Slug, bytes.NewReader(wrongBranchBody))
	wrongReq.Header.Set("X-GitHub-Event", "push")
	wrongReq.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac2.Sum(nil)))
	wrongRec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(wrongRec, wrongReq)
	if wrongRec.Code != http.StatusOK || !strings.Contains(wrongRec.Body.String(), "ignored") {
		t.Fatalf("expected 200 ignored for wrong branch, got %d %s", wrongRec.Code, wrongRec.Body.String())
	}

	// 4. Valid GitHub push on main -> 202 Accepted.
	pushBody := []byte(`{"ref":"refs/heads/main","head_commit":{"id":"abc1234","message":"release v1"}}`)
	mac3 := hmac.New(sha256.New, []byte(proj.WebhookSecret))
	_, _ = mac3.Write(pushBody)
	pushReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/github/"+proj.Slug, bytes.NewReader(pushBody))
	pushReq.Header.Set("X-GitHub-Event", "push")
	pushReq.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac3.Sum(nil)))
	pushRec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(pushRec, pushReq)
	if pushRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on valid github push, got %d %s", pushRec.Code, pushRec.Body.String())
	}
	var pushResp struct {
		Deployment db.Deployment `json:"deployment"`
	}
	_ = json.Unmarshal(pushRec.Body.Bytes(), &pushResp)
	gotGH := waitAPIDeployment(t, env.db, pushResp.Deployment.ID)
	if gotGH.Status != "success" || gotGH.TriggerType != "webhook" {
		t.Fatalf("unexpected github webhook deployment: %+v", gotGH)
	}

	// 5. GitLab webhook (invalid token -> 401, valid -> 202).
	glBody := []byte(`{"ref":"refs/heads/main","checkout_sha":"def5678","commits":[{"id":"def5678","title":"gitlab release"}]}`)
	glBad := httptest.NewRequest(http.MethodPost, "/api/webhooks/gitlab/"+proj.Slug, bytes.NewReader(glBody))
	glBad.Header.Set("X-Gitlab-Token", "wrong-token")
	glBadRec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(glBadRec, glBad)
	if glBadRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on invalid gitlab token, got %d", glBadRec.Code)
	}

	glReq := httptest.NewRequest(http.MethodPost, "/api/webhooks/gitlab/"+proj.Slug, bytes.NewReader(glBody))
	glReq.Header.Set("X-Gitlab-Token", proj.WebhookSecret)
	glRec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(glRec, glReq)
	if glRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on valid gitlab webhook, got %d %s", glRec.Code, glRec.Body.String())
	}
	var glResp struct {
		Deployment db.Deployment `json:"deployment"`
	}
	_ = json.Unmarshal(glRec.Body.Bytes(), &glResp)
	waitAPIDeployment(t, env.db, glResp.Deployment.ID)

	// 6. Manual deploy with image_tag -> 202 Accepted.
	manualRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/deploy", proj.ID), map[string]string{
		"image_tag": "v1.2.3",
	}, cookie)
	if manualRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on manual deploy, got %d %s", manualRec.Code, manualRec.Body.String())
	}
	var manualResp struct {
		Deployment db.Deployment `json:"deployment"`
	}
	_ = json.Unmarshal(manualRec.Body.Bytes(), &manualResp)
	gotManual := waitAPIDeployment(t, env.db, manualResp.Deployment.ID)
	if gotManual.ImageTag != "v1.2.3" {
		t.Fatalf("expected image_tag v1.2.3, got %q", gotManual.ImageTag)
	}

	// 7. Rollback to manual deployment -> 202 Accepted.
	rbRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/rollback", proj.ID), map[string]any{
		"deployment_id": gotManual.ID,
	}, cookie)
	if rbRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on rollback, got %d %s", rbRec.Code, rbRec.Body.String())
	}
	var rbResp struct {
		Deployment db.Deployment `json:"deployment"`
	}
	_ = json.Unmarshal(rbRec.Body.Bytes(), &rbResp)
	gotRB := waitAPIDeployment(t, env.db, rbResp.Deployment.ID)
	if gotRB.Status != "success" || gotRB.TriggerType != "rollback" {
		t.Fatalf("unexpected rollback deployment: %+v", gotRB)
	}

	// 8. List deployments pagination & Get deployment detail.
	listRec := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/projects/%d/deployments?limit=2&offset=0", proj.ID), nil, cookie)
	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on list deployments, got %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Deployments []db.Deployment `json:"deployments"`
		Total       int             `json:"total"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	if listResp.Total != 4 || len(listResp.Deployments) != 2 {
		t.Fatalf("expected total=4 len=2, got total=%d len=%d", listResp.Total, len(listResp.Deployments))
	}
	for _, d := range listResp.Deployments {
		if len(d.Steps) != 5 || d.Steps[4].Name != "verify" || d.Steps[4].Status != db.StepSuccess {
			t.Fatalf("deployment #%d listed without its steps: %+v", d.ID, d.Steps)
		}
	}

	detailRec := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/deployments/%d", gotRB.ID), nil, cookie)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on deployment detail, got %d %s", detailRec.Code, detailRec.Body.String())
	}
	if !strings.Contains(detailRec.Body.String(), `"steps":[{"name":"registry_login","status":"skipped"}`) {
		t.Fatalf("deployment detail misses steps: %s", detailRec.Body.String())
	}
}

func TestUploadSingleAndChunkedAPI(t *testing.T) {
	env := setupTestEnv(t)
	mockExec := &mockRunnerExecutor{
		LocalExecutor: *executor.NewLocalExecutor(nil, metrics.NewCollector(env.cfg.DataDir, time.Second)),
		loadedImages:  []string{"mock/app:v1"},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runnerMgr := runner.NewManager(env.db, env.cfg, mockExec, logger)
	runnerMgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = runnerMgr.Shutdown(context.Background()) })
	env.srv = NewServer(env.db, env.cfg, mockExec, runnerMgr, logger)

	cookie := env.loginAsAdmin(t)
	workDir := filepath.Join(env.allowedBase, "upload-api-app")
	_ = os.MkdirAll(workDir, 0o750)

	createRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "Upload API App",
		"deploy_mode": "upload",
		"work_dir":    workDir,
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Project projects.Response `json:"project"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	pid := createResp.Project.ID

	// 1. Single multipart streaming upload.
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	fw, err := mw.CreateFormFile("file", "image.tar")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = fw.Write([]byte("fake-tar-payload-bytes"))
	_ = mw.Close()

	mpReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/projects/%d/upload-image", pid), &mpBuf)
	mpReq.Header.Set("Content-Type", mw.FormDataContentType())
	mpReq.AddCookie(cookie)
	mpRec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(mpRec, mpReq)
	if mpRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on multipart upload, got %d %s", mpRec.Code, mpRec.Body.String())
	}
	var mpResp struct {
		Deployment db.Deployment `json:"deployment"`
	}
	_ = json.Unmarshal(mpRec.Body.Bytes(), &mpResp)
	// Wait for goroutine to finish (it will fail at docker.TagImage because mock/app:v1 isn't in Docker, which is fine for API streaming test).
	waitAPIDeployment(t, env.db, mpResp.Deployment.ID)

	// 2. Chunked upload: init -> missing chunk check -> upload chunks -> complete.
	chunk0 := []byte("first-half-")
	chunk1 := []byte("second-half")
	totalSize := len(chunk0) + len(chunk1)

	initRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/upload-image/init", pid), map[string]any{
		"filename":     "bundle.tar.gz",
		"total_size":   totalSize,
		"total_chunks": 2,
	}, cookie)
	if initRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on chunk init, got %d %s", initRec.Code, initRec.Body.String())
	}
	var initResp struct {
		UploadID string `json:"upload_id"`
	}
	_ = json.Unmarshal(initRec.Body.Bytes(), &initResp)

	// Upload chunk 0 only, then complete -> expect 400 missing chunk 1.
	c0Req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/projects/%d/upload-image/%s/chunk/0", pid, initResp.UploadID), bytes.NewReader(chunk0))
	c0Req.AddCookie(cookie)
	c0Rec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(c0Rec, c0Req)
	if c0Rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on chunk 0, got %d %s", c0Rec.Code, c0Rec.Body.String())
	}

	premature := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/upload-image/%s/complete", pid, initResp.UploadID), nil, cookie)
	if premature.Code != http.StatusBadRequest || !strings.Contains(premature.Body.String(), "missing chunks") {
		t.Fatalf("expected 400 missing chunks, got %d %s", premature.Code, premature.Body.String())
	}

	// Upload chunk 1 and complete -> expect 202 Accepted.
	c1Req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/projects/%d/upload-image/%s/chunk/1", pid, initResp.UploadID), bytes.NewReader(chunk1))
	c1Req.AddCookie(cookie)
	c1Rec := httptest.NewRecorder()
	env.srv.Router().ServeHTTP(c1Rec, c1Req)
	if c1Rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on chunk 1, got %d %s", c1Rec.Code, c1Rec.Body.String())
	}

	completeRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/upload-image/%s/complete", pid, initResp.UploadID), nil, cookie)
	if completeRec.Code != http.StatusAccepted {
		t.Fatalf("expected 202 on chunk complete, got %d %s", completeRec.Code, completeRec.Body.String())
	}
	var compResp struct {
		Deployment db.Deployment `json:"deployment"`
	}
	_ = json.Unmarshal(completeRec.Body.Bytes(), &compResp)
	waitAPIDeployment(t, env.db, compResp.Deployment.ID)
}

func TestProjectActionsAndLiveContainersWithDocker(t *testing.T) {
	cli, err := docker.NewClient()
	if err != nil {
		t.Skipf("docker client init failed: %v", err)
	}
	defer func() { _ = cli.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := cli.Ping(ctx); err != nil {
		t.Skipf("docker daemon unavailable: %v", err)
	}

	var imageRef string
	for _, candidate := range []string{"redis:7-alpine", "alpine:3.20", "busybox:latest"} {
		if _, inspectErr := cli.Raw().ImageInspect(ctx, candidate); inspectErr == nil {
			imageRef = candidate
			break
		}
	}
	if imageRef == "" {
		t.Skip("no cached lightweight test image found locally")
	}

	env := setupTestEnv(t)
	collector := metrics.NewCollector(env.cfg.DataDir, time.Second)
	env.srv = NewServer(env.db, env.cfg, executor.NewLocalExecutor(cli, collector), env.runner, slog.New(slog.NewTextHandler(io.Discard, nil)))
	cookie := env.loginAsAdmin(t)

	slug := fmt.Sprintf("dockpilot-test-api-%d", time.Now().UnixNano())
	workDir := filepath.Join(env.allowedBase, slug)
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		t.Fatalf("mkdir workDir: %v", err)
	}
	composeBody := fmt.Sprintf("services:\n  web:\n    image: %s\n    command: [\"sh\", \"-c\", \"sleep 300\"]\n", imageRef)
	if err := os.WriteFile(filepath.Join(workDir, "docker-compose.yml"), []byte(composeBody), 0o644); err != nil {
		t.Fatalf("write docker-compose.yml: %v", err)
	}

	spec := docker.ComposeSpec{ProjectSlug: slug, WorkDir: workDir, ComposeFile: "docker-compose.yml"}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		_ = docker.ComposeDown(cleanCtx, spec, true, nil)
	})

	createRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "Docker API Test",
		"slug":        slug,
		"deploy_mode": "pull",
		"work_dir":    workDir,
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var createResp struct {
		Project projects.Response `json:"project"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &createResp)
	pid := createResp.Project.ID

	if err := docker.ComposeUp(ctx, spec, true, nil); err != nil {
		t.Fatalf("ComposeUp failed: %v", err)
	}

	// GET /api/projects/{id} should return 1 live running container.
	getRec := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/projects/%d", pid), nil, cookie)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET project failed: %d %s", getRec.Code, getRec.Body.String())
	}
	var getResp struct {
		Project projects.Response `json:"project"`
	}
	_ = json.Unmarshal(getRec.Body.Bytes(), &getResp)
	if getResp.Project.ContainerSummary.Total != 1 || getResp.Project.ContainerSummary.Running != 1 {
		t.Fatalf("expected 1 running container in GET /api/projects/{id}, got %+v", getResp.Project.ContainerSummary)
	}

	// Stop -> idle, Start -> running, Restart -> running.
	stopRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/stop", pid), nil, cookie)
	if stopRec.Code != http.StatusOK || !strings.Contains(stopRec.Body.String(), `"status":"idle"`) {
		t.Fatalf("expected stop -> idle, got %d %s", stopRec.Code, stopRec.Body.String())
	}

	startRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/start", pid), nil, cookie)
	if startRec.Code != http.StatusOK || !strings.Contains(startRec.Body.String(), `"status":"running"`) {
		t.Fatalf("expected start -> running, got %d %s", startRec.Code, startRec.Body.String())
	}

	restartRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/projects/%d/actions/restart", pid), nil, cookie)
	if restartRec.Code != http.StatusOK || !strings.Contains(restartRec.Body.String(), `"status":"running"`) {
		t.Fatalf("expected restart -> running, got %d %s", restartRec.Code, restartRec.Body.String())
	}
}
