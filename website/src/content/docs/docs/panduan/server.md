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

## Folder aplikasi yang berbeda per server

:::note
Perlu panel `v2.8.0` atau lebih baru.
:::

Bawaannya, semua aplikasi harus berada di bawah `/var/www`. Untuk server yang memakai folder lain, misalnya `/www/wwwroot` pada aaPanel, atur di **Cluster nodes**:

* **Server baru:** isi **App folder** saat mendaftarkannya.
* **Server yang sudah terdaftar:** klik **Change folder**. Agent terputus dan mendapat token baru, jadi hapus agent lama dengan `docker rm -f dockpilot-agent`, lalu tempel perintah yang tampil. Aplikasi tetap berjalan.

Setiap server punya satu folder, dan agent hanya mendapat akses tulis ke folder itu. Folder tidak bisa diganti selama masih ada project di luar folder yang baru. Untuk server panel sendiri, folder diatur lewat `PANEL_ALLOWED_BASE_DIR`.

## Memperbarui agent atau mengganti token

Lakukan ini setelah memperbarui panel, saat token bocor, atau saat alamat panel berubah. Aplikasi di server itu tidak ikut berhenti.

1. Pastikan tidak ada deploy atau migrasi yang sedang berjalan di server itu.
2. Di **Cluster nodes**, klik **Rotate token**, lalu salin perintah yang baru. Versi image-nya sudah sama dengan versi panel. Agent lama langsung terputus.
3. Di server tujuan, hapus agent lama, lalu tempel perintah baru:
   ```bash
   docker rm -f dockpilot-agent
   ```
