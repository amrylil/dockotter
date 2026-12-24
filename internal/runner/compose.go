package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
)

const maxComposeFileSize = 1 << 20

// readRepoCompose reads the Compose file from a checked out repository. Links that lead out of the
// repository are refused, because the content is sent to other servers.
func readRepoCompose(repoDir, composeFile string) (string, error) {
	root, err := os.OpenRoot(repoDir)
	if err != nil {
		return "", fmt.Errorf("open repository: %w", err)
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(composeFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("the repository has no %s at this commit", composeFile)
	}
	if err != nil {
		return "", fmt.Errorf("read %s from the repository: %w", composeFile, err)
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(io.LimitReader(file, maxComposeFileSize+1))
	if err != nil {
		return "", fmt.Errorf("read %s from the repository: %w", composeFile, err)
	}
	if len(raw) > maxComposeFileSize {
		return "", fmt.Errorf("%s is larger than 1 MiB", composeFile)
	}
	return string(raw), nil
}

// stageCompose puts the Compose file of dep's release on the target, next to the one in use. It
// returns the project with the staged file, or project itself if the server keeps its own file.
func (m *Manager) stageCompose(ctx context.Context, exec executor.Executor, project *db.Project, dep *db.Deployment, steps *stepTracker, log *DeploymentLogger) (*db.Project, error) {
	if !project.ComposeFromGit {
		return project, nil
	}
	steps.begin(stepCompose)
	release, err := db.GetReleaseByID(ctx, m.db, dep.ReleaseID)
	if err != nil {
		return nil, fmt.Errorf("load release: %w", err)
	}
	if release.ComposeEnc == "" {
		const note = "this version was built without its Compose file; using the one on the server"
		log.Log("Warning: " + note)
		steps.warn(note)
		return project, nil
	}
	content, err := crypto.Decrypt(release.ComposeEnc, m.cfg.MasterKey)
	if err != nil {
		return nil, fmt.Errorf("decrypt Compose file: %w", err)
	}
	name, err := exec.StageComposeFile(ctx, project.WorkDir, project.ComposeFile, content)
	if err != nil {
		return nil, fmt.Errorf("send Compose file: %w", err)
	}
	log.Logf("Sent %s from commit %s", project.ComposeFile, shortHash(release.CommitHash))
	staged := *project
	staged.ComposeFile = name
	return &staged, nil
}

// applyCompose makes the staged Compose file the one in use.
func applyCompose(ctx context.Context, exec executor.Executor, project *db.Project, log *DeploymentLogger) error {
	backup, err := exec.ApplyComposeFile(ctx, project.WorkDir, project.ComposeFile)
	if err != nil {
		return err
	}
	if backup != "" {
		log.Logf("Kept the previous %s as %s", project.ComposeFile, backup)
	}
	return nil
}
