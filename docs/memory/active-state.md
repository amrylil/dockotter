# Status Aktif

Perbarui setiap selesai bekerja. Hapus item yang sudah beres; riwayatnya ada di git dan CHANGELOG.

**Terakhir diperbarui:** 2026-12-23

## Posisi sekarang

- Versi terakhir: **v2.2.0**. `main` satu commit di depannya (profil `cloudflared` di Compose).
- Semua tahap di `PLAN.md` (0–6) selesai, dan semua issue GitHub tertutup.
- Pemeriksaan 2026-12-22: `go vet` bersih, `go test ./...` lulus, `svelte-check` tanpa error.
- Struktur dokumentasi agent (`AGENTS.md`, `docs/`) baru dibuat.
- Batas percobaan login sudah diperbaiki; belum dirilis (lihat `[Unreleased]` di CHANGELOG).
- Deploy `build`/`upload` dan rollback di node remote sudah diperbaiki; belum dirilis. Setelah rilis, **agent di semua worker harus ikut diperbarui**.
- Instalasi lewat Docker Hub (`ulilamry/dockotter`) dan `install.sh` sudah disiapkan. Image baru ada setelah rilis pertama sesudah v2.2.0; sampai saat itu, instalasi harus build dari source.

## Sedang dikerjakan

Tidak ada.

## Direncanakan

- [ ] Pipeline dan matrix deployment: [rencana dan tahapannya](../prd/features/deployment-pipeline.md). Tahap 1–4 dan 5a ([target](../prd/features/targets.md)) selesai, belum dirilis. Berikutnya 5b: build sekali, push ke registry privat, lalu deploy ke semua target.

## Bug dan celah terbuka

Ditemukan dari pembacaan kode. Yang bertanda **[terbukti]** sudah dicoba pada panel yang berjalan (2026-12-22); sisanya belum direproduksi.

### Prioritas sedang

- [ ] **Mode `pull` di node remote tidak login ke registry privat.** (`internal/runner/mode_pull.go`)
- [ ] **Rollback mode `pull` bisa memakai tag yang salah.** Deploy tanpa `image_tag` mencatat `image_ref` utuh (misalnya `ghcr.io/org/app:latest`), lalu rollback memakainya sebagai `IMAGE_TAG`. (`internal/runner/mode_pull.go`, `rollback.go`)
- [ ] **Chunk upload yang ditinggalkan tidak pernah dibersihkan** dari `data/uploads/chunks/`. (`internal/api/upload.go`)
- [ ] **Alasan gagal tes provider tidak tampil di UI.** Backend mengirim `message` tanpa `error` **[terbukti]**, sedangkan `apiFetch` membaca `error`, jadi yang muncul hanya "Request failed with status 502". (`internal/api/domains.go`, `web/src/lib/api.ts`)
- [ ] **Hapus project meninggalkan container, image snapshot, dan file log** tanpa peringatan dari API. (`internal/api/projects.go`)

### Prioritas rendah

- [ ] Image snapshot `dockpilot-<slug>:dep-<id>` dan log deployment bertambah terus tanpa batas retensi.
- [ ] `admin_url` Caddy disimpan tetapi tidak dipakai, dan `tls_mode: custom` tidak berpengaruh pada Caddy.

## Dokumentasi yang perlu dibereskan

- [ ] `CHANGELOG.md` belum punya entri v2.2.0 dan profil `cloudflared`.
- [ ] README dan komentar `Dockerfile` masih menyebut React; README juga masih menyebut DockPilot di bagian roadmap.
- [ ] README belum menyebut batasan node remote (lihat tabel di PRD deployment).
- [ ] Nama lama masih tampil ke pengguna: label "DockPilot Panel" di API domain, serta header file `.env` dan config proxy.
- [ ] Versi di `web/package.json` masih `2.0.0`.

## Perlu disiapkan di mesin developer

- [ ] Chromium untuk Playwright MCP belum terpasang: `npx -y @playwright/mcp@0.0.88 install-browser chrome-for-testing`. Tanpa itu, server MCP menyala tetapi tidak bisa membuka halaman.

## Perlu disiapkan di GitHub

- [ ] Secret `DOCKERHUB_USERNAME` dan `DOCKERHUB_TOKEN`, sebelum tag rilis berikutnya di-push.

## Keputusan yang masih menunggu

- Apakah identifier teknis `dockpilot` akan diganti menjadi `dockotter`? Sampai diputuskan, jangan diubah.
