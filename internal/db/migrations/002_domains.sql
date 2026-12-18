-- Domain Providers (encrypted config per provider: cloudflare, caddy, nginx)
CREATE TABLE domain_providers (
    provider TEXT PRIMARY KEY,
    enabled INTEGER DEFAULT 0,
    config_json_enc TEXT NOT NULL,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- Managed Domains (bound to Panel when project_id IS NULL, or to a Project)
CREATE TABLE domains (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER,
    hostname TEXT UNIQUE NOT NULL,
    provider TEXT NOT NULL CHECK(provider IN ('cloudflare', 'caddy', 'nginx')),
    target_url TEXT NOT NULL,
    tls_mode TEXT DEFAULT 'auto' CHECK(tls_mode IN ('auto', 'off', 'custom')),
    websocket_enabled INTEGER DEFAULT 1,
    sse_enabled INTEGER DEFAULT 1,
    status TEXT DEFAULT 'pending' CHECK(status IN ('pending', 'active', 'error')),
    last_error TEXT,
    provider_record_id TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

CREATE INDEX idx_domains_project_id ON domains(project_id);
