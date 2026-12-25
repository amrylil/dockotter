# PRD — Gambaran Umum Dockotter

## Masalah

Men-deploy beberapa aplikasi Docker Compose di server sendiri biasanya berarti SSH manual, script yang tersebar, dan Jenkins yang terlalu berat untuk VM kecil. Server di belakang NAT atau yang registry-nya diblokir membuatnya lebih sulit lagi.

## Solusi

Satu panel ringan yang dipasang di server Linux untuk mengelola project Compose: deploy, rollback, env var, log, domain, dan server tambahan, semuanya dari browser.

**Pengguna:** admin atau developer yang mengelola server sendiri. Saat ini semua user yang login punya akses penuh; kolom `role` ada di database tetapi belum dipakai untuk pembatasan.

## Prinsip

1. **Ringan.** Satu binary statis, SQLite, tanpa service tambahan. Target RAM idle sekitar 20–45 MB.
2. **Satu server dulu, siap banyak server.** Semua eksekusi lewat kontrak `Executor`, lokal maupun remote.
3. **Tahan kondisi jaringan.** Ada mode deploy untuk server tanpa akses registry, dan upload dipecah agar lolos batas 100 MB Cloudflare.
4. **Secret terenkripsi** di database dengan AES-256-GCM.

## Konsep inti

| Istilah | Arti |
| --- | --- |
| **Project** | Satu stack Compose: folder kerja, file compose, mode deploy, dan node tujuan |
| **Deploy mode** | `build` (git + build di server), `pull` (ambil image dari registry), `upload` (tarball `docker save`) |
| **Deployment** | Satu eksekusi deploy, dengan status, log, dan metadata untuk rollback |
| **Node** | Mesin tempat project berjalan. Node `1` selalu lokal; sisanya agent remote |
| **Domain** | Hostname yang diarahkan ke panel atau project lewat Cloudflare Tunnel, Caddy, atau Nginx |

## Alur bisnis utama

```text
Login → Buat project → Isi env var → Deploy → Pantau log → Pasang domain
                                       ▲          │
                         webhook push ─┘          └─ gagal/regresi → Rollback
```

1. Admin membuat project dan memilih mode deploy serta node.
2. Admin mengisi env var; nilainya disimpan terenkripsi.
3. Deploy dipicu manual, oleh webhook, atau oleh upload tarball. Job masuk antrean per target.
4. Runner menulis `.env`, menjalankan Compose, dan mengalirkan log ke browser.
5. Status project mengikuti container yang benar-benar berjalan.
6. Jika bermasalah, admin melakukan rollback ke deployment sukses sebelumnya.

## Fitur

| Fitur | Dokumen |
| --- | --- |
| Login dan session | [auth-session.md](features/auth-session.md) |
| Panel hanya lewat VPN, webhook dan agent lewat internet | [public-address.md](features/public-address.md) |
| Backup, restore, dan pindah server | [backup.md](features/backup.md) |
| Project, aksi stack, directory picker | [project-management.md](features/project-management.md) |
| Env var terenkripsi | [env-vault.md](features/env-vault.md) |
| Deploy target dan env per server | [targets.md](features/targets.md) |
| Registry image | [registries.md](features/registries.md) |
| Deploy dan rollback | [deployment.md](features/deployment.md) |
| Satu push ke banyak server | [releases.md](features/releases.md) |
| Migrasi database per server | [migrations.md](features/migrations.md) |
| Webhook GitHub dan GitLab | [webhooks.md](features/webhooks.md) |
| Streaming log | [log-streaming.md](features/log-streaming.md) |
| Multi-server dan metrik host | [multi-server-nodes.md](features/multi-server-nodes.md) |
| Domain dan SSL | [domains-ssl.md](features/domains-ssl.md) |

## Di luar cakupan saat ini

Pembatasan berdasarkan role, manajemen user dari UI, notifikasi, backup terjadwal, dan orkestrator selain Docker Compose.

## Riwayat versi

| Versi | Isi |
| --- | --- |
| v0.1.0 – v0.5.0 | Fondasi, auth, project, Docker, runner, log SSE |
| v1.0.0 | Web UI dan paket single-binary |
| v2.0.0 | Mode agent multi-server |
| v2.1.0 | Domain dan SSL otomatis, UI pindah ke Svelte 5 |
| v2.2.0 | Rebrand ke Dockotter, directory picker |
| v2.3.0-rc1 | Satu push ke banyak server, registry, migrasi database, tunnel per server, image Docker Hub |
| v2.3.0-rc2 | Installer dengan pilihan akses, deploy dari workflow CI, perbaikan rollback mode `pull` |
| v2.3.0 | Rilis stabil dari kedua pra-rilis di atas, ditambah UI Flowbite, bahasa Indonesia dan Inggris, daftar container aktif, halaman login baru |
| v2.3.1-rc1 | Backend dirapikan per fitur, error internal tercatat di log |
| v2.3.1 | Rilis stabil dari v2.3.1-rc1, tanpa perubahan kode |
| v2.3.2 | Ganti password di halaman Akun, `panel reset-password`, logo baru |
| v2.4.0 | Verifikasi dua langkah (2FA), agent wajib HTTPS |
| v2.5.0 | Panel tertutup dari internet dengan `PANEL_PUBLIC_URL`, panduan Tailscale |
| v2.6.0 | File Compose dari repo Git dikirim ke semua server |
| v2.7.0 | Backup dan restore panel dengan satu file, juga untuk pindah server |
| v2.8.0 | Folder aplikasi yang berbeda per server |
