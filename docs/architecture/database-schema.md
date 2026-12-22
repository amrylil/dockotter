# Skema Database

SQLite, satu file di `PANEL_DB_PATH`. Sumber kebenaran: `internal/db/migrations/*.sql`.

## Relasi

```text
users 1──n sessions            (CASCADE)
nodes 1──n projects            (tanpa cascade; node terpakai tidak bisa dihapus)
projects 1──n env_vars         (CASCADE)
projects 1──n deployments      (CASCADE)
deployments 1──n deployment_steps (CASCADE)
projects 1──n domains          (CASCADE; project_id NULL = domain panel)
domain_providers               (berdiri sendiri, key: nama provider)
schema_migrations              (dibuat otomatis oleh migration runner)
```

## Tabel

| Tabel | Kolom penting | Catatan |
| --- | --- | --- |
| `users` | `username` unik, `password_hash`, `role` | Hash bcrypt |
| `sessions` | `token_hash` unik, `user_id`, `expires_at` | SHA-256 dari token cookie |
| `nodes` | `name` unik, `is_local`, `agent_token_hash`, `status`, `last_seen_at` | `id=1` adalah node lokal, dibuat saat startup |
| `projects` | `name` dan `slug` unik, `deploy_mode`, `work_dir`, `node_id`, `status` | Lihat kolom sensitif di bawah |
| `env_vars` | unik (`project_id`, `key`), `value_enc`, `is_secret` | Selalu terenkripsi |
| `deployments` | `project_id`, `trigger_type`, `status`, `commit_hash`, `image_tag`, `log_file_path` | Isi log ada di disk |
| `deployment_steps` | PK (`deployment_id`, `position`), `name`, `status`, `error`, `started_at`, `finished_at` | Waktu dalam milidetik; deployment lama tidak punya baris |
| `domain_providers` | `provider` (PK), `enabled`, `config_json_enc` | Seluruh JSON terenkripsi |
| `domains` | `hostname` unik, `provider`, `target_url`, `tls_mode`, `status`, `provider_record_id` | `provider_record_id`: ID DNS Cloudflare atau path file |

## Nilai enum

| Kolom | Nilai | Dijaga oleh |
| --- | --- | --- |
| `projects.deploy_mode` | `build`, `pull`, `upload` | CHECK |
| `projects.log_parser_type` | `plain`, `laravel`, `json` | CHECK |
| `projects.status` | `idle`, `deploying`, `running`, `error` | Kode |
| `deployments.trigger_type` | `manual`, `webhook`, `upload`, `rollback` | Kode |
| `deployments.status` | `pending`, `running`, `success`, `failed` | Kode |
| `deployment_steps.status` | `pending`, `running`, `success`, `warning`, `failed`, `skipped` | Kode |
| `domains.provider` | `cloudflare`, `caddy`, `nginx` | CHECK |
| `domains.tls_mode` | `auto`, `off`, `custom` | CHECK |
| `domains.status` | `pending`, `active`, `error` | CHECK |

## Kolom sensitif

- Terenkripsi AES-256-GCM: `git_token_enc`, `registry_pass_enc`, `value_enc`, `config_json_enc`.
- Hash: `password_hash`, `token_hash`, `agent_token_hash`.
- **Plaintext:** `projects.webhook_secret`. Perlakukan file database sebagai rahasia.

## Index

`sessions(token_hash)`, `sessions(expires_at)`, `env_vars(project_id)`, `deployments(project_id)`, `domains(project_id)`, ditambah index otomatis dari UNIQUE.

Tambahkan index jika ada query baru yang memfilter kolom foreign key atau kolom yang sering dicari.

## Aturan koneksi

- PRAGMA: WAL, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`.
- **`SetMaxOpenConns(1)`: hanya ada satu koneksi.** Selama `rows` atau transaksi masih terbuka, query lain lewat `database` akan menunggu selamanya. Selesaikan dan tutup `rows` dulu, dan gunakan `tx` untuk semua query di dalam transaksi.
- Jangan membuka transaksi selama proses lama seperti Docker, HTTP, atau Git.
- Waktu dibaca sebagai string lewat `parseSQLiteTime`, dan disimpan dalam UTC.
- Boolean disimpan sebagai INTEGER 0/1.

## Aturan migrasi

1. Buat `internal/db/migrations/NNN_nama.sql` dengan nomor berikutnya (sekarang: `004`).
2. Jangan mengubah file yang sudah dirilis. Nama file tercatat di `schema_migrations`, jadi perubahan tidak akan dijalankan ulang di instalasi lama.
3. Migrasi berjalan otomatis saat startup, satu transaksi per file, urut nama file. Tidak ada migrasi turun.
4. Kolom baru harus punya default atau boleh NULL, supaya data lama tetap valid.
5. SQLite tidak bisa mengubah CHECK yang sudah ada. Caranya: buat tabel baru, salin data, lalu ganti nama. `PRAGMA foreign_keys` tidak berpengaruh di dalam transaksi, jadi menghapus tabel induk bisa memicu CASCADE. Uji pada salinan database berisi data.
6. Perbarui struct, daftar kolom SELECT, dan fungsi `scan*` bersamaan, lalu dokumen ini.

## Backup

Karena memakai WAL, menyalin `panel.db` saja saat panel berjalan bisa menghasilkan data yang tidak lengkap. Hentikan panel dulu, atau pakai `sqlite3 panel.db ".backup hasil.db"`. Simpan `PANEL_MASTER_KEY` terpisah; tanpa key itu, backup tidak bisa didekripsi.
