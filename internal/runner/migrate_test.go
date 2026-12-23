package runner

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

// newMigratingShop is a shop whose targets use the given migration modes.
func newMigratingShop(t *testing.T, project db.Project, modes map[string]string) *shop {
	t.Helper()
	project.MigrateService, project.MigrateCommand = "web", `app migrate --note "two words"`
	names := make([]string, 0, len(modes))
	for name := range modes {
		names = append(names, name)
	}
	slices.Sort(names)
	s := newShop(t, project, names...)
	for name, id := range s.targets {
		target, err := db.GetTargetByID(context.Background(), s.db, id)
		if err != nil {
			t.Fatal(err)
		}
		target.MigrateMode = modes[name]
		if _, err := db.UpdateTarget(context.Background(), s.db, target); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *shop) migrate(t *testing.T, target string) []db.Deployment {
	t.Helper()
	deps, err := s.mgr.EnqueueMigration(context.Background(), s.targets[target])
	if err != nil {
		t.Fatalf("migrate %s: %v", target, err)
	}
	return deps
}

func (s *shop) expectMigrated(t *testing.T, target, want string) {
	t.Helper()
	site := s.sites[target]
	site.mu.Lock()
	defer site.mu.Unlock()
	if got := strings.Join(site.migrated, " "); got != want {
		t.Errorf("%s was migrated by %q, want %q", target, got, want)
	}
}

func (s *shop) stepsOf(t *testing.T, id int64) string {
	t.Helper()
	steps, err := db.ListDeploymentSteps(context.Background(), s.db, id)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, st := range steps[id] {
		got = append(got, st.Name+"="+st.Status)
	}
	return strings.Join(got, " ")
}

func TestMigrationModes(t *testing.T) {
	s := newMigratingShop(t, db.Project{DeployMode: "build", RegistryID: 1}, map[string]string{"Auto": "auto", "Manual": "manual", "Off": "off"})
	ctx := context.Background()
	auto := s.sites["Auto"]
	auto.onMigrate = func() {
		if _, ups := auto.state(); ups != 0 {
			t.Error("the new version was started before its migration")
		}
	}
	first := s.push(t, "main", s.commit("v1"))
	s.expect(t, first, "build=success Auto=success Manual=success Off=success")
	auto.set(func() { auto.onMigrate = nil })
	s.expectMigrated(t, "Auto", "v1@Auto")
	s.expectMigrated(t, "Manual", "")
	s.expectMigrated(t, "Off", "")
	if got, want := s.stepsOf(t, first[1].ID), "registry_login=success env=success pull=success migrate=success up=success verify=success"; got != want {
		t.Errorf("automatic steps = %s, want %s", got, want)
	}
	if got := s.stepsOf(t, first[2].ID); strings.Contains(got, "migrate") {
		t.Errorf("manual target planned a migration: %s", got)
	}

	// On request, a target migrates with its own version and keeps its containers.
	asked := s.migrate(t, "Manual")
	s.expect(t, asked, "Manual=success")
	s.expectMigrated(t, "Manual", "v1@Manual")
	if _, ups := s.sites["Manual"].state(); ups != 1 {
		t.Errorf("a requested migration started the stack (%d starts)", ups)
	}
	if got := s.stepsOf(t, asked[0].ID); got != "env=success migrate=success" {
		t.Errorf("requested migration steps = %s", got)
	}
	if d, _ := db.GetDeploymentByID(ctx, s.db, asked[0].ID); d.Kind != db.KindMigrate || d.CommitMessage != "release v1" || d.ReleaseID == first[0].ReleaseID {
		t.Errorf("requested migration = %+v", d)
	}
	if _, err := s.mgr.EnqueueMigration(ctx, s.targets["Off"]); !errors.Is(err, ErrInvalidDeployRequest) {
		t.Errorf("migrating a target with migrations off = %v, want ErrInvalidDeployRequest", err)
	}
	// It ships nothing, so it is not something to roll back to.
	if _, err := s.mgr.RollbackRelease(ctx, asked[0].ReleaseID); !errors.Is(err, ErrInvalidDeployRequest) {
		t.Errorf("rollback to a migration = %v, want ErrInvalidDeployRequest", err)
	}
	if _, err := s.mgr.EnqueueRelease(ctx, DeployRequest{ProjectID: s.project.ID, TriggerType: "rollback", RollbackTargetDeploymentID: asked[0].ID}); !errors.Is(err, ErrInvalidDeployRequest) {
		t.Errorf("rollback to a migration's deployment = %v, want ErrInvalidDeployRequest", err)
	}

	// Rolling back never touches the database.
	s.expect(t, s.push(t, "main", s.commit("v2")), "build=success Auto=success Manual=success Off=success")
	rolled, err := s.mgr.RollbackRelease(ctx, first[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, rolled, "Auto=success Manual=success Off=success")
	s.expectRunning(t, map[string]string{"Auto": "v1", "Manual": "v1", "Off": "v1"})
	s.expectMigrated(t, "Auto", "v1@Auto v2@Auto")
}

func TestFailedMigrationKeepsPreviousVersion(t *testing.T) {
	s := newMigratingShop(t, db.Project{DeployMode: "build", RegistryID: 1}, map[string]string{"A": "auto", "B": "auto"})
	a := s.sites["A"]
	s.expect(t, s.push(t, "main", s.commit("v1")), "build=success A=success B=success")

	a.set(func() { a.migrateErr = errors.New("column exists") })
	second := s.push(t, "main", s.commit("v2"))
	s.expect(t, second, "build=success A=failed B=success")
	s.expectRunning(t, map[string]string{"A": "v1", "B": "v2"})
	if got, want := s.stepsOf(t, second[1].ID), "registry_login=success env=success pull=success migrate=failed up=skipped verify=skipped"; got != want {
		t.Errorf("steps = %s, want %s", got, want)
	}
	if raw, _ := os.ReadFile(second[1].LogFilePath); !strings.Contains(string(raw), "column exists") || !strings.Contains(string(raw), "The new version was not started") {
		t.Errorf("log does not explain the failure:\n%s", raw)
	}

	// A request uses the version that is running, and does not get in the way of a retry.
	a.set(func() { a.migrateErr = nil })
	s.expect(t, s.migrate(t, "A"), "A=success")
	s.expectMigrated(t, "A", "v1@A v2@A v1@A")
	retry, err := s.mgr.RetryRelease(context.Background(), second[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, retry, "A=success")
	s.expectRunning(t, map[string]string{"A": "v2", "B": "v2"})
	s.expectMigrated(t, "A", "v1@A v2@A v1@A v2@A")
	if s.panel.builds != 2 {
		t.Errorf("built %d times, want 2", s.panel.builds)
	}
}

// With manual migrations, a new version may crash until the admin migrates. That needs the new version's
// migrations, although its deployment failed.
func TestRequestedMigrationUsesVersionThatCrashes(t *testing.T) {
	s := newMigratingShop(t, db.Project{DeployMode: "build", RegistryID: 1}, map[string]string{"A": "manual"})
	a := s.sites["A"]
	if _, err := s.mgr.EnqueueMigration(context.Background(), s.targets["A"]); !errors.Is(err, ErrInvalidDeployRequest) {
		t.Fatalf("migration before the first deployment = %v, want ErrInvalidDeployRequest", err)
	}
	s.expect(t, s.push(t, "main", s.commit("v1")), "build=success A=success")
	a.set(func() { a.crashing = true })
	s.expect(t, s.push(t, "main", s.commit("v2")), "build=success A=failed")
	s.expect(t, s.migrate(t, "A"), "A=success")
	s.expectMigrated(t, "A", "v2@A")
}

// A migration waits for the deployment queued before it and then uses that version.
func TestRequestedMigrationWaitsItsTurn(t *testing.T) {
	s := newMigratingShop(t, db.Project{DeployMode: "build", RegistryID: 1}, map[string]string{"A": "manual"})
	s.expect(t, s.push(t, "main", s.commit("v1")), "build=success A=success")
	s.push(t, "main", s.commit("v2"))
	asked := s.migrate(t, "A")
	s.expect(t, asked, "A=success")
	s.expectMigrated(t, "A", "v2@A")
	if d, _ := db.GetDeploymentByID(context.Background(), s.db, asked[0].ID); d.CommitMessage != "release v2" {
		t.Errorf("migration shows %q, want the version it used", d.CommitMessage)
	}
}

func TestMigrationInPullMode(t *testing.T) {
	s := newMigratingShop(t, db.Project{DeployMode: "pull"}, map[string]string{"A": "auto"})
	deps, err := s.mgr.EnqueueRelease(context.Background(), DeployRequest{ProjectID: s.project.ID, TriggerType: "manual", Branch: "main", ImageTag: "v7"})
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, deps, "A=success")
	s.expect(t, s.migrate(t, "A"), "A=success")
	s.expectMigrated(t, "A", "IMAGE_TAG=v7@A IMAGE_TAG=v7@A")
}

// The project's status describes its containers, which a requested migration leaves alone.
func TestRequestedMigrationKeepsProjectStatus(t *testing.T) {
	s := newMigratingShop(t, db.Project{DeployMode: "build", RegistryID: 1}, map[string]string{})
	ctx := context.Background()
	targets, err := db.ListTargets(ctx, s.db, s.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	primary := targets[0]
	primary.MigrateMode = db.MigrateManual
	if _, err := db.UpdateTarget(ctx, s.db, &primary); err != nil {
		t.Fatal(err)
	}
	runTestGit(t, s.project.GitRepoURL, "checkout", "-B", "staging")
	s.expect(t, s.push(t, "staging", s.commit("v1")), "build=success primary=success")
	s.panel.set(func() { s.panel.migrateErr = errors.New("locked") })
	s.targets["primary"] = primary.ID
	s.expect(t, s.migrate(t, "primary"), "primary=failed")
	_ = s.mgr.Shutdown(ctx)
	if p, err := db.GetProjectByID(ctx, s.db, s.project.ID); err != nil || p.Status != "running" {
		t.Fatalf("project status = %q (err %v), want running", p.Status, err)
	}
}
