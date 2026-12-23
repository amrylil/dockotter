package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// BuildSpec describes one image to build from the Compose file of a source checkout.
type BuildSpec struct {
	// Name is the Compose project name, which only labels the build.
	Name        string
	WorkDir     string // disposable checkout
	ComposeFile string
	// Env holds values for variables used in the Compose file, such as build args.
	Env []EnvPair
	// Ref is the tag given to the built image.
	Ref string
}

// BuildImage builds the service whose image is in the same repository as spec.Ref, or the only
// service that has a build section, and tags the result as spec.Ref.
func BuildImage(ctx context.Context, spec BuildSpec, onLine func(line string)) error {
	if err := checkImageArg(spec.Ref); err != nil {
		return err
	}
	// Kept outside WorkDir: "COPY . ." would otherwise ship these values inside the image.
	envDir, err := os.MkdirTemp("", "dockpilot-build-env-*")
	if err != nil {
		return fmt.Errorf("create temp build env folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(envDir) }()
	envFile := filepath.Join(envDir, "build.env")
	if err := os.WriteFile(envFile, []byte(FormatEnvFile(spec.Env)), 0o600); err != nil {
		return fmt.Errorf("write build env file: %w", err)
	}

	// Compose refuses to read a file whose "env_file: .env" is missing, although a build never uses it.
	placeholder, err := os.OpenFile(filepath.Join(spec.WorkDir, ".env"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		_ = placeholder.Close()
	} else if !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("prepare build folder: %w", err)
	}

	compose := ComposeSpec{ProjectSlug: spec.Name, WorkDir: spec.WorkDir, ComposeFile: spec.ComposeFile, EnvFile: envFile}
	service, builtRef, err := findBuildService(ctx, compose, spec.Ref)
	if err != nil {
		return err
	}
	if onLine != nil {
		onLine(fmt.Sprintf("Building service %s", service))
	}
	if err := RunCompose(ctx, compose, onLine, "build", service); err != nil {
		return fmt.Errorf("docker compose build: %w", err)
	}
	if builtRef == spec.Ref {
		return nil
	}
	if err := TagImage(ctx, builtRef, spec.Ref); err != nil {
		return fmt.Errorf("tag image %s -> %s: %w", builtRef, spec.Ref, err)
	}
	return nil
}

func findBuildService(ctx context.Context, spec ComposeSpec, ref string) (service, image string, err error) {
	if err := ValidateComposeWorkspace(spec.WorkDir, spec.ComposeFile); err != nil {
		return "", "", err
	}
	cmd := exec.CommandContext(ctx, "docker", "compose", "-p", spec.ProjectSlug, "-f", spec.ComposeFile,
		"--env-file", spec.EnvFile, "config", "--format", "json")
	cmd.Dir = spec.WorkDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", "", fmt.Errorf("read compose file: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return pickBuildService(stdout.Bytes(), spec.ProjectSlug, ref)
}

// pickBuildService chooses the service to build from the output of "docker compose config".
func pickBuildService(config []byte, projectName, ref string) (service, image string, err error) {
	var parsed struct {
		Services map[string]struct {
			Build json.RawMessage `json:"build"`
			Image string          `json:"image"`
		} `json:"services"`
	}
	if err := json.Unmarshal(config, &parsed); err != nil {
		return "", "", fmt.Errorf("decode compose config: %w", err)
	}
	var buildable []string
	for name, s := range parsed.Services {
		if len(s.Build) > 0 && string(s.Build) != "null" {
			buildable = append(buildable, name)
		}
	}
	slices.Sort(buildable)

	for _, name := range buildable {
		if built := parsed.Services[name].Image; built != "" && SameRepository(built, ref) {
			return name, built, nil
		}
	}
	repository, _ := SplitImageRef(ref)
	switch len(buildable) {
	case 0:
		return "", "", errors.New("the compose file has no service with a build section")
	case 1:
		name := buildable[0]
		if built := parsed.Services[name].Image; built != "" {
			return name, built, nil
		}
		return name, projectName + "-" + name, nil
	default:
		return "", "", fmt.Errorf("services %s all have a build section; set image: %s on the one to deploy", strings.Join(buildable, ", "), repository)
	}
}
