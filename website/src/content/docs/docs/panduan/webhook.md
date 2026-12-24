---
title: Memasang webhook
description: Deploy otomatis setiap ada push di GitHub atau GitLab.
sidebar:
  order: 6
---

Webhook membuat push ke repo langsung men-deploy semua target yang mengikuti branch itu. Panel harus punya alamat HTTPS yang bisa dijangkau dari internet.

1. Di project, buka **Settings → Webhooks**, lalu salin URL dan secret.
2. Pasang di repo:
   * **GitHub:** *Settings → Webhooks → Add webhook*. Isi *Payload URL* dan *Secret*, pilih content type `application/json` dan event `push`.
   * **GitLab:** *Settings → Webhooks*. Isi URL, masukkan secret sebagai *secret token*, lalu pilih *push events*.
3. Push ke branch project, lalu lihat hasilnya di **Deployment history**.

Jika tidak ada deploy yang muncul, lihat [Push tidak men-deploy](/docs/referensi/pemecahan-masalah/#push-tidak-men-deploy). Mode `upload` tidak bisa memakai webhook.
