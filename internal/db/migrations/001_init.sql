-- 1. Users (Dashboard Authentication)
CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT DEFAULT 'admin',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 2. Sessions (Persistent HttpOnly Cookie Sessions)
CREATE TABLE sessions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL,
    token_hash TEXT UNIQUE NOT NULL,
    expires_at DATETIME NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

-- 3. Nodes (Multi-Server Future Readiness; id=1 is local)
CREATE TABLE nodes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT UNIQUE NOT NULL,
    is_local INTEGER DEFAULT 1,
    agent_token_hash TEXT,
    last_seen_at DATETIME,
    status TEXT DEFAULT 'online'
);

-- 4. Projects
CREATE TABLE projects (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT UNIQUE NOT NULL,
    slug TEXT UNIQUE NOT NULL,
    deploy_mode TEXT NOT NULL CHECK (deploy_mode IN ('build', 'pull', 'upload')),

    -- Location & Compose
    work_dir TEXT NOT NULL,
    compose_file TEXT DEFAULT 'docker-compose.yml',

    -- Git Configuration (mode 'build' or compose sync)
    git_repo_url TEXT,
    git_branch TEXT DEFAULT 'main',
    git_token_enc TEXT,
    webhook_secret TEXT NOT NULL,

    -- Registry Configuration (mode 'pull')
    registry_url TEXT,
    registry_user TEXT,
    registry_pass_enc TEXT,
    image_ref TEXT,

    -- Observability (File-based application logs)
    custom_log_path TEXT,
    log_parser_type TEXT DEFAULT 'plain' CHECK (log_parser_type IN ('plain', 'laravel', 'json')),

    -- Multi-server future readiness
    node_id INTEGER DEFAULT 1,

    status TEXT DEFAULT 'idle',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (node_id) REFERENCES nodes(id)
);

-- 5. Environment Variables (Encrypted per Project)
CREATE TABLE env_vars (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL,
    key TEXT NOT NULL,
    value_enc TEXT NOT NULL,
    is_secret INTEGER DEFAULT 1,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(project_id, key),
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

-- 6. Deployments (Build / Pull / Upload History & Rollback)
CREATE TABLE deployments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL,
    trigger_type TEXT NOT NULL,
    deploy_mode TEXT NOT NULL,
    commit_hash TEXT,
    commit_message TEXT,
    image_tag TEXT,
    status TEXT NOT NULL,
    log_file_path TEXT,
    started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    finished_at DATETIME,
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

CREATE INDEX idx_sessions_token_hash ON sessions(token_hash);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);
CREATE INDEX idx_env_vars_project_id ON env_vars(project_id);
CREATE INDEX idx_deployments_project_id ON deployments(project_id);
