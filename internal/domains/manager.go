package domains

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
)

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

// Manager coordinates encrypted provider configs and synchronization across Cloudflare, Caddy, and Nginx.
type Manager struct {
	db         *sql.DB
	cfg        *config.Config
	logger     *slog.Logger
	httpClient *http.Client
	// cfMu keeps two syncs from overwriting each other: a tunnel's rules are read, changed, and written back whole.
	cfMu sync.Mutex
}

// NewManager creates a domain automation Manager.
func NewManager(database *sql.DB, cfg *config.Config, logger *slog.Logger) *Manager {
	return &Manager{
		db:         database,
		cfg:        cfg,
		logger:     logger,
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (m *Manager) defaultSitesDir(provider string) string {
	base := "./data"
	if m.cfg != nil && strings.TrimSpace(m.cfg.DataDir) != "" {
		base = m.cfg.DataDir
	}
	return filepath.Join(base, "proxy", provider)
}

func (m *Manager) loadCloudflareConfig(ctx context.Context) (CloudflareConfig, bool, *time.Time, error) {
	var out CloudflareConfig
	rec, err := db.GetDomainProvider(ctx, m.db, ProviderCloudflare)
	if errors.Is(err, db.ErrNotFound) {
		return out, false, nil, nil
	}
	if err != nil {
		return out, false, nil, err
	}
	plain, err := crypto.Decrypt(rec.ConfigJSONEnc, m.cfg.MasterKey)
	if err != nil {
		return out, false, nil, fmt.Errorf("decrypt cloudflare config: %w", err)
	}
	if err := json.Unmarshal([]byte(plain), &out); err != nil {
		return out, false, nil, fmt.Errorf("decode cloudflare config: %w", err)
	}
	ts := rec.UpdatedAt
	return out, rec.Enabled, &ts, nil
}

func (m *Manager) loadCaddyConfig(ctx context.Context) (CaddyConfig, bool, *time.Time, error) {
	out := CaddyConfig{SitesDir: m.defaultSitesDir(ProviderCaddy)}
	rec, err := db.GetDomainProvider(ctx, m.db, ProviderCaddy)
	if errors.Is(err, db.ErrNotFound) {
		return out, false, nil, nil
	}
	if err != nil {
		return out, false, nil, err
	}
	plain, err := crypto.Decrypt(rec.ConfigJSONEnc, m.cfg.MasterKey)
	if err != nil {
		return out, false, nil, fmt.Errorf("decrypt caddy config: %w", err)
	}
	if err := json.Unmarshal([]byte(plain), &out); err != nil {
		return out, false, nil, fmt.Errorf("decode caddy config: %w", err)
	}
	if strings.TrimSpace(out.SitesDir) == "" {
		out.SitesDir = m.defaultSitesDir(ProviderCaddy)
	}
	ts := rec.UpdatedAt
	return out, rec.Enabled, &ts, nil
}

func (m *Manager) loadNginxConfig(ctx context.Context) (NginxConfig, bool, *time.Time, error) {
	out := NginxConfig{SitesDir: m.defaultSitesDir(ProviderNginx)}
	rec, err := db.GetDomainProvider(ctx, m.db, ProviderNginx)
	if errors.Is(err, db.ErrNotFound) {
		return out, false, nil, nil
	}
	if err != nil {
		return out, false, nil, err
	}
	plain, err := crypto.Decrypt(rec.ConfigJSONEnc, m.cfg.MasterKey)
	if err != nil {
		return out, false, nil, fmt.Errorf("decrypt nginx config: %w", err)
	}
	if err := json.Unmarshal([]byte(plain), &out); err != nil {
		return out, false, nil, fmt.Errorf("decode nginx config: %w", err)
	}
	if strings.TrimSpace(out.SitesDir) == "" {
		out.SitesDir = m.defaultSitesDir(ProviderNginx)
	}
	ts := rec.UpdatedAt
	return out, rec.Enabled, &ts, nil
}

// GetProvidersSummary returns sanitized configuration summaries for all supported providers.
func (m *Manager) GetProvidersSummary(ctx context.Context) ([]ProviderSummary, error) {
	cfCfg, cfEnabled, cfAt, err := m.loadCloudflareConfig(ctx)
	if err != nil {
		return nil, err
	}
	caddyCfg, caddyEnabled, caddyAt, err := m.loadCaddyConfig(ctx)
	if err != nil {
		return nil, err
	}
	nginxCfg, nginxEnabled, nginxAt, err := m.loadNginxConfig(ctx)
	if err != nil {
		return nil, err
	}

	return []ProviderSummary{
		{
			Provider:    ProviderCloudflare,
			Enabled:     cfEnabled,
			HasAPIToken: strings.TrimSpace(cfCfg.APIToken) != "",
			AccountID:   cfCfg.AccountID,
			TunnelID:    cfCfg.TunnelID,
			ZoneID:      cfCfg.ZoneID,
			APIBaseURL:  cfCfg.APIBaseURL,
			UpdatedAt:   cfAt,
		},
		{
			Provider:   ProviderCaddy,
			Enabled:    caddyEnabled,
			SitesDir:   caddyCfg.SitesDir,
			AdminURL:   caddyCfg.AdminURL,
			ReloadCmd:  caddyCfg.ReloadCmd,
			AutoReload: caddyCfg.AutoReload,
			UpdatedAt:  caddyAt,
		},
		{
			Provider:       ProviderNginx,
			Enabled:        nginxEnabled,
			SitesDir:       nginxCfg.SitesDir,
			ReloadCmd:      nginxCfg.ReloadCmd,
			AutoReload:     nginxCfg.AutoReload,
			DefaultSSLCert: nginxCfg.DefaultSSLCert,
			DefaultSSLKey:  nginxCfg.DefaultSSLKey,
			UpdatedAt:      nginxAt,
		},
	}, nil
}

// SaveProvider validates, encrypts, and persists configuration for provider.
func (m *Manager) SaveProvider(ctx context.Context, provider string, input SaveProviderInput) (ProviderSummary, error) {
	if !ValidProvider(provider) {
		return ProviderSummary{}, ErrUnsupportedProvider
	}

	var payload any
	switch provider {
	case ProviderCloudflare:
		existing, _, _, _ := m.loadCloudflareConfig(ctx)
		next := CloudflareConfig{
			APIToken:   existing.APIToken,
			AccountID:  strings.TrimSpace(input.AccountID),
			TunnelID:   strings.TrimSpace(input.TunnelID),
			ZoneID:     strings.TrimSpace(input.ZoneID),
			APIBaseURL: strings.TrimSpace(input.APIBaseURL),
		}
		if input.ClearAPIToken {
			next.APIToken = ""
		} else if strings.TrimSpace(input.APIToken) != "" {
			next.APIToken = strings.TrimSpace(input.APIToken)
		}
		if input.Enabled {
			if next.APIToken == "" || next.AccountID == "" || next.TunnelID == "" || next.ZoneID == "" {
				return ProviderSummary{}, errors.New("api_token, account_id, tunnel_id, and zone_id are required to enable cloudflare")
			}
		}
		if next.TunnelID != "" && !strings.EqualFold(next.TunnelID, existing.TunnelID) {
			// Target tunnels are stored in lower case.
			other, err := db.TunnelOnOtherNode(ctx, m.db, &db.Target{TunnelID: strings.ToLower(next.TunnelID), NodeID: 1})
			if err != nil {
				return ProviderSummary{}, err
			}
			if other != nil {
				return ProviderSummary{}, fmt.Errorf("%w: this one is used by target %s on another server", ErrTunnelInUse, other.Name)
			}
		}
		payload = next

	case ProviderCaddy:
		sitesDir := strings.TrimSpace(input.SitesDir)
		if sitesDir == "" {
			sitesDir = m.defaultSitesDir(ProviderCaddy)
		}
		payload = CaddyConfig{
			SitesDir:   filepath.Clean(sitesDir),
			AdminURL:   strings.TrimSpace(input.AdminURL),
			ReloadCmd:  strings.TrimSpace(input.ReloadCmd),
			AutoReload: input.AutoReload,
		}

	case ProviderNginx:
		sitesDir := strings.TrimSpace(input.SitesDir)
		if sitesDir == "" {
			sitesDir = m.defaultSitesDir(ProviderNginx)
		}
		payload = NginxConfig{
			SitesDir:       filepath.Clean(sitesDir),
			ReloadCmd:      strings.TrimSpace(input.ReloadCmd),
			AutoReload:     input.AutoReload,
			DefaultSSLCert: strings.TrimSpace(input.DefaultSSLCert),
			DefaultSSLKey:  strings.TrimSpace(input.DefaultSSLKey),
		}
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return ProviderSummary{}, fmt.Errorf("marshal provider config: %w", err)
	}
	enc, err := crypto.Encrypt(string(raw), m.cfg.MasterKey)
	if err != nil {
		return ProviderSummary{}, fmt.Errorf("encrypt provider config: %w", err)
	}
	if err := db.UpsertDomainProvider(ctx, m.db, provider, input.Enabled, enc); err != nil {
		return ProviderSummary{}, err
	}

	summaries, err := m.GetProvidersSummary(ctx)
	if err != nil {
		return ProviderSummary{}, err
	}
	for _, s := range summaries {
		if s.Provider == provider {
			return s, nil
		}
	}
	return ProviderSummary{Provider: provider, Enabled: input.Enabled}, nil
}

// TestProvider verifies live connectivity (Cloudflare API) or writable sites directory (Caddy/Nginx).
func (m *Manager) TestProvider(ctx context.Context, provider string) (string, error) {
	switch provider {
	case ProviderCloudflare:
		cfg, _, _, err := m.loadCloudflareConfig(ctx)
		if err != nil {
			return "", err
		}
		client, err := NewCloudflareClient(cfg, m.httpClient)
		if err != nil {
			return "", err
		}
		return client.TestConnection(ctx)

	case ProviderCaddy:
		cfg, _, _, err := m.loadCaddyConfig(ctx)
		if err != nil {
			return "", err
		}
		if err := TestProxySitesDir(cfg.SitesDir); err != nil {
			return "", err
		}
		return fmt.Sprintf("Caddy sites directory writable: %s", cfg.SitesDir), nil

	case ProviderNginx:
		cfg, _, _, err := m.loadNginxConfig(ctx)
		if err != nil {
			return "", err
		}
		if err := TestProxySitesDir(cfg.SitesDir); err != nil {
			return "", err
		}
		return fmt.Sprintf("Nginx sites directory writable: %s", cfg.SitesDir), nil

	default:
		return "", ErrUnsupportedProvider
	}
}

// ApplyDomain provisions or updates d on its configured provider and persists status in SQLite.
func (m *Manager) ApplyDomain(ctx context.Context, d *db.Domain) (*db.Domain, error) {
	state := *d
	var syncErr error

	switch d.Provider {
	case ProviderCloudflare:
		syncErr = m.applyCloudflare(ctx, &state)

	case ProviderCaddy:
		cfg, enabled, _, err := m.loadCaddyConfig(ctx)
		if err != nil {
			syncErr = err
		} else if !enabled {
			syncErr = ErrProviderDisabled
		} else {
			content := RenderCaddyConfig(d)
			var dest string
			dest, syncErr = ApplyProxyFile(ctx, cfg.SitesDir, d.Hostname+".caddy", content, cfg.ReloadCmd, cfg.AutoReload)
			state.ProviderRecordID = dest
		}

	case ProviderNginx:
		cfg, enabled, _, err := m.loadNginxConfig(ctx)
		if err != nil {
			syncErr = err
		} else if !enabled {
			syncErr = ErrProviderDisabled
		} else {
			content := RenderNginxConfig(d, cfg)
			var dest string
			dest, syncErr = ApplyProxyFile(ctx, cfg.SitesDir, d.Hostname+".conf", content, cfg.ReloadCmd, cfg.AutoReload)
			state.ProviderRecordID = dest
		}

	default:
		syncErr = ErrUnsupportedProvider
	}

	if syncErr != nil {
		if m.logger != nil {
			m.logger.Warn("domain sync failed", "hostname", d.Hostname, "provider", d.Provider, "error", syncErr)
		}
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

// RemoveDomain cleans up the external Cloudflare rule/DNS or local proxy site snippet for d.
func (m *Manager) RemoveDomain(ctx context.Context, d *db.Domain) error {
	switch d.Provider {
	case ProviderCloudflare:
		return m.removeCloudflare(ctx, d)

	case ProviderCaddy:
		cfg, _, _, err := m.loadCaddyConfig(ctx)
		if err != nil {
			return err
		}
		return RemoveProxyFile(ctx, cfg.SitesDir, d.Hostname+".caddy", cfg.ReloadCmd, cfg.AutoReload)

	case ProviderNginx:
		cfg, _, _, err := m.loadNginxConfig(ctx)
		if err != nil {
			return err
		}
		return RemoveProxyFile(ctx, cfg.SitesDir, d.Hostname+".conf", cfg.ReloadCmd, cfg.AutoReload)

	default:
		return nil
	}
}

// PreviewDomain returns the generated config text for d without modifying provider state.
func (m *Manager) PreviewDomain(ctx context.Context, d *db.Domain) (PreviewResult, error) {
	switch d.Provider {
	case ProviderCaddy:
		cfg, _, _, err := m.loadCaddyConfig(ctx)
		if err != nil {
			return PreviewResult{}, err
		}
		return PreviewResult{
			Provider:   ProviderCaddy,
			Format:     "caddyfile",
			TargetPath: filepath.Join(cfg.SitesDir, d.Hostname+".caddy"),
			ConfigText: RenderCaddyConfig(d),
		}, nil

	case ProviderNginx:
		cfg, _, _, err := m.loadNginxConfig(ctx)
		if err != nil {
			return PreviewResult{}, err
		}
		return PreviewResult{
			Provider:   ProviderNginx,
			Format:     "nginx",
			TargetPath: filepath.Join(cfg.SitesDir, d.Hostname+".conf"),
			ConfigText: RenderNginxConfig(d, cfg),
		}, nil

	case ProviderCloudflare:
		cfg, _, _, err := m.loadCloudflareConfig(ctx)
		if err != nil {
			return PreviewResult{}, err
		}
		place, err := m.placementOf(ctx, cfg, d.TargetID)
		if err != nil {
			return PreviewResult{}, err
		}
		targetCNAME := defaultString(strings.TrimSpace(place.tunnelID), "<tunnel-id>") + ".cfargotunnel.com"
		previewObj := map[string]any{
			"tunnel_ingress_rule": map[string]any{
				"hostname": d.Hostname,
				"service":  d.TargetURL,
			},
			"dns_cname_record": map[string]any{
				"type":    "CNAME",
				"name":    d.Hostname,
				"content": targetCNAME,
				"proxied": true,
			},
		}
		raw, _ := json.MarshalIndent(previewObj, "", "  ")
		return PreviewResult{
			Provider:   ProviderCloudflare,
			Format:     "json",
			ConfigText: string(raw) + "\n",
		}, nil

	default:
		return PreviewResult{}, ErrUnsupportedProvider
	}
}
