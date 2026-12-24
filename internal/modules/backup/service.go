// Package backup saves all data of the panel to one file and restores it, also on another server.
package backup

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/modules/nodes"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/version"
)

const maxFileBytes = 256 << 20 // 256 MiB; a backup is processed in memory

var errTooLarge = apperr.Invalid("backup file is larger than 256 MB")

// manifest is the first line of a backup. The database follows it.
type manifest struct {
	Version   string    `json:"version"` // of the panel
	CreatedAt time.Time `json:"created_at"`
	MasterKey []byte    `json:"master_key"` // of the secrets in the database
}

// Service makes and restores backups.
type Service struct {
	db     *sql.DB
	cfg    *config.Config
	runner *runner.Manager
	nodes  *nodes.Service
	logger *slog.Logger
	mu     sync.Mutex // one at a time, because of the memory they need
}

// NewService returns a Service.
func NewService(database *sql.DB, cfg *config.Config, run *runner.Manager, nodeSvc *nodes.Service, logger *slog.Logger) *Service {
	return &Service{db: database, cfg: cfg, runner: run, nodes: nodeSvc, logger: logger}
}

// Create returns a backup that opens only with password. It holds the master key too, so nothing else
// is needed to restore it.
func (s *Service) Create(ctx context.Context, password string) ([]byte, error) {
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	dir, err := os.MkdirTemp("", "dockpilot-backup-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "panel.db")
	if err := db.Snapshot(ctx, s.db, path); err != nil {
		return nil, err
	}
	payload, err := pack(manifest{Version: version.Version, CreatedAt: time.Now().UTC(), MasterKey: s.cfg.MasterKey}, path)
	if err != nil {
		return nil, fmt.Errorf("pack backup: %w", err)
	}
	sealed, err := crypto.Seal(payload, password)
	if err != nil {
		return nil, fmt.Errorf("encrypt backup: %w", err)
	}
	if len(sealed) > maxFileBytes {
		return nil, errTooLarge // it could not be restored
	}
	return sealed, nil
}

// Restore replaces all data of this panel with a backup made by the same or an older version, and
// signs everyone out. The data so far is kept in a file in the data folder, whose name it returns.
func (s *Service) Restore(ctx context.Context, sealed []byte, password string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx = context.WithoutCancel(ctx) // a closed browser must not stop it halfway

	payload, err := crypto.Open(sealed, password)
	switch {
	case errors.Is(err, crypto.ErrNotSealed):
		return "", apperr.Invalid("this is not a Dockotter backup file")
	case errors.Is(err, crypto.ErrWrongPassword):
		return "", apperr.Invalid("backup password is wrong, or the file is damaged")
	case err != nil:
		return "", err
	}
	dir, err := os.MkdirTemp("", "dockpilot-restore-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "panel.db")
	m, err := unpack(payload, path)
	if err != nil {
		return "", fmt.Errorf("unpack backup: %w", err)
	}
	if err := s.prepare(ctx, path, m.MasterKey); errors.Is(err, db.ErrNewerDatabase) {
		return "", apperr.Invalid("backup was made by a newer version of Dockotter; update this panel first")
	} else if err != nil {
		return "", fmt.Errorf("prepare backup: %w", err)
	}

	previous := filepath.Join(s.cfg.DataDir, "before-restore-"+time.Now().UTC().Format("20060102-150405.000")+".db")
	err = s.runner.WhileIdle(func() error {
		if err := db.Snapshot(ctx, s.db, previous); err != nil {
			return err
		}
		if err := db.ReplaceAll(ctx, s.db, path); err != nil {
			_ = os.Remove(previous)
			return err
		}
		// The backup may have been made during a deployment.
		if err := s.runner.Recover(ctx); err != nil {
			s.logger.Warn("failed to recover interrupted deployments after restore", "error", err)
		}
		return nil
	})
	if errors.Is(err, runner.ErrBusy) {
		return "", apperr.Conflict("a deployment is running; wait until it is done")
	}
	if err != nil {
		return "", err
	}
	if err := db.MarkRemoteNodesOffline(ctx, s.db); err != nil {
		s.logger.Warn("failed to reset remote node statuses after restore", "error", err)
	}
	// Agents connected so far belong to nodes of the replaced data.
	s.nodes.DisconnectAll()
	s.logger.Info("backup restored", "made_by", m.Version, "made_at", m.CreatedAt, "previous_data", previous)
	return filepath.Base(previous), nil
}

// prepare brings the database at path to this version and to the master key of this panel.
func (s *Service) prepare(ctx context.Context, path string, from []byte) (err error) {
	database, err := db.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, database.Close()) }()

	if err := db.CheckMigrations(ctx, database); err != nil {
		return err
	}
	if err := db.Migrate(ctx, database); err != nil {
		return err
	}
	if bytes.Equal(from, s.cfg.MasterKey) {
		return nil
	}
	unreadable := 0
	err = db.RewriteSecrets(ctx, database, func(enc string) (string, error) {
		plain, err := crypto.Decrypt(enc, from)
		if err != nil {
			unreadable++ // it was already lost on the old panel, which is no reason to refuse the rest
			return enc, nil
		}
		return crypto.Encrypt(plain, s.cfg.MasterKey)
	})
	if unreadable > 0 {
		s.logger.Warn("backup has secrets that its master key does not open", "count", unreadable)
	}
	return err
}

func pack(m manifest, dbPath string) ([]byte, error) {
	f, err := os.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if err := json.NewEncoder(zw).Encode(m); err != nil { // ends with a newline
		return nil, err
	}
	if _, err := io.Copy(zw, f); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func unpack(payload []byte, dbPath string) (m manifest, err error) {
	zr, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return m, err
	}
	r := bufio.NewReader(zr)
	line, err := r.ReadBytes('\n')
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(line, &m); err != nil {
		return m, err
	}
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return m, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = io.Copy(f, r)
	return m, err
}
