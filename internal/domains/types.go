package domains

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

const (
	ProviderCloudflare = "cloudflare"
	ProviderCaddy      = "caddy"
	ProviderNginx      = "nginx"
)

const (
	TLSModeAuto   = "auto"
	TLSModeOff    = "off"
	TLSModeCustom = "custom"
)

var (
	// ErrInvalidHostname indicates hostname failed strict FQDN validation.
	ErrInvalidHostname = errors.New("hostname must be a valid domain name (e.g. app.example.com)")
	// ErrInvalidTargetURL indicates target_url is not a safe HTTP(S) upstream URL.
	ErrInvalidTargetURL = errors.New("target_url must be a valid http:// or https:// URL without control characters")
	// ErrProviderDisabled indicates the selected domain provider is not configured or disabled.
	ErrProviderDisabled = errors.New("selected domain provider is not enabled")
	// ErrUnsupportedProvider indicates an unknown domain provider name.
	ErrUnsupportedProvider = errors.New("unsupported domain provider")
)

var fqdnLabelRegex = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// CloudflareConfig stores Cloudflare Zero Trust Tunnel + DNS API credentials.
type CloudflareConfig struct {
	APIToken   string `json:"api_token,omitempty"`
	AccountID  string `json:"account_id"`
	TunnelID   string `json:"tunnel_id"`
	ZoneID     string `json:"zone_id"`
	APIBaseURL string `json:"api_base_url,omitempty"`
}

// CaddyConfig stores local/mounted Caddy sites directory and reload command.
type CaddyConfig struct {
	SitesDir   string `json:"sites_dir"`
	AdminURL   string `json:"admin_url,omitempty"`
	ReloadCmd  string `json:"reload_cmd,omitempty"`
	AutoReload bool   `json:"auto_reload"`
}

// NginxConfig stores Nginx vhost directory, optional TLS paths, and reload command.
type NginxConfig struct {
	SitesDir       string `json:"sites_dir"`
	ReloadCmd      string `json:"reload_cmd,omitempty"`
	DefaultSSLCert string `json:"default_ssl_cert,omitempty"`
	DefaultSSLKey  string `json:"default_ssl_key,omitempty"`
	AutoReload     bool   `json:"auto_reload"`
}

// ValidProvider reports whether p is a supported domain provider identifier.
func ValidProvider(p string) bool {
	switch p {
	case ProviderCloudflare, ProviderCaddy, ProviderNginx:
		return true
	default:
		return false
	}
}

// ValidTLSMode reports whether m is a supported TLS mode.
func ValidTLSMode(m string) bool {
	switch m {
	case TLSModeAuto, TLSModeOff, TLSModeCustom:
		return true
	default:
		return false
	}
}

// NormalizeAndValidateHostname normalizes case and enforces strict RFC-1123 multi-label domain rules.
func NormalizeAndValidateHostname(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	h = strings.TrimSuffix(h, ".")
	if len(h) == 0 || len(h) > 253 {
		return "", ErrInvalidHostname
	}
	if strings.ContainsAny(h, "/\\:*?\"<>| \t\r\n;{}'") {
		return "", ErrInvalidHostname
	}
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return "", ErrInvalidHostname
	}
	for _, label := range labels {
		if !fqdnLabelRegex.MatchString(label) {
			return "", ErrInvalidHostname
		}
	}
	return h, nil
}

// ValidateTargetURL checks that raw parses to a clean http:// or https:// upstream address
// safe to embed in reverse-proxy config files and Cloudflare Tunnel ingress rules.
func ValidateTargetURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n;{}'\"`\\") {
		return "", ErrInvalidTargetURL
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidTargetURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrInvalidTargetURL
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", ErrInvalidTargetURL
	}
	u.Scheme = scheme
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}
