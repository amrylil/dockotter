# Env Vault

**Tujuan:** menyimpan env var project secara terenkripsi dan menuliskannya ke `.env` saat deploy.
**Kode:** `internal/modules/envvars/`, `internal/db/env_vars.go`, `internal/crypto/`, `internal/docker/envfile.go`, `prepareEnvFile` di `internal/runner/manager.go`, `web/src/pages/EnvEditor.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| GET | `/api/projects/{id}/env?reveal=true\|false` | Daftar env var, urut berdasarkan key |
| PUT | `/api/projects/{id}/env` | Ganti **seluruh** env var |

Body PUT: `{"env_vars": [{"key": "...", "value": "...", "is_secret": true}]}`

## Perilaku

- Semua nilai dienkripsi AES-256-GCM dengan nonce acak, termasuk yang `is_secret: false`. Flag itu hanya menentukan apakah nilai disamarkan di response.
- Tanpa `reveal=true`, nilai secret disamarkan (dua karakter awal dan akhir, atau `********` jika pendek).
- PUT adalah penggantian penuh dalam satu transaksi. Key yang tidak dikirim akan terhapus.
- Key harus cocok dengan `^[A-Za-z_][A-Za-z0-9_]*$` dan tidak boleh ganda.
- Perubahan baru berlaku pada deploy berikutnya. Menyimpan env var atau menekan restart tidak menulis ulang `.env`.
- `.env` ditulis ke file sementara dengan permission `0600`, lalu di-rename secara atomik. Isi `.env` lama di `work_dir` **ditimpa** pada setiap deploy.
- Setiap target bisa menimpa nilai project. Lihat [Deploy target](targets.md#env).
- Pada mode `pull` dengan `image_tag`, `IMAGE_TAG` di `.env` ditimpa nilai tersebut.

## Aturan penting

- Client yang mengedit env var harus memuat data dengan `reveal=true`. Jika tidak, nilai samaran ikut tersimpan dan menimpa secret asli.
- `PANEL_MASTER_KEY` yang hilang atau berubah membuat semua secret tidak bisa dibaca. Belum ada mekanisme rotasi key.

## Kriteria penerimaan

- Nilai di tabel `env_vars` tidak pernah berupa plaintext.
- Nilai dengan spasi, kutip, `#`, `$`, dan baris baru tertulis dengan escape yang benar.
- Satu key tidak valid menggagalkan seluruh PUT tanpa mengubah data lama.

**Test:** `TestEncryptedEnvVarsVault`, `TestFormatEnvValue`, `TestWriteEnvFileAtomic`, `TestEncryptDecryptRoundTrip`
