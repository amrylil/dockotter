# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0] - 2026-12-17

### Added
- Go module (`github.com/amrylil/dockpilot`), repository skeleton, `Makefile` (with SemVer `-ldflags` injection), `.gitignore`, and `.env.example`.
- Build/version metadata package (`internal/version`) and `panel version` / `--version` CLI subcommand.
- Environment configuration loader and fail-fast validator (`internal/config`), including 32-byte `PANEL_MASTER_KEY` parsing (hex/base64/raw) and runtime directory setup.
- AES-256-GCM encryption/decryption and secret masking helpers (`internal/crypto`) with unit tests.
- SQLite database connector (`modernc.org/sqlite` with WAL mode, foreign keys, and busy timeout), embedded migration runner (`001_init.sql` for `users`, `sessions`, `nodes`, `projects`, `env_vars`, `deployments`), local node seeding, and initial admin user bootstrap (`internal/db`).
- Base `chi` HTTP server (`internal/api`) with security headers, `GET /api/health` endpoint, and graceful shutdown (`cmd/panel/main.go`).
