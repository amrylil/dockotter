---
title: Backup dan restore
description: Menyimpan semua data panel ke satu file dan memulihkannya.
sidebar:
  order: 2
---

## Backup panel

Isi backup: project, target, env, registry, domain, node, user, dan riwayat deploy, tanpa isi log. **Database dan file aplikasi Anda tidak termasuk.**

### Dari panel

Tersedia mulai v2.7.0. Panel dan aplikasi tetap berjalan.

1. Buka menu **Backup**.
2. Isi password login Anda, lalu buat **Backup password** (minimal 12 karakter).
3. Klik **Download backup**, lalu simpan filenya di luar server.

File ini bisa [dipulihkan](/docs/perawatan/backup/#restore-panel) di server mana pun tanpa `.env` lama, karena master key sudah ada di dalamnya.

:::caution
**Simpan Backup password di tempat terpisah dari filenya.** Kalau lupa, file itu tidak bisa dibuka siapa pun. Siapa pun yang punya keduanya bisa membaca semua secret Anda.
:::

### Dari terminal

Untuk v2.6.0 atau lebih lama, atau saat panel tidak bisa dibuka. Panel berhenti beberapa detik, sedangkan aplikasi tetap berjalan. Pastikan tidak ada deploy yang sedang berjalan.

```bash
cd ~/dockotter
docker compose stop panel
sudo sh -c 'umask 077; tar czf backup-panel-$(date +%F-%H%M).tar.gz --exclude=data/uploads --exclude=data/builds --exclude=data/logs data'
docker compose start panel
sudo ls -lh backup-panel-*.tar.gz
```

Salin hasilnya ke luar server:

```bash
sudo chown $USER backup-panel-*.tar.gz                       # di server
scp 'user@server-panel:dockotter/backup-panel-*.tar.gz' .    # di komputer Anda
```

:::caution
**Backup dari terminal tidak berisi master key.** Simpan `.env` juga, di tempat terpisah. Tanpa `PANEL_MASTER_KEY` yang sama, env, token, dan 2FA di dalamnya tidak bisa dibuka.
:::

<details>
<summary>Backup otomatis setiap hari, tanpa menghentikan panel</summary>

Pasang `sqlite3` (`sudo apt install sqlite3`), lalu buat `/etc/cron.daily/dockotter-backup`. Ganti `/home/USER` dengan folder Anda:

```sh
#!/bin/sh
set -e
umask 077
cd /home/USER/dockotter
mkdir -p backup
sqlite3 data/panel.db ".backup backup/panel-$(date +%F).db"
find backup -name 'panel-*.db' -mtime +14 -delete
```

Aktifkan dan coba sekali:

```bash
sudo chmod 755 /etc/cron.daily/dockotter-backup
sudo /etc/cron.daily/dockotter-backup && sudo ls -lh ~/dockotter/backup
```

Backup lebih dari 14 hari dihapus otomatis. File ini masih ada di server yang sama, jadi tetap salin ke tempat lain secara berkala.

Jangan menyalin `panel.db` dengan `cp` saat panel berjalan. Perubahan terakhir bisa belum ada di file itu.

</details>

## Restore panel

### Backup dari panel (`.backup`)

:::caution
Restore **mengganti semua data** di panel itu.
:::

1. Pastikan panel tujuan memakai versi yang sama atau lebih baru, dan tidak ada deploy yang berjalan.
2. Buka **Backup → Restore a backup**, lalu pilih filenya.
3. Isi **Backup password** dan password login panel tujuan saat ini.
4. Klik **Replace data with this backup**, lalu masuk dengan username, password, dan 2FA **dari backup**.

Data yang diganti disimpan di `data/before-restore-<waktu>.db`. Untuk kembali ke data itu, ganti `WAKTU` dengan nama file Anda:

```bash
cd ~/dockotter
docker compose stop panel
sudo sh -c 'd=batal-restore-$(date +%F-%H%M%S); mkdir -m 700 $d && mv data/panel.db* $d/ && cp data/before-restore-WAKTU.db data/panel.db'
docker compose start panel
```

### Backup dari terminal

Ganti `TANGGAL` dengan nama file Anda. Data yang sekarang dipindahkan ke folder `sebelum-restore-...`, tidak dihapus:

```bash
cd ~/dockotter
docker compose stop panel
sudo sh -c 'd=sebelum-restore-$(date +%F-%H%M%S); mkdir -m 700 $d && mv data/panel.db* $d/ && tar xzf backup-panel-TANGGAL.tar.gz'
docker compose up -d
```

Untuk backup harian, ganti `tar xzf backup-panel-TANGGAL.tar.gz` dengan `cp backup/panel-TANGGAL.db data/panel.db`.

`PANEL_MASTER_KEY` di `.env` harus sama dengan saat backup dibuat. Password dan 2FA ikut kembali ke keadaan saat itu.

## Backup database aplikasi

Jalankan di folder aplikasi. Contoh ini memakai service bernama `db` dengan image resmi:

```bash
# PostgreSQL
docker compose exec -T db sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' | gzip > backup-db-$(date +%F).sql.gz

# MySQL
docker compose exec -T db sh -c 'exec mysqldump -uroot -p"$MYSQL_ROOT_PASSWORD" --single-transaction "$MYSQL_DATABASE"' | gzip > backup-db-$(date +%F).sql.gz

ls -lh backup-db-*.sql.gz      # pastikan ukurannya wajar
```
