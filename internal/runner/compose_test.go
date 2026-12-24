package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

// writeRepoCompose puts a Compose file in the repository; the next commit includes it.
func (s *shop) writeRepoCompose(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(s.project.GitRepoURL, "docker-compose.yml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (s *shop) expectCompose(t *testing.T, want map[string]string) {
	t.Helper()
	for name, content := range want {
		site := s.sites[name]
		site.set(func() {
			if site.files["docker-compose.yml"] != content || site.upFile != content {
				t.Errorf("%s has Compose file %q and runs %q, want %q", name, site.files["docker-compose.yml"], site.upFile, content)
			}
		})
	}
}

func TestComposeFromGitFollowsTheRelease(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1, ComposeFromGit: true, MigrateService: "web", MigrateCommand: `app migrate --note "two words"`}, "A", "B", "C")
	ctx := context.Background()
	target, err := db.GetTargetByID(ctx, s.db, s.targets["A"])
	if err != nil {
		t.Fatal(err)
	}
	target.MigrateMode = db.MigrateAuto
	if _, err := db.UpdateTarget(ctx, s.db, target); err != nil {
		t.Fatal(err)
	}

	s.writeRepoCompose(t, "compose one")
	first := s.push(t, "main", s.commit("v1"))
	s.expect(t, first, "build=success A=success B=success C=success")
	s.expectCompose(t, map[string]string{"A": "compose one", "B": "compose one", "C": "compose one"})
	steps, err := db.ListDeploymentSteps(ctx, s.db, first[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, st := range steps[first[1].ID] {
		names = append(names, st.Name)
	}
	if got := strings.Join(names, " "); got != "registry_login compose env pull migrate up verify" {
		t.Errorf("steps = %s", got)
	}
	var stored string
	if err := s.db.QueryRow(`SELECT compose_enc FROM releases WHERE id = ?`, first[0].ReleaseID).Scan(&stored); err != nil || stored == "" || strings.Contains(stored, "compose one") {
		t.Fatalf("stored Compose file = %q, %v, want it encrypted", stored, err)
	}

	// A server that fails before the new version starts keeps the file its containers were started with.
	s.sites["A"].set(func() { s.sites["A"].migrateErr = errors.New("migration failed") })
	s.sites["C"].set(func() { s.sites["C"].offline = true })
	s.writeRepoCompose(t, "compose two")
	second := s.push(t, "main", s.commit("v2"))
	s.expect(t, second, "build=success A=failed B=success C=failed")
	s.expectCompose(t, map[string]string{"A": "compose one", "B": "compose two", "C": "compose one"})
	if got := s.sites["A"].migratedWith; got != "compose two" {
		t.Errorf("migrated with %q, want the new file", got)
	}

	// A retry ships the file of the release, not the latest one.
	s.sites["A"].set(func() { s.sites["A"].migrateErr = nil })
	s.sites["C"].set(func() { s.sites["C"].offline = false })
	s.writeRepoCompose(t, "compose three")
	s.commit("v3")
	retry, err := s.mgr.RetryRelease(ctx, second[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, retry, "A=success C=success")
	s.expectCompose(t, map[string]string{"A": "compose two", "B": "compose two", "C": "compose two"})

	one, err := s.mgr.EnqueueRelease(ctx, DeployRequest{ProjectID: s.project.ID, TriggerType: "rollback", RollbackTargetDeploymentID: first[2].ID})
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, one, "B=success")
	s.expectCompose(t, map[string]string{"A": "compose two", "B": "compose one", "C": "compose two"})
	all, err := s.mgr.RollbackRelease(ctx, first[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, all, "A=success B=success C=success")
	s.expectCompose(t, map[string]string{"A": "compose one", "B": "compose one", "C": "compose one"})
	// The rollback is a release too, so it can be the target of another one.
	again, err := s.mgr.RollbackRelease(ctx, all[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, again, "A=success B=success C=success")
	s.expectCompose(t, map[string]string{"A": "compose one"})
}

func TestComposeFromGitIsOptional(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1}, "A")
	ctx := context.Background()
	s.writeRepoCompose(t, "from git")
	first := s.push(t, "main", s.commit("v1"))
	s.expect(t, first, "build=success A=success")
	s.expectCompose(t, map[string]string{"A": "own"})

	s.project.ComposeFromGit = true
	if _, err := db.UpdateProject(ctx, s.db, s.project); err != nil {
		t.Fatal(err)
	}
	s.expect(t, s.push(t, "main", s.commit("v2")), "build=success A=success")
	s.expectCompose(t, map[string]string{"A": "from git"})

	// The first release has no Compose file to go back to.
	back, err := s.mgr.RollbackRelease(ctx, first[0].ReleaseID)
	if err != nil {
		t.Fatal(err)
	}
	s.expect(t, back, "A=success")
	s.expectRunning(t, map[string]string{"A": "v1"})
	s.expectCompose(t, map[string]string{"A": "from git"})
	d, _ := db.GetDeploymentByID(ctx, s.db, back[0].ID)
	if raw, _ := os.ReadFile(d.LogFilePath); !strings.Contains(string(raw), "built without its Compose file") {
		t.Fatalf("log does not mention the missing Compose file:\n%s", raw)
	}
}

func TestComposeFromGitNeedsTheFile(t *testing.T) {
	s := newShop(t, db.Project{DeployMode: "build", RegistryID: 1, ComposeFromGit: true}, "A")
	secret := filepath.Join(t.TempDir(), "panel.db")
	if err := os.WriteFile(secret, []byte("panel data"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(s.project.GitRepoURL, "docker-compose.yml")
	cases := []struct {
		name    string
		prepare func() error
		log     string
	}{
		{"missing", func() error { return nil }, "the repository has no docker-compose.yml"},
		{"link out of the repository", func() error { return os.Symlink(secret, link) }, "read docker-compose.yml from the repository"},
		{"too large", func() error {
			return errors.Join(os.Remove(link), os.WriteFile(link, make([]byte, maxComposeFileSize+1), 0o600))
		}, "larger than 1 MiB"},
	}
	for _, c := range cases {
		if err := c.prepare(); err != nil {
			t.Fatal(err)
		}
		deps := s.push(t, "main", s.commit(c.name))
		s.expect(t, deps, "build=failed A=failed")
		d, _ := db.GetDeploymentByID(context.Background(), s.db, deps[0].ID)
		if raw, _ := os.ReadFile(d.LogFilePath); !strings.Contains(string(raw), c.log) || strings.Contains(string(raw), "panel data") {
			t.Errorf("%s: log = %s", c.name, raw)
		}
	}
	if s.panel.builds != 0 || s.sites["A"].env != nil {
		t.Fatalf("built %d times, server env %v, want nothing to happen", s.panel.builds, s.sites["A"].env)
	}
}
