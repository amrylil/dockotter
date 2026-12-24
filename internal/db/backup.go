package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// ErrNewerDatabase indicates a database that a newer version of the panel has migrated.
var ErrNewerDatabase = errors.New("database was made by a newer version of the panel")

// Snapshot writes a consistent copy of the database to a new file, also while it is in use.
func Snapshot(ctx context.Context, database *sql.DB, path string) error {
	// VACUUM INTO accepts an empty file, which this creates so that nobody else can read the copy.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("create database copy: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("create database copy: %w", err)
	}
	if _, err := database.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("copy database: %w", err)
	}
	return nil
}

// CheckMigrations returns ErrNewerDatabase if the database has migrations that this binary does not know.
func CheckMigrations(ctx context.Context, database *sql.DB) error {
	applied, err := queryStrings(ctx, database, `SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("list migrations: %w", err)
	}
	for _, name := range applied {
		if _, err := fs.Stat(migrationFiles, "migrations/"+name); err != nil {
			return fmt.Errorf("%w: unknown migration %s", ErrNewerDatabase, name)
		}
	}
	return nil
}

// RewriteSecrets replaces every encrypted value, which are the columns whose name ends in _enc, with
// what rewrite returns for it. Empty values are skipped.
func RewriteSecrets(ctx context.Context, database *sql.DB, rewrite func(enc string) (string, error)) error {
	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin rewriting secrets: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	tables, err := dataTables(ctx, tx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		columns, err := tableColumns(ctx, tx, table)
		if err != nil {
			return err
		}
		for _, column := range columns {
			if !strings.HasSuffix(column, "_enc") {
				continue
			}
			if err := rewriteColumn(ctx, tx, table, column, rewrite); err != nil {
				return fmt.Errorf("rewrite %s.%s: %w", table, column, err)
			}
		}
	}
	return tx.Commit()
}

func rewriteColumn(ctx context.Context, tx *sql.Tx, table, column string, rewrite func(string) (string, error)) error {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf(`SELECT rowid, %[1]s FROM %[2]s WHERE COALESCE(%[1]s, '') <> ''`, quoteName(column), quoteName(table)))
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	values := map[int64]string{}
	for rows.Next() {
		var id int64
		var enc string
		if err := rows.Scan(&id, &enc); err != nil {
			return err
		}
		values[id] = enc
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_ = rows.Close()

	for id, enc := range values {
		next, err := rewrite(enc)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE rowid = ?`, quoteName(table), quoteName(column)), next, id); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceAll replaces all data with that of the database file at path, or changes nothing if it
// fails. Both must have the same migrations. Sessions are not taken over, so everyone is signed out.
func ReplaceAll(ctx context.Context, database *sql.DB, path string) error {
	conn, err := database.Conn(ctx) // ATTACH belongs to one connection
	if err != nil {
		return fmt.Errorf("open connection: %w", err)
	}
	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS backup`, path); err != nil {
		return fmt.Errorf("attach backup: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), `DETACH DATABASE backup`) }()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin restore: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Tables refer to each other, so foreign keys are only checked at the commit.
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return fmt.Errorf("defer foreign keys: %w", err)
	}
	tables, err := dataTables(ctx, tx)
	if err != nil {
		return err
	}
	for _, table := range tables {
		if _, err := tx.ExecContext(ctx, `DELETE FROM main.`+quoteName(table)); err != nil {
			return fmt.Errorf("clear %s: %w", table, err)
		}
	}
	for _, table := range tables {
		if table == "sessions" {
			continue
		}
		columns, err := tableColumns(ctx, tx, table)
		if err != nil {
			return err
		}
		for i := range columns {
			columns[i] = quoteName(columns[i])
		}
		list := strings.Join(columns, ", ")
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO main.%[1]s (%[2]s) SELECT %[2]s FROM backup.%[1]s`, quoteName(table), list)); err != nil {
			return fmt.Errorf("restore %s: %w", table, err)
		}
	}
	// IDs name logs and images, so one that either database has given out is not used again.
	if _, err := tx.ExecContext(ctx, `
		UPDATE main.sqlite_sequence
		SET seq = MAX(seq, COALESCE((SELECT b.seq FROM backup.sqlite_sequence b WHERE b.name = main.sqlite_sequence.name), 0))
	`); err != nil {
		return fmt.Errorf("restore sequences: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO main.sqlite_sequence (name, seq)
		SELECT name, seq FROM backup.sqlite_sequence
		WHERE name NOT IN (SELECT name FROM main.sqlite_sequence)
	`); err != nil {
		return fmt.Errorf("restore sequences: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit restore: %w", err)
	}
	return nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// dataTables lists the tables that hold data of the panel.
func dataTables(ctx context.Context, q querier) ([]string, error) {
	names, err := queryStrings(ctx, q, `
		SELECT name FROM main.sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' AND name <> 'schema_migrations'
		ORDER BY name
	`)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	return names, nil
}

func tableColumns(ctx context.Context, q querier, table string) ([]string, error) {
	names, err := queryStrings(ctx, q, `SELECT name FROM pragma_table_info(?, 'main')`, table)
	if err != nil {
		return nil, fmt.Errorf("list columns of %s: %w", table, err)
	}
	return names, nil
}

func queryStrings(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var values []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	return values, rows.Err()
}

func quoteName(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
