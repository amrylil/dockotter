package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// Open initializes a SQLite connection configured with WAL mode, foreign keys, and busy timeout.
func Open(dbPath string) (*sql.DB, error) {
	database, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}

	// Single writer connection prevents SQLITE_BUSY errors under concurrent requests.
	database.SetMaxOpenConns(1)
	database.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	}
	for _, pragma := range pragmas {
		if _, err := database.Exec(pragma); err != nil {
			_ = database.Close()
			return nil, fmt.Errorf("apply %q: %w", pragma, err)
		}
	}

	if err := database.Ping(); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("ping sqlite database: %w", err)
	}

	return database, nil
}

// Seed ensures the default local node exists and bootstraps the initial admin user if users is empty.
func Seed(ctx context.Context, database *sql.DB, adminUser, adminPass string, logger *slog.Logger) error {
	if _, err := database.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO nodes (id, name, is_local, status) VALUES (1, 'local', 1, 'online')`,
	); err != nil {
		return fmt.Errorf("seed local node: %w", err)
	}

	var userCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if userCount > 0 {
		return nil
	}

	if adminUser == "" || adminPass == "" {
		if logger != nil {
			logger.Warn("no users found in database; set PANEL_ADMIN_USER and PANEL_ADMIN_PASS to bootstrap the initial admin user")
		}
		return nil
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash initial admin password: %w", err)
	}

	if _, err := database.ExecContext(
		ctx,
		`INSERT INTO users (username, password_hash, role) VALUES (?, ?, 'admin')`,
		adminUser,
		string(hash),
	); err != nil {
		return fmt.Errorf("insert initial admin user: %w", err)
	}

	if logger != nil {
		logger.Info("bootstrapped initial admin user", "username", adminUser)
	}
	return nil
}
