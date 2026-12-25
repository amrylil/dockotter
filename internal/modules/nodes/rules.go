package nodes

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/version"
)

// cleanName returns the name of a node as it is stored.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", apperr.Invalid("node name is required")
	}
	if len(name) > 64 {
		return "", apperr.Invalid("node name must be 64 characters or fewer")
	}
	return name, nil
}

// cleanBaseDir returns the folder for the apps of a worker as it is stored. The agent gets write
// access to it, so folders of the system are refused. Empty means the folder of the panel.
func cleanBaseDir(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", nil
	}
	// A colon separates the two sides of a Docker mount.
	if !path.IsAbs(dir) || strings.Contains(dir, ":") || strings.ContainsFunc(dir, unicode.IsControl) {
		return "", apperr.Invalid("base_dir must be an absolute path without a colon, such as /var/www")
	}
	dir = path.Clean(dir)
	parts := strings.Split(strings.TrimPrefix(dir, "/"), "/")
	switch parts[0] {
	case "", "bin", "boot", "dev", "etc", "lib", "lib32", "lib64", "proc", "run", "sbin", "sys", "usr":
		return "", errSystemDir
	case "var":
		if len(parts) == 1 || parts[1] == "lib" || parts[1] == "run" {
			return "", errSystemDir
		}
	}
	return dir, nil
}

var errSystemDir = apperr.Invalid("base_dir must not be a folder of the system; use one that holds only apps, such as /var/www")

const agentImage = "ulilamry/dockotter"

// releaseVersionPattern matches published tags such as v2.3.0 and v2.3.0-rc1, but not `git describe` output.
var releaseVersionPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+(-(alpha|beta|rc)[.\d]*)?$`)

// agentImageRef returns the published image matching this panel; unreleased builds use latest.
func agentImageRef(panelVersion string) string {
	if releaseVersionPattern.MatchString(panelVersion) {
		return agentImage + ":" + panelVersion
	}
	return agentImage + ":latest"
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// installCommand returns the docker run command that starts an agent on a worker.
// baseDir is mounted at the same path because Compose bind mounts resolve on the worker host.
func installCommand(panelURL, baseDir, name, token string) string {
	return fmt.Sprintf(
		"docker run -d --name dockpilot-agent --restart unless-stopped -v /var/run/docker.sock:/var/run/docker.sock -v %s %s agent --server=%s --token=%s --name=%s",
		shellQuote(baseDir+":"+baseDir), agentImageRef(version.Version), shellQuote(panelURL), token, shellQuote(name),
	)
}
