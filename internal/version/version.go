package version

import (
	"fmt"
	"strconv"
	"strings"
)

// Build-time metadata injected via -ldflags.
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// Info represents structured build and version metadata.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
}

// Get returns the current build metadata.
func Get() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		BuildDate: BuildDate,
	}
}

// String returns a human-readable version summary for CLI output.
func String() string {
	return fmt.Sprintf("dockpilot %s (commit %s, built %s)", Version, Commit, BuildDate)
}

// ParseMajor extracts the SemVer major component from strings such as "v2.0.0" or "2.1.3-rc1".
func ParseMajor(v string) (int, bool) {
	trimmed := strings.TrimSpace(v)
	trimmed = strings.TrimPrefix(trimmed, "v")
	trimmed = strings.TrimPrefix(trimmed, "V")
	if trimmed == "" {
		return 0, false
	}

	dotIdx := strings.IndexByte(trimmed, '.')
	if dotIdx <= 0 {
		return 0, false
	}
	major, err := strconv.Atoi(trimmed[:dotIdx])
	if err != nil || major < 0 {
		return 0, false
	}
	return major, true
}

// CompatibleMajor reports whether server and agent versions share the same SemVer major release.
// Non-SemVer builds (such as "dev") remain compatible to simplify local development.
func CompatibleMajor(serverVer, agentVer string) bool {
	serverMajor, okServer := ParseMajor(serverVer)
	agentMajor, okAgent := ParseMajor(agentVer)
	if !okServer || !okAgent {
		return true
	}
	return serverMajor == agentMajor
}
