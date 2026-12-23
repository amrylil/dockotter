# Deployment & Rollback

**Tujuan:** menjalankan versi baru project secara berurutan, tercatat, dan bisa dikembalikan.
**Kode:** `internal/runner/`, `internal/gitrepo/`, `internal/modules/deployments/`, `internal/modules/uploads/`, `internal/db/deployments.go`, `web/src/components/UploadModal.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| POST | `/api/projects/{id}/deploy` | Deploy manual (`build`/`pull`), opsional `image_tag`, `branch`, `target_ids` |
| POST | `/api/projects/{id}/rollback` | Rollback ke `deployment_id` atau `image_tag` |
| POST | `/api/projects/{id}/upload-image` | Upload tarball sekali kirim |
| POST | `/api/projects/{id}/upload-image/init` | Mulai upload bertahap |
| PUT | `/api/projects/{id}/upload-image/{uploadId}/chunk/{index}` | Kirim satu chunk |
| POST | `/api/projects/{id}/upload-image/{uploadId}/complete` | Gabungkan chunk dan deploy |
| GET | `/api/projects/{id}/deployments` | Riwayat (`limit` maks 100, `offset`) |
| GET | `/api/deployments/{id}` | Detail |

Pemicu deploy mengembalikan **202** beserta record deployment. Hasil akhirnya dilihat dari status atau log.

## Siklus hidup

```text
pending → running → success | failed
```

- Satu target menjalankan satu deployment pada satu waktu, sesuai urutan permintaan. Target berbeda berjalan paralel, maksimal 4 untuk pekerjaan yang membebani panel. Pemilihan target, build bersama, dan pengulangan ada di [releases.md](releases.md).
- Konfigurasi project dibaca ulang saat job mulai, jadi perubahan selama antre ikut terpakai.
- Saat panel restart, deployment `pending` atau `running` ditandai `failed`, dan project yang `deploying` menjadi `error`.
- Setiap langkah dicatat dan tampil sebagai pipeline di halaman log. Lihat [deployment-pipeline.md](deployment-pipeline.md).
- Log disimpan di `<PANEL_DATA_DIR>/logs/deployment-<id>.log`.

## Langkah per mode

| Mode | Langkah |
| --- | --- |
| `build` tanpa registry | clone, atau fetch + checkout + `pull --ff-only` → catat commit → tulis `.env` → `compose build` → buat tag snapshot → `compose up -d` |
| `pull` | login registry dengan `DOCKER_CONFIG` sementara → tulis `.env` → `compose pull` → `compose up -d --no-build` |
| `upload` | `docker load` → buat tag snapshot → tag ulang ke `image_ref` → tulis `.env` → `compose up -d --no-build` → hapus tarball |

- Langkah git, tag image, dan Compose berjalan di node milik target, baik lokal maupun remote. Pada `build` dengan registry, git dan build hanya berjalan di panel.
- Setelah `up`, container dipantau sekitar 10 detik. Deployment gagal jika container crash; versi baru tetap terpasang dan tidak di-rollback otomatis.
- Semua `up` memakai `--remove-orphans`.
- Pada target dengan [migrasi otomatis](migrations.md), migrasi database berjalan sebelum `up`. Jika gagal, versi lama tetap berjalan.
- Tag snapshot: `dockpilot-<slug>:dep-<id>`. Pada mode `build`, yang di-snapshot **hanya image pertama** atau `image_ref`, jadi rollback stack dengan beberapa image hasil build tidak lengkap.
- Token Git diberikan lewat script `GIT_ASKPASS` sementara, tidak pernah lewat URL.

## Upload tarball

- Ekstensi yang diterima: `.tar`, `.tar.gz`, `.tgz`.
- UI memakai chunk 50 MiB. Server menerima maksimal 95 MiB per chunk dan 1000 chunk.
- `complete` menolak jika ada chunk yang kurang atau ukuran total tidak cocok.
- Sesi upload ada di memori, jadi hilang jika panel restart.

## Tag image pada mode `pull`

- `image_tag` hanya untuk mode `pull`, dan harus berupa tag saja (`v1.2.0`, hash commit), bukan referensi image utuh.
- Deployment dengan `image_tag` gagal sebelum `up` jika tidak ada image di file Compose yang memakai tag itu. Tanpa pemeriksaan ini, versi lama tetap berjalan tetapi dilaporkan sukses. Jika daftar image tidak bisa dibaca, misalnya karena agent versi lama, pemeriksaan dilewati dengan peringatan di log.
- Tanpa `image_tag`, tag mengikuti file Compose.

## Rollback

- Tujuannya harus deployment `success` milik project yang sama, dan dijalankan di target tempat deployment itu berjalan. `image_tag` tanpa `deployment_id` berlaku untuk target utama.
- Deployment dari build di panel: tarik lagi image-nya dari registry berdasarkan digest.
- `pull`: deploy ulang dengan `IMAGE_TAG` yang tercatat di deployment tujuan. Deployment tanpa `image_tag` tidak mencatat versinya, jadi rollback ke sana ditolak dengan 400 dan tombolnya nonaktif; pakai `image_tag` eksplisit.
- `upload`: tag ulang snapshot; gagal jika image sudah dihapus atau image yang dipakai file Compose tidak bisa ditentukan.
- `build`: pakai snapshot jika ada; jika tidak, checkout commit target dan build ulang.
- Database tidak ikut dikembalikan.
- Rollback dicatat sebagai deployment baru dengan `trigger_type = rollback`. Env var yang dipakai adalah **yang sekarang**, bukan yang berlaku saat deployment target.

## Batasan di node remote

| Kondisi | Perilaku |
| --- | --- |
| Login registry pada mode `pull` | Dijalankan di worker dengan pull login. Lihat [Registry](registries.md) |
| Mode `build`, folder bukan repo git dan `git_repo_url` kosong | File yang ada di-build apa adanya, dengan peringatan di log. Di node lokal, kondisi ini gagal |
| Rollback `upload` ke deployment lama yang belum punya snapshot | Ditolak, karena tag yang tercatat bisa sudah menunjuk ke versi lain. Upload ulang versi itu |
| Agent versi lama yang belum mengenal RPC git, image, dan registry | Deploy `build`/`upload`, rollback-nya, dan `pull` dengan registry tersimpan gagal dengan pesan untuk memperbarui agent; aplikasi yang berjalan tidak disentuh |

## Kriteria penerimaan

- Dua deploy pada target yang sama tidak pernah tumpang tindih.
- Kegagalan langkah mana pun menghasilkan status `failed`, dengan penyebabnya di log.
- Tarball sementara selalu terhapus setelah job selesai atau dibatalkan.

**Test:** `TestStartupRecovery`, `TestPerProjectLockingParallelismAndPullRollback`, `TestPullRollbackNeedsRecordedTag`, `TestPullModeFailsWhenComposeFileIgnoresTag`, `TestBuildModeAndRollbackIntegration`, `TestUploadModeAndRollbackIntegration`, `TestRemote*` (`internal/runner/remote_test.go`), `TestUploadSingleAndChunkedAPI`
