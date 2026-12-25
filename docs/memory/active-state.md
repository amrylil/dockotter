# Status Aktif

Perbarui setiap selesai bekerja. Hapus item yang sudah beres; riwayatnya ada di git dan CHANGELOG.

**Terakhir diperbarui:** 2026-12-25

## Posisi sekarang

- Rilis stabil terakhir: **v2.8.0**, disiapkan 2026-12-25. Terbit setelah tag `v2.8.0` di-push. Sebelumnya v2.7.0 dan v2.6.0 (2026-12-24).
- Semua tahap di `PLAN.md` (0–6) selesai, dan semua issue GitHub tertutup.
- Pemeriksaan 2026-12-25: `go vet` bersih, `go test ./...` lulus, `svelte-check` tanpa error.
- Struktur dokumentasi agent (`AGENTS.md`, `docs/`) baru dibuat.
- Deploy `build`/`upload` dan rollback di node remote sudah diperbaiki di v2.3.0-rc1. **Agent di semua worker harus ikut diperbarui.**
- Instalasi lewat Docker Hub (`ulilamry/dockotter`) dan `install.sh`, dengan pilihan tanpa domain, Cloudflare Tunnel, Caddy, Nginx, atau Apache. `install.sh` dan `docker-compose.yml` diambil langsung dari `main`, jadi perubahannya berlaku begitu di-push. Belum dicoba: tunnel dengan token asli dan sertifikat Let's Encrypt. Tag `v2` dan `latest` mulai ada sejak v2.3.0.
- Logo baru (huruf D dengan berang-berang) sudah dipasang di panel, favicon, dan README sejak v2.3.2. Kemiripan dengan merek lain belum dicek. Panduannya di [BRAND_GUIDELINES.md](../../design/brand/BRAND_GUIDELINES.md).

- Ganti password di halaman Akun dan perintah `panel reset-password` masuk v2.3.2 ([PRD](../prd/features/auth-session.md)). Tampilan halaman Akun dan kolom password di halaman login belum dilihat di browser.

- 2FA (TOTP dan kode cadangan) serta wajib `https://` untuk agent masuk v2.4.0, dengan migrasi `009`. Sudah dicoba dengan image v2.3.2 asli bolak-balik dan agent v2.3.2. Belum dicoba dengan aplikasi authenticator di ponsel, dan tampilannya belum dilihat di browser.

- `PANEL_PUBLIC_URL` dan panduan Tailscale masuk v2.5.0 ([PRD](../prd/features/public-address.md)). Belum dicoba dengan Tailscale dan Cloudflare Tunnel sungguhan.

- README memuat semua tutorial, dari instalasi sampai pemecahan masalah. Backup, restore, pindah server, dan backup database aplikasi sudah dicoba di container sementara (panel v2.4.0). Contoh domain aplikasi dicoba dengan Caddy tanpa HTTPS, belum dengan Nginx dan Cloudflare Tunnel.

- Menu Backup ([PRD](../prd/features/backup.md)) masuk v2.7.0, tanpa migrasi baru. Sudah dicoba di satu mesin dengan image asli: upgrade dari v2.6.0 dan kembali lagi, agent v2.6.0, serta pindah ke instalasi dengan master key berbeda, termasuk 2FA dan provider domain. Belum dicoba: server terpisah, dan tampilannya di browser.

- Folder aplikasi per server ([PRD](../prd/features/multi-server-nodes.md#folder-aplikasi)) masuk v2.8.0, dengan migrasi `011`. Sudah dicoba di satu mesin dengan image asli: upgrade dari v2.7.0 dan kembali lagi, serta deploy lewat agent v2.7.0. Belum dicoba di server aaPanel.

- Landing dan docs pengguna ada di [website/](../../website/README.md), belum di-deploy. Panduan Cloudflare Access di sana ditulis dari dokumentasi Cloudflare dan belum dicoba dengan akun asli.

## Sedang dikerjakan

**Merapikan backend**, disetujui pemilik repo: satu folder per fitur di `internal/modules/`, dengan arah `handler → service → db/runner/docker`. Port (interface) hanya untuk Docker (`Executor`, sudah ada) dan provider domain. URL, JSON, teks error, database, dan protokol agent tidak berubah. Setiap langkah dibandingkan dengan jawaban v2.3.0 untuk request yang sama.

- [x] Rute di `routes.go`, `releases.go` dipisah dari `deployments.go` (dulu `deploy.go`), fondasi `httpx`, `apperr`, dan `validate`.
- [x] `modules/projects` sebagai contoh, disetujui pemilik repo.
- [x] `targets`, `envvars` (dipakai project dan target), `registries`, `nodes` (dengan container aktif, metrik host, dan WebSocket agent), `auth`, `files`.
- [x] `domains` dengan interface `Provider`; Cloudflare, Caddy, dan Nginx menjadi implementasinya. Dibandingkan dengan v2.3.0 memakai API Cloudflare tiruan, belum yang asli.
- [x] `deployments`, `uploads`, `webhooks`, dan `logs`. `handleRPC` di agent menjadi tabel `rpcMethods` di `internal/agent/rpc.go`.

Semua langkah selesai dan masuk v2.3.1. Upgrade dari v2.3.0, kembali ke v2.3.0, dan agent v2.3.0 dengan panel rc1 sudah dicoba di satu mesin. Hasil di server sungguhan belum tercatat: deploy ke worker terpisah, rollback, log live, webhook, dan domain lewat Cloudflare asli.

Contoh [workflow CI](../prd/features/webhooks.md#dipanggil-dari-workflow-ci) belum pernah berjalan di GitHub Actions.

## Direncanakan

- [ ] File Compose dari repo Git ([PRD](../prd/features/releases.md#file-compose-dari-repo)) masuk v2.6.0. Mode `build` dengan registry selesai, termasuk UI, dan sudah dicoba dengan registry privat lokal, agent asli, dan agent v2.4.0 di satu mesin. Upgrade dari v2.5.0 dan kembali lagi juga sudah dicoba. Tampilannya belum dilihat di browser. Belum dikerjakan: mode `pull`, ditunda karena pemilik repo mem-build di panel.
- [ ] Rilis pipeline dan matrix deployment: [rencana dan tahapannya](../prd/features/deployment-pipeline.md). Semua tahap selesai dan masuk v2.3.0-rc1: 1–4, 5a ([target](../prd/features/targets.md)), 5b ([registry](../prd/features/registries.md), [rilis ke banyak target](../prd/features/releases.md)), 5c ([migrasi database](../prd/features/migrations.md)), dan 5d ([tunnel per target](../prd/features/domains-ssl.md#tunnel-per-target)). Rilis dan migrasi sudah dicoba dengan registry privat lokal dan dua agent di satu mesin; tunnel dicoba dengan API Cloudflare tiruan. GHCR, Docker Hub, Cloudflare asli, dan server terpisah belum.

## Bug dan celah terbuka

Ditemukan dari pembacaan kode. Yang bertanda **[terbukti]** sudah dicoba pada panel yang berjalan (2026-12-22); sisanya belum direproduksi.

### Prioritas sedang

- [ ] **Chunk upload yang ditinggalkan tidak pernah dibersihkan** dari `data/uploads/chunks/`. (`internal/modules/uploads/`)
- [ ] **Alasan gagal tes provider tidak tampil di UI.** Backend mengirim `message` tanpa `error` **[terbukti]**, sedangkan `apiFetch` membaca `error`, jadi yang muncul hanya "Request failed with status 502". (`internal/modules/domains/handler.go`, `web/src/lib/api.ts`)
- [ ] **Hapus project meninggalkan container, image snapshot, folder `data/builds/project-<id>`, dan file log** tanpa peringatan dari API. (`internal/modules/projects/service.go`)

### Prioritas rendah

- [ ] Image snapshot `dockpilot-<slug>:dep-<id>`, image rilis per commit (di panel, target, dan registry), serta log deployment bertambah terus tanpa batas retensi.
- [ ] Aksi container dan log hanya untuk target utama; target lain belum punya halaman sendiri.
- [ ] `admin_url` Caddy disimpan tetapi tidak dipakai, dan `tls_mode: custom` tidak berpengaruh pada Caddy.

## Dokumentasi yang perlu dibereskan

- [ ] Tutorial ada di dua tempat: README dan `website/`. Setelah website tayang, ringkas README dan arahkan ke docs. Sampai saat itu, ubah keduanya.
- [ ] Nama lama masih tampil ke pengguna: label "DockPilot Panel" di API domain, serta header file `.env` dan config proxy.
- [ ] Versi di `web/package.json` masih `2.0.0`.

## Perlu disiapkan di mesin developer

- [ ] Chromium untuk Playwright MCP belum terpasang: `npx -y @playwright/mcp@0.0.88 install-browser chrome-for-testing`. Tanpa itu, server MCP menyala tetapi tidak bisa membuka halaman.

## Perlu disiapkan di GitHub

- [x] Secret `DOCKER_USERNAME` dan `DOCKERHUB_TOKEN` sudah ada (diperiksa 2026-12-23; isinya baru teruji saat rilis pertama).

## Keputusan yang masih menunggu

- Apakah identifier teknis `dockpilot` akan diganti menjadi `dockotter`? Sampai diputuskan, jangan diubah.
