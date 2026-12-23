package runner

import (
	"context"
	"fmt"
	"strings"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

func (m *Manager) runPull(ctx context.Context, project *db.Project, dep *db.Deployment, imageTag string, steps *stepTracker, log *DeploymentLogger) error {
	exec := m.execForNode(project.NodeID)
	var extraEnv []string
	steps.plan(startSteps(project, stepRegistryLogin, stepEnv, stepPull)...)

	auth, err := m.registryLogin(ctx, exec, project, steps, log)
	if err != nil {
		return err
	}

	overrides := make(map[string]string)
	imageTag = strings.TrimSpace(imageTag)
	if imageTag != "" {
		overrides["IMAGE_TAG"] = imageTag
		extraEnv = append(extraEnv, "IMAGE_TAG="+imageTag)
	}

	steps.begin(stepEnv)
	if err := m.prepareEnvFile(ctx, project, dep, overrides, log); err != nil {
		return err
	}

	steps.begin(stepPull)
	if imageTag != "" {
		if err := checkTagIsUsed(ctx, exec, project, imageTag, log); err != nil {
			return err
		}
	}
	log.Log("Running docker compose pull")
	if err := exec.ComposePull(ctx, project, auth, extraEnv, log.Log); err != nil {
		return fmt.Errorf("docker compose pull: %w", err)
	}

	if imageTag != "" {
		_ = db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, "", "", imageTag)
	}
	return m.upAndVerify(ctx, exec, project, true, extraEnv, steps, log)
}

// checkTagIsUsed fails if the Compose file ignores IMAGE_TAG. Starting the stack anyway would report
// success for a version that is not running.
func checkTagIsUsed(ctx context.Context, exec executor.Executor, project *db.Project, imageTag string, log *DeploymentLogger) error {
	images, err := exec.ListComposeImages(ctx, project)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Compose itself reports a broken file in the next command.
		log.Logf("Warning: cannot check that the Compose file uses IMAGE_TAG: %v", err)
		return nil
	}
	for _, ref := range images {
		if _, tag := docker.SplitImageRef(ref); strings.Contains(tag, imageTag) {
			return nil
		}
	}
	repository, _ := docker.SplitImageRef(project.ImageRef)
	if repository == "" {
		repository = "<image>"
	}
	return fmt.Errorf("%s in %s does not use the requested tag %s; set image: %s:${IMAGE_TAG:-latest} on its service",
		project.ComposeFile, project.WorkDir, imageTag, repository)
}

// registryLogin runs the registry_login step and returns the login to pull with, or nil to pull without one.
func (m *Manager) registryLogin(ctx context.Context, exec executor.Executor, project *db.Project, steps *stepTracker, log *DeploymentLogger) (*docker.RegistryAuth, error) {
	auth, err := m.pullAuth(ctx, project, log)
	if err != nil {
		return nil, err
	}
	if auth == nil {
		steps.skip(stepRegistryLogin)
		return nil, nil
	}
	steps.begin(stepRegistryLogin)
	log.Logf("Logging into registry %s as %s", auth.Host, auth.Username)
	if err := exec.RegistryLogin(ctx, *auth); err != nil {
		// Workers used to ignore the login stored on a project, so it may be stale there
		// while a manual docker login on the worker is what makes the pull work.
		if project.RegistryID > 0 || project.NodeID <= 1 || ctx.Err() != nil {
			return nil, err
		}
		log.Logf("Warning: %v; pulling with the logins already on the node", err)
		steps.warn(err.Error())
		return nil, nil
	}
	return auth, nil
}

// pullAuth returns the login the project's node uses to pull, or nil to pull without one.
func (m *Manager) pullAuth(ctx context.Context, project *db.Project, log *DeploymentLogger) (*docker.RegistryAuth, error) {
	host, user, tokenEnc := project.RegistryURL, project.RegistryUser, project.RegistryPassEnc
	if project.RegistryID > 0 {
		reg, err := db.GetRegistryByID(ctx, m.db, project.RegistryID)
		if err != nil {
			return nil, fmt.Errorf("load registry: %w", err)
		}
		host, user, tokenEnc = reg.Host, reg.PullUser, reg.PullTokenEnc
		if user == "" && project.NodeID <= 1 {
			user, tokenEnc = reg.PushUser, reg.PushTokenEnc
		}
		if user == "" {
			log.Logf("Registry %s has no pull login; the push login is never sent to a worker, so pulling without one", reg.Name)
		}
	}
	if host == "" || user == "" || tokenEnc == "" {
		return nil, nil
	}
	token, err := crypto.Decrypt(tokenEnc, m.cfg.MasterKey)
	if err != nil {
		return nil, fmt.Errorf("decrypt registry password: %w", err)
	}
	return &docker.RegistryAuth{Host: host, Username: user, Password: token}, nil
}
