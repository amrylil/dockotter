---
title: Migrasi database
description: Menjalankan migrasi secara manual atau otomatis saat deploy.
sidebar:
  order: 7
---

1. Di **Settings → Database migration**, isi nama service di file Compose dan perintahnya, misalnya `php artisan migrate --force`. Jika memakai `&&` atau `$VAR`, tulis sebagai `sh -c "..."`.
2. Di **Targets**, pilih mode untuk setiap server:

| Mode | Saat deploy | Tombol **Run migration** |
| --- | --- | --- |
| Mati (bawaan) | Tidak ada migrasi | Tidak ada |
| Manual | Tidak ada migrasi | Ada |
| Otomatis | Berjalan sebelum versi baru dinyalakan. Jika gagal, versi lama tetap berjalan | Ada |

:::caution
**Dockotter tidak membuat backup database aplikasi**, dan rollback tidak mengembalikannya. [Backup dulu](/docs/perawatan/backup/#backup-database-aplikasi). Detail lain ada di [Migrasi database](https://github.com/amrylil/dockotter/blob/main/docs/prd/features/migrations.md).
:::
