package version

import "fmt"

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
