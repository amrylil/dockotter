// Package files lets the user browse and create folders inside the allowed base directory, to choose
// the work directory of a project.
package files

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/validate"
)

// Service reads and creates folders on the panel's own server.
type Service struct {
	cfg *config.Config
}

// NewService returns a Service.
func NewService(cfg *config.Config) *Service { return &Service{cfg: cfg} }

// Entry is a folder inside a listed folder.
type Entry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	HasCompose  bool   `json:"has_compose"`
	ComposeFile string `json:"compose_file,omitempty"`
}

// Listing is the content of a folder. Exists is false if the base directory was not created yet.
type Listing struct {
	BaseDir     string  `json:"base_dir"`
	CurrentPath string  `json:"current_path"`
	ParentPath  string  `json:"parent_path,omitempty"`
	Exists      bool    `json:"exists"`
	ComposeFile string  `json:"compose_file,omitempty"`
	Entries     []Entry `json:"entries"`
}

// Folder is a new folder.
type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// List returns the folders inside path, or inside the base directory if path is empty.
func (s *Service) List(path string, showHidden bool) (*Listing, error) {
	baseDir, err := s.baseDir()
	if err != nil {
		return nil, err
	}
	current := baseDir
	if path = strings.TrimSpace(path); path != "" {
		current = path
	}
	if current, err = validate.AllowedPath(baseDir, current); err != nil {
		return nil, apperr.Invalid("invalid path: " + err.Error())
	}

	info, err := os.Stat(current)
	switch {
	case os.IsNotExist(err) && current == baseDir:
		return &Listing{BaseDir: baseDir, CurrentPath: current, Entries: []Entry{}}, nil
	case os.IsNotExist(err):
		return nil, apperr.NotFound("directory does not exist")
	case err != nil:
		return nil, apperr.Invalid("unable to access directory")
	case !info.IsDir():
		return nil, apperr.Invalid("path is not a directory")
	}
	found, err := os.ReadDir(current)
	if err != nil {
		return nil, apperr.Forbidden("failed to read directory")
	}

	entries := make([]Entry, 0, len(found))
	for _, item := range found {
		name := item.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(current, name)
		if !isFolder(baseDir, full, item) {
			continue
		}
		compose := composeFileIn(full)
		entries = append(entries, Entry{Name: name, Path: full, HasCompose: compose != "", ComposeFile: compose})
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
		if a == b {
			return entries[i].Name < entries[j].Name
		}
		return a < b
	})

	parent := ""
	if current != baseDir {
		if p, err := validate.AllowedPath(baseDir, filepath.Dir(current)); err == nil {
			parent = p
		}
	}
	return &Listing{
		BaseDir:     baseDir,
		CurrentPath: current,
		ParentPath:  parent,
		Exists:      true,
		ComposeFile: composeFileIn(current),
		Entries:     entries,
	}, nil
}

// Create makes the folder name inside parent, or inside the base directory if parent is empty.
func (s *Service) Create(parent, name string) (*Folder, error) {
	baseDir, err := s.baseDir()
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if err := checkName(name); err != nil {
		return nil, err
	}
	if parent = strings.TrimSpace(parent); parent == "" {
		parent = baseDir
	}
	if parent, err = validate.AllowedPath(baseDir, parent); err != nil {
		return nil, apperr.Invalid("invalid parent_path: " + err.Error())
	}
	path, err := validate.AllowedPath(baseDir, filepath.Join(parent, name))
	if err != nil {
		return nil, apperr.Invalid("invalid folder path: " + err.Error())
	}

	if _, err := os.Stat(path); err == nil {
		return nil, apperr.Conflict("folder already exists")
	}
	if _, err := os.Stat(parent); err != nil {
		if !os.IsNotExist(err) || parent != baseDir {
			return nil, apperr.NotFound("parent directory does not exist")
		}
		if err := os.MkdirAll(baseDir, 0o755); err != nil {
			return nil, apperr.Internal("failed to create base directory", err)
		}
	}
	if err := os.Mkdir(path, 0o755); os.IsExist(err) {
		return nil, apperr.Conflict("folder already exists")
	} else if err != nil {
		return nil, err
	}
	return &Folder{Name: name, Path: path}, nil
}

func (s *Service) baseDir() (string, error) {
	dir, err := filepath.Abs(s.cfg.AllowedBaseDir)
	if err != nil {
		return "", apperr.Internal("failed to resolve base directory", err)
	}
	return dir, nil
}

// isFolder reports whether item, found at path, is a folder. Symlinks count only if they lead to a
// folder inside baseDir.
func isFolder(baseDir, path string, item os.DirEntry) bool {
	if item.Type()&os.ModeSymlink == 0 {
		return item.IsDir()
	}
	if _, err := validate.AllowedPath(baseDir, path); err != nil {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// composeFileIn returns the name of the Compose file in dir, or "" if it has none.
func composeFileIn(dir string) string {
	for _, name := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			return name
		}
	}
	return ""
}
