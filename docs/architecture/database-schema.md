# Skema Database

SQLite, satu file di `PANEL_DB_PATH`. Sumber kebenaran: `internal/db/migrations/*.sql`.

## Relasi

```text
users 1──n sessions            (CASCADE)
users 1──n recovery_codes      (CASCADE)
nodes 1──n projects            (tanpa cascade; node terpakai tidak bisa dihapus)
projects 1──n env_vars         (CASCADE)
registries 1──n projects       (tanpa cascade; registry terpakai tidak bisa dihapus)
projects 1──n targets          (CASCADE)
nodes 1──n targets             (tanpa cascade; node terpakai tidak bisa dihapus)
targets 1──n target_env_vars   (CASCADE)
projects 1──n releases         (CASCADE)
projects 1──n deployments      (CASCADE)
releases 1──n deployments      (CASCADE; NULL pada deployment lama)
targets 1──n deployments       (SET NULL saat target dihapus)
deployments 1──n deployment_steps (CASCADE)
projects 1──n domains          (CASCADE; project_id NULL = domain panel)
targets 1──n domains           (tanpa cascade; target_id NULL = tunnel milik panel)
domain_providers               (berdiri sendiri, key: nama provider)
schema_migrations              (dibuat otomatis oleh migration runner)
```

## Tabel

| Tabel | Kolom penting | Catatan |
| --- | --- | --- |
| `users` | `username` unik, `password_hash`, `role`, `totp_secret_enc`, `totp_enabled`, `totp_last_step` | Hash bcrypt. Secret 2FA terenkripsi, dan terisi juga saat 2FA belum selesai diaktifkan |
| `recovery_codes` | `user_id`, `code_hash` | SHA-256 dari kode cadangan 2FA; dihapus setelah dipakai |
| `sessions` | `token_hash` unik, `user_id`, `expires_at` | SHA-256 dari token cookie |
| `nodes` | `name` unik, `is_local`, `agent_token_hash`, `status`, `last_seen_at`, `base_dir` | `id=1` adalah node lokal, dibuat saat startup. `base_dir` kosong berarti `PANEL_ALLOWED_BASE_DIR` |
| `projects` | `name` dan `slug` unik, `deploy_mode`, `work_dir`, `node_id`, `status`, `migrate_service`, `migrate_command`, `compose_from_git` | Lihat kolom sensitif di bawah |
| `env_vars` | unik (`project_id`, `key`), `value_enc`, `is_secret` | Selalu terenkripsi |
| `registries` | `name` unik, `host`, `push_user`, `push_token_enc`, `pull_user`, `pull_token_enc` | `projects.registry_id` NULL berarti login ada di project |
| `targets` | unik (`project_id`, `name`), (`node_id`, `compose_name`), (`project_id`, `node_id`, `work_dir`); `branch`, `migrate_mode`, `tunnel_id`, `zone_id`, `is_primary` | Satu target utama per project, disinkronkan dari `projects` oleh `syncPrimaryTarget` |
| `target_env_vars` | PK (`target_id`, `key`), `value_enc`, `is_secret` | Menimpa `env_vars`; selalu terenkripsi |
| `releases` | `project_id`, `trigger_type`, `branch`, `commit_hash`, `image_tag`, `image`, `compose_enc` | Satu push atau satu klik deploy. `image`: hasil build di panel, dikunci dengan digest. `compose_enc`: file Compose dari commit itu, terenkripsi; kosong jika server memakai filenya sendiri |
| `deployments` | `project_id`, `kind`, `target_id`, `release_id`, `trigger_type`, `status`, `commit_hash`, `image_tag`, `log_file_path` | Isi log ada di disk |
| `deployment_steps` | PK (`deployment_id`, `position`), `name`, `status`, `error`, `started_at`, `finished_at` | Waktu dalam milidetik; deployment lama tidak punya baris |
| `domain_providers` | `provider` (PK), `enabled`, `config_json_enc` | Seluruh JSON terenkripsi |
| `domains` | `hostname` unik, `provider`, `target_url`, `tls_mode`, `status`, `provider_record_id`, `target_id`, `applied_tunnel_id`, `applied_zone_id` | `provider_record_id`: ID DNS Cloudflare atau path file. `applied_*`: tempat domain Cloudflare terakhir dipasang |

## Nilai enum

| Kolom | Nilai | Dijaga oleh |
| --- | --- | --- |
| `projects.deploy_mode` | `build`, `pull`, `upload` | CHECK |
| `projects.log_parser_type` | `plain`, `laravel`, `json` | CHECK |
| `projects.status` | `idle`, `deploying`, `running`, `error` | Kode |
| `targets.migrate_mode` | `off`, `manual`, `auto` | Kode |
| `deployments.kind` | `deploy`, `build` (build di panel, tanpa target), `migrate` (migrasi atas permintaan) | Kode |
| `deployments.trigger_type` | `manual`, `webhook`, `upload`, `rollback` | Kode |
| `deployments.status` | `pending`, `running`, `success`, `failed` | Kode |
| `deployment_steps.status` | `pending`, `running`, `success`, `warning`, `failed`, `skipped` | Kode |
| `domains.provider` | `cloudflare`, `caddy`, `nginx` | CHECK |
| `domains.tls_mode` | `auto`, `off`, `custom` | CHECK |
| `domains.status` | `pending`, `active`, `error` | CHECK |

## Kolom sensitif

- Terenkripsi AES-256-GCM: `git_token_enc`, `registry_pass_enc`, `push_token_enc`, `pull_token_enc`, `value_enc`, `config_json_enc`, `totp_secret_enc`, `compose_enc`.
- **Kolom terenkripsi harus berakhiran `_enc`, dan hanya kolom itu.** Restore mengenkripsi ulang kolom berdasarkan namanya; kolom dengan nama lain tidak akan bisa dibuka di server baru.
- Hash: `password_hash`, `token_hash`, `agent_token_hash`.
- **Plaintext:** `projects.webhook_secret`. Perlakukan file database sebagai rahasia.

## Index

`sessions(token_hash)`, `sessions(expires_at)`, `env_vars(project_id)`, `deployments(project_id)`, `deployments(target_id)`, `deployments(release_id)`, `releases(project_id)`, `projects(registry_id)`, `targets(project_id)` khusus target utama, `domains(project_id)`, `domains(target_id)`, ditambah index otomatis dari UNIQUE.

Tambahkan index jika ada query baru yang memfilter kolom foreign key atau kolom yang sering dicari.

## Aturan koneksi

- PRAGMA: WAL, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`.
- **`SetMaxOpenConns(1)`: hanya ada satu koneksi.** Selama `rows` atau transaksi masih terbuka, query lain lewat `database` akan menunggu selamanya. Selesaikan dan tutup `rows` dulu, dan gunakan `tx` untuk semua query di dalam transaksi.
- Jangan membuka transaksi selama proses lama seperti Docker, HTTP, atau Git.
- Waktu dibaca sebagai string lewat `parseSQLiteTime`, dan disimpan dalam UTC.
- Boolean disimpan sebagai INTEGER 0/1.

## Aturan migrasi

1. Buat `internal/db/migrations/NNN_nama.sql` dengan nomor berikutnya (terakhir: `011`).
2. Jangan mengubah file yang sudah dirilis. Nama file tercatat di `schema_migrations`, jadi perubahan tidak akan dijalankan ulang di instalasi lama.
3. Migrasi berjalan otomatis saat startup, satu transaksi per file, urut nama file. Tidak ada migrasi turun.
4. Kolom baru harus punya default atau boleh NULL, supaya data lama tetap valid.
5. SQLite tidak bisa mengubah CHECK yang sudah ada. Caranya: buat tabel baru, salin data, lalu ganti nama. `PRAGMA foreign_keys` tidak berpengaruh di dalam transaksi, jadi menghapus tabel induk bisa memicu CASCADE. Uji pada salinan database berisi data.
6. Perbarui struct, daftar kolom SELECT, dan fungsi `scan*` bersamaan, lalu dokumen ini.

## Backup

Cara utama adalah menu [Backup](../prd/features/backup.md) di panel, yang menyertakan master key. Bagian ini untuk menyalin file database langsung.

Karena memakai WAL, menyalin `panel.db` saja saat panel berjalan bisa menghasilkan data yang tidak lengkap. Hentikan panel dulu, atau pakai `sqlite3 panel.db ".backup hasil.db"`. Simpan `PANEL_MASTER_KEY` terpisah; tanpa key itu, backup tidak bisa didekripsi. Langkah lengkapnya ada di [README](../../README.md#backup-panel).
