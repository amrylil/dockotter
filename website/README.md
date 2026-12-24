# Website Dockotter

Landing page (`/`) dan docs (`/docs/`), dibuat dengan [Astro](https://astro.build) dan [Starlight](https://starlight.astro.build). Website ini berdiri sendiri: tidak masuk ke binary maupun image Docker, jadi tidak ikut terpasang di server pengguna.

## Menjalankan

Butuh Node.js 22.23.4 atau lebih baru.

```bash
cd website
npm install
npm run dev       # http://localhost:4321
npm run build     # periksa tipe, lalu build ke dist/
npm run preview   # lihat hasil build; pencarian hanya jalan di sini, tidak di dev
```

## Mengubah isi

| Yang diubah | Letaknya |
| --- | --- |
| Halaman docs | `src/content/docs/docs/<bagian>/<halaman>.md` |
| Urutan di sidebar | `sidebar.order` di awal setiap halaman; urutan bagian di `astro.config.mjs` |
| Landing | `src/pages/index.astro` dan `src/components/` |
| Warna dan font | `src/styles/` |
| Terjemahan tampilan docs | `src/content/i18n/id.json` |

File baru di folder bagian yang sudah ada otomatis muncul di sidebar.

## Deploy ke Cloudflare Workers

Di dashboard Cloudflare, buka **Workers & Pages → Create application**, hubungkan repo ini, lalu isi:

| Pengaturan | Nilai |
| --- | --- |
| Nama project | `dockotter`, harus sama dengan `name` di `wrangler.jsonc` |
| Production branch | `main` |
| Root directory | `website` |
| Build command | `npm run build` |
| Deploy command | `npx wrangler deploy` |
| Build watch paths | `website/*` |
| Build variable `SITE_URL` | Alamat website, misalnya `https://dockotter.example.com` |

`SITE_URL` dipakai untuk sitemap, link kanonis, dan gambar pratinjau saat link dibagikan. Tanpa itu website tetap jalan, tetapi ketiganya tidak dibuat.
