# Implementation Plan: DockPilot — Lightweight Self-Hosted PaaS & CI/CD Control Panel

Dokumen ini adalah rencana implementasi terstruktur dan granular untuk membangun **DockPilot** berdasarkan rancangan di [blueprint-self-hosted-paas-ci-cd-control-panel-go.md](./blueprint-self-hosted-paas-ci-cd-control-panel-go.md).

## 1. Ringkasan Proyek

* **Target v1.0 (Tahap 0 – Tahap 5):** Control Panel PaaS & CI/CD ringan untuk **single-server Linux** berbasis single binary **Go** (`CGO_ENABLED=0`), embedded **React + Vite + Tailwind** SPA, database **SQLite (WAL mode)**, dan integrasi langsung ke **Docker Socket** (`/var/run/docker.sock`) dengan estimasi konsumsi RAM idle ~20–50 MB.
* **Kesiapan v2.0 (Tahap 6):** Pemisahan kontrak `Executor` sejak awal agar mode **Multi-Server Agent** (outbound WebSocket dari node ke Control Plane tanpa SSH/IP publik) dapat ditambahkan tanpa merombak API maupun UI.

---

## 2. Keputusan Arsitektur & Standar Teknis (Dikunci Sebelum Tahap 0)

> Keputusan default berikut dapat disesuaikan sebelum eksekusi Tahap 0 dimulai:

| Komponen | Keputusan Teknis | Alasan & Catatan |
| --- | --- | --- |
| **Module & Binary** | `dockpilot` (Go 1.22+, `CGO_ENABLED=0`) | Single static binary, cross-compile mudah. |
| **HTTP Router** | `github.com/go-chi/chi/v5` | Ringan, idiomatik `net/http`, bersih untuk SSE & `//go:embed`. |
| **Database** | SQLite via `modernc.org/sqlite` (pure Go) | Tanpa CGO; jalankan `PRAGMA journal_mode=WAL`, `PRAGMA foreign_keys=ON`, `PRAGMA busy_timeout=5000`, `SetMaxOpenConns(1)` untuk keamanan write. |
| **Autentikasi** | HttpOnly Session Cookie (`SameSite=Lax`, `Secure` via env) + `bcrypt` | Browser `EventSource` (SSE) tidak mendukung header `Authorization: Bearer`. Bootstrap admin pertama lewat `PANEL_ADMIN_USER` & `PANEL_ADMIN_PASS` saat tabel `users` kosong. |
| **Enkripsi Secret** | AES-256-GCM dengan nonce acak per record | Kunci dari `PANEL_MASTER_KEY` (32-byte raw / 64-char hex / base64, divalidasi fail-fast saat startup). |
| **Docker & Compose** | Selalu gunakan `docker compose -p <project.slug> -f <compose_file>` | Menjamin label `com.docker.compose.project=<slug>` terpasang sehingga container milik project terdeteksi akurat via Docker SDK. |
| **Keamanan Path & Secret** | Allowlist `PANEL_ALLOWED_BASE_DIR` (default `/var/www`) | Cegah path traversal pada `work_dir` & `custom_log_path`. Penulisan `.env` atomic (`chmod 0600`). Token Git via temporary `GIT_ASKPASS`/header; login registry via temporary `DOCKER_CONFIG` per-job. |
| **Upload Tarball** | Streaming ke disk + dukungan **chunked upload** (~50 MB/chunk) | Menembus limit 100 MB per request pada Cloudflare Tunnel tanpa memakan RAM besar. |
| **Abstraksi Multi-Server** | Interface Go `Executor` sejak Tahap 2 | `LocalExecutor` untuk v1.0, siap ditukar/ditambah `RemoteAgentExecutor` pada Tahap 6. |
| **Versioning (SemVer)** | **Semantic Versioning 2.0.0 (`vMAJOR.MINOR.PATCH`)** + Git tags + `CHANGELOG.md` (Keep a Changelog) | `MAJOR`: perubahan arsitektur / breaking change (`v1.0.0` rilis stabil pertama, `v2.0.0` Multi-Server Agent); `MINOR`: fitur baru backward-compatible (termasuk milestone pre-release `v0.1.0`–`v0.5.0`); `PATCH`: bugfix/security patch. Versi di-inject saat build ke `internal/version` (`Version`, `Commit`, `BuildDate`) via Go `-ldflags`, terekspos di CLI (`panel version`), `GET /api/health`, UI footer/sidebar, dan tag Docker image (`dockpilot:vX.Y.Z` + `:latest`). |

---

## 3. Roadmap Versi (SemVer)

| Tahap | Versi Tag | Fokus Milestone |
| --- | --- | --- |
| **Tahap 0** | `v0.1.0` | Core Foundation (Config, Crypto, SQLite WAL, Healthcheck, Version Info) |
| **Tahap 1** | `v0.2.0` | Auth Session Cookie, Host Metrics, CRUD Projects & Env Vault |
| **Tahap 2** | `v0.3.0` | Docker Engine SDK, Compose Wrapper & Abstraksi `Executor` |
| **Tahap 3** | `v0.4.0` | Deployment Runner (3 Mode), Chunked Upload, Rollback & Webhooks |
| **Tahap 4** | `v0.5.0` | Unified Real-Time Log Engine (SSE: Build, Container, Laravel/Custom File) |
| **Tahap 5** | `v1.0.0` | Embedded Web UI, Single-Binary & Production Docker Packaging (Stable v1) |
| **Tahap 6** | `v2.0.0` | Multi-Server Agent Mode via Outbound WebSocket (Opsional / Fase 2) |

---

## 4. Pemecahan Detail Per Tahap

---

### Tahap 0 (`v0.1.0`) — Fondasi Project, Konfigurasi & Database Core

**Tujuan:** Kerangka repository Go siap dijalankan, konfigurasi env tervalidasi saat startup, enkripsi AES-256-GCM teruji, dan SQLite `panel.db` bermigrasi otomatis.

#### 0.1 Inisialisasi Struktur Repo & Tooling
- [x] Inisialisasi `go.mod` dengan nama module `github.com/amrylil/dockpilot` (Go 1.22+).
- [x] Buat struktur direktori:
  - `cmd/panel/main.go`
  - `internal/api/`
  - `internal/config/`
  - `internal/crypto/`
  - `internal/db/`
  - `internal/docker/`
  - `internal/executor/`
  - `internal/logtail/`
  - `internal/metrics/`
  - `internal/runner/`
  - `internal/version/` (`Version`, `Commit`, `BuildDate`, default `"dev"`)
  - `internal/webhook/`
  - `web/` (placeholder untuk frontend)
- [x] Tambahkan `Makefile` (target `dev`, `test`, `build`, `lint`, dengan injeksi `-ldflags` untuk `VERSION` dari `git describe --tags --always --dirty`, `COMMIT`, dan `BUILD_DATE`), `.gitignore`, `.env.example`, serta `CHANGELOG.md` (format Keep a Changelog).

#### 0.2 Konfigurasi Aplikasi (`internal/config`)
- [x] Definisikan struct `Config` dari environment variables:
  - `PANEL_PORT` (default `8080`)
  - `PANEL_DB_PATH` (default `./data/panel.db`)
  - `PANEL_DATA_DIR` (default `./data`)
  - `PANEL_MASTER_KEY` (wajib, 32-byte key dalam format hex/base64)
  - `PANEL_ALLOWED_BASE_DIR` (default `/var/www`)
  - `PANEL_ADMIN_USER` & `PANEL_ADMIN_PASS` (untuk bootstrap admin pertama jika DB kosong)
  - `PANEL_COOKIE_SECURE` (default `false` untuk dev lokal, `true` di produksi HTTPS)
  - `PANEL_SESSION_TTL` (default `168h` / 7 hari)
- [x] Implementasikan validasi fail-fast saat startup (tolak jika `PANEL_MASTER_KEY` kosong atau panjang byte bukan 32 byte) dan pastikan direktori `PANEL_DATA_DIR`, `logs/`, dan `uploads/` terbuat otomatis.

#### 0.3 Paket Kriptografi (`internal/crypto`)
- [x] Implementasikan `Encrypt(plaintext string, key []byte) (string, error)` menggunakan AES-256-GCM dengan nonce 12-byte acak (`crypto/rand`), di-encode sebagai base64 (`nonce || ciphertext`).
- [x] Implementasikan `Decrypt(encoded string, key []byte) (string, error)`.
- [x] Tambahkan helper `MaskSecret(value string) string` untuk kebutuhan tampilan UI/API.
- [x] Tulis unit test: round-trip encrypt/decrypt, string kosong, key salah, dan ciphertext yang dimodifikasi (tampered).

#### 0.4 Database SQLite & Migration Runner (`internal/db`)
- [x] Buka koneksi SQLite menggunakan `modernc.org/sqlite` dengan `SetMaxOpenConns(1)` dan PRAGMA wajib:
  - `PRAGMA journal_mode=WAL;`
  - `PRAGMA foreign_keys=ON;`
  - `PRAGMA busy_timeout=5000;`
- [x] Buat tabel `schema_migrations` dan migration runner idempoten saat startup.
- [x] Buat file migrasi awal `001_init.sql` berisi 5 tabel sesuai blueprint (+ tabel `sessions` jika session disimpan di DB):
  - `users` (`id`, `username`, `password_hash`, `role`, `created_at`)
  - `projects` (`id`, `name`, `slug`, `deploy_mode`, `work_dir`, `compose_file`, `git_repo_url`, `git_branch`, `git_token_enc`, `webhook_secret`, `registry_url`, `registry_user`, `registry_pass_enc`, `image_ref`, `custom_log_path`, `log_parser_type`, `node_id`, `status`, `created_at`, `updated_at`)
  - `env_vars` (`id`, `project_id`, `key`, `value_enc`, `is_secret`, `updated_at`)
  - `deployments` (`id`, `project_id`, `trigger_type`, `deploy_mode`, `commit_hash`, `commit_message`, `image_tag`, `status`, `log_file_path`, `started_at`, `finished_at`)
  - `nodes` (`id`, `name`, `is_local`, `agent_token_hash`, `last_seen_at`, `status`)
- [x] Seed default local node (`id=1`, `name='local'`, `is_local=1`, `status='online'`) secara idempoten.
- [x] Implementasikan bootstrap user admin pertama jika `SELECT COUNT(*) FROM users` == 0 (dengan hash `bcrypt`).

#### 0.5 HTTP Server Dasar, Versi & Graceful Shutdown (`cmd/panel/main.go`, `internal/api`)
- [x] Tambahkan subcommand/flag `panel version` / `--version` yang mencetak `Version`, `Commit`, dan `BuildDate` dari `internal/version`.
- [x] Setup router `chi` dengan middleware standar (`RequestID`, `RealIP`, `Logger`, `Recoverer`, security headers).
- [x] Buat endpoint `GET /api/health` yang mengecek ping SQLite dan mengembalikan JSON status beserta `version`, `commit`, dan `build_date`.
- [x] Implementasikan graceful shutdown menangkap `SIGINT` / `SIGTERM` dengan `http.Server.Shutdown` timeout.

#### Verifikasi Tahap 0 (`v0.1.0`)
- [x] `go test ./internal/crypto ./internal/db ./internal/config` lulus semua.
- [x] Menjalankan `go run ./cmd/panel` membuat file `panel.db` dengan 5 tabel + 1 node lokal + 1 admin awal.
- [x] `curl http://localhost:8080/api/health` mengembalikan HTTP `200 OK` beserta field versi, dan `panel version` menampilkan metadata build.
- [x] Update `CHANGELOG.md` dan buat Git tag `v0.1.0`.

---

### Tahap 1 (`v0.2.0`) — Autentikasi, Host Metrics & Manajemen Project + Env Vault

**Tujuan:** Seluruh endpoint CRUD data dan statistik host berjalan aman di balik autentikasi session cookie.

#### 1.1 Autentikasi & Session Management (`internal/api/auth.go`, `internal/api/middleware.go`)
- [x] Tambahkan migrasi/store session (tabel `sessions` di SQLite dengan `token_hash`, `user_id`, `expires_at` agar tetap persisten meski panel restart).
- [x] Implementasikan `POST /api/auth/login` (verifikasi `bcrypt`, set HttpOnly cookie `dockpilot_session`, `SameSite=Lax`, `Path=/`).
- [x] Implementasikan `POST /api/auth/logout` (hapus session dari DB dan expire cookie).
- [x] Implementasikan `GET /api/auth/me` (kembalikan profil user aktif tanpa `password_hash`).
- [x] Implementasikan middleware `RequireAuth` untuk melindungi seluruh endpoint privat `/api/*`.
- [x] Tambahkan rate limiter sederhana per-IP pada `POST /api/auth/login` untuk mencegah brute-force.

#### 1.2 Host Metrics Collector (`internal/metrics`)
- [x] Integrasikan `github.com/shirou/gopsutil/v4` (CPU, Mem, Disk, Host).
- [x] Kumpulkan metrik: CPU usage %, RAM (used, total, percent), Disk pada root `/` dan `PANEL_DATA_DIR` (used, total, percent), host uptime, hostname, OS/arch.
- [x] Tambahkan short-lived cache (1–2 detik) agar polling UI tidak membebani CPU.
- [x] Expose endpoint `GET /api/host/metrics`.

#### 1.3 CRUD Projects (`internal/db/projects.go`, `internal/api/projects.go`)
- [x] Implementasikan query layer DB & HTTP handlers:
  - `GET /api/projects`
  - `POST /api/projects`
  - `GET /api/projects/:id`
  - `PUT /api/projects/:id`
  - `DELETE /api/projects/:id`
- [x] Validasi input project:
  - `name` wajib & unik; `slug` auto-generate dari `name` (atau divalidasi `^[a-z0-9][a-z0-9-]*$`) dan unik.
  - `deploy_mode` hanya `build` | `pull` | `upload`.
  - `log_parser_type` hanya `plain` | `laravel` | `json`.
  - `compose_file` default `docker-compose.yml` (cegah `..` keluar dari `work_dir`).
- [x] Validasi keamanan path (`work_dir` dan `custom_log_path`):
  - Bersihkan dengan `filepath.Clean` & resolve symlink jika direktori/file sudah ada.
  - Tolak jika berada di luar `PANEL_ALLOWED_BASE_DIR` (cegah path traversal seperti `/etc/shadow`).
- [x] Auto-generate `webhook_secret` acak (32-byte hex) saat create (+ opsi rotate secret saat update).
- [x] Enkripsi `git_token_enc` dan `registry_pass_enc` menggunakan `internal/crypto` saat simpan; pada response `GET`, **jangan** kirim plaintext secret (kirim flag `has_git_token` dan `has_registry_pass`, dan pada `PUT` biarkan nilai lama jika field dikosongkan/tidak diubah).

#### 1.4 Encrypted Env Vars Vault (`internal/db/env_vars.go`, `internal/api/env_vars.go`)
- [x] Implementasikan `GET /api/projects/:id/env`:
  - Kembalikan daftar env var terurut berdasarkan `key`.
  - Dekripsi `value_enc` untuk admin terautentikasi (dukung parameter `?reveal=true|false`; jika `false` dan `is_secret=1`, kembalikan nilai masked).
- [x] Implementasikan `PUT /api/projects/:id/env`:
  - Terima array `{ key, value, is_secret }` untuk bulk save/replace dalam **1 transaksi SQLite**.
  - Validasi nama key sesuai standar env (`^[A-Za-z_][A-Za-z0-9_]*$`).
  - Enkripsi setiap `value` ke `value_enc` dengan AES-256-GCM sebelum disimpan.

#### Verifikasi Tahap 1 (`v0.2.0`)
- [x] Integration test Go (`httptest` + SQLite temp) mencakup:
  - Login valid/invalid, akses endpoint tanpa cookie ditolak (`401`), logout membatalkan session.
  - `GET /api/host/metrics` mengembalikan angka valid.
  - Full CRUD project + penolakan path traversal (`work_dir=/etc`).
  - Simpan bulk env vars, pastikan di DB tersimpan terenkripsi, dan `GET` mengembalikan nilai terdekripsi dengan benar.
- [x] Update `CHANGELOG.md` dan buat Git tag `v0.2.0`.

---

### Tahap 2 (`v0.3.0`) — Integrasi Docker Engine, Compose Wrapper & Abstraksi Executor

**Tujuan:** Panel dapat membaca status container live dan mengontrol lifecycle stack Docker Compose dengan aman.

#### 2.1 Abstraksi Interface `Executor` (`internal/executor`)
- [x] Definisikan Go interface `Executor` sebagai kontrak abstrak antara Control Plane dan mesin eksekusi:
  - `ListContainers(ctx, projectSlug)`
  - `ProjectAction(ctx, project, action)`
  - `WriteEnvFile(ctx, workDir, envVars)`
  - `ComposeBuild`, `ComposePull`, `ComposeUp`, `LoadImage`
  - `StreamContainerLogs`, `StreamFileLogs`
  - `HostMetrics(ctx)`
- [x] Implementasikan `LocalExecutor` untuk v1.0 yang mendelegasikan ke `internal/docker`, `internal/logtail`, dan `internal/metrics`.

#### 2.2 Docker SDK Client Wrapper (`internal/docker/client.go`)
- [x] Inisialisasi Docker Go SDK client (`client.FromEnv` + `WithAPIVersionNegotiation()`).
- [x] Implementasikan `ListProjectContainers(ctx, slug string)`:
  - Filter container dengan label `com.docker.compose.project=<slug>` (`All: true` agar container yang stopped/exited tetap terlihat).
  - Kembalikan informasi terstruktur: `id`, `name`, `service`, `image`, `state` (`running`/`exited`/`restarting`), `status`, `ports`, `created_at`.
- [x] Perkaya response `GET /api/projects` dan `GET /api/projects/:id` dengan daftar container live & ringkasan status.

#### 2.3 Container & Stack Control (`internal/docker/actions.go`, `internal/api/actions.go`)
- [x] Implementasikan endpoint `POST /api/projects/:id/actions/:action` untuk action `start`, `stop`, `restart` (tolak action lain dengan `400`).
- [x] Jalankan `docker compose -p <slug> -f <compose_file> start|stop|restart` di `work_dir` (validasi keberadaan `work_dir` dan `compose_file`).
- [x] Perbarui status di tabel `projects` (`running` / `idle` / `error`) sesuai hasil eksekusi dan state container aktual.

#### 2.4 Compose CLI Runner & Atomic `.env` Writer (`internal/docker/compose.go`, `internal/docker/envfile.go`)
- [x] Implementasikan wrapper `os/exec` untuk `docker compose -p <slug> -f <compose_file> <args...>`:
  - Set `cmd.Dir = project.WorkDir`.
  - Stream `stdout` dan `stderr` line-by-line secara bersamaan ke callback/writer tanpa deadlock buffer.
  - Dukung pembatalan/timeout via `context.Context`.
- [x] Implementasikan generator `work_dir/.env`:
  - Dekripsi seluruh `env_vars` project dari DB.
  - Format & escape nilai dengan aman (tangani spasi, tanda kutip, `#`, `$`, dan `\n`).
  - Tulis ke file temporary di `work_dir`, set permission `0600`, lalu lakukan atomic `os.Rename` ke `work_dir/.env`.

#### Verifikasi Tahap 2 (`v0.3.0`)
- [x] Unit test formatter `.env` (karakter khusus, permission `0600`, atomic rename).
- [x] Uji integrasi terhadap dummy `docker-compose.yml` lokal (misal container ringan `alpine`/`nginx:alpine`): verifikasi `GET /api/projects/:id` menampilkan container live, dan `start`/`stop`/`restart` via API mengubah state container di Docker.
- [x] Update `CHANGELOG.md` dan buat Git tag `v0.3.0`.

---

### Tahap 3 (`v0.4.0`) — Deployment Runner (3 Mode), Rollback & Webhook Receiver

**Tujuan:** Mesin deployment bekerja penuh untuk mode `build`, `pull`, `upload` tarball (termasuk chunked upload), rollback, dan trigger otomatis via webhook GitHub/GitLab.

#### 3.1 Runner Queue, Locking & Startup Recovery (`internal/runner/manager.go`)
- [x] Implementasikan per-project mutex/queue: deployment pada project yang sama berjalan berurutan (tidak bentrok), sedangkan project berbeda dapat berjalan paralel dengan batas max worker global.
- [x] Implementasikan **startup recovery**: saat aplikasi start, ubah semua `deployments` yang masih berstatus `pending`/`running` menjadi `failed` (catat alasan terputus oleh restart server), dan reset `projects.status` dari `deploying` ke `error`/`idle`.
- [x] Buat sistem pencatatan log deployment: tulis tiap baris output ke file `<PANEL_DATA_DIR>/logs/deployment-<id>.log` sekaligus broadcast ke in-memory pub/sub subscriber untuk live SSE.
- [x] Buat endpoint `GET /api/projects/:id/deployments` (urut terbaru, dukung pagination/limit) dan `GET /api/deployments/:id`.

#### 3.2 Mode `build` (`internal/runner/mode_build.go`)
- [x] Cek apakah `work_dir/.git` sudah ada:
  - Jika belum ada: `git clone --branch <git_branch> --single-branch <git_repo_url> <work_dir>`.
  - Jika sudah ada: `git fetch origin <git_branch>` → `git checkout <git_branch>` → `git pull --ff-only origin <git_branch>`.
- [x] Autentikasi repo privat secara aman: dekripsi `git_token_enc` dan suntikkan lewat temporary `GIT_ASKPASS` script atau `-c http.extraheader=...` (hapus file/script di `defer`, jangan pernah tulis token ke `.git/config` atau log output).
- [x] Ambil `commit_hash` (`git rev-parse HEAD`) dan `commit_message` (`git log -1 --pretty=%s`) lalu update record `deployments`.
- [x] Inject `.env` → jalankan `docker compose build` → buat snapshot tag lokal per deployment (misal `dockpilot-<slug>:dep-<id>`) untuk mendukung rollback → jalankan `docker compose up -d --remove-orphans`.

#### 3.3 Mode `pull` (`internal/runner/mode_pull.go`)
- [x] Jika `registry_url`, `registry_user`, dan `registry_pass_enc` terisi: buat temporary directory untuk `DOCKER_CONFIG`, jalankan `docker login <registry_url> -u <user> --password-stdin` dengan `defer os.RemoveAll(tmpDir)` agar kredensial tidak tertinggal/bentrok antar project.
- [x] Inject `.env` (termasuk override `IMAGE_TAG` jika diberikan saat trigger manual/API).
- [x] Jalankan `docker compose pull` → `docker compose up -d --remove-orphans`.
- [x] Simpan `image_tag` / digest image ke record `deployments` untuk keperluan rollback.

#### 3.4 Mode `upload` — Air-Gapped Tarball (`internal/runner/mode_upload.go`, `internal/api/upload.go`)
- [x] Implementasikan jalur **single streaming upload** `POST /api/projects/:id/upload-image` (stream langsung ke file sementara di `<PANEL_DATA_DIR>/uploads/` tanpa load ke RAM).
- [x] Implementasikan jalur **chunked upload** (untuk melewati batas 100 MB Cloudflare Tunnel):
  - `POST /api/projects/:id/upload-image/init` (terima filename, total size, total chunks; kembalikan `upload_id`)
  - `PUT /api/projects/:id/upload-image/:uploadId/chunk/:index` (terima chunk ~50 MB, simpan berurutan)
  - `POST /api/projects/:id/upload-image/:uploadId/complete` (gabungkan chunk secara streaming ke `.tar`/`.tar.gz` lalu enqueue deployment)
- [x] Pada runner mode `upload`:
  - Deteksi format `.tar` vs `.tar.gz` (decompress streaming jika `.tar.gz` apabila diperlukan oleh Docker load).
  - Eksekusi `docker load -i <tar_path>` dan parse output `Loaded image: <repo:tag>`.
  - Simpan local snapshot tag `dockpilot-<slug>:dep-<id>` (dan re-tag ke `project.image_ref` jika dikonfigurasi).
  - Inject `.env` → jalankan `docker compose up -d --no-build --remove-orphans`.
  - Hapus file tarball temporary setelah selesai (`defer os.Remove`).

#### 3.5 Manual Deploy & Rollback (`internal/runner/rollback.go`, `internal/api/deploy.go`)
- [x] Implementasikan `POST /api/projects/:id/deploy` (validasi mode `build`/`pull`, opsional terima `image_tag`, kembalikan `202 Accepted` dengan `deployment_id`).
- [x] Implementasikan `POST /api/projects/:id/rollback` (terima `deployment_id` target atau `image_tag`):
  - Mode `pull`: set tag target → `docker compose pull` → `docker compose up -d`.
  - Mode `build`: gunakan snapshot image lokal target (atau checkout `commit_hash` target dan build ulang jika snapshot lokal sudah terhapus) → `up -d`.
  - Mode `upload`: re-tag snapshot image lokal `dep-<target_id>` ke tag aktif → `docker compose up -d --no-build`.
  - Catat record baru di `deployments` dengan `trigger_type = 'rollback'`.

#### 3.6 Webhook Receiver GitHub & GitLab (`internal/webhook/`)
- [x] Implementasikan `POST /api/webhooks/github/:slug`:
  - Baca raw body (batas ukuran aman, misal 5 MB).
  - Verifikasi header `X-Hub-Signature-256` (`sha256=<hex>`) menggunakan HMAC-SHA256 terhadap `project.webhook_secret` dengan `hmac.Equal` (constant-time).
  - Tangani event `ping` (balas `200 OK`) dan event `push` (cocokkan `ref` dengan `refs/heads/<project.git_branch>`, ekstrak `head_commit.id` & `head_commit.message`).
  - Enqueue deployment (`trigger_type = 'webhook'`) dan segera balas `202 Accepted`.
- [x] Implementasikan `POST /api/webhooks/gitlab/:slug`:
  - Verifikasi header `X-Gitlab-Token` terhadap `project.webhook_secret` dengan `subtle.ConstantTimeCompare`.
  - Parse Push Hook payload, cocokkan `ref` dengan `refs/heads/<project.git_branch>`, ekstrak commit terbaru, enqueue deployment, balas `202 Accepted`.

#### Verifikasi Tahap 3 (`v0.4.0`)
- [x] Unit test webhook verifier GitHub & GitLab (signature valid, invalid, branch berbeda di-skip, event ping).
- [x] Unit test runner locking/queueing dan startup recovery.
- [x] Uji E2E mode `build` (repo Git lokal/test), mode `pull` (image publik kecil seperti `nginx:alpine`), mode `upload` (tarball `docker save` via single & chunked upload), dan `rollback` ke versi sebelumnya.
- [x] Update `CHANGELOG.md` dan buat Git tag `v0.4.0`.

---

### Tahap 4 (`v0.5.0`) — Unified Real-Time Log Engine (SSE)

**Tujuan:** Build log, container log (`stdout`/`stderr`), dan file app log (`laravel.log` / custom file) dapat dipantau real-time via SSE dan tahan terhadap buffering proxy.

#### 4.1 Infrastruktur SSE (`internal/api/sse.go`)
- [ ] Buat helper SSE writer dengan header wajib:
  - `Content-Type: text/event-stream`
  - `Cache-Control: no-cache`
  - `Connection: keep-alive`
  - `X-Accel-Buffering: no`
- [ ] Implementasikan keep-alive heartbeat (`: ping\n\n`) setiap 15 detik agar koneksi tidak diputus Cloudflare Tunnel / Nginx saat log sedang sepi.
- [ ] Pastikan setiap stream mendengarkan `r.Context().Done()` agar goroutine & file descriptor langsung tertutup saat client disconnect.

#### 4.2 Build / Deploy Log Stream (`GET /api/deployments/:id/logs/stream`)
- [ ] Jika status deployment sudah `success` atau `failed`, baca isi `log_file_path` dari disk, kirim seluruh baris via SSE, lalu kirim event `done` dan tutup koneksi.
- [ ] Jika status masih `pending` atau `running`, baca backlog yang sudah tertulis di file + subscribe ke broker runner tanpa kehilangan baris atau duplikasi di batas transisi, lalu kirim event `done` saat deployment selesai.

#### 4.3 Container Log Stream (`internal/logtail/container.go`)
- [ ] Implementasikan endpoint `GET /api/projects/:id/containers/:containerId/logs/stream`.
- [ ] Verifikasi keamanan: pastikan `containerId` memiliki label `com.docker.compose.project=<project.slug>` sebelum membuka stream.
- [ ] Panggil Docker SDK `ContainerLogs` (`ShowStdout: true`, `ShowStderr: true`, `Follow: true`, `Timestamps: true`, `Tail: <n>`).
- [ ] Cek apakah container berjalan dengan TTY (`ContainerInspect`); jika non-TTY, demultiplex header 8-byte Docker menggunakan `stdcopy.StdCopy` agar tidak muncul karakter biner.
- [ ] Dukung query param `?filter=all|error&q=<keyword>&tail=200`.
- [ ] Implementasikan deteksi error default (case-insensitive): `ERROR`, `FATAL`, `PANIC`, `Exception`, `500`, `Traceback`.

#### 4.4 File-Based App Log Tailer & Parser (`internal/logtail/file.go`, `internal/logtail/parser.go`)
- [ ] Implementasikan endpoint `GET /api/projects/:id/applog/stream?filter=all|error&q=<keyword>&tail=100`.
- [ ] Validasi ulang `project.custom_log_path` terhadap `PANEL_ALLOWED_BASE_DIR`; tangani kasus file belum ada dengan pesan informatif (atau tunggu file dibuat).
- [ ] Gunakan tailer (`nxadm/tail` atau custom `fsnotify` reader) yang tahan terhadap **log rotation / truncate** (reopen otomatis saat inode berubah atau ukuran file mengecil).
- [ ] Implementasikan 3 mode parser berdasarkan `project.log_parser_type`:
  - `plain`: tiap baris sebagai 1 event log, filter berdasarkan keyword error/query.
  - `json`: coba parse JSON per baris (ekstrak `level`, `msg`/`message`, `time`/`timestamp`), fallback ke `plain` jika baris bukan JSON valid.
  - `laravel`:
    - Deteksi header entri dengan regex `^\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\]\s+([a-zA-Z0-9_-]+)\.([A-Z]+):\s+(.*)$`.
    - Kumpulkan seluruh baris stack trace di bawahnya ke dalam 1 objek event terstruktur (`timestamp`, `env`, `level`, `message`, `stacktrace`).
    - Gunakan buffer flush timeout singkat (~200 ms) agar entri terakhir tetap terkirim meski belum ada entri baru berikutnya.

#### Verifikasi Tahap 4 (`v0.5.0`)
- [ ] Unit test parser `laravel` (single line, multi-line stack trace, beberapa entri berurutan, baris tanpa header) dan filter `all` vs `error`.
- [ ] Uji live streaming menggunakan `curl -N`:
  - Stream deployment aktif hingga selesai (`done`).
  - Stream container aktif dengan filter `all` dan `error`.
  - Stream file `laravel.log` dummy sambil menambahkan stack trace multi-baris dan mensimulasikan truncate/logrotate.
- [ ] Update `CHANGELOG.md` dan buat Git tag `v0.5.0`.

---

### Tahap 5 (`v1.0.0`) — Web UI (React + Vite + Tailwind) & Single-Binary Packaging

**Tujuan:** Dashboard modern yang ter-embed rapi ke dalam binary Go dan siap di-deploy menggunakan `docker compose`.

#### 5.1 Setup Frontend (`web/`)
- [ ] Inisialisasi project Vite + React + TypeScript + Tailwind CSS di `web/`.
- [ ] Setup routing (`react-router-dom`) untuk halaman: `/login`, `/`, `/projects/new`, `/projects/:id`, `/projects/:id/logs`, `/projects/:id/env`, `/projects/:id/settings`.
- [ ] Buat API client wrapper (`fetch` dengan `credentials: 'include'`, penanganan error JSON konsisten, auto-redirect ke `/login` jika response `401`).
- [ ] Buat custom React hook `useSSE` dengan dukungan status koneksi (`connecting`, `open`, `closed`, `error`) dan cleanup otomatis saat unmount.

#### 5.2 Halaman Auth & Layout Utama
- [ ] Bangun `Login.tsx` (form username/password, loading state, pesan error autentikasi).
- [ ] Bangun shell layout responsif (sidebar navigasi, indikator host online, tampilkan versi aktif panel dari `/api/health` di sidebar/footer, tombol logout).

#### 5.3 Halaman Overview Dashboard (`Overview.tsx`)
- [ ] Kartu metrik Host (polling `/api/host/metrics` tiap 3–5 detik): progress bar CPU, RAM, Disk, dan Uptime.
- [ ] Daftar Project: nama, badge `deploy_mode` (`build` / `pull` / `upload`), status badge (`running` / `deploying` / `idle` / `error`), ringkasan jumlah container aktif, waktu deploy terakhir, dan quick action buttons (`Deploy`/`Upload`, `Logs`, `Detail`).
- [ ] Tombol `+ New Project` dan filter pencarian project.

#### 5.4 Halaman Create / Edit Project & Settings (`ProjectForm.tsx` / `Settings.tsx`)
- [ ] Form dinamis sesuai pilihan `deploy_mode`:
  - `build`: `git_repo_url`, `git_branch`, `git_token` (password input opsional saat edit), box Webhook URL (GitHub & GitLab) + `webhook_secret` dengan tombol copy.
  - `pull`: `registry_url`, `registry_user`, `registry_pass`, `image_ref`.
  - `upload`: `image_ref` + panduan ringkas `docker save image:tag | gzip > app.tar.gz`.
- [ ] Field umum: `name`, `slug` (auto-slugify), `work_dir`, `compose_file`, `custom_log_path`, `log_parser_type` (`plain` / `laravel` / `json`).
- [ ] Danger Zone: tombol Delete Project dengan dialog konfirmasi.

#### 5.5 Halaman Project Detail (`ProjectDetail.tsx`)
- [ ] Action bar: `Deploy Now` (untuk `build`/`pull`), `Upload Image` (untuk `upload`, membuka `UploadModal`), `Start`, `Stop`, `Restart`.
- [ ] Tabel/kartu Container milik project: nama container, service, image, state badge, port mapping, dan tombol pintas buka `Container Logs` langsung untuk container tersebut.
- [ ] Tabel Riwayat Deployment: ID, trigger (`manual`/`webhook`/`upload`/`rollback`), commit/image tag, status badge, waktu & durasi, tombol `View Log` dan `Rollback` (dengan konfirmasi).

#### 5.6 Env Editor (`EnvEditor.tsx`)
- [ ] Mode **Key-Value Table**: tambah/hapus baris, toggle `is_secret`, tombol show/hide value.
- [ ] Mode **Bulk `.env` Paste**: textarea untuk paste langsung file `.env` (parsing dua arah ke tabel key-value).
- [ ] Tombol Save dengan feedback sukses/error yang jelas.

#### 5.7 Unified Log Viewer (`Logs.tsx` & `TerminalLogViewer.tsx`)
- [ ] 3 Tab terintegrasi:
  1. **Build Logs** (pilih dari daftar riwayat deployment atau deployment terbaru).
  2. **Container Logs** (dropdown pilih container milik project).
  3. **App Logs** (stream dari `custom_log_path`).
- [ ] Toolbar kontrol: toggle `All` / `Error Only`, input search keyword, `Auto-scroll` on/off, `Pause`/`Resume`, `Clear`, `Download`.
- [ ] Renderer khusus `laravel`: tampilkan timestamp, badge level (`ERROR`, `WARNING`, `INFO`), pesan ringkas, dan tombol **expand/collapse** untuk melihat full stack trace.

#### 5.8 Upload Tarball Modal (`UploadModal.tsx`)
- [ ] Drag & drop area dan file picker (validasi ekstensi `.tar` / `.tar.gz`).
- [ ] Implementasikan chunked upload (~50 MB/chunk) melalui endpoint `init` → `chunk` → `complete` dengan progress bar (persentase, MB terunggah, tombol cancel).
- [ ] Setelah upload & trigger selesai, otomatis buka/tampilkan live Build Log untuk memantau proses `docker load` dan `docker compose up`.

#### 5.9 Embedding UI & Packaging (`web/embed.go`, `Dockerfile`, `docker-compose.yml`)
- [ ] Buat `web/embed.go` menggunakan `//go:embed all:dist` dan pasangkan di router `chi` dengan SPA fallback (route non-`/api/*` yang tidak cocok file statis mengembalikan `index.html`).
- [ ] Buat multi-stage `Dockerfile`:
  - Stage 1 (`node:22-alpine`): `npm ci && npm run build` menghasilkan `web/dist`.
  - Stage 2 (`golang:1.22-alpine`): terima `ARG VERSION=dev`, `ARG COMMIT=none`, `ARG BUILD_DATE=unknown` lalu `CGO_ENABLED=0 go build -ldflags="-s -w -X github.com/amrylil/dockpilot/internal/version.Version=${VERSION} -X github.com/amrylil/dockpilot/internal/version.Commit=${COMMIT} -X github.com/amrylil/dockpilot/internal/version.BuildDate=${BUILD_DATE}" -o /out/panel ./cmd/panel`.
  - Stage 3 (`alpine:3.20`): install `docker-cli`, `docker-cli-compose`, `git`, `ca-certificates`, `tzdata`; copy `/out/panel`.
- [ ] Buat `docker-compose.yml` di root sesuai blueprint Section 9 (`127.0.0.1:8080:8080`, `PANEL_*` env, mount `/var/run/docker.sock`, `/var/www:/var/www`, `./data:/data`, dengan panduan tagging image `dockpilot:v1.0.0` & `dockpilot:latest`).

#### Verifikasi Tahap 5 (`v1.0.0`)
- [ ] `cd web && npm run build` sukses tanpa error TypeScript/Vite.
- [ ] `go build ./cmd/panel` menghasilkan single binary yang langsung menyajikan Web UI.
- [ ] `docker compose up --build -d` berjalan normal; uji E2E di browser: Login → Tambah Project → Isi Env → Deploy/Upload Tarball → Pantau Build/Container/Laravel Logs → Rollback.
- [ ] Update `CHANGELOG.md` dan buat Git tag rilis stabil `v1.0.0` (+ patch `v1.0.x` untuk bugfix pasca-rilis).

---

### Tahap 6 (`v2.0.0`, Opsional) — Multi-Server Agent Mode

**Tujuan:** Memungkinkan satu Control Plane mengelola banyak VM/server di belakang NAT melalui koneksi outbound WebSocket.

#### 6.1 CLI Subcommand Split (`cmd/panel/main.go`)
- [ ] Pecah entrypoint menjadi subcommand:
  - `panel server` (mode default: jalankan Web UI, DB, Webhook, WebSocket Hub).
  - `panel agent --server=wss://panel.domain.com/ws/agent --token=SECRET --name=node-2` (hanya jalankan Docker/Log/Metrics executor lokal dan koneksi outbound).

#### 6.2 WebSocket Hub & Node Management (`internal/agent/`, `internal/api/nodes.go`)
- [ ] Buat CRUD endpoint `/api/nodes` untuk mendaftarkan node baru dan menghasilkan `agent_token` (simpan `agent_token_hash` di DB).
- [ ] Buat endpoint `GET /ws/agent` dengan autentikasi Bearer token agent + validasi kompatibilitas SemVer (minimal cek kesesuaian `MAJOR` version antara `panel server` dan `panel agent` saat handshake).
- [ ] Implementasikan heartbeat ping/pong, update `nodes.last_seen_at` & `nodes.status` (`online`/`offline`).
- [ ] Implementasikan auto-reconnect dengan exponential backoff di sisi `panel agent`.

#### 6.3 `RemoteAgentExecutor` (`internal/executor/remote.go`)
- [ ] Implementasikan interface `Executor` dengan RPC over WebSocket + multiplexed streaming channel:
  - Eksekusi `build` / `pull` / `upload` (forwarding chunk upload ke agent).
  - Container listing & `start`/`stop`/`restart`.
  - Streaming container logs, file logs, dan host metrics dari remote node.

#### 6.4 UI Multi-Node
- [ ] Tambahkan halaman manajemen **Nodes** di Web UI (status online/offline, metrik per node, generator perintah install agent).
- [ ] Tambahkan dropdown pemilihan `node_id` saat membuat/mengedit project.

#### Verifikasi Tahap 6 (`v2.0.0`)
- [ ] Uji 1 `panel server` + 1 `panel agent` di container terpisah (tanpa akses SSH antar container): seluruh fitur listing container, deploy, metrics, dan live log streaming berjalan melalui outbound WebSocket.
- [ ] Update `CHANGELOG.md` dan buat Git tag `v2.0.0`.

---

## 5. Matriks Kelengkapan Blueprint (Cross-Check)

| Item Blueprint | Lokasi Referensi | Terpetakan ke Tahap |
| --- | --- | --- |
| 5 Tabel SQLite (`users`, `projects`, `env_vars`, `deployments`, `nodes`) | Section 5 | Tahap 0 (`0.4`) |
| Enkripsi AES-256-GCM (`MASTER_KEY`) | Section 3 & 5 | Tahap 0 (`0.3`), Tahap 1 (`1.3`, `1.4`) |
| Auth (`POST /api/auth/login`) & Host Metrics (`GET /api/host/metrics`) | Section 7 | Tahap 1 (`1.1`, `1.2`) |
| CRUD Projects & Env Vars (`/api/projects*`, `/api/projects/:id/env`) | Section 7 | Tahap 1 (`1.3`, `1.4`) |
| Docker SDK + `docker compose` CLI + Actions (`start`/`stop`/`restart`) | Section 3 & 7 | Tahap 2 (`2.2`, `2.3`, `2.4`) |
| 3 Mode Deploy (`build`, `pull`, `upload`) + `rollback` | Section 4 & 7 | Tahap 3 (`3.2`, `3.3`, `3.4`, `3.5`) |
| Webhooks GitHub (`X-Hub-Signature-256`) & GitLab (`X-Gitlab-Token`) | Section 7 | Tahap 3 (`3.6`) |
| Live Log Streaming SSE (Build, Container, Laravel/Custom File) | Section 6 & 7 | Tahap 4 (`4.1` – `4.4`) |
| Embedded React + Vite + Tailwind Web UI (`//go:embed`) | Section 3 & 8 | Tahap 5 (`5.1` – `5.9`) |
| Multi-stage `Dockerfile` & Self-Deploy `docker-compose.yml` | Section 8 & 9 | Tahap 5 (`5.9`) |
| Evolusi Multi-Server Agent (`panel server` / `panel agent` WebSocket) | Section 2 & 10 | Tahap 6 (`6.1` – `6.4`) |
