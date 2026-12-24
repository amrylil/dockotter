---
title: Panel hanya lewat VPN
description: Menutup halaman panel dari internet dengan Tailscale atau VPN lain.
sidebar:
  order: 4
---

:::note
Perlu `v2.5.0` atau lebih baru.
:::

Dengan `PANEL_PUBLIC_URL`, alamat panel di internet hanya melayani webhook dan agent. Halaman login, UI, dan API lainnya ditolak di sana, dan hanya bisa dibuka lewat alamat lain, misalnya Tailscale. Server lain tidak perlu memasang Tailscale.

Kalau panel Anda memakai Cloudflare Tunnel, [Cloudflare Access](/docs/keamanan/cloudflare-access/) lebih sederhana, karena tim tidak perlu memasang apa pun.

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
