package domains

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
)

// ErrTunnelInUse indicates a tunnel that already runs on another server. Cloudflare may send a request to
// any server connected to a tunnel, so sharing one would answer with the wrong server's app.
var ErrTunnelInUse = errors.New("each server needs its own tunnel")

// placement is the tunnel that serves a Cloudflare domain and the DNS zone that holds its record.
type placement struct {
	tunnelID, zoneID string
}

func (p placement) client(m *Manager, cfg CloudflareConfig) (*CloudflareClient, error) {
	cfg.TunnelID, cfg.ZoneID = p.tunnelID, p.zoneID
	return NewCloudflareClient(cfg, m.httpClient)
}

// CheckTunnel returns ErrTunnelInUse if the tunnel of t already runs on another server.
func (m *Manager) CheckTunnel(ctx context.Context, t *db.Target) error {
	if t.TunnelID == "" {
		return nil
	}
	cfg, _, _, err := m.loadCloudflareConfig(ctx)
	if err != nil {
		return err
	}
	if t.NodeID > 1 && strings.EqualFold(t.TunnelID, cfg.TunnelID) {
		return fmt.Errorf("%w: this one is the panel's own tunnel", ErrTunnelInUse)
	}
	other, err := db.TunnelOnOtherNode(ctx, m.db, t)
	if err != nil {
		return err
	}
	if other != nil {
		return fmt.Errorf("%w: this one is used by target %s on another server", ErrTunnelInUse, other.Name)
	}
	return nil
}

// placementOf returns where the domains of a target belong. Without a target, that is the panel's own tunnel.
func (m *Manager) placementOf(ctx context.Context, cfg CloudflareConfig, targetID int64) (placement, error) {
	place := placement{tunnelID: cfg.TunnelID, zoneID: cfg.ZoneID}
	if targetID == 0 {
		return place, nil
	}
	target, err := db.GetTargetByID(ctx, m.db, targetID)
	if err != nil {
		return placement{}, fmt.Errorf("load target: %w", err)
	}
	place.zoneID = defaultString(target.ZoneID, cfg.ZoneID)
	if target.TunnelID == "" {
		if target.NodeID > 1 {
			return placement{}, fmt.Errorf("target %s has no Cloudflare tunnel; set its tunnel ID on the Targets page", target.Name)
		}
		return place, nil
	}
	if err := m.CheckTunnel(ctx, target); err != nil {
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

// TestTargetTunnel verifies that the tunnel serving a target's domains is connected and its zone reachable.
func (m *Manager) TestTargetTunnel(ctx context.Context, targetID int64) (string, error) {
	cfg, enabled, _, err := m.loadCloudflareConfig(ctx)
	if err != nil {
		return "", err
	}
	if !enabled {
		return "", ErrProviderDisabled
	}
	place, err := m.placementOf(ctx, cfg, targetID)
	if err != nil {
		return "", err
	}
	client, err := place.client(m, cfg)
	if err != nil {
		return "", err
	}
	return client.CheckRunning(ctx)
}

// applyCloudflare sets d up on its tunnel and zone, then removes it from the ones it was on before.
// On success it records the new place in d.
func (m *Manager) applyCloudflare(ctx context.Context, d *db.Domain) error {
	cfg, enabled, _, err := m.loadCloudflareConfig(ctx)
	if err != nil {
		return err
	}
	if !enabled {
		return ErrProviderDisabled
	}
	place, err := m.placementOf(ctx, cfg, d.TargetID)
	if err != nil {
		return err
	}
	client, err := place.client(m, cfg)
	if err != nil {
		return err
	}

	m.cfMu.Lock()
	defer m.cfMu.Unlock()
	recordID, err := client.UpsertDomain(ctx, d)
	if err != nil {
		return err
	}
	if old, ok := appliedPlacement(cfg, d); ok && old != place {
		oldClient, err := old.client(m, cfg)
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

// removeCloudflare removes d from where it was set up, and from where an unfinished sync may have put it.
func (m *Manager) removeCloudflare(ctx context.Context, d *db.Domain) error {
	cfg, enabled, _, err := m.loadCloudflareConfig(ctx)
	if err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	applied, wasApplied := appliedPlacement(cfg, d)
	wanted, wantedErr := m.placementOf(ctx, cfg, d.TargetID)

	m.cfMu.Lock()
	defer m.cfMu.Unlock()
	if !wasApplied {
		if wantedErr != nil {
			return nil // it could not have been set up anywhere
		}
		applied = wanted
	} else if wantedErr == nil && wanted != applied {
		client, err := wanted.client(m, cfg)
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
	client, err := applied.client(m, cfg)
	if err != nil {
		return err
	}
	return client.RemoveDomain(ctx, d.Hostname, d.ProviderRecordID)
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
