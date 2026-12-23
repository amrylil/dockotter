# Multi-Server & Metrik Host

**Tujuan:** mengelola project di beberapa mesin dari satu panel, termasuk mesin di belakang NAT.
**Kode:** `internal/agent/`, `internal/executor/`, `internal/metrics/`, `internal/api/nodes.go`, `metrics.go`, `containers.go`, `internal/db/nodes.go`, `web/src/pages/Nodes.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| GET, POST | `/api/nodes` | Daftar, daftarkan node |
| POST | `/api/nodes/{id}/rotate-token` | Ganti token dan putuskan agent |
| DELETE | `/api/nodes/{id}` | Hapus node |
| GET | `/api/nodes/{id}/metrics` | Metrik node |
| GET | `/api/host/metrics?node_id=` | Metrik host, default lokal |
| GET | `/api/containers?node_id=` | Semua container yang aktif di node, default lokal |
| GET | `/ws/agent` | Koneksi agent (Bearer token) |

## Cara kerja

```text
Panel (server) ◄── WebSocket outbound ── Agent (worker)
   Hub ── RPC / stream ──►  LocalExecutor → Docker di mesin worker
```

1. Admin mendaftarkan node. `agent_token` tampil **sekali**; database hanya menyimpan hash-nya.
2. `install_command` berisi perintah `docker run` dengan image Docker Hub yang versinya sama dengan panel (`latest` untuk build non-rilis). Di dalamnya, worker menjalankan `panel agent --server=<url> --token=<token> --name=<nama>`. Nilainya juga bisa lewat `DOCKPILOT_SERVER_URL`, `DOCKPILOT_AGENT_TOKEN`, `DOCKPILOT_AGENT_NAME`, dan `DOCKPILOT_AGENT_DATA_DIR`.
3. Agent yang membuka koneksi, jadi worker tidak butuh port masuk maupun SSH.
4. Panel memilih executor berdasarkan `project.node_id`.

## Perilaku

- Mode `build` membutuhkan `git` di mesin agent dan akses dari mesin itu ke repository. Image Docker panel sudah memuat `git`.
- Agent lama yang belum mengenal suatu RPC menghasilkan `ErrAgentOutdated`, bukan sukses palsu.
- Versi `MAJOR` agent dan panel harus sama; jika beda, koneksi ditolak dengan 426. Build tanpa SemVer (`dev`) selalu diterima.
- Panel mengirim ping tiap 25 detik. Koneksi dianggap mati setelah 75 detik tanpa balasan.
- Agent menyambung ulang dengan jeda 1 detik, naik dua kali lipat sampai 30 detik.
- Koneksi baru untuk node yang sama menggantikan koneksi lama.
- Tarball dikirim ke agent dalam potongan 256 KB (base64).
- Metrik di-cache 1,5 detik.
- Daftar container aktif setara `docker ps`: termasuk container di luar Dockotter, tanpa yang sudah berhenti. `project` berisi `id` dan `name` jika nama Compose-nya dipakai target di node itu, selain itu `null`. Daftar ini hanya untuk dilihat; dashboard memuat ulang tiap 10 detik.
- Node lokal (`id=1`) tidak bisa dihapus dan tidak punya token. Node yang masih dipakai project tidak bisa dihapus (409).

## Keamanan

- Pakai `https://` untuk `--server`. Nilai env var dan token Git dikirim ke agent dalam plaintext di dalam koneksi, dan struct project yang ikut terkirim memuat `webhook_secret`.
- Agent menjalankan perintah Docker dari panel tanpa allowlist path sendiri. Panel yang diretas berarti seluruh worker ikut terdampak.

## Batasan

- Deploy di node remote masih punya beberapa perbedaan dengan node lokal. Lihat tabel di [deployment.md](deployment.md#batasan-di-node-remote).
- Domain Caddy dan Nginx hanya ditulis di mesin panel.

## Kriteria penerimaan

- Agent dengan token salah ditolak dengan 401.
- Metrik dan daftar container node yang offline mengembalikan 503. Begitu juga daftar container jika Docker tidak tersedia atau agent-nya terlalu lama.
- Setelah koneksi putus, agent tersambung kembali tanpa campur tangan.

**Test:** `TestAgentInstallHint`, `TestNodesCRUDAndWebSocketAgentLifecycle`, `TestHubAndClientRPCStreamingAndReconnect`, `TestRemoteDeployWithOutdatedAgentFailsClearly`, `TestCompatibleMajor`, `TestHostMetricsEndpoint`
