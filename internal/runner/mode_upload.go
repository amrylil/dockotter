package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
)

func (m *Manager) runUpload(ctx context.Context, project *db.Project, dep *db.Deployment, tarPath string, steps *stepTracker, log *DeploymentLogger) error {
	if strings.TrimSpace(tarPath) == "" {
		return errors.New("tarball path is required")
	}
	defer func() { _ = os.Remove(tarPath) }()

	exec := m.execForNode(project.NodeID)
	steps.plan(stepLoad, stepSnapshot, stepEnv, stepUp)

	steps.begin(stepLoad)
	isGzip, err := isGzipFile(tarPath)
	if err != nil {
		return fmt.Errorf("inspect uploaded tarball: %w", err)
	}
	if isGzip {
		log.Logf("Detected gzip-compressed tarball (%s); loading image via docker load", tarPath)
	} else {
		log.Logf("Detected tar archive (%s); loading image via docker load", tarPath)
	}

	loadedImages, err := exec.LoadImage(ctx, tarPath, log.Log)
	if err != nil {
		return fmt.Errorf("docker load: %w", err)
	}
	if len(loadedImages) == 0 {
		return errors.New("docker load completed but no 'Loaded image:' reference was reported")
	}

	steps.begin(stepSnapshot)
	primaryLoaded := loadedImages[0]
	snapshotTag := snapshotImageTag(project.Slug, dep.ID)
	if err := exec.TagImage(ctx, primaryLoaded, snapshotTag); err != nil {
		return fmt.Errorf("tag snapshot image %s -> %s: %w", primaryLoaded, snapshotTag, err)
	}
	log.Logf("Tagged loaded image %s -> %s", primaryLoaded, snapshotTag)

	targetRef := strings.TrimSpace(project.ImageRef)
	if targetRef != "" && targetRef != primaryLoaded {
		if err := exec.TagImage(ctx, primaryLoaded, targetRef); err != nil {
			return fmt.Errorf("re-tag loaded image %s -> %s: %w", primaryLoaded, targetRef, err)
		}
		log.Logf("Re-tagged loaded image %s -> %s", primaryLoaded, targetRef)
	}

	if err := db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, "", "", snapshotTag); err != nil {
		return fmt.Errorf("record upload image tag: %w", err)
	}

	steps.begin(stepEnv)
	if err := m.prepareEnvFile(ctx, project, nil, log); err != nil {
		return err
	}

	steps.begin(stepUp)
	log.Log("Running docker compose up -d --no-build")
	if err := exec.ComposeUp(ctx, project, true, nil, log.Log); err != nil {
		return fmt.Errorf("docker compose up: %w", err)
	}
	return nil
}

func isGzipFile(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()

	var header [2]byte
	n, err := f.Read(header[:])
	if err != nil || n < 2 {
		return false, err
	}
	return header[0] == 0x1f && header[1] == 0x8b, nil
}
