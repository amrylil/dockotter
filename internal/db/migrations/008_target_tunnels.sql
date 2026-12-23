-- Cloudflare Tunnel that runs on the target's server, and the DNS zone of its domains.
-- Empty uses the panel's own tunnel and zone.
ALTER TABLE targets ADD COLUMN tunnel_id TEXT NOT NULL DEFAULT '';
ALTER TABLE targets ADD COLUMN zone_id TEXT NOT NULL DEFAULT '';

-- Target whose tunnel serves the domain; NULL uses the panel's own tunnel
ALTER TABLE domains ADD COLUMN target_id INTEGER REFERENCES targets(id);
-- Where the domain was last set up, so it can be removed there after its tunnel changes
ALTER TABLE domains ADD COLUMN applied_tunnel_id TEXT NOT NULL DEFAULT '';
ALTER TABLE domains ADD COLUMN applied_zone_id TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_domains_target_id ON domains(target_id);
