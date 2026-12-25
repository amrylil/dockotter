package db

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Node represents a managed local or remote execution host in SQLite.
type Node struct {
	ID             int64
	Name           string
	IsLocal        bool
	AgentTokenHash string
	LastSeenAt     *time.Time
	Status         string
	BaseDir        string // empty uses the folder of the panel; see AppsDir
}

// AppsDir returns the folder that all apps on the node must be in. panelDir is the one of the panel.
func (n *Node) AppsDir(panelDir string) string {
	if n.IsLocal || n.ID == 1 {
		return panelDir
	}
	return cmp.Or(n.BaseDir, panelDir)
}

const nodeSelectColumns = `
	id, name, is_local, agent_token_hash, last_seen_at, status, base_dir
`

func scanNode(scanner rowScanner) (*Node, error) {
	var n Node
	var isLocalInt int
	var tokenHash, lastSeenRaw, status sql.NullString

	if err := scanner.Scan(
		&n.ID,
		&n.Name,
		&isLocalInt,
		&tokenHash,
		&lastSeenRaw,
		&status,
		&n.BaseDir,
	); err != nil {
		return nil, err
	}

	n.IsLocal = isLocalInt != 0
	n.AgentTokenHash = tokenHash.String
	n.Status = status.String
	if n.Status == "" {
		n.Status = "offline"
	}
	if lastSeenRaw.Valid && strings.TrimSpace(lastSeenRaw.String) != "" {
		parsed := parseSQLiteTime(lastSeenRaw.String)
		if !parsed.IsZero() {
			n.LastSeenAt = &parsed
		}
	}
	return &n, nil
}

// ListNodes returns all registered nodes ordered with local first, then by ID ascending.
func ListNodes(ctx context.Context, database *sql.DB) ([]*Node, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT `+nodeSelectColumns+`
		FROM nodes
		ORDER BY is_local DESC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	defer rows.Close()

	var nodes []*Node
	for rows.Next() {
		n, err := scanNode(rows)
		if err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		nodes = append(nodes, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nodes: %w", err)
	}
	return nodes, nil
}

// GetNodeByID returns a node by its primary key.
func GetNodeByID(ctx context.Context, database *sql.DB, id int64) (*Node, error) {
	n, err := scanNode(database.QueryRowContext(ctx, `
		SELECT `+nodeSelectColumns+`
		FROM nodes
		WHERE id = ?
	`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get node by id: %w", err)
	}
	return n, nil
}

// GetNodeByTokenHash resolves a remote node by its SHA-256 agent token hash.
func GetNodeByTokenHash(ctx context.Context, database *sql.DB, tokenHash string) (*Node, error) {
	n, err := scanNode(database.QueryRowContext(ctx, `
		SELECT `+nodeSelectColumns+`
		FROM nodes
		WHERE agent_token_hash = ? AND is_local = 0
	`, tokenHash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get node by token hash: %w", err)
	}
	return n, nil
}

// CreateNode registers a new remote worker node in offline state until its agent connects.
// An empty baseDir uses the folder of the panel.
func CreateNode(ctx context.Context, database *sql.DB, name, tokenHash, baseDir string) (*Node, error) {
	res, err := database.ExecContext(ctx, `
		INSERT INTO nodes (name, is_local, agent_token_hash, status, base_dir)
		VALUES (?, 0, ?, 'offline', ?)
	`, strings.TrimSpace(name), tokenHash, baseDir)
	if err != nil {
		if isUniqueConstraintErr(err) {
			return nil, ErrConflict
		}
		return nil, fmt.Errorf("create node: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("read created node id: %w", err)
	}
	return GetNodeByID(ctx, database, id)
}

// UpdateNodeStatus updates the connectivity status and optional last_seen_at timestamp for a node.
func UpdateNodeStatus(ctx context.Context, database *sql.DB, id int64, status string, lastSeen time.Time) error {
	var seenParam any
	if !lastSeen.IsZero() {
		seenParam = lastSeen.UTC().Format(time.RFC3339Nano)
	}

	res, err := database.ExecContext(ctx, `
		UPDATE nodes
		SET status = ?,
			last_seen_at = COALESCE(?, last_seen_at)
		WHERE id = ?
	`, status, seenParam, id)
	if err != nil {
		return fmt.Errorf("update node status: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update node status rows affected: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// RotateNodeTokenHash replaces the hashed agent token for a remote node.
func RotateNodeTokenHash(ctx context.Context, database *sql.DB, id int64, newTokenHash string) error {
	node, err := GetNodeByID(ctx, database, id)
	if err != nil {
		return err
	}
	if node.IsLocal || node.ID == 1 {
		return ErrLocalNodeProtected
	}

	if _, err := database.ExecContext(ctx, `
		UPDATE nodes
		SET agent_token_hash = ?
		WHERE id = ?
	`, newTokenHash, id); err != nil {
		return fmt.Errorf("rotate node token hash: %w", err)
	}
	return nil
}

// MoveNodeBaseDir changes the folder of a remote node together with its agent token, because the agent
// that uses the old token has only the old folder mounted.
func MoveNodeBaseDir(ctx context.Context, database *sql.DB, id int64, baseDir, newTokenHash string) error {
	node, err := GetNodeByID(ctx, database, id)
	if err != nil {
		return err
	}
	if node.IsLocal || node.ID == 1 {
		return ErrLocalNodeProtected
	}
	if _, err := database.ExecContext(ctx, `
		UPDATE nodes
		SET base_dir = ?, agent_token_hash = ?
		WHERE id = ?
	`, baseDir, newTokenHash, id); err != nil {
		return fmt.Errorf("move node base dir: %w", err)
	}
	return nil
}

// ListNodePaths returns the paths on a node that projects and targets use.
func ListNodePaths(ctx context.Context, database *sql.DB, id int64) ([]string, error) {
	rows, err := database.QueryContext(ctx, `
		SELECT work_dir FROM targets WHERE node_id = ?
		UNION
		SELECT custom_log_path FROM projects WHERE node_id = ? AND COALESCE(custom_log_path, '') != ''
	`, id, id)
	if err != nil {
		return nil, fmt.Errorf("list node paths: %w", err)
	}
	defer rows.Close()

	var paths []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("scan node path: %w", err)
		}
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate node paths: %w", err)
	}
	return paths, nil
}

// DeleteNode removes a remote node provided no projects or targets are assigned to it.
func DeleteNode(ctx context.Context, database *sql.DB, id int64) error {
	node, err := GetNodeByID(ctx, database, id)
	if err != nil {
		return err
	}
	if node.IsLocal || node.ID == 1 {
		return ErrLocalNodeProtected
	}

	var count int
	if err := database.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(1) FROM projects WHERE node_id = ?)
			+ (SELECT COUNT(1) FROM targets WHERE node_id = ?)
	`, id, id).Scan(&count); err != nil {
		return fmt.Errorf("check projects using node: %w", err)
	}
	if count > 0 {
		return ErrNodeInUse
	}

	if _, err := database.ExecContext(ctx, `DELETE FROM nodes WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete node: %w", err)
	}
	return nil
}

// MarkRemoteNodesOffline resets all non-local nodes to offline on panel startup.
func MarkRemoteNodesOffline(ctx context.Context, database *sql.DB) error {
	if _, err := database.ExecContext(ctx, `
		UPDATE nodes
		SET status = 'offline'
		WHERE is_local = 0
	`); err != nil {
		return fmt.Errorf("mark remote nodes offline: %w", err)
	}
	return nil
}
