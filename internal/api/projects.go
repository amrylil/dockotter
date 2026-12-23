package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
)

type projectPayload struct {
	Name                string  `json:"name"`
	Slug                string  `json:"slug"`
	DeployMode          string  `json:"deploy_mode"`
	WorkDir             string  `json:"work_dir"`
	ComposeFile         string  `json:"compose_file"`
	GitRepoURL          string  `json:"git_repo_url"`
	GitBranch           string  `json:"git_branch"`
	GitToken            string  `json:"git_token"`
	ClearGitToken       bool    `json:"clear_git_token"`
	RegistryURL         string  `json:"registry_url"`
	RegistryUser        string  `json:"registry_user"`
	RegistryPass        string  `json:"registry_pass"`
	ClearRegistryPass   bool    `json:"clear_registry_pass"`
	RegistryID          *int64  `json:"registry_id"` // omitted keeps the current choice, 0 clears it
	ImageRef            string  `json:"image_ref"`
	MigrateService      *string `json:"migrate_service"` // omitted keeps the current value
	MigrateCommand      *string `json:"migrate_command"` // omitted keeps the current value
	CustomLogPath       string  `json:"custom_log_path"`
	LogParserType       string  `json:"log_parser_type"`
	NodeID              int64   `json:"node_id"`
	RotateWebhookSecret bool    `json:"rotate_webhook_secret"`
}

type projectResponse struct {
	ID               int64                   `json:"id"`
	Name             string                  `json:"name"`
	Slug             string                  `json:"slug"`
	DeployMode       string                  `json:"deploy_mode"`
	WorkDir          string                  `json:"work_dir"`
	ComposeFile      string                  `json:"compose_file"`
	GitRepoURL       string                  `json:"git_repo_url"`
	GitBranch        string                  `json:"git_branch"`
	HasGitToken      bool                    `json:"has_git_token"`
	WebhookSecret    string                  `json:"webhook_secret"`
	RegistryURL      string                  `json:"registry_url"`
	RegistryUser     string                  `json:"registry_user"`
	HasRegistryPass  bool                    `json:"has_registry_pass"`
	RegistryID       int64                   `json:"registry_id"`
	ImageRef         string                  `json:"image_ref"`
	MigrateService   string                  `json:"migrate_service"`
	MigrateCommand   string                  `json:"migrate_command"`
	CustomLogPath    string                  `json:"custom_log_path"`
	LogParserType    string                  `json:"log_parser_type"`
	NodeID           int64                   `json:"node_id"`
	Status           string                  `json:"status"`
	Containers       []docker.ContainerInfo  `json:"containers"`
	ContainerSummary docker.ContainerSummary `json:"container_summary"`
	CreatedAt        time.Time               `json:"created_at"`
	UpdatedAt        time.Time               `json:"updated_at"`
}

func toProjectResponse(p *db.Project, containers []docker.ContainerInfo) projectResponse {
	if containers == nil {
		containers = []docker.ContainerInfo{}
	}
	return projectResponse{
		ID:               p.ID,
		Name:             p.Name,
		Slug:             p.Slug,
		DeployMode:       p.DeployMode,
		WorkDir:          p.WorkDir,
		ComposeFile:      p.ComposeFile,
		GitRepoURL:       p.GitRepoURL,
		GitBranch:        p.GitBranch,
		HasGitToken:      p.GitTokenEnc != "",
		WebhookSecret:    p.WebhookSecret,
		RegistryURL:      p.RegistryURL,
		RegistryUser:     p.RegistryUser,
		HasRegistryPass:  p.RegistryPassEnc != "",
		RegistryID:       p.RegistryID,
		ImageRef:         p.ImageRef,
		MigrateService:   p.MigrateService,
		MigrateCommand:   p.MigrateCommand,
		CustomLogPath:    p.CustomLogPath,
		LogParserType:    p.LogParserType,
		NodeID:           p.NodeID,
		Status:           p.Status,
		Containers:       containers,
		ContainerSummary: docker.SummarizeContainers(containers),
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
	}
}

func (s *Server) listProjectContainersSafe(ctx context.Context, nodeID int64, slug string) []docker.ContainerInfo {
	if s.exec == nil {
		return []docker.ContainerInfo{}
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	containers, err := s.execForNode(nodeID).ListContainers(cctx, slug)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("list project containers failed", "node_id", nodeID, "slug", slug, "error", err)
		}
		return []docker.ContainerInfo{}
	}
	if containers == nil {
		return []docker.ContainerInfo{}
	}
	return containers
}

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := db.ListProjects(r.Context(), s.db)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list projects failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list projects")
		return
	}

	resp := make([]projectResponse, 0, len(projects))
	for i := range projects {
		containers := s.listProjectContainersSafe(r.Context(), projects[i].NodeID, projects[i].Slug)
		resp = append(resp, toProjectResponse(&projects[i], containers))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"projects": resp,
	})
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var req projectPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}

	project, errMsg := s.validateAndBuildProject(&req, nil)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}
	if status, msg := s.checkProjectRegistry(r.Context(), project); msg != "" {
		writeError(w, status, msg)
		return
	}
	if _, err := db.GetNodeByID(r.Context(), s.db, project.NodeID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "selected node does not exist")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to verify node")
		return
	}

	secret, err := generateRandomHex(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate webhook secret")
		return
	}
	project.WebhookSecret = secret

	created, err := db.CreateProject(r.Context(), s.db, project)
	if err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeError(w, http.StatusConflict, "project with the same name or slug already exists")
			return
		}
		if errors.Is(err, db.ErrComposeNameInUse) || errors.Is(err, db.ErrWorkDirInUse) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		if s.logger != nil {
			s.logger.Error("create project failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to create project")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"project": toProjectResponse(created, nil),
	})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	project, err := db.GetProjectByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		if s.logger != nil {
			s.logger.Error("get project failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch project")
		return
	}

	containers := s.listProjectContainersSafe(r.Context(), project.NodeID, project.Slug)
	writeJSON(w, http.StatusOK, map[string]any{
		"project": toProjectResponse(project, containers),
	})
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	existing, err := db.GetProjectByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		if s.logger != nil {
			s.logger.Error("lookup project for update failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch project")
		return
	}

	var req projectPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}

	updatedModel, errMsg := s.validateAndBuildProject(&req, existing)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}
	if status, msg := s.checkProjectRegistry(r.Context(), updatedModel); msg != "" {
		writeError(w, status, msg)
		return
	}
	if _, err := db.GetNodeByID(r.Context(), s.db, updatedModel.NodeID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "selected node does not exist")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to verify node")
		return
	}
	updatedModel.ID = existing.ID
	updatedModel.WebhookSecret = existing.WebhookSecret

	if req.RotateWebhookSecret {
		secret, err := generateRandomHex(32)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to rotate webhook secret")
			return
		}
		updatedModel.WebhookSecret = secret
	}

	updated, err := db.UpdateProject(r.Context(), s.db, updatedModel)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		if errors.Is(err, db.ErrConflict) {
			writeError(w, http.StatusConflict, "project with the same name or slug already exists")
			return
		}
		if errors.Is(err, db.ErrComposeNameInUse) || errors.Is(err, db.ErrWorkDirInUse) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		if s.logger != nil {
			s.logger.Error("update project failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to update project")
		return
	}

	containers := s.listProjectContainersSafe(r.Context(), updated.NodeID, updated.Slug)
	writeJSON(w, http.StatusOK, map[string]any{
		"project": toProjectResponse(updated, containers),
	})
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	if s.domains != nil {
		if projectDomains, listErr := db.ListDomains(r.Context(), s.db, &id); listErr == nil {
			for _, d := range projectDomains {
				_ = s.domains.RemoveDomain(r.Context(), d)
			}
		}
	}

	if err := db.DeleteProject(r.Context(), s.db, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		if s.logger != nil {
			s.logger.Error("delete project failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to delete project")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) validateAndBuildProject(req *projectPayload, existing *db.Project) (*db.Project, string) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, "name is required"
	}

	slug := strings.TrimSpace(req.Slug)
	if slug == "" {
		slug = slugify(name)
	}
	if !validSlug(slug) {
		return nil, "slug must match ^[a-z0-9][a-z0-9-]{0,62}$"
	}

	deployMode := strings.TrimSpace(req.DeployMode)
	if !validDeployMode(deployMode) {
		return nil, "deploy_mode must be one of: build, pull, upload"
	}

	workDir, err := validateAllowedPath(s.cfg.AllowedBaseDir, req.WorkDir)
	if err != nil {
		return nil, "invalid work_dir: " + err.Error()
	}

	composeFile, err := validateComposeFile(req.ComposeFile)
	if err != nil {
		return nil, err.Error()
	}

	gitBranch := strings.TrimSpace(req.GitBranch)
	if gitBranch == "" {
		gitBranch = "main"
	}

	logParserType := strings.TrimSpace(req.LogParserType)
	if logParserType == "" {
		logParserType = "plain"
	}
	if !validLogParserType(logParserType) {
		return nil, "log_parser_type must be one of: plain, laravel, json"
	}

	customLogPath := strings.TrimSpace(req.CustomLogPath)
	if customLogPath != "" {
		validatedLogPath, err := validateAllowedPath(s.cfg.AllowedBaseDir, customLogPath)
		if err != nil {
			return nil, "invalid custom_log_path: " + err.Error()
		}
		customLogPath = validatedLogPath
	}

	nodeID := req.NodeID
	if nodeID <= 0 {
		if existing != nil && existing.NodeID > 0 {
			nodeID = existing.NodeID
		} else {
			nodeID = 1
		}
	}

	var gitTokenEnc string
	if existing != nil {
		gitTokenEnc = existing.GitTokenEnc
	}
	if req.ClearGitToken {
		gitTokenEnc = ""
	} else if req.GitToken != "" {
		enc, err := crypto.Encrypt(req.GitToken, s.cfg.MasterKey)
		if err != nil {
			return nil, "failed to encrypt git_token"
		}
		gitTokenEnc = enc
	}

	var registryPassEnc string
	if existing != nil {
		registryPassEnc = existing.RegistryPassEnc
	}
	if req.ClearRegistryPass {
		registryPassEnc = ""
	} else if req.RegistryPass != "" {
		enc, err := crypto.Encrypt(req.RegistryPass, s.cfg.MasterKey)
		if err != nil {
			return nil, "failed to encrypt registry_pass"
		}
		registryPassEnc = enc
	}

	var registryID int64
	if req.RegistryID != nil {
		registryID = max(*req.RegistryID, 0)
	} else if existing != nil {
		registryID = existing.RegistryID
	}

	migrateService, migrateCommand, errMsg := migrationOf(req, existing)
	if errMsg != "" {
		return nil, errMsg
	}

	return &db.Project{
		Name:            name,
		Slug:            slug,
		DeployMode:      deployMode,
		WorkDir:         workDir,
		ComposeFile:     composeFile,
		GitRepoURL:      strings.TrimSpace(req.GitRepoURL),
		GitBranch:       gitBranch,
		GitTokenEnc:     gitTokenEnc,
		RegistryURL:     strings.TrimSpace(req.RegistryURL),
		RegistryUser:    strings.TrimSpace(req.RegistryUser),
		RegistryPassEnc: registryPassEnc,
		RegistryID:      registryID,
		ImageRef:        strings.TrimSpace(req.ImageRef),
		MigrateService:  migrateService,
		MigrateCommand:  migrateCommand,
		CustomLogPath:   customLogPath,
		LogParserType:   logParserType,
		NodeID:          nodeID,
	}, ""
}

var composeServicePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// migrationOf validates the migration settings of req; omitted ones keep the value from existing.
func migrationOf(req *projectPayload, existing *db.Project) (service, command, errMsg string) {
	if existing != nil {
		service, command = existing.MigrateService, existing.MigrateCommand
	}
	if req.MigrateService != nil {
		service = strings.TrimSpace(*req.MigrateService)
	}
	if req.MigrateCommand != nil {
		command = strings.TrimSpace(*req.MigrateCommand)
	}
	if service == "" && command == "" {
		return "", "", ""
	}
	if service == "" || command == "" {
		return "", "", "migrate_service and migrate_command must be set together"
	}
	if !composeServicePattern.MatchString(service) {
		return "", "", "migrate_service must be the name of a service in the Compose file"
	}
	words, err := docker.SplitCommand(command)
	if err != nil {
		return "", "", "invalid migrate_command: " + err.Error()
	}
	if len(words) == 0 || words[0] == "" {
		return "", "", "invalid migrate_command: it has no program to run"
	}
	return service, command, ""
}
