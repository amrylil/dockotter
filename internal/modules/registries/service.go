// Package registries manages the image registries that projects can push to and pull from.
package registries

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

const testTimeout = 45 * time.Second

// Service carries out changes to registries and tries their logins.
type Service struct {
	db   *sql.DB
	cfg  *config.Config
	exec executor.Executor // nil without Docker
}

// NewService returns a Service. exec can be nil, which disables testing logins.
func NewService(database *sql.DB, cfg *config.Config, exec executor.Executor) *Service {
	return &Service{db: database, cfg: cfg, exec: exec}
}

// List returns all registries.
func (s *Service) List(ctx context.Context) ([]db.Registry, error) {
	return db.ListRegistries(ctx, s.db)
}

// Get returns one registry.
func (s *Service) Get(ctx context.Context, id int64) (*db.Registry, error) {
	reg, err := db.GetRegistryByID(ctx, s.db, id)
	return reg, saveError(err)
}

// Create saves a new registry.
func (s *Service) Create(ctx context.Context, in Input) (*db.Registry, error) {
	reg, err := s.prepare(in, db.Registry{})
	if err != nil {
		return nil, err
	}
	created, err := db.CreateRegistry(ctx, s.db, reg)
	return created, saveError(err)
}

// Update replaces the settings of existing with in.
func (s *Service) Update(ctx context.Context, existing *db.Registry, in Input) (*db.Registry, error) {
	reg, err := s.prepare(in, *existing)
	if err != nil {
		return nil, err
	}
	if reg.Host != existing.Host && existing.ProjectCount > 0 {
		return nil, apperr.Conflict("host cannot be changed while projects use this registry; add a new registry instead")
	}
	updated, err := db.UpdateRegistry(ctx, s.db, reg)
	return updated, saveError(err)
}

// Delete removes a registry that no project uses.
func (s *Service) Delete(ctx context.Context, id int64) error {
	return saveError(db.DeleteRegistry(ctx, s.db, id))
}

// TestResult is the outcome of trying one login.
type TestResult struct {
	Login string `json:"login"` // "push" or "pull"
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// Test tries the stored logins. The pull login runs on the node; the push login only ever runs on
// the panel.
func (s *Service) Test(ctx context.Context, reg *db.Registry, nodeID int64) ([]TestResult, error) {
	if _, err := db.GetNodeByID(ctx, s.db, nodeID); errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Invalid("selected node does not exist")
	} else if err != nil {
		return nil, apperr.Internal("failed to verify node", err)
	}
	if s.exec == nil {
		return nil, apperr.Unavailable("docker is unavailable")
	}
	if nodeID > 1 && reg.PullTokenEnc == "" {
		return nil, apperr.Invalid("registry has no pull login to test on a worker")
	}

	ctx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()
	results := make([]TestResult, 0, 2)
	if nodeID == 1 && reg.PushTokenEnc != "" {
		results = append(results, s.tryLogin(ctx, "push", 1, reg.Host, reg.PushUser, reg.PushTokenEnc))
	}
	if reg.PullTokenEnc != "" {
		results = append(results, s.tryLogin(ctx, "pull", nodeID, reg.Host, reg.PullUser, reg.PullTokenEnc))
	}
	return results, nil
}

func (s *Service) tryLogin(ctx context.Context, login string, nodeID int64, host, user, tokenEnc string) TestResult {
	token, err := crypto.Decrypt(tokenEnc, s.cfg.MasterKey)
	if err == nil {
		err = executor.ForNode(s.exec, nodeID).RegistryLogin(ctx, docker.RegistryAuth{Host: host, Username: user, Password: token})
	}
	if err != nil {
		return TestResult{Login: login, Error: err.Error()}
	}
	return TestResult{Login: login, OK: true}
}

// prepare validates in on top of base and returns the registry to save, with new tokens encrypted.
func (s *Service) prepare(in Input, base db.Registry) (*db.Registry, error) {
	reg, err := build(in, base)
	if err != nil {
		return nil, err
	}
	for _, login := range []struct {
		token  string
		stored *string
	}{{in.PushToken, &reg.PushTokenEnc}, {in.PullToken, &reg.PullTokenEnc}} {
		token := strings.TrimSpace(login.token)
		if token == "" {
			continue
		}
		if *login.stored, err = crypto.Encrypt(token, s.cfg.MasterKey); err != nil {
			return nil, apperr.Internal("failed to encrypt registry token", err)
		}
	}
	return reg, nil
}

// saveError explains why the database refused a request.
func saveError(err error) error {
	switch {
	case errors.Is(err, db.ErrNotFound):
		return apperr.NotFound("registry not found")
	case errors.Is(err, db.ErrConflict):
		return apperr.Conflict("registry with the same name already exists")
	case errors.Is(err, db.ErrRegistryInUse):
		return apperr.Conflict("registry is still used by projects; choose another registry for them first")
	default:
		return err
	}
}
