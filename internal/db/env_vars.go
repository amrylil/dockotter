package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// EnvVar represents an encrypted environment variable of a project, or its override for one target.
type EnvVar struct {
	Key       string
	ValueEnc  string
	IsSecret  bool
	UpdatedAt time.Time
}

// envScope names the table holding a set of variables and the column identifying their owner.
type envScope struct{ table, owner string }

var (
	projectEnv = envScope{"env_vars", "project_id"}
	targetEnv  = envScope{"target_env_vars", "target_id"}
)

// ListEnvVars returns all environment variables for a project ordered alphabetically by key.
func ListEnvVars(ctx context.Context, database *sql.DB, projectID int64) ([]EnvVar, error) {
	return listEnv(ctx, database, projectEnv, projectID)
}

// ListTargetEnvVars returns the variables overridden for one target, ordered by key.
func ListTargetEnvVars(ctx context.Context, database *sql.DB, targetID int64) ([]EnvVar, error) {
	return listEnv(ctx, database, targetEnv, targetID)
}

// ReplaceEnvVars atomically replaces all environment variables for projectID inside one transaction.
func ReplaceEnvVars(ctx context.Context, database *sql.DB, projectID int64, vars []EnvVar) error {
	return replaceEnv(ctx, database, projectEnv, projectID, vars)
}

// ReplaceTargetEnvVars atomically replaces all variables overridden for one target.
func ReplaceTargetEnvVars(ctx context.Context, database *sql.DB, targetID int64, vars []EnvVar) error {
	return replaceEnv(ctx, database, targetEnv, targetID, vars)
}

func listEnv(ctx context.Context, database *sql.DB, scope envScope, ownerID int64) ([]EnvVar, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT key, value_enc, is_secret, updated_at
		FROM `+scope.table+`
		WHERE `+scope.owner+` = ?
		ORDER BY key ASC
	`, ownerID)
	if err != nil {
		return nil, fmt.Errorf("list env vars: %w", err)
	}
	defer func() { _ = rows.Close() }()

	vars := make([]EnvVar, 0)
	for rows.Next() {
		var item EnvVar
		var isSecretInt int
		var updatedAtRaw string
		if err := rows.Scan(&item.Key, &item.ValueEnc, &isSecretInt, &updatedAtRaw); err != nil {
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

func replaceEnv(ctx context.Context, database *sql.DB, scope envScope, ownerID int64, vars []EnvVar) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin replace env vars tx: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM `+scope.table+` WHERE `+scope.owner+` = ?`, ownerID); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("clear env vars: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO `+scope.table+` (`+scope.owner+`, key, value_enc, is_secret, updated_at)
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
		if _, err := stmt.ExecContext(ctx, ownerID, item.Key, item.ValueEnc, isSecretInt); err != nil {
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
