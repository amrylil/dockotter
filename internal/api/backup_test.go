package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
)

const backupPassword = "a backup password"

func (e *testEnv) backup(t *testing.T, cookie *http.Cookie) []byte {
	t.Helper()
	rec := e.doRequest(t, http.MethodPost, "/api/backup", map[string]string{
		"password": e.cfg.AdminPass, "backup_password": backupPassword,
	}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("create backup: %d %s", rec.Code, rec.Body)
	}
	return rec.Body.Bytes()
}

func (e *testEnv) restore(t *testing.T, cookie *http.Cookie, file []byte, password, backupPassword string) (int, string) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("password", password)
	_ = form.WriteField("backup_password", backupPassword)
	if file != nil {
		part, err := form.CreateFormFile("file", "panel.backup")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(file)
	}
	_ = form.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/backup/restore", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	e.srv.Router().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// useNewInstallation gives the panel its own master key and admin password, as install.sh does.
func (e *testEnv) useNewInstallation(t *testing.T) *http.Cookie {
	t.Helper()
	cookie := e.loginAsAdmin(t)
	const password = "password-of-the-new-server"
	rec := e.doRequest(t, http.MethodPut, "/api/auth/password", map[string]string{
		"current_password": e.cfg.AdminPass, "new_password": password,
	}, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("change password: %d %s", rec.Code, rec.Body)
	}
	e.cfg.AdminPass = password
	e.cfg.MasterKey = bytes.Repeat([]byte{0x77}, 32)
	e.srv = NewServer(e.db, e.cfg, e.srv.exec, e.runner, e.srv.logger)
	return cookie
}

func (e *testEnv) createProject(t *testing.T, cookie *http.Cookie, name string) int64 {
	t.Helper()
	rec := e.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name": name, "deploy_mode": "build", "work_dir": filepath.Join(e.allowedBase, name),
		"git_repo_url": "https://github.com/org/app.git", "git_token": "git-token-of-" + name,
	}, cookie)
	var res struct {
		Project struct{ ID int64 } `json:"project"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body)
	}
	return res.Project.ID
}

func TestRestoreBackupOnNewServer(t *testing.T) {
	ctx := context.Background()
	old := setupTestEnv(t)
	cookie := old.loginAsAdmin(t)
	projectID := old.createProject(t, cookie, "shop")
	envPath := fmt.Sprintf("/api/projects/%d/env", projectID)
	if rec := old.doRequest(t, http.MethodPut, envPath, map[string]any{
		"env_vars": []map[string]any{{"key": "DB_PASSWORD", "value": "env-secret", "is_secret": true}},
	}, cookie); rec.Code != http.StatusOK {
		t.Fatalf("save env: %d %s", rec.Code, rec.Body)
	}
	if rec := old.doRequest(t, http.MethodPost, "/api/nodes", map[string]string{"name": "pemda-1"}, cookie); rec.Code != http.StatusCreated {
		t.Fatalf("create node: %d %s", rec.Code, rec.Body)
	}
	// A deployment that was running during the backup, and a high ID that was deleted since.
	if _, err := old.db.Exec(`INSERT INTO deployments (id, project_id, trigger_type, deploy_mode, status) VALUES (7, ?, 'manual', 'build', 'running'), (90, ?, 'manual', 'build', 'failed')`, projectID, projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := old.db.Exec(`DELETE FROM deployments WHERE id = 90`); err != nil {
		t.Fatal(err)
	}

	file := old.backup(t, cookie)
	for _, secret := range []string{"SQLite", "shop", string(old.cfg.MasterKey)} {
		if bytes.Contains(file, []byte(secret)) {
			t.Errorf("backup shows %q", secret)
		}
	}

	next := setupTestEnv(t)
	nextCookie := next.useNewInstallation(t)
	next.createProject(t, nextCookie, "leftover")
	code, body := next.restore(t, nextCookie, file, next.cfg.AdminPass, backupPassword)
	if code != http.StatusOK {
		t.Fatalf("restore: %d %s", code, body)
	}

	if rec := next.doRequest(t, http.MethodGet, "/api/auth/me", nil, nextCookie); rec.Code != http.StatusUnauthorized {
		t.Errorf("sessions must end, got %d", rec.Code)
	}
	if rec := next.doRequest(t, http.MethodGet, "/api/auth/me", nil, cookie); rec.Code != http.StatusUnauthorized {
		t.Errorf("sessions of the old panel must not work, got %d", rec.Code)
	}
	if got := next.loginStatus(t, next.cfg.AdminPass); got != http.StatusUnauthorized {
		t.Errorf("the password of the new installation must be gone, got %d", got)
	}
	next.cfg.AdminPass = old.cfg.AdminPass
	restored := next.loginAsAdmin(t)

	projects := next.doRequest(t, http.MethodGet, "/api/projects", nil, restored).Body.String()
	if !strings.Contains(projects, `"shop"`) || strings.Contains(projects, "leftover") {
		t.Errorf("projects: %s", projects)
	}
	if nodes := next.doRequest(t, http.MethodGet, "/api/nodes", nil, restored).Body.String(); !strings.Contains(nodes, "pemda-1") {
		t.Errorf("nodes: %s", nodes)
	}
	// Secrets work with the master key of the new server.
	if env := next.doRequest(t, http.MethodGet, envPath+"?reveal=true", nil, restored).Body.String(); !strings.Contains(env, "env-secret") {
		t.Errorf("env: %s", env)
	}
	project, err := db.GetProjectByID(ctx, next.db, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if token, err := crypto.Decrypt(project.GitTokenEnc, next.cfg.MasterKey); err != nil || token != "git-token-of-shop" {
		t.Errorf("git token: %q %v", token, err)
	}
	if d, err := db.GetDeploymentByID(ctx, next.db, 7); err != nil || d.Status != "failed" {
		t.Errorf("interrupted deployment: %+v %v", d, err)
	}
	res, err := next.db.Exec(`INSERT INTO deployments (project_id, trigger_type, deploy_mode, status) VALUES (?, 'manual', 'build', 'failed')`, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if id, _ := res.LastInsertId(); id != 91 {
		t.Errorf("deployment IDs of the old panel must not be used again, got %d", id)
	}
	if _, err := next.db.Exec(`INSERT INTO env_vars (project_id, key, value_enc) VALUES (999, 'X', 'x')`); err == nil {
		t.Error("foreign keys must be enforced again")
	}

	// The replaced data is kept.
	kept, _ := filepath.Glob(filepath.Join(next.cfg.DataDir, "before-restore-*.db"))
	if len(kept) != 1 || !strings.Contains(body, filepath.Base(kept[0])) {
		t.Fatalf("kept %v, answered %s", kept, body)
	}
	if info, err := os.Stat(kept[0]); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode of kept data: %v %v", info.Mode(), err)
	}
	previous, err := db.Open(kept[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = previous.Close() }()
	var name string
	if err := previous.QueryRow(`SELECT name FROM projects`).Scan(&name); err != nil || name != "leftover" {
		t.Errorf("kept project: %q %v", name, err)
	}
}

func TestRestoreBackupOfOlderVersion(t *testing.T) {
	old := setupTestEnv(t)
	cookie := old.loginAsAdmin(t)
	old.createProject(t, cookie, "shop")
	if _, err := old.db.Exec(`
		ALTER TABLE projects DROP COLUMN compose_from_git;
		ALTER TABLE releases DROP COLUMN compose_enc;
		DELETE FROM schema_migrations WHERE version = '010_compose_from_git.sql';
	`); err != nil {
		t.Fatal(err)
	}
	file := old.backup(t, cookie)

	next := setupTestEnv(t)
	if code, body := next.restore(t, next.loginAsAdmin(t), file, next.cfg.AdminPass, backupPassword); code != http.StatusOK {
		t.Fatalf("restore: %d %s", code, body)
	}
	if list := next.doRequest(t, http.MethodGet, "/api/projects", nil, next.loginAsAdmin(t)).Body.String(); !strings.Contains(list, `"shop"`) {
		t.Errorf("projects: %s", list)
	}
}

func TestRefusedBackupsChangeNothing(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)
	file := env.backup(t, cookie)
	env.createProject(t, cookie, "kept")

	for _, tc := range []struct{ name, password, backupPassword, want string }{
		{"wrong account password", "wrong", backupPassword, "current password is incorrect"},
		{"short backup password", env.cfg.AdminPass, "elevenchars", "at least 12 characters"},
	} {
		rec := env.doRequest(t, http.MethodPost, "/api/backup", map[string]string{"password": tc.password, "backup_password": tc.backupPassword}, cookie)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("create, %s: %d %s", tc.name, rec.Code, rec.Body)
		}
	}

	damaged := bytes.Clone(file)
	damaged[len(damaged)/2] ^= 1
	if _, err := env.db.Exec(`INSERT INTO schema_migrations (version) VALUES ('999_future.sql')`); err != nil {
		t.Fatal(err)
	}
	newer := env.backup(t, cookie)
	if _, err := env.db.Exec(`DELETE FROM schema_migrations WHERE version = '999_future.sql'`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                     string
		file                     []byte
		password, backupPassword string
		want                     string
	}{
		{"wrong account password", file, "wrong", backupPassword, "current password is incorrect"},
		{"wrong backup password", file, env.cfg.AdminPass, "another password", "backup password is wrong"},
		{"damaged", damaged, env.cfg.AdminPass, backupPassword, "file is damaged"},
		{"another file", []byte("SQLite format 3"), env.cfg.AdminPass, backupPassword, "not a Dockotter backup"},
		{"no file", nil, env.cfg.AdminPass, backupPassword, "backup file is required"},
		{"newer version", newer, env.cfg.AdminPass, backupPassword, "update this panel first"},
	} {
		if code, body := env.restore(t, cookie, tc.file, tc.password, tc.backupPassword); code != http.StatusBadRequest || !strings.Contains(body, tc.want) {
			t.Errorf("restore, %s: %d %s", tc.name, code, body)
		}
	}

	if list := env.doRequest(t, http.MethodGet, "/api/projects", nil, cookie).Body.String(); !strings.Contains(list, `"kept"`) {
		t.Errorf("projects: %s", list)
	}
	if kept, _ := filepath.Glob(filepath.Join(env.cfg.DataDir, "before-restore-*")); len(kept) > 0 {
		t.Errorf("unexpected copies: %v", kept)
	}
}

func TestRestoreIsRefusedDuringDeployment(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)
	file := env.backup(t, cookie)
	projectID := env.createProject(t, cookie, "busy")

	// The clone waits for this server until the test lets it fail.
	release := make(chan struct{})
	git := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
		http.Error(w, "gone", http.StatusNotFound)
	}))
	defer git.Close()
	if _, err := env.db.Exec(`UPDATE projects SET git_repo_url = ? WHERE id = ?`, git.URL+"/app.git", projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.runner.Enqueue(context.Background(), runner.DeployRequest{ProjectID: projectID, TriggerType: "manual"}); err != nil {
		close(release)
		t.Fatal(err)
	}
	code, body := env.restore(t, cookie, file, env.cfg.AdminPass, backupPassword)
	close(release)
	if code != http.StatusConflict || !strings.Contains(body, "a deployment is running") {
		t.Errorf("restore during a deployment: %d %s", code, body)
	}

	// It works once the deployment is done. Each try counts as a password attempt.
	deadline := time.Now().Add(20 * time.Second)
	for env.runner.WhileIdle(func() error { return nil }) != nil && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if code, body := env.restore(t, cookie, file, env.cfg.AdminPass, backupPassword); code != http.StatusOK {
		t.Errorf("restore afterwards: %d %s", code, body)
	}
}
