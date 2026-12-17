package api

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	slugRegexp    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	nonSlugRegexp = regexp.MustCompile(`[^a-z0-9]+`)
	envKeyRegexp  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonSlugRegexp.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 63 {
		s = strings.TrimRight(s[:63], "-")
	}
	return s
}

func validSlug(slug string) bool {
	return slugRegexp.MatchString(slug)
}

func validDeployMode(mode string) bool {
	switch mode {
	case "build", "pull", "upload":
		return true
	default:
		return false
	}
}

func validLogParserType(parserType string) bool {
	switch parserType {
	case "plain", "laravel", "json":
		return true
	default:
		return false
	}
}

func validEnvKey(key string) bool {
	return envKeyRegexp.MatchString(key)
}

func validateComposeFile(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "docker-compose.yml", nil
	}
	if filepath.IsAbs(trimmed) {
		return "", errors.New("compose_file must be a relative path inside work_dir")
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", errors.New("compose_file cannot escape work_dir")
	}
	return cleaned, nil
}

// validateAllowedPath verifies targetPath is absolute and contained within baseDir
// after resolving symlinks on the deepest existing ancestor directory.
func validateAllowedPath(baseDir, targetPath string) (string, error) {
	trimmedTarget := strings.TrimSpace(targetPath)
	if trimmedTarget == "" {
		return "", errors.New("path is required")
	}
	if !filepath.IsAbs(trimmedTarget) {
		return "", errors.New("path must be absolute")
	}

	cleanedTarget := filepath.Clean(trimmedTarget)

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", fmt.Errorf("resolve allowed base directory: %w", err)
	}
	resolvedBase, err := resolvePathWithSymlinks(filepath.Clean(absBase))
	if err != nil {
		return "", fmt.Errorf("resolve allowed base directory: %w", err)
	}

	resolvedTarget, err := resolvePathWithSymlinks(cleanedTarget)
	if err != nil {
		return "", fmt.Errorf("resolve target path: %w", err)
	}

	rel, err := filepath.Rel(resolvedBase, resolvedTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path %q must be inside %q", cleanedTarget, baseDir)
	}

	return cleanedTarget, nil
}

func resolvePathWithSymlinks(absPath string) (string, error) {
	cur := absPath
	var suffix []string

	for {
		_, err := os.Lstat(cur)
		if err == nil {
			resolved, evalErr := filepath.EvalSymlinks(cur)
			if evalErr != nil {
				return "", evalErr
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(absPath), nil
		}
		suffix = append(suffix, filepath.Base(cur))
		cur = parent
	}
}
