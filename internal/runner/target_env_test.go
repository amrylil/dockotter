package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
)

// The primary target's own values win over the shared ones, and other targets' values never leak in.
func TestDeploymentUsesPrimaryTargetEnv(t *testing.T) {
	database, cfg, logger := setupRunnerTestDB(t)
	ctx := context.Background()
	workDir := filepath.Join(cfg.AllowedBaseDir, "app")
	if err := os.MkdirAll(workDir, 0o750); err != nil {
		t.Fatal(err)
	}
	proj, err := db.CreateProject(ctx, database, &db.Project{
		Name: "App", Slug: "app", DeployMode: "pull", WorkDir: workDir, WebhookSecret: "s", ImageRef: "org/app:v1",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	other, err := db.CreateTarget(ctx, database, &db.Target{
		ProjectID: proj.ID, Name: "Pemda A", NodeID: 1, Branch: "main", WorkDir: workDir + "-a", ComposeFile: "docker-compose.yml", ComposeName: "app-a",
	})
	if err != nil {
		t.Fatalf("CreateTarget: %v", err)
	}
	targets, err := db.ListTargets(ctx, database, proj.ID)
	if err != nil {
		t.Fatalf("ListTargets: %v", err)
	}

	enc := func(kv ...string) (vars []db.EnvVar) {
		for i := 0; i < len(kv); i += 2 {
			value, err := crypto.Encrypt(kv[i+1], cfg.MasterKey)
			if err != nil {
				t.Fatal(err)
			}
			vars = append(vars, db.EnvVar{Key: kv[i], ValueEnc: value})
		}
		return vars
	}
	if err := db.ReplaceEnvVars(ctx, database, proj.ID, enc("REGION", "shared", "MODE", "shared", "DEBUG", "shared")); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceTargetEnvVars(ctx, database, targets[0].ID, enc("REGION", "staging", "DEBUG", "", "IMAGE_TAG", "ignored")); err != nil {
		t.Fatal(err)
	}
	if err := db.ReplaceTargetEnvVars(ctx, database, other.ID, enc("REGION", "pemda-a", "ONLY_A", "x")); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(database, cfg, &fakeSyncExecutor{activeBySlug: map[string]int{}}, logger)
	mgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = mgr.Shutdown(context.Background()) })
	dep, err := mgr.Enqueue(ctx, DeployRequest{ProjectID: proj.ID, TriggerType: "manual", ImageTag: "v2"})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if got := waitForDeployment(t, database, dep.ID, 5*time.Second); got.Status != "success" || got.TargetID != targets[0].ID {
		t.Fatalf("deployment = %+v, want success on the primary target", got)
	}

	content, err := os.ReadFile(filepath.Join(workDir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		if key, value, ok := strings.Cut(line, "="); ok && !strings.HasPrefix(line, "#") {
			got[key] = strings.Trim(value, `"`)
		}
	}
	want := map[string]string{"REGION": "staging", "MODE": "shared", "DEBUG": "", "IMAGE_TAG": "v2"}
	if len(got) != len(want) {
		t.Fatalf(".env = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
}
