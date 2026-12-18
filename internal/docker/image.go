package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// TagImage creates a targetRef tag pointing to sourceRef.
func TagImage(ctx context.Context, sourceRef, targetRef string) error {
	if strings.TrimSpace(sourceRef) == "" || strings.TrimSpace(targetRef) == "" {
		return errors.New("sourceRef and targetRef are required")
	}
	cmd := exec.CommandContext(ctx, "docker", "tag", sourceRef, targetRef)
	return runStreamingCommand(cmd, nil)
}

// RemoveImage removes a local Docker image tag (best-effort cleanup).
func RemoveImage(ctx context.Context, ref string) error {
	if strings.TrimSpace(ref) == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, "docker", "image", "rm", "-f", ref)
	return runStreamingCommand(cmd, nil)
}

// ImageExists reports whether a local Docker image ref exists.
func ImageExists(ctx context.Context, ref string) bool {
	if strings.TrimSpace(ref) == "" {
		return false
	}
	cmd := exec.CommandContext(ctx, "docker", "image", "inspect", ref)
	return cmd.Run() == nil
}

// ListComposeImages resolves the image references declared in a project's Compose file.
func ListComposeImages(ctx context.Context, spec ComposeSpec) ([]string, error) {
	if strings.TrimSpace(spec.ProjectSlug) == "" {
		return nil, errors.New("project_slug is required")
	}
	composeFile := strings.TrimSpace(spec.ComposeFile)
	if composeFile == "" {
		composeFile = "docker-compose.yml"
	}
	if err := ValidateComposeWorkspace(spec.WorkDir, composeFile); err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, "docker", "compose", "-p", spec.ProjectSlug, "-f", composeFile, "config", "--images")
	cmd.Dir = spec.WorkDir
	if len(spec.ExtraEnv) > 0 {
		cmd.Env = append(os.Environ(), spec.ExtraEnv...)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return nil, fmt.Errorf("compose config --images: %w: %s", err, errMsg)
		}
		return nil, fmt.Errorf("compose config --images: %w", err)
	}

	var images []string
	for _, line := range strings.Split(stdout.String(), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			images = append(images, trimmed)
		}
	}
	return images, nil
}

// DockerLogin authenticates against a registry using an isolated DOCKER_CONFIG directory and --password-stdin.
func DockerLogin(ctx context.Context, dockerConfigDir, registryURL, username, password string) error {
	if strings.TrimSpace(dockerConfigDir) == "" {
		return errors.New("dockerConfigDir is required")
	}
	if strings.TrimSpace(registryURL) == "" || strings.TrimSpace(username) == "" {
		return errors.New("registryURL and username are required")
	}

	args := []string{"login", registryURL, "-u", username, "--password-stdin"}
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = append(os.Environ(), "DOCKER_CONFIG="+dockerConfigDir)
	cmd.Stdin = strings.NewReader(password)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return fmt.Errorf("docker login %s: %w: %s", registryURL, err, errMsg)
		}
		return fmt.Errorf("docker login %s: %w", registryURL, err)
	}
	return nil
}
