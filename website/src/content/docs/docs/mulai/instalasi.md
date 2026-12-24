---
title: Instalasi
description: Memasang panel Dockotter di server Linux dengan satu perintah.
sidebar:
  order: 1
---

Image resmi ada di Docker Hub: [`ulilamry/dockotter`](https://hub.docker.com/r/ulilamry/dockotter) (`amd64` dan `arm64`). Tidak perlu clone repository. Yang dibutuhkan hanya Linux dengan **Docker Engine** dan **plugin Docker Compose**.

## Cara cepat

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

:::caution
**Jaga `.env`.** Tanpa `PANEL_MASTER_KEY`, secret yang tersimpan di database tidak bisa dibuka lagi. Buat juga [backup panel](/docs/perawatan/backup/#backup-panel) secara berkala.
:::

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

## Manual dengan Docker Compose

```bash
mkdir dockotter && cd dockotter
curl -fsSLO https://raw.githubusercontent.com/amrylil/dockotter/main/docker-compose.yml
(umask 077; printf 'PANEL_MASTER_KEY=%s\nPANEL_ADMIN_USER=admin\nPANEL_ADMIN_PASS=%s\n' \
  "$(openssl rand -hex 32)" "$(openssl rand -hex 12)" > .env)
docker compose up -d
```

Panel listen di `127.0.0.1:8080`. Untuk akses dari luar, pakai proxy HTTPS atau Cloudflare Tunnel, dan set `PANEL_COOKIE_SECURE=true` di `.env`. Untuk menjalankan `cloudflared` dalam stack yang sama, isi juga `CLOUDFLARE_TUNNEL_TOKEN` dan `COMPOSE_PROFILES=tunnel`, lalu jalankan lagi `docker compose up -d`.

## Build dari source

```bash
git clone https://github.com/amrylil/dockotter.git && cd dockotter
cp .env.example .env   # ganti PANEL_MASTER_KEY dan PANEL_ADMIN_PASS
docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build
```

## Setelah terpasang

1. Buka panel. Tanpa domain, panel hanya bisa dibuka dari server itu atau [lewat SSH](/docs/mulai/membuka-panel/#lewat-ssh).
2. Login dengan `admin` dan password dari terminal. Kalau terlewat, password awal ada di `PANEL_ADMIN_PASS` di `.env`.
3. [Ganti password dan aktifkan 2FA](/docs/keamanan/akun/).
4. Simpan salinan `.env` di luar server.
5. Lanjut ke [aplikasi pertama](/docs/mulai/aplikasi-pertama/).

:::note
Semua perintah `docker compose` untuk panel di docs ini dijalankan di folder instalasi: `cd ~/dockotter`.
:::
