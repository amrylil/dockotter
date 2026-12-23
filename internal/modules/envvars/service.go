// Package envvars stores the environment variables of projects, and the values that override them on
// one target.
package envvars

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
)

// Var is one variable with its plain or masked value.
type Var struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	IsSecret  bool      `json:"is_secret"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// Owner is what a set of variables belongs to: a project (shared) or one target (overrides).
type Owner struct {
	id      int64
	list    func(context.Context, *sql.DB, int64) ([]db.EnvVar, error)
	replace func(context.Context, *sql.DB, int64, []db.EnvVar) error
}

// OfProject returns the owner of the variables shared by all targets of a project.
func OfProject(id int64) Owner { return Owner{id, db.ListEnvVars, db.ReplaceEnvVars} }

// OfTarget returns the owner of the variables of one target.
func OfTarget(id int64) Owner { return Owner{id, db.ListTargetEnvVars, db.ReplaceTargetEnvVars} }

// Service reads and saves variables.
type Service struct {
	db  *sql.DB
	cfg *config.Config
}

// NewService returns a Service.
func NewService(database *sql.DB, cfg *config.Config) *Service {
	return &Service{db: database, cfg: cfg}
}

// List returns the variables of owner. Secrets are masked unless reveal is set.
func (s *Service) List(ctx context.Context, owner Owner, reveal bool) ([]Var, error) {
	records, err := owner.list(ctx, s.db, owner.id)
	if err != nil {
		return nil, err
	}
	vars := make([]Var, 0, len(records))
	for _, rec := range records {
		value, err := crypto.Decrypt(rec.ValueEnc, s.cfg.MasterKey)
		if err != nil {
			return nil, apperr.Internal("failed to decrypt environment variables", fmt.Errorf("decrypt %q: %w", rec.Key, err))
		}
		if !reveal && rec.IsSecret {
			value = crypto.MaskSecret(value)
		}
		vars = append(vars, Var{Key: rec.Key, Value: value, IsSecret: rec.IsSecret, UpdatedAt: rec.UpdatedAt})
	}
	return vars, nil
}

// Replace saves vars as the only variables of owner.
func (s *Service) Replace(ctx context.Context, owner Owner, vars []Var) error {
	if err := normalize(vars); err != nil {
		return err
	}
	records := make([]db.EnvVar, 0, len(vars))
	for _, v := range vars {
		value, err := crypto.Encrypt(v.Value, s.cfg.MasterKey)
		if err != nil {
			return apperr.Internal("failed to encrypt environment variable", err)
		}
		records = append(records, db.EnvVar{Key: v.Key, ValueEnc: value, IsSecret: v.IsSecret})
	}
	if err := owner.replace(ctx, s.db, owner.id, records); err != nil {
		return apperr.Internal("failed to save environment variables", err)
	}
	return nil
}

var keyPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// normalize trims the keys of vars and refuses invalid and duplicate ones.
func normalize(vars []Var) error {
	seen := make(map[string]bool, len(vars))
	for i := range vars {
		key := strings.TrimSpace(vars[i].Key)
		if !keyPattern.MatchString(key) {
			return apperr.Invalid("invalid environment variable key: " + vars[i].Key)
		}
		if seen[key] {
			return apperr.Invalid("duplicate environment variable key: " + key)
		}
		seen[key] = true
		vars[i].Key = key
	}
	return nil
}
