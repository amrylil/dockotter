package runner

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
)

func setupRunnerTestDB(t *testing.T) (*sql.DB, *config.Config, *slog.Logger) {
	t.Helper()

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
		MasterKey:      bytes.Repeat([]byte{0x3c}, 32),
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
		t.Fatalf("db.Migrate: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := db.Seed(ctx, database, cfg.AdminUser, cfg.AdminPass, logger); err != nil {
		t.Fatalf("db.Seed: %v", err)
	}
	return database, cfg, logger
}

func waitForDeployment(t *testing.T, database *sql.DB, id int64, timeout time.Duration) *db.Deployment {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		dep, err := db.GetDeploymentByID(context.Background(), database, id)
		if err == nil && (dep.Status == "success" || dep.Status == "failed") {
			return dep
		}
		time.Sleep(50 * time.Millisecond)
	}
	dep, _ := db.GetDeploymentByID(context.Background(), database, id)
	t.Fatalf("timed out waiting for deployment #%d (last status=%v)", id, dep)
	return nil
}

func TestStartupRecovery(t *testing.T) {
	database, cfg, logger := setupRunnerTestDB(t)
	ctx := context.Background()

	proj, err := db.CreateProject(ctx, database, &db.Project{
		Name:          "Recover App",
		Slug:          "recover-app",
		DeployMode:    "pull",
		WorkDir:       filepath.Join(cfg.AllowedBaseDir, "recover-app"),
		ComposeFile:   "docker-compose.yml",
		WebhookSecret: "sec",
		NodeID:        1,
		Status:        "deploying",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	logPath := filepath.Join(cfg.DataDir, "logs", "deployment-1.log")
	if err := os.WriteFile(logPath, []byte("[init] started\n"), 0o640); err != nil {
		t.Fatalf("write log file: %v", err)
	}

	dep1, err := db.CreateDeployment(ctx, database, &db.Deployment{
		ProjectID:   proj.ID,
		TriggerType: "manual",
		DeployMode:  "pull",
		Status:      "running",
		LogFilePath: logPath,
	})
	if err != nil {
		t.Fatalf("CreateDeployment 1: %v", err)
	}
	dep2, err := db.CreateDeployment(ctx, database, &db.Deployment{
		ProjectID:   proj.ID,
		TriggerType: "manual",
		DeployMode:  "pull",
		Status:      "pending",
	})
	if err != nil {
		t.Fatalf("CreateDeployment 2: %v", err)
	}

	mgr := NewManager(database, cfg, executor.NewLocalExecutor(nil, metrics.NewCollector(cfg.DataDir, time.Second)), logger)
	mgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })

	if err := mgr.Recover(ctx); err != nil {
		t.Fatalf("Recover failed: %v", err)
	}

	got1, _ := db.GetDeploymentByID(ctx, database, dep1.ID)
	got2, _ := db.GetDeploymentByID(ctx, database, dep2.ID)
	if got1.Status != "failed" || got1.FinishedAt == nil || got2.Status != "failed" || got2.FinishedAt == nil {
		t.Fatalf("expected recovered deployments to be failed with finished_at, got dep1=%+v dep2=%+v", got1, got2)
	}

	gotProj, _ := db.GetProjectByID(ctx, database, proj.ID)
	if gotProj.Status != "error" {
		t.Fatalf("expected recovered project status=error, got %q", gotProj.Status)
	}

	logContent, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log file: %v", err)
	}
	if !strings.Contains(string(logContent), "interrupted by server restart") {
		t.Fatalf("expected recovery note in log file, got:\n%s", string(logContent))
	}
}

type fakeSyncExecutor struct {
	executor.LocalExecutor

	mu           sync.Mutex
	activeBySlug map[string]int
	maxSameProj  int
	totalActive  int32
	maxGlobal    int32

	pullCalls []string
	upCalls   []string
	holdCh    chan struct{}
}

func (f *fakeSyncExecutor) WriteEnvFile(_ context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	return docker.WriteEnvFileAtomic(workDir, vars)
}

func (f *fakeSyncExecutor) ListContainers(_ context.Context, _ string) ([]docker.ContainerInfo, error) {
	return []docker.ContainerInfo{{ID: "c1", ShortID: "c1", Name: "web-1", Service: "web", State: "running"}}, nil
}

func (f *fakeSyncExecutor) ComposePull(_ context.Context, p *db.Project, _ *docker.RegistryAuth, extraEnv []string, onLine func(string)) error {
	cur := atomic.AddInt32(&f.totalActive, 1)
	defer atomic.AddInt32(&f.totalActive, -1)

	f.mu.Lock()
	if cur > f.maxGlobal {
		f.maxGlobal = cur
	}
	f.activeBySlug[p.Slug]++
	if f.activeBySlug[p.Slug] > f.maxSameProj {
		f.maxSameProj = f.activeBySlug[p.Slug]
	}
	f.pullCalls = append(f.pullCalls, fmt.Sprintf("%s:%v", p.Slug, extraEnv))
	f.mu.Unlock()

	if f.holdCh != nil {
		<-f.holdCh
	} else {
		time.Sleep(80 * time.Millisecond)
	}

	f.mu.Lock()
	f.activeBySlug[p.Slug]--
	f.mu.Unlock()

	if onLine != nil {
		onLine("pulled " + p.Slug)
	}
	return nil
}

func (f *fakeSyncExecutor) ComposeUp(_ context.Context, p *db.Project, _ bool, extraEnv []string, onLine func(string)) error {
	f.mu.Lock()
	f.upCalls = append(f.upCalls, fmt.Sprintf("%s:%v", p.Slug, extraEnv))
	f.mu.Unlock()
	if onLine != nil {
		onLine("up " + p.Slug)
	}
	return nil
}

func TestPerProjectLockingParallelismAndPullRollback(t *testing.T) {
	database, cfg, logger := setupRunnerTestDB(t)
	ctx := context.Background()

	dirA := filepath.Join(cfg.AllowedBaseDir, "proj-a")
	dirB := filepath.Join(cfg.AllowedBaseDir, "proj-b")
	_ = os.MkdirAll(dirA, 0o750)
	_ = os.MkdirAll(dirB, 0o750)

	projA, err := db.CreateProject(ctx, database, &db.Project{
		Name: "Proj A", Slug: "proj-a", DeployMode: "pull", WorkDir: dirA, ComposeFile: "docker-compose.yml", WebhookSecret: "s1", ImageRef: "ghcr.io/org/a:v1", NodeID: 1,
	})
	if err != nil {
		t.Fatalf("CreateProject A: %v", err)
	}
	projB, err := db.CreateProject(ctx, database, &db.Project{
		Name: "Proj B", Slug: "proj-b", DeployMode: "pull", WorkDir: dirB, ComposeFile: "docker-compose.yml", WebhookSecret: "s2", ImageRef: "ghcr.io/org/b:v1", NodeID: 1,
	})
	if err != nil {
		t.Fatalf("CreateProject B: %v", err)
	}

	fake := &fakeSyncExecutor{
		activeBySlug: make(map[string]int),
		holdCh:       make(chan struct{}),
	}
	release := sync.OnceFunc(func() { close(fake.holdCh) })
	mgr := NewManager(database, cfg, fake, logger)
	mgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() {
		release()
		_ = mgr.Shutdown(context.Background())
	})

	// Enqueue 2 deployments for projA and 1 for projB simultaneously.
	dA1, err := mgr.Enqueue(ctx, DeployRequest{ProjectID: projA.ID, TriggerType: "manual", ImageTag: "v1.0.0"})
	if err != nil {
		t.Fatalf("enqueue dA1: %v", err)
	}
	dA2, err := mgr.Enqueue(ctx, DeployRequest{ProjectID: projA.ID, TriggerType: "manual", ImageTag: "v1.0.1"})
	if err != nil {
		t.Fatalf("enqueue dA2: %v", err)
	}
	dB1, err := mgr.Enqueue(ctx, DeployRequest{ProjectID: projB.ID, TriggerType: "manual", ImageTag: "v2.0.0"})
	if err != nil {
		t.Fatalf("enqueue dB1: %v", err)
	}

	// Pulls are held until both projects are in one, however slow the machine is. The pause after that
	// gives a second deployment of projA the chance to start too early.
	for deadline := time.Now().Add(5 * time.Second); atomic.LoadInt32(&fake.totalActive) < 2 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(80 * time.Millisecond)
	release()

	gotA1 := waitForDeployment(t, database, dA1.ID, 5*time.Second)
	gotA2 := waitForDeployment(t, database, dA2.ID, 5*time.Second)
	gotB1 := waitForDeployment(t, database, dB1.ID, 5*time.Second)
	if gotA1.Status != "success" || gotA2.Status != "success" || gotB1.Status != "success" {
		t.Fatalf("expected all deployments to succeed: A1=%s A2=%s B1=%s", gotA1.Status, gotA2.Status, gotB1.Status)
	}
	if gotA1.ImageTag != "v1.0.0" || gotA2.ImageTag != "v1.0.1" {
		t.Fatalf("expected persisted image tags, got %q and %q", gotA1.ImageTag, gotA2.ImageTag)
	}

	if fake.maxSameProj != 1 {
		t.Fatalf("expected max 1 concurrent deploy per project, got %d", fake.maxSameProj)
	}
	if fake.maxGlobal < 2 {
		t.Fatalf("expected different projects to run in parallel (maxGlobal >= 2), got %d", fake.maxGlobal)
	}

	// Rollback projA to deployment dA1 (v1.0.0).
	rb, err := mgr.Enqueue(ctx, DeployRequest{
		ProjectID:                  projA.ID,
		TriggerType:                "rollback",
		RollbackTargetDeploymentID: dA1.ID,
	})
	if err != nil {
		t.Fatalf("enqueue rollback: %v", err)
	}
	gotRB := waitForDeployment(t, database, rb.ID, 5*time.Second)
	if gotRB.Status != "success" || gotRB.ImageTag != "v1.0.0" || gotRB.TriggerType != "rollback" {
		t.Fatalf("unexpected rollback deployment: %+v", gotRB)
	}
}

func runTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=DockPilot Test",
		"GIT_AUTHOR_EMAIL=test@dockpilot.local",
		"GIT_COMMITTER_NAME=DockPilot Test",
		"GIT_COMMITTER_EMAIL=test@dockpilot.local",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func pickLocalCachedImage(ctx context.Context, cli *docker.Client) (string, bool) {
	for _, img := range []string{"redis:7-alpine", "alpine:3.20", "busybox:latest"} {
		if _, err := cli.Raw().ImageInspect(ctx, img); err == nil {
			return img, true
		}
	}
	return "", false
}

func TestBuildModeAndRollbackIntegration(t *testing.T) {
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
	baseImage, ok := pickLocalCachedImage(ctx, cli)
	if !ok {
		t.Skip("no cached lightweight image found locally")
	}

	database, cfg, logger := setupRunnerTestDB(t)

	// Create a local origin git repository with v1 and v2 commits.
	originRepo := filepath.Join(t.TempDir(), "origin-app")
	if err := os.MkdirAll(originRepo, 0o755); err != nil {
		t.Fatalf("mkdir originRepo: %v", err)
	}
	runTestGit(t, originRepo, "init", "-b", "main")

	slug := fmt.Sprintf("dockpilot-test-build-%d", time.Now().UnixNano())
	builtImage := slug + "-web:latest"
	dockerfile := fmt.Sprintf("FROM %s\nENV APP_BUILD_VER=v1\nCMD [\"sh\", \"-c\", \"sleep 300\"]\n", baseImage)
	composeYml := fmt.Sprintf("services:\n  web:\n    build: .\n    image: %s\n", builtImage)
	_ = os.WriteFile(filepath.Join(originRepo, "Dockerfile"), []byte(dockerfile), 0o644)
	_ = os.WriteFile(filepath.Join(originRepo, "docker-compose.yml"), []byte(composeYml), 0o644)
	runTestGit(t, originRepo, "add", ".")
	runTestGit(t, originRepo, "commit", "-m", "v1 initial")
	v1Hash := runTestGit(t, originRepo, "rev-parse", "HEAD")

	workDir := filepath.Join(cfg.AllowedBaseDir, slug)
	proj, err := db.CreateProject(ctx, database, &db.Project{
		Name:          "Build Integration",
		Slug:          slug,
		DeployMode:    "build",
		WorkDir:       workDir,
		ComposeFile:   "docker-compose.yml",
		GitRepoURL:    originRepo,
		GitBranch:     "main",
		WebhookSecret: "secret-build",
		ImageRef:      builtImage,
		NodeID:        1,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	spec := docker.ComposeSpec{ProjectSlug: slug, WorkDir: workDir, ComposeFile: "docker-compose.yml"}
	var createdTags []string
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		_ = docker.ComposeDown(cleanCtx, spec, true, nil)
		_ = docker.RemoveImage(cleanCtx, builtImage)
		for _, tag := range createdTags {
			_ = docker.RemoveImage(cleanCtx, tag)
		}
	})

	execImpl := executor.NewLocalExecutor(cli, metrics.NewCollector(cfg.DataDir, time.Second))
	mgr := NewManager(database, cfg, execImpl, logger)
	mgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })

	// Deploy v1 (clones originRepo).
	d1, err := mgr.Enqueue(ctx, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	if err != nil {
		t.Fatalf("enqueue d1: %v", err)
	}
	got1 := waitForDeployment(t, database, d1.ID, 60*time.Second)
	if got1.Status != "success" || got1.CommitHash != v1Hash || got1.ImageTag == "" {
		t.Fatalf("unexpected d1 result: %+v", got1)
	}
	createdTags = append(createdTags, got1.ImageTag)

	// Commit v2 to originRepo and deploy v2 (pulls from originRepo).
	dockerfileV2 := fmt.Sprintf("FROM %s\nENV APP_BUILD_VER=v2\nCMD [\"sh\", \"-c\", \"sleep 300\"]\n", baseImage)
	_ = os.WriteFile(filepath.Join(originRepo, "Dockerfile"), []byte(dockerfileV2), 0o644)
	runTestGit(t, originRepo, "add", ".")
	runTestGit(t, originRepo, "commit", "-m", "v2 update")
	v2Hash := runTestGit(t, originRepo, "rev-parse", "HEAD")

	d2, err := mgr.Enqueue(ctx, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	if err != nil {
		t.Fatalf("enqueue d2: %v", err)
	}
	got2 := waitForDeployment(t, database, d2.ID, 60*time.Second)
	if got2.Status != "success" || got2.CommitHash != v2Hash || got2.ImageTag == "" {
		t.Fatalf("unexpected d2 result: %+v", got2)
	}
	createdTags = append(createdTags, got2.ImageTag)

	// Rollback to d1.
	rb, err := mgr.Enqueue(ctx, DeployRequest{
		ProjectID:                  proj.ID,
		TriggerType:                "rollback",
		RollbackTargetDeploymentID: d1.ID,
	})
	if err != nil {
		t.Fatalf("enqueue rollback: %v", err)
	}
	gotRB := waitForDeployment(t, database, rb.ID, 60*time.Second)
	if gotRB.Status != "success" || gotRB.CommitHash != v1Hash {
		t.Fatalf("unexpected rollback result: %+v", gotRB)
	}

	containers, err := cli.ListProjectContainers(ctx, slug)
	if err != nil || len(containers) != 1 || containers[0].State != "running" {
		t.Fatalf("expected 1 running container after build rollback, got %+v (err=%v)", containers, err)
	}
}

func TestUploadModeAndRollbackIntegration(t *testing.T) {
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
	baseImage, ok := pickLocalCachedImage(ctx, cli)
	if !ok {
		t.Skip("no cached lightweight image found locally")
	}

	database, cfg, logger := setupRunnerTestDB(t)
	slug := fmt.Sprintf("dockpilot-test-upload-%d", time.Now().UnixNano())
	workDir := filepath.Join(cfg.AllowedBaseDir, slug)
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		t.Fatalf("mkdir workDir: %v", err)
	}

	targetImage := slug + ":active"
	composeBody := fmt.Sprintf("services:\n  web:\n    image: %s\n    command: [\"sh\", \"-c\", \"sleep 300\"]\n", targetImage)
	if err := os.WriteFile(filepath.Join(workDir, "docker-compose.yml"), []byte(composeBody), 0o644); err != nil {
		t.Fatalf("write compose: %v", err)
	}

	proj, err := db.CreateProject(ctx, database, &db.Project{
		Name:          "Upload Integration",
		Slug:          slug,
		DeployMode:    "upload",
		WorkDir:       workDir,
		ComposeFile:   "docker-compose.yml",
		WebhookSecret: "secret-upload",
		ImageRef:      targetImage,
		NodeID:        1,
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	srcTag := slug + ":source"
	if err := docker.TagImage(ctx, baseImage, srcTag); err != nil {
		t.Fatalf("TagImage source: %v", err)
	}

	spec := docker.ComposeSpec{ProjectSlug: slug, WorkDir: workDir, ComposeFile: "docker-compose.yml"}
	var extraTags []string
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		_ = docker.ComposeDown(cleanCtx, spec, true, nil)
		_ = docker.RemoveImage(cleanCtx, srcTag)
		_ = docker.RemoveImage(cleanCtx, targetImage)
		for _, tag := range extraTags {
			_ = docker.RemoveImage(cleanCtx, tag)
		}
	})

	// Save srcTag into a gzipped tarball (.tar.gz).
	tarGzPath := filepath.Join(cfg.DataDir, "uploads", "image-v1.tar.gz")
	saveCmd := exec.CommandContext(ctx, "docker", "save", srcTag)
	rawTar, err := saveCmd.Output()
	if err != nil {
		t.Fatalf("docker save failed: %v", err)
	}
	f, err := os.Create(tarGzPath)
	if err != nil {
		t.Fatalf("create tar.gz: %v", err)
	}
	gz := gzip.NewWriter(f)
	if _, err := gz.Write(rawTar); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	_ = gz.Close()
	_ = f.Close()

	// Remove srcTag so docker load genuinely loads it back from the tarball.
	_ = docker.RemoveImage(ctx, srcTag)

	execImpl := executor.NewLocalExecutor(cli, metrics.NewCollector(cfg.DataDir, time.Second))
	mgr := NewManager(database, cfg, execImpl, logger)
	mgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })

	d1, err := mgr.Enqueue(ctx, DeployRequest{
		ProjectID:   proj.ID,
		TriggerType: "upload",
		TarPath:     tarGzPath,
	})
	if err != nil {
		t.Fatalf("enqueue upload: %v", err)
	}
	got1 := waitForDeployment(t, database, d1.ID, 60*time.Second)
	if got1.Status != "success" || got1.ImageTag == "" {
		t.Fatalf("unexpected upload deployment result: %+v", got1)
	}
	extraTags = append(extraTags, got1.ImageTag)

	if _, statErr := os.Stat(tarGzPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected temporary tarball %s to be deleted after deployment", tarGzPath)
	}

	// Rollback to d1 in upload mode.
	rb, err := mgr.Enqueue(ctx, DeployRequest{
		ProjectID:                  proj.ID,
		TriggerType:                "rollback",
		RollbackTargetDeploymentID: d1.ID,
	})
	if err != nil {
		t.Fatalf("enqueue upload rollback: %v", err)
	}
	gotRB := waitForDeployment(t, database, rb.ID, 60*time.Second)
	if gotRB.Status != "success" || gotRB.TriggerType != "rollback" {
		t.Fatalf("unexpected upload rollback result: %+v", gotRB)
	}

	containers, err := cli.ListProjectContainers(ctx, slug)
	if err != nil || len(containers) != 1 || containers[0].State != "running" {
		t.Fatalf("expected 1 running container after upload rollback, got %+v (err=%v)", containers, err)
	}
}
