# Deployment & Rollback

**Tujuan:** menjalankan versi baru project secara berurutan, tercatat, dan bisa dikembalikan.
**Kode:** `internal/runner/`, `internal/api/deploy.go`, `upload.go`, `internal/db/deployments.go`, `web/src/components/UploadModal.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| POST | `/api/projects/{id}/deploy` | Deploy manual (`build`/`pull`), opsional `image_tag` |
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

- Satu project menjalankan satu deployment pada satu waktu. Project berbeda berjalan paralel, maksimal 4.
- Konfigurasi project dibaca ulang saat job mulai, jadi perubahan selama antre ikut terpakai.
- Saat panel restart, deployment `pending` atau `running` ditandai `failed`, dan project yang `deploying` menjadi `error`.
- Log disimpan di `<PANEL_DATA_DIR>/logs/deployment-<id>.log`.

## Langkah per mode (node lokal)

| Mode | Langkah |
| --- | --- |
| `build` | clone, atau fetch + checkout + `pull --ff-only` → catat commit → tulis `.env` → `compose build` → buat tag snapshot → `compose up -d` |
| `pull` | login registry dengan `DOCKER_CONFIG` sementara → tulis `.env` → `compose pull` → `compose up -d --no-build` |
| `upload` | `docker load` → buat tag snapshot → tag ulang ke `image_ref` → tulis `.env` → `compose up -d --no-build` → hapus tarball |

- Semua `up` memakai `--remove-orphans`.
- Tag snapshot: `dockpilot-<slug>:dep-<id>`. Pada mode `build`, yang di-snapshot **hanya image pertama** atau `image_ref`, jadi rollback stack dengan beberapa image hasil build tidak lengkap.
- Token Git diberikan lewat script `GIT_ASKPASS` sementara, tidak pernah lewat URL.

## Upload tarball

- Ekstensi yang diterima: `.tar`, `.tar.gz`, `.tgz`.
- UI memakai chunk 50 MiB. Server menerima maksimal 95 MiB per chunk dan 1000 chunk.
- `complete` menolak jika ada chunk yang kurang atau ukuran total tidak cocok.
- Sesi upload ada di memori, jadi hilang jika panel restart.

## Rollback (node lokal)

- Target harus deployment `success` milik project yang sama.
- `pull`: deploy ulang dengan `IMAGE_TAG` target.
- `upload`: tag ulang snapshot; gagal jika image sudah dihapus.
- `build`: pakai snapshot jika ada; jika tidak, checkout commit target dan build ulang.
- Rollback dicatat sebagai deployment baru dengan `trigger_type = rollback`. Env var yang dipakai adalah **yang sekarang**, bukan yang berlaku saat deployment target.

## Batasan di node remote

| Langkah | Kondisi di node remote |
| --- | --- |
| `git clone`/`pull` pada mode `build` | Tidak dijalankan; folder yang sudah ada langsung di-build |
| Login registry pada mode `pull` | Tidak dijalankan; login manual di mesin agent |
| Tag snapshot dan `image_ref` | Tidak dibuat |
| Rollback `upload` dan `build` | Tidak mengembalikan image lama (lihat [active-state.md](../../memory/active-state.md)) |

## Kriteria penerimaan

- Dua deploy pada project yang sama tidak pernah tumpang tindih.
- Kegagalan langkah mana pun menghasilkan status `failed`, dengan penyebabnya di log.
- Tarball sementara selalu terhapus setelah job selesai atau dibatalkan.

**Test:** `TestStartupRecovery`, `TestPerProjectLockingParallelismAndPullRollback`, `TestBuildModeAndRollbackIntegration`, `TestUploadModeAndRollbackIntegration`, `TestUploadSingleAndChunkedAPI`
