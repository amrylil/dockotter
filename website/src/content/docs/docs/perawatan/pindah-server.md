---
title: Pindah ke server lain
description: Memindahkan panel ke server baru tanpa menyalin .env.
sidebar:
  order: 3
---

1. Di server lama, [unduh backup dari panel](/docs/perawatan/backup/#dari-panel). Lalu matikan panelnya, supaya tidak ada dua panel yang men-deploy:
   ```bash
   cd ~/dockotter && docker compose down
   ```
2. Di server baru, [pasang panel](/docs/mulai/instalasi/#cara-cepat) seperti biasa. Pakai domain dan cara akses yang sama, termasuk token Cloudflare Tunnel jika ada.
3. Jika di `.env` lama ada pengaturan tambahan, misalnya `PANEL_PUBLIC_URL`, salin barisnya ke `.env` baru, lalu jalankan `docker compose up -d`. **Jangan** salin `PANEL_MASTER_KEY`.
4. Buka panel baru, misalnya [lewat SSH](/docs/mulai/membuka-panel/#lewat-ssh), dan masuk dengan password dari installer. [Pulihkan backup](/docs/perawatan/backup/#restore-panel) di sana.
5. Arahkan DNS ke server baru. Dengan token tunnel yang sama, langkah ini tidak perlu.
6. Periksa menu **Cluster nodes**. Jika domain panel tetap sama, semua agent tersambung kembali sendiri.

Yang tidak ikut pindah:
* **Aplikasi di node `local`.** Salin `/var/www` dan databasenya sendiri, lalu deploy ulang.
* **Config domain Caddy dan Nginx.** Atur lagi foldernya di server baru, lalu klik **Re-sync** pada setiap domain di menu **Domains & SSL**.
* **Isi log deploy lama.** Riwayatnya tetap ada.

Setelah semuanya jalan, folder `~/dockotter` di server lama boleh dihapus.

<details>
<summary>Pindah dari v2.6.0 atau lebih lama, tanpa menu Backup</summary>

1. Pasang Docker di server baru.
2. Di server lama, matikan panel dan bungkus seluruh foldernya. File ini berisi `.env`, jadi perlakukan sebagai rahasia:
   ```bash
   cd ~/dockotter && docker compose down
   cd ~ && sudo sh -c 'umask 077; tar czf dockotter-pindah.tar.gz dockotter' && sudo chown $USER dockotter-pindah.tar.gz
   ```
3. Salin file itu ke home di server baru dengan `scp`, lalu jalankan di sana:
   ```bash
   cd ~ && sudo tar xzf dockotter-pindah.tar.gz
   sudo chown $USER dockotter dockotter/.env
   cd dockotter && docker compose up -d
   ```
4. Arahkan DNS ke server baru. Dengan Cloudflare Tunnel, langkah ini tidak perlu.
5. Setelah semuanya jalan, hapus `dockotter-pindah.tar.gz` di kedua server.

</details>
