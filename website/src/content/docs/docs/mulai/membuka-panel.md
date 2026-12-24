---
title: Membuka panel
description: Membuka panel lewat SSH atau domain.
sidebar:
  order: 2
---

## Lewat SSH

Cocok untuk mencoba dulu tanpa domain. Jalankan ini di komputer Anda, bukan di server:

```bash
ssh -L 8080:127.0.0.1:8080 user@server-panel
```

Biarkan terminalnya terbuka, lalu buka `http://localhost:8080`. Jika `PANEL_HOST_PORT` di server bukan 8080, ganti angka yang terakhir.

Webhook dan agent tidak bisa memakai jalur ini. Keduanya butuh alamat HTTPS.

## Lewat domain

Jalankan lagi [perintah instalasi](/docs/mulai/instalasi/#cara-cepat), lalu pilih Cloudflare Tunnel, Caddy, Nginx, atau Apache. Installer juga mengisi `PANEL_COOKIE_SECURE=true`, sehingga setelah itu login harus lewat HTTPS.

* **Cloudflare Tunnel:** buat tunnel di Cloudflare Zero Trust, masukkan tokennya ke installer, lalu tambahkan **Public Hostname** dengan tipe `HTTP` dan URL `panel:8080`.
* **Caddy:** arahkan DNS domain ke IP server dan buka port 80 dan 443 sebelum menjalankan installer.
* **Nginx atau Apache:** ikuti perintah yang ditampilkan installer, termasuk pemasangan sertifikat dengan `certbot`.
