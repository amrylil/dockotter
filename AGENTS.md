# AGENTS.md — Dockotter

Entry point untuk AI agent dan kontributor. Baca file ini di setiap sesi, lalu buka dokumen lain sesuai kebutuhan tugas.

**Dockotter** (dulu DockPilot) adalah PaaS & CI/CD control panel self-hosted: satu binary Go dengan UI Svelte 5 yang di-embed, SQLite, dan kontrol langsung ke Docker lewat socket dan `docker compose`. Binary yang sama bisa berjalan sebagai `server` (panel) atau `agent` (worker remote).

## Peta dokumen

| Kebutuhan | Baca |
| --- | --- |
| Status terkini, bug terbuka, todo | [docs/memory/active-state.md](docs/memory/active-state.md) |
| Jebakan yang sudah diketahui | [docs/memory/lessons-learned.md](docs/memory/lessons-learned.md) |
| Gambaran produk dan alur bisnis | [docs/prd/00-overview.md](docs/prd/00-overview.md) |
| Perilaku satu fitur | [docs/prd/features/](docs/prd/features/) |
| Stack, struktur folder, konvensi kode | [docs/architecture/tech-stack.md](docs/architecture/tech-stack.md) |
| Tabel, relasi, migrasi | [docs/architecture/database-schema.md](docs/architecture/database-schema.md) |
| Format response, status code, auth, SSE | [docs/architecture/api-contracts.md](docs/architecture/api-contracts.md) |
| Menambah modul atau fitur | [docs/skills/create-module.md](docs/skills/create-module.md) |
| Menulis test integrasi / E2E | [docs/skills/write-e2e-test.md](docs/skills/write-e2e-test.md) |
| Rilis dan deploy | [docs/skills/deploy-check.md](docs/skills/deploy-check.md) |
| Landing page dan docs untuk pengguna | [website/README.md](website/README.md) |

`PLAN.md` dan `blueprint-*.md` adalah dokumen perencanaan awal. Sebagian isinya sudah usang (misalnya masih menyebut React). Jika dokumen dan kode berbeda, **kode yang benar**; perbaiki dokumennya.

## Perintah

```bash
set -a && source .env && set +a   # config dibaca dari environment, .env tidak dimuat otomatis
make dev                          # server di :8080
make lint                         # go vet ./...
make test                         # go test -v -race ./...
make build                        # build UI lalu binary statis bin/panel
cd web && npm run dev             # Vite di :5173, proxy /api ke :8080
cd web && npm run check           # svelte-check
cd website && npm run build       # landing dan docs, terpisah dari panel
```

Test integrasi Docker memakai daemon lokal, dan otomatis di-skip jika daemon atau image ringan tidak tersedia.

## Aturan wajib

**Keamanan**
- Secret (token Git, password registry, env var, config provider domain) harus lewat `crypto.Encrypt` sebelum masuk DB. Token session dan agent hanya disimpan sebagai hash SHA-256.
- Jangan kirim secret tersimpan di response API. Pakai flag `has_*`. Pengecualian yang disengaja: `webhook_secret` pada project, dan env var dengan `?reveal=true`.
- Jangan tulis secret ke log, argumen command, atau `.git/config`.
- Setiap path dari user harus lewat `validate.AllowedPath` dengan folder milik node-nya (`node.AppsDir`); `compose_file` lewat `validate.ComposeFile`.
- Hostname dan target URL domain harus lewat validator di `internal/domains/types.go`, karena nilainya masuk ke file config proxy.
- Endpoint baru, termasuk `Routes` milik modul, masuk grup `RequireSession` di `internal/api/routes.go`, kecuali punya verifikasi sendiri seperti webhook.

**Arsitektur**
- Fitur baru dibuat di `internal/modules/<fitur>/`: `handler.go` untuk HTTP, `service.go` untuk alur, `rules.go` untuk validasi. Service dan rules tidak boleh mengimpor `net/http` atau `httpx`. Contoh: `internal/modules/projects`.
- Interface dibuat hanya jika ada lebih dari satu implementasi, seperti `Executor` (`internal/executor`) dan `Provider` domain (`internal/domains/provider.go`). Service memanggil `internal/db` langsung.
- Operasi host atau Docker untuk sebuah project dipanggil lewat `executor.ForNode(exec, project.NodeID)` (atau `execForNode` di `api` dan `runner`), bukan langsung ke `internal/docker`. Jika terpaksa langsung, batasi dengan `NodeID <= 1`.
- Method baru di interface `Executor` harus diimplementasikan di `LocalExecutor`, `Resolver`, dan `RemoteExecutor`, ditambah RPC di `protocol.go` dan tabel `rpcMethods` di `rpc.go`.
- SQL hanya di `internal/db`, selalu pakai placeholder `?`.
- Jangan ubah file migrasi yang sudah dirilis. Buat file bernomor berikutnya.
- Build harus tetap `CGO_ENABLED=0`.

**Penamaan**
- Nama untuk pengguna: **Dockotter**.
- Identifier teknis tetap `dockpilot`: module Go, cookie `dockpilot_session`, header `X-Dockpilot-Version`, env `DOCKPILOT_*`, tag image `dockpilot-<slug>:dep-<id>`, key `dockpilot_theme`. Menggantinya memutus instalasi yang sudah berjalan, jadi jangan diubah tanpa keputusan eksplisit.

**Bahasa**
- Dokumentasi: Bahasa Indonesia. Kode, komentar, pesan error, commit, dan CHANGELOG: Inggris.
- Teks UI ditulis dalam bahasa Inggris lewat `tr('...')`, dengan terjemahan Indonesia di `web/src/lib/locales/id.ts`. Teks tanpa terjemahan gagal di `npm run check`, tetapi teks yang tidak dibungkus `tr` tidak terdeteksi.

## Alur kerja

1. Baca `active-state.md` dan PRD fitur terkait.
2. Kerjakan perubahan sekecil mungkin yang menyelesaikan tugas, beserta test-nya.
3. Jalankan `make lint` dan `make test`. Jika menyentuh `web/`, jalankan juga `npm run check`; jika menyentuh `website/`, `npm run build` di sana.
4. Perbarui dokumen yang terdampak: PRD fitur, `api-contracts.md`, `database-schema.md`, atau halaman tutorial di `website/`.
5. Perbarui `active-state.md`. Tambahkan ke `lessons-learned.md` hanya jika ada bug nyata dengan penyebab yang sudah dipastikan.

Commit memakai Conventional Commits (`feat:`, `fix(web):`, `docs:`). Jangan commit, push, atau membuat tag kecuali diminta. Jangan pernah commit `.env` atau isi `data/`.
