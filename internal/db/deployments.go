package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Deployment represents a single deployment execution record in SQLite.
type Deployment struct {
	ID            int64      `json:"id"`
	ProjectID     int64      `json:"project_id"`
	Kind          string     `json:"kind"`                // KindDeploy, KindBuild, or KindMigrate
	TargetID      int64      `json:"target_id,omitempty"` // 0 on builds and once the target is deleted
	TargetName    string     `json:"target_name,omitempty"`
	ReleaseID     int64      `json:"release_id,omitempty"` // 0 on deployments older than releases
	TriggerType   string     `json:"trigger_type"`
	DeployMode    string     `json:"deploy_mode"`
	CommitHash    string     `json:"commit_hash,omitempty"`
	CommitMessage string     `json:"commit_message,omitempty"`
	ImageTag      string     `json:"image_tag,omitempty"`
	Status        string     `json:"status"`
	LogFilePath   string     `json:"log_file_path,omitempty"`
	StartedAt     time.Time  `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	// Steps is filled only by callers that load it with ListDeploymentSteps.
	Steps []DeploymentStep `json:"steps,omitempty"`
}

const deploymentSelectColumns = `
	id, project_id, trigger_type, deploy_mode,
	commit_hash, commit_message, image_tag,
	status, log_file_path, started_at, finished_at,
	target_id, release_id, kind,
	(SELECT name FROM targets WHERE targets.id = deployments.target_id)
`

func scanDeployment(scanner rowScanner) (*Deployment, error) {
	var d Deployment
	var commitHash, commitMsg, imageTag, logFilePath sql.NullString
	var startedAtRaw string
	var finishedAtRaw sql.NullString
	var targetID, releaseID sql.NullInt64
	var targetName sql.NullString

	err := scanner.Scan(
		&d.ID,
		&d.ProjectID,
		&d.TriggerType,
		&d.DeployMode,
		&commitHash,
		&commitMsg,
		&imageTag,
		&d.Status,
		&logFilePath,
		&startedAtRaw,
		&finishedAtRaw,
		&targetID,
		&releaseID,
		&d.Kind,
		&targetName,
	)
	if err != nil {
		return nil, err
	}

	d.TargetID = targetID.Int64
	d.ReleaseID = releaseID.Int64
	d.TargetName = targetName.String
	d.CommitHash = commitHash.String
	d.CommitMessage = commitMsg.String
	d.ImageTag = imageTag.String
	d.LogFilePath = logFilePath.String
	d.StartedAt = parseSQLiteTime(startedAtRaw)
	if finishedAtRaw.Valid && finishedAtRaw.String != "" {
		t := parseSQLiteTime(finishedAtRaw.String)
		if !t.IsZero() {
			d.FinishedAt = &t
		}
	}
	return &d, nil
}

// CreateDeployment records a new release with one deployment, to the primary target unless d names another.
func CreateDeployment(ctx context.Context, database *sql.DB, d *Deployment) (*Deployment, error) {
	created := *d
	if created.TargetID == 0 {
		targets, err := ListTargets(ctx, database, d.ProjectID)
		if err != nil {
			return nil, err
		}
		if len(targets) > 0 && targets[0].IsPrimary {
			created.TargetID = targets[0].ID
		}
	}
	release := &Release{ProjectID: d.ProjectID, TriggerType: d.TriggerType, CommitHash: d.CommitHash, CommitMessage: d.CommitMessage}
	if err := CreateRelease(ctx, database, release, []*Deployment{&created}); err != nil {
		return nil, err
	}
	return GetDeploymentByID(ctx, database, created.ID)
}

// queryDeployments runs a deployment query with the given clauses after FROM.
func queryDeployments(ctx context.Context, database *sql.DB, clauses string, args ...any) ([]Deployment, error) {
	rows, err := database.QueryContext(ctx, `SELECT `+deploymentSelectColumns+` FROM deployments `+clauses, args...)
	if err != nil {
		return nil, fmt.Errorf("list deployments: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]Deployment, 0)
	for rows.Next() {
		d, err := scanDeployment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan deployment: %w", err)
		}
		items = append(items, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deployments: %w", err)
	}
	return items, nil
}

// GetDeploymentByID fetches a deployment by ID or returns ErrNotFound.
func GetDeploymentByID(ctx context.Context, database *sql.DB, id int64) (*Deployment, error) {
	row := database.QueryRowContext(ctx, `SELECT `+deploymentSelectColumns+` FROM deployments WHERE id = ?`, id)
	d, err := scanDeployment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get deployment by id: %w", err)
	}
	return d, nil
}

// ListDeploymentsByProject returns paginated deployments for a project ordered newest first, plus total count.
func ListDeploymentsByProject(ctx context.Context, database *sql.DB, projectID int64, limit, offset int) ([]Deployment, int, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	var total int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM deployments WHERE project_id = ?`, projectID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count deployments: %w", err)
	}

	items, err := queryDeployments(ctx, database, `WHERE project_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`, projectID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// SetDeploymentLogFilePath records the historical log file path for a deployment.
func SetDeploymentLogFilePath(ctx context.Context, database *sql.DB, id int64, path string) error {
	res, err := database.ExecContext(ctx, `UPDATE deployments SET log_file_path = ? WHERE id = ?`, path, id)
	if err != nil {
		return fmt.Errorf("set deployment log path: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check set deployment log path rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateDeploymentStatus transitions a deployment status and optionally marks finished_at.
func UpdateDeploymentStatus(ctx context.Context, database *sql.DB, id int64, status string, markFinished bool) error {
	var res sql.Result
	var err error
	if markFinished {
		res, err = database.ExecContext(ctx, `
			UPDATE deployments SET status = ?, finished_at = CURRENT_TIMESTAMP WHERE id = ?
		`, status, id)
	} else {
		res, err = database.ExecContext(ctx, `
			UPDATE deployments SET status = ? WHERE id = ?
		`, status, id)
	}
	if err != nil {
		return fmt.Errorf("update deployment status: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated deployment status rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateDeploymentMetadata updates non-empty commit/image metadata fields on a deployment.
func UpdateDeploymentMetadata(ctx context.Context, database *sql.DB, id int64, commitHash, commitMessage, imageTag string) error {
	res, err := database.ExecContext(ctx, `
		UPDATE deployments SET
			commit_hash = CASE WHEN ? != '' THEN ? ELSE commit_hash END,
			commit_message = CASE WHEN ? != '' THEN ? ELSE commit_message END,
			image_tag = CASE WHEN ? != '' THEN ? ELSE image_tag END
		WHERE id = ?
	`, commitHash, commitHash, commitMessage, commitMessage, imageTag, imageTag, id)
	if err != nil {
		return fmt.Errorf("update deployment metadata: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated deployment metadata rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// RecoverInterruptedDeployments marks any in-flight pending/running deployments as failed
// and resets deploying project statuses to error inside a single transaction.
func RecoverInterruptedDeployments(ctx context.Context, database *sql.DB) ([]Deployment, error) {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin recovery tx: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT `+deploymentSelectColumns+`
		FROM deployments
		WHERE status IN ('pending', 'running')
		ORDER BY id ASC
	`)
	if err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("query interrupted deployments: %w", err)
	}

	interrupted := make([]Deployment, 0)
	for rows.Next() {
		d, scanErr := scanDeployment(rows)
		if scanErr != nil {
			_ = rows.Close()
			_ = tx.Rollback()
			return nil, fmt.Errorf("scan interrupted deployment: %w", scanErr)
		}
		interrupted = append(interrupted, *d)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		_ = tx.Rollback()
		return nil, fmt.Errorf("iterate interrupted deployments: %w", err)
	}
	_ = rows.Close()

	if _, err := tx.ExecContext(ctx, `
		UPDATE deployments
		SET status = 'failed', finished_at = CURRENT_TIMESTAMP
		WHERE status IN ('pending', 'running')
	`); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("mark interrupted deployments failed: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE projects
		SET status = 'error', updated_at = CURRENT_TIMESTAMP
		WHERE status = 'deploying'
	`); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("reset deploying projects: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE deployment_steps
		SET status = ?, error = 'interrupted by server restart', finished_at = ?
		WHERE status = ?
	`, StepFailed, stepTimestamp(time.Now()), StepRunning); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("mark interrupted steps failed: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE deployment_steps SET status = ? WHERE status = ?
	`, StepSkipped, StepPending); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("skip interrupted pending steps: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit recovery tx: %w", err)
	}
	return interrupted, nil
}
