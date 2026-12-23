-- What a release ships, so failed targets can be retried and later rolled back to the same version
ALTER TABLE releases ADD COLUMN branch TEXT NOT NULL DEFAULT '';
ALTER TABLE releases ADD COLUMN commit_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE releases ADD COLUMN commit_message TEXT NOT NULL DEFAULT '';
-- IMAGE_TAG requested for a pull deployment
ALTER TABLE releases ADD COLUMN image_tag TEXT NOT NULL DEFAULT '';
-- Image built on the panel, pinned by digest (repo:tag@sha256:...); empty until it is pushed
ALTER TABLE releases ADD COLUMN image TEXT NOT NULL DEFAULT '';

-- 'build' marks the row that builds a release's image on the panel; it has no target
ALTER TABLE deployments ADD COLUMN kind TEXT NOT NULL DEFAULT 'deploy';
