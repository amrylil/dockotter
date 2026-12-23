// Package gitrepo updates project workspaces with the git CLI on the host where the process runs.
package gitrepo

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
)

// SyncSpec describes which repository and branch a workspace must be updated to.
type SyncSpec struct {
	WorkDir string `json:"work_dir"`
	RepoURL string `json:"repo_url"`
	Branch  string `json:"branch"`
	// Token is the plaintext Git access token. It must never be logged.
	Token string `json:"token,omitempty"`
}

// SyncResult reports the commit checked out by Sync.
type SyncResult struct {
	CommitHash    string `json:"commit_hash"`
	CommitMessage string `json:"commit_message"`
	// NoSource is true when WorkDir is not a repository and no RepoURL is set, so nothing was fetched.
	NoSource bool `json:"no_source,omitempty"`
}

// Sync clones the repository into WorkDir, or fast-forwards an existing clone to the tip of Branch.
func Sync(ctx context.Context, spec SyncSpec, onLine func(line string)) (*SyncResult, error) {
	if strings.TrimSpace(spec.WorkDir) == "" {
		return nil, errors.New("work_dir is required")
	}
	logf := func(format string, args ...any) {
		if onLine != nil {
			onLine(fmt.Sprintf(format, args...))
		}
	}
	branch := strings.TrimSpace(spec.Branch)
	if branch == "" {
		branch = "main"
	}

	if _, err := os.Stat(filepath.Join(spec.WorkDir, ".git")); os.IsNotExist(err) {
		if strings.TrimSpace(spec.RepoURL) == "" {
			return &SyncResult{NoSource: true}, nil
		}
		if err := os.MkdirAll(filepath.Dir(spec.WorkDir), 0o750); err != nil {
			return nil, fmt.Errorf("create parent directory for work_dir: %w", err)
		}
		logf("Cloning %s (branch %s) into %s", spec.RepoURL, branch, spec.WorkDir)
		if _, err := runGit(ctx, "", spec.Token, onLine, "clone", "--branch", branch, "--single-branch", spec.RepoURL, spec.WorkDir); err != nil {
			return nil, fmt.Errorf("git clone: %w", err)
		}
	} else {
		logf("Updating repository in %s (branch %s)", spec.WorkDir, branch)
		if _, err := runGit(ctx, spec.WorkDir, spec.Token, onLine, "fetch", "origin", branch); err != nil {
			return nil, fmt.Errorf("git fetch: %w", err)
		}
		if _, err := runGit(ctx, spec.WorkDir, spec.Token, onLine, "checkout", branch); err != nil {
			return nil, fmt.Errorf("git checkout %s: %w", branch, err)
		}
		if _, err := runGit(ctx, spec.WorkDir, spec.Token, onLine, "pull", "--ff-only", "origin", branch); err != nil {
			return nil, fmt.Errorf("git pull: %w", err)
		}
	}

	return head(ctx, spec.WorkDir)
}

// Export makes WorkDir hold exactly the files of commit, or of the tip of Branch if commit is empty.
// Anything else in WorkDir is deleted, so it must be a folder owned by the panel.
func Export(ctx context.Context, spec SyncSpec, commit string, onLine func(line string)) (*SyncResult, error) {
	if strings.TrimSpace(spec.WorkDir) == "" || strings.TrimSpace(spec.RepoURL) == "" || strings.TrimSpace(spec.Branch) == "" {
		return nil, errors.New("work_dir, repo_url, and branch are required")
	}
	if strings.HasPrefix(commit, "-") {
		return nil, fmt.Errorf("invalid commit %q", commit)
	}
	if _, err := os.Stat(filepath.Join(spec.WorkDir, ".git")); os.IsNotExist(err) {
		if err := os.MkdirAll(spec.WorkDir, 0o750); err != nil {
			return nil, fmt.Errorf("create build folder: %w", err)
		}
		if _, err := runGit(ctx, spec.WorkDir, "", nil, "init", "--quiet"); err != nil {
			return nil, fmt.Errorf("git init: %w", err)
		}
	}
	if onLine != nil {
		onLine(fmt.Sprintf("Fetching %s (branch %s)", spec.RepoURL, spec.Branch))
	}
	if _, err := runGit(ctx, spec.WorkDir, spec.Token, onLine, "fetch", spec.RepoURL, "refs/heads/"+spec.Branch); err != nil {
		return nil, fmt.Errorf("git fetch: %w", err)
	}
	if commit == "" {
		commit = "FETCH_HEAD"
	}
	if _, err := runGit(ctx, spec.WorkDir, "", nil, "checkout", "--quiet", "--force", "--detach", commit); err != nil {
		return nil, fmt.Errorf("git checkout %s from branch %s: %w", commit, spec.Branch, err)
	}
	if _, err := runGit(ctx, spec.WorkDir, "", nil, "clean", "-ffdxq"); err != nil {
		return nil, fmt.Errorf("git clean: %w", err)
	}
	return head(ctx, spec.WorkDir)
}

func head(ctx context.Context, workDir string) (*SyncResult, error) {
	hash, err := runGit(ctx, workDir, "", nil, "rev-parse", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("read git HEAD hash: %w", err)
	}
	message, _ := runGit(ctx, workDir, "", nil, "log", "-1", "--pretty=%s")
	return &SyncResult{CommitHash: hash, CommitMessage: message}, nil
}

// Checkout switches an existing clone in workDir to commit.
func Checkout(ctx context.Context, workDir, commit string, onLine func(line string)) error {
	if _, err := os.Stat(filepath.Join(workDir, ".git")); err != nil {
		return fmt.Errorf("git repository missing at %s for commit rollback", workDir)
	}
	if _, err := runGit(ctx, workDir, "", onLine, "checkout", commit); err != nil {
		return fmt.Errorf("git checkout %s: %w", commit, err)
	}
	return nil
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
