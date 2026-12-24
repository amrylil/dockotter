# Tech Stack & Konvensi

## Versi

Sumber kebenaran: `go.mod` dan `web/package.json`.

| Bagian | Teknologi | Versi |
| --- | --- | --- |
| Backend | Go | 1.27.4 |
| Router | `go-chi/chi/v5` | 5.5.0 |
| Database | `modernc.org/sqlite` (tanpa CGO) | 1.64.0 |
| Docker | `docker/docker` SDK + CLI `docker compose` | 28.5.2 |
| WebSocket | `gorilla/websocket` | 1.5.3 |
| Metrik | `shirou/gopsutil/v4` | 4.26.11 |
| File watcher | `fsnotify` | 1.10.1 |
| Frontend | Svelte 5 (runes), tanpa SvelteKit | ^5.28 |
| Build UI | Vite, TypeScript | ^6.3, ~5.8 |
| Styling | Tailwind CSS v4 lewat plugin Vite | ^4.1 |
| Komponen UI | Flowbite v5, tema "modern". Kelas ditulis langsung; `flowbite-svelte` tidak dipakai karena masih memakai Flowbite v3 | ^5.0 |
| Image | `node:22-alpine` → `golang:1.27-alpine` → `alpine:3.21` | — |

## Struktur

```text
cmd/panel/main.go     Entrypoint: server (default), agent, version
internal/
  api/                Merangkai semua modul menjadi server HTTP: rute, middleware, health check, penyajian SPA
  apperr/             Jenis error aplikasi, tanpa kode HTTP
  agent/              Hub, client WebSocket, protokol RPC, RemoteExecutor
  config/             Env PANEL_*
  crypto/             AES-256-GCM, masking, token acak dan hash-nya
  db/                 Koneksi, migrasi, semua query
  docker/             Docker SDK, compose CLI, penulis .env
  domains/            Interface Provider dan implementasinya: Cloudflare, Caddy, Nginx
  executor/           Interface Executor, LocalExecutor, Resolver
  gitrepo/            Clone, update, dan checkout repo project lewat CLI git
  httpx/              Baca request, tulis response dan SSE, petakan error ke status
  logtail/            Streaming dan parser log
  metrics/            Metrik host
  modules/            Satu folder per fitur: handler.go, service.go, rules.go
    auth/             Login, session, batas percobaan login
    deployments/      Deploy, rilis, rollback, migrasi, riwayat
    domains/          Hostname panel dan project, konfigurasi provider
    envvars/          Env var project dan target
    files/            Menelusuri dan membuat folder kerja
    logs/             Stream log deployment, container, dan aplikasi
    nodes/            Server dan worker, metrik, container aktif, WebSocket agent
    projects/         Project dan aksi start, stop, restart
    registries/       Registry image dan tes login
    targets/          Server tujuan deploy sebuah project
    uploads/          Unggah image, utuh atau per chunk
    webhooks/         Push dan status rilis untuk GitHub, GitLab, dan CI
  runner/             Antrean deploy, mode deploy, rollback
  validate/           Pemeriksaan bersama: slug, path, nama file Compose
  version/            Metadata build, kecocokan SemVer
  webhook/            Verifikasi dan parsing payload
web/
  embed.go            Meng-embed web/dist ke binary
  src/pages/          Satu file per halaman
  src/components/     Komponen bersama
  src/lib/            API client, tipe, router, SSE, tema, kelas komponen (ui.ts)
website/              Landing dan docs pengguna (Astro + Starlight), di-deploy terpisah dan tidak masuk image
design/brand/         Logo dan panduan brand
```

## Alur request

```text
Browser → chi middleware → RequireSession → handler → service (internal/modules)
             ├─ internal/db            data
             ├─ runner.Manager         deploy asinkron
             ├─ domains.Manager        domain
             └─ execForNode(nodeID) → LocalExecutor | RemoteExecutor → Docker
```

## Konvensi Go

- Fungsi DB: `func NamaAksi(ctx context.Context, database *sql.DB, ...)`, bukan method pada struct repository.
- Bungkus error dengan konteks: `fmt.Errorf("list projects: %w", err)`. Kondisi yang perlu dibedakan pemanggil memakai sentinel (`db.ErrNotFound`, `db.ErrConflict`) dan `errors.Is`.
- Handler hanya membaca request, memanggil service, dan menulis response lewat `internal/httpx`: `ReadID`, `ReadJSON`, `WriteJSON`, `WriteError`, dan `Fail`. `Read*` menulis response error sendiri dan mengembalikan `ok`.
- Service mengembalikan `apperr.Invalid`, `NotFound`, `Conflict`, atau `Unavailable` jika pesannya boleh dilihat pengguna, dan `apperr.Internal(pesan, sebab)` atau error biasa jika tidak. `httpx.Fail` mengubahnya menjadi status HTTP, dan mencatat error internal beserta sebabnya di log.
- Logger tidak pernah `nil`.
- Struct response terpisah dari struct DB, supaya kolom sensitif tidak ikut terkirim.
- Pekerjaan yang harus selesai walau request terputus memakai context baru dengan timeout.
- Identifier yang diekspor diberi doc comment.

## Konvensi frontend

- Pakai runes: `$state`, `$derived`, `$effect`, `$props`. Jangan pakai sintaks Svelte 4 (`export let`, `$:`).
- File yang memakai runes di luar komponen berakhiran `.svelte.ts`.
- Semua request lewat objek `api` di `src/lib/api.ts`, dan tipenya di `src/lib/types.ts`.
- Navigasi lewat `router.navigate()`. Rute didaftarkan di `App.svelte`.
- Warna memakai token Flowbite (`bg-neutral-primary-soft`, `text-heading`, `border-default`, `text-fg-brand`), jangan hardcode, supaya mode gelap dan terang sama-sama benar. Kecuali isi terminal log, yang selalu gelap.
- `data-theme="modern"` pada `<html>` adalah nama tema Flowbite. Mode gelap diatur kelas `.dark`, lewat `src/lib/theme.svelte.ts`.
- Tombol, input, kartu, alert, dan tab memakai kelas dari `src/lib/ui.ts`. Ikon memakai `Icon.svelte`, dengan path dari Flowbite Icons.
- Isi halaman selebar layar, tanpa `max-w-*`. Agar input tidak terlalu panjang, bagi isinya ke kolom (`xl:grid-cols-2` atau `xl:grid-cols-3`). `max-w-*` hanya untuk dialog, kartu login, dan sel tabel.
- Teks biru di atas latar biru muda (`bg-brand-softer`) memakai `text-fg-brand-strong`; `text-fg-brand` kurang kontras di mode gelap.
- Komponen interaktif Flowbite diimpor satu per satu (`flowbite/lib/esm/components/drawer`), dibuat di dalam `$effect`, dan dilepas di cleanup-nya.
- Teks UI lewat `tr()` dari `src/lib/i18n.svelte.ts`, dengan teks Inggris sebagai kunci. Panggil saat ditampilkan, bukan di konstanta, supaya ikut berganti bahasa; di konstanta pakai tipe `MessageKey`. Bagian yang berubah memakai `{nama}`, misalnya `tr('Updated {time}', { time })`.
- Pesan error API tetap Inggris. Yang umum diterjemahkan di `serverMessages` (`src/lib/locales/id.ts`) dengan teks yang persis sama, jadi ubah keduanya bersamaan.
- Bersihkan timer dan `EventSource` pada fungsi cleanup `$effect`.

## Konfigurasi

Variabel `PANEL_*` didokumentasikan di [README](../../README.md#konfigurasi-environment-variables) dan dimuat di `internal/config/config.go`. Panel gagal start jika nilainya tidak valid.

`docker-compose.yml` menetapkan `PANEL_ALLOWED_BASE_DIR=/var/www` langsung dan tidak meneruskan `PANEL_SESSION_TTL`. Mengubah keduanya di `.env` saja tidak berpengaruh pada deployment Compose.

Folder project harus di-mount dengan **path yang sama** di host dan container (`/var/www:/var/www`), karena Docker daemon membaca bind mount project dari sisi host.
