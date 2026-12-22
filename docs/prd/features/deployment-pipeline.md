# Pipeline & Matrix Deployment

> **Status:** Tahap 1–4 selesai (belum dirilis). Tahap 5 belum diputuskan.

**Kode:** `internal/runner/steps.go`, `verify.go`, `internal/db/deployment_steps.go`, `web/src/lib/steps.ts`, `web/src/components/DeploymentPipeline.svelte`, `DeploymentMatrix.svelte`

**Tujuan:** memperlihatkan langkah mana yang sedang berjalan, gagal, atau melambat tanpa membaca log.

## Cakupan

| Termasuk | Tidak termasuk |
| --- | --- |
| Status per langkah pada setiap deployment | Status GitHub Actions atau CI lain |
| Pipeline live di halaman log | Pipeline yang disusun sendiri oleh pengguna |
| Matrix riwayat (deployment × langkah) | Mengulang dari langkah yang gagal |
| Pemeriksaan container setelah `up` | Pemeriksaan HTTP ke aplikasi |

Deploy ke beberapa target ada di [Tahap 5](#tahap-5--matrix-multi-target-belum-diputuskan) dan butuh keputusan terpisah.

## Langkah per mode

| Mode | Urutan langkah |
| --- | --- |
| `build` | `git_sync` → `env` → `build` → `snapshot` → `up` → `verify` |
| `pull` (deploy dan rollback) | `registry_login` → `env` → `pull` → `up` → `verify` |
| `upload` | `load` → `snapshot` → `env` → `up` → `verify` |
| Rollback dari snapshot | `restore_image` → `env` → `up` → `verify` |
| Rollback `build` dari commit | `git_checkout` → `env` → `build` → `up` → `verify` |

- Daftar langkah dicatat sebagai `pending` saat job mulai, supaya pipeline langsung tampil utuh. Rollback `build` mulai dengan daftar snapshot, lalu daftarnya diganti dengan jalur commit jika snapshot tidak bisa dipakai.
- Status langkah: `pending`, `running`, `success`, `warning`, `failed`, `skipped`.
- Setelah satu langkah gagal, sisanya menjadi `skipped`.
- `snapshot` pada mode `build` menghasilkan `warning` jika gagal, karena rollback masih bisa lewat commit. `git_sync` menghasilkan `warning` jika worker membangun folder tanpa repo git.
- Deployment yang ditolak sebelum langkah pertama, misalnya target rollback tidak valid, tidak punya langkah.
- `registry_login` menjadi `skipped` jika tidak ada kredensial atau project ada di node remote.

## Keputusan rancangan

| Topik | Keputusan | Alasan |
| --- | --- | --- |
| Tempat pencatatan | Di runner pada panel | Runner sudah mengatur urutan untuk node lokal dan remote, jadi tidak perlu RPC baru atau pembaruan agent |
| Update live | UI mengambil detail deployment tiap 1,5 detik selama masih berjalan | Broker log membuang baris saat browser lambat; status langkah tidak boleh hilang |
| Hasil `verify` | Gagal berarti deployment `failed` | Sebelumnya deployment `success` walaupun container langsung crash |
| Rollback otomatis | Tidak ada | Versi baru tetap berjalan apa adanya; pengguna yang memutuskan |
| Deployment lama | Tidak diisi mundur | Datanya tidak ada; UI menampilkan status total saja |

## Tahapan

Setiap tahap bisa di-commit dan dirilis sendiri. Tahap 2–4 bergantung pada Tahap 1.

### Tahap 1 — Pencatatan langkah (backend)

- [x] Migrasi `003_deployment_steps.sql`: `deployment_id` (`ON DELETE CASCADE`), `position`, `name`, `status`, `error`, `started_at`, `finished_at`; primary key (`deployment_id`, `position`).
- [x] `internal/db/deployment_steps.go`: buat daftar, ubah status, dan ambil langkah untuk banyak deployment dalam satu query.
- [x] Pencatat langkah di `internal/runner/`, dipakai oleh `build`, `pull`, `upload`, dan rollback.
- [x] Pemulihan saat panel restart: langkah `running` menjadi `failed`, `pending` menjadi `skipped`, dalam transaksi yang sama dengan deployment-nya.
- [x] Field `steps` pada detail dan riwayat deployment.

**Selesai jika:** urutan dan status langkah benar untuk semua baris pada tabel di atas, termasuk saat gagal di tengah dan di node remote. Gagal mencatat langkah tidak boleh menggagalkan deployment.

### Tahap 2 — Pipeline live (UI)

- [x] Komponen `DeploymentPipeline.svelte` di atas log pada tab Build logs: ikon, nama, durasi, dan pesan error langkah yang gagal.
- [x] Polling berhenti saat deployment selesai atau halaman ditutup.
- [x] Status dibedakan dengan ikon dan teks, bukan warna saja. Di layar sempit, langkah tersusun ke bawah.

**Selesai jika:** pipeline mengikuti deployment yang berjalan tanpa refresh, benar di mode gelap dan terang, dan deployment lama tetap bisa dibuka.

### Tahap 3 — Matrix riwayat (UI)

- [x] Komponen `DeploymentMatrix.svelte` di halaman project: baris berisi deployment, kolom berisi langkah, sel berisi status dan durasi.
- [x] Kolom adalah gabungan langkah dari deployment yang tampil. Langkah yang tidak berlaku ditampilkan sebagai `–`. `git_sync`, `git_checkout`, `restore_image`, dan `load` berbagi kolom **Source**, karena satu deployment hanya memakai salah satunya.
- [x] Klik nomor deployment membuka log. Tombol Log dan Rollback tetap ada.

**Selesai jika:** riwayat yang mencampur deploy, rollback, dan deployment lama tetap terbaca, dan satu permintaan API cukup untuk memuatnya.

### Tahap 4 — Langkah `verify`

- [x] Pantau container project selama 10 detik setelah `up`, lewat `ListContainers` yang sudah ada.
- [x] Langsung gagal jika container keluar dengan kode selain 0 dan tidak akan dijalankan ulang oleh Docker.
- [x] Container yang bermasalah tetapi masih bisa pulih (`restarting`, `unhealthy`, `created`, uptime mundur, atau belum ada container) dipantau sampai paling lama 20 detik. Lolos jika 5 detik terakhir tanpa masalah; jika tidak, gagal.
- [x] Container yang keluar dengan kode 0 dianggap selesai normal, misalnya job migrasi.
- [x] Healthcheck yang masih `starting` setelah 10 detik menghasilkan `warning`.
- [x] Jika daftar container tiga kali berturut-turut tidak bisa dibaca, hasilnya `warning`, bukan `failed`.
- [x] Container yang sudah mati sebelum deployment, misalnya sisa `docker compose run`, diabaikan kecuali baru saja mati lagi.
- [x] Catat perubahan perilaku ini di CHANGELOG.

**Selesai jika:** image yang langsung crash menghasilkan deployment `failed` dengan nama container-nya di log, di node lokal maupun remote.

Konsekuensi: setiap deployment bertambah sekitar 10 detik (paling lama 20), dan deployment yang gagal di `verify` tidak bisa dipilih sebagai target rollback. Versi yang gagal tetap terpasang.

Batasan: crash setelah masa pantau tidak terdeteksi, dan server web yang keluar dengan kode 0 dianggap job yang selesai.

### Tahap 5 — Matrix multi-target (belum diputuskan)

Satu project memiliki beberapa target. Tiap target punya node, branch, dan env sendiri, dan satu deploy menghasilkan status per target.

Yang harus diputuskan sebelum dirancang:
- Kebutuhan utama: aplikasi yang sama di beberapa server, atau staging dan production?
- Deploy dijalankan serentak atau berurutan?
- Jika sebagian target gagal, apakah sisanya dilanjutkan, dihentikan, atau di-rollback?
- Bagaimana domain dibagi antar target?

Dampaknya besar: `node_id`, branch, dan env pindah dari project ke target, dan data yang ada harus dimigrasikan. Tabel `deployment_steps` tetap bisa dipakai.

## Risiko

| Risiko | Penanganan |
| --- | --- |
| Migrasi database tidak punya jalur turun | Migrasi hanya menambah tabel; backup sebelum update |
| Hanya ada satu koneksi SQLite | Ambil langkah dengan query kedua setelah `rows` deployment ditutup |
| `verify` menggagalkan project yang selama ini dianggap sukses | Dirilis terpisah di Tahap 4, dengan pesan yang menyebut container penyebabnya |

## Test

- **Tahap 1:** `TestBuildSteps`, `TestBuildStepWarnings`, `TestUploadSteps`, `TestPullSteps`, `TestDeploymentSucceedsWhenStepsCannotBeRecorded`, `TestDeploymentStepsRecoverAndCascade`.
- **Tahap 2–3:** `npm run check`, lalu dicoba di browser. Proyek ini belum punya test komponen UI.
- **Tahap 4:** `TestWatchContainers`, `TestDeploymentFailsWhenContainerCrashes` (remote), `TestVerifyWithDocker`. Test lain memperpendek masa pantau dengan `SetVerifyWindow`.
