package runner

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

const (
	shopImage  = "ghcr.io/org/shop"
	pushSecret = "push-secret"
	pullSecret = "pull-secret"
)

// composeTag is how a Compose file takes the version from .env.
const composeTag = "${IMAGE_TAG:-latest}"

// fakeRegistry holds pushed images: pinned reference -> VERSION they were built from.
type fakeRegistry struct {
	mu     sync.Mutex
	images map[string]string
}

// siteExec simulates one server. The panel's own site can also build and push.
type siteExec struct {
	executor.LocalExecutor
	reg *fakeRegistry

	mu       sync.Mutex
	offline  bool
	buildErr error
	builds   int
	buildEnv map[string]string
	compose  []string          // images used by the Compose file, which may contain composeTag
	images   map[string]string // local ref -> version
	running  string
	pulled   []string
	ups      int
	env      map[string]string
	logins   []docker.RegistryAuth
	onPull   func()
	stacks   map[string]string // Compose name -> running version
	files    map[string]string // Compose files by name
	upFile   string            // content of the Compose file that the stack was started with
	slowTag  time.Duration
	// Database migrations: what ran them, and how the next one ends.
	migrated   []string // version@REGION
	migrateErr error
	// Content of the Compose file that the last migration used.
	migratedWith string
	onMigrate    func()
	crashing     bool // the app's container exits
}

func (s *siteExec) lock() (func(), error) {
	s.mu.Lock()
	if s.offline {
		s.mu.Unlock()
		return nil, agent.ErrAgentOffline
	}
	return s.mu.Unlock, nil
}

func (s *siteExec) state() (running string, ups int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running, s.ups
}

func (s *siteExec) set(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change()
}

func (s *siteExec) RegistryLogin(_ context.Context, auth docker.RegistryAuth) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	s.logins = append(s.logins, auth)
	return nil
}

func (s *siteExec) WriteEnvFile(_ context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	unlock, err := s.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	s.env = map[string]string{}
	for _, v := range vars {
		s.env[v.Key] = v.Value
	}
	return filepath.Join(workDir, ".env"), nil
}

func (s *siteExec) StageComposeFile(_ context.Context, _, composeFile, content string) (string, error) {
	unlock, err := s.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	s.files["next."+composeFile] = content
	return "next." + composeFile, nil
}

func (s *siteExec) ApplyComposeFile(_ context.Context, _, composeFile string) (string, error) {
	unlock, err := s.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	s.files[composeFile] = s.files["next."+composeFile]
	return "", nil
}

func (s *siteExec) ListComposeImages(context.Context, *db.Project) ([]string, error) {
	unlock, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	tag := s.env["IMAGE_TAG"]
	if tag == "" {
		tag = "latest"
	}
	images := make([]string, len(s.compose))
	for i, ref := range s.compose {
		images[i] = strings.ReplaceAll(ref, composeTag, tag)
	}
	return images, nil
}

func (s *siteExec) PullImage(_ context.Context, ref string, auth *docker.RegistryAuth, _ func(string)) error {
	s.mu.Lock()
	hook := s.onPull
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	s.reg.mu.Lock()
	defer s.reg.mu.Unlock()
	version, ok := s.reg.images[ref]
	if !ok || auth == nil {
		return fmt.Errorf("cannot pull %s", ref)
	}
	s.images[ref] = version
	s.pulled = append(s.pulled, ref)
	return nil
}

func (s *siteExec) TagImage(_ context.Context, src, dst string) error {
	s.set(func() { s.images[dst] = s.images[src] })
	time.Sleep(s.slowTag)
	return nil
}

func (s *siteExec) ComposePull(_ context.Context, _ *db.Project, _ *docker.RegistryAuth, extraEnv []string, _ func(string)) error {
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	s.images[shopImage+":latest"] = strings.Join(extraEnv, " ")
	return nil
}

func (s *siteExec) ComposeUp(_ context.Context, p *db.Project, _ bool, _ []string, _ func(string)) error {
	s.set(func() {
		s.ups++
		s.running = s.images[shopImage+":latest"]
		s.stacks[p.Slug] = s.running
		s.upFile = s.files[p.ComposeFile]
	})
	return nil
}

func (s *siteExec) ComposeMigrate(_ context.Context, p *db.Project, service string, command, _ []string, _ func(string)) error {
	s.mu.Lock()
	hook := s.onMigrate
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if service != "web" || strings.Join(command, "|") != "app|migrate|--note|two words" {
		return fmt.Errorf("unexpected migration %s %q", service, command)
	}
	s.migratedWith = s.files[p.ComposeFile]
	s.migrated = append(s.migrated, s.images[shopImage+":latest"]+"@"+s.env["REGION"])
	return s.migrateErr
}

func (s *siteExec) ListContainers(context.Context, string) ([]docker.ContainerInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.crashing {
		return []docker.ContainerInfo{{ID: "c1", Name: "shop-web-1", State: "exited", Status: "Exited (1) 1 second ago"}}, nil
	}
	return []docker.ContainerInfo{{ID: "c1", Name: "shop-web-1", State: "running"}}, nil
}

func (s *siteExec) BuildImage(_ context.Context, spec docker.BuildSpec, _ func(string)) error {
	raw, err := os.ReadFile(filepath.Join(spec.WorkDir, "VERSION"))
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.builds++
	s.buildEnv = map[string]string{}
	for _, v := range spec.Env {
		s.buildEnv[v.Key] = v.Value
	}
	if s.buildErr != nil {
		return s.buildErr
	}
	s.images[spec.Ref] = strings.TrimSpace(string(raw))
	return nil
}

func (s *siteExec) PushImage(_ context.Context, ref string, auth docker.RegistryAuth, _ func(string)) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if auth.Password != pushSecret {
		return "", errors.New("denied")
	}
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(s.images[ref])))
	s.reg.mu.Lock()
	defer s.reg.mu.Unlock()
	s.reg.images[ref+"@"+digest] = s.images[ref]
	return digest, nil
}

// shop is one app whose primary target follows staging on the panel, while the pemda servers follow main.
type shop struct {
	db      *sql.DB
	cfg     *config.Config
	mgr     *Manager
	project *db.Project
	commit  func(version string) string
	panel   *siteExec
	sites   map[string]*siteExec // by target name, without the primary one
	targets map[string]int64
}

func newShop(t *testing.T, project db.Project, names ...string) *shop {
	t.Helper()
	database, cfg, logger := setupRunnerTestDB(t)
	ctx := context.Background()
	origin, commit := newOriginRepo(t)
	runTestGit(t, origin, "checkout", "-b", "main-unused")
	runTestGit(t, origin, "checkout", "-B", "main")

	enc := func(plain string) string {
		value, err := crypto.Encrypt(plain, cfg.MasterKey)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	reg := &fakeRegistry{images: map[string]string{}}
	newSite := func() *siteExec {
		image := shopImage + ":latest"
		if project.DeployMode == "pull" {
			image = shopImage + ":" + composeTag
		}
		return &siteExec{reg: reg, images: map[string]string{}, stacks: map[string]string{}, files: map[string]string{"docker-compose.yml": "own"}, compose: []string{"postgres:17", image}}
	}
	s := &shop{db: database, cfg: cfg, commit: commit, panel: newSite(), sites: map[string]*siteExec{}, targets: map[string]int64{}}

	if project.RegistryID != 0 {
		row, err := db.CreateRegistry(ctx, database, &db.Registry{
			Name: "GHCR", Host: "ghcr.io", PushUser: "ci", PushTokenEnc: enc(pushSecret), PullUser: "reader", PullTokenEnc: enc(pullSecret),
		})
		if err != nil {
			t.Fatal(err)
		}
		project.RegistryID = row.ID
	}
	project.Name, project.Slug, project.WebhookSecret, project.ImageRef = "Shop", "shop", "s", shopImage
	project.GitRepoURL, project.GitBranch = origin, "staging"
	project.WorkDir = filepath.Join(cfg.AllowedBaseDir, "shop")
	created, err := db.CreateProject(ctx, database, &project)
	if err != nil {
		t.Fatal(err)
	}
	s.project = created
	if err := db.ReplaceEnvVars(ctx, database, created.ID, []db.EnvVar{{Key: "REGION", ValueEnc: enc("shared")}}); err != nil {
		t.Fatal(err)
	}

	byNode := map[int64]*siteExec{}
	for _, name := range names {
		node, err := db.CreateNode(ctx, database, name, "hash-"+name, "")
		if err != nil {
			t.Fatal(err)
		}
		target, err := db.CreateTarget(ctx, database, &db.Target{
			ProjectID: created.ID, Name: name, NodeID: node.ID, Branch: "main", WorkDir: created.WorkDir, ComposeFile: "docker-compose.yml", ComposeName: "shop",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.ReplaceTargetEnvVars(ctx, database, target.ID, []db.EnvVar{{Key: "REGION", ValueEnc: enc(name)}}); err != nil {
			t.Fatal(err)
		}
		s.sites[name], s.targets[name] = newSite(), target.ID
		byNode[node.ID] = s.sites[name]
	}
	s.mgr = NewManager(database, cfg, executor.NewResolver(s.panel, func(id int64) executor.Executor { return byNode[id] }), logger)
	s.mgr.SetVerifyWindow(50 * time.Millisecond)
	t.Cleanup(func() { _ = s.mgr.Shutdown(context.Background()) })
	return s
}

func (s *shop) push(t *testing.T, branch, commit string) []db.Deployment {
	t.Helper()
	deps, err := s.mgr.EnqueueRelease(context.Background(), DeployRequest{ProjectID: s.project.ID, TriggerType: "webhook", Branch: branch, CommitHash: commit})
	if err != nil {
		t.Fatalf("push to %s: %v", branch, err)
	}
	return deps
}

// outcome waits for deployments and renders them as "name=status ...", with the build named "build".
func (s *shop) outcome(t *testing.T, deps []db.Deployment) string {
	t.Helper()
	var parts []string
	for _, d := range deps {
		got := waitForDeployment(t, s.db, d.ID, 10*time.Second)
		name := got.TargetName
		if got.Kind == db.KindBuild {
			name = "build"
		}
		parts = append(parts, name+"="+got.Status)
		raw, err := os.ReadFile(got.LogFilePath)
		if err != nil {
			t.Errorf("deployment #%d has no log: %v", got.ID, err)
		}
		if strings.Contains(string(raw), "-secret") {
			t.Errorf("deployment #%d leaked a token:\n%s", got.ID, raw)
		}
	}
	return strings.Join(parts, " ")
}

func (s *shop) expect(t *testing.T, deps []db.Deployment, want string) {
	t.Helper()
	if got := s.outcome(t, deps); got != want {
		for _, d := range deps {
			raw, _ := os.ReadFile(d.LogFilePath)
			t.Logf("deployment #%d:\n%s", d.ID, raw)
		}
		t.Fatalf("outcome = %s, want %s", got, want)
	}
}

func (s *shop) expectRunning(t *testing.T, want map[string]string) {
	t.Helper()
	for name, version := range want {
		site := s.sites[name]
		if name == "panel" {
			site = s.panel
		}
		if got, _ := site.state(); got != version {
			t.Errorf("%s runs %q, want %q", name, got, version)
		}
	}
}

func TestReleaseReachesEveryTargetOfItsBranch(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A", "B", "C")
	ctx := context.Background()
	s.sites["C"].set(func() { s.sites["C"].offline = true })
	v1 := s.commit("v1")

	first := s.push(t, "main", v1)
	s.expect(t, first, "build=success A=success B=success C=failed")
	s.expectRunning(t, map[string]string{"A": "v1", "B": "v1", "C": "", "panel": ""})
	if a, b := s.sites["A"].pulled, s.sites["B"].pulled; len(a) != 1 || len(b) != 1 || a[0] != b[0] ||
		!strings.HasPrefix(a[0], shopImage+":"+v1[:8]+"@sha256:") {
		t.Fatalf("targets pulled %v and %v, want the same pinned image", a, b)
	}
	if s.panel.builds != 1 || s.panel.ups != 0 {
		t.Fatalf("panel built %d times and started %d stacks, want 1 and 0", s.panel.builds, s.panel.ups)
	}
	if s.panel.buildEnv["REGION"] != "shared" || s.sites["A"].env["REGION"] != "A" || s.sites["B"].env["REGION"] != "B" {
		t.Fatalf("env: build %v, A %v, B %v", s.panel.buildEnv, s.sites["A"].env, s.sites["B"].env)
	}
	for _, name := range []string{"A", "B"} {
		if l := s.sites[name].logins; len(l) != 1 || l[0].Password != pullSecret {
			t.Fatalf("%s was given logins %+v, want only the pull login", name, l)
		}
	}
	if d, _ := db.GetDeploymentByID(ctx, s.db, first[1].ID); d.ImageTag != shopImage+":"+v1[:8] || d.CommitHash != v1 || d.CommitMessage != "release v1" {
		t.Fatalf("target deployment does not show the version: %+v", d)
	}
	steps, err := db.ListDeploymentSteps(ctx, s.db, first[0].ID, first[1].ID, first[3].ID)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range map[int]string{
		0: "registry_login=success git_sync=success build=success push=success",
		1: "registry_login=success env=success pull=success up=success verify=success",
		3: "registry_login=failed env=skipped pull=skipped up=skipped verify=skipped",
	} {
		var got []string
		for _, st := range steps[first[i].ID] {
			got = append(got, st.Name+"="+st.Status)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("steps of deployment %d = %v, want %s", i, got, want)
		}
	}

	// Retrying reaches only the failed server, with the image that already exists.
	s.sites["C"].set(func() { s.sites["C"].offline = false })
	s.commit("v2")
	retry, err := s.mgr.RetryRelease(ctx, first[0].ReleaseID)
	if err != nil {
		t.Fatalf("RetryRelease: %v", err)
	}
	s.expect(t, retry, "C=success")
	s.expectRunning(t, map[string]string{"A": "v1", "B": "v1", "C": "v1"})
	if _, ups := s.sites["A"].state(); ups != 1 || s.panel.builds != 1 || s.sites["C"].pulled[0] != s.sites["A"].pulled[0] {
		t.Fatalf("retry touched more than the failed target: A started %d times, %d builds", ups, s.panel.builds)
	}
	if _, err := s.mgr.RetryRelease(ctx, first[0].ReleaseID); !errors.Is(err, ErrNothingToRetry) {
		t.Fatalf("second retry = %v, want ErrNothingToRetry", err)
	}

	// Rolling back a release changes all its servers, and one server can be rolled back alone.
	second := s.push(t, "main", "")
	s.expect(t, second, "build=success A=success B=success C=success")
	s.expectRunning(t, map[string]string{"A": "v2", "B": "v2", "C": "v2"})
	one, err := s.mgr.EnqueueRelease(ctx, DeployRequest{ProjectID: s.project.ID, TriggerType: "rollback", RollbackTargetDeploymentID: first[2].ID})
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, one, "B=success")
	s.expectRunning(t, map[string]string{"A": "v2", "B": "v1", "C": "v2"})
	all, err := s.mgr.RollbackRelease(ctx, first[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, all, "A=success B=success C=success")
	s.expectRunning(t, map[string]string{"A": "v1", "B": "v1", "C": "v1", "panel": ""})
	if s.panel.builds != 2 {
		t.Fatalf("rollback rebuilt the image (%d builds)", s.panel.builds)
	}
}

func TestStagingPushLeavesMainTargetsAlone(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A", "B")
	s.commit("v1")
	runTestGit(t, s.project.GitRepoURL, "checkout", "-B", "staging")
	staging := s.commit("next")

	deps := s.push(t, "staging", staging)
	s.expect(t, deps, "build=success primary=success")
	s.expectRunning(t, map[string]string{"panel": "next", "A": "", "B": ""})
	if s.sites["A"].logins != nil || s.sites["B"].env != nil {
		t.Fatal("a push to staging contacted a main server")
	}
	if _, err := s.mgr.EnqueueRelease(context.Background(), DeployRequest{ProjectID: s.project.ID, TriggerType: "webhook", Branch: "feature"}); !errors.Is(err, ErrNoTargetForBranch) {
		t.Fatalf("push to an unused branch = %v, want ErrNoTargetForBranch", err)
	}
}

func TestFailedBuildIsRetriedFromTheSameCommit(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A", "B")
	ctx := context.Background()
	v1 := s.commit("v1")
	s.panel.buildErr = errors.New("compiler exploded")
	deps := s.push(t, "main", v1)
	s.expect(t, deps, "build=failed A=failed B=failed")
	s.expectRunning(t, map[string]string{"A": "", "B": ""})
	d, _ := db.GetDeploymentByID(ctx, s.db, deps[1].ID)
	if raw, _ := os.ReadFile(d.LogFilePath); !strings.Contains(string(raw), fmt.Sprintf("the build failed (deployment #%d)", deps[0].ID)) {
		t.Fatalf("target log does not point to the build:\n%s", raw)
	}

	s.panel.set(func() { s.panel.buildErr = nil })
	s.commit("v2")
	retry, err := s.mgr.RetryRelease(ctx, deps[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, retry, "build=success A=success B=success")
	s.expectRunning(t, map[string]string{"A": "v1", "B": "v1"})
}

// Retrying an old release must not take a server back once it received a newer one.
func TestRetrySkipsTargetsThatMovedOn(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A", "B")
	ctx := context.Background()
	for _, name := range []string{"A", "B"} {
		s.sites[name].set(func() { s.sites[name].offline = true })
	}
	old := s.push(t, "main", s.commit("v1"))
	s.expect(t, old, "build=success A=failed B=failed")
	for _, name := range []string{"A", "B"} {
		s.sites[name].set(func() { s.sites[name].offline = false })
	}
	s.commit("v2")
	only, err := s.mgr.EnqueueRelease(ctx, DeployRequest{ProjectID: s.project.ID, TriggerType: "manual", TargetIDs: []int64{s.targets["A"]}})
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, only, "build=success A=success")

	retry, err := s.mgr.RetryRelease(ctx, old[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, retry, "B=success")
	s.expectRunning(t, map[string]string{"A": "v2", "B": "v1"})
}

func TestTargetsUpdateInParallelAndInOrder(t *testing.T) {
	names := []string{"A", "B", "C", "D", "E", "F"}
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, names...)
	// Every pull waits until all servers are pulling, which only works if none waits for another.
	var pulling sync.WaitGroup
	pulling.Add(len(names))
	for _, name := range names {
		var once sync.Once
		s.sites[name].onPull = func() { once.Do(func() { pulling.Done(); pulling.Wait() }) }
	}
	v1, v2, v3 := s.commit("v1"), s.commit("v2"), s.commit("v3")
	var last []db.Deployment
	for _, commit := range []string{v1, v2, v3} {
		last = s.push(t, "main", commit)
	}
	s.expect(t, last, "build=success A=success B=success C=success D=success E=success F=success")
	for _, name := range names {
		if running, ups := s.sites[name].state(); running != "v3" || ups != 3 {
			t.Errorf("%s runs %s after %d deployments, want v3 after 3", name, running, ups)
		}
	}
}

// Two targets on one server share the image name, but each must start its own version.
func TestTargetsSharingANodeKeepTheirOwnVersion(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A")
	if _, err := db.CreateTarget(context.Background(), s.db, &db.Target{
		ProjectID: s.project.ID, Name: "Demo", NodeID: 1, Branch: "main", WorkDir: s.project.WorkDir + "-demo", ComposeFile: "docker-compose.yml", ComposeName: "shop-demo",
	}); err != nil {
		t.Fatal(err)
	}
	s.panel.slowTag = 100 * time.Millisecond
	main := s.commit("v1")
	runTestGit(t, s.project.GitRepoURL, "checkout", "-B", "staging")
	staging := s.commit("next")
	first, second := s.push(t, "main", main), s.push(t, "staging", staging)
	s.expect(t, first, "build=success A=success Demo=success")
	s.expect(t, second, "build=success primary=success")
	// Both images exist now, so nothing but the starts takes time and they overlap.
	var rolled []db.Deployment
	for _, release := range []int64{first[0].ReleaseID, second[0].ReleaseID} {
		deps, err := s.mgr.RollbackRelease(context.Background(), release)
		if err != nil {
			t.Fatal(err)
		}
		rolled = append(rolled, deps...)
	}
	s.expect(t, rolled, "A=success Demo=success primary=success")
	s.panel.mu.Lock()
	defer s.panel.mu.Unlock()
	if s.panel.stacks["shop"] != "next" || s.panel.stacks["shop-demo"] != "v1" {
		t.Fatalf("stacks on the shared server run %v", s.panel.stacks)
	}
}

func TestReleaseRefusals(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build"}, "A", "B")
	ctx := context.Background()
	s.commit("v1")
	for name, req := range map[string]DeployRequest{
		"several targets without a registry": {TriggerType: "webhook", Branch: "main"},
		"foreign target":                     {TriggerType: "manual", TargetIDs: []int64{999}},
		"targets on different branches":      {TriggerType: "manual", TargetIDs: []int64{s.targets["A"], 1}},
	} {
		req.ProjectID = s.project.ID
		if _, err := s.mgr.EnqueueRelease(ctx, req); !errors.Is(err, ErrInvalidDeployRequest) {
			t.Errorf("%s: err = %v, want ErrInvalidDeployRequest", name, err)
		}
	}
	if _, total, err := db.ListReleases(ctx, s.db, s.project.ID, 10, 0); err != nil || total != 0 {
		t.Fatalf("refused requests recorded %d releases (err %v)", total, err)
	}
}

func TestReleaseFailsWhenComposeFileIgnoresImage(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A")
	s.sites["A"].compose = []string{"postgres:17", "ghcr.io/org/other:latest"}
	deps := s.push(t, "main", s.commit("v1"))
	s.expect(t, deps, "build=success A=failed")
	if _, ups := s.sites["A"].state(); ups != 0 {
		t.Fatal("the stack was started without the new image")
	}
}

func TestPullModeReachesEveryTargetAndRetries(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "pull"}, "A", "B")
	ctx := context.Background()
	s.sites["B"].offline = true
	deps, err := s.mgr.EnqueueRelease(ctx, DeployRequest{ProjectID: s.project.ID, TriggerType: "manual", Branch: "main", ImageTag: "v7"})
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, deps, "A=success B=failed")
	s.sites["B"].set(func() { s.sites["B"].offline = false })
	retry, err := s.mgr.RetryRelease(ctx, deps[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, retry, "B=success")
	s.expectRunning(t, map[string]string{"A": "IMAGE_TAG=v7", "B": "IMAGE_TAG=v7", "panel": ""})
	if s.panel.builds != 0 {
		t.Fatal("pull mode built an image")
	}
}

// deployTag deploys an image tag to every target on main; an empty tag leaves the choice to the Compose file.
func (s *shop) deployTag(t *testing.T, tag string) []db.Deployment {
	t.Helper()
	deps, err := s.mgr.EnqueueRelease(context.Background(), DeployRequest{ProjectID: s.project.ID, TriggerType: "webhook", Branch: "main", ImageTag: tag})
	if err != nil {
		t.Fatalf("deploy tag %q: %v", tag, err)
	}
	return deps
}

func TestPullRollbackNeedsRecordedTag(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "pull"}, "A", "B")
	ctx := context.Background()
	rollback := func(id int64, tag string) ([]db.Deployment, error) {
		return s.mgr.EnqueueRelease(ctx, DeployRequest{ProjectID: s.project.ID, TriggerType: "rollback", RollbackTargetDeploymentID: id, ImageTag: tag})
	}

	untagged := s.deployTag(t, "")
	s.expect(t, untagged, "A=success B=success")
	v1 := s.deployTag(t, "v1")
	s.expect(t, v1, "A=success B=success")
	s.expect(t, s.deployTag(t, "v2"), "A=success B=success")

	// Older panels recorded the image reference of the project instead of a tag.
	old, err := db.CreateDeployment(ctx, s.db, &db.Deployment{
		ProjectID: s.project.ID, TargetID: s.targets["A"], TriggerType: "webhook", DeployMode: "pull", Status: "success", ImageTag: shopImage + ":latest",
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]int64{"untagged": untagged[0].ID, "old": old.ID} {
		if deps, err := rollback(id, ""); !errors.Is(err, ErrInvalidDeployRequest) || !strings.Contains(err.Error(), "did not record an image tag") {
			t.Errorf("rollback to the %s deployment = %+v, %v; want it refused", name, deps, err)
		}
	}
	if _, err := s.mgr.RollbackRelease(ctx, untagged[0].ReleaseID); !errors.Is(err, ErrInvalidDeployRequest) {
		t.Errorf("rollback to the untagged release = %v, want it refused", err)
	}
	if _, err := rollback(untagged[0].ID, "bad tag"); !errors.Is(err, ErrInvalidDeployRequest) {
		t.Errorf("rollback to an invalid tag = %v, want it refused", err)
	}
	s.expectRunning(t, map[string]string{"A": "IMAGE_TAG=v2", "B": "IMAGE_TAG=v2"})

	back, err := rollback(v1[0].ID, "")
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, back, "A=success")
	s.expectRunning(t, map[string]string{"A": "IMAGE_TAG=v1", "B": "IMAGE_TAG=v2"})
	all, err := s.mgr.RollbackRelease(ctx, v1[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, all, "A=success B=success")
	s.expectRunning(t, map[string]string{"A": "IMAGE_TAG=v1", "B": "IMAGE_TAG=v1"})
	explicit, err := rollback(untagged[0].ID, "v2")
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, explicit, "A=success")
	s.expectRunning(t, map[string]string{"A": "IMAGE_TAG=v2", "B": "IMAGE_TAG=v1"})
}

func TestPullModeFailsWhenComposeFileIgnoresTag(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "pull"}, "A")
	s.sites["A"].compose = []string{"postgres:17", shopImage + ":latest"}
	s.expect(t, s.deployTag(t, "v1"), "A=failed")
	if _, ups := s.sites["A"].state(); ups != 0 {
		t.Fatal("the stack was started without the requested version")
	}
	s.expect(t, s.deployTag(t, ""), "A=success")
}

func TestImageTagIsValidated(t *testing.T) {
	pull, build := newShop(t, db.Project{DeployMode: "pull"}, "A"), newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A")
	for _, tag := range []string{"a b", "-v1", "org/app:v1", "v1\nX=1", strings.Repeat("a", 129)} {
		if _, err := pull.mgr.EnqueueRelease(context.Background(), DeployRequest{ProjectID: pull.project.ID, TriggerType: "webhook", Branch: "main", ImageTag: tag}); !errors.Is(err, ErrInvalidDeployRequest) {
			t.Errorf("tag %q = %v, want it refused", tag, err)
		}
	}
	if _, err := build.mgr.EnqueueRelease(context.Background(), DeployRequest{ProjectID: build.project.ID, TriggerType: "webhook", Branch: "main", ImageTag: "v1"}); !errors.Is(err, ErrInvalidDeployRequest) {
		t.Errorf("image tag in build mode = %v, want it refused", err)
	}
}

// Only the primary target's outcome shows on the project, whose page lists that target's containers.
func TestProjectStatusFollowsPrimaryTarget(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A")
	s.sites["A"].offline = true
	s.expect(t, s.push(t, "main", s.commit("v1")), "build=success A=failed")
	_ = s.mgr.Shutdown(context.Background())
	if p, err := db.GetProjectByID(context.Background(), s.db, s.project.ID); err != nil || p.Status != "idle" {
		t.Fatalf("project status = %q (err %v), want idle", p.Status, err)
	}
}
