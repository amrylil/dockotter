-- Targets (one place a project is deployed to: node, branch, folder, Compose name)
CREATE TABLE targets (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL,
    name TEXT NOT NULL,
    node_id INTEGER NOT NULL,
    branch TEXT NOT NULL,
    work_dir TEXT NOT NULL,
    compose_file TEXT NOT NULL,
    compose_name TEXT NOT NULL,
    -- The primary target mirrors the node, branch, folder, and slug stored on its project.
    is_primary INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (project_id, name),
    -- Two stacks sharing a Compose name on one host would replace each other's containers.
    UNIQUE (node_id, compose_name),
    -- Two targets sharing a folder would overwrite each other's .env.
    UNIQUE (project_id, node_id, work_dir),
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
    FOREIGN KEY (node_id) REFERENCES nodes(id)
);

CREATE UNIQUE INDEX idx_targets_primary ON targets(project_id) WHERE is_primary = 1;

-- Target Environment Variables (encrypted; override the project's shared values)
CREATE TABLE target_env_vars (
    target_id INTEGER NOT NULL,
    key TEXT NOT NULL,
    value_enc TEXT NOT NULL,
    is_secret INTEGER DEFAULT 1,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (target_id, key),
    FOREIGN KEY (target_id) REFERENCES targets(id) ON DELETE CASCADE
);

-- Releases (one push or deploy click; groups the deployments it started)
CREATE TABLE releases (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL,
    trigger_type TEXT NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

CREATE INDEX idx_releases_project_id ON releases(project_id);

ALTER TABLE deployments ADD COLUMN target_id INTEGER REFERENCES targets(id) ON DELETE SET NULL;
ALTER TABLE deployments ADD COLUMN release_id INTEGER REFERENCES releases(id) ON DELETE CASCADE;

CREATE INDEX idx_deployments_target_id ON deployments(target_id);
CREATE INDEX idx_deployments_release_id ON deployments(release_id);

-- Every existing project becomes a project with one target, keeping its Compose name and folder.
INSERT INTO targets (project_id, name, node_id, branch, work_dir, compose_file, compose_name, is_primary)
SELECT id, 'primary', COALESCE(node_id, 1), COALESCE(NULLIF(git_branch, ''), 'main'), work_dir,
       COALESCE(NULLIF(compose_file, ''), 'docker-compose.yml'), slug, 1
FROM projects;

UPDATE deployments
SET target_id = (SELECT id FROM targets WHERE targets.project_id = deployments.project_id);
