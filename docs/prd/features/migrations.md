# Migrasi Database

**Tujuan:** menjalankan migrasi database aplikasi di tiap server, otomatis atau atas permintaan, tanpa masuk ke server.
**Kode:** `internal/runner/migrate.go`, `internal/docker/migrate.go`, `CurrentDeployment` di `internal/db/releases.go`, `web/src/pages/Settings.svelte`, `Targets.svelte`

## Pengaturan

| Tempat | Isi |
| --- | --- |
| Settings project | `migrate_service` (nama service di file Compose) dan `migrate_command`. Diisi keduanya atau dikosongkan keduanya |
| Setiap target, termasuk target utama | `migrate_mode`: `off` (bawaan), `manual`, atau `auto` |

- Perintah dipecah menjadi kata seperti di shell, termasuk tanda kutip, tetapi `&&` dan `$VAR` tidak diproses. Untuk itu, pakai `sh -c "..."`.
- `ENTRYPOINT` image tetap berlaku, dan perintah diteruskan kepadanya.
- Jangan menulis password di perintah, karena perintah tampil di log. Pakai env var.

## Mode

| Mode | Saat deploy | Tombol **Run migration** |
| --- | --- | --- |
| `off` | Tidak ada migrasi | Tidak ada |
| `manual` | Tidak ada migrasi | Ada |
| `auto` | Migrasi sebelum `up` | Ada |

- **Otomatis:** langkah `migrate` berjalan dengan image baru, tepat sebelum `up`. Jika gagal, `up` tidak dijalankan dan versi lama tetap berjalan. Target lain tidak terpengaruh. **Retry failed** mengulang migrasinya.
- **Atas permintaan** (`POST /api/targets/{id}/migrate`): memakai versi yang terakhir dijalankan di target itu, termasuk versi yang gagal di `verify`. Jadi versi baru yang crash karena databasenya belum dimigrasi tetap bisa diperbaiki. Container aplikasi tidak disentuh.
- Rollback tidak pernah menjalankan migrasi dan tidak mengembalikan database.

## Cara berjalan

- `docker compose run --rm` membuat container sekali jalan dari service itu, dengan `.env` target. Service di `depends_on`, misalnya database, dinyalakan dan ditunggu lebih dulu.
- Masuk antrean target yang sama dengan deployment, jadi tidak pernah bersamaan dengan deploy ke target itu.
- Migrasi atas permintaan tercatat sebagai deployment dengan `kind = migrate` dalam rilisnya sendiri. Tidak bisa dijadikan tujuan rollback, tidak menghalangi **Retry failed**, dan tidak mengubah status project.
- **Migrasi yang sudah berjalan tidak dipotong** jika koneksi ke agent putus atau proses panel/agent mati. Deployment-nya ditandai gagal, tetapi container `dockpilot-migrate-<compose_name>` berjalan sampai selesai. Selama itu, migrasi baru di target yang sama ditolak. Output sesudah koneksi putus tidak tercatat.

## Batasan

- Dockotter tidak membuat backup. Backup menjadi tanggung jawab admin target.
- Selama migrasi `auto` berjalan, versi lama masih melayani pengguna. Migrasi harus cocok dengan versi lama dan aman dijalankan ulang.
- Tidak ada batas waktu dan tombol batal. Migrasi yang macet dihentikan di server dengan `docker stop dockpilot-migrate-<compose_name>`.
- Menghentikan agent lewat systemd bisa ikut mengirim sinyal berhenti ke migrasi. Jangan memperbarui agent saat migrasi berjalan.
- Tanpa registry (`build` lokal, `pull`, `upload`), migrasi atas permintaan memakai image yang sedang ditunjuk file Compose. Setelah migrasi `auto` gagal, itu sudah versi yang baru.
- Dengan registry, image versi itu harus masih ada di server.
- Agent harus versi terbaru. Agent lama menggagalkan langkah `migrate` dengan pesan untuk memperbaruinya, sebelum aplikasi disentuh.

**Test:** `internal/runner/migrate_test.go`, `TestComposeMigrateWithDocker`, `TestSplitCommand`, `TestMigrationAPI`
