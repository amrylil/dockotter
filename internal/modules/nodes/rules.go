package nodes

import (
	"fmt"
	"regexp"
	"strings"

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
