package runner

import (
	"context"
	"slices"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
)

// Deployment step names, shown as the pipeline in the UI.
const (
	stepGitSync       = "git_sync"
	stepGitCheckout   = "git_checkout"
	stepRegistryLogin = "registry_login"
	stepLoad          = "load"
	stepRestoreImage  = "restore_image"
	stepCompose       = "compose"
	stepEnv           = "env"
	stepBuild         = "build"
	stepPush          = "push"
	stepPull          = "pull"
	stepSnapshot      = "snapshot"
	stepMigrate       = "migrate"
	stepUp            = "up"
	stepVerify        = "verify"
)

const maxStepErrorLen = 2000

// stepTracker records the progress of one deployment. Recording failures are only logged,
// because progress reporting must never break a deployment.
type stepTracker struct {
	m            *Manager
	deploymentID int64
	names        []string
	current      int // index of the running step, or -1
}

func (m *Manager) newStepTracker(deploymentID int64) *stepTracker {
	return &stepTracker{m: m, deploymentID: deploymentID, current: -1}
}

// record runs a write with its own context, so steps are still closed after the job is canceled.
func (t *stepTracker) record(write func(ctx context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := write(ctx); err != nil && t.m.logger != nil {
		t.m.logger.Warn("record deployment step failed", "deployment_id", t.deploymentID, "error", err)
	}
}

// startSteps completes a plan with the steps that start the project's stack.
func startSteps(project *db.Project, before ...string) []string {
	if project.MigrateCommand != "" {
		before = append(before, stepMigrate)
	}
	return append(before, stepUp, stepVerify)
}

// plan replaces the recorded steps with names, all pending.
func (t *stepTracker) plan(names ...string) {
	t.names, t.current = names, -1
	t.record(func(ctx context.Context) error {
		return db.ReplaceDeploymentSteps(ctx, t.m.db, t.deploymentID, names)
	})
}

// begin completes the running step, if any, and starts name.
func (t *stepTracker) begin(name string) {
	t.close(db.StepSuccess, "")
	pos := slices.Index(t.names, name)
	if pos < 0 {
		return
	}
	t.current = pos
	t.record(func(ctx context.Context) error {
		return db.StartDeploymentStep(ctx, t.m.db, t.deploymentID, pos)
	})
}

// skip marks a step that does not apply to this deployment.
func (t *stepTracker) skip(name string) {
	if pos := slices.Index(t.names, name); pos >= 0 {
		t.record(func(ctx context.Context) error {
			return db.FinishDeploymentStep(ctx, t.m.db, t.deploymentID, pos, db.StepSkipped, "")
		})
	}
}

// warn completes the running step with a problem that does not stop the deployment.
func (t *stepTracker) warn(message string) {
	t.close(db.StepWarning, message)
}

// finish closes the running step with the deployment outcome and skips the steps never reached.
func (t *stepTracker) finish(err error) {
	if err != nil {
		t.close(db.StepFailed, err.Error())
	} else {
		t.close(db.StepSuccess, "")
	}
	t.record(func(ctx context.Context) error {
		return db.SkipPendingDeploymentSteps(ctx, t.m.db, t.deploymentID)
	})
}

func (t *stepTracker) close(status, message string) {
	if t.current < 0 {
		return
	}
	pos := t.current
	t.current = -1
	if r := []rune(message); len(r) > maxStepErrorLen {
		message = string(r[:maxStepErrorLen]) + "…"
	}
	t.record(func(ctx context.Context) error {
		return db.FinishDeploymentStep(ctx, t.m.db, t.deploymentID, pos, status, message)
	})
}
