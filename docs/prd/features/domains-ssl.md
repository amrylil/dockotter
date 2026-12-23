# Domain & SSL

**Tujuan:** memasang hostname ke panel atau project tanpa mengedit config proxy secara manual.
**Kode:** `internal/modules/domains/` (API dan alur), `internal/domains/` (provider; tunnel per target ada di `cloudflare.go`), `internal/db/domains.go`, `web/src/pages/Domains.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| GET | `/api/domains/providers` | Ringkasan provider tanpa token |
| PUT | `/api/domains/providers/{provider}` | Simpan config provider |
| POST | `/api/domains/providers/{provider}/test` | Tes koneksi atau izin tulis |
| GET, POST | `/api/domains` | Daftar (filter `project_id`), pasang domain |
| PUT, DELETE | `/api/domains/{id}` | Ubah, hapus (`?force=true`) |
| POST | `/api/domains/{id}/sync` | Terapkan ulang |
| GET | `/api/domains/{id}/preview` | Pratinjau config tanpa menerapkan |

## Provider

| Provider | Yang dilakukan | TLS |
| --- | --- | --- |
| `cloudflare` | Menambah aturan ingress tunnel dan record CNAME ter-proxy | Dikelola Cloudflare |
| `caddy` | Menulis `<hostname>.caddy` ke `sites_dir` | Otomatis oleh Caddy; `off` memakai `http://` |
| `nginx` | Menulis `<hostname>.conf` ke `sites_dir` | `custom` memakai sertifikat default provider; `auto` dan `off` hanya port 80 |

`sites_dir` default: `<PANEL_DATA_DIR>/proxy/<provider>`.

Setiap provider mengimplementasikan interface `Provider` di `internal/domains/provider.go`. Caddy dan Nginx memakai implementasi yang sama (`proxy.go`) dan hanya berbeda di isi file config. Untuk menambah provider: buat implementasinya, daftarkan di `NewManager` dan `GetProvidersSummary`, tambahkan namanya di `ValidProvider` dan pesan error `cleanProvider`, buat migrasi untuk `CHECK(provider IN ...)` di tabel domain, lalu lengkapi UI.

## Perilaku

- `project_id: null` berarti domain untuk panel sendiri.
- `target_id` memilih tunnel yang melayani domain dan hanya berlaku untuk `cloudflare`. `0` memakai tunnel milik panel. Lihat [Tunnel per target](#tunnel-per-target).
- Domain disimpan dulu, lalu disinkronkan. Jika sinkronisasi gagal, API tetap **sukses (201/200)** dengan field `sync_error`, dan status domain menjadi `error`. Client harus memeriksa field ini.
- Aturan tunnel lain dan catch-all dipertahankan saat menambah atau menghapus hostname.
- File proxy ditulis atomik. Jika perintah reload gagal, isi file sebelumnya dikembalikan.
- Jika hostname atau provider berubah, aturan lama dihapus.
- Hapus domain gagal dengan 502 jika provider menolak. `?force=true` hanya menghapus data lokal.
- Menghapus project ikut membersihkan aturan domainnya; kegagalan pembersihan diabaikan.
- Config provider dienkripsi utuh. Token Cloudflare hanya terlihat sebagai `has_api_token`.

## Tunnel per target

Cloudflare bisa meneruskan permintaan ke server mana pun yang terhubung ke sebuah tunnel. Karena itu setiap server memakai tunnel sendiri, dan `cloudflared` berjalan di server itu.

| Target domain | Tunnel | Zona DNS |
| --- | --- | --- |
| Tidak dipilih (`target_id: 0`) | Milik panel, dari Provider settings | Milik panel |
| Target dengan `tunnel_id` | Milik target | `zone_id` target, atau zona panel jika kosong |
| Target tanpa `tunnel_id` di server panel | Milik panel | `zone_id` target, atau zona panel jika kosong |
| Target tanpa `tunnel_id` di server lain | Ditolak: sinkronisasi gagal dengan pesan untuk mengisi tunnel ID | |

- Tunnel yang sudah dipakai server lain ditolak dengan 409, baik saat menyimpan target maupun tunnel milik panel. Target dari project lain **di server yang sama** boleh memakai tunnel yang sama.
- Panel mencatat tunnel dan zona tempat domain terakhir dipasang. Jika `tunnel_id`, `zone_id`, atau server target berubah, domainnya menjadi `pending` sampai di-**Re-sync**. Re-sync memasang di tempat baru dulu, lalu membersihkan tempat lama.
- Jika pembersihan gagal, domain sudah berjalan di tempat baru tetapi berstatus `error`. Re-sync berikutnya mencoba membersihkan lagi.
- `tunnel_id` dikosongkan saat target pindah server, karena tunnel lama tetap di server sebelumnya.
- Target yang masih punya domain tidak bisa dihapus.
- **Test tunnel** (`POST /api/targets/{id}/tunnel/test`) memeriksa bahwa `cloudflared` sudah terhubung ke tunnel dan zona DNS bisa dibaca. Tes ini tidak bisa memastikan `cloudflared` berjalan di server yang benar.
- Record DNS yang tidak menunjuk ke tunnel domain tidak dihapus jika domain itu belum pernah berhasil dipasang.

### Menyiapkan satu server

1. Buat tunnel di dashboard Cloudflare Zero Trust, satu untuk setiap server. Tunnel harus dikelola dari dashboard (*remotely-managed*), bukan lewat file config lokal.
2. Jalankan `cloudflared` di server itu dengan token tunnel. Simpan token di file yang hanya bisa dibaca pemiliknya, supaya tidak tercatat di riwayat shell:

   ```bash
   # isi file: TUNNEL_TOKEN=<token dari dashboard>
   docker run -d --name cloudflared --restart unless-stopped --network host \
     --env-file /root/cloudflared.env cloudflare/cloudflared:latest tunnel --no-autoupdate run
   ```

3. Isi **Cloudflare tunnel ID** di halaman Targets, simpan, lalu klik **Test tunnel**.
4. Pasang domain di halaman Domains, lalu pilih target itu di kolom **Tunnel**.

Panel memakai satu API token dan satu account untuk semua tunnel. Token itu perlu izin mengubah tunnel di account tersebut dan DNS di setiap zona yang dipakai. Pemda dengan account Cloudflare terpisah belum didukung.

## Catatan operasional

- `reload_cmd` dijalankan dengan `sh -c` di lingkungan panel. Admin panel praktis punya akses shell di sana.
- Image Docker panel **tidak berisi** `nginx` maupun `caddy`. Jika panel berjalan di container, mount `sites_dir` ke proxy dan pakai perintah seperti `docker exec <proxy> nginx -s reload`.
- `target_url` dilihat dari sisi proxy. Dengan `cloudflared` memakai `--network host`, `http://127.0.0.1:3000` adalah port 3000 di server target. Untuk sidecar `cloudflared` di Compose panel, alamat panel adalah `http://panel:8080`, bukan `127.0.0.1`.

## Batasan

- `admin_url` pada Caddy disimpan tetapi belum dipakai.
- `tls_mode: custom` pada Caddy diperlakukan sama dengan `auto`.
- Config tunnel dibaca lalu ditulis ulang utuh. Sinkronisasi dari panel sudah bergiliran, tetapi perubahan dari dashboard Cloudflare pada saat yang sama masih bisa tertimpa.
- Tunnel dan zona per target hanya diterapkan dari panel. Panel tidak memasang atau menjalankan `cloudflared`.

## Kriteria penerimaan

- Hostname atau URL dengan spasi, `;`, `{`, `}`, atau baris baru ditolak.
- Token API tidak pernah muncul di response.
- Reload yang gagal tidak meninggalkan config rusak di disk.
- Domain sebuah target hanya ada di tunnel dan zona target itu, juga setelah tunnel, zona, atau targetnya diganti.

**Test:** `TestDomainsProvidersCRUDAndPreview`, `TestCloudflareClientLifecycle`, `TestProxyRenderAndAtomicRollback`, `TestValidators`, `TestDomainsUseTheTunnelOfTheirTarget`, `TestTunnelBelongsToOneServer`, `TestTargetTunnelCheck`, `TestEarlierDomainMovesFromThePanelTunnel`, `TestDeleteAfterUnfinishedMove`, `TestFailedDomainLeavesForeignRecordAlone`, `TestParallelSyncsKeepEveryRule`
