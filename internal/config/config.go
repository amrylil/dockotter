package config

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	masterKeyLen = 32
	// Only a reverse proxy on the same host is trusted unless configured otherwise.
	defaultTrustedProxies = "127.0.0.0/8,::1/128"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	Port           string
	DBPath         string
	DataDir        string
	MasterKey      []byte
	AllowedBaseDir string
	AdminUser      string
	AdminPass      string
	CookieSecure   bool
	SessionTTL     time.Duration
	// TrustedProxies lists CIDR prefixes of reverse proxies whose X-Forwarded-For header is honored.
	TrustedProxies []string
	// PublicURL is the address that webhooks and agents use, without a trailing slash. If it is set,
	// nothing else is served there. Empty serves everything everywhere.
	PublicURL string
}

// Load reads and validates configuration from environment variables.
func Load() (*Config, error) {
	port := getEnvDefault("PANEL_PORT", "8080")
	portNum, err := strconv.Atoi(port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return nil, fmt.Errorf("invalid PANEL_PORT %q: must be an integer between 1 and 65535", port)
	}

	dbPath := filepath.Clean(getEnvDefault("PANEL_DB_PATH", "./data/panel.db"))
	dataDir := filepath.Clean(getEnvDefault("PANEL_DATA_DIR", "./data"))
	allowedBaseDir := filepath.Clean(getEnvDefault("PANEL_ALLOWED_BASE_DIR", "/var/www"))

	masterKey, err := ParseMasterKey(os.Getenv("PANEL_MASTER_KEY"))
	if err != nil {
		return nil, err
	}

	cookieSecureRaw := getEnvDefault("PANEL_COOKIE_SECURE", "false")
	cookieSecure, err := strconv.ParseBool(cookieSecureRaw)
	if err != nil {
		return nil, fmt.Errorf("invalid PANEL_COOKIE_SECURE %q: %w", cookieSecureRaw, err)
	}

	sessionTTLRaw := getEnvDefault("PANEL_SESSION_TTL", "168h")
	sessionTTL, err := time.ParseDuration(sessionTTLRaw)
	if err != nil || sessionTTL <= 0 {
		return nil, fmt.Errorf("invalid PANEL_SESSION_TTL %q: must be a positive duration", sessionTTLRaw)
	}

	trustedProxies, err := parseTrustedProxies(getEnvDefault("PANEL_TRUSTED_PROXIES", defaultTrustedProxies))
	if err != nil {
		return nil, err
	}

	publicURL, err := parsePublicURL(os.Getenv("PANEL_PUBLIC_URL"))
	if err != nil {
		return nil, err
	}

	adminUser := strings.TrimSpace(os.Getenv("PANEL_ADMIN_USER"))
	adminPass := os.Getenv("PANEL_ADMIN_PASS")
	if (adminUser == "") != (adminPass == "") {
		return nil, errors.New("PANEL_ADMIN_USER and PANEL_ADMIN_PASS must both be set or both be empty")
	}

	return &Config{
		Port:           port,
		DBPath:         dbPath,
		DataDir:        dataDir,
		MasterKey:      masterKey,
		AllowedBaseDir: allowedBaseDir,
		AdminUser:      adminUser,
		AdminPass:      adminPass,
		CookieSecure:   cookieSecure,
		SessionTTL:     sessionTTL,
		TrustedProxies: trustedProxies,
		PublicURL:      publicURL,
	}, nil
}

// parsePublicURL accepts only an https origin, because agents refuse anything else. The address of
// this machine is refused, because it has to stay open for the panel itself.
func parsePublicURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" ||
		strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("invalid PANEL_PUBLIC_URL %q: must look like https://hook.example.com", raw)
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if addr, err := netip.ParseAddr(host); host == "localhost" || err == nil && addr.IsLoopback() {
		return "", fmt.Errorf("invalid PANEL_PUBLIC_URL %q: must be reachable from the internet", raw)
	}
	return "https://" + strings.TrimSuffix(strings.ToLower(u.Host), "."), nil
}

// ParseMasterKey parses a 32-byte encryption key from 64-char hex, base64, or raw 32-byte text.
func ParseMasterKey(raw string) ([]byte, error) {
	if raw == "" {
		return nil, errors.New("PANEL_MASTER_KEY is required")
	}

	if len(raw) == 64 {
		if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == masterKeyLen {
			return decoded, nil
		}
	}

	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if decoded, err := enc.DecodeString(raw); err == nil && len(decoded) == masterKeyLen {
			return decoded, nil
		}
	}

	if len(raw) == masterKeyLen {
		return []byte(raw), nil
	}

	return nil, errors.New("invalid PANEL_MASTER_KEY: expected 32-byte key as 64-char hex, base64, or raw 32-byte string")
}

// parseTrustedProxies parses a comma-separated list of CIDR prefixes or single IP addresses.
func parseTrustedProxies(raw string) ([]string, error) {
	var prefixes []string
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if addr, err := netip.ParseAddr(item); err == nil {
			item = netip.PrefixFrom(addr, addr.BitLen()).String()
		}
		prefix, err := netip.ParsePrefix(item)
		if err != nil {
			return nil, fmt.Errorf("invalid PANEL_TRUSTED_PROXIES entry %q: must be an IP address or CIDR prefix", item)
		}
		prefixes = append(prefixes, prefix.Masked().String())
	}
	return prefixes, nil
}

// EnsureDirs creates required runtime directories for database, logs, and uploads.
func (c *Config) EnsureDirs() error {
	dirs := []string{
		filepath.Dir(c.DBPath),
		c.DataDir,
		filepath.Join(c.DataDir, "logs"),
		filepath.Join(c.DataDir, "uploads"),
	}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}
	return nil
}

func getEnvDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}
