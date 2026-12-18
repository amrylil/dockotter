package runner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
)

func (m *Manager) runBuild(ctx context.Context, project *db.Project, dep *db.Deployment, log *DeploymentLogger) error {
	exec := m.execForNode(project.NodeID)

	if project.NodeID <= 1 {
		branch := strings.TrimSpace(project.GitBranch)
		if branch == "" {
			branch = "main"
		}

		var gitToken string
		if project.GitTokenEnc != "" {
			dec, err := crypto.Decrypt(project.GitTokenEnc, m.cfg.MasterKey)
			if err != nil {
				return fmt.Errorf("decrypt git token: %w", err)
			}
			gitToken = dec
		}

		gitDir := filepath.Join(project.WorkDir, ".git")
		if _, err := os.Stat(gitDir); os.IsNotExist(err) {
			if strings.TrimSpace(project.GitRepoURL) == "" {
				return errors.New("git_repo_url is required when work_dir is not an existing git repository")
			}
			if err := os.MkdirAll(filepath.Dir(project.WorkDir), 0o750); err != nil {
				return fmt.Errorf("create parent directory for work_dir: %w", err)
			}
			log.Logf("Cloning %s (branch %s) into %s", project.GitRepoURL, branch, project.WorkDir)
			if _, err := runGit(ctx, "", gitToken, log.Log, "clone", "--branch", branch, "--single-branch", project.GitRepoURL, project.WorkDir); err != nil {
				return fmt.Errorf("git clone: %w", err)
			}
		} else {
			log.Logf("Updating repository in %s (branch %s)", project.WorkDir, branch)
			if _, err := runGit(ctx, project.WorkDir, gitToken, log.Log, "fetch", "origin", branch); err != nil {
				return fmt.Errorf("git fetch: %w", err)
			}
			if _, err := runGit(ctx, project.WorkDir, gitToken, log.Log, "checkout", branch); err != nil {
				return fmt.Errorf("git checkout %s: %w", branch, err)
			}
			if _, err := runGit(ctx, project.WorkDir, gitToken, log.Log, "pull", "--ff-only", "origin", branch); err != nil {
				return fmt.Errorf("git pull: %w", err)
			}
		}

		commitHash, err := gitHeadHash(ctx, project.WorkDir)
		if err != nil {
			return err
		}
		commitMsg, _ := gitHeadMessage(ctx, project.WorkDir)
		if err := db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, commitHash, commitMsg, ""); err != nil {
			return fmt.Errorf("record git metadata: %w", err)
		}
		log.Logf("Checked out commit %s (%s)", shortHash(commitHash), commitMsg)
	} else {
		log.Logf("Remote node #%d selected; executing compose build directly on remote workspace %s", project.NodeID, project.WorkDir)
	}

	if err := m.prepareEnvFile(ctx, project, nil, log); err != nil {
		return err
	}

	log.Log("Running docker compose build")
	if err := exec.ComposeBuild(ctx, project, nil, log.Log); err != nil {
		return fmt.Errorf("docker compose build: %w", err)
	}

	// Snapshot primary image locally for instant rollback on the local node.
	if project.NodeID <= 1 {
		if primaryRef := resolvePrimaryComposeImage(ctx, project); primaryRef != "" && docker.ImageExists(ctx, primaryRef) {
			snapTag := snapshotImageTag(project.Slug, dep.ID)
			if tagErr := docker.TagImage(ctx, primaryRef, snapTag); tagErr != nil {
				log.Logf("Warning: could not snapshot image %s -> %s: %v", primaryRef, snapTag, tagErr)
			} else {
				_ = db.UpdateDeploymentMetadata(ctx, m.db, dep.ID, "", "", snapTag)
				log.Logf("Created rollback snapshot tag %s", snapTag)
			}
		}
	}

	log.Log("Running docker compose up -d")
	if err := exec.ComposeUp(ctx, project, false, nil, log.Log); err != nil {
		return fmt.Errorf("docker compose up: %w", err)
	}
	return nil
}

func resolvePrimaryComposeImage(ctx context.Context, project *db.Project) string {
	if strings.TrimSpace(project.ImageRef) != "" {
		return strings.TrimSpace(project.ImageRef)
	}
	composeFile := project.ComposeFile
	if composeFile == "" {
		composeFile = "docker-compose.yml"
	}
	images, err := docker.ListComposeImages(ctx, docker.ComposeSpec{
		ProjectSlug: project.Slug,
		WorkDir:     project.WorkDir,
		ComposeFile: composeFile,
	})
	if err != nil || len(images) == 0 {
		return ""
	}
	return images[0]
}

func runGit(ctx context.Context, dir, token string, onLine func(string), args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}

	env := append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if token != "" {
		askpassFile, err := os.CreateTemp("", "dockpilot-askpass-*.sh")
		if err != nil {
			return "", fmt.Errorf("create askpass script: %w", err)
		}
		askpassPath := askpassFile.Name()
		script := "#!/bin/sh\ncase \"$1\" in\n*Username*) printf '%s\\n' \"oauth2\" ;;\n*) printf '%s\\n' \"$DOCKPILOT_GIT_TOKEN\" ;;\nesac\n"
		if _, err := askpassFile.WriteString(script); err != nil {
			_ = askpassFile.Close()
			_ = os.Remove(askpassPath)
			return "", fmt.Errorf("write askpass script: %w", err)
		}
		_ = askpassFile.Chmod(0o700)
		_ = askpassFile.Close()
		defer func() { _ = os.Remove(askpassPath) }()

		env = append(env, "GIT_ASKPASS="+askpassPath, "DOCKPILOT_GIT_TOKEN="+token)
	}
	cmd.Env = env

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}

	var mu sync.Mutex
	var outBuf bytes.Buffer
	var errTail []string

	readPipe := func(r io.Reader, isErr bool) {
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			mu.Lock()
			if !isErr {
				outBuf.WriteString(line)
				outBuf.WriteByte('\n')
			} else {
				errTail = append(errTail, line)
				if len(errTail) > 20 {
					errTail = errTail[len(errTail)-20:]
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
	go func() { defer wg.Done(); readPipe(stdout, false) }()
	go func() { defer wg.Done(); readPipe(stderr, true) }()
	wg.Wait()

	if err := cmd.Wait(); err != nil {
		mu.Lock()
		tail := strings.Join(errTail, "\n")
		mu.Unlock()
		if tail != "" {
			return outBuf.String(), fmt.Errorf("%w: %s", err, tail)
		}
		return outBuf.String(), err
	}
	return strings.TrimSpace(outBuf.String()), nil
}

func gitHeadHash(ctx context.Context, workDir string) (string, error) {
	out, err := runGit(ctx, workDir, "", nil, "rev-parse", "HEAD")
	if err != nil {
		return "", fmt.Errorf("read git HEAD hash: %w", err)
	}
	return strings.TrimSpace(out), nil
}

func gitHeadMessage(ctx context.Context, workDir string) (string, error) {
	out, err := runGit(ctx, workDir, "", nil, "log", "-1", "--pretty=%s")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func shortHash(h string) string {
	if len(h) > 8 {
		return h[:8]
	}
	return h
}
