-- Folder that holds the apps of a worker; empty uses PANEL_ALLOWED_BASE_DIR, which always applies to the local node
ALTER TABLE nodes ADD COLUMN base_dir TEXT NOT NULL DEFAULT '';
