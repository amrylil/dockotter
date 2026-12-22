# Domain & SSL

**Tujuan:** memasang hostname ke panel atau project tanpa mengedit config proxy secara manual.
**Kode:** `internal/domains/`, `internal/api/domains.go`, `internal/db/domains.go`, `web/src/pages/Domains.svelte`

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

## Perilaku

- `project_id: null` berarti domain untuk panel sendiri.
- Domain disimpan dulu, lalu disinkronkan. Jika sinkronisasi gagal, API tetap **sukses (201/200)** dengan field `sync_error`, dan status domain menjadi `error`. Client harus memeriksa field ini.
- Aturan tunnel lain dan catch-all dipertahankan saat menambah atau menghapus hostname.
- File proxy ditulis atomik. Jika perintah reload gagal, isi file sebelumnya dikembalikan.
- Jika hostname atau provider berubah, aturan lama dihapus.
- Hapus domain gagal dengan 502 jika provider menolak. `?force=true` hanya menghapus data lokal.
- Menghapus project ikut membersihkan aturan domainnya; kegagalan pembersihan diabaikan.
- Config provider dienkripsi utuh. Token Cloudflare hanya terlihat sebagai `has_api_token`.

## Catatan operasional

- `reload_cmd` dijalankan dengan `sh -c` di lingkungan panel. Admin panel praktis punya akses shell di sana.
- Image Docker panel **tidak berisi** `nginx` maupun `caddy`. Jika panel berjalan di container, mount `sites_dir` ke proxy dan pakai perintah seperti `docker exec <proxy> nginx -s reload`.
- `target_url` dilihat dari sisi proxy. Untuk sidecar `cloudflared` di Compose panel, alamat panel adalah `http://panel:8080`, bukan `127.0.0.1`.

## Batasan

- `admin_url` pada Caddy disimpan tetapi belum dipakai.
- `tls_mode: custom` pada Caddy diperlakukan sama dengan `auto`.
- Dua sinkronisasi Cloudflare bersamaan bisa saling menimpa, karena config tunnel dibaca lalu ditulis ulang utuh tanpa penguncian.

## Kriteria penerimaan

- Hostname atau URL dengan spasi, `;`, `{`, `}`, atau baris baru ditolak.
- Token API tidak pernah muncul di response.
- Reload yang gagal tidak meninggalkan config rusak di disk.

**Test:** `TestDomainsProvidersCRUDAndPreview`, `TestCloudflareClientLifecycle`, `TestProxyRenderAndAtomicRollback`, `TestValidators`
