package domains

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

func TestValidators(t *testing.T) {
	validHosts := []struct {
		in   string
		want string
	}{
		{"App.Example.COM", "app.example.com"},
		{"panel.my-vps.io.", "panel.my-vps.io"},
		{"sub1.sub2.domain.co.id", "sub1.sub2.domain.co.id"},
	}
	for _, tc := range validHosts {
		got, err := NormalizeAndValidateHostname(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("NormalizeAndValidateHostname(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	badHosts := []string{"", "localhost", "*.example.com", "bad;host.com", "foo/bar.com", "a b.example.com", "-bad.example.com"}
	for _, h := range badHosts {
		if _, err := NormalizeAndValidateHostname(h); err == nil {
			t.Errorf("expected error for invalid hostname %q", h)
		}
	}

	goodURLs := []struct {
		in   string
		want string
	}{
		{"http://127.0.0.1:8080/", "http://127.0.0.1:8080"},
		{"HTTPS://app.internal:3000", "https://app.internal:3000"},
	}
	for _, tc := range goodURLs {
		got, err := ValidateTargetURL(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ValidateTargetURL(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	badURLs := []string{"", "ftp://example.com", "http://127.0.0.1:8080;\n", "http://", "http://127.0.0.1:8080 { evil }"}
	for _, u := range badURLs {
		if _, err := ValidateTargetURL(u); err == nil {
			t.Errorf("expected error for invalid target_url %q", u)
		}
	}
}

func TestCloudflareClientLifecycle(t *testing.T) {
	var mu sync.Mutex
	ingress := []map[string]any{
		{"hostname": "existing.example.com", "service": "http://127.0.0.1:9000"},
		{"service": "http_status:404"},
	}
	dnsRecords := map[string]cfDNSRecord{}
	nextDNS := 1

	cfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-cf-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":1000,"message":"invalid token"}]}`))
			return
		}
		mu.Lock()
		defer mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/client/v4/accounts/acc-1/cfd_tunnel/tun-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  map[string]any{"id": "tun-1", "name": "prod-tunnel", "status": "healthy"},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/client/v4/accounts/acc-1/cfd_tunnel/tun-1/configurations":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"result":  map[string]any{"config": map[string]any{"ingress": ingress}},
			})

		case r.Method == http.MethodPut && r.URL.Path == "/client/v4/accounts/acc-1/cfd_tunnel/tun-1/configurations":
			var body struct {
				Config struct {
					Ingress []map[string]any `json:"ingress"`
				} `json:"config"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			ingress = body.Config.Ingress
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"config": body.Config}})

		case r.Method == http.MethodGet && r.URL.Path == "/client/v4/zones/zone-1/dns_records":
			name := r.URL.Query().Get("name")
			var matches []cfDNSRecord
			for _, rec := range dnsRecords {
				if rec.Name == name {
					matches = append(matches, rec)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": matches})

		case r.Method == http.MethodPost && r.URL.Path == "/client/v4/zones/zone-1/dns_records":
			var body cfDNSRecord
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = "dns-" + string(rune('0'+nextDNS))
			nextDNS++
			dnsRecords[body.ID] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": body})

		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/client/v4/zones/zone-1/dns_records/"):
			id := strings.TrimPrefix(r.URL.Path, "/client/v4/zones/zone-1/dns_records/")
			var body cfDNSRecord
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = id
			dnsRecords[id] = body
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": body})

		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/client/v4/zones/zone-1/dns_records/"):
			id := strings.TrimPrefix(r.URL.Path, "/client/v4/zones/zone-1/dns_records/")
			delete(dnsRecords, id)
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"id": id}})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer cfSrv.Close()

	client, err := NewCloudflareClient(CloudflareConfig{
		APIToken:   "test-cf-token",
		AccountID:  "acc-1",
		TunnelID:   "tun-1",
		ZoneID:     "zone-1",
		APIBaseURL: cfSrv.URL + "/client/v4",
	}, cfSrv.Client())
	if err != nil {
		t.Fatalf("NewCloudflareClient: %v", err)
	}

	ctx := context.Background()
	msg, err := client.TestConnection(ctx)
	if err != nil || !strings.Contains(msg, "prod-tunnel") {
		t.Fatalf("TestConnection failed: msg=%q err=%v", msg, err)
	}

	dom := &db.Domain{
		Hostname:  "app.example.com",
		TargetURL: "http://127.0.0.1:8080",
		TLSMode:   TLSModeAuto,
	}
	recID, err := client.UpsertDomain(ctx, dom)
	if err != nil || recID == "" {
		t.Fatalf("UpsertDomain failed: recID=%q err=%v", recID, err)
	}

	mu.Lock()
	// Must preserve existing rule, add app.example.com, and keep catch-all last.
	if len(ingress) != 3 || ingress[0]["hostname"] != "existing.example.com" || ingress[1]["hostname"] != "app.example.com" || ingress[2]["hostname"] != nil {
		t.Fatalf("unexpected tunnel ingress ordering: %+v", ingress)
	}
	if dnsRecords[recID].Content != "tun-1.cfargotunnel.com" || !dnsRecords[recID].Proxied {
		t.Fatalf("unexpected dns record: %+v", dnsRecords[recID])
	}
	mu.Unlock()

	if err := client.RemoveDomain(ctx, "app.example.com", recID); err != nil {
		t.Fatalf("RemoveDomain failed: %v", err)
	}

	mu.Lock()
	if len(ingress) != 2 || len(dnsRecords) != 0 {
		t.Fatalf("expected cleanup of ingress (%+v) and dns (%+v)", ingress, dnsRecords)
	}
	mu.Unlock()
}

func TestProxyRenderAndAtomicRollback(t *testing.T) {
	dom := &db.Domain{
		Hostname:         "panel.example.com",
		TargetURL:        "http://127.0.0.1:8090",
		TLSMode:          TLSModeOff,
		WebSocketEnabled: true,
		SSEEnabled:       true,
	}

	caddyText := RenderCaddyConfig(dom)
	if !strings.Contains(caddyText, "http://panel.example.com {") || !strings.Contains(caddyText, "flush_interval -1") {
		t.Fatalf("unexpected Caddy config:\n%s", caddyText)
	}

	dom.TLSMode = TLSModeCustom
	nginxText := RenderNginxConfig(dom, ProxyConfig{
		DefaultSSLCert: "/etc/ssl/cert.pem",
		DefaultSSLKey:  "/etc/ssl/key.pem",
	})
	if !strings.Contains(nginxText, "ssl_certificate /etc/ssl/cert.pem;") ||
		!strings.Contains(nginxText, "proxy_set_header Upgrade $http_upgrade;") ||
		!strings.Contains(nginxText, "proxy_buffering off;") {
		t.Fatalf("unexpected Nginx config:\n%s", nginxText)
	}

	sitesDir := filepath.Join(t.TempDir(), "sites")
	ctx := context.Background()

	// Write valid config without reload command.
	dest, err := ApplyProxyFile(ctx, sitesDir, "panel.example.com.conf", "initial-good", "", false)
	if err != nil {
		t.Fatalf("ApplyProxyFile initial failed: %v", err)
	}

	// Reload failure must roll back to previous file contents.
	if _, err := ApplyProxyFile(ctx, sitesDir, "panel.example.com.conf", "broken-new", "exit 1", true); err == nil {
		t.Fatal("expected reload error")
	}
	raw, err := os.ReadFile(dest)
	if err != nil || string(raw) != "initial-good" {
		t.Fatalf("expected rollback to initial-good, got %q (err=%v)", string(raw), err)
	}

	// Newly created file must be deleted on reload failure.
	if _, err := ApplyProxyFile(ctx, sitesDir, "fresh.example.com.conf", "broken-fresh", "exit 1", true); err == nil {
		t.Fatal("expected reload error for fresh file")
	}
	if _, err := os.Stat(filepath.Join(sitesDir, "fresh.example.com.conf")); !os.IsNotExist(err) {
		t.Fatalf("expected fresh file removal on rollback, stat err=%v", err)
	}

	if err := RemoveProxyFile(ctx, sitesDir, "panel.example.com.conf", "", false); err != nil {
		t.Fatalf("RemoveProxyFile failed: %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("expected file to be deleted")
	}
}
