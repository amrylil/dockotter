package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

// stepsOf renders recorded steps as "name=status ..." and checks their timestamps.
func (e *remoteEnv) stepsOf(t *testing.T, dep *db.Deployment) (string, []db.DeploymentStep) {
	t.Helper()
	all, err := db.ListDeploymentSteps(context.Background(), e.db, dep.ID)
	if err != nil {
		t.Fatalf("ListDeploymentSteps: %v", err)
	}
	var parts []string
	for _, s := range all[dep.ID] {
		parts = append(parts, s.Name+"="+s.Status)
		if ran := s.Status != db.StepSkipped; ran != (s.StartedAt != nil && s.FinishedAt != nil) {
			t.Errorf("deployment #%d step %s (%s): unexpected timestamps %v..%v", dep.ID, s.Name, s.Status, s.StartedAt, s.FinishedAt)
		}
	}
	return strings.Join(parts, " "), all[dep.ID]
}

func (e *remoteEnv) expectSteps(t *testing.T, dep *db.Deployment, want string) []db.DeploymentStep {
	t.Helper()
	got, steps := e.stepsOf(t, dep)
	if got != want {
		t.Fatalf("deployment #%d steps:\n got %s\nwant %s", dep.ID, got, want)
	}
	return steps
}

func TestBuildSteps(t *testing.T) {
	env, worker := setupWorker(t)
	origin, commit := newOriginRepo(t)
	proj := env.createProject(t, db.Project{DeployMode: "build", GitRepoURL: origin, GitBranch: "main"})
	commit("v1")

	d1 := env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	env.expectSteps(t, d1, "git_sync=success env=success build=success snapshot=success up=success verify=success")

	rb := DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: d1.ID}
	env.expectSteps(t, env.mustRun(t, rb), "restore_image=success env=success up=success verify=success")

	worker.removeImage(d1.ImageTag)
	env.expectSteps(t, env.mustRun(t, rb), "git_checkout=success env=success build=success up=success verify=success")

	// The build step fails: earlier steps keep their result and later ones are skipped.
	runTestGit(t, origin, "rm", "VERSION")
	runTestGit(t, origin, "commit", "-m", "break build")
	failed, _ := env.run(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	steps := env.expectSteps(t, failed, "git_sync=success env=success build=failed snapshot=skipped up=skipped verify=skipped")
	if failed.Status != "failed" || !strings.Contains(steps[2].Error, "docker compose build") {
		t.Fatalf("status=%s build error=%q", failed.Status, steps[2].Error)
	}
}

func TestBuildStepWarnings(t *testing.T) {
	env, worker := setupWorker(t)
	// image_ref names an image the build does not produce, so no snapshot can be made.
	proj := env.createProject(t, db.Project{DeployMode: "build", ImageRef: "other:latest"})
	if err := os.MkdirAll(worker.path(proj.WorkDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worker.path(proj.WorkDir), "VERSION"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	dep := env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	steps := env.expectSteps(t, dep, "git_sync=warning env=success build=success snapshot=warning up=success verify=success")
	if !strings.Contains(steps[3].Error, "other:latest") {
		t.Fatalf("snapshot warning = %q", steps[3].Error)
	}
}

func TestUploadSteps(t *testing.T) {
	env, worker := setupWorker(t)
	proj := env.createProject(t, db.Project{DeployMode: "upload", ImageRef: workerImage})
	worker.loadNext = "v1"
	tar := filepath.Join(t.TempDir(), "image.tar")
	if err := os.WriteFile(tar, []byte("tar"), 0o600); err != nil {
		t.Fatal(err)
	}
	d1 := env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "upload", TarPath: tar})
	env.expectSteps(t, d1, "load=success snapshot=success env=success up=success verify=success")

	rb := DeployRequest{ProjectID: proj.ID, TriggerType: "rollback", RollbackTargetDeploymentID: d1.ID}
	env.expectSteps(t, env.mustRun(t, rb), "restore_image=success env=success up=success verify=success")

	worker.removeImage(d1.ImageTag)
	failed, _ := env.run(t, rb)
	env.expectSteps(t, failed, "restore_image=failed env=skipped up=skipped verify=skipped")
}

type pullExec struct {
	fakeSyncExecutor
	pullErr error
}

func (p *pullExec) ComposePull(context.Context, *db.Project, *docker.RegistryAuth, []string, func(string)) error {
	return p.pullErr
}

func TestPullSteps(t *testing.T) {
	database, cfg, logger := setupRunnerTestDB(t)
	exec := &pullExec{}
	mgr := NewManager(database, cfg, executor.NewResolver(exec, nil), logger)
	mgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	env := &remoteEnv{db: database, cfg: cfg, mgr: mgr, nodeID: 1}
	proj := env.createProject(t, db.Project{DeployMode: "pull"})
	if err := os.MkdirAll(proj.WorkDir, 0o750); err != nil {
		t.Fatal(err)
	}

	ok := env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual", ImageTag: "v1"})
	env.expectSteps(t, ok, "registry_login=skipped env=success pull=success up=success verify=success")

	exec.pullErr = errors.New(strings.Repeat("é", maxStepErrorLen+1))
	failed, _ := env.run(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual", ImageTag: "v2"})
	steps := env.expectSteps(t, failed, "registry_login=skipped env=success pull=failed up=skipped verify=skipped")
	if n := len([]rune(steps[2].Error)); n != maxStepErrorLen+1 {
		t.Fatalf("step error length = %d, want it truncated", n)
	}
}

// Progress reporting must not break deployments.
func TestDeploymentSucceedsWhenStepsCannotBeRecorded(t *testing.T) {
	env, worker := setupWorker(t)
	origin, commit := newOriginRepo(t)
	commit("v1")
	proj := env.createProject(t, db.Project{DeployMode: "build", GitRepoURL: origin})
	if _, err := env.db.Exec(`DROP TABLE deployment_steps`); err != nil {
		t.Fatal(err)
	}
	env.mustRun(t, DeployRequest{ProjectID: proj.ID, TriggerType: "manual"})
	if worker.runningVersion() != "v1" {
		t.Fatalf("running %q, want v1", worker.runningVersion())
	}
}
