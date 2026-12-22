package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestDeploymentStepsRecoverAndCascade(t *testing.T) {
	ctx := context.Background()
	database, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = database.Close() }()
	if err := Migrate(ctx, database); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if _, err := database.Exec(`INSERT INTO nodes (id, name) VALUES (1, 'local')`); err != nil {
		t.Fatal(err)
	}
	proj, err := CreateProject(ctx, database, &Project{Name: "a", Slug: "a", DeployMode: "pull", WorkDir: "/a", WebhookSecret: "s", NodeID: 1})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	newDep := func() int64 {
		t.Helper()
		dep, err := CreateDeployment(ctx, database, &Deployment{ProjectID: proj.ID, TriggerType: "manual", DeployMode: "pull", Status: "running"})
		if err != nil {
			t.Fatalf("CreateDeployment: %v", err)
		}
		return dep.ID
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	interrupted, old := newDep(), newDep()
	must(ReplaceDeploymentSteps(ctx, database, interrupted, []string{"stale"}))
	must(ReplaceDeploymentSteps(ctx, database, interrupted, []string{"env", "pull", "up"}))
	must(StartDeploymentStep(ctx, database, interrupted, 0))
	must(FinishDeploymentStep(ctx, database, interrupted, 0, StepSuccess, ""))
	must(StartDeploymentStep(ctx, database, interrupted, 1))

	if _, err := RecoverInterruptedDeployments(ctx, database); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	all, err := ListDeploymentSteps(ctx, database, interrupted, old)
	if err != nil {
		t.Fatalf("ListDeploymentSteps: %v", err)
	}
	if _, ok := all[old]; ok {
		t.Fatal("deployment without steps must have no entry")
	}
	got := all[interrupted]
	if len(got) != 3 || got[0].Status != StepSuccess || got[1].Status != StepFailed || got[2].Status != StepSkipped {
		t.Fatalf("unexpected steps after recovery: %+v", got)
	}
	if got[1].Error == "" || got[1].FinishedAt == nil || got[1].FinishedAt.Before(*got[1].StartedAt) {
		t.Fatalf("interrupted step not closed: %+v", got[1])
	}

	must(DeleteProject(ctx, database, proj.ID))
	if all, err = ListDeploymentSteps(ctx, database, interrupted); err != nil || len(all) != 0 {
		t.Fatalf("steps must be deleted with the project: %v %v", all, err)
	}
}
