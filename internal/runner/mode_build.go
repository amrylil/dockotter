package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
)

func (m *Manager) runBuild(ctx context.Context, project *db.Project, dep *db.Deployment, steps *stepTracker, log *DeploymentLogger) error {
	exec := m.execForNode(project.NodeID)
	steps.plan(stepGitSync, stepEnv, stepBuild, stepSnapshot, stepUp)

	steps.begin(stepGitSync)
	if err := m.syncWorkspace(ctx, exec, project, dep, steps, log); err != nil {
		return err
	}

	steps.begin(stepEnv)
	if err := m.prepareEnvFile(ctx, project, nil, log); err != nil {
		return err
	}

	steps.begin(stepBuild)
	log.Log("Running docker compose build")
	if err := exec.ComposeBuild(ctx, project, nil, log.Log); err != nil {
		return fmt.Errorf("docker compose build: %w", err)
	}

	// Not fatal: rollback can still rebuild from the recorded commit.
	steps.begin(stepSnapshot)
	if err := m.snapshotBuiltImage(ctx, exec, project, dep, log); err != nil {
		log.Logf("Warning: no rollback snapshot created: %v", err)
		steps.warn(err.Error())
	}

	steps.begin(stepUp)
	log.Log("Running docker compose up -d")
	if err := exec.ComposeUp(ctx, project, false, nil, log.Log); err != nil {
		return fmt.Errorf("docker compose up: %w", err)
	}
	return nil
}

// syncWorkspace brings the project's git workspace on its node to the branch tip and records the commit.
func (m *Manager) syncWorkspace(ctx context.Context, exec executor.Executor, project *db.Project, dep *db.Deployment, steps *stepTracker, log *DeploymentLogger) error {
	var gitToken string
	if project.GitTokenEnc != "" {
		dec, err := crypto.Decrypt(project.GitTokenEnc, m.cfg.MasterKey)
		if err != nil {
			return fmt.Errorf("decrypt git token: %w", err)
		}
		gitToken = dec
	}

	res, err := exec.GitSync(ctx, gitrepo.SyncSpec{
		WorkDir: project.WorkDir,
		RepoURL: strings.TrimSpace(project.GitRepoURL),
		Branch:  project.GitBranch,
		Token:   gitToken,
	}, log.Log)
	if err != nil {
		return err
	}
	if res.NoSource {
		if project.NodeID <= 1 {
			return errors.New("git_repo_url is required when work_dir is not an existing git repository")
		}
		// Workspaces copied to a worker by hand were always buildable; keep them working.
		log.Logf("Warning: %s on node #%d has no git repository and git_repo_url is empty; building the existing files", project.WorkDir, project.NodeID)
		steps.warn("no git repository and git_repo_url is empty; built the existing files")
		return nil
	}

	if err := db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, res.CommitHash, res.CommitMessage, ""); err != nil {
		return fmt.Errorf("record git metadata: %w", err)
	}
	log.Logf("Checked out commit %s (%s)", shortHash(res.CommitHash), res.CommitMessage)
	return nil
}

// snapshotBuiltImage tags the primary image on its node for instant rollback.
func (m *Manager) snapshotBuiltImage(ctx context.Context, exec executor.Executor, project *db.Project, dep *db.Deployment, log *DeploymentLogger) error {
	primaryRef, err := resolvePrimaryComposeImage(ctx, exec, project)
	if err != nil {
		return err
	}
	exists, err := exec.ImageExists(ctx, primaryRef)
	if err != nil {
		return fmt.Errorf("inspect image %s: %w", primaryRef, err)
	}
	if !exists {
		return fmt.Errorf("image %s was not found after the build", primaryRef)
	}
	snapTag := snapshotImageTag(project.Slug, dep.ID)
	if err := exec.TagImage(ctx, primaryRef, snapTag); err != nil {
		return fmt.Errorf("tag image %s -> %s: %w", primaryRef, snapTag, err)
	}
	_ = db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, "", "", snapTag)
	log.Logf("Created rollback snapshot tag %s", snapTag)
	return nil
}

// resolvePrimaryComposeImage returns image_ref, or the first image of the Compose file on the project's node.
func resolvePrimaryComposeImage(ctx context.Context, exec executor.Executor, project *db.Project) (string, error) {
	if ref := strings.TrimSpace(project.ImageRef); ref != "" {
		return ref, nil
	}
	images, err := exec.ListComposeImages(ctx, project)
	if err != nil {
		return "", fmt.Errorf("resolve compose image: %w", err)
	}
	if len(images) == 0 {
		return "", errors.New("resolve compose image: the compose file declares no images")
	}
	return images[0], nil
}

func shortHash(h string) string {
	if len(h) > 8 {
		return h[:8]
	}
	return h
}
