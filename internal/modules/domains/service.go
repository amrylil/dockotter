// Package domains manages the hostnames of the panel and of projects. Setting them up on a proxy is
// the work of internal/domains.
package domains

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/domains"
)

// Service carries out changes to domains and to the configuration of their providers.
type Service struct {
	db      *sql.DB
	manager *domains.Manager
	logger  *slog.Logger
}

// NewService returns a Service.
func NewService(database *sql.DB, manager *domains.Manager, logger *slog.Logger) *Service {
	return &Service{db: database, manager: manager, logger: logger}
}

// Providers returns the configuration of all providers without secrets.
func (s *Service) Providers(ctx context.Context) ([]domains.ProviderSummary, error) {
	return s.manager.GetProvidersSummary(ctx)
}

// SaveProvider saves the configuration of a provider.
func (s *Service) SaveProvider(ctx context.Context, provider string, in domains.SaveProviderInput) (domains.ProviderSummary, error) {
	summary, err := s.manager.SaveProvider(ctx, provider, in)
	if errors.Is(err, domains.ErrTunnelInUse) {
		return summary, apperr.Conflict(err.Error())
	}
	if err != nil {
		return summary, apperr.Invalid(err.Error())
	}
	return summary, nil
}

// TestProvider checks that the saved configuration of a provider works.
func (s *Service) TestProvider(ctx context.Context, provider string) (string, error) {
	return s.manager.TestProvider(ctx, provider)
}

// List returns all domains, or those of one project.
func (s *Service) List(ctx context.Context, projectID *int64) ([]*db.Domain, error) {
	return db.ListDomains(ctx, s.db, projectID)
}

// Get returns one domain.
func (s *Service) Get(ctx context.Context, id int64) (*db.Domain, error) {
	d, err := db.GetDomainByID(ctx, s.db, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.NotFound("domain not found")
	}
	if err != nil {
		return nil, apperr.Internal("failed to load domain", err)
	}
	return d, nil
}

// Synced is a saved domain. SyncErr tells why its provider does not serve it as saved, if so.
type Synced struct {
	Domain  *db.Domain
	SyncErr error
}

// Create saves a domain, then sets it up on its provider.
func (s *Service) Create(ctx context.Context, in Input) (*Synced, error) {
	d, err := s.prepare(ctx, in)
	if err != nil {
		return nil, err
	}
	created, err := db.CreateDomain(ctx, s.db, d)
	if err != nil {
		return nil, saveError(err)
	}
	return s.Sync(ctx, created), nil
}

// Update replaces the settings of existing with in, then applies them on its provider.
func (s *Service) Update(ctx context.Context, existing *db.Domain, in Input) (*Synced, error) {
	d, err := s.prepare(ctx, in)
	if err != nil {
		return nil, err
	}
	d.ID = existing.ID
	updated, err := db.UpdateDomain(ctx, s.db, d)
	if err != nil {
		return nil, saveError(err)
	}
	if existing.Hostname != updated.Hostname || existing.Provider != updated.Provider {
		// What was set up for the previous hostname or provider would stay behind.
		_ = s.manager.RemoveDomain(ctx, existing)
		updated.ProviderRecordID, updated.AppliedTunnelID, updated.AppliedZoneID = "", "", ""
	}
	return s.Sync(ctx, updated), nil
}

// Sync sets d up on its provider again.
func (s *Service) Sync(ctx context.Context, d *db.Domain) *Synced {
	synced, err := s.manager.ApplyDomain(ctx, d)
	return &Synced{Domain: synced, SyncErr: err}
}

// Preview returns what Sync would set up.
func (s *Service) Preview(ctx context.Context, d *db.Domain) (domains.PreviewResult, error) {
	preview, err := s.manager.PreviewDomain(ctx, d)
	if err != nil {
		return preview, apperr.Invalid(err.Error())
	}
	return preview, nil
}

// Delete removes d from its provider and from the panel. With force, it is removed from the panel
// even if the provider fails.
func (s *Service) Delete(ctx context.Context, d *db.Domain, force bool) error {
	if err := s.manager.RemoveDomain(ctx, d); err != nil && !force {
		s.logger.Warn("remove external domain rule failed", "domain_id", d.ID, "hostname", d.Hostname, "error", err)
		return apperr.Upstream("failed to remove domain from " + d.Provider + ": " + err.Error() + " (retry with ?force=true to remove locally)")
	}
	return saveError(db.DeleteDomain(ctx, s.db, d.ID))
}

// prepare validates in and returns the domain to save.
func (s *Service) prepare(ctx context.Context, in Input) (*db.Domain, error) {
	d, err := build(in)
	if err != nil {
		return nil, err
	}
	if d.ProjectID != nil {
		if _, err := db.GetProjectByID(ctx, s.db, *d.ProjectID); errors.Is(err, db.ErrNotFound) {
			return nil, apperr.Invalid("selected project does not exist")
		} else if err != nil {
			return nil, apperr.Internal("failed to verify selected project", err)
		}
	}
	if d.TargetID == 0 {
		return d, nil
	}
	if d.Provider != domains.ProviderCloudflare {
		return nil, apperr.Invalid("target_id is only supported with the cloudflare provider")
	}
	target, err := db.GetTargetByID(ctx, s.db, d.TargetID)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Internal("failed to verify selected target", err)
	}
	if err != nil || d.ProjectID == nil || target.ProjectID != *d.ProjectID {
		return nil, apperr.Invalid("selected target does not belong to the project")
	}
	return d, nil
}

// saveError explains why the database refused a change.
func saveError(err error) error {
	switch {
	case errors.Is(err, db.ErrNotFound):
		return apperr.NotFound("domain not found")
	case errors.Is(err, db.ErrConflict):
		return apperr.Conflict("domain hostname already exists")
	default:
		return err
	}
}
