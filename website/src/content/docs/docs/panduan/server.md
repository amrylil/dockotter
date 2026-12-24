---
title: Menghubungkan server
description: Menambahkan server lain ke panel lewat agent, dan memperbarui agent.
sidebar:
  order: 1
---

Server tempat panel terpasang sudah tersedia sebagai node `local`. Server lain menjalankan agent, yang menghubungi panel lewat koneksi keluar. Server itu tidak perlu membuka port, dan panel tidak menyimpan kunci SSH-nya.

**Yang dibutuhkan:** panel yang bisa dibuka lewat HTTPS, dan Docker di server tujuan.

1. Buka panel lewat alamat HTTPS-nya, karena alamat itu ikut tertulis di perintah agent. Kalau panel dibuka lewat `localhost`, ganti alamat setelah `--server=` dengan alamat HTTPS panel.
2. Di **Cluster nodes**, isi nama di **Register worker node**, lalu salin **Worker run command**. Token hanya tampil sekali.
3. Masuk ke server tujuan lewat SSH, lalu tempel perintah itu. Bentuknya:
   ```bash
   docker run -d --name dockpilot-agent --restart unless-stopped \
     -v /var/run/docker.sock:/var/run/docker.sock \
     -v /var/www:/var/www \
     ulilamry/dockotter:vX.Y.Z agent --server=https://panel.domain-anda.com --token=AGENT_TOKEN --name=server-a
   ```
4. Status node di panel harus menjadi online. Jika tidak, lihat [Agent offline](/docs/referensi/pemecahan-masalah/#agent-offline).

Agent menolak alamat `http://`, kecuali untuk panel di mesin yang sama. Token, nilai env, dan login registry lewat koneksi ini.

## Memperbarui agent atau mengganti token

Lakukan ini setelah memperbarui panel, saat token bocor, atau saat alamat panel berubah. Aplikasi di server itu tidak ikut berhenti.

1. Pastikan tidak ada deploy atau migrasi yang sedang berjalan di server itu.
2. Di **Cluster nodes**, klik **Rotate token**, lalu salin perintah yang baru. Versi image-nya sudah sama dengan versi panel. Agent lama langsung terputus.
3. Di server tujuan, hapus agent lama, lalu tempel perintah baru:
   ```bash
   docker rm -f dockpilot-agent
   ```
