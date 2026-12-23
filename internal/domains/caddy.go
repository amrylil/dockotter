package domains

import (
	"fmt"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
)

func newCaddy(settings settingsStore, sitesDir string) *proxy {
	return &proxy{
		settings:   settings,
		name:       ProviderCaddy,
		title:      "Caddy",
		format:     "caddyfile",
		extension:  ".caddy",
		defaultDir: sitesDir,
		configure:  func(cfg *ProxyConfig, in SaveProviderInput) { cfg.AdminURL = strings.TrimSpace(in.AdminURL) },
		render:     func(d *db.Domain, _ ProxyConfig) string { return RenderCaddyConfig(d) },
	}
}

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
