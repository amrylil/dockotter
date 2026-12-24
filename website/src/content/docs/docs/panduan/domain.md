---
title: Domain aplikasi
description: Memasang domain dan HTTPS untuk aplikasi.
sidebar:
  order: 8
---

Semua contoh memakai aplikasi di port 3000. Ikuti salah satu.

## Nginx yang sudah ada di server

Buat `/etc/nginx/conf.d/toko.conf`:

```nginx
server {
    listen 80;
    server_name toko.domain-anda.com;

    location / {
        proxy_pass http://127.0.0.1:3000;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

```bash
sudo nginx -t && sudo systemctl reload nginx
sudo certbot --nginx -d toko.domain-anda.com
```

## Caddy atau Cloudflare Tunnel dari installer

Keduanya berjalan di dalam container, jadi `127.0.0.1:3000` tidak menunjuk ke aplikasi Anda. Hubungkan aplikasi ke jaringan panel di file Compose-nya, lalu deploy:

```yaml
services:
  app:
    # ...isi yang sudah ada
    networks:
      default:
      dockotter:
        aliases: [toko]          # harus unik di antara semua aplikasi

networks:
  dockotter:
    name: dockotter_default      # sesuai nama folder instalasi panel
    external: true
```

Alamat aplikasi menjadi `http://toko:3000`, dengan port di dalam container. Hubungkan hanya aplikasi yang Anda percaya, karena dari jaringan itu panel bisa dijangkau langsung.

* **Caddy:** tambahkan blok ini ke `~/dockotter/caddy/Caddyfile`, lalu jalankan `docker compose restart caddy` di folder panel:
  ```txt
  toko.domain-anda.com {
      reverse_proxy toko:3000
  }
  ```
  Jika installer dijalankan lagi, file ini bisa ditulis ulang. Versi Anda tersimpan sebagai `Caddyfile.bak`.
* **Cloudflare Tunnel:** isi **Domains & SSL → Provider settings** dengan API token, account ID, tunnel ID, dan zone ID. Token butuh izin *Cloudflare Tunnel: Edit* dan *DNS: Edit*. Setelah itu, pasang hostname dengan upstream `http://toko:3000`.

## Server lain dengan Cloudflare Tunnel

Setiap server butuh tunnel sendiri, dan semua tunnel harus berada di satu account Cloudflare.

1. Buat satu tunnel untuk server itu di dashboard Cloudflare Zero Trust.
2. Di server itu, simpan tokennya di file yang hanya bisa dibaca root, misalnya `/root/cloudflared.env` dengan isi `TUNNEL_TOKEN=<token dari dashboard>`. Lalu jalankan `cloudflared`:
   ```bash
   sudo chmod 600 /root/cloudflared.env
   sudo docker run -d --name cloudflared --restart unless-stopped --network host \
     --env-file /root/cloudflared.env cloudflare/cloudflared:latest tunnel --no-autoupdate run
   ```
3. Di panel, buka **Domains & SSL → Provider settings**, lalu isi API token, account ID, serta tunnel dan zona milik panel.
4. Di **Targets**, isi **Cloudflare tunnel ID** server itu, simpan, lalu klik **Test tunnel**.
5. Di **Domains & SSL**, pasang hostname dengan upstream `http://127.0.0.1:3000`, lalu pilih servernya di kolom **Tunnel**.

## Config yang ditulis panel

Panel juga bisa menulis file config Caddy dan Nginx, tetapi hanya di mesin panel dan butuh penyesuaian. Lihat [Domain & SSL](https://github.com/amrylil/dockotter/blob/main/docs/prd/features/domains-ssl.md#catatan-operasional).
