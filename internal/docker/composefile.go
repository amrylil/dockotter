package docker

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// composeHeader marks a Compose file that came from Git. The checksum of what follows it shows whether
// someone has changed the file on the server since.
const composeHeader = "# Written by Dockotter from the Git repository, which replaces it at every deployment. sha256:%x\n"

func withComposeHeader(content string) string {
	return fmt.Sprintf(composeHeader, sha256.Sum256([]byte(content))) + content
}

// StageComposeFile writes content next to composeFile in workDir, which is created if needed, and
// returns the new file's name relative to workDir. The current file stays in use until ApplyComposeFile.
func StageComposeFile(workDir, composeFile, content string) (string, error) {
	staged := stagedComposeFile(composeFile)
	path := filepath.Join(workDir, staged)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return "", fmt.Errorf("create folder for the Compose file: %w", err)
	}
	if err := writeFileAtomic(path, withComposeHeader(content)); err != nil {
		return "", fmt.Errorf("write Compose file: %w", err)
	}
	return staged, nil
}

// ApplyComposeFile replaces composeFile with the staged one. A current file that was
// written or changed on the server is copied first, and the name of the copy is returned.
func ApplyComposeFile(workDir, composeFile string) (backup string, err error) {
	path := filepath.Join(workDir, composeFile)
	current, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read current Compose file: %w", err)
	}
	_, content, _ := strings.Cut(string(current), "\n")
	if err == nil && string(current) != withComposeHeader(content) {
		backup = composeFile + ".bak-" + time.Now().Format("20060102-150405")
		if err := writeFileAtomic(filepath.Join(workDir, backup), string(current)); err != nil {
			return "", fmt.Errorf("back up current Compose file: %w", err)
		}
	}
	if err := os.Rename(filepath.Join(workDir, stagedComposeFile(composeFile)), path); err != nil {
		return backup, fmt.Errorf("replace Compose file: %w", err)
	}
	return backup, nil
}

// stagedComposeFile is in the same folder as composeFile, because Compose resolves paths from there.
func stagedComposeFile(composeFile string) string {
	return filepath.Join(filepath.Dir(composeFile), ".dockpilot-next."+filepath.Base(composeFile))
}
