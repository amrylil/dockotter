package nodes

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/version"
)

func TestInstallCommand(t *testing.T) {
	origVersion := version.Version
	defer func() { version.Version = origVersion }()

	// Behind a proxy the request itself arrives over http.
	r := httptest.NewRequest(http.MethodPost, "http://panel.test/api/nodes", nil)

	version.Version = "v2.3.0"
	got := installCommand(panelURL(r), "/srv/apps", "it's $(id)", "tok")
	want := `docker run -d --name dockpilot-agent --restart unless-stopped -v /var/run/docker.sock:/var/run/docker.sock ` +
		`-v '/srv/apps:/srv/apps' ulilamry/dockotter:v2.3.0 agent --server='https://panel.test' --token=tok --name='it'\''s $(id)'`
	if got != want {
		t.Fatalf("install command:\n got %s\nwant %s", got, want)
	}

	if ref := agentImageRef("v2.3.0-rc1"); ref != "ulilamry/dockotter:v2.3.0-rc1" {
		t.Fatalf("prerelease panel suggests %q", ref)
	}
	for _, v := range []string{"dev", "v2.3.0-4-gabc123-dirty", "v2.3.0-rc1-4-gabc123"} {
		if ref := agentImageRef(v); ref != "ulilamry/dockotter:latest" {
			t.Fatalf("agentImageRef(%q) = %q", v, ref)
		}
	}
}

func TestPanelURL(t *testing.T) {
	for host, want := range map[string]string{
		"panel.test":     "https://panel.test",
		"10.0.0.5:8080":  "https://10.0.0.5:8080",
		"127.0.0.1:8080": "http://127.0.0.1:8080",
		"localhost:8080": "http://localhost:8080",
		"[::1]:8080":     "http://[::1]:8080",
	} {
		if got := panelURL(&http.Request{Host: host}); got != want {
			t.Errorf("panelURL(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestCleanName(t *testing.T) {
	if got, err := cleanName("  pemda-a "); err != nil || got != "pemda-a" {
		t.Fatalf("cleanName = %q, %v", got, err)
	}
	for name, message := range map[string]string{
		" ":                     "node name is required",
		strings.Repeat("a", 65): "node name must be 64 characters or fewer",
	} {
		_, err := cleanName(name)
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid || appErr.Message != message {
			t.Errorf("cleanName(%q) = %v, want %q", name, err, message)
		}
	}
}

func TestCleanBaseDir(t *testing.T) {
	for dir, want := range map[string]string{
		"":                "",
		" /www/wwwroot/ ": "/www/wwwroot",
		"/var/www":        "/var/www",
		"/srv//apps/./x":  "/srv/apps/x",
		"/home/deploy":    "/home/deploy",
	} {
		if got, err := cleanBaseDir(dir); err != nil || got != want {
			t.Errorf("cleanBaseDir(%q) = %q, %v, want %q", dir, got, err, want)
		}
	}
	for _, dir := range []string{
		"www", "/", "//", "/etc", "/etc/nginx", "/www/../etc", "/usr/local", "/var", "/var/lib/docker", "/var/run",
		"/www:/etc", "/www\n/x", "/proc/1/root",
	} {
		if got, err := cleanBaseDir(dir); err == nil {
			t.Errorf("cleanBaseDir(%q) = %q, want an error", dir, got)
		}
	}
}
