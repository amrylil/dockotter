---
title: Batasi akses dengan Cloudflare Access
description: Hanya email tim Anda yang bisa membuka panel, tanpa memasang VPN.
sidebar:
  label: Cloudflare Access
  order: 3
---

Dengan Cloudflare Access, orang yang membuka panel harus memasukkan email dulu, lalu kode yang dikirim ke email itu. Email yang tidak Anda daftarkan berhenti di Cloudflare dan tidak sampai ke halaman login Dockotter. Tim Anda tidak perlu memasang apa pun.

Semuanya diatur di dashboard Cloudflare. Dockotter tidak perlu diubah.

| Yang datang | Diminta login Cloudflare? |
| --- | --- |
| Orang yang membuka halaman panel | Ya |
| Webhook dari GitHub atau GitLab | Tidak. Dockotter memeriksa secret-nya |
| Agent dari server lain | Tidak. Dockotter memeriksa token-nya |
| Pengunjung aplikasi Anda | Tidak. Domainnya berbeda |

## Sebelum mulai

* Panel sudah dibuka [lewat Cloudflare Tunnel](/docs/mulai/membuka-panel/#lewat-domain). Dengan tunnel, port panel hanya terbuka di dalam server, jadi tidak ada jalan yang melewati Cloudflare.
* `PANEL_PUBLIC_URL` di `.env` **kosong**. Pengaturan itu untuk [cara VPN](/docs/keamanan/tailscale/), dan akan menutup halaman panel di domain ini.
* Tidak ada deploy yang sedang berjalan. Agent bisa terputus sebentar sampai langkah 2 selesai.

Nama menu Cloudflare kadang berubah. Panduan ini ditulis dari dokumentasi Cloudflare per Desember 2026.

## 1. Batasi halaman panel

1. Di Cloudflare Zero Trust, buka **Integrations → Identity providers**. Kalau **One-time PIN** belum ada, tambahkan lewat **Add new identity provider**.
2. Buka **Access controls → Applications**, klik **Create new application**, lalu pilih **Self-hosted and private**.
3. Klik **Add public hostname**, lalu pilih domain panel, misalnya `panel.domain-anda.com`. Kosongkan **Path**.
4. Di **Access policies**, buat policy dengan action **Allow** yang hanya memuat email tim Anda.
5. Atur **Session Duration**, misalnya 24 jam, lalu klik **Create**.

## 2. Buka jalur webhook dan agent

Tanpa langkah ini, push tidak memicu deploy dan semua server lain terlihat offline.

1. Buka aplikasi tadi lewat **Edit**, lalu masuk ke **Destinations → Public path overrides → Manage public paths**.
2. Tambahkan dua path:
   ```text
   /api/webhooks/*
   /ws/agent
   ```
3. Klik **Apply**, lalu **Save**.

Dua jalur ini terbuka untuk internet, tetapi tidak bebas dipakai: webhook tanpa secret yang benar dan agent tanpa token yang benar tetap ditolak. Jangan menambahkan path lain.

## 3. Periksa

Jalankan dari komputer mana pun, dengan domain Anda:

```bash
curl -i https://panel.domain-anda.com/
curl -i -X POST -d '{}' https://panel.domain-anda.com/api/webhooks/github/tes
curl -i https://panel.domain-anda.com/ws/agent
```

| Perintah | Jawaban yang benar |
| --- | --- |
| Pertama | Dialihkan ke halaman login Cloudflare |
| Kedua | `project not found` |
| Ketiga | `missing bearer agent token` |

Kalau yang kedua atau ketiga dialihkan ke Cloudflare, periksa lagi langkah 2. Setelah itu:

1. Buka panel di browser, lalu login dengan email yang terdaftar. Coba juga dengan email yang tidak terdaftar.
2. Pastikan semua server online di **Cluster nodes**. Agent tersambung lagi sendiri.
3. Lakukan satu push ke branch percobaan, lalu lihat **Deployment history**.

## Yang perlu diketahui

* Untuk email yang tidak terdaftar, Cloudflare tetap menampilkan pesan bahwa kode sudah dikirim, padahal tidak.
* Cloudflare hanya mengatur siapa yang boleh **membuka** panel. Setelah itu, setiap orang yang login ke Dockotter punya akses penuh.
* Tetap [aktifkan 2FA](/docs/keamanan/akun/#mengaktifkan-2fa) di Dockotter sebagai lapisan kedua.
* Kalau login Cloudflare bermasalah, panel masih bisa dibuka [lewat SSH](/docs/mulai/membuka-panel/#lewat-ssh).
