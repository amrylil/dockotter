package docker

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

// ComposeSpec configures a docker compose CLI invocation for a project.
type ComposeSpec struct {
	ProjectSlug string
	WorkDir     string
	ComposeFile string
	ExtraEnv    []string
	// EnvFile replaces the .env of WorkDir for variables used in the Compose file.
	EnvFile string
	// Quiet hides Compose's own progress lines, so an error shows what the container printed.
	Quiet bool
}

// ValidateComposeWorkspace checks that workDir exists and composeFile resolves to a file inside it.
func ValidateComposeWorkspace(workDir, composeFile string) error {
	if strings.TrimSpace(workDir) == "" {
		return errors.New("project work_dir is empty")
	}
	dirInfo, err := os.Stat(workDir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("work_dir %q does not exist", workDir)
		}
		return fmt.Errorf("stat work_dir %q: %w", workDir, err)
	}
	if !dirInfo.IsDir() {
		return fmt.Errorf("work_dir %q is not a directory", workDir)
	}

	cf := strings.TrimSpace(composeFile)
	if cf == "" {
		cf = "docker-compose.yml"
	}
	composePath := filepath.Join(workDir, cf)
	fileInfo, err := os.Stat(composePath)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("compose file %q not found in %q", cf, workDir)
		}
		return fmt.Errorf("stat compose file %q: %w", composePath, err)
	}
	if fileInfo.IsDir() {
		return fmt.Errorf("compose file %q is a directory", composePath)
	}
	return nil
}

// RunCompose executes `docker compose -p <slug> -f <compose_file> <args...>` inside spec.WorkDir
// and streams stdout/stderr lines concurrently to onLine.
func RunCompose(ctx context.Context, spec ComposeSpec, onLine func(line string), args ...string) error {
	if strings.TrimSpace(spec.ProjectSlug) == "" {
		return errors.New("project_slug is required")
	}
	composeFile := strings.TrimSpace(spec.ComposeFile)
	if composeFile == "" {
		composeFile = "docker-compose.yml"
	}
	if err := ValidateComposeWorkspace(spec.WorkDir, composeFile); err != nil {
		return err
	}

	fullArgs := []string{"compose", "-p", spec.ProjectSlug, "-f", composeFile}
	if spec.EnvFile != "" {
		fullArgs = append(fullArgs, "--env-file", spec.EnvFile)
	}
	if spec.Quiet {
		fullArgs = append(fullArgs, "--progress", "quiet")
	}
	cmd := exec.CommandContext(ctx, "docker", append(fullArgs, args...)...)
	cmd.Dir = spec.WorkDir
	if len(spec.ExtraEnv) > 0 {
		cmd.Env = append(os.Environ(), spec.ExtraEnv...)
	}

	return runStreamingCommand(cmd, onLine)
}

// ComposeBuild runs `docker compose build`.
func ComposeBuild(ctx context.Context, spec ComposeSpec, onLine func(line string)) error {
	return RunCompose(ctx, spec, onLine, "build")
}

// ComposePull runs `docker compose pull`.
func ComposePull(ctx context.Context, spec ComposeSpec, onLine func(line string)) error {
	return RunCompose(ctx, spec, onLine, "pull")
}

// ComposeUp runs `docker compose up -d --remove-orphans` (plus `--no-build` if noBuild is true).
func ComposeUp(ctx context.Context, spec ComposeSpec, noBuild bool, onLine func(line string)) error {
	args := []string{"up", "-d", "--remove-orphans"}
	if noBuild {
		args = append(args, "--no-build")
	}
	return RunCompose(ctx, spec, onLine, args...)
}

// ComposeDown runs `docker compose down --remove-orphans` (and optionally `-v` to remove volumes).
func ComposeDown(ctx context.Context, spec ComposeSpec, removeVolumes bool, onLine func(line string)) error {
	args := []string{"down", "--remove-orphans"}
	if removeVolumes {
		args = append(args, "-v")
	}
	return RunCompose(ctx, spec, onLine, args...)
}

// LoadImage executes `docker load -i <tarPath>`, streams output lines, and returns parsed loaded image references.
func LoadImage(ctx context.Context, tarPath string, onLine func(line string)) ([]string, error) {
	if strings.TrimSpace(tarPath) == "" {
		return nil, errors.New("tarPath is required")
	}

	var mu sync.Mutex
	var loaded []string
	wrapped := func(line string) {
		if ref, ok := strings.CutPrefix(line, "Loaded image: "); ok {
			ref = strings.TrimSpace(ref)
			if ref != "" {
				mu.Lock()
				loaded = append(loaded, ref)
				mu.Unlock()
			}
		}
		if onLine != nil {
			onLine(line)
		}
	}

	cmd := exec.CommandContext(ctx, "docker", "load", "-i", tarPath)
	if err := runStreamingCommand(cmd, wrapped); err != nil {
		return nil, err
	}
	return loaded, nil
}

func runStreamingCommand(cmd *exec.Cmd, onLine func(line string)) error {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("attach stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("attach stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start command: %w", err)
	}

	var mu sync.Mutex
	var stderrTail []string
	const maxStderrTail = 20

	readStream := func(r io.Reader, isErr bool) {
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			mu.Lock()
			if isErr {
				stderrTail = append(stderrTail, line)
				if len(stderrTail) > maxStderrTail {
					stderrTail = stderrTail[len(stderrTail)-maxStderrTail:]
				}
			}
			if onLine != nil {
				onLine(line)
			}
			mu.Unlock()
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		readStream(stdout, false)
	}()
	go func() {
		defer wg.Done()
		readStream(stderr, true)
	}()

	// Wait for pipes to drain before calling cmd.Wait to prevent pipe race/deadlock.
	wg.Wait()
	if err := cmd.Wait(); err != nil {
		mu.Lock()
		tail := strings.TrimSpace(strings.Join(stderrTail, "\n"))
		mu.Unlock()
		if tail != "" {
			return fmt.Errorf("%w: %s", err, tail)
		}
		return err
	}
	return nil
}
