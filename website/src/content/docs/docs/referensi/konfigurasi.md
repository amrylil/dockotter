---
title: Konfigurasi
description: Semua variabel PANEL_* di file .env.
sidebar:
  order: 1
---

| Variable | Default | Wajib | Keterangan |
| --- | --- | --- | --- |
| `PANEL_PORT` | `8080` | Tidak | Port HTTP server control panel |
| `PANEL_HOST_PORT` | `8080` | Tidak | Hanya di `docker-compose.yml`: port panel di `127.0.0.1` server |
| `PANEL_DB_PATH` | `./data/panel.db` | Tidak | Lokasi file database SQLite |
| `PANEL_DATA_DIR` | `./data` | Tidak | Direktori penyimpanan runtime (`logs/`, `uploads/`) |
| `PANEL_MASTER_KEY` | — | **Ya** | Kunci enkripsi AES-256-GCM 32-byte (64-char hex, base64, atau raw 32-byte) |
| `PANEL_ALLOWED_BASE_DIR` | `/var/www` | Tidak | Direktori dasar allowlist untuk validasi `work_dir` & `custom_log_path`. Server lain bisa punya [folder sendiri](/docs/panduan/server/#folder-aplikasi-yang-berbeda-per-server) |
| `PANEL_ADMIN_USER` | — | Opsional | Username admin awal (di-seed otomatis jika tabel `users` kosong) |
| `PANEL_ADMIN_PASS` | — | Opsional | Password admin awal (wajib diisi berpasangan dengan `PANEL_ADMIN_USER`). Mengubahnya setelah itu tidak berpengaruh |
| `PANEL_COOKIE_SECURE` | `false` | Tidak | Set `true` di produksi HTTPS (misal di belakang Cloudflare Tunnel) |
| `PANEL_PUBLIC_URL` | — | Tidak | Alamat `https://` di internet yang hanya melayani webhook dan agent. [Panduan](/docs/keamanan/tailscale/) |
| `PANEL_SESSION_TTL` | `168h` | Tidak | Masa berlaku session login (contoh: `24h`, `168h`) |
| `PANEL_TRUSTED_PROXIES` | `127.0.0.0/8,::1/128` | Tidak | IP/CIDR reverse proxy yang boleh mengirim `X-Forwarded-For`, dipisah koma. Default di `docker-compose.yml` juga mencakup `172.16.0.0/12` (jaringan Docker). Isi alamat proxy jika berada di mesin lain |
