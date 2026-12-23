-- Registries (image registries shared by projects; tokens are encrypted)
CREATE TABLE registries (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT UNIQUE NOT NULL,
    host TEXT NOT NULL,
    -- Used on the panel only. Never sent to a worker.
    push_user TEXT NOT NULL DEFAULT '',
    push_token_enc TEXT NOT NULL DEFAULT '',
    -- Used by every node that pulls, so it should only allow reading.
    pull_user TEXT NOT NULL DEFAULT '',
    pull_token_enc TEXT NOT NULL DEFAULT '',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- NULL keeps the login stored on the project itself (registry_url, registry_user, registry_pass_enc).
ALTER TABLE projects ADD COLUMN registry_id INTEGER REFERENCES registries(id);

CREATE INDEX idx_projects_registry_id ON projects(registry_id);
