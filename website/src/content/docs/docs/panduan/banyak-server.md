---
title: Satu push ke banyak server
description: Build sekali di panel, lalu deploy ke semua server sekaligus.
sidebar:
  order: 3
---

:::note
Memerlukan `v2.3.0` atau lebih baru, di panel maupun di semua agent.
:::

Contoh: satu aplikasi dipakai beberapa instansi, masing-masing dengan server sendiri.

```text
push ke staging ──► panel build & push image ──► server panel
push ke main ─────► panel build & push image ──► server A, B, C (paralel)
```

Server A, B, dan C hanya menarik image. Source code, token Git, dan login push tidak pernah dikirim ke sana.

## 1. Pasang panel

Ikuti [Instalasi](/docs/mulai/instalasi/) di server utama, lalu [buka panel lewat domain](/docs/mulai/membuka-panel/#lewat-domain). Agent dan webhook memakai alamat HTTPS ini.

## 2. Hubungkan setiap server

Ikuti [Menghubungkan server](/docs/panduan/server/) untuk server A, B, dan C. Semua node harus online.

## 3. Tambahkan registry

Ikuti [Menambahkan registry](/docs/panduan/registry/), lalu klik **Test login** dari setiap node.

## 4. Siapkan file Compose di setiap server

Letakkan sendiri file Compose di folder aplikasi, di bawah `/var/www` atau [folder server itu](/docs/panduan/server/#folder-aplikasi-yang-berbeda-per-server).

:::note
**Mulai `v2.6.0`**, langkah ini bisa dilewati: aktifkan **Send the Compose file from the repository** di project. Setiap deploy lalu mengirim file Compose dari repo ke semua server dan membuat foldernya. Pakai `image:` seperti di bawah, dan jangan me-mount file lain dari repo. Port yang berbeda per server diisi lewat env, misalnya `"127.0.0.1:${APP_PORT}:3000"`.
:::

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

## 5. Buat project

Di **Add a project**, pilih mode `build`, lalu isi:
* **Target node** `local`, **Work directory** aplikasi di server panel, dan **Git branch** `staging`. Ini menjadi target utama.
* **Git repository URL**, dan **Git token** jika repo privat.
* **Registry** dari langkah 3 dan **Image reference**, misalnya `ghcr.io/org/app`.

## 6. Tambahkan target

Di **Targets** pada project, klik **Add target** untuk setiap server: pilih node-nya, isi branch `main`, dan isi folder aplikasinya.

Nilai yang sama untuk semua server diisi di **Env vault**. Nilai yang berbeda, misalnya password database, diisi lewat **Own env values** pada setiap target.

## 7. Atur migrasi database (opsional)

Ikuti [Migrasi database](/docs/panduan/migrasi-database/). Setiap target punya modenya sendiri, dan bawaannya mati.

## 8. Pasang webhook

Ikuti [Memasang webhook](/docs/panduan/webhook/). Kalau image di-build oleh GitHub Actions, lewati langkah ini dan ikuti [Deploy dari GitHub Actions](/docs/panduan/github-actions/).

## 9. Pasang domain (opsional)

Ikuti [Domain aplikasi](/docs/panduan/domain/#server-lain-dengan-cloudflare-tunnel). Dengan Cloudflare Tunnel, setiap server memakai tunnel sendiri.

## 10. Coba deploy

Push ke `staging` dulu, atau klik **Deploy now**. Hasil setiap server tampil di **Deployment history**. Server yang gagal tidak menghentikan server lain; setelah diperbaiki, klik **Retry failed**.

## Batasan

* Log container serta tombol start, stop, dan restart hanya berlaku untuk target utama.
* Rollback tidak mengembalikan database.
* Image versi lama tidak dihapus otomatis, baik di server maupun di registry.
* Batasan mode lain di server remote ada di [Deployment](https://github.com/amrylil/dockotter/blob/main/docs/prd/features/deployment.md#batasan-di-node-remote).
