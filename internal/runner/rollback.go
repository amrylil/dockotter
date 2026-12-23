package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
)

func (m *Manager) runRollback(ctx context.Context, project *db.Project, dep *db.Deployment, req DeployRequest, steps *stepTracker, log *DeploymentLogger) error {
	targetTag := strings.TrimSpace(req.ImageTag)
	targetCommit := ""
	commitMsg := "Rollback"

	if req.RollbackTargetDeploymentID > 0 {
		targetDep, err := db.GetDeploymentByID(ctx, m.db, req.RollbackTargetDeploymentID)
		if err != nil {
			return fmt.Errorf("load rollback target deployment #%d: %w", req.RollbackTargetDeploymentID, err)
		}
		if targetDep.ProjectID != project.ID {
			return fmt.Errorf("deployment #%d does not belong to project %s", targetDep.ID, project.Slug)
		}
		if targetDep.Status != "success" {
			return fmt.Errorf("cannot rollback to deployment #%d with status %q", targetDep.ID, targetDep.Status)
		}
		if targetTag == "" {
			targetTag = strings.TrimSpace(targetDep.ImageTag)
		}
		targetCommit = strings.TrimSpace(targetDep.CommitHash)
		commitMsg = fmt.Sprintf("Rollback to deployment #%d", targetDep.ID)
	} else if targetTag != "" {
		commitMsg = fmt.Sprintf("Rollback to image tag %s", targetTag)
	}

	_ = db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, targetCommit, commitMsg, targetTag)
	log.Logf("%s (mode=%s, target_tag=%q, target_commit=%q)", commitMsg, project.DeployMode, targetTag, shortHash(targetCommit))

	exec := m.execForNode(project.NodeID)

	switch project.DeployMode {
	case "pull":
		if !db.ValidImageTag(targetTag) {
			return fmt.Errorf("rollback in pull mode requires an image tag, not %q", targetTag)
		}
		return m.runPull(ctx, project, dep, targetTag, steps, log)

	case "upload":
		steps.plan(stepRestoreImage, stepEnv, stepUp, stepVerify)
		steps.begin(stepRestoreImage)
		if targetTag == "" {
			return errors.New("rollback in upload mode requires target snapshot image_tag")
		}
		// Remote deployments made before snapshots existed recorded a mutable tag that a later
		// upload may have overwritten, so restoring it could silently keep the current version.
		if project.NodeID > 1 && strings.TrimSpace(req.ImageTag) == "" && !isSnapshotImageTag(targetTag) {
			return fmt.Errorf("deployment #%d has no snapshot on node #%d (recorded image %q); upload that version again, or roll back with an explicit image_tag",
				req.RollbackTargetDeploymentID, project.NodeID, targetTag)
		}
		exists, err := exec.ImageExists(ctx, targetTag)
		if err != nil {
			return fmt.Errorf("inspect rollback image %q: %w", targetTag, err)
		}
		if !exists {
			return fmt.Errorf("rollback image %q no longer exists on the project's node", targetTag)
		}
		activeRef, err := resolvePrimaryComposeImage(ctx, exec, project)
		if err != nil {
			return err
		}
		if err := restoreImage(ctx, exec, targetTag, activeRef, log); err != nil {
			return err
		}
		steps.begin(stepEnv)
		if err := m.prepareEnvFile(ctx, project, dep, nil, log); err != nil {
			return err
		}
		return m.upAndVerify(ctx, exec, project, true, nil, steps, log)

	case "build":
		steps.plan(stepRestoreImage, stepEnv, stepUp, stepVerify)
		steps.begin(stepRestoreImage)
		if targetTag != "" {
			exists, err := exec.ImageExists(ctx, targetTag)
			if err != nil {
				return fmt.Errorf("inspect rollback image %q: %w", targetTag, err)
			}
			activeRef := ""
			if exists {
				// The current Compose file may be the broken part, so fall back to the commit.
				if activeRef, err = resolvePrimaryComposeImage(ctx, exec, project); err != nil {
					log.Logf("Warning: cannot use snapshot %s: %v", targetTag, err)
				}
			}
			if activeRef != "" {
				if err := restoreImage(ctx, exec, targetTag, activeRef, log); err != nil {
					return err
				}
				steps.begin(stepEnv)
				if err := m.prepareEnvFile(ctx, project, dep, nil, log); err != nil {
					return err
				}
				return m.upAndVerify(ctx, exec, project, true, nil, steps, log)
			}
		}

		if targetCommit == "" {
			return errors.New("no snapshot image or commit_hash available for build rollback")
		}
		log.Logf("No usable snapshot; checking out commit %s and rebuilding", shortHash(targetCommit))
		steps.plan(stepGitCheckout, stepEnv, stepBuild, stepUp, stepVerify)
		steps.begin(stepGitCheckout)
		if err := exec.GitCheckout(ctx, project.WorkDir, targetCommit, log.Log); err != nil {
			return err
		}
		steps.begin(stepEnv)
		if err := m.prepareEnvFile(ctx, project, dep, nil, log); err != nil {
			return err
		}
		steps.begin(stepBuild)
		if err := exec.ComposeBuild(ctx, project, nil, log.Log); err != nil {
			return fmt.Errorf("docker compose build: %w", err)
		}
		return m.upAndVerify(ctx, exec, project, false, nil, steps, log)

	default:
		return fmt.Errorf("unsupported deploy_mode %q", project.DeployMode)
	}
}

// restoreImage points activeRef, the image the Compose file runs, back at targetTag.
func restoreImage(ctx context.Context, exec executor.Executor, targetTag, activeRef string, log *DeploymentLogger) error {
	if activeRef == targetTag {
		return nil
	}
	if err := exec.TagImage(ctx, targetTag, activeRef); err != nil {
		return fmt.Errorf("re-tag rollback image %s -> %s: %w", targetTag, activeRef, err)
	}
	log.Logf("Re-tagged %s -> %s", targetTag, activeRef)
	return nil
}
