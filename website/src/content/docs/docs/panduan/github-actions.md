---
title: Deploy dari GitHub Actions
description: Mem-build image di GitHub, lalu men-deploy lewat Dockotter.
sidebar:
  order: 4
---

Pakai cara ini jika workflow GitHub yang menjalankan test dan mem-build image. Dockotter hanya men-deploy hasilnya, dan workflow ikut merah kalau ada server yang gagal.

1. Buat project dengan mode **`pull`**, bukan `build`. Isi **Registry** dan **Image reference** seperti di [Buat project](/docs/panduan/banyak-server/#5-buat-project).
2. Di file Compose setiap server, pakai `image: ghcr.io/org/app:${IMAGE_TAG:-main}`.
3. Salin [contoh workflow](https://github.com/amrylil/dockotter/blob/main/docs/examples/github-actions-deploy.yml) ke `.github/workflows/deploy.yml` di repo aplikasi, lalu ganti `org/app`.
4. Di repo itu, buka **Settings → Secrets and variables → Actions** dan tambahkan `DOCKOTTER_WEBHOOK_URL` serta `DOCKOTTER_WEBHOOK_SECRET`. Isinya ada di **Settings → Webhooks** project di Dockotter.
5. **Jangan pasang webhook di pengaturan repo.** Nanti deploy berjalan sebelum image selesai.

Setiap deployment memakai hash commit sebagai tag, jadi versi mana pun bisa di-rollback selama image-nya masih ada di registry.
