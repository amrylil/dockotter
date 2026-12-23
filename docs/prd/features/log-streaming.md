# Streaming Log

**Tujuan:** memantau log build, container, dan file aplikasi secara live dari satu tempat.
**Kode:** `internal/modules/logs/`, `internal/httpx/sse.go`, `internal/logtail/`, `internal/runner/logbroker.go`, `web/src/lib/sse.svelte.ts`, `web/src/pages/Logs.svelte`, `web/src/components/TerminalLogViewer.svelte`

## Endpoint (SSE)

| Method | Path | Sumber | `tail` default |
| --- | --- | --- | --- |
| GET | `/api/deployments/{id}/logs/stream` | File log deployment + broker | 5000 (tidak membatasi output) |
| GET | `/api/projects/{id}/containers/{containerId}/logs/stream` | Docker SDK | 200 |
| GET | `/api/projects/{id}/applog/stream` | `custom_log_path` | 100 |

Query: `filter=all|error`, `q=<kata kunci>`, `tail=<n>` (maks 5000), `follow=true|false`.

Format event ada di [api-contracts.md](../../architecture/api-contracts.md#sse).

## Perilaku

- **Log deployment:** jika sudah selesai, seluruh isi file dikirim lalu event `done`. Jika masih berjalan, handler berlangganan ke broker **sebelum** membaca file supaya tidak ada celah, lalu membuang baris yang sudah terkirim.
- **Log container:** container harus milik project tersebut. Output non-TTY dipisah menjadi `stdout` dan `stderr`.
- **Log aplikasi:** tahan terhadap truncate dan rotasi. Jika file belum ada, stream menunggu sampai dibuat. Saat mulai, hanya 2 MiB terakhir yang dibaca.
- Path log divalidasi ulang terhadap base dir setiap kali stream dibuka.
- Heartbeat `: ping` dikirim tiap 15 detik agar koneksi tidak diputus proxy.

## Parser

| Tipe | Perilaku |
| --- | --- |
| `plain` | Satu baris satu event |
| `json` | Mengambil timestamp, level, pesan, dan stack; kembali ke `plain` jika bukan JSON |
| `laravel` | Menggabungkan stack trace multi-baris menjadi satu event; entri terakhir dikirim setelah 200 ms tanpa baris baru |

Sebuah baris dianggap error jika memuat kata `error`, `fatal`, `panic`, `exception`, `traceback`, `critical`, `alert`, `emergency`, atau angka `500`. Ini heuristik, jadi teks seperti "500 items" ikut terdeteksi.

## Batasan

- Channel broker menampung 128 baris per pelanggan. Browser yang lambat bisa kehilangan baris pada tampilan live; file log tetap lengkap.
- Baris lebih dari 1 MiB menghentikan pembacaan log container dan log deployment.

## Kriteria penerimaan

- Tidak ada baris hilang atau ganda pada peralihan dari file ke live.
- Menutup tab menghentikan goroutine dan file descriptor terkait.
- Container milik project lain mengembalikan 404.

**Test:** `TestDeploymentLogStreamReplayAndLive`, `TestAppLogStreamLaravelSSE`, `TestContainerLogStreamWithDockerSSE`, `TestStreamFileLogsLaravelFollowTruncateAndRotate`, `TestLaravelParserMultiLine`
