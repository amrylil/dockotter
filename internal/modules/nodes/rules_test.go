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

	r := httptest.NewRequest(http.MethodPost, "http://panel.test/api/nodes", nil)
	r.Header.Set("X-Forwarded-Proto", "https")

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
