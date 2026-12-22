-- Deployment Steps (progress of each stage within one deployment)
CREATE TABLE deployment_steps (
    deployment_id INTEGER NOT NULL,
    position INTEGER NOT NULL,
    name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    error TEXT,
    started_at DATETIME,
    finished_at DATETIME,
    PRIMARY KEY (deployment_id, position),
    FOREIGN KEY (deployment_id) REFERENCES deployments(id) ON DELETE CASCADE
);
