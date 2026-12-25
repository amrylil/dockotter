# Manajemen Project

**Tujuan:** mendaftarkan stack Compose, melihat kondisinya, dan mengontrolnya.
**Kode:** `internal/modules/projects/`, `internal/validate/`, `internal/modules/files/`, `internal/db/projects.go`, `web/src/pages/{Overview,ProjectForm,ProjectDetail,Settings}.svelte`, `web/src/components/DirectoryPickerModal.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| GET, POST | `/api/projects` | Daftar, buat |
| GET, PUT, DELETE | `/api/projects/{id}` | Detail, ubah, hapus |
| POST | `/api/projects/{id}/actions/{action}` | `start`, `stop`, `restart` |
| GET, POST | `/api/fs/dirs` | Daftar folder, buat folder |

## Aturan validasi

| Field | Aturan |
| --- | --- |
| `name` | Wajib, unik |
| `slug` | `^[a-z0-9][a-z0-9-]{0,62}$`, unik; dibuat dari `name` jika kosong |
| `deploy_mode` | `build`, `pull`, `upload` |
| `work_dir` | Wajib, absolut, di dalam `PANEL_ALLOWED_BASE_DIR` atau [folder node-nya](multi-server-nodes.md#folder-aplikasi), setelah symlink di-resolve |
| `compose_file` | Relatif terhadap `work_dir`, tidak boleh keluar darinya; default `docker-compose.yml` |
| `compose_from_git` | Hanya untuk `build` dengan registry; default `false`. Tidak dikirim berarti tetap, dan mati sendiri jika mode atau registry tidak lagi mendukung. Lihat [File Compose dari repo](releases.md#file-compose-dari-repo) |
| `custom_log_path` | Opsional, aturan path sama dengan `work_dir` |
| `log_parser_type` | `plain` (default), `laravel`, `json` |
| `git_branch` | Default `main`. Diisi di form untuk mode `build` dan `pull`; menentukan push mana yang men-deploy target utama |
| `node_id` | Harus terdaftar; default `1` |

## Perilaku

- `slug` menjadi nama project Compose (`docker compose -p <slug>`). Container dikenali lewat label `com.docker.compose.project=<slug>`.
- `webhook_secret` dibuat otomatis saat create, dan bisa diputar dengan `rotate_webhook_secret: true`.
- `git_token` dan `registry_pass` yang kosong saat update berarti nilai lama dipertahankan. Untuk menghapus, kirim `clear_git_token` atau `clear_registry_pass`.
- Daftar container diambil langsung dari Docker dengan batas 3 detik. Jika gagal, API tetap sukses dengan daftar kosong.
- Status project: `idle`, `deploying`, `running`, `error`. Status `running` berarti minimal satu container berjalan.
- **Directory picker** menampilkan subfolder di dalam base dir dan menandai folder yang punya file Compose. Folder tersembunyi muncul dengan `show_hidden=true`. Symlink keluar base dir disembunyikan.
- Directory picker hanya untuk node lokal. Untuk node remote, path diketik manual.

## Batasan

- **Hapus project hanya menghapus data panel dan aturan domainnya.** Container, volume, folder, image snapshot, dan file log tetap ada. Hentikan stack lebih dulu.
- Mengubah `slug` project yang sedang berjalan membuat container lama tidak terlihat oleh panel dan mengubah URL webhook.
- Path untuk node remote tetap divalidasi terhadap base dir dan symlink di mesin panel, bukan di mesin remote.

## Kriteria penerimaan

- `work_dir=/etc` dan symlink yang keluar dari base dir ditolak dengan 400.
- Nama atau slug ganda mengembalikan 409.
- Token Git dan password registry tidak pernah muncul di response.
- Aksi selain tiga yang didukung ditolak dengan 400.

**Test:** `TestProjectsCRUDAndPathSecurity`, `TestProjectActionsValidationAndMockExecutor`, `TestProjectActionsAndLiveContainersWithDocker`, `TestDirectoryBrowserAPI`, `TestDirectoryBrowserMissingBaseDir`
