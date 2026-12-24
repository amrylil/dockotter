package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const validHexKey = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestParseMasterKey(t *testing.T) {
	raw32 := "12345678901234567890123456789012"
	b64Key := base64.StdEncoding.EncodeToString([]byte(raw32))

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{name: "empty", input: "", wantErr: true},
		{name: "short", input: "abc", wantErr: true},
		{name: "valid hex", input: validHexKey, wantErr: false},
		{name: "valid base64", input: b64Key, wantErr: false},
		{name: "valid raw 32 bytes", input: raw32, wantErr: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			key, err := ParseMasterKey(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(key) != 32 {
				t.Fatalf("expected 32-byte key, got %d", len(key))
			}
		})
	}
}

func TestLoadDefaultsAndValidation(t *testing.T) {
	t.Setenv("PANEL_MASTER_KEY", validHexKey)
	t.Setenv("PANEL_PORT", "")
	t.Setenv("PANEL_DB_PATH", "")
	t.Setenv("PANEL_DATA_DIR", "")
	t.Setenv("PANEL_ALLOWED_BASE_DIR", "")
	t.Setenv("PANEL_ADMIN_USER", "")
	t.Setenv("PANEL_ADMIN_PASS", "")
	t.Setenv("PANEL_COOKIE_SECURE", "")
	t.Setenv("PANEL_SESSION_TTL", "")
	t.Setenv("PANEL_TRUSTED_PROXIES", "")
	t.Setenv("PANEL_PUBLIC_URL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}
	if cfg.Port != "8080" {
		t.Fatalf("expected port 8080, got %s", cfg.Port)
	}
	if cfg.DBPath != filepath.Clean("./data/panel.db") {
		t.Fatalf("unexpected DBPath: %s", cfg.DBPath)
	}
	if cfg.AllowedBaseDir != "/var/www" {
		t.Fatalf("expected /var/www, got %s", cfg.AllowedBaseDir)
	}
	if cfg.CookieSecure {
		t.Fatalf("expected CookieSecure=false")
	}
	if cfg.SessionTTL != 168*time.Hour {
		t.Fatalf("expected 168h, got %s", cfg.SessionTTL)
	}
	if want := []string{"127.0.0.0/8", "::1/128"}; !slices.Equal(cfg.TrustedProxies, want) {
		t.Fatalf("expected loopback-only trusted proxies %v, got %v", want, cfg.TrustedProxies)
	}

	t.Run("trusted proxies accept CIDR and single IP", func(t *testing.T) {
		t.Setenv("PANEL_TRUSTED_PROXIES", " 172.18.0.5/16, 10.0.0.7 ,")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load() failed: %v", err)
		}
		if want := []string{"172.18.0.0/16", "10.0.0.7/32"}; !slices.Equal(cfg.TrustedProxies, want) {
			t.Fatalf("expected %v, got %v", want, cfg.TrustedProxies)
		}
	})

	t.Run("invalid trusted proxies", func(t *testing.T) {
		t.Setenv("PANEL_TRUSTED_PROXIES", "127.0.0.1,not-an-ip")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for invalid trusted proxy entry")
		}
	})

	t.Run("invalid port", func(t *testing.T) {
		t.Setenv("PANEL_PORT", "99999")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for invalid port")
		}
	})

	t.Run("invalid bool", func(t *testing.T) {
		t.Setenv("PANEL_COOKIE_SECURE", "notabool")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for invalid bool")
		}
	})

	t.Run("invalid session ttl", func(t *testing.T) {
		t.Setenv("PANEL_SESSION_TTL", "-5m")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for negative duration")
		}
	})

	t.Run("half-set admin credentials", func(t *testing.T) {
		t.Setenv("PANEL_ADMIN_USER", "admin")
		t.Setenv("PANEL_ADMIN_PASS", "")
		if _, err := Load(); err == nil {
			t.Fatal("expected error when only PANEL_ADMIN_USER is set")
		}
	})
}

func TestEnsureDirs(t *testing.T) {
	tmp := t.TempDir()
	cfg := &Config{
		DBPath:  filepath.Join(tmp, "db", "panel.db"),
		DataDir: filepath.Join(tmp, "data"),
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs failed: %v", err)
	}

	for _, dir := range []string{
		filepath.Join(tmp, "db"),
		filepath.Join(tmp, "data"),
		filepath.Join(tmp, "data", "logs"),
		filepath.Join(tmp, "data", "uploads"),
	} {
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			t.Fatalf("expected directory %s to exist", dir)
		}
	}
}

func TestParsePublicURL(t *testing.T) {
	for raw, want := range map[string]string{
		"":                               "",
		" https://hook.example.com/ ":    "https://hook.example.com",
		"HTTPS://Hook.Example.com:8443":  "https://hook.example.com:8443",
		"https://hook.example.com.":      "https://hook.example.com",
		"http://hook.example.com":        "error",
		"hook.example.com":               "error",
		"https://":                       "error",
		"https://hook.example.com/panel": "error",
		"https://hook.example.com?a=b":   "error",
		"https://user@hook.example.com":  "error",
		"https://localhost:8080":         "error",
		"https://127.0.0.1":              "error",
	} {
		got, err := parsePublicURL(raw)
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("parsePublicURL(%q) = %q, want %q", raw, got, want)
		}
	}
}
