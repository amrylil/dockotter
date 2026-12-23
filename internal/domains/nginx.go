package domains

import (
	"fmt"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
)

func newNginx(settings settingsStore, sitesDir string) *proxy {
	return &proxy{
		settings:   settings,
		name:       ProviderNginx,
		title:      "Nginx",
		format:     "nginx",
		extension:  ".conf",
		defaultDir: sitesDir,
		configure: func(cfg *ProxyConfig, in SaveProviderInput) {
			cfg.DefaultSSLCert = strings.TrimSpace(in.DefaultSSLCert)
			cfg.DefaultSSLKey = strings.TrimSpace(in.DefaultSSLKey)
		},
		render: RenderNginxConfig,
	}
}

// RenderNginxConfig produces an Nginx virtual host file supporting WebSocket, SSE, and optional custom TLS.
func RenderNginxConfig(d *db.Domain, cfg ProxyConfig) string {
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
