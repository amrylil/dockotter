package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// EnvVar represents an encrypted environment variable bound to a project.
type EnvVar struct {
	ID        int64
	ProjectID int64
	Key       string
	ValueEnc  string
	IsSecret  bool
	UpdatedAt time.Time
}

// ListEnvVars returns all environment variables for a project ordered alphabetically by key.
func ListEnvVars(ctx context.Context, database *sql.DB, projectID int64) ([]EnvVar, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT id, project_id, key, value_enc, is_secret, updated_at
		FROM env_vars
		WHERE project_id = ?
		ORDER BY key ASC
	`, projectID)
	if err != nil {
		return nil, fmt.Errorf("list env vars: %w", err)
	}
	defer func() { _ = rows.Close() }()

	vars := make([]EnvVar, 0)
	for rows.Next() {
		var item EnvVar
		var isSecretInt int
		var updatedAtRaw string
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Key, &item.ValueEnc, &isSecretInt, &updatedAtRaw); err != nil {
			return nil, fmt.Errorf("scan env var: %w", err)
		}
		item.IsSecret = isSecretInt != 0
		item.UpdatedAt = parseSQLiteTime(updatedAtRaw)
		vars = append(vars, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate env vars: %w", err)
	}
	return vars, nil
}

// ReplaceEnvVars atomically replaces all environment variables for projectID inside one transaction.
func ReplaceEnvVars(ctx context.Context, database *sql.DB, projectID int64, vars []EnvVar) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin replace env vars tx: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM env_vars WHERE project_id = ?`, projectID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("clear env vars: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO env_vars (project_id, key, value_enc, is_secret, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
	`)
	if err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("prepare insert env var: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	for _, item := range vars {
		isSecretInt := 0
		if item.IsSecret {
			isSecretInt = 1
		}
		if _, err := stmt.ExecContext(ctx, projectID, item.Key, item.ValueEnc, isSecretInt); err != nil {
			_ = tx.Rollback()
			if isUniqueConstraintErr(err) {
				return ErrConflict
			}
			return fmt.Errorf("insert env var %q: %w", item.Key, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit replace env vars tx: %w", err)
	}
	return nil
}
