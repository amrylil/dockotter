# Deploy Target

**Tujuan:** satu project bisa punya beberapa tempat deploy, masing-masing dengan server, branch, folder, dan env sendiri.
**Kode:** `internal/modules/targets/`, `internal/modules/envvars/`, `internal/db/targets.go`, `internal/db/env_vars.go`, `envPairs` di `internal/runner/manager.go`, `web/src/pages/Targets.svelte`, `web/src/pages/EnvEditor.svelte`

> Log container, log aplikasi, dan aksi start/stop/restart hanya menyentuh target utama. Deploy, webhook, dan rollback menjangkau semua target; lihat [Rilis ke banyak target](releases.md).

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| GET | `/api/projects/{id}/targets` | Daftar target, target utama lebih dulu |
| POST | `/api/projects/{id}/targets` | Tambah target |
| PUT | `/api/targets/{id}` | Ubah target |
| DELETE | `/api/targets/{id}` | Hapus target |
| POST | `/api/targets/{id}/migrate` | Jalankan [migrasi database](migrations.md) |
| POST | `/api/targets/{id}/tunnel/test` | Tes [tunnel](domains-ssl.md#tunnel-per-target) milik target |
| GET | `/api/targets/{id}/env?reveal=true\|false` | Env var khusus target |
| PUT | `/api/targets/{id}/env` | Ganti **seluruh** env var khusus target |

Field: `name`, `node_id`, `branch`, `work_dir`, `compose_file`, `compose_name`, `migrate_mode`, `tunnel_id`, `zone_id`. Field yang tidak dikirim atau kosong memakai nilai project (saat menambah) atau nilai sebelumnya (saat mengubah). Khusus `tunnel_id` dan `zone_id`, string kosong berarti memakai milik panel. Response juga berisi `is_primary` dan `env_count`.

## Perilaku

- Setiap project punya tepat satu **target utama**. Node, branch, folder, dan file Compose-nya mengikuti Settings project, dan `compose_name`-nya selalu sama dengan slug. Di halaman Targets, hanya nama, mode migrasi, tunnel, dan zonanya yang bisa diubah.
- Target utama dibuat dan disinkronkan dalam transaksi yang sama dengan project. Target utama tidak bisa dihapus.
- Saat update dari versi lama, setiap project mendapat satu target utama. Slug, folder, dan webhook tidak berubah.
- Nama target unik per project. `compose_name` unik per node, juga terhadap project lain. Folder unik per node dalam satu project.
- Menghapus target menghapus env var khususnya. Container dan file di server tidak disentuh, dan riwayat deployment tetap ada.
- Node yang masih dipakai target tidak bisa dihapus.
- `tunnel_id` hanya boleh dipakai di satu server, dan dikosongkan saat target pindah server. Target yang masih punya domain tidak bisa dihapus. Lihat [Tunnel per target](domains-ssl.md#tunnel-per-target).
- Deployment ke target yang dihapus saat masih antre akan gagal.

## Env

- Nilai project berlaku untuk semua target. Nilai khusus target menimpa key yang sama, termasuk jika nilainya kosong.
- Urutan prioritas: `IMAGE_TAG` dari deploy, lalu nilai target, lalu nilai project.
- Enkripsi, penyamaran, dan validasi sama dengan [Env vault](env-vault.md).

**Test:** `TestTargetsMigrationKeepsExistingProjects`, `TestTargetsFollowProjectAndProtectUniqueness`, `TestTargetsAPI`, `TestDeploymentUsesPrimaryTargetEnv`
