package api

import (
	"errors"
	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/validate"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var composeCandidates = []string{
	"docker-compose.yml",
	"docker-compose.yaml",
	"compose.yml",
	"compose.yaml",
}

type dirEntryResponse struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	HasCompose  bool   `json:"has_compose"`
	ComposeFile string `json:"compose_file,omitempty"`
}

type listDirsResponse struct {
	BaseDir     string             `json:"base_dir"`
	CurrentPath string             `json:"current_path"`
	ParentPath  string             `json:"parent_path,omitempty"`
	Exists      bool               `json:"exists"`
	ComposeFile string             `json:"compose_file,omitempty"`
	Entries     []dirEntryResponse `json:"entries"`
}

type createDirRequest struct {
	ParentPath string `json:"parent_path"`
	Name       string `json:"name"`
}

type createDirResponse struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func detectComposeFile(dir string) string {
	for _, name := range composeCandidates {
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && !info.IsDir() {
			return name
		}
	}
	return ""
}

func (s *Server) cleanBaseDir() (string, error) {
	absBase, err := filepath.Abs(s.cfg.AllowedBaseDir)
	if err != nil {
		return "", err
	}
	return filepath.Clean(absBase), nil
}

func (s *Server) handleListDirs(w http.ResponseWriter, r *http.Request) {
	baseDir, err := s.cleanBaseDir()
	if err != nil {
		s.fail(w, r, err, "failed to resolve base directory")
		return
	}

	reqPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if reqPath == "" {
		reqPath = baseDir
	}

	currentPath, err := validate.AllowedPath(baseDir, reqPath)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid path: "+err.Error())
		return
	}

	showHidden := r.URL.Query().Get("show_hidden") == "true" || r.URL.Query().Get("show_hidden") == "1"

	info, err := os.Stat(currentPath)
	if err != nil {
		if os.IsNotExist(err) {
			if currentPath == baseDir {
				httpx.WriteJSON(w, http.StatusOK, listDirsResponse{
					BaseDir:     baseDir,
					CurrentPath: currentPath,
					Exists:      false,
					Entries:     []dirEntryResponse{},
				})
				return
			}
			httpx.WriteError(w, http.StatusNotFound, "directory does not exist")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "unable to access directory")
		return
	}
	if !info.IsDir() {
		httpx.WriteError(w, http.StatusBadRequest, "path is not a directory")
		return
	}

	rawEntries, err := os.ReadDir(currentPath)
	if err != nil {
		httpx.WriteError(w, http.StatusForbidden, "failed to read directory")
		return
	}

	entries := make([]dirEntryResponse, 0, len(rawEntries))
	for _, entry := range rawEntries {
		name := entry.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}

		fullPath := filepath.Join(currentPath, name)
		isDir := entry.IsDir()
		if entry.Type()&os.ModeSymlink != 0 {
			// Only expose symlinks that resolve to a directory inside the allowed base dir.
			if _, vErr := validate.AllowedPath(baseDir, fullPath); vErr != nil {
				continue
			}
			targetInfo, sErr := os.Stat(fullPath)
			if sErr != nil || !targetInfo.IsDir() {
				continue
			}
			isDir = true
		}
		if !isDir {
			continue
		}

		compose := detectComposeFile(fullPath)
		entries = append(entries, dirEntryResponse{
			Name:        name,
			Path:        fullPath,
			HasCompose:  compose != "",
			ComposeFile: compose,
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		li := strings.ToLower(entries[i].Name)
		lj := strings.ToLower(entries[j].Name)
		if li == lj {
			return entries[i].Name < entries[j].Name
		}
		return li < lj
	})

	parentPath := ""
	if currentPath != baseDir {
		candidate := filepath.Dir(currentPath)
		if validated, pErr := validate.AllowedPath(baseDir, candidate); pErr == nil {
			parentPath = validated
		}
	}

	httpx.WriteJSON(w, http.StatusOK, listDirsResponse{
		BaseDir:     baseDir,
		CurrentPath: currentPath,
		ParentPath:  parentPath,
		Exists:      true,
		ComposeFile: detectComposeFile(currentPath),
		Entries:     entries,
	})
}

func validateDirName(name string) error {
	if name == "" {
		return errors.New("folder name is required")
	}
	if len(name) > 128 {
		return errors.New("folder name is too long (max 128 characters)")
	}
	if name == "." || name == ".." {
		return errors.New("invalid folder name")
	}
	if strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0) {
		return errors.New("folder name cannot contain path separators")
	}
	if filepath.Base(name) != name {
		return errors.New("invalid folder name")
	}
	return nil
}

func (s *Server) handleCreateDir(w http.ResponseWriter, r *http.Request) {
	var req createDirRequest
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	baseDir, err := s.cleanBaseDir()
	if err != nil {
		s.fail(w, r, err, "failed to resolve base directory")
		return
	}

	name := strings.TrimSpace(req.Name)
	if err := validateDirName(name); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	parentInput := strings.TrimSpace(req.ParentPath)
	if parentInput == "" {
		parentInput = baseDir
	}
	parentPath, err := validate.AllowedPath(baseDir, parentInput)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid parent_path: "+err.Error())
		return
	}

	targetPath, err := validate.AllowedPath(baseDir, filepath.Join(parentPath, name))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid folder path: "+err.Error())
		return
	}

	if _, err := os.Stat(targetPath); err == nil {
		httpx.WriteError(w, http.StatusConflict, "folder already exists")
		return
	}

	if _, err := os.Stat(parentPath); err != nil {
		if os.IsNotExist(err) && parentPath == baseDir {
			if mkErr := os.MkdirAll(baseDir, 0o755); mkErr != nil {
				s.fail(w, r, mkErr, "failed to create base directory")
				return
			}
		} else {
			httpx.WriteError(w, http.StatusNotFound, "parent directory does not exist")
			return
		}
	}

	if err := os.Mkdir(targetPath, 0o755); err != nil {
		if os.IsExist(err) {
			httpx.WriteError(w, http.StatusConflict, "folder already exists")
			return
		}
		s.fail(w, r, err, "failed to create folder")
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, createDirResponse{
		Name: name,
		Path: targetPath,
	})
}
