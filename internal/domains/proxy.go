package domains

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
)

// RenderCaddyConfig produces a standalone Caddy site snippet for d.
func RenderCaddyConfig(d *db.Domain) string {
	siteAddr := d.Hostname
	if d.TLSMode == TLSModeOff {
		siteAddr = "http://" + d.Hostname
	}

	var b strings.Builder
	b.WriteString("# Managed by DockPilot — do not edit manually\n")
	fmt.Fprintf(&b, "%s {\n", siteAddr)
	fmt.Fprintf(&b, "\treverse_proxy %s", d.TargetURL)
	if d.SSEEnabled {
		b.WriteString(" {\n\t\tflush_interval -1\n\t}\n")
	} else {
		b.WriteString("\n")
	}
	b.WriteString("}\n")
	return b.String()
}

// RenderNginxConfig produces an Nginx virtual host file supporting WebSocket, SSE, and optional custom TLS.
func RenderNginxConfig(d *db.Domain, cfg NginxConfig) string {
	var b strings.Builder
	b.WriteString("# Managed by DockPilot — do not edit manually\n")
	b.WriteString("server {\n")
	b.WriteString("\tlisten 80;\n")
	b.WriteString("\tlisten [::]:80;\n")

	if d.TLSMode == TLSModeCustom && strings.TrimSpace(cfg.DefaultSSLCert) != "" && strings.TrimSpace(cfg.DefaultSSLKey) != "" {
		b.WriteString("\tlisten 443 ssl;\n")
		b.WriteString("\tlisten [::]:443 ssl;\n")
		fmt.Fprintf(&b, "\tssl_certificate %s;\n", strings.TrimSpace(cfg.DefaultSSLCert))
		fmt.Fprintf(&b, "\tssl_certificate_key %s;\n", strings.TrimSpace(cfg.DefaultSSLKey))
	}

	fmt.Fprintf(&b, "\tserver_name %s;\n\n", d.Hostname)
	b.WriteString("\tclient_max_body_size 256m;\n\n")
	b.WriteString("\tlocation / {\n")
	fmt.Fprintf(&b, "\t\tproxy_pass %s;\n", d.TargetURL)
	b.WriteString("\t\tproxy_http_version 1.1;\n")
	b.WriteString("\t\tproxy_set_header Host $host;\n")
	b.WriteString("\t\tproxy_set_header X-Real-IP $remote_addr;\n")
	b.WriteString("\t\tproxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
	b.WriteString("\t\tproxy_set_header X-Forwarded-Proto $scheme;\n")

	if d.WebSocketEnabled {
		b.WriteString("\t\tproxy_set_header Upgrade $http_upgrade;\n")
		b.WriteString("\t\tproxy_set_header Connection \"upgrade\";\n")
	}
	if d.SSEEnabled {
		b.WriteString("\t\tproxy_buffering off;\n")
		b.WriteString("\t\tproxy_cache off;\n")
		b.WriteString("\t\tproxy_read_timeout 3600s;\n")
	}

	b.WriteString("\t}\n")
	b.WriteString("}\n")
	return b.String()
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
