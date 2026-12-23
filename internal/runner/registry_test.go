package runner

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
)

func (w *workerExec) RegistryLogin(_ context.Context, auth docker.RegistryAuth) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.logins = append(w.logins, auth)
	return w.loginErr
}

func (w *workerExec) ComposePull(_ context.Context, _ *db.Project, auth *docker.RegistryAuth, extraEnv []string, _ func(string)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pulledWith = auth
	w.pullEnv = extraEnv
	return nil
}

func TestRemotePullUsesPullLoginOnly(t *testing.T) {
	env, worker := setupWorker(t)
	ctx := context.Background()
	enc := func(plain string) string {
		value, err := crypto.Encrypt(plain, env.cfg.MasterKey)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	reg, err := db.CreateRegistry(ctx, env.db, &db.Registry{
		Name: "GHCR", Host: "ghcr.io", PushUser: "ci", PushTokenEnc: enc("push-secret"), PullUser: "reader", PullTokenEnc: enc("pull-secret"),
	})
	if err != nil {
		t.Fatalf("CreateRegistry: %v", err)
	}
	proj := env.createProject(t, db.Project{DeployMode: "pull", ImageRef: "ghcr.io/org/app", RegistryID: reg.ID})
	req := DeployRequest{ProjectID: proj.ID, TriggerType: "manual", ImageTag: "v1"}

	dep, log := env.run(t, req)
	env.expectSteps(t, dep, "registry_login=success env=success pull=success up=success verify=success")
	want := docker.RegistryAuth{Host: "ghcr.io", Username: "reader", Password: "pull-secret"}
	if len(worker.logins) != 1 || worker.logins[0] != want || worker.pulledWith == nil || *worker.pulledWith != want {
		t.Fatalf("worker logged in with %+v and pulled with %+v, want the pull login", worker.logins, worker.pulledWith)
	}
	if strings.Contains(log, "secret") || strings.Contains(strings.Join(worker.pullEnv, " "), "secret") {
		t.Fatalf("token leaked into the log or environment: %v\n%s", worker.pullEnv, log)
	}

	// A refused login, or an agent too old to log in, stops before anything is touched.
	for _, loginErr := range []string{"unauthorized", `unknown rpc method "RegistryLogin"`} {
		worker.loginErr, worker.pulledWith = errors.New(loginErr), nil
		dep, log = env.run(t, req)
		env.expectSteps(t, dep, "registry_login=failed env=skipped pull=skipped up=skipped verify=skipped")
		if worker.pulledWith != nil {
			t.Fatal("pulled after a failed login")
		}
	}
	if !strings.Contains(log, "update the agent") {
		t.Fatalf("outdated agent not explained:\n%s", log)
	}

	// Without a pull login the worker gets no login at all, never the push one.
	worker.loginErr, worker.logins = nil, nil
	reg.PullUser, reg.PullTokenEnc = "", ""
	if _, err := db.UpdateRegistry(ctx, env.db, reg); err != nil {
		t.Fatal(err)
	}
	dep, log = env.run(t, req)
	env.expectSteps(t, dep, "registry_login=skipped env=success pull=success up=success verify=success")
	if len(worker.logins) != 0 || worker.pulledWith != nil || !strings.Contains(log, "no pull login") {
		t.Fatalf("logins %+v, pulled with %+v, log:\n%s", worker.logins, worker.pulledWith, log)
	}
}

// Before registries existed, workers ignored the login stored on a project. A stale one must not break them now.
func TestRemotePullWithProjectLogin(t *testing.T) {
	env, worker := setupWorker(t)
	passEnc, err := crypto.Encrypt("project-secret", env.cfg.MasterKey)
	if err != nil {
		t.Fatal(err)
	}
	proj := env.createProject(t, db.Project{DeployMode: "pull", RegistryURL: "ghcr.io", RegistryUser: "me", RegistryPassEnc: passEnc})
	req := DeployRequest{ProjectID: proj.ID, TriggerType: "manual", ImageTag: "v1"}

	env.mustRun(t, req)
	if worker.pulledWith == nil || worker.pulledWith.Password != "project-secret" {
		t.Fatalf("pulled with %+v, want the project's login", worker.pulledWith)
	}

	worker.loginErr = errors.New("unauthorized")
	dep := env.mustRun(t, req)
	env.expectSteps(t, dep, "registry_login=warning env=success pull=success up=success verify=success")
	if worker.pulledWith != nil {
		t.Fatalf("pulled with a refused login %+v", worker.pulledWith)
	}
}
