---
title: Ringkasan keamanan
description: Yang perlu diperiksa sebelum panel dipakai sungguhan.
sidebar:
  order: 1
---

:::caution
Panel dan agent memegang akses Docker, yang setara dengan akses root di servernya. Siapa pun yang bisa login ke panel praktis menguasai semua server yang terhubung.
:::

## Sebelum dipakai sungguhan

- [ ] Panel hanya dibuka lewat HTTPS, dengan `PANEL_COOKIE_SECURE=true`.
- [ ] Password awal sudah diganti dan [2FA](/docs/keamanan/akun/#mengaktifkan-2fa) aktif.
- [ ] Halaman panel hanya bisa dibuka tim Anda, lewat [Cloudflare Access](/docs/keamanan/cloudflare-access/) atau [VPN](/docs/keamanan/tailscale/).
- [ ] Port panel tetap di `127.0.0.1`, tidak dibuka langsung ke internet.
- [ ] Port aplikasi ditulis `127.0.0.1:3000:3000` jika ada proxy di depannya. Port yang dibuka Docker bisa melewati aturan `ufw`.
- [ ] Pull login registry dan token Git hanya punya izin baca.
- [ ] `.env` dan [backup](/docs/perawatan/backup/#backup-panel) tersimpan di luar server, di tempat terpisah.
- [ ] Panel dan semua agent memakai versi terbaru.

## Yang sudah ditangani Dockotter

| Bagian | Perlindungan |
| --- | --- |
| Secret | Env, token Git, dan login registry dienkripsi dengan AES-256-GCM |
| Password dan token | Password disimpan sebagai hash bcrypt; token session dan agent sebagai hash SHA-256 |
| Login | Percobaan dibatasi per IP, 2FA opsional, cookie `HttpOnly` |
| Webhook | Ditolak jika tanda tangan atau tokennya salah |
| Agent | Wajib HTTPS, token bisa diganti kapan saja |
| Folder | Path project dibatasi di `PANEL_ALLOWED_BASE_DIR` |

## Yang masih menjadi tanggung jawab Anda

* **Semua user panel punya akses penuh.** Pembagian hak akses dan catatan aktivitas belum tersedia.
* **Siapa pun yang bisa push ke branch deploy bisa menjalankan kode di server Anda.** Wajibkan 2FA di akun Git tim, dan lindungi branch itu supaya perubahan harus lewat pull request.
* **Token agent sama pentingnya dengan password server.** Orang yang memegangnya bisa menyamar sebagai server itu dan menerima env-nya. Kalau bocor, [ganti tokennya](/docs/panduan/server/#memperbarui-agent-atau-mengganti-token).
