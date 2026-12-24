# Backup dan Restore

**Tujuan:** semua data panel bisa disimpan ke satu file, lalu dipulihkan di panel itu atau di server baru tanpa menyalin `.env`.
**Kode:** `internal/modules/backup/`, `internal/db/backup.go`, `internal/crypto/sealed.go`, `Manager.WhileIdle` di `internal/runner/manager.go`, `web/src/pages/Backup.svelte`

## Endpoint

Keduanya butuh session **dan** password login. Percobaan password dibatasi bersama ganti password: 10 per menit per user.

| Method | Path | Body | Jawaban |
| --- | --- | --- | --- |
| POST | `/api/backup` | JSON `password`, `backup_password` | File `dockotter-<tanggal>.backup` |
| POST | `/api/backup/restore` | Multipart `password`, `backup_password`, `file` | `{"status": "restored", "previous_data": "before-restore-….db"}` |

## Isi file

- Seluruh database, dan `PANEL_MASTER_KEY` panel itu.
- Tidak termasuk: log deploy, tarball upload, hasil build, file config proxy di `data/proxy`, isi `.env` lainnya, serta file dan database aplikasi.
- Format: header `DOCKOTTER-SEALED-1`, salt, nonce, lalu AES-256-GCM. Kuncinya dibuat dari `backup_password` dengan Argon2id. Isinya gzip: satu baris JSON (versi, waktu, master key), lalu database SQLite.
- `backup_password` minimal 12 karakter dan tidak disimpan di mana pun. Tanpa password itu, file tidak bisa dibuka.
- Maksimal 256 MB. Lewat proxy Cloudflare, upload dibatasi 100 MB.

## Perilaku restore

1. File dibuka dan diperiksa. Password salah, file rusak, atau backup dari panel yang lebih baru ditolak dengan 400.
2. Migrasi yang belum ada dijalankan pada salinan sementara, jadi backup dari versi lama bisa dipakai.
3. Jika master key berbeda, semua kolom `*_enc` dienkripsi ulang dengan master key panel tujuan. Nilai yang memang sudah tidak bisa dibuka di panel asal dibiarkan, dan jumlahnya dicatat di log.
4. Jika ada deployment yang berjalan atau antre, restore ditolak dengan 409. Selama restore, deployment baru menunggu.
5. Data sekarang disalin ke `data/before-restore-<waktu>.db` (UTC, mode `0600`).
6. Semua tabel diganti dalam satu transaksi. Jika gagal, tidak ada yang berubah.
7. Semua session berakhir. Login memakai username, password, dan 2FA dari backup.
8. Deployment yang sedang berjalan saat backup dibuat ditandai gagal. Agent diputus, lalu tersambung lagi sendiri jika node-nya ada di backup.

ID yang pernah dipakai panel asal maupun panel tujuan tidak dipakai lagi, karena menjadi nama log dan tag image.

## Batasan

- Belum ada backup terjadwal. README memuat contoh cron dengan `sqlite3`; hasilnya bukan file `.backup` dan butuh master key yang sama.
- File `before-restore-*.db` tidak dihapus otomatis.
- Panel lama harus dimatikan setelah pindah. Panel tidak bisa mengetahui bahwa ada panel lain dengan data yang sama.
- Config Caddy dan Nginx harus dibuat ulang lewat **Re-sync** di server baru.

## Kriteria penerimaan

- Secret, nama project, dan master key tidak terbaca di file tanpa password.
- Setelah restore di panel dengan master key lain, env dan token bisa dibuka, dan akun panel tujuan yang lama tidak berlaku lagi.
- Restore yang ditolak tidak mengubah data apa pun.

**Test:** `TestSealAndOpen`, `TestRestoreBackupOnNewServer`, `TestRestoreBackupOfOlderVersion`, `TestRefusedBackupsChangeNothing`, `TestRestoreIsRefusedDuringDeployment`
