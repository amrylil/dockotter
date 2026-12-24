---
title: Log dan rollback
description: Membaca log, kembali ke versi sebelumnya, dan membersihkan sisa lama.
sidebar:
  order: 9
---

## Log

Buka project, lalu **Live logs**:

| Tab | Isi |
| --- | --- |
| **Build logs** | Setiap langkah deploy |
| **Container logs** | Output container |
| **App logs** | File log aplikasi, misalnya `storage/logs/laravel.log` |

Untuk **App logs**, isi **Custom log path** di **Settings** dan pilih parser `plain`, `json`, atau `laravel`. File itu harus ada di bawah `/var/www` di server, jadi folder log di container perlu di-mount ke sana.

Log container dan log aplikasi hanya tersedia untuk target utama. Untuk server lain, pakai `docker logs` di server itu.

## Rollback dan mengulang yang gagal

* **Rollback:** di **Deployment history**, klik **Rollback** pada deployment yang sukses.
* **Retry failed:** mengulang hanya server yang gagal. Server yang sudah berhasil tidak disentuh.

Sebelum rollback, ingat:
* Database tidak ikut kembali, dan env yang dipakai adalah nilai yang sekarang.
* Pada mode `pull`, hanya deployment yang mencatat `IMAGE_TAG` yang bisa dituju.
* Image versi itu harus masih ada di server atau registry.

## Membersihkan image lama

Image versi lama tidak dihapus otomatis. Periksa pemakaian disk dengan `docker system df`, lalu hapus image yang tidak diperlukan dengan `docker image rm`.

:::caution
`docker image prune -a` menghapus semua image yang tidak dipakai container, termasuk cadangan rollback `dockpilot-<slug>:dep-<id>`.
:::

## Menghapus project

Pakai **Settings → Danger zone**. Container, file di server, dan image di registry tidak ikut terhapus. Untuk mematikan aplikasinya, klik **Stop** dulu sebelum menghapus project.
