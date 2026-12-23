package domains

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
)

func TestProxyProviders(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	database, err := db.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.Migrate(ctx, database); err != nil {
		t.Fatal(err)
	}
	m := NewManager(database, &config.Config{DataDir: dir, MasterKey: make([]byte, 32)}, slog.New(slog.DiscardHandler))

	for provider, extension := range map[string]string{ProviderCaddy: ".caddy", ProviderNginx: ".conf"} {
		t.Run(provider, func(t *testing.T) {
			d, err := db.CreateDomain(ctx, database, &db.Domain{
				Hostname: provider + ".example.com", Provider: provider, TargetURL: "http://127.0.0.1:3000", TLSMode: TLSModeAuto,
			})
			if err != nil {
				t.Fatal(err)
			}
			failed, err := m.ApplyDomain(ctx, d)
			if !errors.Is(err, ErrProviderDisabled) || failed.Status != "error" {
				t.Fatalf("a disabled provider: %+v, %v", failed, err)
			}

			// Settings of the other proxy are not kept.
			summary, err := m.SaveProvider(ctx, provider, SaveProviderInput{Enabled: true, AdminURL: "http://admin", DefaultSSLCert: "/cert", DefaultSSLKey: "/key"})
			if err != nil {
				t.Fatal(err)
			}
			if (summary.AdminURL != "") != (provider == ProviderCaddy) || (summary.DefaultSSLCert != "") != (provider == ProviderNginx) {
				t.Fatalf("unexpected settings: %+v", summary)
			}

			applied, err := m.ApplyDomain(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "proxy", provider, d.Hostname+extension)
			content, err := os.ReadFile(file)
			if err != nil || applied.Status != "active" || applied.ProviderRecordID != file {
				t.Fatalf("applied %+v, %v", applied, err)
			}
			preview, err := m.PreviewDomain(ctx, d)
			if err != nil || preview.TargetPath != file || preview.ConfigText != string(content) || !strings.Contains(preview.ConfigText, d.TargetURL) {
				t.Fatalf("the preview differs from the file: %+v, %v", preview, err)
			}

			if err := m.RemoveDomain(ctx, applied); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(file); !os.IsNotExist(err) {
				t.Fatalf("the file remains: %v", err)
			}
		})
	}
}
