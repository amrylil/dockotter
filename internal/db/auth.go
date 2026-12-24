package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// User represents a dashboard user stored in SQLite.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
	// TOTPSecretEnc is also set while two-factor sign-in is being set up, before it is enabled.
	TOTPSecretEnc string
	TOTPEnabled   bool
}

// GetUserByUsername retrieves a user by username or returns ErrNotFound.
func GetUserByUsername(ctx context.Context, database *sql.DB, username string) (*User, error) {
	var u User
	var createdAtRaw string
	err := database.QueryRowContext(ctx, `
		SELECT id, username, password_hash, role, created_at, totp_secret_enc, totp_enabled
		FROM users
		WHERE username = ?
	`, username).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &createdAtRaw, &u.TOTPSecretEnc, &u.TOTPEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query user by username: %w", err)
	}
	u.CreatedAt = parseSQLiteTime(createdAtRaw)
	return &u, nil
}

// ListUsernames returns the names of all users.
func ListUsernames(ctx context.Context, database *sql.DB) ([]string, error) {
	rows, err := database.QueryContext(ctx, `SELECT username FROM users ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list usernames: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("scan username: %w", err)
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// UpdateUserPassword stores a new password hash and ends the user's sessions, except the one with
// keepTokenHash. An empty keepTokenHash ends all of them.
func UpdateUserPassword(ctx context.Context, database *sql.DB, userID int64, passwordHash, keepTokenHash string) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin password update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, passwordHash, userID)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("update password: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, keepTokenHash); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit password update: %w", err)
	}
	return nil
}

// CreateSession inserts a hashed session token with an expiration timestamp.
func CreateSession(ctx context.Context, database *sql.DB, userID int64, tokenHash string, expiresAt time.Time) error {
	_, err := database.ExecContext(ctx, `
		INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES (?, ?, ?)
	`, userID, tokenHash, expiresAt.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// GetUserBySessionTokenHash returns the user for an active session token hash,
// or deletes the session and returns ErrNotFound if it is expired or missing.
func GetUserBySessionTokenHash(ctx context.Context, database *sql.DB, tokenHash string, now time.Time) (*User, error) {
	var u User
	var expiresRaw, createdAtRaw string
	err := database.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.password_hash, u.role, u.created_at, u.totp_secret_enc, u.totp_enabled, s.expires_at
		FROM sessions s
		INNER JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?
	`, tokenHash).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &createdAtRaw, &u.TOTPSecretEnc, &u.TOTPEnabled, &expiresRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query session user: %w", err)
	}

	expiresAt := parseSQLiteTime(expiresRaw)
	if expiresAt.IsZero() || !now.UTC().Before(expiresAt) {
		_ = DeleteSessionByTokenHash(ctx, database, tokenHash)
		return nil, ErrNotFound
	}

	u.CreatedAt = parseSQLiteTime(createdAtRaw)
	return &u, nil
}

// DeleteSessionByTokenHash removes a session matching tokenHash.
func DeleteSessionByTokenHash(ctx context.Context, database *sql.DB, tokenHash string) error {
	if _, err := database.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteExpiredSessions purges sessions that are no longer valid as of now.
func DeleteExpiredSessions(ctx context.Context, database *sql.DB, now time.Time) error {
	if _, err := database.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}

func parseSQLiteTime(raw string) time.Time {
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05Z07:00",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}
