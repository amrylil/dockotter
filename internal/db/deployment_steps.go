package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Deployment step statuses.
const (
	StepPending = "pending"
	StepRunning = "running"
	StepSuccess = "success"
	StepWarning = "warning"
	StepFailed  = "failed"
	StepSkipped = "skipped"
)

// DeploymentStep is one stage of a deployment, such as build or up.
type DeploymentStep struct {
	Name       string     `json:"name"`
	Status     string     `json:"status"`
	Error      string     `json:"error,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// stepTimestamp keeps milliseconds, because many steps finish within one second.
func stepTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

func parseOptionalTime(raw sql.NullString) *time.Time {
	if !raw.Valid || raw.String == "" {
		return nil
	}
	t := parseSQLiteTime(raw.String)
	if t.IsZero() {
		return nil
	}
	return &t
}

// ReplaceDeploymentSteps sets the planned steps of a deployment, all pending.
func ReplaceDeploymentSteps(ctx context.Context, database *sql.DB, deploymentID int64, names []string) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin deployment steps tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM deployment_steps WHERE deployment_id = ?`, deploymentID); err != nil {
		return fmt.Errorf("clear deployment steps: %w", err)
	}
	for i, name := range names {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO deployment_steps (deployment_id, position, name, status) VALUES (?, ?, ?, ?)
		`, deploymentID, i, name, StepPending); err != nil {
			return fmt.Errorf("insert deployment step %q: %w", name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit deployment steps: %w", err)
	}
	return nil
}

// StartDeploymentStep marks the step at position as running.
func StartDeploymentStep(ctx context.Context, database *sql.DB, deploymentID int64, position int) error {
	if _, err := database.ExecContext(ctx, `
		UPDATE deployment_steps SET status = ?, started_at = ? WHERE deployment_id = ? AND position = ?
	`, StepRunning, stepTimestamp(time.Now()), deploymentID, position); err != nil {
		return fmt.Errorf("start deployment step: %w", err)
	}
	return nil
}

// FinishDeploymentStep records the outcome of the step at position. Steps that never started keep no timestamps.
func FinishDeploymentStep(ctx context.Context, database *sql.DB, deploymentID int64, position int, status, errMsg string) error {
	if _, err := database.ExecContext(ctx, `
		UPDATE deployment_steps
		SET status = ?, error = ?, finished_at = CASE WHEN started_at IS NULL THEN NULL ELSE ? END
		WHERE deployment_id = ? AND position = ?
	`, status, errMsg, stepTimestamp(time.Now()), deploymentID, position); err != nil {
		return fmt.Errorf("finish deployment step: %w", err)
	}
	return nil
}

// SkipPendingDeploymentSteps marks every step that never started as skipped.
func SkipPendingDeploymentSteps(ctx context.Context, database *sql.DB, deploymentID int64) error {
	if _, err := database.ExecContext(ctx, `
		UPDATE deployment_steps SET status = ? WHERE deployment_id = ? AND status = ?
	`, StepSkipped, deploymentID, StepPending); err != nil {
		return fmt.Errorf("skip pending deployment steps: %w", err)
	}
	return nil
}

// ListDeploymentSteps returns the ordered steps of each given deployment, keyed by deployment ID.
// Deployments recorded before steps existed have no entry.
func ListDeploymentSteps(ctx context.Context, database *sql.DB, deploymentIDs ...int64) (map[int64][]DeploymentStep, error) {
	steps := make(map[int64][]DeploymentStep, len(deploymentIDs))
	if len(deploymentIDs) == 0 {
		return steps, nil
	}
	args := make([]any, len(deploymentIDs))
	for i, id := range deploymentIDs {
		args[i] = id
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")
	rows, err := database.QueryContext(ctx, `
		SELECT deployment_id, name, status, error, started_at, finished_at
		FROM deployment_steps
		WHERE deployment_id IN (`+placeholders+`)
		ORDER BY deployment_id, position
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("list deployment steps: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var id int64
		var s DeploymentStep
		var errMsg, startedAt, finishedAt sql.NullString
		if err := rows.Scan(&id, &s.Name, &s.Status, &errMsg, &startedAt, &finishedAt); err != nil {
			return nil, fmt.Errorf("scan deployment step: %w", err)
		}
		s.Error = errMsg.String
		s.StartedAt = parseOptionalTime(startedAt)
		s.FinishedAt = parseOptionalTime(finishedAt)
		steps[id] = append(steps[id], s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deployment steps: %w", err)
	}
	return steps, nil
}

// LoadDeploymentSteps fills in the steps of deployments.
func LoadDeploymentSteps(ctx context.Context, database *sql.DB, deployments []*Deployment) error {
	ids := make([]int64, len(deployments))
	for i, d := range deployments {
		ids[i] = d.ID
	}
	steps, err := ListDeploymentSteps(ctx, database, ids...)
	if err != nil {
		return err
	}
	for _, d := range deployments {
		d.Steps = steps[d.ID]
	}
	return nil
}
