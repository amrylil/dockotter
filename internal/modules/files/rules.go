package files

import (
	"path/filepath"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
)

// checkName refuses folder names that are empty, too long, or a path.
func checkName(name string) error {
	switch {
	case name == "":
		return apperr.Invalid("folder name is required")
	case len(name) > 128:
		return apperr.Invalid("folder name is too long (max 128 characters)")
	case name == "." || name == "..":
		return apperr.Invalid("invalid folder name")
	case strings.ContainsAny(name, "/\\\x00"):
		return apperr.Invalid("folder name cannot contain path separators")
	case filepath.Base(name) != name:
		return apperr.Invalid("invalid folder name")
	default:
		return nil
	}
}
