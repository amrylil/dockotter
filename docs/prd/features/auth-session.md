# Auth & Session

**Tujuan:** hanya admin yang login yang bisa mengakses panel.
**Kode:** `internal/modules/auth/`, `clientIPMiddleware` di `internal/api/middleware.go`, `internal/db/auth.go`, `cmd/panel/main.go` (`reset-password`), `web/src/pages/Login.svelte`, `web/src/pages/Account.svelte`

## Endpoint

| Method | Path | Auth |
| --- | --- | --- |
| POST | `/api/auth/login` | Publik, dibatasi per IP |
| POST | `/api/auth/logout` | Publik |
| GET | `/api/auth/me` | Session |
| PUT | `/api/auth/password` | Session, dibatasi per user |

## Perilaku

- Admin pertama dibuat saat startup dari `PANEL_ADMIN_USER` dan `PANEL_ADMIN_PASS`, **hanya jika tabel `users` kosong**. Mengubah env setelah itu tidak mengganti password; pakai halaman Akun atau perintah reset di bawah.
- Login memverifikasi bcrypt, lalu membuat token acak 32 byte. Browser menerima token lewat cookie `dockpilot_session`; database hanya menyimpan hash SHA-256-nya.
- Cookie bersifat `HttpOnly`, `SameSite=Lax`, `Path=/`. `Secure` mengikuti `PANEL_COOKIE_SECURE`.
- Masa berlaku mengikuti `PANEL_SESSION_TTL` (default `168h`), tanpa perpanjangan otomatis. Session bertahan saat panel restart.
- Username salah dan password salah menghasilkan pesan yang sama (401).
- Batas login: 10 percobaan per menit per IP, termasuk yang berhasil. Selebihnya 429 dengan header `Retry-After`. Hitungan ada di memori, jadi hilang saat restart.
- IP client diambil dari `X-Forwarded-For` hanya jika koneksi datang dari `PANEL_TRUSTED_PROXIES`; selain itu dipakai alamat koneksinya sendiri. `X-Real-IP` dan `True-Client-IP` tidak pernah dibaca. Client IPv6 dihitung per `/64`.
- Session dipakai lewat cookie karena `EventSource` di browser tidak bisa mengirim header `Authorization`.
- Di UI, response 401 dari endpoint selain login mengembalikan user ke `/login`.
- Tombol mata di kolom password (`PasswordField.svelte`, juga dipakai di halaman Akun) menampilkan atau menyembunyikan isinya. Password disembunyikan lagi saat form dikirim. Kolomnya memakai `autocomplete` (`username`, `current-password`, `new-password`) untuk password manager.
- Latar halaman login adalah SVG dengan animasi CSS (`DeployScene.svelte`, `ServerSkyline.svelte`), hanya hiasan dan tersembunyi dari pembaca layar. Alur deploy tampil mulai lebar 1024px; di bawah itu hanya siluet server. Animasinya diam jika pengguna memilih "kurangi gerakan".

### Ganti password

- Halaman Akun (`/account`) dibuka dari nama user di kanan atas.
- Body `PUT /api/auth/password`: `current_password` dan `new_password`. Password baru minimal 12 karakter, maksimal 72 byte (batas bcrypt), dan harus berbeda dari yang lama.
- Session lain milik user itu langsung berakhir; session yang dipakai untuk mengganti tetap berlaku.
- Password lama yang salah dijawab 400, bukan 401, karena UI mengeluarkan user saat menerima 401.
- Batas: 10 percobaan per menit per user, terpisah dari batas login. Tujuannya mencegah session curian dipakai untuk menebak password.

### Reset password lewat server

Untuk user yang lupa password. Aman dijalankan saat panel hidup:

```bash
docker compose exec panel panel reset-password            # dari source: bin/panel reset-password
```

- Password baru dibuat acak dan tampil sekali di terminal, tidak masuk log panel. Password sengaja tidak bisa diisi lewat argumen, karena argumen terlihat di riwayat shell dan daftar proses.
- Semua session user itu berakhir.
- `--user <nama>` hanya perlu jika ada lebih dari satu user.
- **Jangan jalankan di panel v2.3.1 atau lebih lama.** Versi itu tidak mengenal perintahnya dan malah mencoba menyalakan server kedua, yang bisa menandai deployment yang sedang berjalan sebagai gagal. Sejak perintah ini ada, perintah yang tidak dikenal ditolak dengan exit code 2.

## Batasan

- Belum ada endpoint tambah user atau cabut semua session tanpa mengganti password.
- Stream log yang sudah terbuka di session lain tetap berjalan sampai ditutup, walau session-nya sudah berakhir.
- `role` belum dipakai untuk otorisasi.
- Jika proxy tidak terdaftar di `PANEL_TRUSTED_PROXIES`, semua user di belakangnya berbagi satu batas login.

## Kriteria penerimaan

- Endpoint privat tanpa cookie valid mengembalikan 401.
- Setelah logout, token lama tidak bisa dipakai.
- `password_hash` tidak pernah muncul di response.
- Percobaan login ke-11 dalam satu menit dari IP yang sama mengembalikan 429, walau header IP dipalsukan.
- Setelah ganti atau reset password, password lama dan session lain tidak bisa dipakai.

**Test:** `TestAuthAndRateLimit`, `TestLoginRateLimitResistsSpoofedClientIP`, `TestLoginRateLimitSeparatesClientsBehindTrustedProxy`, `TestChangePassword`, `TestChangePasswordIsRateLimited`, `TestResetPassword`
