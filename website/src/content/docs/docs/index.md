---
title: Apa itu Dockotter
description: Panel self-hosted untuk men-deploy aplikasi Docker Compose ke satu atau banyak server.
sidebar:
  label: Apa itu Dockotter
  order: 0
---

Dockotter adalah panel yang Anda pasang di server sendiri untuk men-deploy aplikasi Docker Compose. Panel mengambil kode dari Git, mem-build image, lalu menyalakannya di satu server atau di banyak server sekaligus. Env, log, domain, migrasi database, dan rollback diatur dari browser.

## Cara kerjanya

```text
GitHub / GitLab ──webhook──► panel ──push image──► registry
                               ▲                       │
                               │ koneksi keluar        │ pull image
                               └────── agent ◄─────────┘
                                 (di setiap server)
```

* **Panel** dipasang sekali, di server utama. Isinya satu container dengan UI dan database SQLite di dalamnya.
* **Agent** berjalan di setiap server lain dan menghubungi panel. Server itu tidak perlu membuka port, dan panel tidak menyimpan kunci SSH-nya.
* **Registry** menyimpan image, misalnya GHCR atau Docker Hub. Hanya dibutuhkan kalau satu aplikasi di-deploy ke lebih dari satu server.

## Istilah

| Istilah | Arti |
| --- | --- |
| **Project** | Satu aplikasi Docker Compose |
| **Node** | Server tempat aplikasi berjalan. Server panel bernama `local` |
| **Target** | Satu project di satu server, dengan branch, folder, dan env sendiri |
| **Deployment** | Satu kali deploy, lengkap dengan status dan log |

## Mulai dari sini

1. [Pasang panel](/docs/mulai/instalasi/)
2. [Deploy aplikasi pertama](/docs/mulai/aplikasi-pertama/)
3. [Ganti password dan aktifkan 2FA](/docs/keamanan/akun/)

Sudah punya beberapa server? Lanjut ke [Satu push ke banyak server](/docs/panduan/banyak-server/).

Nama menu dan tombol di docs ini memakai bahasa Inggris. Bahasa panel bisa diganti kapan saja di panel.
