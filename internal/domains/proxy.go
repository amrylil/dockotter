package domains

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
)

// ProxyConfig is the stored configuration of Caddy and Nginx.
type ProxyConfig struct {
	SitesDir       string `json:"sites_dir"`
	AdminURL       string `json:"admin_url,omitempty"` // Caddy only
	ReloadCmd      string `json:"reload_cmd,omitempty"`
	DefaultSSLCert string `json:"default_ssl_cert,omitempty"` // Nginx only
	DefaultSSLKey  string `json:"default_ssl_key,omitempty"`  // Nginx only
	AutoReload     bool   `json:"auto_reload"`
}

// proxy is the provider for a reverse proxy that reads one config file per domain from a folder.
// Caddy and Nginx differ only in the fields below.
type proxy struct {
	settings   settingsStore
	name       string
	title      string // for messages
	format     string // of a preview
	extension  string // of a config file
	defaultDir string
	configure  func(*ProxyConfig, SaveProviderInput)
	render     func(*db.Domain, ProxyConfig) string
}

func (p *proxy) load(ctx context.Context) (ProxyConfig, savedState, error) {
	var cfg ProxyConfig
	state, err := p.settings.load(ctx, p.name, &cfg)
	if strings.TrimSpace(cfg.SitesDir) == "" {
		cfg.SitesDir = p.defaultDir
	}
	return cfg, state, err
}

func (p *proxy) Summary(ctx context.Context) (ProviderSummary, error) {
	cfg, state, err := p.load(ctx)
	if err != nil {
		return ProviderSummary{}, err
	}
	return ProviderSummary{
		Provider:       p.name,
		Enabled:        state.enabled,
		SitesDir:       cfg.SitesDir,
		AdminURL:       cfg.AdminURL,
		ReloadCmd:      cfg.ReloadCmd,
		AutoReload:     cfg.AutoReload,
		DefaultSSLCert: cfg.DefaultSSLCert,
		DefaultSSLKey:  cfg.DefaultSSLKey,
		UpdatedAt:      state.updatedAt,
	}, nil
}

func (p *proxy) Configure(_ context.Context, in SaveProviderInput) (any, error) {
	cfg := ProxyConfig{
		SitesDir:   filepath.Clean(cmp.Or(strings.TrimSpace(in.SitesDir), p.defaultDir)),
		ReloadCmd:  strings.TrimSpace(in.ReloadCmd),
		AutoReload: in.AutoReload,
	}
	p.configure(&cfg, in)
	return cfg, nil
}

func (p *proxy) Test(ctx context.Context) (string, error) {
	cfg, _, err := p.load(ctx)
	if err != nil {
		return "", err
	}
	if err := TestProxySitesDir(cfg.SitesDir); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s sites directory writable: %s", p.title, cfg.SitesDir), nil
}

func (p *proxy) Apply(ctx context.Context, d *db.Domain) error {
	cfg, state, err := p.load(ctx)
	if err != nil {
		return err
	}
	if !state.enabled {
		return ErrProviderDisabled
	}
	d.ProviderRecordID, err = ApplyProxyFile(ctx, cfg.SitesDir, d.Hostname+p.extension, p.render(d, cfg), cfg.ReloadCmd, cfg.AutoReload)
	return err
}

func (p *proxy) Remove(ctx context.Context, d *db.Domain) error {
	cfg, _, err := p.load(ctx)
	if err != nil {
		return err
	}
	return RemoveProxyFile(ctx, cfg.SitesDir, d.Hostname+p.extension, cfg.ReloadCmd, cfg.AutoReload)
}

func (p *proxy) Preview(ctx context.Context, d *db.Domain) (PreviewResult, error) {
	cfg, _, err := p.load(ctx)
	if err != nil {
		return PreviewResult{}, err
	}
	return PreviewResult{
		Provider:   p.name,
		Format:     p.format,
		TargetPath: filepath.Join(cfg.SitesDir, d.Hostname+p.extension),
		ConfigText: p.render(d, cfg),
	}, nil
}

// ApplyProxyFile atomically writes content into sitesDir/filename and optionally triggers reloadCmd.
// If autoReload is enabled and reloadCmd fails, the previous file contents are restored.
func ApplyProxyFile(
	ctx context.Context,
	sitesDir string,
	filename string,
	content string,
	reloadCmd string,
	autoReload bool,
) (string, error) {
	cleanDir := filepath.Clean(strings.TrimSpace(sitesDir))
	if cleanDir == "" || cleanDir == "." {
		return "", fmt.Errorf("sites_dir is required")
	}
	if err := os.MkdirAll(cleanDir, 0o750); err != nil {
		return "", fmt.Errorf("create sites_dir %q: %w", cleanDir, err)
	}

	destPath := filepath.Join(cleanDir, filepath.Base(filename))

	var prevBytes []byte
	hadPrev := false
	if existing, err := os.ReadFile(destPath); err == nil {
		prevBytes = existing
		hadPrev = true
	}

	if err := writeFileAtomic(destPath, []byte(content), 0o640); err != nil {
		return "", err
	}

	if autoReload && strings.TrimSpace(reloadCmd) != "" {
		if err := runReloadCommand(ctx, reloadCmd); err != nil {
			// Roll back file so broken proxy config does not remain on disk.
			if hadPrev {
				_ = writeFileAtomic(destPath, prevBytes, 0o640)
			} else {
				_ = os.Remove(destPath)
			}
			return "", fmt.Errorf("reload command failed (rolled back config): %w", err)
		}
	}

	return destPath, nil
}

// RemoveProxyFile removes the managed proxy site snippet and optionally runs reloadCmd.
func RemoveProxyFile(ctx context.Context, sitesDir, filename, reloadCmd string, autoReload bool) error {
	cleanDir := filepath.Clean(strings.TrimSpace(sitesDir))
	if cleanDir == "" || cleanDir == "." {
		return nil
	}
	destPath := filepath.Join(cleanDir, filepath.Base(filename))
	if err := os.Remove(destPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove proxy file %q: %w", destPath, err)
	}
	if autoReload && strings.TrimSpace(reloadCmd) != "" {
		if err := runReloadCommand(ctx, reloadCmd); err != nil {
			return fmt.Errorf("reload command after delete failed: %w", err)
		}
	}
	return nil
}

// TestProxySitesDir creates sitesDir if absent and verifies read/write permissions.
func TestProxySitesDir(sitesDir string) error {
	cleanDir := filepath.Clean(strings.TrimSpace(sitesDir))
	if cleanDir == "" || cleanDir == "." {
		return fmt.Errorf("sites_dir is required")
	}
	if err := os.MkdirAll(cleanDir, 0o750); err != nil {
		return fmt.Errorf("create sites_dir %q: %w", cleanDir, err)
	}
	probe, err := os.CreateTemp(cleanDir, ".dockpilot-probe-*")
	if err != nil {
		return fmt.Errorf("write test in sites_dir %q: %w", cleanDir, err)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)
	return nil
}

func writeFileAtomic(destPath string, content []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".dockpilot-vhost-*")
	if err != nil {
		return fmt.Errorf("create temp proxy config: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(content); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp proxy config: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp proxy config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp proxy config: %w", err)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return fmt.Errorf("rename proxy config %q: %w", destPath, err)
	}
	cleanup = false
	return nil
}

func runReloadCommand(ctx context.Context, reloadCmd string) error {
	cmdCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cmdCtx, "sh", "-c", reloadCmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		trimmed := strings.TrimSpace(string(out))
		if trimmed != "" {
			return fmt.Errorf("%w: %s", err, trimmed)
		}
		return err
	}
	return nil
}
