package runner

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
)

const workerImage = "app:latest"

// workerExec simulates a worker host: its own filesystem root and its own Docker image store.
// An image "content" is the text of the VERSION file it was built from.
type workerExec struct {
	executor.LocalExecutor
	root string

	mu        sync.Mutex
	images    map[string]string // ref -> content
	loadNext  string            // content delivered by the next LoadImage
	running   string            // content of the running container
	upCalls   int
	lastToken string
	crashed   bool // containers exit with an error after compose up

	logins     []docker.RegistryAuth
	loginErr   error
	pulledWith *docker.RegistryAuth
	pullEnv    []string
	imageTag   string // IMAGE_TAG in .env
}

func (w *workerExec) path(workDir string) string { return filepath.Join(w.root, workDir) }

func (w *workerExec) runningVersion() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running
}

func (w *workerExec) removeImage(ref string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.images, ref)
}

func (w *workerExec) ListContainers(context.Context, string) ([]docker.ContainerInfo, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.crashed {
		return []docker.ContainerInfo{{ID: "c1", Name: "app-web-1", State: "exited", Status: "Exited (3) 1 second ago"}}, nil
	}
	return []docker.ContainerInfo{{ID: "c1", Name: "app-web-1", State: "running"}}, nil
}

func (w *workerExec) WriteEnvFile(_ context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.imageTag = ""
	for _, v := range vars {
		if v.Key == "IMAGE_TAG" {
			w.imageTag = v.Value
		}
	}
	return filepath.Join(workDir, ".env"), nil
}

func (w *workerExec) ComposeBuild(_ context.Context, p *db.Project, _ []string, _ func(string)) error {
	raw, err := os.ReadFile(filepath.Join(w.path(p.WorkDir), "VERSION"))
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.images[workerImage] = strings.TrimSpace(string(raw))
	return nil
}

func (w *workerExec) ComposeUp(context.Context, *db.Project, bool, []string, func(string)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.upCalls++
	w.running = w.images[workerImage]
	return nil
}

func (w *workerExec) LoadImage(context.Context, string, func(string)) ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.images["ci/app:build"] = w.loadNext
	return []string{"ci/app:build"}, nil
}

func (w *workerExec) GitSync(ctx context.Context, spec gitrepo.SyncSpec, onLine func(string)) (*gitrepo.SyncResult, error) {
	w.mu.Lock()
	w.lastToken = spec.Token
	w.mu.Unlock()
	spec.WorkDir = w.path(spec.WorkDir)
	return gitrepo.Sync(ctx, spec, onLine)
}

func (w *workerExec) GitCheckout(ctx context.Context, workDir, commit string, onLine func(string)) error {
	return gitrepo.Checkout(ctx, w.path(workDir), commit, onLine)
}

func (w *workerExec) ListComposeImages(context.Context, *db.Project) ([]string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.imageTag != "" {
		return []string{"app:" + w.imageTag}, nil
	}
	return []string{workerImage}, nil
}

func (w *workerExec) ImageExists(_ context.Context, ref string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, ok := w.images[ref]
	return ok, nil
}

func (w *workerExec) TagImage(_ context.Context, src, dst string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	content, ok := w.images[src]
	if !ok {
		return fmt.Errorf("no such image: %s", src)
	}
	w.images[dst] = content
	return nil
}

type remoteEnv struct {
	db     *sql.DB
	cfg    *config.Config
	mgr    *Manager
	nodeID int64
}

// setupRemoteEnv starts a Manager whose remote nodes are reached through a real Hub.
// connect must bring the agent for nodeID online.
func setupRemoteEnv(t *testing.T, connect func(ctx context.Context, serverURL string)) *remoteEnv {
	t.Helper()
	database, cfg, logger := setupRunnerTestDB(t)
	node, err := db.CreateNode(context.Background(), database, "worker", "hash", "")
	if err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	hub := agent.NewHub(nil, nil)
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		hub.ServeSession(r.Context(), hub.Register(node.ID, "worker", "", conn))
	}))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); hub.CloseAll(); srv.Close() })

	go connect(ctx, srv.URL)
	deadline := time.Now().Add(5 * time.Second)
	for !hub.IsOnline(node.ID) {
		if time.Now().After(deadline) {
			t.Fatal("agent did not connect")
		}
		time.Sleep(10 * time.Millisecond)
	}

	local := executor.NewLocalExecutor(nil, nil)
	mgr := NewManager(database, cfg, executor.NewResolver(local, func(id int64) executor.Executor {
		return agent.NewRemoteExecutor(hub, id)
	}), logger)
	mgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	return &remoteEnv{db: database, cfg: cfg, mgr: mgr, nodeID: node.ID}
}

func setupWorker(t *testing.T) (*remoteEnv, *workerExec) {
	t.Helper()
	worker := &workerExec{root: t.TempDir(), images: map[string]string{}}
	env := setupRemoteEnv(t, func(ctx context.Context, url string) {
		client, err := agent.NewClient(agent.ClientConfig{ServerURL: url, Token: "t", Name: "worker", Version: "v2.2.0", Exec: worker})
		if err != nil {
			t.Errorf("NewClient: %v", err)
			return
		}
		_ = client.Run(ctx)
	})
	return env, worker
}

func (e *remoteEnv) createProject(t *testing.T, p db.Project) *db.Project {
	t.Helper()
	p.Name, p.Slug, p.ComposeFile, p.WebhookSecret = "Remote App", "remote-app", "docker-compose.yml", "s"
	p.WorkDir = filepath.Join(e.cfg.AllowedBaseDir, "remote-app")
	p.NodeID = e.nodeID
	created, err := db.CreateProject(context.Background(), e.db, &p)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	return created
}

func (e *remoteEnv) run(t *testing.T, req DeployRequest) (*db.Deployment, string) {
	t.Helper()
	dep, err := e.mgr.Enqueue(context.Background(), req)
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	got := waitForDeployment(t, e.db, dep.ID, 20*time.Second)
	raw, _ := os.ReadFile(got.LogFilePath)
	return got, string(raw)
}

func (e *remoteEnv) mustRun(t *testing.T, req DeployRequest) *db.Deployment {
	t.Helper()
	dep, log := e.run(t, req)
	if dep.Status != "success" {
		t.Fatalf("deployment #%d status=%s, log:\n%s", dep.ID, dep.Status, log)
	}
	return dep
}

func newOriginRepo(t *testing.T) (repo string, commit func(version string) string) {
	t.Helper()
	repo = filepath.Join(t.TempDir(), "origin")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("mkdir origin: %v", err)
	}
	runTestGit(t, repo, "init", "-b", "main")
	return repo, func(version string) string {
		if err := os.WriteFile(filepath.Join(repo, "VERSION"), []byte(version+"\n"), 0o644); err != nil {
			t.Fatalf("write VERSION: %v", err)
		}
		runTestGit(t, repo, "add", ".")
		runTestGit(t, repo, "commit", "-m", "release "+version)
		return runTestGit(t, repo, "rev-parse", "HEAD")
	}
}

func TestRemoteBuildFetchesCodeAndRollsBack(t *testing.T) {
	env, worker := setupWorker(t)
	origin, commit := newOriginRepo(t)
	tokenEnc, err := crypto.Encrypt("git-secret-token", env.cfg.MasterKey)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	proj := env.createProject(t, db.Project{DeployMode: "build", GitRepoURL: origin, GitBranch: "main", GitTokenEnc: tokenEnc})

	v1Hash := commit("v1")
	d1, log := env.run(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	if d1.Status != "success" || worker.runningVersion() != "v1" {
		t.Fatalf("first deploy: status=%s running=%q, log:\n%s", d1.Status, worker.runningVersion(), log)
	}
	if d1.CommitHash != v1Hash || d1.CommitMessage != "release v1" || d1.ImageTag != snapshotImageTag(proj.Slug, d1.ID) {
		t.Fatalf("first deploy metadata not recorded: %+v", d1)
	}
	if worker.lastToken != "git-secret-token" {
		t.Fatal("worker did not receive the decrypted git token")
	}
	if strings.Contains(log, "git-secret-token") {
		t.Fatal("git token leaked into the deployment log")
	}

	v2Hash := commit("v2")
	d2 := env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "webhook"})
	if worker.runningVersion() != "v2" || d2.CommitHash != v2Hash {
		t.Fatalf("push did not deploy new code: running=%q commit=%q", worker.runningVersion(), d2.CommitHash)
	}

	// Snapshot available: retag it.
	env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: d1.ID})
	if worker.runningVersion() != "v1" {
		t.Fatalf("snapshot rollback left %q running, want v1", worker.runningVersion())
	}

	// Snapshot gone: check out the commit on the worker and rebuild.
	env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: d2.ID})
	worker.removeImage(d1.ImageTag)
	env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: d1.ID})
	if worker.runningVersion() != "v1" {
		t.Fatalf("commit rollback left %q running, want v1", worker.runningVersion())
	}

	// A normal deploy after the detached checkout returns to the branch tip.
	env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	if worker.runningVersion() != "v2" {
		t.Fatalf("deploy after rollback left %q running, want v2", worker.runningVersion())
	}

	if _, err := os.Stat(proj.WorkDir); !os.IsNotExist(err) {
		t.Fatalf("panel host must not be touched for a remote project, stat err=%v", err)
	}
}

func TestRemoteBuildWithoutRepositoryUsesExistingFolder(t *testing.T) {
	env, worker := setupWorker(t)
	proj := env.createProject(t, db.Project{DeployMode: "build"})
	if err := os.MkdirAll(worker.path(proj.WorkDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worker.path(proj.WorkDir), "VERSION"), []byte("copied"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, log := env.run(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	if worker.runningVersion() != "copied" || !strings.Contains(log, "no git repository") {
		t.Fatalf("running=%q, log:\n%s", worker.runningVersion(), log)
	}
}

func TestRemoteUploadRollbackRestoresImage(t *testing.T) {
	env, worker := setupWorker(t)
	proj := env.createProject(t, db.Project{DeployMode: "upload", ImageRef: workerImage})

	upload := func(version string) *db.Deployment {
		t.Helper()
		worker.mu.Lock()
		worker.loadNext = version
		worker.mu.Unlock()
		tar := filepath.Join(t.TempDir(), "image.tar")
		if err := os.WriteFile(tar, []byte("tar"), 0o600); err != nil {
			t.Fatal(err)
		}
		dep := env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "upload", TarPath: tar})
		if worker.runningVersion() != version {
			t.Fatalf("upload left %q running, want %s", worker.runningVersion(), version)
		}
		return dep
	}
	d1 := upload("v1")
	upload("v2")

	env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: d1.ID})
	if worker.runningVersion() != "v1" {
		t.Fatalf("rollback left %q running, want v1", worker.runningVersion())
	}

	// A missing snapshot must fail instead of reporting success.
	upload("v3")
	worker.removeImage(d1.ImageTag)
	ups := worker.upCalls
	dep, log := env.run(t, DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: d1.ID})
	if dep.Status != "failed" || worker.upCalls != ups || worker.runningVersion() != "v3" {
		t.Fatalf("status=%s ups=%d->%d running=%q, log:\n%s", dep.Status, ups, worker.upCalls, worker.runningVersion(), log)
	}
}

// Deployments made before remote snapshots existed recorded a mutable tag such as app:latest.
func TestRemoteUploadRollbackRefusesLegacyTag(t *testing.T) {
	env, worker := setupWorker(t)
	proj := env.createProject(t, db.Project{DeployMode: "upload", ImageRef: workerImage})
	worker.images[workerImage] = "v2"
	worker.running = "v2"

	ctx := context.Background()
	legacy, err := db.CreateDeployment(ctx, env.db, &db.Deployment{ProjectID: proj.ID, TriggerType: "upload", DeployMode: "upload", Status: "success", ImageTag: workerImage})
	if err != nil {
		t.Fatalf("CreateDeployment: %v", err)
	}
	dep, log := env.run(t, DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: legacy.ID})
	if dep.Status != "failed" || worker.upCalls != 0 || !strings.Contains(log, "no snapshot") {
		t.Fatalf("status=%s ups=%d, log:\n%s", dep.Status, worker.upCalls, log)
	}
}

func TestRemoteDeployWithOutdatedAgentFailsClearly(t *testing.T) {
	var mu sync.Mutex
	var composeCalls []string
	oldMethods := map[string]bool{
		agent.MethodListContainers: true, agent.MethodWriteEnvFile: true,
		agent.MethodComposeBuild: true, agent.MethodComposeUp: true,
	}
	// Speaks the wire protocol of agents released before the git and image RPCs existed.
	env := setupRemoteEnv(t, func(ctx context.Context, url string) {
		conn, _, err := websocket.DefaultDialer.DialContext(ctx, "ws"+strings.TrimPrefix(url, "http"), nil)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				t.Errorf("dial: %v", err)
			}
			return
		}
		defer func() { _ = conn.Close() }()
		for {
			var req agent.Frame
			if err := conn.ReadJSON(&req); err != nil {
				return
			}
			if req.Type != agent.FrameTypeRPCReq {
				continue
			}
			resp := agent.Frame{Type: agent.FrameTypeRPCResp, ID: req.ID, Result: json.RawMessage("null")}
			if !oldMethods[req.Method] {
				resp.Error = fmt.Sprintf("unknown rpc method %q", req.Method)
			} else if strings.HasPrefix(req.Method, "Compose") {
				mu.Lock()
				composeCalls = append(composeCalls, req.Method)
				mu.Unlock()
			}
			if err := conn.WriteJSON(resp); err != nil {
				return
			}
		}
	})
	proj := env.createProject(t, db.Project{DeployMode: "build", GitRepoURL: "https://example.invalid/app.git", ImageRef: workerImage})

	target, err := db.CreateDeployment(context.Background(), env.db, &db.Deployment{ProjectID: proj.ID, TriggerType: "manual", DeployMode: "build", Status: "success", CommitHash: "abc123", ImageTag: snapshotImageTag(proj.Slug, 1)})
	if err != nil {
		t.Fatalf("CreateDeployment: %v", err)
	}
	for _, req := range []DeployRequest{
		{ProjectID: proj.ID, TriggerType: "manual"},
		{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: target.ID},
	} {
		dep, log := env.run(t, req)
		if dep.Status != "failed" || !strings.Contains(log, "update the agent") {
			t.Fatalf("%s: status=%s, log:\n%s", req.TriggerType, dep.Status, log)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(composeCalls) != 0 {
		t.Fatalf("running app must stay untouched, got %v", composeCalls)
	}
}
