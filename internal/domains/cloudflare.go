package domains

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/amrylil/dockpilot/internal/db"
)

// ErrTunnelInUse indicates a tunnel that already runs on another server. Cloudflare may send a request to
// any server connected to a tunnel, so sharing one would answer with the wrong server's app.
var ErrTunnelInUse = errors.New("each server needs its own tunnel")

// cloudflare is the provider that sends domains through a Cloudflare Tunnel.
type cloudflare struct {
	db         *sql.DB
	settings   settingsStore
	httpClient *http.Client
	// mu keeps two syncs from overwriting each other: a tunnel's rules are read, changed, and written back whole.
	mu sync.Mutex
}

func (c *cloudflare) load(ctx context.Context) (CloudflareConfig, savedState, error) {
	var cfg CloudflareConfig
	state, err := c.settings.load(ctx, ProviderCloudflare, &cfg)
	return cfg, state, err
}

func (c *cloudflare) Summary(ctx context.Context) (ProviderSummary, error) {
	cfg, state, err := c.load(ctx)
	if err != nil {
		return ProviderSummary{}, err
	}
	return ProviderSummary{
		Provider:    ProviderCloudflare,
		Enabled:     state.enabled,
		HasAPIToken: strings.TrimSpace(cfg.APIToken) != "",
		AccountID:   cfg.AccountID,
		TunnelID:    cfg.TunnelID,
		ZoneID:      cfg.ZoneID,
		APIBaseURL:  cfg.APIBaseURL,
		UpdatedAt:   state.updatedAt,
	}, nil
}

func (c *cloudflare) Configure(ctx context.Context, in SaveProviderInput) (any, error) {
	existing, _, _ := c.load(ctx) // saving again repairs a configuration that cannot be read
	next := CloudflareConfig{
		APIToken:   cmp.Or(strings.TrimSpace(in.APIToken), existing.APIToken),
		AccountID:  strings.TrimSpace(in.AccountID),
		TunnelID:   strings.TrimSpace(in.TunnelID),
		ZoneID:     strings.TrimSpace(in.ZoneID),
		APIBaseURL: strings.TrimSpace(in.APIBaseURL),
	}
	if in.ClearAPIToken {
		next.APIToken = ""
	}
	if in.Enabled && (next.APIToken == "" || next.AccountID == "" || next.TunnelID == "" || next.ZoneID == "") {
		return nil, errors.New("api_token, account_id, tunnel_id, and zone_id are required to enable cloudflare")
	}
	if next.TunnelID != "" && !strings.EqualFold(next.TunnelID, existing.TunnelID) {
		// Target tunnels are stored in lower case.
		if err := c.checkOtherNodes(ctx, &db.Target{TunnelID: strings.ToLower(next.TunnelID), NodeID: 1}); err != nil {
			return nil, err
		}
	}
	return next, nil
}

func (c *cloudflare) Test(ctx context.Context) (string, error) {
	cfg, _, err := c.load(ctx)
	if err != nil {
		return "", err
	}
	client, err := NewCloudflareClient(cfg, c.httpClient)
	if err != nil {
		return "", err
	}
	return client.TestConnection(ctx)
}

func (c *cloudflare) Preview(ctx context.Context, d *db.Domain) (PreviewResult, error) {
	cfg, _, err := c.load(ctx)
	if err != nil {
		return PreviewResult{}, err
	}
	place, err := c.placementOf(ctx, cfg, d.TargetID)
	if err != nil {
		return PreviewResult{}, err
	}
	raw, _ := json.MarshalIndent(map[string]any{
		"tunnel_ingress_rule": map[string]any{
			"hostname": d.Hostname,
			"service":  d.TargetURL,
		},
		"dns_cname_record": map[string]any{
			"type":    "CNAME",
			"name":    d.Hostname,
			"content": cmp.Or(strings.TrimSpace(place.tunnelID), "<tunnel-id>") + ".cfargotunnel.com",
			"proxied": true,
		},
	}, "", "  ")
	return PreviewResult{Provider: ProviderCloudflare, Format: "json", ConfigText: string(raw) + "\n"}, nil
}

// placement is the tunnel that serves a Cloudflare domain and the DNS zone that holds its record.
type placement struct {
	tunnelID, zoneID string
}

func (c *cloudflare) client(cfg CloudflareConfig, p placement) (*CloudflareClient, error) {
	cfg.TunnelID, cfg.ZoneID = p.tunnelID, p.zoneID
	return NewCloudflareClient(cfg, c.httpClient)
}

// checkTunnel returns ErrTunnelInUse if the tunnel of t already runs on another server.
func (c *cloudflare) checkTunnel(ctx context.Context, t *db.Target) error {
	if t.TunnelID == "" {
		return nil
	}
	cfg, _, err := c.load(ctx)
	if err != nil {
		return err
	}
	if t.NodeID > 1 && strings.EqualFold(t.TunnelID, cfg.TunnelID) {
		return fmt.Errorf("%w: this one is the panel's own tunnel", ErrTunnelInUse)
	}
	return c.checkOtherNodes(ctx, t)
}

// checkOtherNodes returns ErrTunnelInUse if a target on another server has the tunnel of t.
func (c *cloudflare) checkOtherNodes(ctx context.Context, t *db.Target) error {
	other, err := db.TunnelOnOtherNode(ctx, c.db, t)
	if err != nil {
		return err
	}
	if other != nil {
		return fmt.Errorf("%w: this one is used by target %s on another server", ErrTunnelInUse, other.Name)
	}
	return nil
}

// placementOf returns where the domains of a target belong. Without a target, that is the panel's own tunnel.
func (c *cloudflare) placementOf(ctx context.Context, cfg CloudflareConfig, targetID int64) (placement, error) {
	place := placement{tunnelID: cfg.TunnelID, zoneID: cfg.ZoneID}
	if targetID == 0 {
		return place, nil
	}
	target, err := db.GetTargetByID(ctx, c.db, targetID)
	if err != nil {
		return placement{}, fmt.Errorf("load target: %w", err)
	}
	place.zoneID = cmp.Or(target.ZoneID, cfg.ZoneID)
	if target.TunnelID == "" {
		if target.NodeID > 1 {
			return placement{}, fmt.Errorf("target %s has no Cloudflare tunnel; set its tunnel ID on the Targets page", target.Name)
		}
		return place, nil
	}
	if err := c.checkTunnel(ctx, target); err != nil {
		return placement{}, err
	}
	place.tunnelID = target.TunnelID
	return place, nil
}

// appliedPlacement returns where d was last set up, or false if it never was.
func appliedPlacement(cfg CloudflareConfig, d *db.Domain) (placement, bool) {
	switch {
	case d.AppliedTunnelID != "":
		return placement{tunnelID: d.AppliedTunnelID, zoneID: d.AppliedZoneID}, true
	case d.ProviderRecordID != "":
		// Set up before targets had tunnels, when there was only the panel's own.
		return placement{tunnelID: cfg.TunnelID, zoneID: cfg.ZoneID}, true
	default:
		return placement{}, false
	}
}

// testTunnelOf verifies that the tunnel serving a target's domains is connected and its zone reachable.
func (c *cloudflare) testTunnelOf(ctx context.Context, targetID int64) (string, error) {
	cfg, state, err := c.load(ctx)
	if err != nil {
		return "", err
	}
	if !state.enabled {
		return "", ErrProviderDisabled
	}
	place, err := c.placementOf(ctx, cfg, targetID)
	if err != nil {
		return "", err
	}
	client, err := c.client(cfg, place)
	if err != nil {
		return "", err
	}
	return client.CheckRunning(ctx)
}

// Apply sets d up on its tunnel and zone, then removes it from the ones it was on before.
// On success it records the new place in d.
func (c *cloudflare) Apply(ctx context.Context, d *db.Domain) error {
	cfg, state, err := c.load(ctx)
	if err != nil {
		return err
	}
	if !state.enabled {
		return ErrProviderDisabled
	}
	place, err := c.placementOf(ctx, cfg, d.TargetID)
	if err != nil {
		return err
	}
	client, err := c.client(cfg, place)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	recordID, err := client.UpsertDomain(ctx, d)
	if err != nil {
		return err
	}
	if old, ok := appliedPlacement(cfg, d); ok && old != place {
		oldClient, err := c.client(cfg, old)
		if err != nil {
			return err
		}
		if old.tunnelID != place.tunnelID {
			if err := ignoreGone(oldClient.removeTunnelIngress(ctx, d.Hostname)); err != nil {
				return fmt.Errorf("the domain moved, but its rule on the previous tunnel remains: %w", err)
			}
		}
		if old.zoneID != place.zoneID {
			if err := oldClient.deleteCNAME(ctx, d.Hostname, d.ProviderRecordID); err != nil {
				return fmt.Errorf("the domain moved, but its record in the previous zone remains: %w", err)
			}
		}
	}
	d.ProviderRecordID, d.AppliedTunnelID, d.AppliedZoneID = recordID, place.tunnelID, place.zoneID
	return nil
}

// Remove removes d from where it was set up, and from where an unfinished sync may have put it.
func (c *cloudflare) Remove(ctx context.Context, d *db.Domain) error {
	cfg, state, err := c.load(ctx)
	if err != nil {
		return err
	}
	if !state.enabled {
		return nil
	}
	applied, wasApplied := appliedPlacement(cfg, d)
	wanted, wantedErr := c.placementOf(ctx, cfg, d.TargetID)

	c.mu.Lock()
	defer c.mu.Unlock()
	if !wasApplied {
		if wantedErr != nil {
			return nil // it could not have been set up anywhere
		}
		applied = wanted
	} else if wantedErr == nil && wanted != applied {
		client, err := c.client(cfg, wanted)
		if err != nil {
			return err
		}
		if wanted.tunnelID != applied.tunnelID {
			if err := ignoreGone(client.removeTunnelIngress(ctx, d.Hostname)); err != nil {
				return fmt.Errorf("remove tunnel ingress: %w", err)
			}
		}
		if wanted.zoneID != applied.zoneID {
			if err := client.deleteCNAME(ctx, d.Hostname, ""); err != nil {
				return fmt.Errorf("delete dns cname record: %w", err)
			}
		}
	}
	client, err := c.client(cfg, applied)
	if err != nil {
		return err
	}
	return client.RemoveDomain(ctx, d.Hostname, d.ProviderRecordID)
}
