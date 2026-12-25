---
title: Aplikasi pertama
description: Men-deploy satu aplikasi ke satu server dengan mode build, pull, atau upload.
sidebar:
  order: 3
---

Pilih mode sesuai asal image:

| Mode | Cocok untuk | Yang dilakukan Dockotter |
| --- | --- | --- |
| [`build`](/docs/mulai/aplikasi-pertama/#mode-build-dari-git) | Source code di GitHub, GitLab, atau server Git lain | Mengambil kode, mem-build, lalu menyalakan |
| [`pull`](/docs/mulai/aplikasi-pertama/#mode-pull-dari-registry) | Image sudah ada di registry | Menarik image, lalu menyalakan |
| [`upload`](/docs/mulai/aplikasi-pertama/#mode-upload-dari-file) | Server tidak bisa menjangkau Git atau registry | Memuat file image yang Anda upload, lalu menyalakan |

Semua folder aplikasi harus berada di bawah `/var/www`, atau di [folder yang diatur untuk server itu](/docs/panduan/server/#folder-aplikasi-yang-berbeda-per-server).

## Mode `build`: dari Git

1. Siapkan `Dockerfile` dan file Compose di repo:
   ```yaml
   # docker-compose.yml
   services:
     app:
       build: .
       restart: unless-stopped
       env_file: .env          # ditulis oleh Dockotter
       ports:
         - "127.0.0.1:3000:3000"
   ```
   Masukkan `.env` ke `.gitignore` dan `.dockerignore`, karena Dockotter menulis file itu di folder aplikasi.
2. Di **Add a project**, pilih mode `build`, lalu isi **Git repository URL** dan **Git branch**.
3. Jika repo privat, isi **Git token** yang hanya punya izin baca: *Contents: Read-only* di GitHub, atau `read_repository` di GitLab.
4. Biarkan **Registry** kosong, lalu pilih servernya di **Target node**.
5. Isi **Work directory**, misalnya `/var/www/toko`. Foldernya harus baru atau kosong, karena repo di-clone ke sana.
6. Isi [env](/docs/panduan/env/) jika perlu, lalu klik **Deploy now**.

Supaya deploy berjalan sendiri setiap ada push, [pasang webhook](/docs/panduan/webhook/).

## Mode `pull`: dari registry

1. Buat folder aplikasi di server, misalnya `/var/www/toko`, dan letakkan file Compose di sana:
   ```yaml
   # /var/www/toko/docker-compose.yml
   services:
     app:
       image: ghcr.io/org/toko:${IMAGE_TAG:-latest}
       restart: unless-stopped
       env_file: .env
       ports:
         - "127.0.0.1:3000:3000"
   ```
2. Jika image privat, [tambahkan registry](/docs/panduan/registry/) dulu.
3. Di **Add a project**, pilih mode `pull`, lalu isi **Image reference** (`ghcr.io/org/toko`), **Registry**, node, dan foldernya.
4. Klik **Deploy now**. Isi `IMAGE_TAG` untuk memilih versi. Tanpa itu, tag mengikuti file Compose dan versi itu tidak bisa dijadikan tujuan rollback.

## Mode `upload`: dari file

1. Di komputer Anda, build image untuk arsitektur server, lalu simpan ke file:
   ```bash
   docker build --platform linux/amd64 -t toko:latest .
   docker save toko:latest | gzip > toko.tar.gz
   ```
2. Buat folder aplikasi di server dan letakkan file Compose dengan `image: toko:latest`, tanpa `build:`.
3. Di **Add a project**, pilih mode `upload`, lalu isi **Image reference** `toko:latest`, node, dan foldernya.
4. Klik **Upload image** dan pilih file tadi. Yang diterima `.tar`, `.tar.gz`, dan `.tgz`.
