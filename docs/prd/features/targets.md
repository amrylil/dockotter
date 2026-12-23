# Deploy Target

**Tujuan:** satu project bisa punya beberapa tempat deploy, masing-masing dengan server, branch, folder, dan env sendiri.
**Kode:** `internal/api/targets.go`, `internal/db/targets.go`, `internal/db/env_vars.go`, `prepareEnvFile` di `internal/runner/manager.go`, `web/src/pages/Targets.svelte`, `web/src/pages/EnvEditor.svelte`

> **Batasan saat ini:** deploy, webhook, rollback, log, dan aksi container hanya menyentuh target utama. Target lain sudah bisa disimpan, tetapi baru di-deploy pada [tahap 5b-2](deployment-pipeline.md#tahapan-1).

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| GET | `/api/projects/{id}/targets` | Daftar target, target utama lebih dulu |
| POST | `/api/projects/{id}/targets` | Tambah target |
| PUT | `/api/targets/{id}` | Ubah target |
| DELETE | `/api/targets/{id}` | Hapus target |
| GET | `/api/targets/{id}/env?reveal=true\|false` | Env var khusus target |
| PUT | `/api/targets/{id}/env` | Ganti **seluruh** env var khusus target |

Field: `name`, `node_id`, `branch`, `work_dir`, `compose_file`, `compose_name`. Field yang tidak dikirim atau kosong memakai nilai project (saat menambah) atau nilai sebelumnya (saat mengubah). Response juga berisi `is_primary` dan `env_count`.

## Perilaku

- Setiap project punya tepat satu **target utama**. Node, branch, folder, dan file Compose-nya mengikuti Settings project, dan `compose_name`-nya selalu sama dengan slug. Di halaman Targets, hanya namanya yang bisa diubah.
- Target utama dibuat dan disinkronkan dalam transaksi yang sama dengan project. Target utama tidak bisa dihapus.
- Saat update dari versi lama, setiap project mendapat satu target utama. Slug, folder, dan webhook tidak berubah.
- Nama target unik per project. `compose_name` unik per node, juga terhadap project lain. Folder unik per node dalam satu project.
- Menghapus target menghapus env var khususnya. Container dan file di server tidak disentuh, dan riwayat deployment tetap ada.
- Node yang masih dipakai target tidak bisa dihapus.

## Env

- Nilai project berlaku untuk semua target. Nilai khusus target menimpa key yang sama, termasuk jika nilainya kosong.
- Urutan prioritas: `IMAGE_TAG` dari deploy, lalu nilai target, lalu nilai project.
- Enkripsi, penyamaran, dan validasi sama dengan [Env vault](env-vault.md).

## Rilis

Setiap deploy, webhook, upload, atau rollback mencatat satu baris `releases`, dan deployment-nya menunjuk ke baris itu lewat `release_id`. Untuk saat ini satu rilis selalu berisi satu deployment. Deployment lama tidak punya rilis.

**Test:** `TestTargetsMigrationKeepsExistingProjects`, `TestTargetsFollowProjectAndProtectUniqueness`, `TestTargetsAPI`, `TestDeploymentUsesPrimaryTargetEnv`
