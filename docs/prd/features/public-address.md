# Alamat Publik

**Tujuan:** halaman panel hanya bisa dibuka lewat jaringan privat (Tailscale, VPN lain, atau SSH), sementara webhook dan agent tetap bisa masuk dari internet.
**Kode:** `internal/api/public.go`, `internal/api/routes.go`, `parsePublicURL` di `internal/config/config.go`, `web/src/pages/Settings.svelte`, `web/src/pages/Nodes.svelte`
**Panduan pengguna:** [README](../../../README.md#panel-hanya-lewat-vpn-tailscale)

## Perilaku

- Diatur lewat env `PANEL_PUBLIC_URL`, misalnya `https://hook.example.com`. Kosong berarti semua alamat melayani semuanya, seperti sebelumnya.
- Request ke host itu masuk ke router terpisah yang hanya berisi `GET /ws/agent` dan `POST /api/webhooks/*`. Selain itu 404 dengan `only webhooks and agents are served at this address`, termasuk login, `/api/health`, dan request dengan session yang valid.
- Di alamat lain, semuanya tetap tersedia, termasuk webhook dan agent.
- Host dibandingkan tanpa port, tanpa beda huruf besar, dan tanpa titik di akhir. `X-Forwarded-Host` ikut diperiksa untuk proxy yang mengganti `Host`; header ini hanya bisa mempersempit akses, jadi aman walau dipalsukan.
- Nilainya harus `https://` tanpa path, dan bukan `localhost`, supaya jalan cadangan lewat SSH tidak ikut tertutup. Nilai yang salah membuat panel tidak mau jalan.
- URL webhook di pengaturan project dan `--server` di perintah agent memakai alamat ini. UI membacanya dari `GET /api/settings`.

## Batasan

- Hanya satu alamat yang dibatasi. Domain lain yang mengarah ke panel tetap membuka semuanya.
- Proxy yang mengganti `Host` tanpa mengirim `X-Forwarded-Host` melewati pembatasan ini. Karena itu panduan meminta pemeriksaan dengan `curl` dari internet.
- `docker-compose.yml` dari v2.4.0 atau lebih lama tidak meneruskan env ini, dan installer tidak mengganti file yang sudah ada.

## Kriteria penerimaan

- Di alamat publik, halaman login, API, dan aset UI tidak bisa dibuka dengan ejaan host atau path apa pun.
- Webhook dan agent bekerja di alamat publik dan tetap diverifikasi.

**Test:** `TestPublicURLServesOnlyWebhooksAndAgents`, `TestParsePublicURL`
