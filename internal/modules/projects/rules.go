package projects

import (
	"cmp"
	"regexp"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/validate"
)

// Input holds the settings of a project as a client sends them. Fields that can be omitted to keep
// the current value are pointers.
type Input struct {
	Name                string  `json:"name"`
	Slug                string  `json:"slug"`
	DeployMode          string  `json:"deploy_mode"`
	WorkDir             string  `json:"work_dir"`
	ComposeFile         string  `json:"compose_file"`
	GitRepoURL          string  `json:"git_repo_url"`
	GitBranch           string  `json:"git_branch"`
	GitToken            string  `json:"git_token"` // empty keeps the current token
	ClearGitToken       bool    `json:"clear_git_token"`
	RegistryURL         string  `json:"registry_url"`
	RegistryUser        string  `json:"registry_user"`
	RegistryPass        string  `json:"registry_pass"` // empty keeps the current password
	ClearRegistryPass   bool    `json:"clear_registry_pass"`
	RegistryID          *int64  `json:"registry_id"` // 0 clears it
	ImageRef            string  `json:"image_ref"`
	MigrateService      *string `json:"migrate_service"`
	MigrateCommand      *string `json:"migrate_command"`
	ComposeFromGit      *bool   `json:"compose_from_git"`
	CustomLogPath       string  `json:"custom_log_path"`
	LogParserType       string  `json:"log_parser_type"`
	NodeID              int64   `json:"node_id"` // 0 keeps the current node
	RotateWebhookSecret bool    `json:"rotate_webhook_secret"`
}

var composeServicePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// nodeID returns the node that a project runs on.
func nodeID(in Input, existing db.Project) int64 {
	return cmp.Or(max(in.NodeID, 0), max(existing.NodeID, 0), 1)
}

// build validates in and returns the project it describes. existing is the project being changed, or
// an empty one for a new project. Secrets are carried over from existing; new ones in the input are
// not looked at here.
func build(in Input, existing db.Project, baseDir string) (*db.Project, error) {
	p := &db.Project{
		ID:              existing.ID,
		Name:            strings.TrimSpace(in.Name),
		Slug:            strings.TrimSpace(in.Slug),
		DeployMode:      strings.TrimSpace(in.DeployMode),
		GitRepoURL:      strings.TrimSpace(in.GitRepoURL),
		GitBranch:       cmp.Or(strings.TrimSpace(in.GitBranch), "main"),
		GitTokenEnc:     existing.GitTokenEnc,
		WebhookSecret:   existing.WebhookSecret,
		RegistryURL:     strings.TrimSpace(in.RegistryURL),
		RegistryUser:    strings.TrimSpace(in.RegistryUser),
		RegistryPassEnc: existing.RegistryPassEnc,
		RegistryID:      existing.RegistryID,
		ImageRef:        strings.TrimSpace(in.ImageRef),
		LogParserType:   cmp.Or(strings.TrimSpace(in.LogParserType), "plain"),
		NodeID:          nodeID(in, existing),
	}
	if in.RegistryID != nil {
		p.RegistryID = max(*in.RegistryID, 0)
	}

	if p.Name == "" {
		return nil, apperr.Invalid("name is required")
	}
	if p.Slug == "" {
		p.Slug = validate.Slugify(p.Name)
	}
	if !validate.Slug(p.Slug) {
		return nil, apperr.Invalid("slug must match ^[a-z0-9][a-z0-9-]{0,62}$")
	}
	switch p.DeployMode {
	case "build", "pull", "upload":
	default:
		return nil, apperr.Invalid("deploy_mode must be one of: build, pull, upload")
	}

	var err error
	if p.WorkDir, err = validate.AllowedPath(baseDir, in.WorkDir); err != nil {
		return nil, apperr.Invalid("invalid work_dir: " + err.Error())
	}
	if p.ComposeFile, err = validate.ComposeFile(in.ComposeFile); err != nil {
		return nil, apperr.Invalid(err.Error())
	}

	switch p.LogParserType {
	case "plain", "laravel", "json":
	default:
		return nil, apperr.Invalid("log_parser_type must be one of: plain, laravel, json")
	}
	if logPath := strings.TrimSpace(in.CustomLogPath); logPath != "" {
		if p.CustomLogPath, err = validate.AllowedPath(baseDir, logPath); err != nil {
			return nil, apperr.Invalid("invalid custom_log_path: " + err.Error())
		}
	}

	if p.MigrateService, p.MigrateCommand, err = buildMigration(in, existing); err != nil {
		return nil, err
	}

	// Only a build on the panel has the repository at hand when it deploys to other servers.
	buildsOnPanel := p.DeployMode == "build" && p.RegistryID > 0
	if in.ComposeFromGit != nil && *in.ComposeFromGit && !buildsOnPanel {
		return nil, apperr.Invalid("compose_from_git requires deploy_mode build with a registry")
	}
	p.ComposeFromGit = buildsOnPanel && existing.ComposeFromGit
	if in.ComposeFromGit != nil {
		p.ComposeFromGit = *in.ComposeFromGit
	}
	return p, nil
}

// buildMigration validates the database migration settings, which are either both set or both empty.
func buildMigration(in Input, existing db.Project) (service, command string, err error) {
	service, command = existing.MigrateService, existing.MigrateCommand
	if in.MigrateService != nil {
		service = strings.TrimSpace(*in.MigrateService)
	}
	if in.MigrateCommand != nil {
		command = strings.TrimSpace(*in.MigrateCommand)
	}
	if service == "" && command == "" {
		return "", "", nil
	}
	if service == "" || command == "" {
		return "", "", apperr.Invalid("migrate_service and migrate_command must be set together")
	}
	if !composeServicePattern.MatchString(service) {
		return "", "", apperr.Invalid("migrate_service must be the name of a service in the Compose file")
	}
	words, err := docker.SplitCommand(command)
	if err != nil {
		return "", "", apperr.Invalid("invalid migrate_command: " + err.Error())
	}
	if len(words) == 0 || words[0] == "" {
		return "", "", apperr.Invalid("invalid migrate_command: it has no program to run")
	}
	return service, command, nil
}

// checkImage verifies that the image of a project lives in the registry chosen for it.
func checkImage(p *db.Project, registryHost string) error {
	if p.DeployMode == "build" && p.ImageRef == "" {
		return apperr.Invalid("image_ref is required to push builds to the selected registry")
	}
	// In upload mode image_ref names a local image.
	if p.DeployMode != "upload" && p.ImageRef != "" && docker.ImageHost(p.ImageRef) != registryHost {
		return apperr.Invalid("image_ref must point to the selected registry (" + registryHost + ")")
	}
	return nil
}
