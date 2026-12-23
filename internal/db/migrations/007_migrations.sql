-- Command that migrates the app's database, and the Compose service it runs in
ALTER TABLE projects ADD COLUMN migrate_service TEXT NOT NULL DEFAULT '';
ALTER TABLE projects ADD COLUMN migrate_command TEXT NOT NULL DEFAULT '';

-- off, manual (only on request), or auto (on every deployment, before the new version starts)
ALTER TABLE targets ADD COLUMN migrate_mode TEXT NOT NULL DEFAULT 'off';
