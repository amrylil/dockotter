package db

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestOpenMigrateSeedAndCascade(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "panel.db")

	database, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer func() { _ = database.Close() }()

	var journalMode string
	if err := database.QueryRowContext(ctx, `PRAGMA journal_mode;`).Scan(&journalMode); err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected journal_mode=wal, got %q", journalMode)
	}

	var fkEnabled int
	if err := database.QueryRowContext(ctx, `PRAGMA foreign_keys;`).Scan(&fkEnabled); err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fkEnabled)
	}

	if err := Migrate(ctx, database); err != nil {
		t.Fatalf("first Migrate failed: %v", err)
	}
	if err := Migrate(ctx, database); err != nil {
		t.Fatalf("idempotent Migrate failed: %v", err)
	}

	expectedTables := []string{"users", "sessions", "nodes", "projects", "env_vars", "deployments"}
	for _, table := range expectedTables {
		var name string
		err := database.QueryRowContext(
			ctx,
			`SELECT name FROM sqlite_master WHERE type='table' AND name=?`,
			table,
		).Scan(&name)
		if err != nil {
			t.Fatalf("expected table %s to exist: %v", table, err)
		}
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := Seed(ctx, database, "admin", "supersecret", logger); err != nil {
		t.Fatalf("first Seed failed: %v", err)
	}
	// Second seed with different admin credentials must not overwrite existing user.
	if err := Seed(ctx, database, "other", "otherpass", logger); err != nil {
		t.Fatalf("second Seed failed: %v", err)
	}

	var nodeCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM nodes WHERE id=1 AND is_local=1`).Scan(&nodeCount); err != nil || nodeCount != 1 {
		t.Fatalf("expected local node id=1, count=%d err=%v", nodeCount, err)
	}

	var userCount int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil || userCount != 1 {
		t.Fatalf("expected 1 seeded user, count=%d err=%v", userCount, err)
	}

	var username, passHash string
	if err := database.QueryRowContext(ctx, `SELECT username, password_hash FROM users LIMIT 1`).Scan(&username, &passHash); err != nil {
		t.Fatalf("query user: %v", err)
	}
	if username != "admin" {
		t.Fatalf("expected username admin, got %q", username)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(passHash), []byte("supersecret")); err != nil {
		t.Fatalf("seeded password hash verification failed: %v", err)
	}

	// Verify ON DELETE CASCADE for env_vars and deployments.
	res, err := database.ExecContext(ctx, `
		INSERT INTO projects (name, slug, deploy_mode, work_dir, webhook_secret)
		VALUES ('Demo App', 'demo-app', 'build', '/var/www/demo-app', 'secret-hex')
	`)
	if err != nil {
		t.Fatalf("insert project: %v", err)
	}
	projectID, _ := res.LastInsertId()

	if _, err := database.ExecContext(ctx, `
		INSERT INTO env_vars (project_id, key, value_enc) VALUES (?, 'APP_KEY', 'enc')
	`, projectID); err != nil {
		t.Fatalf("insert env_var: %v", err)
	}
	if _, err := database.ExecContext(ctx, `
		INSERT INTO deployments (project_id, trigger_type, deploy_mode, status) VALUES (?, 'manual', 'build', 'success')
	`, projectID); err != nil {
		t.Fatalf("insert deployment: %v", err)
	}

	if _, err := database.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, projectID); err != nil {
		t.Fatalf("delete project: %v", err)
	}

	var envCount, depCount int
	_ = database.QueryRowContext(ctx, `SELECT COUNT(*) FROM env_vars`).Scan(&envCount)
	_ = database.QueryRowContext(ctx, `SELECT COUNT(*) FROM deployments`).Scan(&depCount)
	if envCount != 0 || depCount != 0 {
		t.Fatalf("expected cascade delete to remove env_vars (%d) and deployments (%d)", envCount, depCount)
	}
}
