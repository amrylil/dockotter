# Pipeline & Matrix Deployment

> **Status:** Semua tahap (1–4 dan 5a–5d) selesai, masuk v2.3.0-rc1.

**Kode:** `internal/runner/steps.go`, `verify.go`, `internal/db/deployment_steps.go`, `web/src/lib/steps.ts`, `web/src/components/DeploymentPipeline.svelte`, `DeploymentMatrix.svelte`

**Tujuan:** memperlihatkan langkah mana yang sedang berjalan, gagal, atau melambat tanpa membaca log.

## Cakupan

| Termasuk | Tidak termasuk |
| --- | --- |
| Status per langkah pada setiap deployment | Status GitHub Actions atau CI lain |
| Pipeline live di halaman log | Pipeline yang disusun sendiri oleh pengguna |
| Matrix riwayat (deployment × langkah) | Mengulang dari langkah yang gagal |
| Pemeriksaan container setelah `up` | Pemeriksaan HTTP ke aplikasi |

Deploy ke beberapa target ada di [Tahap 5](#tahap-5--matrix-multi-target).

## Langkah per mode

| Mode | Urutan langkah |
| --- | --- |
| `build` tanpa registry | `git_sync` → `env` → `build` → `snapshot` → `up` → `verify` |
| `build` dengan registry, di panel | `registry_login` → `git_sync` → `build` → `push` |
| `build` dengan registry, per target (juga rollback-nya) | `registry_login` → `env` → `pull` → `up` → `verify` |
| `pull` (deploy dan rollback) | `registry_login` → `env` → `pull` → `up` → `verify` |
| `upload` | `load` → `snapshot` → `env` → `up` → `verify` |
| Rollback dari snapshot | `restore_image` → `env` → `up` → `verify` |
| Rollback `build` dari commit | `git_checkout` → `env` → `build` → `up` → `verify` |
| Migrasi atas permintaan | `env` → `migrate`; tanpa registry hanya `migrate` |

Pada target dengan [migrasi otomatis](migrations.md), setiap deploy (bukan rollback) punya langkah `migrate` tepat sebelum `up`.

- Daftar langkah dicatat sebagai `pending` saat job mulai, supaya pipeline langsung tampil utuh. Rollback `build` mulai dengan daftar snapshot, lalu daftarnya diganti dengan jalur commit jika snapshot tidak bisa dipakai.
- Status langkah: `pending`, `running`, `success`, `warning`, `failed`, `skipped`.
- Setelah satu langkah gagal, sisanya menjadi `skipped`.
- `snapshot` pada mode `build` menghasilkan `warning` jika gagal, karena rollback masih bisa lewat commit. `git_sync` menghasilkan `warning` jika worker membangun folder tanpa repo git.
- Deployment yang ditolak sebelum langkah pertama, misalnya target rollback tidak valid, tidak punya langkah.
- `registry_login` menjadi `skipped` jika tidak ada login yang bisa dipakai node itu, dan `warning` jika login milik project ditolak di worker.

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

- [x] Komponen `DeploymentMatrix.svelte` di halaman project: baris berisi deployment, kolom berisi langkah, sel berisi status dan durasi. Sejak 5b-2, baris dikelompokkan per rilis.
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

### Tahap 5 — Matrix multi-target

**Kebutuhan:** satu aplikasi dipakai beberapa pemda, masing-masing dengan server sendiri. Push ke `main` di-deploy paralel ke semua server pemda. Push ke `staging` hanya di-deploy ke server kami.

```text
push staging ─► panel: build ─► target staging (server panel)
push main ────► panel: build sekali ─► registry ────┬─► target pemda A
                                                    ├─► target pemda B
                                                    └─► target pemda ...
```

**Istilah:** *target* adalah satu tempat deploy (node, branch, folder, env). *Rilis* adalah satu push atau satu klik deploy yang menghasilkan satu deployment per target.

#### Keputusan

| Topik | Keputusan |
| --- | --- |
| Build | Sekali per rilis, di node panel. Server pemda tidak menerima source code |
| Nama image | Satu nama untuk semua target; versi dibedakan dengan tag commit, misalnya `app:a1b2c3d4`. Perbedaan antar pemda lewat env, bukan image; tidak ada nilai per pemda yang ditanam saat build |
| Pengiriman | Panel push ke registry privat, lalu tiap target pull. Hanya layer yang berubah yang ditransfer; image terbesar saat ini sekitar 1,5 GB |
| Pilihan registry | Bebas, tidak dikunci ke satu penyedia. Registry disimpan sekali di panel (alamat, user, token push, token pull) dan tiap project memilih salah satu. Form menyediakan isian awal untuk GHCR dan Docker Hub, plus **Custom** untuk registry lain yang memakai HTTPS |
| File Compose | Disiapkan manual di tiap server. File memakai `image:` tetap, dan panel mengarahkan tag itu ke versi yang di-deploy |
| Env | Nilai bersama di project, bisa ditimpa per target |
| Urutan | Paralel. Kegagalan satu target tidak menghentikan target lain |
| Target offline | Ditandai gagal. Diulang manual, hanya untuk target yang gagal |
| Rollback | Per target atau semua target dalam satu rilis |
| Migrasi database | Perintah opsional per project; tiap target memilih `off`, `manual`, atau `auto` |
| Domain | Manual, kecuali Cloudflare Tunnel |

#### Migrasi database

- Dijalankan dengan image baru **sebelum** `up`, sebagai container sekali jalan (`docker compose run --rm`). Jika gagal, versi lama tetap berjalan.
- `manual`: deployment tidak menjalankan migrasi; admin menekan tombol **Run migration** pada target.
- Rollback aplikasi tidak mengembalikan database. Migrasi harus tetap cocok dengan versi sebelumnya, dan backup menjadi tanggung jawab admin target.

#### Cloudflare Tunnel

Satu tunnel tidak boleh dipakai bersama oleh beberapa server, karena Cloudflare bisa meneruskan permintaan ke server mana pun yang terhubung ke tunnel itu. Jadi `tunnel_id` dan `zone_id` diatur per target, dan `cloudflared` berjalan di tiap server.

#### Tahapan

- [x] **5a — Target.** Tabel target dan rilis, env per target, dan halaman pengaturannya. Project lama menjadi satu project dengan satu target, dengan nama Compose, folder, dan webhook yang tetap sama. Perilakunya ada di [Deploy target](targets.md).
- [x] **5b-1 — Registry.** Halaman registry dengan tombol tes login, pilihan registry di project, dan login registry di worker. Perilakunya ada di [Registry](registries.md).
- [x] **5b-2 — Build sekali, kirim ke semua.** Pemilihan target dari branch pada webhook, push ke registry, pull paralel, matrix target × langkah, dan tombol ulangi yang gagal. Perilakunya ada di [Rilis ke banyak target](releases.md).
- [x] **5c — Migrasi database.** Perintah per project, mode per target, dan RPC agent untuk menjalankannya. Perilakunya ada di [Migrasi database](migrations.md).
- [x] **5d — Tunnel per target.** Perilakunya ada di [Domain & SSL](domains-ssl.md#tunnel-per-target).

**Selesai jika:** satu push ke `main` memperbarui semua target yang online dengan image yang identik, target yang offline terlihat gagal dan bisa diulang sendiri, dan push ke `staging` tidak pernah menyentuh target `main`.

#### Batasan

- Server pemda harus bisa mengakses registry. Token yang dipakai di sana cukup izin baca.
- Arsitektur CPU semua server harus sama dengan server panel.
- Nilai yang ditanam saat build, misalnya `VITE_*`, sama untuk semua target.
- Perubahan file Compose harus disalin manual ke tiap server.
- Versi pertama hanya mengirim satu image per project (`image_ref`).

## Risiko

| Risiko | Penanganan |
| --- | --- |
| Migrasi database tidak punya jalur turun | Migrasi hanya menambah tabel; backup sebelum update |
| Hanya ada satu koneksi SQLite | Ambil langkah dengan query kedua setelah `rows` deployment ditutup |
| `verify` menggagalkan project yang selama ini dianggap sukses | Dirilis terpisah di Tahap 4, dengan pesan yang menyebut container penyebabnya |

## Test

- **Tahap 1:** `TestBuildSteps`, `TestBuildStepWarnings`, `TestUploadSteps`, `TestPullSteps`, `TestDeploymentSucceedsWhenStepsCannotBeRecorded`, `TestDeploymentStepsRecoverAndCascade`.
- **Tahap 2–3:** `npm run check`, lalu dicoba di browser. Proyek ini belum punya test komponen UI.
- **Tahap 5a dan 5b-1:** lihat [Deploy target](targets.md) dan [Registry](registries.md).
- **Tahap 5b-2:** lihat [Rilis ke banyak target](releases.md).
- **Tahap 5c:** lihat [Migrasi database](migrations.md).
- **Tahap 5d:** lihat [Domain & SSL](domains-ssl.md#tunnel-per-target).
- **Tahap 4:** `TestWatchContainers`, `TestDeploymentFailsWhenContainerCrashes` (remote), `TestVerifyWithDocker`. Test lain memperpendek masa pantau dengan `SetVerifyWindow`.
