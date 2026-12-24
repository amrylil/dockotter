---
title: Akun, password, dan 2FA
description: Mengganti password, mengaktifkan 2FA, dan masuk lagi saat lupa password.
sidebar:
  order: 2
---

Klik nama pengguna di kanan atas untuk membuka halaman **Account**.

## Ganti password

Isi password lama dan password baru, minimal 12 karakter. Perangkat lain langsung keluar.

Mengubah `PANEL_ADMIN_PASS` di `.env` **tidak** mengganti password. Nilai itu hanya dipakai saat panel pertama kali jalan.

## Mengaktifkan 2FA

:::note
Perlu `v2.4.0` atau lebih baru.
:::

1. Di **Two-factor authentication**, klik **Set up** dan isi password.
2. Scan kode QR dengan aplikasi authenticator, misalnya Google Authenticator, Microsoft Authenticator, atau 2FAS.
3. Isi 6 digit yang tampil di aplikasi, lalu klik **Turn on**.
4. Simpan 10 kode cadangan **di luar panel**. Kode ini hanya tampil sekali, dan masing-masing hanya bisa dipakai sekali.

Setelah itu, login butuh password dan kode dari aplikasi. Kalau ponsel hilang, pakai salah satu kode cadangan.

## Lupa password

Jalankan ini di folder instalasi. Password acak yang baru tampil di terminal, dan semua session login berakhir:

```bash
docker compose exec panel panel reset-password
```

Kalau ponsel dan kode cadangan 2FA juga hilang:

```bash
docker compose exec panel panel reset-password --disable-2fa
```

:::caution
Perlu `v2.3.2` atau lebih baru. Jangan jalankan di `v2.3.1` atau lebih lama: versi itu akan mencoba menyalakan server kedua.
:::
