<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./design/brand/dockotter-horizontal-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="./design/brand/dockotter-horizontal-color.svg" />
    <img alt="Dockotter" src="./design/brand/dockotter-horizontal-color.svg" width="420" />
  </picture>
</h1>

<p align="center">
  <strong>Self-Hosted PaaS &amp; CI/CD Control Panel</strong> ringan berbasis <strong>Go</strong> + <strong>Svelte 5</strong> untuk Docker &amp; Docker Compose.
</p>

<p align="center">
  <a href="#instalasi">Instalasi</a> ·
  <a href="#panduan-satu-push-ke-banyak-server">Panduan multi-server</a> ·
  <a href="./CHANGELOG.md">Changelog</a> ·
  <a href="./design/brand/BRAND_GUIDELINES.md">Brand Guidelines</a>
</p>

---

**Dockotter** *(sebelumnya DockPilot)* adalah panel self-hosted untuk men-deploy aplikasi Docker Compose, baik di satu server maupun di banyak server sekaligus. Panel berupa satu binary Go dengan UI dan database SQLite di dalamnya. Server lain cukup menjalankan agent, yang menghubungi panel dari dalam, jadi tidak perlu membuka port masuk.

> **Rilis stabil:** `v2.4.0`. Dari `v2.2.0` atau lebih lama, baca dulu [catatan upgrade](CHANGELOG.md#230---2026-12-23).

---

## Fitur Utama

**Deploy**
* **Tiga mode per project:** `build` dari Git, `pull` image dari registry, atau `upload` tarball hasil `docker save` untuk server terisolasi. Upload dipecah per bagian, sehingga lolos batas 100 MB Cloudflare Tunnel.
* **Satu push ke banyak server**: image di-build sekali di panel, dikirim ke registry, lalu ditarik oleh semua server secara paralel. Setiap server punya branch, folder, dan env sendiri. Lihat [Rilis ke banyak target](docs/prd/features/releases.md).
* **Registry bebas pilih**: GHCR, Docker Hub, atau registry HTTPS lain, dengan login push dan pull yang terpisah.
* **Matrix deployment**: hasil dan durasi setiap langkah di setiap server, dengan tombol untuk mengulang yang gagal saja atau rollback.
* **Migrasi database per server**: mati, manual, atau otomatis sebelum versi baru dinyalakan.
* **Webhook GitHub dan GitLab** untuk deploy otomatis saat push.

**Operasional**
* **Multi-server:** agent terhubung ke panel lewat WebSocket keluar, termasuk dari belakang NAT.
* **Domain & SSL otomatis:** Cloudflare Tunnel, Caddy, atau Nginx. Setiap server bisa memakai tunnel sendiri.
* **Daftar container aktif** di setiap server, termasuk yang tidak dijalankan Dockotter.
* **Bahasa Indonesia dan Inggris** di seluruh panel.
* **Log langsung:** build, container, dan file aplikasi seperti `storage/logs/laravel.log`.
* **Secret terenkripsi** dengan AES-256-GCM: env var, token Git, dan password registry.
* **Pemilih folder** di form project, lengkap dengan deteksi file Compose.

---

## Tech Stack

| Layer | Teknologi |
| --- | --- |
| **Backend & Runner** | Go 1.27 (static build `CGO_ENABLED=0`) |
| **HTTP Router** | `github.com/go-chi/chi/v5` |
| **Database** | SQLite via `modernc.org/sqlite` (WAL mode, foreign keys, busy timeout) |
| **Enkripsi & Auth** | AES-256-GCM, `bcrypt`, HttpOnly Session Cookie (`dockpilot_session`) |
| **Host Monitoring** | `github.com/shirou/gopsutil/v4` |
| **Docker & Logs** | Docker Go SDK + `docker compose` CLI, log real-time lewat SSE |
| **Web UI** | Svelte 5 + Vite + TypeScript + Tailwind CSS v4 (embedded via `//go:embed`) |

---

## Roadmap & Status Progres (SemVer)

Dockotter mengikuti [Semantic Versioning 2.0.0](https://semver.org/) (`vMAJOR.MINOR.PATCH`):

| Tahap | Versi | Milestone | Status | Issue |
| --- | --- | --- | --- | --- |
| **Tahap 0** | `v0.1.0` | Core Foundation (Config, AES-256-GCM Crypto, SQLite WAL & Migrations, Healthcheck, Version Info) | ✅ Selesai | — |
| **Tahap 1** | `v0.2.0` | Auth Session Cookie + Rate Limiter, Host Metrics, CRUD Projects & Encrypted Env Vault | ✅ Selesai | [#6](https://github.com/amrylil/dockpilot/issues/6) |
| **Tahap 2** | `v0.3.0` | Integrasi Docker Engine SDK, Compose CLI Wrapper, Atomic `.env` & Abstraksi `Executor` | ✅ Selesai | [#1](https://github.com/amrylil/dockpilot/issues/1) |
| **Tahap 3** | `v0.4.0` | Deployment Runner (`build`/`pull`/`upload` + Chunked Upload), Rollback & Webhooks GitHub/GitLab | ✅ Selesai | [#2](https://github.com/amrylil/dockpilot/issues/2) |
| **Tahap 4** | `v0.5.0` | Unified Real-Time Log Engine via SSE (Build, Container, `laravel.log`/Custom File) | ✅ Selesai | [#3](https://github.com/amrylil/dockpilot/issues/3) |
| **Tahap 5** | `v1.0.0` | Embedded Web UI (sekarang Svelte 5), Multi-Stage `Dockerfile` & `docker-compose.yml` | ✅ Selesai | [#4](https://github.com/amrylil/dockpilot/issues/4) |
| **Tahap 6** | `v2.0.0` | Multi-Server Agent Mode (`panel server` / `panel agent` via Outbound WebSocket) | ✅ Selesai | [#5](https://github.com/amrylil/dockpilot/issues/5) |
| — | `v2.1.0` | Domain & SSL otomatis (Cloudflare Tunnel, Caddy, Nginx) | ✅ Selesai | — |
| — | `v2.2.0` | Rebrand Dockotter & pemilih folder | ✅ Selesai | — |
| — | `v2.3.0` | Image Docker Hub, satu push ke banyak server, registry, migrasi database, tunnel per server, UI baru dalam dua bahasa | ✅ Selesai | — |
| — | `v2.3.1` | Backend dirapikan per fitur, error internal tercatat di log | ✅ Selesai | — |
| — | `v2.3.2` | Ganti password di halaman Akun, reset password lewat server, logo baru | ✅ Selesai | — |
| — | `v2.4.0` | Verifikasi dua langkah (2FA), agent wajib HTTPS | ✅ Selesai | — |

---

## Instalasi

Image resmi ada di Docker Hub: [`ulilamry/dockotter`](https://hub.docker.com/r/ulilamry/dockotter) (`amd64` dan `arm64`). Tidak perlu clone repository. Yang dibutuhkan hanya Linux dengan **Docker Engine** dan **plugin Docker Compose**.

### Cara cepat

```bash
curl -fsSL https://raw.githubusercontent.com/amrylil/dockotter/main/install.sh | bash
```

Installer menanyakan cara membuka panel:

| Pilihan | Cocok untuk | Yang dilakukan installer |
| --- | --- | --- |
| **1. Tanpa domain** | Mencoba dulu, atau akses lewat SSH | Panel hanya bisa dibuka dari server itu |
| **2. Cloudflare Tunnel** | Server di belakang NAT atau tanpa IP publik | Meminta token tunnel, lalu menjalankan `cloudflared` |
| **3. Caddy** | Server dengan IP publik, port 80 dan 443 kosong | Meminta domain, lalu menjalankan Caddy dengan HTTPS otomatis |
| **4. Nginx atau Apache** | Server yang sudah memakai salah satunya | Membuat `nginx.conf` atau `apache.conf` dan menampilkan cara memasangnya. Config web server Anda tidak disentuh |

* **Cloudflare Tunnel:** setelah terpasang, tambahkan **Public Hostname** di Cloudflare Zero Trust dengan tipe `HTTP` dan URL `panel:8080`, bukan `localhost:8080`.
* **Ganti pilihan:** jalankan perintah yang sama lagi. Database, password, dan master key tidak berubah.
* Panel dipasang di `~/dockotter`. Password admin tampil sekali di terminal dan tersimpan di `.env`. Jika port 8080 sudah dipakai, installer menawarkan port lain.

> **Backup `.env`.** Tanpa `PANEL_MASTER_KEY`, secret yang tersimpan di database tidak bisa dibuka lagi.

<details>
<summary>Instalasi tanpa tanya jawab, misalnya dari skrip</summary>

Isi variabel ini sebelum `bash`. Tanpa terminal dan tanpa `DOCKOTTER_ACCESS`, instalasi baru memakai `local`.

| Variabel | Isi |
| --- | --- |
| `DOCKOTTER_ACCESS` | `local`, `cloudflare`, `caddy`, `nginx`, atau `apache` |
| `DOCKOTTER_DOMAIN` | Domain panel, untuk `caddy`, `nginx`, dan `apache` |
| `CLOUDFLARE_TUNNEL_TOKEN` | Token tunnel, untuk `cloudflare` |
| `PANEL_HOST_PORT` | Port di `127.0.0.1` (default `8080`) |
| `PANEL_VERSION` | Tag image |
| `DOCKOTTER_DIR` | Folder instalasi (default `~/dockotter`) |

```bash
curl -fsSL https://raw.githubusercontent.com/amrylil/dockotter/main/install.sh \
  | DOCKOTTER_ACCESS=caddy DOCKOTTER_DOMAIN=panel.example.com bash
```

</details>

### Manual dengan Docker Compose

```bash
mkdir dockotter && cd dockotter
curl -fsSLO https://raw.githubusercontent.com/amrylil/dockotter/main/docker-compose.yml
(umask 077; printf 'PANEL_MASTER_KEY=%s\nPANEL_ADMIN_USER=admin\nPANEL_ADMIN_PASS=%s\n' \
  "$(openssl rand -hex 32)" "$(openssl rand -hex 12)" > .env)
docker compose up -d
```

Panel listen di `127.0.0.1:8080`. Untuk akses dari luar, pakai proxy HTTPS atau Cloudflare Tunnel, dan set `PANEL_COOKIE_SECURE=true` di `.env`. Untuk menjalankan `cloudflared` dalam stack yang sama, isi juga `CLOUDFLARE_TUNNEL_TOKEN` dan `COMPOSE_PROFILES=tunnel`, lalu jalankan lagi `docker compose up -d`.

### Update

```bash
docker compose pull && docker compose up -d
```

Jika memakai versi tetap, termasuk pra-rilis, ganti dulu `PANEL_VERSION` di `.env`. Perintah instalasi dengan `PANEL_VERSION` baru juga bisa dipakai; data dan password tidak berubah.

| Tag | Isi |
| --- | --- |
| `v2` (default) | Rilis stabil terbaru di seri 2.x |
| `vX.Y.Z` | Satu versi tetap; set `PANEL_VERSION` di `.env` |
| `latest` | Rilis stabil terbaru, termasuk pergantian `MAJOR` |

Perbarui agent di semua worker setelah memperbarui panel.

### Panel hanya lewat VPN (Tailscale)

> Perlu versi setelah `v2.4.0`.

Dengan `PANEL_PUBLIC_URL`, alamat panel di internet hanya melayani webhook dan agent. Halaman login, UI, dan API lainnya ditolak di sana, dan hanya bisa dibuka lewat alamat lain, misalnya Tailscale. Server worker tidak perlu memasang Tailscale.

| Dibuka lewat | Yang dilayani |
| --- | --- |
| `https://panel.domain-anda.com` (internet) | Webhook dan agent |
| `https://nama-server.nama-tailnet.ts.net` (Tailscale) | Semua |
| `http://127.0.0.1:8080` di server itu | Semua |

1. Pasang [Tailscale](https://tailscale.com/docs/install) di server panel dan di komputer yang boleh membuka panel, lalu masukkan semuanya ke tailnet yang sama.
2. Di halaman **DNS** Tailscale, aktifkan **MagicDNS** dan **HTTPS Certificates**. Nama server akan tercatat di log sertifikat publik, jadi jangan pakai nama yang rahasia.
3. Di server panel, buka panel untuk tailnet. Sesuaikan `8080` dengan `PANEL_HOST_PORT` Anda:
   ```bash
   sudo tailscale serve --bg 8080
   tailscale serve status        # menampilkan alamat https://...ts.net
   ```
4. Pastikan `PANEL_COOKIE_SECURE=true` di `.env`, lalu **coba login lewat alamat `ts.net` itu**. Lanjutkan hanya jika berhasil.
5. Isi alamat internet di `.env`. Pakai domain panel yang sekarang, supaya webhook dan agent yang sudah terpasang tetap jalan:
   ```bash
   PANEL_PUBLIC_URL=https://panel.domain-anda.com
   ```
6. `docker-compose.yml` dari `v2.4.0` atau lebih lama belum meneruskan nilai itu. Ambil yang baru, lalu jalankan ulang. Jika file lama pernah Anda ubah, pindahkan perubahannya dari `.bak`:
   ```bash
   grep -q PANEL_PUBLIC_URL docker-compose.yml || {
     cp docker-compose.yml docker-compose.yml.bak
     curl -fsSLO https://raw.githubusercontent.com/amrylil/dockotter/main/docker-compose.yml
   }
   docker compose up -d
   ```
7. **Periksa dari internet.** Jawabannya harus `only webhooks and agents are served at this address`:
   ```bash
   curl https://panel.domain-anda.com/
   ```

* Hapus domain lain yang masih mengarah ke panel, karena hanya alamat di `PANEL_PUBLIC_URL` yang dibatasi. Reverse proxy harus meneruskan header `Host` asli, seperti config dari installer dan Cloudflare Tunnel.
* Semua perangkat di tailnet bisa membuka halaman login. Batasi lewat [access control Tailscale](https://tailscale.com/docs/features/access-control) jika tailnet dipakai banyak orang.
* **Jika Tailscale bermasalah**, buka panel lewat SSH: `ssh -L 8080:127.0.0.1:8080 user@server-panel`, lalu `http://localhost:8080`. Jangan lupa jalur SSH ini harus tetap bisa dipakai tanpa Tailscale.
* Cara ini juga berlaku untuk WireGuard atau VPN lain.

### Ganti atau reset password

Klik nama pengguna di kanan atas, lalu ganti password di halaman **Akun**. Mengubah `PANEL_ADMIN_PASS` di `.env` tidak mengganti password, karena nilainya hanya dipakai saat panel pertama kali jalan.

Di halaman yang sama, aktifkan **verifikasi dua langkah (2FA)**. Setelah itu, login juga butuh kode dari aplikasi authenticator di ponsel. Simpan kode cadangannya di luar panel.

Lupa password? Jalankan ini di folder instalasi. Password acak yang baru tampil di terminal, dan semua session login berakhir:

```bash
docker compose exec panel panel reset-password
```

Kalau ponsel dan kode cadangan juga hilang, tambahkan `--disable-2fa` di akhir perintah.

> Perlu `v2.3.2` atau lebih baru, dan `v2.4.0` untuk 2FA. Jangan jalankan di `v2.3.1` atau lebih lama: versi itu akan mencoba menyalakan server kedua.

### Build dari source

```bash
git clone https://github.com/amrylil/dockotter.git && cd dockotter
cp .env.example .env   # ganti PANEL_MASTER_KEY dan PANEL_ADMIN_PASS
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

---

## Panduan: satu push ke banyak server

> Memerlukan `v2.3.0` atau lebih baru, di panel maupun di semua agent.

Contoh: satu aplikasi dipakai beberapa instansi, masing-masing dengan server sendiri.

```text
push ke staging ──► panel build & push image ──► server panel
push ke main ─────► panel build & push image ──► server A, B, C (paralel)
```

Server A, B, dan C hanya menarik image. Source code, token Git, dan login push tidak pernah dikirim ke sana.

### 1. Pasang panel
Ikuti [Instalasi](#instalasi) di server utama, lalu buat panel bisa diakses lewat HTTPS. Agent dan webhook memakai alamat ini.

### 2. Hubungkan setiap server
1. Buka panel lewat alamat HTTPS-nya, bukan `localhost`, karena alamat itu ikut tertulis di perintah agent.
2. Di **Cluster nodes**, isi nama di **Register worker node**, lalu salin **Worker run command**. Token hanya tampil sekali.
3. Jalankan perintah itu di server tujuan. Server itu juga butuh Docker, dan status node harus menjadi online.

### 3. Tambahkan registry
Di **Registries**, klik **Add registry**, lalu isi dua login:

| Login | Dipakai di | Izin token |
| --- | --- | --- |
| Push login | Panel saja | Tulis |
| Pull login | Semua server | Baca saja |

Klik **Test login** dari setiap node. Tes ini memastikan server bisa menjangkau registry.

### 4. Siapkan file Compose di setiap server
Letakkan sendiri file Compose di folder aplikasi, di bawah `/var/www`:

```yaml
# /var/www/app/docker-compose.yml
services:
  app:
    image: ghcr.io/org/app:${IMAGE_TAG:-latest}
    restart: unless-stopped
    env_file: .env          # ditulis oleh Dockotter
    ports:
      - "127.0.0.1:3000:3000"
```

Bagian sebelum tag pada `image:` harus sama dengan **Image reference** di project. File Compose di dalam repo Git juga harus punya service dengan `build:`, karena panel mem-build dari sana.

### 5. Buat project
Di **Add a project**, pilih mode `build`, lalu isi:
* **Target node** `local`, **Work directory** aplikasi di server panel, dan **Git branch** `staging`. Ini menjadi target utama.
* **Git repository URL**, dan **Git token** jika repo privat.
* **Registry** dari langkah 3 dan **Image reference**, misalnya `ghcr.io/org/app`.

### 6. Tambahkan target
Di **Targets** pada project, klik **Add target** untuk setiap server: pilih node-nya, isi branch `main`, dan isi folder aplikasinya.

Nilai yang sama untuk semua server diisi di **Env vault**. Nilai yang berbeda, misalnya password database, diisi lewat **Own env values** pada setiap target.

### 7. Atur migrasi database (opsional)
Di **Settings → Database migration**, isi nama service dan perintahnya, misalnya `php artisan migrate --force`. Lalu pilih mode untuk setiap target. Bawaannya mati, dan **Dockotter tidak membuat backup database**. Lihat [Migrasi database](docs/prd/features/migrations.md).

### 8. Pasang webhook
Di **Settings → Webhooks**, salin URL dan secret ke pengaturan webhook repo:
* **GitHub:** content type `application/json`, event `push`.
* **GitLab:** isi secret sebagai *secret token*, trigger *push events*.

Kalau image di-build GitHub Actions, lewati langkah ini dan ikuti [Deploy dari GitHub Actions](#deploy-dari-github-actions).

### 9. Pasang domain dengan Cloudflare Tunnel (opsional)
1. Buat **satu tunnel untuk setiap server**, dan jalankan `cloudflared` di server itu. Perintahnya ada di [Tunnel per target](docs/prd/features/domains-ssl.md#tunnel-per-target).
2. Di **Domains & SSL → Provider settings**, isi API token, account ID, serta tunnel dan zona milik panel.
3. Di **Targets**, isi **Cloudflare tunnel ID** setiap server, lalu klik **Test tunnel**.
4. Di **Domains & SSL**, pasang hostname dan pilih servernya di kolom **Tunnel**.

Semua tunnel harus berada di satu account Cloudflare.

### 10. Coba deploy
Push ke `staging` dulu, atau klik **Deploy now**. Hasil setiap server tampil di **Deployment history**. Server yang gagal tidak menghentikan server lain; setelah diperbaiki, klik **Retry failed**.

### Deploy dari GitHub Actions
Pakai cara ini jika workflow GitHub yang menjalankan test dan mem-build image. Dockotter hanya men-deploy hasilnya, dan workflow ikut merah kalau ada server yang gagal.

1. Buat project dengan mode **`pull`**, bukan `build`. Isi **Registry** dan **Image reference** seperti di langkah 5.
2. Di file Compose setiap server, pakai `image: ghcr.io/org/app:${IMAGE_TAG:-main}`.
3. Salin [contoh workflow](docs/examples/github-actions-deploy.yml) ke `.github/workflows/deploy.yml` di repo aplikasi, lalu ganti `org/app`.
4. Di repo itu, buka **Settings → Secrets and variables → Actions** dan tambahkan `DOCKOTTER_WEBHOOK_URL` serta `DOCKOTTER_WEBHOOK_SECRET`. Isinya ada di **Settings → Webhooks** project di Dockotter.
5. **Jangan pasang webhook di pengaturan repo.** Nanti deploy berjalan sebelum image selesai.

Setiap deployment memakai hash commit sebagai tag, jadi versi mana pun bisa di-rollback selama image-nya masih ada di registry.

### Batasan
* Log container serta tombol start, stop, dan restart hanya berlaku untuk target utama.
* Rollback tidak mengembalikan database.
* Image versi lama tidak dihapus otomatis, baik di server maupun di registry.
* Batasan mode lain di server remote ada di [Deployment](docs/prd/features/deployment.md#batasan-di-node-remote).

---

## Quick Start (Local Development)

### Prasyarat
* **Go** 1.27 dan **Node.js** 22
* **Docker Engine** & **Docker Compose**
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
make build-ui # Build produksi frontend Svelte ke web/dist
make build    # Build Web UI lalu compile single binary statis ke bin/panel (CGO_ENABLED=0)
make clean    # Hapus bin/ dan coverage.out
```

Cek metadata build pada binary hasil compile:
```bash
./bin/panel version
```

### Menjalankan dan memperbarui agent

1. Buka halaman **Cluster nodes** untuk mendaftarkan worker baru, lalu salin perintah jalannya.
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
| `PANEL_HOST_PORT` | `8080` | Tidak | Hanya di `docker-compose.yml`: port panel di `127.0.0.1` server |
| `PANEL_DB_PATH` | `./data/panel.db` | Tidak | Lokasi file database SQLite |
| `PANEL_DATA_DIR` | `./data` | Tidak | Direktori penyimpanan runtime (`logs/`, `uploads/`) |
| `PANEL_MASTER_KEY` | — | **Ya** | Kunci enkripsi AES-256-GCM 32-byte (64-char hex, base64, atau raw 32-byte) |
| `PANEL_ALLOWED_BASE_DIR` | `/var/www` | Tidak | Direktori dasar allowlist untuk validasi `work_dir` & `custom_log_path` |
| `PANEL_ADMIN_USER` | — | Opsional | Username admin awal (di-seed otomatis jika tabel `users` kosong) |
| `PANEL_ADMIN_PASS` | — | Opsional | Password admin awal (wajib diisi berpasangan dengan `PANEL_ADMIN_USER`). Mengubahnya setelah itu tidak berpengaruh |
| `PANEL_COOKIE_SECURE` | `false` | Tidak | Set `true` di produksi HTTPS (misal di belakang Cloudflare Tunnel) |
| `PANEL_PUBLIC_URL` | — | Tidak | Alamat `https://` di internet yang hanya melayani webhook dan agent. [Panduan](#panel-hanya-lewat-vpn-tailscale) |
| `PANEL_SESSION_TTL` | `168h` | Tidak | Masa berlaku session login (contoh: `24h`, `168h`) |
| `PANEL_TRUSTED_PROXIES` | `127.0.0.0/8,::1/128` | Tidak | IP/CIDR reverse proxy yang boleh mengirim `X-Forwarded-For`, dipisah koma. Default di `docker-compose.yml` juga mencakup `172.16.0.0/12` (jaringan Docker). Isi alamat proxy jika berada di mesin lain |

---

## Endpoint API

### Public
* `GET /api/health` — Cek kesehatan server, koneksi SQLite, dan metadata versi (`version`, `commit`, `build_date`).
* `POST /api/auth/login` — Autentikasi username/password; menerbitkan HttpOnly session cookie `dockpilot_session` (dilengkapi rate limiter per-IP).
* `POST /api/auth/logout` — Menghapus session di DB dan menghapus cookie.
* `POST /api/webhooks/github/{slug}` — Receiver webhook GitHub (verifikasi HMAC-SHA256 `X-Hub-Signature-256`; men-deploy semua target di branch itu).
* `POST /api/webhooks/gitlab/{slug}` — Receiver webhook GitLab (verifikasi `X-Gitlab-Token`; men-deploy semua target di branch itu).
* `POST /api/webhooks/github/{slug}/status` & `POST /api/webhooks/gitlab/{slug}/status` — Hasil satu rilis untuk workflow CI, dengan verifikasi yang sama.

### Authenticated (membutuhkan cookie `dockpilot_session`)
* `GET /api/auth/me` — Profil user yang sedang login.
* `GET /api/settings` — Alamat publik panel (`public_url`).
* `GET /api/auth/2fa`, `POST /api/auth/2fa/setup`, `/enable`, `/disable` — Status dan pengaturan verifikasi dua langkah.
* `PUT /api/auth/password` — Ganti password; session lain milik user itu berakhir.
* `GET /api/host/metrics` — Statistik real-time CPU, RAM, Disk (`/` & `PANEL_DATA_DIR`), uptime, dan info OS.
* `GET /api/projects` — Daftar seluruh project beserta status container live (`containers` & `container_summary`).
* `POST /api/projects` — Tambah project baru (`build` / `pull` / `upload`) dengan validasi path & enkripsi secret.
* `GET /api/projects/{id}` — Detail project beserta daftar container live (`containers` & `container_summary`).
* `PUT /api/projects/{id}` — Update konfigurasi project (termasuk opsi `rotate_webhook_secret`, `clear_git_token`, `clear_registry_pass`).
* `DELETE /api/projects/{id}` — Hapus project (beserta `env_vars` & `deployments` secara cascade).
* `POST /api/projects/{id}/actions/{action}` — Jalankan aksi stack Docker Compose (`start`, `stop`, atau `restart`) dan sinkronkan status project.
* `POST /api/projects/{id}/deploy` — Deploy manual (opsional `branch` atau `target_ids`, dan `image_tag`).
* `GET /api/projects/{id}/releases` — Riwayat per rilis, lengkap dengan hasil setiap target dan langkahnya.
* `POST /api/releases/{id}/retry` & `POST /api/releases/{id}/rollback` — Ulangi target yang gagal, atau rollback seluruh rilis.
* `GET /api/projects/{id}/targets` & `POST /api/projects/{id}/targets` — Daftar & tambah target deploy.
* `PUT /api/targets/{id}` & `DELETE /api/targets/{id}` — Ubah & hapus target.
* `GET /api/targets/{id}/env` & `PUT /api/targets/{id}/env` — Env var khusus target.
* `POST /api/targets/{id}/migrate` — Jalankan migrasi database di target.
* `POST /api/targets/{id}/tunnel/test` — Tes Cloudflare Tunnel milik target.
* `GET /api/registries` & `POST /api/registries` — Daftar & tambah registry (token tidak pernah dikirim ke client).
* `PUT /api/registries/{id}`, `DELETE /api/registries/{id}`, `POST /api/registries/{id}/test` — Ubah, hapus, dan tes login registry.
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
* `DELETE /api/nodes/{id}` — Hapus worker node (melindungi node lokal `#1` dan node yang masih dipakai target).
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
dockotter/
├── .github/workflows/            # Rilis image ke Docker Hub
├── cmd/panel/main.go             # Entrypoint binary & graceful shutdown
├── internal/
│   ├── agent/                    # WebSocket Hub, Outbound Client, RPC protocol, RemoteExecutor
│   ├── api/                      # HTTP router, auth, middleware, rate limiter, handlers, integration tests
│   ├── config/                   # Loader & validator env PANEL_*
│   ├── crypto/                   # Helper enkripsi AES-256-GCM & masking secret
│   ├── db/                       # SQLite connector (WAL), embedded SQL migrations, query layer
│   ├── domains/                  # Cloudflare Tunnel + Caddy/Nginx proxy domain automation
│   ├── gitrepo/                  # Clone & sinkronisasi repository Git
│   ├── metrics/                  # Host resource collector (gopsutil/v4)
│   ├── version/                  # Build metadata (Version, Commit, BuildDate) & SemVer compatibility
│   ├── docker/                   # Docker SDK & Compose wrapper
│   ├── executor/                 # Kontrak Executor & multi-node Resolver
│   ├── runner/                   # Queue & eksekutor build/pull/upload/rollback
│   ├── webhook/                  # Verifier webhook GitHub & GitLab
│   └── logtail/                  # Container & file app log streamer/parser
├── web/                          # Embedded Svelte 5 + Vite + Tailwind Web UI (`//go:embed all:dist`)
├── docs/                         # PRD fitur, arsitektur, dan panduan kontributor
├── .dockerignore
├── AGENTS.md
├── .env.example
├── CHANGELOG.md
├── Dockerfile
├── Makefile
├── PLAN.md
├── blueprint-self-hosted-paas-ci-cd-control-panel-go.md
├── docker-compose.build.yml      # Build panel dari source
├── docker-compose.yml
└── install.sh
```

---

## Referensi Dokumen

* [Dokumentasi fitur](./docs/prd/features/) dan [gambaran produk](./docs/prd/00-overview.md)
* [Kontrak API](./docs/architecture/api-contracts.md) dan [skema database](./docs/architecture/database-schema.md)
* [Panduan kontributor (`AGENTS.md`)](./AGENTS.md)
* [Rencana awal (`PLAN.md`)](./PLAN.md), sebagian sudah usang
* [Blueprint awal](./blueprint-self-hosted-paas-ci-cd-control-panel-go.md), sebagian sudah usang
* [Riwayat Perubahan (`CHANGELOG.md`)](./CHANGELOG.md)
* [Lisensi (`LICENSE`)](./LICENSE)
