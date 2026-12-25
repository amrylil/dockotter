# Kontrak API

Semua rute didaftarkan di `internal/api/routes.go`, dikelompokkan per fitur. Daftar endpoint per fitur ada di [docs/prd/features/](../prd/features/).

## Autentikasi

| Jenis | Mekanisme | Dipakai oleh |
| --- | --- | --- |
| Session | Cookie `dockpilot_session` (HttpOnly) | Semua `/api/*` kecuali yang publik |
| Agent | `Authorization: Bearer <agent_token>` + `X-Dockpilot-Version` | `GET /ws/agent` |
| Webhook | `X-Hub-Signature-256` atau `X-Gitlab-Token` | `/api/webhooks/*` |
| Publik | — | `GET /api/health`, `POST /api/auth/login`, `POST /api/auth/logout` |

Jika `PANEL_PUBLIC_URL` diisi, alamat itu hanya melayani jalur agent dan webhook. Lihat [alamat publik](../prd/features/public-address.md).

## Request

- Body JSON maksimal 1 MiB (webhook 5 MiB, chunk upload 95 MiB, file backup 256 MiB).
- Nama field memakai `snake_case`.
- Field yang tidak dikenal diabaikan, tetapi data tambahan setelah objek JSON ditolak.
- ID di path harus bilangan bulat positif.

## Response sukses

Data dibungkus dengan nama resource:

```json
{ "project": { "id": 1, "name": "app" } }
{ "projects": [] }
{ "deployments": [], "total": 0, "limit": 20, "offset": 0 }
{ "status": "deleted" }
```

- List kosong dikirim sebagai `[]`, bukan `null`.
- Pengecualian: `steps` pada detail dan riwayat deployment tidak dikirim jika kosong (masih antre, atau deployment lama). Isinya `name`, `status`, `error`, `started_at`, `finished_at`.
- `target_id` dan `release_id` pada deployment tidak dikirim jika tidak ada (target sudah dihapus, atau deployment lama).
- Waktu memakai format RFC 3339 dalam UTC.
- `POST /api/backup` mengembalikan file biner, bukan JSON. Jika gagal, jawabannya tetap JSON.
- Pengecualian yang tidak dibungkus: `/api/health`, metrik host dan node, `/api/fs/dirs`, serta preview domain.

## Response error

```json
{ "error": "project not found" }
```

Pesan ditulis dalam bahasa Inggris dan huruf kecil. Tidak ada kode error khusus; client membedakannya dari status HTTP. Field tambahan yang ada saat ini:

| Endpoint | Field |
| --- | --- |
| Aksi project gagal | `output`: baris output Compose |
| `upload-image/.../complete` | `missing_chunks` |
| Login yang masih butuh kode 2FA (401) | `two_factor_required: true` |

Tiga kasus menyimpang dari pola umum:

- `POST /api/domains/providers/{provider}/test` yang gagal mengembalikan 502 dengan `{"ok": false, "message": "..."}`, tanpa field `error`.
- `POST /api/targets/{id}/tunnel/test` selalu mengembalikan 200 dengan `{"ok": true|false, "message": "..."}`, karena hasil tes bukan error request.
- `POST /api/registries/{id}/test` mengembalikan 200 walaupun login ditolak; hasilnya ada di `results[].ok` dan `results[].error`.
- Membuat, mengubah, atau menyinkronkan domain bisa mengembalikan 2xx dengan `sync_error`.

## Status code

| Kode | Arti |
| --- | --- |
| 200 | Berhasil |
| 201 | Dibuat (project, target, registry, node, domain, folder, sesi upload) |
| 202 | Deployment atau migrasi database masuk antrean |
| 400 | Input tidak valid |
| 401 | Belum login, session habis, atau signature/token salah |
| 403 | Folder tidak bisa dibaca |
| 404 | Tidak ditemukan |
| 409 | Konflik: tidak ada target gagal yang bisa diulang, nama ganda, `compose_name` atau folder target sudah dipakai, target utama dihapus, tunnel sudah dipakai server lain, node/registry/target masih dipakai, folder node diganti saat masih ada aplikasi di luarnya, atau restore saat ada deployment |
| 426 | Versi MAJOR agent tidak cocok |
| 429 | Terlalu banyak percobaan login, password, atau kode 2FA; lihat `Retry-After` |
| 500 | Kesalahan internal |
| 502 | Provider domain gagal |
| 503 | Docker, runner, atau agent tidak tersedia |

## SSE

Header: `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `X-Accel-Buffering: no`. Heartbeat `: ping` tiap 15 detik.

| Event | Data |
| --- | --- |
| `log` | `{"timestamp","stream","env","level","message","stacktrace","is_error"}`; field kosong dihilangkan kecuali `message` dan `is_error` |
| `done` | `{"deployment_id","status"}` untuk deployment, `{"status":"eof"}` untuk lainnya |
| `error` | `{"error":"..."}` |

- Validasi dilakukan sebelum stream dibuka, jadi kesalahan input tetap berupa JSON dengan status HTTP biasa.
- Setelah `done`, client harus menutup `EventSource`. Jika tidak, browser menyambung ulang.
- Jangan memasang `WriteTimeout` di `http.Server`, karena akan memutus stream.

## WebSocket agent

Frame JSON (`internal/agent/protocol.go`): `type`, `id`, `method`, `params`, `result`, `error`, `channel`, `data`, `ts`.

| `type` | Fungsi |
| --- | --- |
| `rpc_req`, `rpc_resp` | Panggilan dan jawaban |
| `stream_chunk`, `stream_end` | Data bertahap (`line`, `log_event`, `upload_chunk`) dan penutupnya |
| `cancel` | Membatalkan panggilan |
| `ping`, `pong` | Heartbeat |

Panel dan agent bisa berbeda versi MINOR. Method atau field baru harus tetap aman bagi agent lama, yang membalas method tak dikenal dengan `unknown rpc method`. Perubahan yang tidak kompatibel berarti versi MAJOR baru.

## Rute lain

`/api/*` yang tidak dikenal mengembalikan 404 JSON. Path lain menyajikan file statis atau `index.html` (SPA).

## Kompatibilitas

Menambah field response itu aman. Menghapus, mengganti nama, atau mengubah arti field adalah breaking change. Setiap perubahan kontrak harus ikut memperbarui `web/src/lib/types.ts`, `web/src/lib/api.ts`, dan dokumen ini.
