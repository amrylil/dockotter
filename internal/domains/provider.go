package domains

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
)

// Provider makes domains reachable through one kind of proxy.
type Provider interface {
	// Summary returns the saved configuration without secrets.
	Summary(ctx context.Context) (ProviderSummary, error)
	// Configure validates in and returns the configuration to save.
	Configure(ctx context.Context, in SaveProviderInput) (any, error)
	// Test checks that the saved configuration works.
	Test(ctx context.Context) (string, error)
	// Apply sets d up, or updates it, and records in d where it was set up.
	Apply(ctx context.Context, d *db.Domain) error
	// Remove undoes Apply. Removing a domain that was never set up is not an error.
	Remove(ctx context.Context, d *db.Domain) error
	// Preview returns what Apply would set up.
	Preview(ctx context.Context, d *db.Domain) (PreviewResult, error)
}

// ProviderSummary represents non-secret provider metadata returned to API consumers.
type ProviderSummary struct {
	Provider       string     `json:"provider"`
	Enabled        bool       `json:"enabled"`
	HasAPIToken    bool       `json:"has_api_token,omitempty"`
	AccountID      string     `json:"account_id,omitempty"`
	TunnelID       string     `json:"tunnel_id,omitempty"`
	ZoneID         string     `json:"zone_id,omitempty"`
	APIBaseURL     string     `json:"api_base_url,omitempty"`
	SitesDir       string     `json:"sites_dir,omitempty"`
	AdminURL       string     `json:"admin_url,omitempty"`
	ReloadCmd      string     `json:"reload_cmd,omitempty"`
	AutoReload     bool       `json:"auto_reload,omitempty"`
	DefaultSSLCert string     `json:"default_ssl_cert,omitempty"`
	DefaultSSLKey  string     `json:"default_ssl_key,omitempty"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}

// SaveProviderInput captures incoming configuration updates for a domain provider.
type SaveProviderInput struct {
	Enabled        bool   `json:"enabled"`
	APIToken       string `json:"api_token,omitempty"`
	ClearAPIToken  bool   `json:"clear_api_token,omitempty"`
	AccountID      string `json:"account_id,omitempty"`
	TunnelID       string `json:"tunnel_id,omitempty"`
	ZoneID         string `json:"zone_id,omitempty"`
	APIBaseURL     string `json:"api_base_url,omitempty"`
	SitesDir       string `json:"sites_dir,omitempty"`
	AdminURL       string `json:"admin_url,omitempty"`
	ReloadCmd      string `json:"reload_cmd,omitempty"`
	AutoReload     bool   `json:"auto_reload,omitempty"`
	DefaultSSLCert string `json:"default_ssl_cert,omitempty"`
	DefaultSSLKey  string `json:"default_ssl_key,omitempty"`
}

// PreviewResult contains the provider config preview for a domain without writing external state.
type PreviewResult struct {
	Provider   string `json:"provider"`
	Format     string `json:"format"`
	TargetPath string `json:"target_path,omitempty"`
	ConfigText string `json:"config_text"`
}

// settingsStore keeps the encrypted configuration of the providers.
type settingsStore struct {
	db        *sql.DB
	masterKey []byte
}

// savedState tells whether and when a provider was configured.
type savedState struct {
	enabled   bool
	updatedAt *time.Time // nil if never
}

// load decodes the configuration of provider into dst, which stays as it is if there is none.
func (s settingsStore) load(ctx context.Context, provider string, dst any) (savedState, error) {
	rec, err := db.GetDomainProvider(ctx, s.db, provider)
	if errors.Is(err, db.ErrNotFound) {
		return savedState{}, nil
	}
	if err != nil {
		return savedState{}, err
	}
	plain, err := crypto.Decrypt(rec.ConfigJSONEnc, s.masterKey)
	if err != nil {
		return savedState{}, fmt.Errorf("decrypt %s config: %w", provider, err)
	}
	if err := json.Unmarshal([]byte(plain), dst); err != nil {
		return savedState{}, fmt.Errorf("decode %s config: %w", provider, err)
	}
	return savedState{enabled: rec.Enabled, updatedAt: &rec.UpdatedAt}, nil
}

func (s settingsStore) save(ctx context.Context, provider string, enabled bool, cfg any) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal provider config: %w", err)
	}
	enc, err := crypto.Encrypt(string(raw), s.masterKey)
	if err != nil {
		return fmt.Errorf("encrypt provider config: %w", err)
	}
	return db.UpsertDomainProvider(ctx, s.db, provider, enabled, enc)
}
