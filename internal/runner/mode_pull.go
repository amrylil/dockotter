package runner

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
)

func (m *Manager) runPull(ctx context.Context, project *db.Project, dep *db.Deployment, imageTag string, steps *stepTracker, log *DeploymentLogger) error {
	exec := m.execForNode(project.NodeID)
	var extraEnv []string
	steps.plan(stepRegistryLogin, stepEnv, stepPull, stepUp)

	if project.NodeID <= 1 && project.RegistryURL != "" && project.RegistryUser != "" && project.RegistryPassEnc != "" {
		steps.begin(stepRegistryLogin)
		regPass, err := crypto.Decrypt(project.RegistryPassEnc, m.cfg.MasterKey)
		if err != nil {
			return fmt.Errorf("decrypt registry password: %w", err)
		}
		tmpDockerCfg, err := os.MkdirTemp("", "dockpilot-docker-cfg-*")
		if err != nil {
			return fmt.Errorf("create temp DOCKER_CONFIG: %w", err)
		}
		defer func() { _ = os.RemoveAll(tmpDockerCfg) }()

		log.Logf("Logging into registry %s as %s", project.RegistryURL, project.RegistryUser)
		if err := docker.DockerLogin(ctx, tmpDockerCfg, project.RegistryURL, project.RegistryUser, regPass); err != nil {
			return err
		}
		extraEnv = append(extraEnv, "DOCKER_CONFIG="+tmpDockerCfg)
	} else {
		steps.skip(stepRegistryLogin)
	}

	overrides := make(map[string]string)
	resolvedTag := strings.TrimSpace(imageTag)
	if resolvedTag != "" {
		overrides["IMAGE_TAG"] = resolvedTag
		extraEnv = append(extraEnv, "IMAGE_TAG="+resolvedTag)
	} else {
		resolvedTag = strings.TrimSpace(project.ImageRef)
	}

	steps.begin(stepEnv)
	if err := m.prepareEnvFile(ctx, project, overrides, log); err != nil {
		return err
	}

	steps.begin(stepPull)
	log.Log("Running docker compose pull")
	if err := exec.ComposePull(ctx, project, extraEnv, log.Log); err != nil {
		return fmt.Errorf("docker compose pull: %w", err)
	}

	steps.begin(stepUp)
	log.Log("Running docker compose up -d")
	if err := exec.ComposeUp(ctx, project, true, extraEnv, log.Log); err != nil {
		return fmt.Errorf("docker compose up: %w", err)
	}

	if resolvedTag != "" {
		_ = db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, "", "", resolvedTag)
	}
	return nil
}
