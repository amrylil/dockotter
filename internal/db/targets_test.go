package db

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func mustExec(t *testing.T, database *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := database.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

// An installation from before targets existed must keep every project deployable as it was.
func TestTargetsMigrationKeepsExistingProjects(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)

	mustExec(t, database, `CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at DATETIME DEFAULT CURRENT_TIMESTAMP)`)
	for _, name := range []string{"001_init.sql", "002_domains.sql", "003_deployment_steps.sql"} {
		content, err := fs.ReadFile(migrationFiles, "migrations/"+name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		mustExec(t, database, string(content))
		mustExec(t, database, `INSERT INTO schema_migrations (version) VALUES (?)`, name)
	}
	mustExec(t, database, `INSERT INTO nodes (id, name) VALUES (1, 'local'), (2, 'worker')`)
	// Both projects share a folder on purpose: that was allowed and must not break the upgrade.
	mustExec(t, database, `
		INSERT INTO projects (id, name, slug, deploy_mode, work_dir, compose_file, git_branch, webhook_secret, node_id) VALUES
		(1, 'App', 'app', 'build', '/srv/app', 'deploy/compose.yml', 'staging', 's1', 2),
		(2, 'Bare', 'bare', 'pull', '/srv/app', '', NULL, 's2', NULL)`)
	mustExec(t, database, `INSERT INTO env_vars (project_id, key, value_enc) VALUES (1, 'A', 'enc')`)
	mustExec(t, database, `INSERT INTO deployments (id, project_id, trigger_type, deploy_mode, status) VALUES (7, 1, 'manual', 'build', 'success')`)

	if err := Migrate(ctx, database); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	want := map[int64]Target{
		1: {Name: "primary", NodeID: 2, Branch: "staging", WorkDir: "/srv/app", ComposeFile: "deploy/compose.yml", ComposeName: "app", MigrateMode: MigrateOff, IsPrimary: true},
		2: {Name: "primary", NodeID: 1, Branch: "main", WorkDir: "/srv/app", ComposeFile: "docker-compose.yml", ComposeName: "bare", MigrateMode: MigrateOff, IsPrimary: true},
	}
	for projectID, w := range want {
		targets, err := ListTargets(ctx, database, projectID)
		if err != nil || len(targets) != 1 {
			t.Fatalf("project %d targets = %+v, err %v; want exactly one", projectID, targets, err)
		}
		got := targets[0]
		w.ID, w.ProjectID, w.CreatedAt, w.UpdatedAt = got.ID, projectID, got.CreatedAt, got.UpdatedAt
		if got != w {
			t.Errorf("project %d target:\n got %+v\nwant %+v", projectID, got, w)
		}
		if projectID == 1 {
			dep, err := GetDeploymentByID(ctx, database, 7)
			if err != nil || dep.TargetID != got.ID || dep.ReleaseID != 0 {
				t.Errorf("old deployment = %+v, err %v; want target %d and no release", dep, err, got.ID)
			}
		}
	}
	if vars, err := ListEnvVars(ctx, database, 1); err != nil || len(vars) != 1 {
		t.Errorf("env vars = %v, err %v; want them kept", vars, err)
	}
}

func TestTargetsFollowProjectAndProtectUniqueness(t *testing.T) {
	ctx := context.Background()
	database := openTestDB(t)
	if err := Migrate(ctx, database); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	mustExec(t, database, `INSERT INTO nodes (id, name) VALUES (1, 'local')`)
	worker, err := CreateNode(ctx, database, "pemda-a", "hash", "")
	if err != nil {
		t.Fatalf("CreateNode: %v", err)
	}

	proj, err := CreateProject(ctx, database, &Project{Name: "App", Slug: "app", DeployMode: "build", WorkDir: "/srv/app", GitBranch: "staging", WebhookSecret: "s"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	pemda := Target{ProjectID: proj.ID, Name: "Pemda A", NodeID: worker.ID, Branch: "main", WorkDir: "/srv/app", ComposeFile: "docker-compose.yml", ComposeName: "app"}
	created, err := CreateTarget(ctx, database, &pemda)
	if err != nil {
		t.Fatalf("CreateTarget on another node with the same Compose name: %v", err)
	}

	clash := func(change func(*Target)) error {
		c := pemda
		c.Name, c.ComposeName, c.WorkDir = "Other", "other", "/srv/other"
		change(&c)
		_, err := CreateTarget(ctx, database, &c)
		return err
	}
	for name, tc := range map[string]struct {
		change func(*Target)
		want   error
	}{
		"name":         {func(c *Target) { c.Name = "Pemda A" }, ErrConflict},
		"compose name": {func(c *Target) { c.ComposeName = "app" }, ErrComposeNameInUse},
		"folder":       {func(c *Target) { c.WorkDir = "/srv/app" }, ErrWorkDirInUse},
	} {
		if err := clash(tc.change); !errors.Is(err, tc.want) {
			t.Errorf("duplicate %s: got %v, want %v", name, err, tc.want)
		}
	}

	// The primary target follows the project, and a refused move leaves both unchanged.
	proj.Slug, proj.WorkDir, proj.GitBranch = "app2", "/srv/app2", "develop"
	if _, err := UpdateProject(ctx, database, proj); err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	moved := *proj
	moved.Slug, moved.NodeID = "app", worker.ID
	if _, err := UpdateProject(ctx, database, &moved); !errors.Is(err, ErrComposeNameInUse) {
		t.Fatalf("moving the project onto a used Compose name: got %v", err)
	}
	targets, err := ListTargets(ctx, database, proj.ID)
	if err != nil || len(targets) != 2 {
		t.Fatalf("ListTargets = %+v, err %v", targets, err)
	}
	if p := targets[0]; !p.IsPrimary || p.ComposeName != "app2" || p.WorkDir != "/srv/app2" || p.Branch != "develop" || p.NodeID != 1 {
		t.Errorf("primary target did not follow the project: %+v", p)
	}
	if stored, err := GetProjectByID(ctx, database, proj.ID); err != nil || stored.Slug != "app2" || stored.NodeID != 1 {
		t.Errorf("refused update changed the project: %+v, err %v", stored, err)
	}

	if err := DeleteTarget(ctx, database, targets[0].ID); !errors.Is(err, ErrPrimaryTargetProtected) {
		t.Errorf("deleting the primary target: got %v", err)
	}
	if err := DeleteNode(ctx, database, worker.ID); !errors.Is(err, ErrNodeInUse) {
		t.Errorf("deleting a node used by a target: got %v", err)
	}

	dep, err := CreateDeployment(ctx, database, &Deployment{ProjectID: proj.ID, TriggerType: "manual", DeployMode: "build"})
	if err != nil || dep.TargetID != targets[0].ID || dep.ReleaseID == 0 {
		t.Fatalf("deployment = %+v, err %v; want the primary target and a release", dep, err)
	}

	// Deleting a target removes its overrides but keeps history.
	if err := ReplaceTargetEnvVars(ctx, database, created.ID, []EnvVar{{Key: "A", ValueEnc: "enc"}}); err != nil {
		t.Fatalf("ReplaceTargetEnvVars: %v", err)
	}
	mustExec(t, database, `UPDATE deployments SET target_id = ? WHERE id = ?`, created.ID, dep.ID)
	if err := DeleteTarget(ctx, database, created.ID); err != nil {
		t.Fatalf("DeleteTarget: %v", err)
	}
	if kept, err := GetDeploymentByID(ctx, database, dep.ID); err != nil || kept.TargetID != 0 {
		t.Errorf("deployment after target delete = %+v, err %v", kept, err)
	}
	if err := DeleteNode(ctx, database, worker.ID); err != nil {
		t.Errorf("deleting the freed node: %v", err)
	}

	if err := DeleteProject(ctx, database, proj.ID); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	for _, table := range []string{"targets", "target_env_vars", "releases", "deployments"} {
		var n int
		if err := database.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s has %d rows after deleting the project, err %v", table, n, err)
		}
	}
}
