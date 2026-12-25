# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [2.8.0] - 2026-12-25

Download a backup on the Backup page, then upgrade with `docker compose pull && docker compose up -d`. If `PANEL_VERSION` in `.env` names a fixed version, set it to `v2.8.0` first. From a version older than `v2.7.0`, read the notes under each version in between as well.

Workers can keep their `v2.7.0` agent. Only a worker that gets its own folder needs its agent installed again, with the command that the panel shows.

This release adds database migration `011`. Going back to `v2.7.0` works with the same database, but that version ignores the folders: apps outside `PANEL_ALLOWED_BASE_DIR` still deploy, but their folder is refused when you save it, and **Rotate token** shows a command without it.

### Added
- Each worker can keep its apps in its own folder, such as `/www/wwwroot` on a server with aaPanel. Set it when you add the node, or later with **Change folder**, which also issues a new token because the agent has to be installed again with that folder mounted. Nodes without a folder keep using `PANEL_ALLOWED_BASE_DIR`. Adds database migration `011`.

## [2.7.0] - 2026-12-24

There are no database migrations since `v2.6.0`, and workers can keep their `v2.6.0` agent. Upgrade with `docker compose pull && docker compose up -d`. If `PANEL_VERSION` in `.env` names a fixed version, set it to `v2.7.0` first. From an older version, read the notes under each version in between as well.

Going back to `v2.6.0` works with the same database, but that version cannot restore the new backup files.

### Added
- Backup page: download all data of the panel as one file, locked with a password of your choice, and restore it on the same panel or on a new server. The file also holds the master key, and restoring encrypts the secrets again with the one of the new server, so the old `.env` is not needed. A backup can be restored by the same or a newer version, and the replaced data is kept in the data folder.

## [2.6.0] - 2026-12-24

Back up the database, then upgrade with `docker compose pull && docker compose up -d`. If `PANEL_VERSION` in `.env` names a fixed version, set it to `v2.6.0` first. From `v2.3.2` or older, read the notes under `2.4.0` as well.

Workers can keep their `v2.5.0` agent until a project turns on the new option, which needs a `v2.6.0` agent on each of its servers.

This release adds database migration `010`. Going back to `v2.5.0` works with the same database, but that version ignores the option and uses the Compose file that is on each server.

### Added
- Projects that build on the panel can send the Compose file from the Git repository to every server, so it no longer has to be placed and edited on each one. The file belongs to the release: retries and rollbacks use the one of their version. The file in use is replaced only when the new version starts, and one written or changed on the server is backed up first. The option is off by default, in the project settings.

## [2.5.0] - 2026-12-24

There are no database migrations since `v2.4.0`, and workers can keep their `v2.4.0` agent. Upgrade with `docker compose pull && docker compose up -d`. If `PANEL_VERSION` in `.env` names a fixed version, set it to `v2.5.0` first. From `v2.3.2` or older, read the notes under `2.4.0` as well.

### Added
- `PANEL_PUBLIC_URL` closes the panel at its internet address: only webhooks and agents are served there, while the sign-in page, the UI, and the API need another way in, such as Tailscale. Webhook URLs and worker commands use that address. The README explains the setup. An existing `docker-compose.yml` needs the new `PANEL_PUBLIC_URL` line first.

## [2.4.0] - 2026-12-24

Back up the database, then upgrade the panel with `docker compose pull && docker compose up -d`. If `PANEL_VERSION` in `.env` names a fixed version, set it to `v2.4.0` first. From `v2.2.0` or older, follow the steps under `2.3.0`.

Workers can keep their `v2.3.0` agent, but only a `v2.4.0` agent insists on HTTPS. Before updating a worker, check the `--server` address of its agent. An agent that uses `http://` for another machine no longer starts after the update; recreate it with the `https://` address of the panel first.

This release adds database migration `009`. Going back to `v2.3.2` works with the same database, but that version ignores two-factor authentication, so the password alone is enough there.

### Added
- Two-factor authentication on the Account page, with any authenticator app and ten single-use recovery codes. It is off until a user turns it on.
- `panel reset-password --disable-2fa` also turns off two-factor authentication, for a lost phone.

### Changed
- Agents refuse to connect to a panel without HTTPS, before sending their token. Only `localhost` is exempt. An address without a scheme now means `https://`.
- The install command of a worker always uses `https://`, and the node page warns when the panel itself was opened without HTTPS.

## [2.3.2] - 2026-12-24

There are no database migrations since `v2.3.0`, and workers can keep their `v2.3.0` agent. Upgrade with `docker compose pull && docker compose up -d`. If `PANEL_VERSION` in `.env` names a fixed version, set it to `v2.3.2` first. From `v2.2.0` or older, follow the steps under `2.3.0`.

### Added
- Change your password on the new Account page, opened from the username in the header. Other sessions of the user end.
- `panel reset-password` gives a user who cannot sign in a new random password, also while the panel is running: `docker compose exec panel panel reset-password`. Do not run it on `v2.3.1` or older, which would start a second server instead.

### Changed
- The `panel` binary refuses unknown commands instead of starting the server. Without a command it still starts the server.
- New logo: an otter in the negative space of the letter D, in the sidebar, on the sign-in page, as the favicon and app icon, and in the README.

## [2.3.1] - 2026-12-24

Same code as `2.3.1-rc1` below, which lists the changes. There are no database migrations since `v2.3.0`, and workers can keep their `v2.3.0` agent.

Upgrading from `v2.3.0`: run `docker compose pull && docker compose up -d`. If `PANEL_VERSION` in `.env` names a fixed version, set it to `v2.3.1` first, or remove the line to follow new 2.x releases. From `v2.2.0` or older, follow the steps under `2.3.0`.

## [2.3.1-rc1] - 2026-12-24

A prerelease to try the reorganized backend on real servers. There are no database migrations since `v2.3.0`, and workers can keep their `v2.3.0` agent. To go back, set `PANEL_VERSION=v2.3.0` in `.env` and run `docker compose up -d`.

### Changed
- The API and agent code moved into one package per feature (`internal/modules`). URLs, requests, and the agent protocol are the same, and so are the responses, except for the two errors below.
- Every internal error of the API is now logged with its cause and the method and path of the request. Many were answered with status 500 without a trace in the log.
- Creating a folder with a malformed JSON body is answered with `invalid request payload`, like every other endpoint, instead of the internal decoding error.
- Saving a domain while its project or target cannot be read from the database is answered with status 500 and logged. It was reported as invalid input with status 400.

## [2.3.0] - 2026-12-23

This release also contains everything listed under `2.3.0-rc1` and `2.3.0-rc2` below. The image tags `v2` and `latest` now exist and point to it.

Upgrading from `v2.2.0`:

1. Back up `panel.db` first. The database is migrated on the first start and cannot be migrated back.
2. Remove `PANEL_VERSION=v2.2.0` from `.env`, because that version is not on Docker Hub, and download the new `docker-compose.yml`.
3. Update the agent on every worker together with the panel. `build` and `upload` deployments on a worker need it.
4. If your reverse proxy runs on another machine, set `PANEL_TRUSTED_PROXIES`.
5. Make sure the Compose files of `pull` projects deployed with an image tag use `${IMAGE_TAG}`.

Upgrading from a `2.3.0` prerelease: set `PANEL_VERSION=v2.3.0` in `.env`, or remove the line to follow new 2.x releases. There are no database migrations since `v2.3.0-rc1`. Workers can keep a prerelease agent, but need this version for the list of active containers.

### Added
- The Git branch of a `pull` project can be set when creating it and in its settings. Its own server always followed `main` unless the branch was filled in under another mode.
- The quick jump box can be used with the arrow keys, Enter, and Escape.
- The overview lists every active Docker container of the panel server or a worker, including those not started by Dockotter. Workers need an agent of this version for it; older agents get a message to update.
- The panel can be used in English or Indonesian. It starts in the language of the browser, and the ID/EN buttons in the header change it.
- The sign-in page has a button that shows or hides the password, and its fields are marked for password managers.

### Changed
- The sign-in page has a new layout with an animated drawing of a deployment, from push to every server. The animation stays still for people who prefer reduced motion.
- The panel uses the components and the "modern" theme of Flowbite v5, in dark and light mode, with a full-height sidebar. On phones the sidebar opens as a drawer that keeps the keyboard focus inside and closes with Escape.
- Pages use the full width of the window, and the Add project form and project settings are arranged in cards, with a summary of the new project and its next steps.

### Fixed
- The Add project form suggests a work directory inside `PANEL_ALLOWED_BASE_DIR`. It always suggested `/var/www`, which was refused when the panel allows another folder.

## [2.3.0-rc2] - 2026-12-23

Before upgrading, make sure the Compose files of `pull` projects deployed with an image tag use `${IMAGE_TAG}`. There are no database migrations since `v2.3.0-rc1`, and workers can keep their `v2.3.0-rc1` agent.

### Added
- `install.sh` asks how the panel will be opened: without a domain, through Cloudflare Tunnel, through Caddy with automatic HTTPS, or behind an existing Nginx or Apache, for which it writes a config file to install. Run it again to change the choice; the database, password, and master key are kept. Environment variables replace the questions in scripts.
- Deploy images built by GitHub Actions or GitLab CI: webhooks accept an `image_tag` for `pull` projects, so each commit is recorded and can be rolled back to, and `POST /api/webhooks/{github,gitlab}/{slug}/status` tells the workflow whether every server succeeded. See `docs/examples/github-actions-deploy.yml`.
- Optional `caddy` service and `PANEL_HOST_PORT` in `docker-compose.yml`. The installer offers another port when 8080 is taken.

### Changed
- `pull` deployments with an image tag fail if the Compose file does not use `IMAGE_TAG`. Previously they reported success while the old version kept running.
- `image_tag` must be a plain tag and is refused for projects that do not use `pull` mode, where it had no effect.
- `docker-compose.yml` passes the Cloudflare Tunnel token as an environment variable instead of a command argument. Setting `COMPOSE_PROFILES=tunnel` in `.env` replaces `--profile tunnel`, which still works.

### Fixed
- Rolling back a `pull` project to a deployment made without an image tag no longer uses the whole image reference as `IMAGE_TAG`, which broke the image name or kept the current version. Such deployments never recorded their version, so the rollback is now refused.
- A failed `install.sh`, for example with a version that does not exist, no longer leaves a half-finished installation with that version saved.
- Prerelease images are published with the `v` prefix, as documented. `v2.3.0-rc1` was published as `2.3.0-rc1`.

## [2.3.0-rc1] - 2026-12-23

Back up `panel.db` before upgrading: the database is migrated on first start and cannot be migrated back.

### Added
- Registries page: save GHCR, Docker Hub, or any HTTPS registry once, test its logins from any node, and select it in `build` and `pull` projects. Push and pull logins are separate, and the push login never leaves the panel. Adds the `registries` table.
- Deployment targets: a project can list several servers, each with its own branch, folder, Compose name, and environment values that override the shared ones. Existing projects get one primary target and keep their slug, folder, and webhook. Adds the `targets`, `target_env_vars`, and `releases` tables.
- One push deploys to every target that follows the pushed branch, in parallel. With a registry selected, a `build` project is built once on the panel, pushed under its commit tag, and pulled by digest, so all servers run the identical image and never receive the source code. The Compose file on each server must use the project's image.
- Retry only the failed targets of a release, roll back one target or a whole release, and choose a branch or a single target for **Deploy now**. New endpoints: `GET /api/projects/{id}/releases`, `POST /api/releases/{id}/retry`, and `POST /api/releases/{id}/rollback`.
- Database migrations: set a Compose service and command per project, then choose `off`, `manual`, or `auto` for each target. `auto` runs it with the new image before the new version starts; if it fails, the previous version keeps running. `manual` runs it with the **Run migration** button (`POST /api/targets/{id}/migrate`). Migrations are off by default, rollbacks never touch the database, and no backup is made. Workers need the updated agent.
- Cloudflare Tunnel per target: set a tunnel ID, and optionally a zone ID, on each target, then choose the target when attaching a domain. Each server must run its own `cloudflared`; a tunnel already used on another server is refused. **Test tunnel** (`POST /api/targets/{id}/tunnel/test`) checks that it is connected. All tunnels and zones use the panel's one Cloudflare API token and account.
- Deployment pipeline: each deployment records its steps with status, duration, and error, shown live above the build log and returned as `steps` by the deployment API. Adds the `deployment_steps` table; earlier deployments have no steps.
- Deployment matrix on the project page: the deployment history shows the result and duration of every step per target, grouped by release.
- Prebuilt `ulilamry/dockotter` images on Docker Hub for `amd64` and `arm64`, published by GitHub Actions on every version tag.
- `install.sh` to install the panel without cloning the repository, with a random master key and admin password.
- Optional `cloudflared` service in `docker-compose.yml`, started with `docker compose --profile tunnel up -d`.
- `PANEL_TRUSTED_PROXIES` to declare which reverse proxies (IPs or CIDRs) may set `X-Forwarded-For`. Defaults to loopback; `docker-compose.yml` also trusts `172.16.0.0/12`.

### Changed
- Deployments and rollbacks now watch the containers for about 10 seconds after `docker compose up` (20 at most) and are marked `failed` if a container crashes, keeps restarting, or is unhealthy. Previously they succeeded as soon as `up` returned. The new version stays in place; nothing is rolled back automatically.
- `docker-compose.yml` now pulls `ulilamry/dockotter:v2` instead of building. To build from source, add `-f docker-compose.build.yml`. Existing installs must remove `PANEL_VERSION=v2.2.0` from `.env`, because that version is not on Docker Hub.
- The worker command shown on the Nodes page is now a `docker run` command using the published image.
- **Update the agent on every worker together with the panel.** `build` and `upload` deployments on a remote node, and their rollbacks, need agent support added in this release. With an older agent they fail with a message asking to update it, before the running app is touched.
- `build` deployments on a remote node now need `git` and repository access on the worker, and fail if the workspace cannot be fast-forwarded. A workspace without a git repository is still built as is when `git_repo_url` is empty.

### Fixed
- Deleting a domain whose first Cloudflare sync failed no longer removes a DNS record that belongs to something else.
- Syncing several Cloudflare domains at the same time no longer loses tunnel rules.
- Webhooks for a deleted branch are ignored instead of starting a deployment.
- `pull` deployments on a remote node now log in to the registry. If a worker refuses the login stored on a project, the deployment continues with the logins already on that worker, as before.
- `build` deployments on a remote node now fetch the latest code and record the commit. Previously they, and webhooks, rebuilt whatever was already on the worker.
- Rollback on a remote node now restores the selected version in `build` and `upload` mode. Previously it reported success without restoring anything. Remote `upload` deployments made before this release have no snapshot and are refused as rollback targets.
- `upload` deployments on a remote node now re-tag the loaded image to `image_ref`.
- `upload` rollback now fails, instead of reporting success, when the image used by the Compose file cannot be determined.

### Security
- Workers no longer receive the webhook secret and encrypted tokens of a project along with Compose commands.
- Login rate limiting can no longer be bypassed by spoofing `X-Forwarded-For`, `X-Real-IP`, or `True-Client-IP`, or by rotating addresses within one IPv6 `/64`. If your reverse proxy runs on another machine, set `PANEL_TRUSTED_PROXIES`; otherwise all of its users share one login limit.

## [2.2.0] - 2026-12-19

### Added
- Directory picker in the project form and settings: browse folders under `PANEL_ALLOWED_BASE_DIR`, detect Compose files, and create folders (`GET` and `POST /api/fs/dirs`).

### Changed
- Renamed the product from DockPilot to Dockotter, with a new logo. Technical names such as the `dockpilot_session` cookie and image tags stay the same.

## [2.1.0] - 2026-12-19

### Added
- **Automatic Domain & SSL Management** (`internal/db/migrations/002_domains.sql`, `internal/db/domains.go`, `internal/domains/`, `internal/api/domains.go`):
  - Encrypted provider configuration store (`domain_providers`) protected by `PANEL_MASTER_KEY` (`AES-256-GCM`) for **Cloudflare Tunnel + DNS API**, **Caddy Reverse Proxy**, and **Nginx Reverse Proxy**.
  - **Cloudflare Zero Trust Tunnel & DNS** (`internal/domains/cloudflare.go`): test tunnel credentials (`TestConnection`), upsert Tunnel ingress rules while preserving existing rules and catch-all (`UpsertDomain`), manage proxied CNAME records (`<tunnel_id>.cfargotunnel.com`), and clean up rules/records on delete.
  - **Reverse Proxy Provisioner** (`internal/domains/proxy.go`): renders Caddy site blocks and Nginx virtual host blocks (including optional Custom TLS, WebSocket `Upgrade`/`Connection`, and unbuffered SSE settings), writes atomically to `sites_dir`, runs configurable reload commands, and rolls back automatically on reload error.
  - Strict FQDN (`NormalizeAndValidateHostname`) and upstream URL (`ValidateTargetURL`) validation to prevent config or path injection.
  - Authenticated API endpoints: `/api/domains/providers`, `/api/domains/providers/{provider}`, `/api/domains/providers/{provider}/test`, `/api/domains`, `/api/domains/{id}`, `/api/domains/{id}/sync`, and `/api/domains/{id}/preview`.
  - Automatic domain cleanup on project deletion (`DELETE /api/projects/{id}`).
- **Svelte 5 Admin Dashboard Domains UI** (`web/src/pages/Domains.svelte`, `AdminShell.svelte`, `ProjectDetail.svelte`):
  - `Domains` management page with `Attached domains` (bind domains to DockPilot Panel or any Project, preview generated snippets, re-sync, delete/force-delete) and `Provider settings` (save encrypted configs & test connectivity).
  - Embedded `Attached domains` summary card inside `ProjectDetail`.
- Unit & HTTP integration tests (`internal/domains/domains_test.go`, `internal/api/domains_test.go`).

## [2.0.0] - 2026-12-19

### Added
- **Multi-Server Agent Mode (Outbound WebSocket)**:
  - CLI subcommand split in `cmd/panel/main.go`: `panel server` (default control plane mode) and `panel agent --server=... --token=... [--name=...] [--data-dir=...]` (stateless worker mode without local SQLite or HTTP listener).
  - WebSocket Hub & Outbound Client (`internal/agent/protocol.go`, `hub.go`, `client.go`) built on `github.com/gorilla/websocket` supporting multiplexed unary RPCs, streaming line/log channels, chunked tarball forwarding (`LoadImage`), context cancellation (`cancel` frames), ping/pong heartbeats with SQLite `last_seen_at`/`status` tracking, and exponential backoff auto-reconnect.
  - `agent.RemoteExecutor` (`internal/agent/remote_executor.go`) and `executor.Resolver` (`internal/executor/resolver.go`) routing execution cleanly per `project.NodeID` across `api.Server` and `runner.Manager` (`build`, `pull`, `upload`, `rollback`, container actions, metrics, and SSE logs).
  - SemVer `MAJOR` handshake compatibility checks (`ParseMajor`, `CompatibleMajor` in `internal/version/version.go`) rejecting incompatible agents with HTTP `426 Upgrade Required`.
  - Node persistence & management API (`internal/db/nodes.go`, `internal/api/nodes.go`):
    - `GET /api/nodes`, `POST /api/nodes` (issues one-time raw `agent_token` + copyable install command while storing SHA-256 hash), `POST /api/nodes/{id}/rotate-token`, `DELETE /api/nodes/{id}` (protects local node and prevents deleting nodes in use), `GET /api/nodes/{id}/metrics`, `GET /api/host/metrics?node_id=...`, and `GET /ws/agent`.
  - Multi-Node Web UI (`web/src/pages/Nodes.tsx`, `Layout.tsx`, `ProjectForm.tsx`, `Settings.tsx`, `Overview.tsx`) for managing cluster nodes, viewing live remote telemetry, issuing/rotating agent tokens, and assigning projects to target nodes.
- Unit & integration tests (`internal/version/version_test.go`, `internal/agent/agent_test.go`, `internal/api/nodes_test.go`).

## [1.0.0] - 2026-12-19

### Added
- Complete React + TypeScript + Vite + Tailwind CSS v4 Web UI (`web/src/`):
  - Session-authenticated `Login` and responsive `Layout` shell with live host online status and panel SemVer display (`GET /api/health`).
  - `Overview` dashboard with live host metrics polling (`CPU`, `RAM`, `Disk`, `Uptime`), project search, container counts, and quick Deploy/Upload/Logs actions.
  - `ProjectForm` & `Settings` supporting dynamic mode fields (`build` / `pull` / `upload`), GitHub & GitLab webhook URL/secret copy and rotation, custom log parser selection, and Danger Zone deletion.
  - `ProjectDetail` with lifecycle actions (`Deploy Now`, `Upload Image`, `Start`, `Stop`, `Restart`), live container table, deployment history, and rollback confirmation modal.
  - `EnvEditor` with bidirectional Key-Value Table (secret masking/reveal) and Bulk `.env` Paste editor.
  - `Logs` & `TerminalLogViewer` powered by `useSSE` (Build Logs, Container Logs, and App Logs) featuring `All` / `Error Only`, keyword search, `Auto-scroll`, `Pause`/`Resume`, `.log` download, and expand/collapse stack trace rendering for Laravel logs.
  - `UploadModal` implementing Cloudflare-safe 50 MiB chunked tarball upload (`init` / `chunk` / `complete`) with real-time progress bar and cancellation.
- Embedded frontend asset serving (`web/embed.go`, `internal/api/spa.go`) with SPA history fallback and strict `404` JSON responses for unknown `/api/*` paths.
- Multi-stage `Dockerfile` (Node 22 UI build → static Go 1.27 build with SemVer `-ldflags` → Alpine 3.21 runtime with `docker-cli`, `docker-cli-compose`, and `git`), `.dockerignore`, and production `docker-compose.yml`.

## [0.5.0] - 2026-12-19

### Added
- SSE streaming infrastructure (`internal/api/sse.go`) with proxy-safe headers (`X-Accel-Buffering: no`), 15s keep-alive heartbeats, and context cancellation cleanup.
- Unified log parsing and tailing engine (`internal/logtail`):
  - `types.go` & `parser.go`: `plain`, `json`, and stateful multi-line `laravel` stack-trace parser (`LaravelParser`), plus `all`/`error` and keyword filtering (`ERROR`, `FATAL`, `PANIC`, `Exception`, `500`, `Traceback`).
  - `container.go`: Docker SDK `ContainerLogs` streaming with project ownership verification and `stdcopy.StdCopy` demultiplexing for non-TTY containers.
  - `file.go`: real-time file tailer powered by `fsnotify` + fallback polling with truncation and inode rotation recovery.
- Wired `StreamContainerLogs` and `StreamFileLogs` into `Executor` / `LocalExecutor` (`internal/executor`) and exposed 3 live SSE endpoints (`internal/api/logs.go`):
  - `GET /api/deployments/{id}/logs/stream` (historical replay and seamless live backlog-to-broker streaming)
  - `GET /api/projects/{id}/containers/{containerId}/logs/stream`
  - `GET /api/projects/{id}/applog/stream`
- Unit tests (`internal/logtail/parser_test.go`, `internal/logtail/file_test.go`) and real HTTP/Docker SSE integration tests (`internal/api/logs_test.go`).

## [0.4.0] - 2026-12-18

### Added
- Deployment persistence layer (`internal/db/deployments.go`) with paginated deployment history, metadata updates, and transactional startup recovery for interrupted `pending`/`running` jobs.
- Asynchronous deployment runner (`internal/runner/manager.go`, `internal/runner/logbroker.go`) with per-project serialization locks, global concurrency limit, persistent file logging (`deployment-<id>.log`), and in-memory log pub/sub broker.
- Three deployment execution modes plus rollback:
  - `build` (`internal/runner/mode_build.go`): git clone/pull with secure temporary `GIT_ASKPASS`, commit metadata capture, `.env` injection, `docker compose build`, local rollback snapshot tagging, and `compose up -d`.
  - `pull` (`internal/runner/mode_pull.go`): isolated temporary `DOCKER_CONFIG` registry login, `IMAGE_TAG` overrides, `compose pull`, and `compose up -d`.
  - `upload` (`internal/runner/mode_upload.go`, `internal/api/upload.go`): single streaming upload and Cloudflare-safe chunked upload (`init` / `chunk` / `complete`), `.tar`/`.tar.gz` inspection, `docker load`, snapshot tagging, and `compose up -d --no-build`.
  - `rollback` (`internal/runner/rollback.go`, `internal/api/deploy.go`): rollback across `pull`, `upload`, and `build` modes.
- Docker image helpers (`internal/docker/image.go`) for tagging, inspection, Compose image discovery, and isolated `docker login`.
- Public GitHub (`X-Hub-Signature-256`) and GitLab (`X-Gitlab-Token`) webhook receivers (`internal/webhook/`, `internal/api/webhooks.go`) with constant-time verification and branch filtering.
- Unit and E2E integration tests (`internal/webhook/webhook_test.go`, `internal/runner/runner_test.go`, `internal/api/integration_test.go`).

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
