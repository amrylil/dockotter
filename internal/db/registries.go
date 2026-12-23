package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Registry is an image registry with separate logins for pushing and pulling.
type Registry struct {
	ID           int64
	Name         string
	Host         string
	PushUser     string
	PushTokenEnc string
	PullUser     string
	PullTokenEnc string
	// ProjectCount is the number of projects using this registry.
	ProjectCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

const registrySelect = `
	SELECT id, name, host, push_user, push_token_enc, pull_user, pull_token_enc,
		(SELECT COUNT(*) FROM projects WHERE registry_id = registries.id), created_at, updated_at
	FROM registries
`

func scanRegistry(scanner rowScanner) (*Registry, error) {
	var r Registry
	var createdAtRaw, updatedAtRaw string
	if err := scanner.Scan(
		&r.ID, &r.Name, &r.Host, &r.PushUser, &r.PushTokenEnc, &r.PullUser, &r.PullTokenEnc,
		&r.ProjectCount, &createdAtRaw, &updatedAtRaw,
	); err != nil {
		return nil, err
	}
	r.CreatedAt = parseSQLiteTime(createdAtRaw)
	r.UpdatedAt = parseSQLiteTime(updatedAtRaw)
	return &r, nil
}

// ListRegistries returns all registries ordered by name.
func ListRegistries(ctx context.Context, database *sql.DB) ([]Registry, error) {
	rows, err := database.QueryContext(ctx, registrySelect+` ORDER BY name ASC`)
	if err != nil {
		return nil, fmt.Errorf("list registries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	registries := make([]Registry, 0)
	for rows.Next() {
		r, err := scanRegistry(rows)
		if err != nil {
			return nil, fmt.Errorf("scan registry: %w", err)
		}
		registries = append(registries, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate registries: %w", err)
	}
	return registries, nil
}

// GetRegistryByID returns a registry or ErrNotFound.
func GetRegistryByID(ctx context.Context, database *sql.DB, id int64) (*Registry, error) {
	r, err := scanRegistry(database.QueryRowContext(ctx, registrySelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get registry by id: %w", err)
	}
	return r, nil
}

// CreateRegistry inserts a registry and returns the persisted record.
func CreateRegistry(ctx context.Context, database *sql.DB, r *Registry) (*Registry, error) {
	res, err := database.ExecContext(ctx, `
		INSERT INTO registries (name, host, push_user, push_token_enc, pull_user, pull_token_enc)
		VALUES (?, ?, ?, ?, ?, ?)
	`, r.Name, r.Host, r.PushUser, r.PushTokenEnc, r.PullUser, r.PullTokenEnc)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create registry: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read inserted registry id: %w", err)
	}
	return GetRegistryByID(ctx, database, id)
}

// UpdateRegistry saves a registry and returns the updated record.
func UpdateRegistry(ctx context.Context, database *sql.DB, r *Registry) (*Registry, error) {
	res, err := database.ExecContext(ctx, `
		UPDATE registries SET
			name = ?, host = ?, push_user = ?, push_token_enc = ?, pull_user = ?, pull_token_enc = ?,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, r.Name, r.Host, r.PushUser, r.PushTokenEnc, r.PullUser, r.PullTokenEnc, r.ID)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("update registry: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("check updated registry rows: %w", err)
	}
	if affected == 0 {
		return nil, ErrNotFound
	}
	return GetRegistryByID(ctx, database, r.ID)
}

// DeleteRegistry removes a registry that no project uses.
func DeleteRegistry(ctx context.Context, database *sql.DB, id int64) error {
	r, err := GetRegistryByID(ctx, database, id)
	if err != nil {
		return err
	}
	if r.ProjectCount > 0 {
		return ErrRegistryInUse
	}
	if _, err := database.ExecContext(ctx, `DELETE FROM registries WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete registry: %w", err)
	}
	return nil
}
