package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Migration modes of a target.
const (
	MigrateOff = "off"
	// MigrateManual migrates only on request.
	MigrateManual = "manual"
	// MigrateAuto migrates on every deployment, before the new version starts.
	MigrateAuto = "auto"
)

// Target is one place a project is deployed to.
type Target struct {
	ID          int64
	ProjectID   int64
	Name        string
	NodeID      int64
	Branch      string
	WorkDir     string
	ComposeFile string
	ComposeName string
	MigrateMode string // MigrateOff, MigrateManual, or MigrateAuto
	// TunnelID is the Cloudflare Tunnel running on the target's server, and ZoneID the DNS zone of its
	// domains. Empty uses the panel's own.
	TunnelID string
	ZoneID   string
	// IsPrimary marks the target whose location mirrors the project's own settings.
	IsPrimary bool
	// EnvCount is the number of environment variables overridden for this target.
	EnvCount  int
	CreatedAt time.Time
	UpdatedAt time.Time
}

const targetSelect = `
	SELECT id, project_id, name, node_id, branch, work_dir, compose_file, compose_name, migrate_mode, tunnel_id, zone_id, is_primary,
		(SELECT COUNT(*) FROM target_env_vars WHERE target_id = targets.id), created_at, updated_at
	FROM targets
`

func scanTarget(scanner rowScanner) (*Target, error) {
	var t Target
	var isPrimary int
	var createdAtRaw, updatedAtRaw string
	if err := scanner.Scan(
		&t.ID, &t.ProjectID, &t.Name, &t.NodeID, &t.Branch, &t.WorkDir, &t.ComposeFile, &t.ComposeName,
		&t.MigrateMode, &t.TunnelID, &t.ZoneID, &isPrimary, &t.EnvCount, &createdAtRaw, &updatedAtRaw,
	); err != nil {
		return nil, err
	}
	t.IsPrimary = isPrimary != 0
	t.CreatedAt = parseSQLiteTime(createdAtRaw)
	t.UpdatedAt = parseSQLiteTime(updatedAtRaw)
	return &t, nil
}

// targetWriteErr names the uniqueness rule a write to targets violated.
func targetWriteErr(action string, err error) error {
	if !isUniqueConstraintErr(err) {
		return fmt.Errorf("%s: %w", action, err)
	}
	switch {
	case strings.Contains(err.Error(), "targets.compose_name"):
		return ErrComposeNameInUse
	case strings.Contains(err.Error(), "targets.work_dir"):
		return ErrWorkDirInUse
	default:
		return ErrConflict
	}
}

// ListTargets returns the targets of a project, primary first.
func ListTargets(ctx context.Context, database *sql.DB, projectID int64) ([]Target, error) {
	rows, err := database.QueryContext(ctx, targetSelect+` WHERE project_id = ? ORDER BY is_primary DESC, id ASC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list targets: %w", err)
	}
	defer func() { _ = rows.Close() }()

	targets := make([]Target, 0)
	for rows.Next() {
		t, err := scanTarget(rows)
		if err != nil {
			return nil, fmt.Errorf("scan target: %w", err)
		}
		targets = append(targets, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate targets: %w", err)
	}
	return targets, nil
}

// StackOwner is the project that a Compose stack belongs to.
type StackOwner struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// StackOwners maps the Compose names used on a node to their projects.
func StackOwners(ctx context.Context, database *sql.DB, nodeID int64) (map[string]StackOwner, error) {
	rows, err := database.QueryContext(ctx,
		`SELECT t.compose_name, p.id, p.name FROM targets t JOIN projects p ON p.id = t.project_id WHERE t.node_id = ?`, nodeID)
	if err != nil {
		return nil, fmt.Errorf("list stack owners: %w", err)
	}
	defer func() { _ = rows.Close() }()

	owners := make(map[string]StackOwner)
	for rows.Next() {
		var stack string
		var owner StackOwner
		if err := rows.Scan(&stack, &owner.ID, &owner.Name); err != nil {
			return nil, fmt.Errorf("scan stack owner: %w", err)
		}
		owners[stack] = owner
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stack owners: %w", err)
	}
	return owners, nil
}

// GetTargetByID returns a target or ErrNotFound.
func GetTargetByID(ctx context.Context, database *sql.DB, id int64) (*Target, error) {
	t, err := scanTarget(database.QueryRowContext(ctx, targetSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get target by id: %w", err)
	}
	return t, nil
}

// CreateTarget adds a target next to the project's primary one.
func CreateTarget(ctx context.Context, database *sql.DB, t *Target) (*Target, error) {
	res, err := database.ExecContext(ctx, `
		INSERT INTO targets (project_id, name, node_id, branch, work_dir, compose_file, compose_name, migrate_mode, tunnel_id, zone_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, t.ProjectID, t.Name, t.NodeID, t.Branch, t.WorkDir, t.ComposeFile, t.ComposeName, defaultString(t.MigrateMode, MigrateOff), t.TunnelID, t.ZoneID)
	if err != nil {
		return nil, targetWriteErr("create target", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read inserted target id: %w", err)
	}
	return GetTargetByID(ctx, database, id)
}

// UpdateTarget saves a target. The location of the primary target is left out, because it changes through
// UpdateProject. Domains whose tunnel or zone changes become pending until they are synced again.
func UpdateTarget(ctx context.Context, database *sql.DB, t *Target) (*Target, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update target tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE domains SET status = 'pending'
		FROM targets t
		WHERE t.id = domains.target_id AND t.id = ? AND domains.status = 'active'
			AND (t.tunnel_id != ? OR t.zone_id != ? OR t.node_id != ?)
	`, t.ID, t.TunnelID, t.ZoneID, t.NodeID); err != nil {
		return nil, fmt.Errorf("mark target domains pending: %w", err)
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE targets SET
			name = ?, migrate_mode = ?, tunnel_id = ?, zone_id = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, t.Name, defaultString(t.MigrateMode, MigrateOff), t.TunnelID, t.ZoneID, t.ID)
	if err != nil {
		return nil, targetWriteErr("update target", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check updated target rows: %w", err)
	}
	if affected == 0 {
		return nil, ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE targets SET node_id = ?, branch = ?, work_dir = ?, compose_file = ?, compose_name = ?
		WHERE id = ? AND is_primary = 0
	`, t.NodeID, t.Branch, t.WorkDir, t.ComposeFile, t.ComposeName, t.ID); err != nil {
		return nil, targetWriteErr("update target", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update target tx: %w", err)
	}
	return GetTargetByID(ctx, database, t.ID)
}

// TunnelOnOtherNode returns a target on another node that uses the same tunnel as t, or nil.
func TunnelOnOtherNode(ctx context.Context, database *sql.DB, t *Target) (*Target, error) {
	other, err := scanTarget(database.QueryRowContext(ctx, targetSelect+`
		WHERE tunnel_id = ? AND node_id != ? AND id != ? ORDER BY id LIMIT 1
	`, t.TunnelID, t.NodeID, t.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find target by tunnel: %w", err)
	}
	return other, nil
}

// DeleteTarget removes a target and its environment overrides. The primary target is protected.
func DeleteTarget(ctx context.Context, database *sql.DB, id int64) error {
	t, err := GetTargetByID(ctx, database, id)
	if err != nil {
		return err
	}
	if t.IsPrimary {
		return ErrPrimaryTargetProtected
	}
	var domains int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM domains WHERE target_id = ?`, id).Scan(&domains); err != nil {
		return fmt.Errorf("count target domains: %w", err)
	}
	if domains > 0 {
		return ErrTargetHasDomains
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM targets WHERE id = ? AND is_primary = 0`, id); err != nil {
		return fmt.Errorf("delete target: %w", err)
	}
	return nil
}

// syncPrimaryTarget copies the project's location to its primary target, creating it if needed.
func syncPrimaryTarget(ctx context.Context, tx *sql.Tx, projectID int64) error {
	// A tunnel runs on one server, so it does not follow the project to another node.
	if _, err := tx.ExecContext(ctx, `
		UPDATE domains SET status = 'pending'
		FROM targets t JOIN projects p ON p.id = t.project_id
		WHERE t.id = domains.target_id AND p.id = ? AND t.is_primary = 1 AND t.node_id != p.node_id
			AND domains.status = 'active'
	`, projectID); err != nil {
		return fmt.Errorf("mark target domains pending: %w", err)
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE targets SET
			node_id = p.node_id,
			tunnel_id = CASE WHEN targets.node_id = p.node_id THEN targets.tunnel_id ELSE '' END,
			branch = COALESCE(NULLIF(p.git_branch, ''), 'main'),
			work_dir = p.work_dir,
			compose_file = COALESCE(NULLIF(p.compose_file, ''), 'docker-compose.yml'),
			compose_name = p.slug,
			updated_at = CURRENT_TIMESTAMP
		FROM projects p
		WHERE p.id = ? AND targets.project_id = p.id AND targets.is_primary = 1
	`, projectID)
	if err != nil {
		return targetWriteErr("sync primary target", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check synced primary target rows: %w", err)
	}
	if affected > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO targets (project_id, name, node_id, branch, work_dir, compose_file, compose_name, is_primary)
		SELECT id, 'primary', node_id, COALESCE(NULLIF(git_branch, ''), 'main'), work_dir,
			COALESCE(NULLIF(compose_file, ''), 'docker-compose.yml'), slug, 1
		FROM projects WHERE id = ?
	`, projectID); err != nil {
		return targetWriteErr("create primary target", err)
	}
	return nil
}
