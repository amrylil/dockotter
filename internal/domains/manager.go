// Package domains makes panels and projects reachable under a hostname, through Cloudflare Tunnel,
// Caddy, or Nginx.
package domains

import (
	"cmp"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
)

// Manager hands each domain to its provider and records the outcome.
type Manager struct {
	db         *sql.DB
	logger     *slog.Logger
	settings   settingsStore
	providers  map[string]Provider
	cloudflare *cloudflare // also in providers; targets have tunnels of their own
}

// NewManager returns a Manager with all supported providers.
func NewManager(database *sql.DB, cfg *config.Config, logger *slog.Logger) *Manager {
	settings := settingsStore{db: database, masterKey: cfg.MasterKey}
	sitesDir := func(provider string) string {
		return filepath.Join(cmp.Or(strings.TrimSpace(cfg.DataDir), "./data"), "proxy", provider)
	}
	cf := &cloudflare{db: database, settings: settings, httpClient: &http.Client{Timeout: 20 * time.Second}}
	return &Manager{
		db:         database,
		logger:     logger,
		settings:   settings,
		cloudflare: cf,
		providers: map[string]Provider{
			ProviderCloudflare: cf,
			ProviderCaddy:      newCaddy(settings, sitesDir(ProviderCaddy)),
			ProviderNginx:      newNginx(settings, sitesDir(ProviderNginx)),
		},
	}
}

func (m *Manager) provider(name string) (Provider, error) {
	p, ok := m.providers[name]
	if !ok {
		return nil, ErrUnsupportedProvider
	}
	return p, nil
}

// GetProvidersSummary returns the configuration of all providers without secrets.
func (m *Manager) GetProvidersSummary(ctx context.Context) ([]ProviderSummary, error) {
	summaries := make([]ProviderSummary, 0, len(m.providers))
	for _, name := range []string{ProviderCloudflare, ProviderCaddy, ProviderNginx} {
		summary, err := m.providers[name].Summary(ctx)
		if err != nil {
			return nil, err
		}
		summaries = append(summaries, summary)
	}
	return summaries, nil
}

// SaveProvider validates, encrypts, and saves the configuration of a provider.
func (m *Manager) SaveProvider(ctx context.Context, name string, in SaveProviderInput) (ProviderSummary, error) {
	p, err := m.provider(name)
	if err != nil {
		return ProviderSummary{}, err
	}
	cfg, err := p.Configure(ctx, in)
	if err != nil {
		return ProviderSummary{}, err
	}
	if err := m.settings.save(ctx, name, in.Enabled, cfg); err != nil {
		return ProviderSummary{}, err
	}
	return p.Summary(ctx)
}

// TestProvider checks that the saved configuration of a provider works.
func (m *Manager) TestProvider(ctx context.Context, name string) (string, error) {
	p, err := m.provider(name)
	if err != nil {
		return "", err
	}
	return p.Test(ctx)
}

// ApplyDomain sets d up on its provider, or updates it there, and saves the outcome.
func (m *Manager) ApplyDomain(ctx context.Context, d *db.Domain) (*db.Domain, error) {
	state := *d
	p, syncErr := m.provider(d.Provider)
	if syncErr == nil {
		syncErr = p.Apply(ctx, &state)
	}
	if syncErr != nil {
		m.logger.Warn("domain sync failed", "hostname", d.Hostname, "provider", d.Provider, "error", syncErr)
		// What was applied before is kept, so a later sync or delete still finds it.
		state = *d
		state.Status, state.LastError = "error", syncErr.Error()
	} else {
		state.Status, state.LastError = "active", ""
	}
	_ = db.SaveDomainSyncState(ctx, m.db, &state)

	updated, err := db.GetDomainByID(ctx, m.db, d.ID)
	if err != nil {
		return d, syncErr
	}
	return updated, syncErr
}

// RemoveDomain removes d from its provider.
func (m *Manager) RemoveDomain(ctx context.Context, d *db.Domain) error {
	p, err := m.provider(d.Provider)
	if err != nil {
		return nil // it could not have been set up
	}
	return p.Remove(ctx, d)
}

// PreviewDomain returns what ApplyDomain would set up for d.
func (m *Manager) PreviewDomain(ctx context.Context, d *db.Domain) (PreviewResult, error) {
	p, err := m.provider(d.Provider)
	if err != nil {
		return PreviewResult{}, err
	}
	return p.Preview(ctx, d)
}

// CheckTunnel returns ErrTunnelInUse if the Cloudflare Tunnel of t already runs on another server.
func (m *Manager) CheckTunnel(ctx context.Context, t *db.Target) error {
	return m.cloudflare.checkTunnel(ctx, t)
}

// TestTargetTunnel checks that the Cloudflare Tunnel serving the domains of a target is connected.
func (m *Manager) TestTargetTunnel(ctx context.Context, targetID int64) (string, error) {
	return m.cloudflare.testTunnelOf(ctx, targetID)
}
