---
title: Pemecahan masalah
description: Gejala umum, penyebab, dan solusinya.
sidebar:
  order: 2
---

Mulai dari log. Panel: `docker compose logs --tail 100 panel` di folder instalasi. Deploy: klik **Log** pada baris yang gagal.

## Tidak bisa login

| Gejala | Penyebab dan solusi |
| --- | --- |
| Password benar, tetapi kembali ke halaman login | `PANEL_COOKIE_SECURE=true` sedangkan panel dibuka lewat `http://`. Buka lewat HTTPS |
| Lewat SSH (`localhost`) gagal, lewat domain bisa | Sebagian browser, seperti Safari, menolak cookie aman di `http://localhost`. Pakai Chrome atau Firefox |
| Kode 2FA selalu ditolak | Jam server atau ponsel tidak tepat. Periksa dengan `timedatectl` |
| Terlalu banyak percobaan | Tunggu 1 menit untuk password, atau 15 menit untuk kode 2FA |
| `only webhooks and agents are served at this address` | Itu alamat `PANEL_PUBLIC_URL`. Buka panel lewat VPN atau [SSH](/docs/mulai/membuka-panel/#lewat-ssh) |
| Diminta login Cloudflare, padahal ingin memasang webhook atau agent | Jalur publiknya belum dibuka di [Cloudflare Access](/docs/keamanan/cloudflare-access/) |
| Lupa password | [Reset lewat server](/docs/keamanan/akun/#lupa-password) |

## Agent offline

Jalankan `docker logs --tail 50 dockpilot-agent` di server itu:

| Isi log | Solusi |
| --- | --- |
| `the panel address must start with https://` | Ganti alamat di `--server` dengan alamat HTTPS panel |
| `HTTP 401` | Token salah atau sudah diganti. [Pasang ulang agent](/docs/panduan/server/#memperbarui-agent-atau-mengganti-token) |
| `HTTP 426 version mismatch` | Versi agent terlalu jauh dari panel. Pasang ulang agent |
| `HTTP 302` atau `403`, dengan Cloudflare Access aktif | `/ws/agent` belum dibuka di [Public path overrides](/docs/keamanan/cloudflare-access/#2-buka-jalur-webhook-dan-agent) |
| `HTTP 400`, `502`, atau `504` | Reverse proxy belum meneruskan WebSocket, atau panel mati |
| `no such host`, `timeout`, `certificate` | DNS, koneksi keluar, atau sertifikat panel bermasalah |

## Push tidak men-deploy

Buka riwayat pengiriman webhook di GitHub (**Recent Deliveries**) atau GitLab, lalu lihat jawaban panel:

| Jawaban | Artinya |
| --- | --- |
| `202` | Diterima. Lihat **Deployment history** |
| `branch mismatch` | Tidak ada target yang mengikuti branch itu |
| `401` | Secret di repo berbeda dari yang ada di Dockotter |
| `404` | Slug project di URL salah |
| `400` | Project memakai mode `upload`, atau isi webhook tidak valid. Pastikan content type-nya `application/json` |
| Tidak ada jawaban | Panel tidak bisa dijangkau dari internet |

## Deploy gagal

| Langkah atau pesan | Solusi |
| --- | --- |
| `git clone`: folder tidak kosong | Pakai folder yang baru atau kosong |
| `git clone` atau `git fetch`: login gagal | Token Git salah, kedaluwarsa, atau tidak punya akses ke repo itu |
| `git pull` gagal | Ada file yang diubah langsung di server. Kembalikan, lalu ubah lewat repo |
| `work_dir ... does not exist` atau `compose file ... not found` | Buat folder dan file Compose di server tujuan, bukan di server panel |
| `denied` atau `unauthorized` saat pull | Klik **Test login** dari node itu dan periksa pull login |
| Gagal karena tag tidak dipakai | Tulis `${IMAGE_TAG:-latest}` pada `image:` di file Compose |
| Container langsung mati | Lihat **Container logs**. Biasanya ada env yang kurang atau database belum siap |
| Meminta agent diperbarui | [Perbarui agent](/docs/panduan/server/#memperbarui-agent-atau-mengganti-token) |

## Masalah lain

| Gejala | Solusi |
| --- | --- |
| Sudah update, tetapi versinya tetap | `PANEL_VERSION` di `.env` mengunci versi. Ubah atau hapus baris itu |
| Env baru tidak terpakai | Klik **Deploy now**, bukan restart |
| `PANEL_PUBLIC_URL` tidak berpengaruh | `docker-compose.yml` masih versi lama. Lihat [langkah 6](/docs/keamanan/tailscale/) |
| Domain menampilkan 502 | Aplikasi mati, port salah, atau proxy di dalam container memakai `127.0.0.1`. Lihat [Domain aplikasi](/docs/panduan/domain/) |
| Disk penuh | [Bersihkan image lama](/docs/panduan/log-dan-rollback/#membersihkan-image-lama) |

Belum ketemu? Buat [issue di GitHub](https://github.com/amrylil/dockotter/issues) dengan versi panel dan potongan log. Hapus dulu token, password, dan domain yang rahasia.
