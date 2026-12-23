package runner

import (
	"context"
	"errors"
	"fmt"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

// EnqueueMigration runs the project's migration command on one target, with the version deployed there.
func (m *Manager) EnqueueMigration(ctx context.Context, targetID int64) ([]db.Deployment, error) {
	target, err := db.GetTargetByID(ctx, m.db, targetID)
	if err != nil {
		return nil, err
	}
	project, err := db.GetProjectByID(ctx, m.db, target.ProjectID)
	if err != nil {
		return nil, err
	}
	if project.MigrateCommand == "" {
		return nil, fmt.Errorf("%w: the project has no migration command", ErrInvalidDeployRequest)
	}
	if target.MigrateMode == db.MigrateOff {
		return nil, fmt.Errorf("%w: migrations are turned off for this target", ErrInvalidDeployRequest)
	}
	current, err := db.CurrentDeployment(ctx, m.db, target.ID)
	if errors.Is(err, db.ErrNotFound) {
		return nil, fmt.Errorf("%w: deploy to this target before running its migration", ErrInvalidDeployRequest)
	}
	if err != nil {
		return nil, err
	}

	release := &db.Release{
		ProjectID: project.ID, TriggerType: "manual", Branch: target.Branch,
		CommitHash: current.CommitHash, CommitMessage: current.CommitMessage,
	}
	j := newJob(project, target.ID, release, DeployRequest{ProjectID: project.ID, TriggerType: "manual", ImageTag: current.ImageTag})
	j.dep.Kind = db.KindMigrate
	return m.start(ctx, project, release, []*job{j}, false)
}

// runMigration is the job of a requested migration. The running containers are left alone.
func (m *Manager) runMigration(ctx context.Context, project *db.Project, dep *db.Deployment, steps *stepTracker, log *DeploymentLogger) error {
	if project.MigrateCommand == "" {
		return errors.New("the project no longer has a migration command")
	}
	// Looked up again, because a deployment that was queued earlier may have changed it.
	current, err := db.CurrentDeployment(ctx, m.db, dep.TargetID)
	if err != nil {
		return fmt.Errorf("find the version on this target: %w", err)
	}
	_ = db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, current.CommitHash, current.CommitMessage, current.ImageTag)
	image := ""
	if current.ReleaseID != 0 {
		release, err := db.GetReleaseByID(ctx, m.db, current.ReleaseID)
		if err != nil {
			return fmt.Errorf("load release: %w", err)
		}
		image = release.Image
	}

	exec := m.execForNode(project.NodeID)
	if image == "" {
		steps.plan(stepMigrate)
		return m.migrate(ctx, exec, project, nil, steps, log)
	}
	steps.plan(stepEnv, stepMigrate)
	steps.begin(stepEnv)
	_, tag := docker.SplitImageRef(image)
	if err := m.prepareEnvFile(ctx, project, dep, map[string]string{"IMAGE_TAG": tag}, log); err != nil {
		return err
	}
	names, err := releaseImageNames(ctx, exec, project, image)
	if err != nil {
		return err
	}
	return m.withImage(ctx, exec, project, image, names, log, func() error {
		return m.migrate(ctx, exec, project, nil, steps, log)
	})
}

// migrate runs the migration command with the image that the Compose file points at now.
func (m *Manager) migrate(ctx context.Context, exec executor.Executor, project *db.Project, extraEnv []string, steps *stepTracker, log *DeploymentLogger) error {
	steps.begin(stepMigrate)
	command, err := docker.SplitCommand(project.MigrateCommand)
	if err != nil {
		return fmt.Errorf("migration command: %w", err)
	}
	log.Logf("Migrating the database: docker compose run %s %s", project.MigrateService, project.MigrateCommand)
	if err := exec.ComposeMigrate(ctx, project, project.MigrateService, command, extraEnv, log.Log); err != nil {
		return fmt.Errorf("database migration: %w", err)
	}
	log.Log("Database migration finished")
	return nil
}
