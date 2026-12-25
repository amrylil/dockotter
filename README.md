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
  <a href="#daftar-tutorial">Daftar tutorial</a> ·
  <a href="#pemecahan-masalah">Pemecahan masalah</a> ·
  <a href="./CHANGELOG.md">Changelog</a> ·
  <a href="./design/brand/BRAND_GUIDELINES.md">Brand Guidelines</a>
</p>

---

**Dockotter** *(sebelumnya DockPilot)* adalah panel self-hosted untuk men-deploy aplikasi Docker Compose, baik di satu server maupun di banyak server sekaligus. Panel berupa satu binary Go dengan UI dan database SQLite di dalamnya. Server lain cukup menjalankan agent, yang menghubungi panel dari dalam, jadi tidak perlu membuka port masuk.

> **Rilis stabil:** `v2.8.0`. Dari `v2.2.0` atau lebih lama, baca dulu [catatan upgrade](CHANGELOG.md#230---2026-12-23).

---

## Fitur Utama

**Deploy**
* **Tiga mode per project:** `build` dari Git, `pull` image dari registry, atau `upload` tarball hasil `docker save` untuk server terisolasi. Upload dipecah per bagian, sehingga lolos batas 100 MB Cloudflare Tunnel.
* **Satu push ke banyak server**: image di-build sekali di panel, dikirim ke registry, lalu ditarik oleh semua server secara paralel. Setiap server punya branch, folder, dan env sendiri. Lihat [Rilis ke banyak target](docs/prd/features/releases.md).
* **File Compose dari repo**: cukup diubah sekali di Git, lalu ikut terkirim ke semua server dan ikut kembali saat rollback.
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
* **Backup satu file**: semua data panel dalam satu file terkunci password, siap dipulihkan di server baru. Lihat [Backup panel](#backup-panel).
* **Pemilih folder** di form project, lengkap dengan deteksi file Compose.

---

## Daftar tutorial

| Saya ingin... | Buka |
| --- | --- |
| Memasang panel | [Instalasi](#instalasi) |
| Membuka panel dari komputer lain | [Lewat SSH](#lewat-ssh), [lewat domain](#lewat-domain), atau [hanya lewat VPN](#panel-hanya-lewat-vpn-tailscale) |
| Ganti password, mengaktifkan 2FA, atau lupa password | [Akun dan password](#akun-dan-password) |
| Menghubungkan server lain | [Menghubungkan server](#menghubungkan-server) |
| Memakai GHCR, Docker Hub, atau registry sendiri | [Menambahkan registry](#menambahkan-registry) |
| Men-deploy aplikasi pertama | [Aplikasi pertama di satu server](#panduan-aplikasi-pertama-di-satu-server) |
| Satu push langsung ke banyak server | [Satu push ke banyak server](#panduan-satu-push-ke-banyak-server) |
| Tetap memakai GitHub Actions | [Deploy dari GitHub Actions](#deploy-dari-github-actions) |
| Mengisi env, memasang webhook, atau migrasi database | [Mengelola aplikasi](#mengelola-aplikasi) |
| Memasang domain aplikasi | [Domain aplikasi](#domain-aplikasi) |
| Melihat log atau kembali ke versi sebelumnya | [Log](#log) dan [rollback](#rollback-dan-mengulang-yang-gagal) |
| Memperbarui panel dan agent | [Update](#update) |
| Backup, restore, atau pindah server | [Backup panel](#backup-panel), [restore](#restore-panel), [pindah server](#pindah-ke-server-lain) |
| Mengamankan panel | [Keamanan](#keamanan) |

Nama menu dan tombol di panduan ini memakai bahasa Inggris. Bahasa panel bisa diganti kapan saja di panel.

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

> **Jaga `.env`.** Tanpa `PANEL_MASTER_KEY`, secret yang tersimpan di database tidak bisa dibuka lagi. Buat juga [backup panel](#backup-panel) secara berkala.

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

### Build dari source

```bash
git clone https://github.com/amrylil/dockotter.git && cd dockotter
cp .env.example .env   # ganti PANEL_MASTER_KEY dan PANEL_ADMIN_PASS
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

### Setelah terpasang

1. Buka panel. Tanpa domain, panel hanya bisa dibuka dari server itu atau [lewat SSH](#lewat-ssh).
2. Login dengan `admin` dan password dari terminal. Kalau terlewat, password awal ada di `PANEL_ADMIN_PASS` di `.env`.
3. [Ganti password dan aktifkan 2FA](#akun-dan-password).
4. Simpan salinan `.env` di luar server.
5. Lanjut ke [aplikasi pertama](#panduan-aplikasi-pertama-di-satu-server).

Semua perintah `docker compose` untuk panel di bawah dijalankan di folder instalasi: `cd ~/dockotter`.

---

## Membuka panel

### Lewat SSH

Cocok untuk mencoba dulu tanpa domain. Jalankan ini di komputer Anda, bukan di server:

```bash
ssh -L 8080:127.0.0.1:8080 user@server-panel
```

Biarkan terminalnya terbuka, lalu buka `http://localhost:8080`. Jika `PANEL_HOST_PORT` di server bukan 8080, ganti angka yang terakhir.

Webhook dan agent tidak bisa memakai jalur ini. Keduanya butuh alamat HTTPS.

### Lewat domain

Jalankan lagi [perintah instalasi](#cara-cepat), lalu pilih Cloudflare Tunnel, Caddy, Nginx, atau Apache. Installer juga mengisi `PANEL_COOKIE_SECURE=true`, sehingga setelah itu login harus lewat HTTPS.

* **Cloudflare Tunnel:** buat tunnel di Cloudflare Zero Trust, masukkan tokennya ke installer, lalu tambahkan **Public Hostname** dengan tipe `HTTP` dan URL `panel:8080`.
* **Caddy:** arahkan DNS domain ke IP server dan buka port 80 dan 443 sebelum menjalankan installer.
* **Nginx atau Apache:** ikuti perintah yang ditampilkan installer, termasuk pemasangan sertifikat dengan `certbot`.

### Panel hanya lewat VPN (Tailscale)

> Perlu `v2.5.0` atau lebih baru.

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

---

## Akun dan password

Klik nama pengguna di kanan atas untuk membuka halaman **Account**.

### Ganti password

Isi password lama dan password baru, minimal 12 karakter. Perangkat lain langsung keluar.

Mengubah `PANEL_ADMIN_PASS` di `.env` **tidak** mengganti password. Nilai itu hanya dipakai saat panel pertama kali jalan.

### Mengaktifkan 2FA

> Perlu `v2.4.0` atau lebih baru.

1. Di **Two-factor authentication**, klik **Set up** dan isi password.
2. Scan kode QR dengan aplikasi authenticator, misalnya Google Authenticator, Microsoft Authenticator, atau 2FAS.
3. Isi 6 digit yang tampil di aplikasi, lalu klik **Turn on**.
4. Simpan 10 kode cadangan **di luar panel**. Kode ini hanya tampil sekali, dan masing-masing hanya bisa dipakai sekali.

Setelah itu, login butuh password dan kode dari aplikasi. Kalau ponsel hilang, pakai salah satu kode cadangan.

### Lupa password

Jalankan ini di folder instalasi. Password acak yang baru tampil di terminal, dan semua session login berakhir:

```bash
docker compose exec panel panel reset-password
```

Kalau ponsel dan kode cadangan 2FA juga hilang:

```bash
docker compose exec panel panel reset-password --disable-2fa
```

> Perlu `v2.3.2` atau lebih baru. Jangan jalankan di `v2.3.1` atau lebih lama: versi itu akan mencoba menyalakan server kedua.

---

## Server dan registry

### Menghubungkan server

Server tempat panel terpasang sudah tersedia sebagai node `local`. Server lain menjalankan agent, yang menghubungi panel lewat koneksi keluar. Server itu tidak perlu membuka port, dan panel tidak menyimpan kunci SSH-nya.

**Yang dibutuhkan:** panel yang bisa dibuka lewat HTTPS, dan Docker di server tujuan.

1. Buka panel lewat alamat HTTPS-nya, karena alamat itu ikut tertulis di perintah agent. Kalau panel dibuka lewat `localhost`, ganti alamat setelah `--server=` dengan alamat HTTPS panel.
2. Di **Cluster nodes**, isi nama di **Register worker node**, lalu salin **Worker run command**. Token hanya tampil sekali.
3. Masuk ke server tujuan lewat SSH, lalu tempel perintah itu. Bentuknya:
   ```bash
   docker run -d --name dockpilot-agent --restart unless-stopped \
     -v /var/run/docker.sock:/var/run/docker.sock \
     -v /var/www:/var/www \
     ulilamry/dockotter:vX.Y.Z agent --server=https://panel.domain-anda.com --token=AGENT_TOKEN --name=server-a
   ```
4. Status node di panel harus menjadi online. Jika tidak, lihat [Agent offline](#agent-offline).

Agent menolak alamat `http://`, kecuali untuk panel di mesin yang sama. Token, nilai env, dan login registry lewat koneksi ini.

### Folder aplikasi yang berbeda per server

> Perlu panel `v2.8.0` atau lebih baru.

Bawaannya, semua aplikasi harus berada di bawah `/var/www`. Untuk server yang memakai folder lain, misalnya `/www/wwwroot` pada aaPanel, atur di **Cluster nodes**:

* **Server baru:** isi **App folder** saat mendaftarkannya.
* **Server yang sudah terdaftar:** klik **Change folder**. Agent terputus dan mendapat token baru, jadi hapus agent lama dengan `docker rm -f dockpilot-agent`, lalu tempel perintah yang tampil. Aplikasi tetap berjalan.

Setiap server punya satu folder, dan agent hanya mendapat akses tulis ke folder itu. Folder tidak bisa diganti selama masih ada project di luar folder yang baru. Untuk server panel sendiri, folder diatur lewat `PANEL_ALLOWED_BASE_DIR`.

### Memperbarui agent atau mengganti token

Lakukan ini setelah memperbarui panel, saat token bocor, atau saat alamat panel berubah. Aplikasi di server itu tidak ikut berhenti.

1. Pastikan tidak ada deploy atau migrasi yang sedang berjalan di server itu.
2. Di **Cluster nodes**, klik **Rotate token**, lalu salin perintah yang baru. Versi image-nya sudah sama dengan versi panel. Agent lama langsung terputus.
3. Di server tujuan, hapus agent lama, lalu tempel perintah baru:
   ```bash
   docker rm -f dockpilot-agent
   ```

### Menambahkan registry

Registry menyimpan image, dan wajib jika satu project di-deploy ke lebih dari satu server. Pilihannya GHCR, Docker Hub, atau registry HTTPS lain.

Di **Registries**, klik **Add registry**, lalu isi dua login:

| Login | Dipakai di | Izin token | GHCR (classic token) | Docker Hub (access token) |
| --- | --- | --- | --- | --- |
| Push login | Panel saja | Tulis | `write:packages` | Read & Write |
| Pull login | Semua server | Baca saja | `read:packages` | Read-only |

Klik **Test login** dari setiap node. Tes ini memastikan server bisa menjangkau registry.

---

## Panduan: aplikasi pertama di satu server

Pilih mode sesuai asal image:

| Mode | Cocok untuk | Yang dilakukan Dockotter |
| --- | --- | --- |
| [`build`](#mode-build-dari-git) | Source code di GitHub, GitLab, atau server Git lain | Mengambil kode, mem-build, lalu menyalakan |
| [`pull`](#mode-pull-dari-registry) | Image sudah ada di registry | Menarik image, lalu menyalakan |
| [`upload`](#mode-upload-dari-file) | Server tidak bisa menjangkau Git atau registry | Memuat file image yang Anda upload, lalu menyalakan |

Semua folder aplikasi harus berada di bawah `/var/www`, atau di [folder yang diatur untuk server itu](#folder-aplikasi-yang-berbeda-per-server).

### Mode `build`: dari Git

1. Siapkan `Dockerfile` dan file Compose di repo:
   ```yaml
   # docker-compose.yml
   services:
     app:
       build: .
       restart: unless-stopped
       env_file: .env          # ditulis oleh Dockotter
       ports:
         - "127.0.0.1:3000:3000"
   ```
   Masukkan `.env` ke `.gitignore` dan `.dockerignore`, karena Dockotter menulis file itu di folder aplikasi.
2. Di **Add a project**, pilih mode `build`, lalu isi **Git repository URL** dan **Git branch**.
3. Jika repo privat, isi **Git token** yang hanya punya izin baca: *Contents: Read-only* di GitHub, atau `read_repository` di GitLab.
4. Biarkan **Registry** kosong, lalu pilih servernya di **Target node**.
5. Isi **Work directory**, misalnya `/var/www/toko`. Foldernya harus baru atau kosong, karena repo di-clone ke sana.
6. Isi [env](#mengisi-env) jika perlu, lalu klik **Deploy now**.

Supaya deploy berjalan sendiri setiap ada push, [pasang webhook](#memasang-webhook).

### Mode `pull`: dari registry

1. Buat folder aplikasi di server, misalnya `/var/www/toko`, dan letakkan file Compose di sana:
   ```yaml
   # /var/www/toko/docker-compose.yml
   services:
     app:
       image: ghcr.io/org/toko:${IMAGE_TAG:-latest}
       restart: unless-stopped
       env_file: .env
       ports:
         - "127.0.0.1:3000:3000"
   ```
2. Jika image privat, [tambahkan registry](#menambahkan-registry) dulu.
3. Di **Add a project**, pilih mode `pull`, lalu isi **Image reference** (`ghcr.io/org/toko`), **Registry**, node, dan foldernya.
4. Klik **Deploy now**. Isi `IMAGE_TAG` untuk memilih versi. Tanpa itu, tag mengikuti file Compose dan versi itu tidak bisa dijadikan tujuan rollback.

### Mode `upload`: dari file

1. Di komputer Anda, build image untuk arsitektur server, lalu simpan ke file:
   ```bash
   docker build --platform linux/amd64 -t toko:latest .
   docker save toko:latest | gzip > toko.tar.gz
   ```
2. Buat folder aplikasi di server dan letakkan file Compose dengan `image: toko:latest`, tanpa `build:`.
3. Di **Add a project**, pilih mode `upload`, lalu isi **Image reference** `toko:latest`, node, dan foldernya.
4. Klik **Upload image** dan pilih file tadi. Yang diterima `.tar`, `.tar.gz`, dan `.tgz`.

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
Ikuti [Instalasi](#instalasi) di server utama, lalu [buka panel lewat domain](#lewat-domain). Agent dan webhook memakai alamat HTTPS ini.

### 2. Hubungkan setiap server
Ikuti [Menghubungkan server](#menghubungkan-server) untuk server A, B, dan C. Semua node harus online.

### 3. Tambahkan registry
Ikuti [Menambahkan registry](#menambahkan-registry), lalu klik **Test login** dari setiap node.

### 4. Siapkan file Compose di setiap server
Letakkan sendiri file Compose di folder aplikasi, di bawah `/var/www` atau [folder server itu](#folder-aplikasi-yang-berbeda-per-server).

> **Mulai `v2.6.0`**, langkah ini bisa dilewati: aktifkan **Send the Compose file from the repository** di project. Setiap deploy lalu mengirim file Compose dari repo ke semua server dan membuat foldernya. Pakai `image:` seperti di bawah, dan jangan me-mount file lain dari repo. Port yang berbeda per server diisi lewat env, misalnya `"127.0.0.1:${APP_PORT}:3000"`.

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
Ikuti [Migrasi database](#migrasi-database). Setiap target punya modenya sendiri, dan bawaannya mati.

### 8. Pasang webhook
Ikuti [Memasang webhook](#memasang-webhook). Kalau image di-build GitHub Actions, lewati langkah ini dan ikuti [Deploy dari GitHub Actions](#deploy-dari-github-actions).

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

## Mengelola aplikasi

### Mengisi env

1. Buka project, lalu **Env vault**.
2. Isi satu per satu, atau pilih **Bulk .env** untuk menempel isi file `.env` sekaligus.
3. Klik **Save variables**, lalu **Deploy now**.

* Perubahan **baru berlaku setelah deploy berikutnya**. Tombol restart tidak memakai nilai baru.
* `.env` di folder aplikasi ditimpa setiap deploy, jadi jangan mengeditnya langsung di server.
* Untuk nilai yang berbeda per server, buka **Targets**, lalu **Own env values**. Nilai di sana menggantikan nilai bersama.

### Memasang webhook

Webhook membuat push ke repo langsung men-deploy semua target yang mengikuti branch itu. Panel harus punya alamat HTTPS yang bisa dijangkau dari internet.

1. Di project, buka **Settings → Webhooks**, lalu salin URL dan secret.
2. Pasang di repo:
   * **GitHub:** *Settings → Webhooks → Add webhook*. Isi *Payload URL* dan *Secret*, pilih content type `application/json` dan event `push`.
   * **GitLab:** *Settings → Webhooks*. Isi URL, masukkan secret sebagai *secret token*, lalu pilih *push events*.
3. Push ke branch project, lalu lihat hasilnya di **Deployment history**.

Jika tidak ada deploy yang muncul, lihat [Push tidak men-deploy](#push-tidak-men-deploy). Mode `upload` tidak bisa memakai webhook.

### Migrasi database

1. Di **Settings → Database migration**, isi nama service di file Compose dan perintahnya, misalnya `php artisan migrate --force`. Jika memakai `&&` atau `$VAR`, tulis sebagai `sh -c "..."`.
2. Di **Targets**, pilih mode untuk setiap server:

| Mode | Saat deploy | Tombol **Run migration** |
| --- | --- | --- |
| Mati (bawaan) | Tidak ada migrasi | Tidak ada |
| Manual | Tidak ada migrasi | Ada |
| Otomatis | Berjalan sebelum versi baru dinyalakan. Jika gagal, versi lama tetap berjalan | Ada |

> **Dockotter tidak membuat backup database aplikasi**, dan rollback tidak mengembalikannya. [Backup dulu](#backup-database-aplikasi). Detail lain ada di [Migrasi database](docs/prd/features/migrations.md).

### Domain aplikasi

Contoh di bawah memakai aplikasi di port 3000. Ikuti salah satu.

**Nginx yang sudah ada di server.** Buat `/etc/nginx/conf.d/toko.conf`:

```nginx
server {
    listen 80;
    server_name toko.domain-anda.com;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

```bash
sudo nginx -t && sudo systemctl reload nginx
sudo certbot --nginx -d toko.domain-anda.com
```

**Caddy atau Cloudflare Tunnel dari installer.** Keduanya berjalan di dalam container, jadi `127.0.0.1:3000` tidak menunjuk ke aplikasi Anda. Hubungkan aplikasi ke jaringan panel di file Compose-nya, lalu deploy:

```yaml
services:
  app:
    # ...isi yang sudah ada
    networks:
      default:
      dockotter:
        aliases: [toko]          # harus unik di antara semua aplikasi

networks:
  dockotter:
    name: dockotter_default      # sesuai nama folder instalasi panel
    external: true
```

Alamat aplikasi menjadi `http://toko:3000`, dengan port di dalam container. Hubungkan hanya aplikasi yang Anda percaya, karena dari jaringan itu panel bisa dijangkau langsung.

* **Caddy:** tambahkan blok ini ke `~/dockotter/caddy/Caddyfile`, lalu jalankan `docker compose restart caddy` di folder panel:
  ```caddyfile
  toko.domain-anda.com {
      reverse_proxy toko:3000
  }
  ```
  Jika installer dijalankan lagi, file ini bisa ditulis ulang. Versi Anda tersimpan sebagai `Caddyfile.bak`.
* **Cloudflare Tunnel:** isi **Domains & SSL → Provider settings** dengan API token, account ID, tunnel ID, dan zone ID. Token butuh izin *Cloudflare Tunnel: Edit* dan *DNS: Edit*. Setelah itu, pasang hostname dengan upstream `http://toko:3000`.

**Server lain dengan Cloudflare Tunnel.** Setiap server butuh tunnel sendiri. Ikuti [langkah 9](#9-pasang-domain-dengan-cloudflare-tunnel-opsional).

Panel juga bisa menulis file config Caddy dan Nginx, tetapi hanya di mesin panel dan butuh penyesuaian. Lihat [Domain & SSL](docs/prd/features/domains-ssl.md#catatan-operasional).

### Log

Buka project, lalu **Live logs**:

| Tab | Isi |
| --- | --- |
| **Build logs** | Setiap langkah deploy |
| **Container logs** | Output container |
| **App logs** | File log aplikasi, misalnya `storage/logs/laravel.log` |

Untuk **App logs**, isi **Custom log path** di **Settings** dan pilih parser `plain`, `json`, atau `laravel`. File itu harus ada di bawah `/var/www` di server, jadi folder log di container perlu di-mount ke sana.

Log container dan log aplikasi hanya tersedia untuk target utama. Untuk server lain, pakai `docker logs` di server itu.

### Rollback dan mengulang yang gagal

* **Rollback:** di **Deployment history**, klik **Rollback** pada deployment yang sukses.
* **Retry failed:** mengulang hanya server yang gagal. Server yang sudah berhasil tidak disentuh.

Sebelum rollback, ingat:
* Database tidak ikut kembali, dan env yang dipakai adalah nilai yang sekarang.
* Pada mode `pull`, hanya deployment yang mencatat `IMAGE_TAG` yang bisa dituju.
* Image versi itu harus masih ada di server atau registry.

### Membersihkan image lama

Image versi lama tidak dihapus otomatis. Periksa pemakaian disk dengan `docker system df`, lalu hapus image yang tidak diperlukan dengan `docker image rm`.

> `docker image prune -a` menghapus semua image yang tidak dipakai container, termasuk cadangan rollback `dockpilot-<slug>:dep-<id>`.

### Menghapus project

Pakai **Settings → Danger zone**. Container, file di server, dan image di registry tidak ikut terhapus. Untuk mematikan aplikasinya, klik **Stop** dulu sebelum menghapus project.

---

## Perawatan

### Update

[Backup panel](#backup-panel) dulu, lalu di folder instalasi:

```bash
docker compose pull && docker compose up -d
docker compose exec panel panel version
```

Setelah itu, [perbarui agent](#memperbarui-agent-atau-mengganti-token) di semua server. Jangan memperbarui saat ada deploy yang berjalan, karena deploy itu akan ditandai gagal.

Versi yang dipakai ditentukan `PANEL_VERSION` di `.env`:

| Tag | Isi |
| --- | --- |
| `v2` (default) | Rilis stabil terbaru di seri 2.x |
| `vX.Y.Z` | Satu versi tetap; set `PANEL_VERSION` di `.env` |
| `latest` | Rilis stabil terbaru, termasuk pergantian `MAJOR` |

### Backup panel

Isi backup: project, target, env, registry, domain, node, user, dan riwayat deploy, tanpa isi log. **Database dan file aplikasi Anda tidak termasuk.**

#### Dari panel

Tersedia mulai v2.7.0. Panel dan aplikasi tetap berjalan.

1. Buka menu **Backup**.
2. Isi password login Anda, lalu buat **Backup password** (minimal 12 karakter).
3. Klik **Download backup**, lalu simpan filenya di luar server.

File ini bisa [dipulihkan](#restore-panel) di server mana pun tanpa `.env` lama, karena master key sudah ada di dalamnya.

> **Simpan Backup password di tempat terpisah dari filenya.** Kalau lupa, file itu tidak bisa dibuka siapa pun. Siapa pun yang punya keduanya bisa membaca semua secret Anda.

#### Dari terminal

Untuk v2.6.0 atau lebih lama, atau saat panel tidak bisa dibuka. Panel berhenti beberapa detik, sedangkan aplikasi tetap berjalan. Pastikan tidak ada deploy yang sedang berjalan.

```bash
cd ~/dockotter
docker compose stop panel
sudo sh -c 'umask 077; tar czf backup-panel-$(date +%F-%H%M).tar.gz --exclude=data/uploads --exclude=data/builds --exclude=data/logs data'
docker compose start panel
sudo ls -lh backup-panel-*.tar.gz
```

Salin hasilnya ke luar server:

```bash
sudo chown $USER backup-panel-*.tar.gz                       # di server
scp 'user@server-panel:dockotter/backup-panel-*.tar.gz' .    # di komputer Anda
```

> **Backup dari terminal tidak berisi master key.** Simpan `.env` juga, di tempat terpisah. Tanpa `PANEL_MASTER_KEY` yang sama, env, token, dan 2FA di dalamnya tidak bisa dibuka.

<details>
<summary>Backup otomatis setiap hari, tanpa menghentikan panel</summary>

Pasang `sqlite3` (`sudo apt install sqlite3`), lalu buat `/etc/cron.daily/dockotter-backup`. Ganti `/home/USER` dengan folder Anda:

```sh
#!/bin/sh
set -e
umask 077
cd /home/USER/dockotter
mkdir -p backup
sqlite3 data/panel.db ".backup backup/panel-$(date +%F).db"
find backup -name 'panel-*.db' -mtime +14 -delete
```

Aktifkan dan coba sekali:

```bash
sudo chmod 755 /etc/cron.daily/dockotter-backup
sudo /etc/cron.daily/dockotter-backup && sudo ls -lh ~/dockotter/backup
```

Backup lebih dari 14 hari dihapus otomatis. File ini masih ada di server yang sama, jadi tetap salin ke tempat lain secara berkala.

Jangan menyalin `panel.db` dengan `cp` saat panel berjalan. Perubahan terakhir bisa belum ada di file itu.

</details>

### Restore panel

#### Backup dari panel (`.backup`)

> Restore **mengganti semua data** di panel itu.

1. Pastikan panel tujuan memakai versi yang sama atau lebih baru, dan tidak ada deploy yang berjalan.
2. Buka **Backup → Restore a backup**, lalu pilih filenya.
3. Isi **Backup password** dan password login panel tujuan saat ini.
4. Klik **Replace data with this backup**, lalu masuk dengan username, password, dan 2FA **dari backup**.

Data yang diganti disimpan di `data/before-restore-<waktu>.db`. Untuk kembali ke data itu, ganti `WAKTU` dengan nama file Anda:

```bash
cd ~/dockotter
docker compose stop panel
sudo sh -c 'd=batal-restore-$(date +%F-%H%M%S); mkdir -m 700 $d && mv data/panel.db* $d/ && cp data/before-restore-WAKTU.db data/panel.db'
docker compose start panel
```

#### Backup dari terminal

Ganti `TANGGAL` dengan nama file Anda. Data yang sekarang dipindahkan ke folder `sebelum-restore-...`, tidak dihapus:

```bash
cd ~/dockotter
docker compose stop panel
sudo sh -c 'd=sebelum-restore-$(date +%F-%H%M%S); mkdir -m 700 $d && mv data/panel.db* $d/ && tar xzf backup-panel-TANGGAL.tar.gz'
docker compose up -d
```

Untuk backup harian, ganti `tar xzf backup-panel-TANGGAL.tar.gz` dengan `cp backup/panel-TANGGAL.db data/panel.db`.

`PANEL_MASTER_KEY` di `.env` harus sama dengan saat backup dibuat. Password dan 2FA ikut kembali ke keadaan saat itu.

### Pindah ke server lain

1. Di server lama, [unduh backup dari panel](#dari-panel). Lalu matikan panelnya, supaya tidak ada dua panel yang men-deploy:
   ```bash
   cd ~/dockotter && docker compose down
   ```
2. Di server baru, [pasang panel](#cara-cepat) seperti biasa. Pakai domain dan cara akses yang sama, termasuk token Cloudflare Tunnel jika ada.
3. Jika di `.env` lama ada pengaturan tambahan, misalnya `PANEL_PUBLIC_URL`, salin barisnya ke `.env` baru, lalu jalankan `docker compose up -d`. **Jangan** salin `PANEL_MASTER_KEY`.
4. Buka panel baru, misalnya [lewat SSH](#lewat-ssh), dan masuk dengan password dari installer. [Pulihkan backup](#restore-panel) di sana.
5. Arahkan DNS ke server baru. Dengan token tunnel yang sama, langkah ini tidak perlu.
6. Periksa menu **Cluster nodes**. Jika domain panel tetap sama, semua agent tersambung kembali sendiri.

Yang tidak ikut pindah:
* **Aplikasi di node `local`.** Salin `/var/www` dan databasenya sendiri, lalu deploy ulang.
* **Config domain Caddy dan Nginx.** Atur lagi foldernya di server baru, lalu klik **Re-sync** pada setiap domain di menu **Domains & SSL**.
* **Isi log deploy lama.** Riwayatnya tetap ada.

Setelah semuanya jalan, folder `~/dockotter` di server lama boleh dihapus.

<details>
<summary>Pindah dari v2.6.0 atau lebih lama, tanpa menu Backup</summary>

1. Pasang Docker di server baru.
2. Di server lama, matikan panel dan bungkus seluruh foldernya. File ini berisi `.env`, jadi perlakukan sebagai rahasia:
   ```bash
   cd ~/dockotter && docker compose down
   cd ~ && sudo sh -c 'umask 077; tar czf dockotter-pindah.tar.gz dockotter' && sudo chown $USER dockotter-pindah.tar.gz
   ```
3. Salin file itu ke home di server baru dengan `scp`, lalu jalankan di sana:
   ```bash
   cd ~ && sudo tar xzf dockotter-pindah.tar.gz
   sudo chown $USER dockotter dockotter/.env
   cd dockotter && docker compose up -d
   ```
4. Arahkan DNS ke server baru. Dengan Cloudflare Tunnel, langkah ini tidak perlu.
5. Setelah semuanya jalan, hapus `dockotter-pindah.tar.gz` di kedua server.

</details>

### Backup database aplikasi

Jalankan di folder aplikasi. Contoh ini memakai service bernama `db` dengan image resmi:

```bash
# PostgreSQL
docker compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' | gzip > backup-db-$(date +%F).sql.gz

# MySQL
docker compose exec -T db sh -c 'exec mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" --single-transaction "$MYSQL_DATABASE"' | gzip > backup-db-$(date +%F).sql.gz

ls -lh backup-db-*.sql.gz      # pastikan ukurannya wajar
```

### Kembali ke versi lama

1. Isi versi yang dituju di `.env`, misalnya `PANEL_VERSION=v2.4.0`.
2. Jalankan `docker compose up -d`.
3. Jika panel bermasalah, [restore](#restore-panel) backup yang dibuat sebelum update.

Versi lama mungkin tidak mengenal fitur keamanan yang baru. Contohnya, `v2.3.2` mengabaikan 2FA, dan `v2.4.0` mengabaikan `PANEL_PUBLIC_URL`.

### Mencopot

* **Agent:** `docker rm -f dockpilot-agent` di server itu, lalu hapus target di sana dan node-nya di panel.
* **Panel:** `docker compose down` di folder instalasi. Data tetap ada di folder itu sampai Anda menghapusnya.

Aplikasi yang sudah di-deploy tetap berjalan.

---

## Keamanan

> Panel dan agent memegang akses Docker, yang setara dengan akses root di servernya. Siapa pun yang bisa login ke panel praktis menguasai semua server yang terhubung.

**Sebelum dipakai sungguhan:**

- [ ] Panel hanya dibuka lewat HTTPS, dengan `PANEL_COOKIE_SECURE=true`.
- [ ] Password awal sudah diganti dan [2FA](#mengaktifkan-2fa) aktif.
- [ ] Panel [hanya bisa dibuka lewat VPN](#panel-hanya-lewat-vpn-tailscale), jika memungkinkan.
- [ ] Port panel tetap di `127.0.0.1`, tidak dibuka langsung ke internet.
- [ ] Port aplikasi ditulis `127.0.0.1:3000:3000` jika ada proxy di depannya. Port yang dibuka Docker bisa melewati aturan `ufw`.
- [ ] Pull login registry dan token Git hanya punya izin baca.
- [ ] `.env` dan [backup](#backup-panel) tersimpan di luar server, di tempat terpisah.
- [ ] Panel dan semua agent memakai versi terbaru.

**Yang sudah ditangani Dockotter:**

| Bagian | Perlindungan |
| --- | --- |
| Secret | Env, token Git, dan login registry dienkripsi dengan AES-256-GCM |
| Password dan token | Password disimpan sebagai hash bcrypt; token session dan agent sebagai hash SHA-256 |
| Login | Percobaan dibatasi per IP, 2FA opsional, cookie `HttpOnly` |
| Webhook | Ditolak jika tanda tangan atau tokennya salah |
| Agent | Wajib HTTPS, token bisa diganti kapan saja |
| Folder | Path project dibatasi di `PANEL_ALLOWED_BASE_DIR` |

Semua user panel punya akses penuh. Pembagian hak akses dan catatan aktivitas belum tersedia.

---

## Pemecahan masalah

Mulai dari log. Panel: `docker compose logs --tail 100 panel` di folder instalasi. Deploy: klik **Log** pada baris yang gagal.

### Tidak bisa login

| Gejala | Penyebab dan solusi |
| --- | --- |
| Password benar, tetapi kembali ke halaman login | `PANEL_COOKIE_SECURE=true` sedangkan panel dibuka lewat `http://`. Buka lewat HTTPS |
| Lewat SSH (`localhost`) gagal, lewat domain bisa | Sebagian browser, seperti Safari, menolak cookie aman di `http://localhost`. Pakai Chrome atau Firefox |
| Kode 2FA selalu ditolak | Jam server atau ponsel tidak tepat. Periksa dengan `timedatectl` |
| Terlalu banyak percobaan | Tunggu 1 menit untuk password, atau 15 menit untuk kode 2FA |
| `only webhooks and agents are served at this address` | Itu alamat `PANEL_PUBLIC_URL`. Buka panel lewat VPN atau [SSH](#lewat-ssh) |
| Lupa password | [Reset lewat server](#lupa-password) |

### Agent offline

Jalankan `docker logs --tail 50 dockpilot-agent` di server itu:

| Isi log | Solusi |
| --- | --- |
| `the panel address must start with https://` | Ganti alamat di `--server` dengan alamat HTTPS panel |
| `HTTP 401` | Token salah atau sudah diganti. [Pasang ulang agent](#memperbarui-agent-atau-mengganti-token) |
| `HTTP 426 version mismatch` | Versi agent terlalu jauh dari panel. Pasang ulang agent |
| `HTTP 400`, `502`, atau `504` | Reverse proxy belum meneruskan WebSocket, atau panel mati |
| `no such host`, `timeout`, `certificate` | DNS, koneksi keluar, atau sertifikat panel bermasalah |

### Push tidak men-deploy

Buka riwayat pengiriman webhook di GitHub (**Recent Deliveries**) atau GitLab, lalu lihat jawaban panel:

| Jawaban | Artinya |
| --- | --- |
| `202` | Diterima. Lihat **Deployment history** |
| `branch mismatch` | Tidak ada target yang mengikuti branch itu |
| `401` | Secret di repo berbeda dari yang ada di Dockotter |
| `404` | Slug project di URL salah |
| `400` | Project memakai mode `upload`, atau isi webhook tidak valid. Pastikan content type-nya `application/json` |
| Tidak ada jawaban | Panel tidak bisa dijangkau dari internet |

### Deploy gagal

| Langkah atau pesan | Solusi |
| --- | --- |
| `git clone`: folder tidak kosong | Pakai folder yang baru atau kosong |
| `git clone` atau `git fetch`: login gagal | Token Git salah, kedaluwarsa, atau tidak punya akses ke repo itu |
| `git pull` gagal | Ada file yang diubah langsung di server. Kembalikan, lalu ubah lewat repo |
| `work_dir ... does not exist` atau `compose file ... not found` | Buat folder dan file Compose di server tujuan, bukan di server panel |
| `denied` atau `unauthorized` saat pull | Klik **Test login** dari node itu dan periksa pull login |
| Gagal karena tag tidak dipakai | Tulis `${IMAGE_TAG:-latest}` pada `image:` di file Compose |
| Container langsung mati | Lihat **Container logs**. Biasanya ada env yang kurang atau database belum siap |
| Meminta agent diperbarui | [Perbarui agent](#memperbarui-agent-atau-mengganti-token) |

### Masalah lain

| Gejala | Solusi |
| --- | --- |
| Sudah update, tetapi versinya tetap | `PANEL_VERSION` di `.env` mengunci versi. Ubah atau hapus baris itu |
| Env baru tidak terpakai | Klik **Deploy now**, bukan restart |
| `PANEL_PUBLIC_URL` tidak berpengaruh | `docker-compose.yml` masih versi lama. Lihat [langkah 6](#panel-hanya-lewat-vpn-tailscale) |
| Domain menampilkan 502 | Aplikasi mati, port salah, atau proxy di dalam container memakai `127.0.0.1`. Lihat [Domain aplikasi](#domain-aplikasi) |
| Disk penuh | [Bersihkan image lama](#membersihkan-image-lama) |

Belum ketemu? Buat [issue di GitHub](https://github.com/amrylil/dockotter/issues) dengan versi panel dan potongan log. Hapus dulu token, password, dan domain yang rahasia.

---

## Konfigurasi Environment Variables

| Variable | Default | Wajib | Keterangan |
| --- | --- | --- | --- |
| `PANEL_PORT` | `8080` | Tidak | Port HTTP server control panel |
| `PANEL_HOST_PORT` | `8080` | Tidak | Hanya di `docker-compose.yml`: port panel di `127.0.0.1` server |
| `PANEL_DB_PATH` | `./data/panel.db` | Tidak | Lokasi file database SQLite |
| `PANEL_DATA_DIR` | `./data` | Tidak | Direktori penyimpanan runtime (`logs/`, `uploads/`) |
| `PANEL_MASTER_KEY` | — | **Ya** | Kunci enkripsi AES-256-GCM 32-byte (64-char hex, base64, atau raw 32-byte) |
| `PANEL_ALLOWED_BASE_DIR` | `/var/www` | Tidak | Direktori dasar allowlist untuk validasi `work_dir` & `custom_log_path`. Server lain bisa punya [folder sendiri](#folder-aplikasi-yang-berbeda-per-server) |
| `PANEL_ADMIN_USER` | — | Opsional | Username admin awal (di-seed otomatis jika tabel `users` kosong) |
| `PANEL_ADMIN_PASS` | — | Opsional | Password admin awal (wajib diisi berpasangan dengan `PANEL_ADMIN_USER`). Mengubahnya setelah itu tidak berpengaruh |
| `PANEL_COOKIE_SECURE` | `false` | Tidak | Set `true` di produksi HTTPS (misal di belakang Cloudflare Tunnel) |
| `PANEL_PUBLIC_URL` | — | Tidak | Alamat `https://` di internet yang hanya melayani webhook dan agent. [Panduan](#panel-hanya-lewat-vpn-tailscale) |
| `PANEL_SESSION_TTL` | `168h` | Tidak | Masa berlaku session login (contoh: `24h`, `168h`) |
| `PANEL_TRUSTED_PROXIES` | `127.0.0.0/8,::1/128` | Tidak | IP/CIDR reverse proxy yang boleh mengirim `X-Forwarded-For`, dipisah koma. Default di `docker-compose.yml` juga mencakup `172.16.0.0/12` (jaringan Docker). Isi alamat proxy jika berada di mesin lain |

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

---

## Endpoint API

Format request, response, dan status code ada di [Kontrak API](./docs/architecture/api-contracts.md).

<details>
<summary>Daftar semua endpoint</summary>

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
* `PUT /api/nodes/{id}/base-dir` — Ganti folder aplikasi worker, sekaligus menerbitkan token dan perintah baru.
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

</details>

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
| — | `v2.5.0` | Panel tertutup dari internet dengan `PANEL_PUBLIC_URL`, panduan Tailscale | ✅ Selesai | — |
| — | `v2.6.0` | File Compose dari repo Git dikirim ke semua server | ✅ Selesai | — |
| — | `v2.7.0` | Backup dan restore panel dengan satu file | ✅ Selesai | — |
| — | `v2.8.0` | Folder aplikasi yang berbeda per server | ✅ Selesai | — |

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
├── website/                      # Landing page & docs pengguna (Astro + Starlight), di-deploy terpisah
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
