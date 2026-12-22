<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./design/brand/dockotter-symbol-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="./design/brand/dockotter-symbol-color.svg" />
    <img alt="Dockotter logo" src="./design/brand/dockotter-symbol-color.svg" width="112" height="112" />
  </picture>
</p>

<h1 align="center">Dockotter</h1>

<p align="center">
  <strong>Self-Hosted PaaS &amp; CI/CD Control Panel</strong> ringan berbasis <strong>Go</strong> + <strong>Svelte 5</strong> untuk Docker &amp; Docker Compose.
</p>

<p align="center">
  <a href="./design/brand/BRAND_GUIDELINES.md">Brand Guidelines</a> ·
  <a href="./CHANGELOG.md">Changelog</a> ·
  <a href="./PLAN.md">Roadmap</a>
</p>

---

**Dockotter** *(sebelumnya DockPilot)* adalah platform **Self-Hosted PaaS & CI/CD Control Panel** ringan berbasis **Go** yang berkomunikasi langsung dengan Docker Socket (`/var/run/docker.sock`) dan `docker compose`. Dirancang untuk berjalan efisien di server Linux tunggal (VPS, Proxmox VM, maupun server di belakang NAT/Cloudflare Tunnel) dengan target konsumsi RAM idle ~20–45 MB, serta siap berkembang ke arsitektur Multi-Server Agent.

> **Status Saat Ini:** `v2.2.0` (Rebrand Dockotter + Porthole Otter Logo + Directory Picker Modal + Svelte 5 Dark-Default Dashboard + Multi-Server Agent Mode + Automatic Domain & SSL Management).

---

## Fitur Utama

* **Ringan & Single-Binary:** Dibangun dengan Go (`CGO_ENABLED=0`), SQLite (WAL mode), dan frontend Svelte 5 + Tailwind CSS v4 yang di-embed via `//go:embed`.
* **Directory Picker Modal:** File manager langsung di form project & settings untuk memilih `work_dir` di bawah `PANEL_ALLOWED_BASE_DIR`, lengkap dengan deteksi otomatis file Compose (`docker-compose.yml` / `compose.yaml`) dan buat folder baru.
* **3 Mode Deployment (Per Project):**
  * **`build`** — `git pull` + inject `.env` + `docker compose build` + `up -d` (untuk server dengan CPU/RAM lega).
  * **`pull`** — `docker compose pull` dari GHCR / Docker Hub / Private Registry + `up -d` (untuk VM hemat RAM & rollback cepat).
  * **`upload`** — Upload tarball `.tar`/`.tar.gz` hasil `docker save` (termasuk dukungan **chunked upload** untuk menembus batas 100 MB Cloudflare Tunnel) + `docker load` + `up -d` (untuk server terisolasi / air-gapped).
* **Encrypted Secrets Vault:** Enkripsi **AES-256-GCM** dengan nonce acak per record untuk `.env`, token Git, dan password registry.
* **Unified Observability (SSE):** Pantau live build logs, container logs (`stdout`/`stderr`), dan file-based application logs seperti `storage/logs/laravel.log` (lengkap dengan pengelompokan stack trace multi-baris).
* **Single-Server First, Multi-Server Agent (`v2.0.0`):** Control Plane terhubung ke satu atau lebih worker VM di belakang NAT melalui outbound WebSocket (`panel server` + `panel agent`) dengan validasi SemVer `MAJOR`, RPC multiplexing, streaming log, dan chunked image upload.
* **Automatic Domain & SSL (`v2.1.0`):** Pasang domain langsung dari Admin Panel untuk Dockotter Panel maupun project aplikasi melalui **Cloudflare Tunnel + DNS API**, **Caddy**, atau **Nginx** (lengkap dengan pratinjau config, WebSocket/SSE headers, enkripsi token, dan rollback otomatis saat reload gagal).

---

## Tech Stack

| Layer | Teknologi |
| --- | --- |
| **Backend & Runner** | Go (1.22+, static build `CGO_ENABLED=0`) |
| **HTTP Router** | `github.com/go-chi/chi/v5` |
| **Database** | SQLite via `modernc.org/sqlite` (WAL mode, foreign keys, busy timeout) |
| **Enkripsi & Auth** | AES-256-GCM, `bcrypt`, HttpOnly Session Cookie (`dockpilot_session`) |
| **Host Monitoring** | `github.com/shirou/gopsutil/v4` |
| **Docker & Logs** | Docker Go SDK + `docker compose` CLI (`v0.3.0`), Unified SSE Log Engine + Laravel parser (`v0.5.0`) |
| **Web UI** | Svelte 5 + Vite + TypeScript + Tailwind CSS v4 (embedded via `//go:embed`) |

---

## Roadmap & Status Progres (SemVer)

DockPilot mengikuti [Semantic Versioning 2.0.0](https://semver.org/) (`vMAJOR.MINOR.PATCH`):

| Tahap | Versi | Milestone | Status | Issue |
| --- | --- | --- | --- | --- |
| **Tahap 0** | `v0.1.0` | Core Foundation (Config, AES-256-GCM Crypto, SQLite WAL & Migrations, Healthcheck, Version Info) | ✅ Selesai | — |
| **Tahap 1** | `v0.2.0` | Auth Session Cookie + Rate Limiter, Host Metrics, CRUD Projects & Encrypted Env Vault | ✅ Selesai | [#6](https://github.com/amrylil/dockpilot/issues/6) |
| **Tahap 2** | `v0.3.0` | Integrasi Docker Engine SDK, Compose CLI Wrapper, Atomic `.env` & Abstraksi `Executor` | ✅ Selesai | [#1](https://github.com/amrylil/dockpilot/issues/1) |
| **Tahap 3** | `v0.4.0` | Deployment Runner (`build`/`pull`/`upload` + Chunked Upload), Rollback & Webhooks GitHub/GitLab | ✅ Selesai | [#2](https://github.com/amrylil/dockpilot/issues/2) |
| **Tahap 4** | `v0.5.0` | Unified Real-Time Log Engine via SSE (Build, Container, `laravel.log`/Custom File) | ✅ Selesai | [#3](https://github.com/amrylil/dockpilot/issues/3) |
| **Tahap 5** | `v1.0.0` | Embedded Web UI (React + Vite + Tailwind), Multi-Stage `Dockerfile` & `docker-compose.yml` | ✅ Selesai | [#4](https://github.com/amrylil/dockpilot/issues/4) |
| **Tahap 6** | `v2.0.0` | Multi-Server Agent Mode (`panel server` / `panel agent` via Outbound WebSocket) | ✅ Selesai | [#5](https://github.com/amrylil/dockpilot/issues/5) |

---

## Instalasi

Image resmi ada di Docker Hub: [`ulilamry/dockotter`](https://hub.docker.com/r/ulilamry/dockotter) (`amd64` dan `arm64`). Tidak perlu clone repository. Yang dibutuhkan hanya Linux dengan **Docker Engine** dan **plugin Docker Compose**.

### Cara cepat

```bash
curl -fsSL https://raw.githubusercontent.com/amrylil/dockotter/main/install.sh | bash
```

Skrip ini membuat folder `~/dockotter` (ubah dengan `DOCKOTTER_DIR`), mengisi `.env` dengan master key dan password admin acak, lalu menjalankan panel. Password tampil sekali di terminal dan tersimpan di `.env`. File yang sudah ada tidak ditimpa.

### Manual dengan Docker Compose

```bash
mkdir dockotter && cd dockotter
curl -fsSLO https://raw.githubusercontent.com/amrylil/dockotter/main/docker-compose.yml
(umask 077; printf 'PANEL_MASTER_KEY=%s\nPANEL_ADMIN_USER=admin\nPANEL_ADMIN_PASS=%s\n' \
  "$(openssl rand -hex 32)" "$(openssl rand -hex 12)" > .env)
docker compose up -d
```

> **Backup `.env`.** Tanpa `PANEL_MASTER_KEY`, secret yang tersimpan di database tidak bisa dibuka lagi.

Panel listen di `127.0.0.1:8080`. Untuk akses dari luar, pakai reverse proxy HTTPS atau Cloudflare Tunnel, dan set `PANEL_COOKIE_SECURE=true` di `.env`.

Untuk menjalankan **Cloudflare Tunnel (`cloudflared`)** dalam stack yang sama:
1. Isi `CLOUDFLARE_TUNNEL_TOKEN` di `.env`.
2. Di **Cloudflare Zero Trust → Public Hostname**, arahkan Service Type **`HTTP`** ke **`panel:8080`** (jangan pakai `localhost:8080`).
3. Jalankan `docker compose --profile tunnel up -d`.

### Update

```bash
docker compose pull && docker compose up -d
```

| Tag | Isi |
| --- | --- |
| `v2` (default) | Rilis stabil terbaru di seri 2.x |
| `vX.Y.Z` | Satu versi tetap; set `PANEL_VERSION` di `.env` |
| `latest` | Rilis stabil terbaru, termasuk pergantian `MAJOR` |

Perbarui agent di semua worker setelah memperbarui panel.

### Build dari source

```bash
git clone https://github.com/amrylil/dockotter.git && cd dockotter
cp .env.example .env   # ganti PANEL_MASTER_KEY dan PANEL_ADMIN_PASS
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

---

## Quick Start (Local Development)

### Prasyarat
* **Go** 1.22+ (dikembangkan pada Go 1.27)
* **Docker Engine** & **Docker Compose** (diperlukan mulai Tahap 2)
* `make` dan `openssl`

### Menjalankan Secara Lokal

1. Clone repository dan salin konfigurasi environment:
   ```bash
   git clone https://github.com/amrylil/dockotter.git
   cd dockotter
   cp .env.example .env
   ```

2. Generate `PANEL_MASTER_KEY` (32-byte hex) dan isi ke `.env`:
   ```bash
   openssl rand -hex 32
   ```

3. Muat environment variables dan jalankan server:
   ```bash
   set -a && source .env && set +a
   make dev
   ```

4. Verifikasi endpoint healthcheck:
   ```bash
   curl -s http://localhost:8080/api/health
   ```

### Perintah `Makefile`

```bash
make dev      # Jalankan server development dengan metadata versi via -ldflags
make test     # Jalankan seluruh unit & integration test (go test -v -race ./...)
make lint     # Jalankan go vet ./...
make build-ui # Build produksi frontend React ke web/dist
make build    # Build Web UI lalu compile single binary statis ke bin/panel (CGO_ENABLED=0)
make clean    # Hapus bin/ dan coverage.out
```

Cek metadata build pada binary hasil compile:
```bash
./bin/panel version
```

### Multi-Server Agent Mode (`v2.0.0`)

1. Buka halaman **Nodes** di Web UI (`POST /api/nodes`) untuk mendaftarkan worker baru dan salin `agent_token` serta perintah jalannya.
2. Di server worker (meski di belakang NAT tanpa inbound port), jalankan perintah yang tampil di halaman itu. Bentuknya:
   ```bash
   docker run -d --name dockpilot-agent --restart unless-stopped \
     -v /var/run/docker.sock:/var/run/docker.sock \
     -v /var/www:/var/www \
     ulilamry/dockotter:v2 agent --server=https://panel.domain.com --token=AGENT_TOKEN --name=worker-1
   ```
3. Untuk memperbarui agent atau mengganti token, hapus container lama dengan `docker rm -f dockpilot-agent`, `docker pull` image-nya, lalu jalankan lagi perintah di atas. Aplikasi yang berjalan tidak ikut berhenti.

---

## Konfigurasi Environment Variables

| Variable | Default | Wajib | Keterangan |
| --- | --- | --- | --- |
| `PANEL_PORT` | `8080` | Tidak | Port HTTP server control panel |
| `PANEL_DB_PATH` | `./data/panel.db` | Tidak | Lokasi file database SQLite |
| `PANEL_DATA_DIR` | `./data` | Tidak | Direktori penyimpanan runtime (`logs/`, `uploads/`) |
| `PANEL_MASTER_KEY` | — | **Ya** | Kunci enkripsi AES-256-GCM 32-byte (64-char hex, base64, atau raw 32-byte) |
| `PANEL_ALLOWED_BASE_DIR` | `/var/www` | Tidak | Direktori dasar allowlist untuk validasi `work_dir` & `custom_log_path` |
| `PANEL_ADMIN_USER` | — | Opsional | Username admin awal (di-seed otomatis jika tabel `users` kosong) |
| `PANEL_ADMIN_PASS` | — | Opsional | Password admin awal (wajib diisi berpasangan dengan `PANEL_ADMIN_USER`) |
| `PANEL_COOKIE_SECURE` | `false` | Tidak | Set `true` di produksi HTTPS (misal di belakang Cloudflare Tunnel) |
| `PANEL_SESSION_TTL` | `168h` | Tidak | Masa berlaku session login (contoh: `24h`, `168h`) |
| `PANEL_TRUSTED_PROXIES` | `127.0.0.0/8,::1/128` | Tidak | IP/CIDR reverse proxy yang boleh mengirim `X-Forwarded-For`, dipisah koma. Default di `docker-compose.yml` juga mencakup `172.16.0.0/12` (jaringan Docker). Isi alamat proxy jika berada di mesin lain |

---

## Endpoint API (`v2.2.0`)

### Public
* `GET /api/health` — Cek kesehatan server, koneksi SQLite, dan metadata versi (`version`, `commit`, `build_date`).
* `POST /api/auth/login` — Autentikasi username/password; menerbitkan HttpOnly session cookie `dockpilot_session` (dilengkapi rate limiter per-IP).
* `POST /api/auth/logout` — Menghapus session di DB dan menghapus cookie.
* `POST /api/webhooks/github/{slug}` — Receiver webhook GitHub (verifikasi HMAC-SHA256 `X-Hub-Signature-256` & filter branch).
* `POST /api/webhooks/gitlab/{slug}` — Receiver webhook GitLab (verifikasi `X-Gitlab-Token` & filter branch).

### Authenticated (membutuhkan cookie `dockpilot_session`)
* `GET /api/auth/me` — Profil user yang sedang login.
* `GET /api/host/metrics` — Statistik real-time CPU, RAM, Disk (`/` & `PANEL_DATA_DIR`), uptime, dan info OS.
* `GET /api/projects` — Daftar seluruh project beserta status container live (`containers` & `container_summary`).
* `POST /api/projects` — Tambah project baru (`build` / `pull` / `upload`) dengan validasi path & enkripsi secret.
* `GET /api/projects/{id}` — Detail project beserta daftar container live (`containers` & `container_summary`).
* `PUT /api/projects/{id}` — Update konfigurasi project (termasuk opsi `rotate_webhook_secret`, `clear_git_token`, `clear_registry_pass`).
* `DELETE /api/projects/{id}` — Hapus project (beserta `env_vars` & `deployments` secara cascade).
* `POST /api/projects/{id}/actions/{action}` — Jalankan aksi stack Docker Compose (`start`, `stop`, atau `restart`) dan sinkronkan status project.
* `POST /api/projects/{id}/deploy` — Trigger deploy manual (`build` / `pull`, opsional `image_tag`).
* `POST /api/projects/{id}/rollback` — Rollback ke `deployment_id` atau `image_tag` sebelumnya.
* `POST /api/projects/{id}/upload-image` — Streaming upload tarball `.tar`/`.tar.gz` untuk mode `upload`.
* `POST /api/projects/{id}/upload-image/init` — Inisialisasi sesi chunked upload tarball.
* `PUT /api/projects/{id}/upload-image/{uploadId}/chunk/{index}` — Upload chunk tarball (~50 MB/chunk).
* `POST /api/projects/{id}/upload-image/{uploadId}/complete` — Gabungkan chunk dan jalankan deployment `upload`.
* `GET /api/projects/{id}/deployments` — Riwayat deployment project (paginasi `limit` & `offset`).
* `GET /api/deployments/{id}` — Detail satu deployment.
* `GET /api/deployments/{id}/logs/stream` — Live SSE stream build/deploy log (replay otomatis jika deployment sudah selesai).
* `GET /api/projects/{id}/containers/{containerId}/logs/stream` — Live SSE stream log container (`?filter=all|error&q=...&tail=200`).
* `GET /api/projects/{id}/applog/stream` — Live SSE tail file log aplikasi (`plain` / `json` / `laravel` multi-line stack trace).
* `GET /api/projects/{id}/env` — Ambil daftar env var (`?reveal=true` untuk membuka nilai secret; default masked untuk `is_secret=true`).
* `PUT /api/projects/{id}/env` — Simpan/ganti bulk env var secara transaksional & terenkripsi AES-256-GCM.
* `GET /api/nodes` — Daftar controller lokal dan worker node remote (`online`/`offline`, `agent_version`, `last_seen_at`).
* `POST /api/nodes` — Daftarkan worker node baru dan terbitkan one-time `agent_token` + `install_command`.
* `POST /api/nodes/{id}/rotate-token` — Putar ulang token agent worker dan putuskan sesi lama.
* `DELETE /api/nodes/{id}` — Hapus worker node (melindungi node lokal `#1` dan node yang masih dipakai project).
* `GET /api/nodes/{id}/metrics` & `GET /api/host/metrics?node_id=...` — Ambil telemetri host lokal atau remote node via WebSocket RPC.
* `GET /ws/agent` — Endpoint outbound WebSocket worker agent (Bearer agent token + pengecekan SemVer `MAJOR`).
* `GET /api/domains/providers` — Ringkasan status & konfigurasi provider domain (`cloudflare`, `caddy`, `nginx`; `api_token` tidak pernah dikirim ke client).
* `PUT /api/domains/providers/{provider}` — Simpan konfigurasi provider domain terenkripsi AES-256-GCM.
* `POST /api/domains/providers/{provider}/test` — Tes koneksi Cloudflare Tunnel API atau izin tulis direktori Caddy/Nginx.
* `GET /api/fs/dirs?path=...&show_hidden=...` — Daftar subfolder di dalam `PANEL_ALLOWED_BASE_DIR` dengan deteksi otomatis file Compose (untuk Directory Picker Modal).
* `POST /api/fs/dirs` — Buat folder baru secara aman di dalam `PANEL_ALLOWED_BASE_DIR`.
* `GET /api/domains` & `POST /api/domains` — Daftar & pasang domain ke Dockotter Panel atau Project dengan sinkronisasi otomatis.
* `PUT /api/domains/{id}`, `POST /api/domains/{id}/sync`, `GET /api/domains/{id}/preview`, `DELETE /api/domains/{id}` — Update, re-sync, pratinjau config, dan hapus aturan domain.

---

## Struktur Repository

```text
dockpilot/
├── cmd/panel/main.go             # Entrypoint binary & graceful shutdown
├── internal/
│   ├── agent/                    # WebSocket Hub, Outbound Client, RPC protocol, RemoteExecutor
│   ├── api/                      # HTTP router, auth, middleware, rate limiter, handlers, integration tests
│   ├── config/                   # Loader & validator env PANEL_*
│   ├── crypto/                   # Helper enkripsi AES-256-GCM & masking secret
│   ├── db/                       # SQLite connector (WAL), embedded SQL migrations, query layer
│   ├── domains/                  # Cloudflare Tunnel + Caddy/Nginx proxy domain automation
│   ├── metrics/                  # Host resource collector (gopsutil/v4)
│   ├── version/                  # Build metadata (Version, Commit, BuildDate) & SemVer compatibility
│   ├── docker/                   # Docker SDK & Compose wrapper
│   ├── executor/                 # Kontrak Executor & multi-node Resolver
│   ├── runner/                   # Queue & eksekutor build/pull/upload/rollback
│   ├── webhook/                  # Verifier webhook GitHub & GitLab
│   └── logtail/                  # Container & file app log streamer/parser
├── web/                          # Embedded Svelte 5 + Vite + Tailwind Web UI (`//go:embed all:dist`)
├── .dockerignore
├── .env.example
├── CHANGELOG.md
├── Dockerfile
├── Makefile
├── PLAN.md
├── blueprint-self-hosted-paas-ci-cd-control-panel-go.md
└── docker-compose.yml
```

---

## Referensi Dokumen

* [Rencana Implementasi Detail (`PLAN.md`)](./PLAN.md)
* [Blueprint Arsitektur (`blueprint-self-hosted-paas-ci-cd-control-panel-go.md`)](./blueprint-self-hosted-paas-ci-cd-control-panel-go.md)
* [Riwayat Perubahan (`CHANGELOG.md`)](./CHANGELOG.md)
* [Lisensi (`LICENSE`)](./LICENSE)
