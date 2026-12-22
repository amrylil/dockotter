# Status Aktif

Perbarui setiap selesai bekerja. Hapus item yang sudah beres; riwayatnya ada di git dan CHANGELOG.

**Terakhir diperbarui:** 2026-12-22

## Posisi sekarang

- Versi terakhir: **v2.2.0**. `main` satu commit di depannya (profil `cloudflared` di Compose).
- Semua tahap di `PLAN.md` (0–6) selesai, dan semua issue GitHub tertutup.
- Pemeriksaan 2026-12-22: `go vet` bersih, `go test ./...` lulus, `svelte-check` tanpa error.
- Struktur dokumentasi agent (`AGENTS.md`, `docs/`) baru dibuat.
- Batas percobaan login sudah diperbaiki; belum dirilis (lihat `[Unreleased]` di CHANGELOG).

## Sedang dikerjakan

Tidak ada.

## Bug dan celah terbuka

Ditemukan dari pembacaan kode. Yang bertanda **[terbukti]** sudah dicoba pada panel yang berjalan (2026-12-22); sisanya belum direproduksi.

### Prioritas tinggi

- [ ] **Rollback di node remote tidak mengembalikan versi lama.** Mode `upload` hanya menjalankan `compose up` tanpa tag ulang, dan mode `build` membangun ulang kode yang ada sekarang. Statusnya tetap `success`. (`internal/runner/rollback.go`)
- [ ] **Mode `build` di node remote tidak mengambil kode terbaru.** Langkah git dilewati, jadi webhook membangun ulang kode lama. (`internal/runner/mode_build.go`)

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
- [ ] README belum menyebut batasan node remote.
- [ ] Nama lama masih tampil ke pengguna: label "DockPilot Panel" di API domain, serta header file `.env` dan config proxy.
- [ ] Versi di `web/package.json` masih `2.0.0`.

## Perlu disiapkan di mesin developer

- [ ] Chromium untuk Playwright MCP belum terpasang: `npx -y @playwright/mcp@0.0.88 install-browser chrome-for-testing`. Tanpa itu, server MCP menyala tetapi tidak bisa membuka halaman.

## Keputusan yang masih menunggu

- Apakah identifier teknis `dockpilot` akan diganti menjadi `dockotter`? Sampai diputuskan, jangan diubah.
- Apakah deploy di node remote akan dibuat setara dengan node lokal, atau dibatasi secara eksplisit di UI?
