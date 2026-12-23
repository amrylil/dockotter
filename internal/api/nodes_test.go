package api

import (
	"context"
	"encoding/json"
	"errors"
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

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/version"
)

type stubRemoteHostExec struct {
	hostname string
}

func (s *stubRemoteHostExec) ListContainers(context.Context, string) ([]docker.ContainerInfo, error) {
	return []docker.ContainerInfo{}, nil
}
func (s *stubRemoteHostExec) ListActiveContainers(context.Context) ([]docker.ContainerInfo, error) {
	return []docker.ContainerInfo{{
		ID: "c1", Name: "remote-stack-web-1", ComposeProject: "remote-stack", State: "running",
	}, {
		ID: "c2", Name: "postgres", State: "running",
	}}, nil
}
func (s *stubRemoteHostExec) ProjectAction(context.Context, *db.Project, string, func(string)) error {
	return nil
}
func (s *stubRemoteHostExec) WriteEnvFile(_ context.Context, dir string, _ []docker.EnvPair) (string, error) {
	return filepath.Join(dir, ".env"), nil
}
func (s *stubRemoteHostExec) ComposeBuild(context.Context, *db.Project, []string, func(string)) error {
	return nil
}
func (s *stubRemoteHostExec) RegistryLogin(_ context.Context, auth docker.RegistryAuth) error {
	if auth.Password != "good" {
		return errors.New("unauthorized")
	}
	return nil
}
func (s *stubRemoteHostExec) ComposePull(context.Context, *db.Project, *docker.RegistryAuth, []string, func(string)) error {
	return nil
}
func (s *stubRemoteHostExec) PullImage(context.Context, string, *docker.RegistryAuth, func(string)) error {
	return nil
}
func (s *stubRemoteHostExec) ComposeUp(context.Context, *db.Project, bool, []string, func(string)) error {
	return nil
}
func (s *stubRemoteHostExec) ComposeMigrate(context.Context, *db.Project, string, []string, []string, func(string)) error {
	return nil
}
func (s *stubRemoteHostExec) LoadImage(context.Context, string, func(string)) ([]string, error) {
	return nil, nil
}
func (s *stubRemoteHostExec) GitSync(context.Context, gitrepo.SyncSpec, func(string)) (*gitrepo.SyncResult, error) {
	return &gitrepo.SyncResult{}, nil
}
func (s *stubRemoteHostExec) GitCheckout(context.Context, string, string, func(string)) error {
	return nil
}
func (s *stubRemoteHostExec) ListComposeImages(context.Context, *db.Project) ([]string, error) {
	return nil, nil
}
func (s *stubRemoteHostExec) ImageExists(context.Context, string) (bool, error) {
	return false, nil
}
func (s *stubRemoteHostExec) TagImage(context.Context, string, string) error {
	return nil
}
func (s *stubRemoteHostExec) StreamContainerLogs(context.Context, string, string, logtail.Options, func(logtail.LogEvent)) error {
	return nil
}
func (s *stubRemoteHostExec) StreamFileLogs(context.Context, string, string, logtail.Options, func(logtail.LogEvent)) error {
	return nil
}
func (s *stubRemoteHostExec) HostMetrics(context.Context) (*metrics.Snapshot, error) {
	return &metrics.Snapshot{
		CPUPercent: 22.2,
		CPUCores:   8,
		Hostname:   s.hostname,
		OS:         "linux",
		Arch:       "amd64",
	}, nil
}

func TestAgentInstallHint(t *testing.T) {
	origVersion := version.Version
	defer func() { version.Version = origVersion }()

	r := httptest.NewRequest(http.MethodPost, "http://panel.test/api/nodes", nil)
	r.Header.Set("X-Forwarded-Proto", "https")

	version.Version = "v2.3.0"
	got := buildAgentInstallHint(r, "/srv/apps", "it's $(id)", "tok")
	want := `docker run -d --name dockpilot-agent --restart unless-stopped -v /var/run/docker.sock:/var/run/docker.sock ` +
		`-v '/srv/apps:/srv/apps' ulilamry/dockotter:v2.3.0 agent --server='https://panel.test' --token=tok --name='it'\''s $(id)'`
	if got != want {
		t.Fatalf("install hint:\n got %s\nwant %s", got, want)
	}

	if ref := agentImageRef("v2.3.0-rc1"); ref != "ulilamry/dockotter:v2.3.0-rc1" {
		t.Fatalf("prerelease panel suggests %q", ref)
	}
	for _, v := range []string{"dev", "v2.3.0-4-gabc123-dirty", "v2.3.0-rc1-4-gabc123"} {
		if ref := agentImageRef(v); ref != "ulilamry/dockotter:latest" {
			t.Fatalf("agentImageRef(%q) = %q", v, ref)
		}
	}
}

func TestNodesCRUDAndWebSocketAgentLifecycle(t *testing.T) {
	origVersion := version.Version
	version.Version = "v2.0.0"
	t.Cleanup(func() { version.Version = origVersion })

	root := t.TempDir()
	allowedBase := filepath.Join(root, "www")
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(allowedBase, 0o750); err != nil {
		t.Fatalf("mkdir allowedBase: %v", err)
	}

	cfg := &config.Config{
		Port:           "8080",
		DBPath:         filepath.Join(dataDir, "panel.db"),
		DataDir:        dataDir,
		MasterKey:      make([]byte, 32),
		AllowedBaseDir: allowedBase,
		AdminUser:      "admin",
		AdminPass:      "secret123",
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
		t.Fatalf("Migrate: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := db.Seed(ctx, database, cfg.AdminUser, cfg.AdminPass, logger); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	localExec := executor.NewLocalExecutor(nil, metrics.NewCollector(dataDir, time.Second))
	hub := agent.NewHub(database, logger)
	t.Cleanup(hub.CloseAll)

	resolver := executor.NewResolver(localExec, func(nodeID int64) executor.Executor {
		return agent.NewRemoteExecutor(hub, nodeID)
	})
	runnerMgr := runner.NewManager(database, cfg, resolver, logger)
	runnerMgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = runnerMgr.Shutdown(context.Background()) })

	srv := NewServer(database, cfg, resolver, runnerMgr, logger)
	srv.SetAgentHub(hub)

	env := &testEnv{
		srv:         srv,
		db:          database,
		cfg:         cfg,
		runner:      runnerMgr,
		allowedBase: allowedBase,
	}
	cookie := env.loginAsAdmin(t)

	httpSrv := httptest.NewServer(srv.Router())
	t.Cleanup(httpSrv.Close)

	// 1. Seeded local node is present & cannot be deleted.
	listRec := env.doRequest(t, http.MethodGet, "/api/nodes", nil, cookie)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /api/nodes = %d (%s)", listRec.Code, listRec.Body.String())
	}
	var listBody struct {
		Nodes []nodeResponse `json:"nodes"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listBody); err != nil || len(listBody.Nodes) != 1 {
		t.Fatalf("unexpected /api/nodes body: %s (err=%v)", listRec.Body.String(), err)
	}
	if !listBody.Nodes[0].IsLocal || listBody.Nodes[0].Status != "online" {
		t.Fatalf("unexpected local node: %+v", listBody.Nodes[0])
	}
	if rec := env.doRequest(t, http.MethodDelete, "/api/nodes/1", nil, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 deleting local node, got %d", rec.Code)
	}

	// 2. Register a remote node & check duplicate rejection.
	createRec := env.doRequest(t, http.MethodPost, "/api/nodes", map[string]string{"name": "worker-sg-1"}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/nodes = %d (%s)", createRec.Code, createRec.Body.String())
	}
	var createBody struct {
		Node           nodeResponse `json:"node"`
		AgentToken     string       `json:"agent_token"`
		InstallCommand string       `json:"install_command"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &createBody); err != nil {
		t.Fatalf("decode create node: %v", err)
	}
	if createBody.AgentToken == "" || !strings.Contains(createBody.InstallCommand, "worker-sg-1") {
		t.Fatalf("unexpected create node response: %+v", createBody)
	}
	nodeID := createBody.Node.ID

	dupRec := env.doRequest(t, http.MethodPost, "/api/nodes", map[string]string{"name": "worker-sg-1"}, cookie)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate node, got %d", dupRec.Code)
	}

	// Offline remote node metrics returns 503.
	if rec := env.doRequest(t, http.MethodGet, fmt.Sprintf("/api/nodes/%d/metrics", nodeID), nil, cookie); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when remote node offline, got %d", rec.Code)
	}

	// 3. /ws/agent rejects unauthenticated & major-mismatched connections.
	wsURL, _ := agent.BuildWebSocketURL(httpSrv.URL)
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got err=%v resp=%v", err, resp)
	}

	badHeaders := http.Header{"Authorization": {"Bearer invalid-token"}}
	_, resp, err = websocket.DefaultDialer.Dial(wsURL, badHeaders)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 with bad token, got err=%v resp=%v", err, resp)
	}

	oldVerHeaders := http.Header{
		"Authorization":       {"Bearer " + createBody.AgentToken},
		"X-Dockpilot-Version": {"v1.0.0"},
	}
	_, resp, err = websocket.DefaultDialer.Dial(wsURL, oldVerHeaders)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("expected 426 Upgrade Required for v1.0.0 agent vs v2.0.0 server, got err=%v resp=%v", err, resp)
	}

	// 4. Connect a real compatible v2.1.0 agent client.
	client, err := agent.NewClient(agent.ClientConfig{
		ServerURL:    httpSrv.URL,
		Token:        createBody.AgentToken,
		Name:         "worker-sg-1",
		Version:      "v2.1.0",
		Exec:         &stubRemoteHostExec{hostname: "sg-worker-01"},
		ReconnectMin: 50 * time.Millisecond,
		ReconnectMax: 150 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("agent.NewClient: %v", err)
	}
	agentCtx, agentCancel := context.WithCancel(context.Background())
	defer agentCancel()
	go func() { _ = client.Run(agentCtx) }()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if hub.IsOnline(nodeID) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !hub.IsOnline(nodeID) {
		t.Fatal("expected worker-sg-1 agent to become online")
	}

	// Verify /api/nodes reflects online status + agent version.
	listRec2 := env.doRequest(t, http.MethodGet, "/api/nodes", nil, cookie)
	if listRec2.Code != http.StatusOK {
		t.Fatalf("GET /api/nodes = %d", listRec2.Code)
	}
	var listBody2 struct {
		Nodes []nodeResponse `json:"nodes"`
	}
	_ = json.Unmarshal(listRec2.Body.Bytes(), &listBody2)
	var found bool
	for _, n := range listBody2.Nodes {
		if n.ID == nodeID {
			found = true
			if n.Status != "online" || n.AgentVersion != "v2.1.0" {
				t.Fatalf("expected online v2.1.0 node, got %+v", n)
			}
		}
	}
	if !found {
		t.Fatalf("remote node #%d missing from GET /api/nodes", nodeID)
	}

	// 5. Query remote metrics via /api/nodes/{id}/metrics and /api/host/metrics?node_id={id}.
	for _, ep := range []string{
		fmt.Sprintf("/api/nodes/%d/metrics", nodeID),
		fmt.Sprintf("/api/host/metrics?node_id=%d", nodeID),
	} {
		mRec := env.doRequest(t, http.MethodGet, ep, nil, cookie)
		if mRec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d (%s)", ep, mRec.Code, mRec.Body.String())
		}
		var snap metrics.Snapshot
		if err := json.Unmarshal(mRec.Body.Bytes(), &snap); err != nil || snap.Hostname != "sg-worker-01" {
			t.Fatalf("unexpected remote metrics from %s: %s (err=%v)", ep, mRec.Body.String(), err)
		}
	}

	// 6. Node assigned to a project cannot be deleted (409 Conflict).
	projRec := env.doRequest(t, http.MethodPost, "/api/projects", map[string]any{
		"name":        "Remote Stack",
		"slug":        "remote-stack",
		"deploy_mode": "pull",
		"work_dir":    filepath.Join(allowedBase, "remote-stack"),
		"node_id":     nodeID,
	}, cookie)
	if projRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/projects on remote node = %d (%s)", projRec.Code, projRec.Body.String())
	}
	var projResp struct {
		Project projects.Response `json:"project"`
	}
	_ = json.Unmarshal(projRec.Body.Bytes(), &projResp)

	// Active containers include those outside Dockotter, and only name the project on its own node.
	containersURL := fmt.Sprintf("/api/containers?node_id=%d", nodeID)
	actRec := env.doRequest(t, http.MethodGet, containersURL, nil, cookie)
	var actBody struct {
		Containers []activeContainer `json:"containers"`
	}
	if err := json.Unmarshal(actRec.Body.Bytes(), &actBody); err != nil || actRec.Code != http.StatusOK || len(actBody.Containers) != 2 {
		t.Fatalf("GET %s = %d (%s)", containersURL, actRec.Code, actRec.Body.String())
	}
	if p := actBody.Containers[0].Project; p == nil || p.ID != projResp.Project.ID || p.Name != "Remote Stack" {
		t.Fatalf("project container has owner %+v", p)
	}
	if p := actBody.Containers[1].Project; p != nil {
		t.Fatalf("container outside Dockotter has owner %+v", p)
	}
	for url, want := range map[string]int{
		"/api/containers":             http.StatusServiceUnavailable, // this server has no Docker client
		"/api/containers?node_id=x":   http.StatusBadRequest,
		"/api/containers?node_id=999": http.StatusNotFound,
	} {
		if rec := env.doRequest(t, http.MethodGet, url, nil, cookie); rec.Code != want {
			t.Fatalf("GET %s = %d, want %d", url, rec.Code, want)
		}
	}
	if rec := env.doRequest(t, http.MethodGet, "/api/containers", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/containers without a session = %d", rec.Code)
	}

	if delRec := env.doRequest(t, http.MethodDelete, fmt.Sprintf("/api/nodes/%d", nodeID), nil, cookie); delRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting in-use node, got %d", delRec.Code)
	}

	// 7. Rotate token disconnects active agent and rejects old token.
	rotRec := env.doRequest(t, http.MethodPost, fmt.Sprintf("/api/nodes/%d/rotate-token", nodeID), nil, cookie)
	if rotRec.Code != http.StatusOK {
		t.Fatalf("POST rotate-token = %d (%s)", rotRec.Code, rotRec.Body.String())
	}
	var rotBody struct {
		AgentToken string `json:"agent_token"`
	}
	_ = json.Unmarshal(rotRec.Body.Bytes(), &rotBody)
	if rotBody.AgentToken == "" || rotBody.AgentToken == createBody.AgentToken {
		t.Fatalf("expected new rotated agent token")
	}
	agentCancel()

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && hub.IsOnline(nodeID) {
		time.Sleep(15 * time.Millisecond)
	}
	if hub.IsOnline(nodeID) {
		t.Fatal("expected node to be offline after token rotation + cancel")
	}
	if rec := env.doRequest(t, http.MethodGet, containersURL, nil, cookie); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("containers of an offline node = %d", rec.Code)
	}

	oldHeaders := http.Header{
		"Authorization":       {"Bearer " + createBody.AgentToken},
		"X-Dockpilot-Version": {"v2.1.0"},
	}
	_, resp, err = websocket.DefaultDialer.Dial(wsURL, oldHeaders)
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected old token to fail with 401 after rotation, got err=%v resp=%v", err, resp)
	}

	// Delete assigned project, then deleting node succeeds.
	if delProj := env.doRequest(t, http.MethodDelete, fmt.Sprintf("/api/projects/%d", projResp.Project.ID), nil, cookie); delProj.Code != http.StatusOK {
		t.Fatalf("DELETE /api/projects/%d = %d", projResp.Project.ID, delProj.Code)
	}
	if delNode := env.doRequest(t, http.MethodDelete, fmt.Sprintf("/api/nodes/%d", nodeID), nil, cookie); delNode.Code != http.StatusOK {
		t.Fatalf("DELETE /api/nodes/%d = %d (%s)", nodeID, delNode.Code, delNode.Body.String())
	}
}
