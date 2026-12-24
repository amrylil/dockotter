-- 1 sends the Compose file of the repository to every target, instead of using the file on each server
ALTER TABLE projects ADD COLUMN compose_from_git INTEGER NOT NULL DEFAULT 0;

-- Encrypted Compose file of the commit a release ships; empty if the servers use their own file
ALTER TABLE releases ADD COLUMN compose_enc TEXT NOT NULL DEFAULT '';
