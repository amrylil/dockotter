# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.3.0] - 2026-12-18

### Added
- `Executor` abstraction interface and `LocalExecutor` implementation (`internal/executor`) separating the control plane from host/Docker execution for future multi-server agent support.
- Docker Engine Go SDK client wrapper (`internal/docker/client.go`, `internal/docker/types.go`) listing live project containers by `com.docker.compose.project=<slug>` label with container summary stats.
- Streaming `docker compose -p <slug> -f <compose_file>` CLI runner (`internal/docker/compose.go`), `docker load` helper, and lifecycle stack actions (`internal/docker/actions.go`).
- Atomic `.env` file formatter and writer (`internal/docker/envfile.go`) with special-character escaping and `0600` permissions.
- `POST /api/projects/{id}/actions/{action}` endpoint (`internal/api/actions.go`) for `start`, `stop`, and `restart`, plus live `containers` & `container_summary` fields in `GET /api/projects` and `GET /api/projects/{id}` and `UpdateProjectStatus` helper (`internal/db/projects.go`).
- Unit tests (`internal/docker/envfile_test.go`) and live Docker Compose integration tests (`internal/docker/docker_integration_test.go`, `internal/api/integration_test.go`).

## [0.2.0] - 2026-12-17

### Added
- Persistent SQLite session authentication (`internal/db/auth.go`, `internal/api/auth.go`, `internal/api/middleware.go`) with HttpOnly cookies (`dockpilot_session`), `RequireAuth` middleware, and per-IP login rate limiting (`internal/api/ratelimit.go`).
- Host resource metrics collector (`internal/metrics`) via `gopsutil/v4` with short-lived caching and `GET /api/host/metrics`.
- Full Projects CRUD (`internal/db/projects.go`, `internal/api/projects.go`) with slug generation, path-traversal and symlink-escape validation (`internal/api/validate.go`), automatic `webhook_secret` generation/rotation, and AES-256-GCM encryption for `git_token` and `registry_pass`.
- Encrypted Environment Variables Vault (`internal/db/env_vars.go`, `internal/api/env_vars.go`) supporting bulk transactional updates (`PUT /api/projects/:id/env`) and masked/revealed retrieval (`GET /api/projects/:id/env`).
- End-to-end API integration tests (`internal/api/integration_test.go`) and metrics unit tests (`internal/metrics/metrics_test.go`).

## [0.1.0] - 2026-12-17

### Added
- Go module (`github.com/amrylil/dockpilot`), repository skeleton, `Makefile` (with SemVer `-ldflags` injection), `.gitignore`, and `.env.example`.
- Build/version metadata package (`internal/version`) and `panel version` / `--version` CLI subcommand.
- Environment configuration loader and fail-fast validator (`internal/config`), including 32-byte `PANEL_MASTER_KEY` parsing (hex/base64/raw) and runtime directory setup.
- AES-256-GCM encryption/decryption and secret masking helpers (`internal/crypto`) with unit tests.
- SQLite database connector (`modernc.org/sqlite` with WAL mode, foreign keys, and busy timeout), embedded migration runner (`001_init.sql` for `users`, `sessions`, `nodes`, `projects`, `env_vars`, `deployments`), local node seeding, and initial admin user bootstrap (`internal/db`).
- Base `chi` HTTP server (`internal/api`) with security headers, `GET /api/health` endpoint, and graceful shutdown (`cmd/panel/main.go`).
