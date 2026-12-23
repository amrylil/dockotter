# Auth & Session

**Tujuan:** hanya admin yang login yang bisa mengakses panel.
**Kode:** `internal/modules/auth/`, `clientIPMiddleware` di `internal/api/middleware.go`, `internal/db/auth.go`, `web/src/pages/Login.svelte`

## Endpoint

| Method | Path | Auth |
| --- | --- | --- |
| POST | `/api/auth/login` | Publik, dibatasi per IP |
| POST | `/api/auth/logout` | Publik |
| GET | `/api/auth/me` | Session |

## Perilaku

- Admin pertama dibuat saat startup dari `PANEL_ADMIN_USER` dan `PANEL_ADMIN_PASS`, **hanya jika tabel `users` kosong**. Mengubah env setelah itu tidak mengganti password.
- Login memverifikasi bcrypt, lalu membuat token acak 32 byte. Browser menerima token lewat cookie `dockpilot_session`; database hanya menyimpan hash SHA-256-nya.
- Cookie bersifat `HttpOnly`, `SameSite=Lax`, `Path=/`. `Secure` mengikuti `PANEL_COOKIE_SECURE`.
- Masa berlaku mengikuti `PANEL_SESSION_TTL` (default `168h`), tanpa perpanjangan otomatis. Session bertahan saat panel restart.
- Username salah dan password salah menghasilkan pesan yang sama (401).
- Batas login: 10 percobaan per menit per IP, termasuk yang berhasil. Selebihnya 429 dengan header `Retry-After`. Hitungan ada di memori, jadi hilang saat restart.
- IP client diambil dari `X-Forwarded-For` hanya jika koneksi datang dari `PANEL_TRUSTED_PROXIES`; selain itu dipakai alamat koneksinya sendiri. `X-Real-IP` dan `True-Client-IP` tidak pernah dibaca. Client IPv6 dihitung per `/64`.
- Session dipakai lewat cookie karena `EventSource` di browser tidak bisa mengirim header `Authorization`.
- Di UI, response 401 dari endpoint selain login mengembalikan user ke `/login`.
- Tombol mata di kolom password menampilkan atau menyembunyikan isinya. Password disembunyikan lagi saat form dikirim. Kolomnya memakai `autocomplete` (`username`, `current-password`) untuk password manager.
- Latar halaman login adalah SVG dengan animasi CSS (`DeployScene.svelte`, `ServerSkyline.svelte`), hanya hiasan dan tersembunyi dari pembaca layar. Alur deploy tampil mulai lebar 1024px; di bawah itu hanya siluet server. Animasinya diam jika pengguna memilih "kurangi gerakan".

## Batasan

- Belum ada endpoint ganti password, tambah user, atau cabut semua session.
- `role` belum dipakai untuk otorisasi.
- Jika proxy tidak terdaftar di `PANEL_TRUSTED_PROXIES`, semua user di belakangnya berbagi satu batas login.

## Kriteria penerimaan

- Endpoint privat tanpa cookie valid mengembalikan 401.
- Setelah logout, token lama tidak bisa dipakai.
- `password_hash` tidak pernah muncul di response.
- Percobaan login ke-11 dalam satu menit dari IP yang sama mengembalikan 429, walau header IP dipalsukan.

**Test:** `TestAuthAndRateLimit`, `TestLoginRateLimitResistsSpoofedClientIP`, `TestLoginRateLimitSeparatesClientsBehindTrustedProxy`
