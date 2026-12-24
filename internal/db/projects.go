package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Project represents a managed application stack in SQLite.
type Project struct {
	ID              int64
	Name            string
	Slug            string
	DeployMode      string
	WorkDir         string
	ComposeFile     string
	GitRepoURL      string
	GitBranch       string
	GitTokenEnc     string
	WebhookSecret   string
	RegistryURL     string
	RegistryUser    string
	RegistryPassEnc string
	RegistryID      int64 // 0 uses the login stored on the project itself
	ImageRef        string
	// MigrateCommand runs in a one-off container of MigrateService. Both are empty if there is none.
	MigrateService string
	MigrateCommand string
	// ComposeFromGit sends the Compose file of the repository to every target.
	ComposeFromGit bool
	CustomLogPath  string
	LogParserType  string
	NodeID         int64
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

const projectSelectColumns = `
	id, name, slug, deploy_mode, work_dir, compose_file,
	git_repo_url, git_branch, git_token_enc, webhook_secret,
	registry_url, registry_user, registry_pass_enc, image_ref,
	custom_log_path, log_parser_type, node_id, status,
	created_at, updated_at, registry_id, migrate_service, migrate_command, compose_from_git
`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(scanner rowScanner) (*Project, error) {
	var p Project
	var composeFile, gitRepoURL, gitBranch, gitTokenEnc sql.NullString
	var registryURL, registryUser, registryPassEnc, imageRef sql.NullString
	var customLogPath, logParserType, status sql.NullString
	var createdAtRaw, updatedAtRaw string
	var registryID sql.NullInt64

	err := scanner.Scan(
		&p.ID,
		&p.Name,
		&p.Slug,
		&p.DeployMode,
		&p.WorkDir,
		&composeFile,
		&gitRepoURL,
		&gitBranch,
		&gitTokenEnc,
		&p.WebhookSecret,
		&registryURL,
		&registryUser,
		&registryPassEnc,
		&imageRef,
		&customLogPath,
		&logParserType,
		&p.NodeID,
		&status,
		&createdAtRaw,
		&updatedAtRaw,
		&registryID,
		&p.MigrateService,
		&p.MigrateCommand,
		&p.ComposeFromGit,
	)
	if err != nil {
		return nil, err
	}

	p.ComposeFile = composeFile.String
	p.GitRepoURL = gitRepoURL.String
	p.GitBranch = gitBranch.String
	p.GitTokenEnc = gitTokenEnc.String
	p.RegistryURL = registryURL.String
	p.RegistryUser = registryUser.String
	p.RegistryPassEnc = registryPassEnc.String
	p.RegistryID = registryID.Int64
	p.ImageRef = imageRef.String
	p.CustomLogPath = customLogPath.String
	p.LogParserType = logParserType.String
	p.Status = status.String
	p.CreatedAt = parseSQLiteTime(createdAtRaw)
	p.UpdatedAt = parseSQLiteTime(updatedAtRaw)
	return &p, nil
}

// ListProjects returns all projects ordered from newest to oldest.
func ListProjects(ctx context.Context, database *sql.DB) ([]Project, error) {
	rows, err := database.QueryContext(ctx, `SELECT `+projectSelectColumns+` FROM projects ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer func() { _ = rows.Close() }()

	projects := make([]Project, 0)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		projects = append(projects, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate projects: %w", err)
	}
	return projects, nil
}

// GetProjectByID returns a single project by numeric ID or ErrNotFound.
func GetProjectByID(ctx context.Context, database *sql.DB, id int64) (*Project, error) {
	row := database.QueryRowContext(ctx, `SELECT `+projectSelectColumns+` FROM projects WHERE id = ?`, id)
	p, err := scanProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get project by id: %w", err)
	}
	return p, nil
}

// GetProjectBySlug returns a single project by slug or ErrNotFound.
func GetProjectBySlug(ctx context.Context, database *sql.DB, slug string) (*Project, error) {
	row := database.QueryRowContext(ctx, `SELECT `+projectSelectColumns+` FROM projects WHERE slug = ?`, slug)
	p, err := scanProject(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get project by slug: %w", err)
	}
	return p, nil
}

// CreateProject inserts a new project with its primary target and returns the persisted record.
func CreateProject(ctx context.Context, database *sql.DB, p *Project) (*Project, error) {
	nodeID := p.NodeID
	if nodeID <= 0 {
		nodeID = 1
	}
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create project tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		INSERT INTO projects (
			name, slug, deploy_mode, work_dir, compose_file,
			git_repo_url, git_branch, git_token_enc, webhook_secret,
			registry_url, registry_user, registry_pass_enc, image_ref,
			custom_log_path, log_parser_type, node_id, status, registry_id,
			migrate_service, migrate_command, compose_from_git
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULLIF(?, 0), ?, ?, ?)
	`,
		p.Name, p.Slug, p.DeployMode, p.WorkDir, defaultString(p.ComposeFile, "docker-compose.yml"),
		p.GitRepoURL, defaultString(p.GitBranch, "main"), p.GitTokenEnc, p.WebhookSecret,
		p.RegistryURL, p.RegistryUser, p.RegistryPassEnc, p.ImageRef,
		p.CustomLogPath, defaultString(p.LogParserType, "plain"), nodeID, defaultString(p.Status, "idle"),
		p.RegistryID, p.MigrateService, p.MigrateCommand, p.ComposeFromGit,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create project: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read inserted project id: %w", err)
	}
	if err := syncPrimaryTarget(ctx, tx, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create project tx: %w", err)
	}
	return GetProjectByID(ctx, database, id)
}

// UpdateProject updates an existing project and its primary target, and returns the updated record.
func UpdateProject(ctx context.Context, database *sql.DB, p *Project) (*Project, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update project tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		UPDATE projects SET
			name = ?,
			slug = ?,
			deploy_mode = ?,
			work_dir = ?,
			compose_file = ?,
			git_repo_url = ?,
			git_branch = ?,
			git_token_enc = ?,
			webhook_secret = ?,
			registry_url = ?,
			registry_user = ?,
			registry_pass_enc = ?,
			image_ref = ?,
			custom_log_path = ?,
			log_parser_type = ?,
			node_id = ?,
			registry_id = NULLIF(?, 0),
			migrate_service = ?,
			migrate_command = ?,
			compose_from_git = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`,
		p.Name, p.Slug, p.DeployMode, p.WorkDir, p.ComposeFile,
		p.GitRepoURL, p.GitBranch, p.GitTokenEnc, p.WebhookSecret,
		p.RegistryURL, p.RegistryUser, p.RegistryPassEnc, p.ImageRef,
		p.CustomLogPath, p.LogParserType, p.NodeID, p.RegistryID,
		p.MigrateService, p.MigrateCommand, p.ComposeFromGit, p.ID,
	)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("update project: %w", err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check updated project rows: %w", err)
	}
	if affected == 0 {
		return nil, ErrNotFound
	}
	if err := syncPrimaryTarget(ctx, tx, p.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update project tx: %w", err)
	}
	return GetProjectByID(ctx, database, p.ID)
}

// DeleteProject removes a project by ID or returns ErrNotFound if no row matched.
func DeleteProject(ctx context.Context, database *sql.DB, id int64) error {
	res, err := database.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted project rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// ProjectExists reports whether a project with the given ID exists.
func ProjectExists(ctx context.Context, database *sql.DB, id int64) (bool, error) {
	var count int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE id = ?`, id).Scan(&count); err != nil {
		return false, fmt.Errorf("check project exists: %w", err)
	}
	return count > 0, nil
}

// UpdateProjectStatus updates the runtime status and updated_at timestamp of a project.
func UpdateProjectStatus(ctx context.Context, database *sql.DB, id int64, status string) error {
	res, err := database.ExecContext(ctx, `
		UPDATE projects SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?
	`, status, id)
	if err != nil {
		return fmt.Errorf("update project status: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated project status rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func defaultString(val, fallback string) string {
	if val == "" {
		return fallback
	}
	return val
}
