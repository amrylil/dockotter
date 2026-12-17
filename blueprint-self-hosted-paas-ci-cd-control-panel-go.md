# Blueprint: Lightweight Self-Hosted PaaS & CI/CD Control Panel (v1.0)

Dokumen ini adalah rancangan teknis lengkap untuk membangun platform **Self-Hosted PaaS / CI/CD Control Panel** ringan berbasis **Go** yang dapat di-install langsung di server Linux lokal (NAT, Proxmox VM, maupun VPS cloud).

---

## 1. Tujuan & Prinsip Desain

* **Ringan & Mandiri (Tanpa Jenkins):** Menggunakan built-in runner di backend Go yang berkomunikasi langsung dengan Docker Socket (`/var/run/docker.sock`). Estimasi konsumsi RAM idle \~20–50 MB.
* **Single-Server First, Multi-Server Ready:** Versi 1.0 berjalan *standalone* di satu server Linux, namun pemisahan kode antara *Control Plane* (UI/API/DB) dan *Runner* (eksekutor Docker) disiapkan agar mudah dipecah menjadi mode **Agent** (outbound WebSocket) di versi berikutnya.
* **Tahan Kondisi Jaringan Berbeda:** Mendukung server dengan internet penuh, server RAM terbatas, hingga server terisolasi/NAT yang memblokir akses ke registry luar.
* **Unified Observability:** Memantau build log, container log (`stdout`/`stderr`), dan file-based application log (seperti `storage/logs/laravel.log`) dari satu Web UI.

---

## 2. Arsitektur Sistem

```text
                         [ Browser / Admin ]
                                  │
                     (HTTPS via Cloudflare Tunnel)
                                  │
                                  ▼
┌─────────────────────────────────────────────────────────────────┐
│                    Single Server Linux (Host)                   │
│                                                                 │
│  ┌───────────────────────────────────────────────────────────┐  │
│  │           Control Panel Binary / Container (Go)           │  │
│  │                                                           │  │
│  │  • Embedded Web UI (React/Next.js static + Tailwind)      │  │
│  │  • REST API & Webhook Receiver (GitHub / GitLab)          │  │
│  │  • SSE / WebSocket Hub (Live Logs & Metrics)              │  │
│  │  • SQLite Database (panel.db) + Encrypted Env Vars        │  │
│  │  • Built-in Runner (build / pull / upload)                │  │
│  │  • Log Tailer (Docker SDK + File Tailer untuk Laravel)    │  │
│  └───────────────┬──────────────────────────┬────────────────┘  │
│                  │                          │                   │
│        /var/run/docker.sock             /var/www/*              │
│                  ▼                          ▼                   │
│        [ Docker Engine ]            [ Project Folders ]         │
│   (Build, Pull, Load, Up, Logs)   (.env, compose, laravel.log)  │
└─────────────────────────────────────────────────────────────────┘
```

### Evolusi ke Multi-Server (Fase 2)

Pada fase multi-server, binary yang sama dapat dijalankan dengan dua mode:

* `panel server`: Menjalankan Web UI, database SQLite/PostgreSQL, webhook receiver, dan WebSocket Hub.
* `panel agent --server=wss://panel.domain.com/ws/agent --token=SECRET`: Dipasang di VM Proxmox lain, server NAT, atau cloud. Agent melakukan koneksi **outbound** ke Control Plane sehingga tidak memerlukan IP publik atau port SSH terbuka.

---

## 3. Tech Stack

| Layer | Teknologi | Alasan Pemilihan |
| --- | --- | --- |
| **Backend & Runner** | **Go** (1.22+) | Single binary, cross-compile cepat, konsumsi RAM kecil, ekosistem Docker SDK sangat matang. |
| **HTTP Router** | `chi` atau `gin` / `fiber` | Ringan, middleware jelas, mudah untuk REST API & SSE. |
| **Docker Integration** | **Docker Go SDK** + `os/exec` (`docker compose`) | SDK untuk kontrol container & streaming logs; `docker compose` CLI untuk eksekusi stack multi-container. |
| **Database** | **SQLite** (WAL mode, `modernc.org/sqlite` atau `mattn/go-sqlite3`) | Tidak butuh service DB terpisah; backup cukup 1 file `panel.db`. |
| **Enkripsi Secret** | AES-256-GCM (kunci dari env `MASTER_KEY`) | Menyimpan `.env`, token Git, dan credential registry secara aman. |
| **Real-time Streaming** | **SSE (Server-Sent Events)** / WebSocket | Ideal untuk live build logs, container logs, dan file app logs ke browser. |
| **Monitoring Host** | `shirou/gopsutil` | Membaca metrik CPU, RAM, dan Disk server secara langsung. |
| **File Log Tailer** | `nxadm/tail` / `fsnotify` | Membaca perubahan file seperti `laravel.log` secara real-time (`tail -f`). |
| **Frontend (Web UI)** | **React / Vite (atau Next.js static export) + Tailwind CSS** | Di-embed ke binary Go menggunakan `//go:embed` agar instalasi cukup 1 paket. |

---

## 4. Tiga Mode Deployment (Per Project)

Setiap project memiliki kolom `deploy_mode` sehingga bisa disesuaikan dengan spek dan kebijakan firewall masing-masing server:

| Mode | Alur Kerja | Kapan Digunakan | Kebutuhan Internet Server |
| --- | --- | --- | --- |
| **`build`** | Webhook/Manual → `git pull` → inject `.env` → `docker compose build` → `docker compose up -d` | Server CPU/RAM lega, ingin deploy cepat tanpa setup CI di GitHub/GitLab. | Ya (Git + base image/dependency) |
| **`pull`** | Build di GitHub Actions/GitLab CI → push ke GHCR / Docker Hub / Private Registry → server menjalankan `docker compose pull && up -d` | Server RAM kecil (VM Proxmox/lokal) atau butuh rollback cepat berdasarkan tag image. | Ya (hanya ke Registry) |
| **`upload`** | Build di luar → `docker save` (`.tar` / `.tar.gz`) → upload via Web UI/API → `docker load` → `docker compose up -d` | Server terisolasi / IP registry luar diblokir firewall (air-gapped / offline deploy). | **Tidak perlu** |

---

## 5. Skema Database SQLite (`panel.db`)

```sql
-- 1. Users (Autentikasi Dashboard)
CREATE TABLE users (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    username TEXT UNIQUE NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT DEFAULT 'admin',
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 2. Projects
CREATE TABLE projects (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT UNIQUE NOT NULL,
    slug TEXT UNIQUE NOT NULL,
    deploy_mode TEXT NOT NULL CHECK (deploy_mode IN ('build', 'pull', 'upload')),
    
    -- Lokasi & Compose
    work_dir TEXT NOT NULL,                 -- Contoh: /var/www/app-a
    compose_file TEXT DEFAULT 'docker-compose.yml',
    
    -- Konfigurasi Git (khusus mode 'build' atau sync compose)
    git_repo_url TEXT,
    git_branch TEXT DEFAULT 'main',
    git_token_enc TEXT,                     -- Opsional, terenkripsi AES-256-GCM
    webhook_secret TEXT NOT NULL,
    
    -- Konfigurasi Registry (khusus mode 'pull')
    registry_url TEXT,                      -- Contoh: ghcr.io, registry.domain.com
    registry_user TEXT,
    registry_pass_enc TEXT,                 -- Terenkripsi
    image_ref TEXT,                         -- Contoh: ghcr.io/org/app:latest
    
    -- Observability (Log Aplikasi Berbasis File)
    custom_log_path TEXT,                   -- Contoh: /var/www/app-a/storage/logs/laravel.log
    log_parser_type TEXT DEFAULT 'plain',   -- 'plain' | 'laravel' | 'json'
    
    -- Multi-server future readiness
    node_id INTEGER DEFAULT 1,
    
    status TEXT DEFAULT 'idle',             -- 'idle' | 'deploying' | 'running' | 'error'
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- 3. Environment Variables (Terenkripsi per Project)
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

-- 4. Deployments (Riwayat Build / Pull / Upload & Rollback)
CREATE TABLE deployments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id INTEGER NOT NULL,
    trigger_type TEXT NOT NULL,             -- 'manual' | 'webhook' | 'upload' | 'rollback'
    deploy_mode TEXT NOT NULL,
    commit_hash TEXT,
    commit_message TEXT,
    image_tag TEXT,                         -- Berguna untuk rollback cepat mode pull/upload
    status TEXT NOT NULL,                   -- 'pending' | 'running' | 'success' | 'failed'
    log_file_path TEXT,                     -- Path file log build historis di disk
    started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    finished_at DATETIME,
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

-- 5. Nodes (Disiapkan untuk Fase 2 Multi-Server)
CREATE TABLE nodes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT UNIQUE NOT NULL,
    is_local INTEGER DEFAULT 1,
    agent_token_hash TEXT,
    last_seen_at DATETIME,
    status TEXT DEFAULT 'online'
);
```

---

## 6. Unified Log Viewer (2 Jalur)

1. **Container Logs (`stdout` / `stderr`) — Go, Next.js, Bun/Node, Nginx, DB**

   * Menggunakan Docker Go SDK (`client.ContainerLogs`) dengan `Follow: true`, `Timestamps: true`.
   * Backend memfilter baris berdasarkan query (`all` / `error` / keyword) dan meneruskan stream via SSE ke browser.
   * Keyword deteksi error default: `ERROR`, `FATAL`, `PANIC`, `Exception`, `500`, `Traceback`.

2. **File-Based App Logs — Khusus Laravel (`laravel.log`) & Custom File**

   * Membaca file dari `project.custom_log_path` secara real-time (`tail -f`).
   * Untuk `log_parser_type = 'laravel'`, backend mengelompokkan entri berdasarkan pola timestamp Laravel `[YYYY-MM-DD HH:MM:SS] env.LEVEL: ...` sehingga *stack trace* multi-baris tampil utuh sebagai satu blok error yang bisa di-expand/collapse di UI.

---

## 7. Daftar Endpoint API Utama

### Auth & Host

* `POST /api/auth/login` — Login dashboard (JWT / HttpOnly session cookie)
* `GET  /api/host/metrics` — Statistik CPU, RAM, Disk, Uptime (`gopsutil`)

### Projects & Env Vars

* `GET    /api/projects` — List semua project + status container live
* `POST   /api/projects` — Tambah project baru
* `GET    /api/projects/:id` — Detail project
* `PUT    /api/projects/:id` — Update konfigurasi project
* `DELETE /api/projects/:id` — Hapus project
* `GET    /api/projects/:id/env` — Ambil daftar env var (decrypted saat diminta oleh admin)
* `PUT    /api/projects/:id/env` — Simpan/update bulk `.env`

### Deployment & Control

* `POST /api/projects/:id/deploy` — Trigger deploy manual (`build` atau `pull`)
* `POST /api/projects/:id/upload-image` — Upload tarball `.tar` / `.tar.gz` (`docker load` + `up -d`)
* `POST /api/projects/:id/rollback` — Rollback ke `deployment_id` / `image_tag` sebelumnya
* `POST /api/projects/:id/actions/:action` — `start` | `stop` | `restart`
* `GET  /api/projects/:id/deployments` — Riwayat deployment

### Webhooks (Publik dengan Verifikasi Signature)

* `POST /api/webhooks/github/:slug` — Verifikasi `X-Hub-Signature-256`
* `POST /api/webhooks/gitlab/:slug` — Verifikasi `X-Gitlab-Token`

### Live Log Streaming (SSE)

* `GET /api/deployments/:id/logs/stream` — Live build/deploy log
* `GET /api/projects/:id/containers/:containerId/logs/stream?filter=all|error` — Live container log
* `GET /api/projects/:id/applog/stream?filter=all|error` — Live tail `laravel.log` / custom file log

---

## 8. Struktur Folder Repository

```text
my-paas/
├── cmd/
│   └── panel/
│       └── main.go              # Entrypoint (flag: server / agent)
├── internal/
│   ├── api/                     # HTTP handlers, router, auth middleware
│   ├── config/                  # Load env (PORT, DB_PATH, MASTER_KEY, DATA_DIR)
│   ├── crypto/                  # Helper enkripsi AES-256-GCM
│   ├── db/                      # SQLite connection, migrations, queries
│   ├── docker/                  # Wrapper Docker SDK & docker compose CLI
│   ├── logtail/                 # Container log streamer + Laravel file tailer/parser
│   ├── metrics/                 # gopsutil collector
│   ├── runner/                  # Worker antrean deploy (build, pull, upload, rollback)
│   └── webhook/                 # Parser & signature verifier GitHub/GitLab
├── web/                         # Frontend React/Vite + Tailwind CSS
│   ├── src/
│   │   ├── pages/               # Overview, ProjectDetail, Logs, EnvEditor, Settings
│   │   └── components/          # TerminalLogViewer, StatusBadge, UploadModal
│   └── dist/                    # Hasil build statis (di-embed ke Go via //go:embed)
├── docker-compose.yml           # Compose untuk menjalankan panel itu sendiri
├── Dockerfile                   # Multi-stage build (Node untuk UI -> Go binary)
└── go.mod
```

---

## 9. Contoh Deployment Panel Itu Sendiri (`docker-compose.yml`)

```yaml
services:
  panel:
    image: my-paas:latest
    container_name: my-paas-panel
    restart: unless-stopped
    ports:
      - "127.0.0.1:8080:8080" # Expose lewat Cloudflare Tunnel
    environment:
      - PANEL_PORT=8080
      - PANEL_DB_PATH=/data/panel.db
      - PANEL_MASTER_KEY=${PANEL_MASTER_KEY} # 32-byte random string
      - PANEL_DATA_DIR=/data
    volumes:
      - /var/run/docker.sock:/var/run/docker.sock
      - /var/www:/var/www
      - ./data:/data
```

---

## 10. Roadmap Implementasi

* **Sprint 1 — Core Foundation:** Setup Go project, SQLite migrations, enkripsi `.env`, dan wrapper `docker compose` + Docker SDK.
* **Sprint 2 — Runner & Webhook:** Implementasi 3 mode deploy (`build`, `pull`, `upload` tarball), verifikasi webhook GitHub/GitLab, dan penyimpanan riwayat deployment.
* **Sprint 3 — Live Log Engine:** SSE streaming untuk build log, container log (`stdout`/`stderr`), dan file tailer khusus `laravel.log`.
* **Sprint 4 — Web UI & Packaging:** Bangun dashboard React + Tailwind (Overview, Project Detail, Env Editor, Log Viewer, Upload Tarball), embed ke binary Go, dan jalankan di server pertama.
* **Sprint 5 (Opsional / Masa Depan) — Multi-Server Agent:** Pisahkan modul `runner` menjadi `agent` mode dengan koneksi outbound WebSocket ke Control Plane pusat.