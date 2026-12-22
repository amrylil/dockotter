package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

func TestWatchContainers(t *testing.T) {
	web := func(state, status string) docker.ContainerInfo {
		return docker.ContainerInfo{ID: "web", Name: "app-web-1", State: state, Status: status}
	}
	up := web("running", "Up 2 minutes")
	restarting := web("restarting", "Restarting (1) 1 second ago")
	oneOff := docker.ContainerInfo{ID: "old", Name: "app-web-run-1a2b", State: "exited", Status: "Exited (1) 3 days ago"}
	always := func(c ...docker.ContainerInfo) func(int) ([]docker.ContainerInfo, error) {
		return func(int) ([]docker.ContainerInfo, error) { return c, nil }
	}

	tests := []struct {
		name    string
		before  []docker.ContainerInfo
		list    func(sample int) ([]docker.ContainerInfo, error) // the window is 10 samples
		warning string
		err     string
	}{
		{name: "running", list: always(up)},
		{name: "finished job", list: always(up, docker.ContainerInfo{ID: "job", Name: "app-migrate-1", State: "exited", Status: "Exited (0) 2 seconds ago"})},
		{name: "no containers", list: always(), err: "no containers"},
		{name: "crashed", list: always(web("exited", "Exited (3) 1 second ago")), err: "app-web-1 exited with code 3"},
		{name: "crash loop", list: always(restarting), err: "app-web-1 keeps restarting"},
		{name: "unhealthy", list: always(web("running", "Up 5 seconds (unhealthy)")), err: "app-web-1 is unhealthy"},
		{name: "never started", list: always(web("created", "Created")), err: "app-web-1 is created"},
		{name: "health check pending", list: always(web("running", "Up 5 seconds (health: starting)")), warning: "health check of container app-web-1"},
		{name: "recovers after one crash", list: func(n int) ([]docker.ContainerInfo, error) {
			if n <= 3 {
				return []docker.ContainerInfo{restarting}, nil
			}
			return []docker.ContainerInfo{up}, nil
		}},
		{name: "recovers late", list: func(n int) ([]docker.ContainerInfo, error) {
			if n == 9 {
				return []docker.ContainerInfo{restarting}, nil
			}
			return []docker.ContainerInfo{up}, nil
		}},
		{name: "crash loop only seen running", list: func(n int) ([]docker.ContainerInfo, error) {
			return []docker.ContainerInfo{web("running", fmt.Sprintf("Up %d seconds", n%4))}, nil
		}, err: "app-web-1 keeps restarting"},
		{name: "old one-off run ignored", before: []docker.ContainerInfo{oneOff}, list: always(up, oneOff)},
		{name: "existing container crashes again", before: []docker.ContainerInfo{web("exited", "Exited (1) 3 days ago")},
			list: always(web("exited", "Exited (1) 2 seconds ago")), err: "app-web-1 exited with code 1"},
		{name: "cannot list", list: func(int) ([]docker.ContainerInfo, error) { return nil, errors.New("node offline") }, warning: "node offline"},
		{name: "one listing fails", list: func(n int) ([]docker.ContainerInfo, error) {
			if n == 2 {
				return nil, errors.New("timeout")
			}
			return []docker.ContainerInfo{up}, nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sample := 0
			warning, err := watchContainers(context.Background(), func(context.Context) ([]docker.ContainerInfo, error) {
				sample++
				return tt.list(sample)
			}, tt.before, 500*time.Millisecond)

			if (err != nil) != (tt.err != "") || (err != nil && !strings.Contains(err.Error(), tt.err)) {
				t.Fatalf("err = %v, want %q", err, tt.err)
			}
			if (warning != "") != (tt.warning != "") || !strings.Contains(warning, tt.warning) {
				t.Fatalf("warning = %q, want %q", warning, tt.warning)
			}
		})
	}
}

func TestDeploymentFailsWhenContainerCrashes(t *testing.T) {
	env, worker := setupWorker(t)
	origin, commit := newOriginRepo(t)
	commit("v1")
	proj := env.createProject(t, db.Project{DeployMode: "build", GitRepoURL: origin})
	worker.crashed = true

	dep, log := env.run(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	env.expectSteps(t, dep, "git_sync=success env=success build=success snapshot=success up=success verify=failed")
	if dep.Status != "failed" || !strings.Contains(log, "app-web-1 exited with code 3") {
		t.Fatalf("status=%s, log:\n%s", dep.Status, log)
	}
}

// Checks the container states and status texts of a real Docker daemon.
func TestVerifyWithDocker(t *testing.T) {
	cli, err := docker.NewClient()
	if err != nil {
		t.Skipf("docker client init failed: %v", err)
	}
	defer func() { _ = cli.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := cli.Ping(ctx); err != nil {
		t.Skipf("docker daemon unavailable: %v", err)
	}
	image, ok := pickLocalCachedImage(ctx, cli)
	if !ok {
		t.Skip("no cached lightweight image found locally")
	}
	database, cfg, logger := setupRunnerTestDB(t)
	exec := executor.NewLocalExecutor(cli, nil)
	mgr := NewManager(database, cfg, exec, logger)
	mgr.SetVerifyWindow(3 * time.Second)

	for name, tt := range map[string]struct{ service, err string }{
		"crash":      {`command: ["sh", "-c", "exit 3"]`, "exited with code 3"},
		"crash-loop": {"command: [\"sh\", \"-c\", \"sleep 0.3; exit 1\"]\n    restart: always", "keeps restarting"},
		"stays-up":   {`command: ["sleep", "60"]`, ""},
		"job":        {`command: ["true"]`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			slug := fmt.Sprintf("dockpilot-test-verify-%s-%d", name, time.Now().UnixNano())
			dir := filepath.Join(cfg.AllowedBaseDir, slug)
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatal(err)
			}
			compose := fmt.Sprintf("services:\n  web:\n    image: %s\n    init: true\n    %s\n", image, tt.service)
			if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte(compose), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = docker.ComposeDown(context.Background(), docker.ComposeSpec{ProjectSlug: slug, WorkDir: dir, ComposeFile: "docker-compose.yml"}, true, nil)
			})
			log, err := NewDeploymentLogger(1, filepath.Join(dir, "deploy.log"), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = log.Close() }()

			proj := &db.Project{Slug: slug, WorkDir: dir, ComposeFile: "docker-compose.yml", NodeID: 1}
			err = mgr.upAndVerify(ctx, exec, proj, true, nil, mgr.newStepTracker(1), log)
			if (err != nil) != (tt.err != "") || (err != nil && !strings.Contains(err.Error(), tt.err)) {
				t.Fatalf("err = %v, want %q", err, tt.err)
			}
		})
	}
}
