---
title: Update
description: Memperbarui panel dan kembali ke versi lama.
sidebar:
  order: 1
---

[Backup panel](/docs/perawatan/backup/#backup-panel) dulu, lalu di folder instalasi:

```bash
docker compose pull && docker compose up -d
docker compose exec panel panel version
```

Setelah itu, [perbarui agent](/docs/panduan/server/#memperbarui-agent-atau-mengganti-token) di semua server. Jangan memperbarui saat ada deploy yang berjalan, karena deploy itu akan ditandai gagal.

Versi yang dipakai ditentukan `PANEL_VERSION` di `.env`:

| Tag | Isi |
| --- | --- |
| `v2` (default) | Rilis stabil terbaru di seri 2.x |
| `vX.Y.Z` | Satu versi tetap; set `PANEL_VERSION` di `.env` |
| `latest` | Rilis stabil terbaru, termasuk pergantian `MAJOR` |

## Kembali ke versi lama

1. Isi versi yang dituju di `.env`, misalnya `PANEL_VERSION=v2.4.0`.
2. Jalankan `docker compose up -d`.
3. Jika panel bermasalah, [restore](/docs/perawatan/backup/#restore-panel) backup yang dibuat sebelum update.

Versi lama mungkin tidak mengenal fitur keamanan yang baru. Contohnya, `v2.3.2` mengabaikan 2FA, dan `v2.4.0` mengabaikan `PANEL_PUBLIC_URL`.

## Mencopot

* **Agent:** `docker rm -f dockpilot-agent` di server itu, lalu hapus target di sana dan node-nya di panel.
* **Panel:** `docker compose down` di folder instalasi. Data tetap ada di folder itu sampai Anda menghapusnya.

Aplikasi yang sudah di-deploy tetap berjalan.
