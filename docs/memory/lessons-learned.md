# Lessons Learned

Catatan supaya kesalahan yang sama tidak terulang. Bug yang **belum** diperbaiki dicatat di [active-state.md](active-state.md), bukan di sini.

## Bug yang pernah terjadi

### 2026-12-23 — Rollback mode `pull` memakai tag yang salah
- **Gejala:** rollback ke deployment tanpa `image_tag` menjalankan Compose dengan `IMAGE_TAG=ghcr.io/org/app:latest`. Nama image menjadi rusak, atau versi sekarang tetap berjalan tetapi dilaporkan sukses.
- **Penyebab:** `runPull` mencatat `image_ref` utuh sebagai `image_tag` jika tidak ada tag, lalu rollback memakainya apa adanya.
- **Perbaikan:** tag hanya dicatat jika memang dikirim. Rollback ke deployment tanpa tag yang valid ditolak sebelum ada yang dijalankan.
- **Pencegahan:** `TestPullRollbackNeedsRecordedTag`. Jangan mengisi kolom versi dengan nilai pengganti; kosong berarti versinya tidak diketahui.

### 2026-12-22 — Deploy dan rollback di node remote sukses palsu
- **Gejala:** deploy `build` di node remote membangun kode lama, dan rollback `build`/`upload` berstatus `success` tanpa mengembalikan versi lama.
- **Penyebab:** runner menjalankan git dan tag image langsung di mesin panel, sehingga langkah itu dilewati dengan `if NodeID <= 1` untuk node remote.
- **Perbaikan:** langkah itu menjadi method `Executor` (`GitSync`, `GitCheckout`, `ListComposeImages`, `ImageExists`, `TagImage`) dengan RPC ke agent.
- **Pencegahan:** `internal/runner/remote_test.go` memakai worker dengan folder dan image terpisah dari panel. Langkah yang tidak bisa dijalankan di suatu node harus gagal, bukan dilewati diam-diam.

### 2026-12-22 — Batas percobaan login bisa dilewati
- **Gejala:** login gagal berulang tidak pernah mendapat 429 jika `X-Real-IP` diganti di setiap request.
- **Penyebab:** `middleware.RealIP` dari chi memakai header IP dari siapa pun, termasuk penyerang.
- **Perbaikan:** diganti `ClientIPFromXFF` dengan daftar `PANEL_TRUSTED_PROXIES`; IPv6 dihitung per `/64`.
- **Pencegahan:** `TestLoginRateLimitResistsSpoofedClientIP`. Jangan memakai header IP atau `RealIP` untuk keputusan keamanan; ambil IP lewat `middleware.GetClientIPAddr`.

Riwayat git sampai v2.2.0 tidak memuat commit perbaikan bug, jadi kejadian sebelumnya tidak tercatat.

Format entri, terbaru di atas:

```markdown
### YYYY-MM-DD — Judul singkat
- **Gejala:** apa yang terlihat
- **Penyebab:** akar masalah yang sudah dipastikan
- **Perbaikan:** apa yang diubah, beserta commit
- **Pencegahan:** test atau aturan yang ditambahkan
```

## Jebakan yang sudah ditangani di kode

Pola berikut sengaja dibuat. Jangan dihapus saat refactor.

| Jebakan | Penanganan | Lokasi |
| --- | --- | --- |
| Hanya ada satu koneksi SQLite; query saat `rows` masih terbuka akan menggantung | `rows` ditutup sebelum query berikutnya | `internal/db/deployments.go` |
| `cmd.Wait` sebelum pipe habis dibaca bisa memotong output | Tunggu pembaca pipe selesai, baru `cmd.Wait` | `internal/docker/compose.go` |
| Baris log hilang di antara membaca file dan berlangganan live | Berlangganan dulu, baru baca file, lalu buang duplikat | `internal/modules/logs/deployment.go` |
| Broker yang menunggu browser lambat akan menahan deployment | Kirim tanpa blocking; baris dibuang jika penuh | `internal/runner/logbroker.go` |
| `WriteTimeout` memutus stream SSE | Hanya memakai `ReadHeaderTimeout` | `cmd/panel/main.go` |
| Proxy menahan atau memutus SSE yang sepi | `X-Accel-Buffering: no` dan heartbeat 15 detik | `internal/httpx/sse.go` |
| Log container non-TTY berisi header biner | Dipisah dengan `stdcopy.StdCopy` | `internal/logtail/container.go` |
| Logrotate mengganti inode atau memotong file | Bandingkan inode dan ukuran, lalu buka ulang | `internal/logtail/file.go` |
| Symlink bisa menembus pemeriksaan path | Resolve symlink pada induk terdekat yang ada | `internal/validate/validate.go` |
| Login registry bersamaan saling menimpa `~/.docker/config.json` | `DOCKER_CONFIG` sementara per job | `internal/runner/mode_pull.go` |
| Menyimpan env var hasil masking menimpa secret asli | Editor selalu memuat dengan `reveal=true` | `web/src/pages/EnvEditor.svelte` |
| Reload proxy gagal meninggalkan config rusak | Kembalikan isi file sebelumnya | `internal/domains/proxy.go` |
| Cloudflare menolak body di atas 100 MB | Upload dipecah menjadi chunk 50 MiB | `internal/modules/uploads/`, `UploadModal.svelte` |
| `//go:embed all:dist` gagal compile jika folder tidak ada | `web/dist/.gitkeep` ikut di-commit | `web/dist/` |
