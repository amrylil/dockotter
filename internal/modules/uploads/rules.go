package uploads

import (
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
)

const maxChunks = 1000

// checkMode refuses projects that are not deployed from uploaded images. what names the refused action.
func checkMode(project *db.Project, what string) error {
	if project.DeployMode != "upload" {
		return apperr.Invalid(what + " requires project deploy_mode=upload")
	}
	return nil
}

// checkInit returns the extension to store a chunked upload with.
func checkInit(in InitInput) (string, error) {
	ext, ok := tarExtension(in.Filename)
	switch {
	case !ok:
		return "", apperr.Invalid("filename must end with .tar or .tar.gz")
	case in.TotalChunks < 1 || in.TotalChunks > maxChunks:
		return "", apperr.Invalid("total_chunks must be between 1 and 1000")
	case in.TotalSize < 0:
		return "", apperr.Invalid("total_size cannot be negative")
	default:
		return ext, nil
	}
}

func tarExtension(filename string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(filename))
	switch {
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return ".tar.gz", true
	case strings.HasSuffix(lower, ".tar"):
		return ".tar", true
	default:
		return "", false
	}
}
