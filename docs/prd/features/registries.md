# Registry

**Tujuan:** menyimpan registry image sekali, lalu memakainya di banyak project. Penyedianya bebas: GHCR, Docker Hub, atau registry lain.
**Kode:** `internal/modules/registries/`, `internal/db/registries.go`, `internal/docker/registry.go`, `pullAuth` di `internal/runner/mode_pull.go`, `web/src/pages/Registries.svelte`, `web/src/components/RegistrySelect.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| GET, POST | `/api/registries` | Daftar, tambah |
| PUT, DELETE | `/api/registries/{id}` | Ubah, hapus |
| POST | `/api/registries/{id}/test` | Coba login; body `{"node_id": 1}` |

Field: `name`, `host`, `push_user`, `push_token`, `pull_user`, `pull_token`. Project memilih registry lewat `registry_id`: `0` berarti memakai login di project itu sendiri, dan field yang tidak dikirim mempertahankan pilihan lama.

## Dua login

| Login | Dipakai di | Izin yang dibutuhkan |
| --- | --- | --- |
| Push | Panel saja, tidak pernah dikirim ke worker | Tulis |
| Pull | Setiap node yang menarik image | Baca saja |

- Minimal satu login harus diisi. Push login dipakai panel untuk mengirim image hasil build ke [semua target](releases.md).
- Tanpa pull login, node panel memakai push login. Worker menarik image tanpa login, dengan catatan di log.

## Perilaku

- `host` adalah alamat tanpa path, misalnya `ghcr.io`. Alamat `http://` ditolak. Alamat Docker Hub disimpan sebagai `docker.io`.
- Token kosong saat mengubah berarti token lama dipertahankan. Username kosong menghapus login itu.
- Mengganti `host` mewajibkan token diisi ulang, supaya token lama tidak pernah dikirim ke alamat lain. `host` tidak bisa diganti selama registry dipakai project.
- Registry yang masih dipakai project tidak bisa dihapus.
- Pada mode selain `upload`, `image_ref` harus menunjuk ke registry yang dipilih. Pada mode `build` dengan registry, `image_ref` wajib diisi.
- **Test login** mencoba push login dari panel, dan pull login dari node yang dipilih. Tes ini memastikan node bisa menjangkau registry dan token diterima, tetapi tidak memeriksa izin baca atau tulisnya.
- Login memakai `DOCKER_CONFIG` sementara di node yang bersangkutan dan langsung dihapus. Login Docker milik host tidak dipakai maupun diubah.

## Login di project

Project lama tetap memakai `registry_url`, `registry_user`, dan `registry_pass`. Di worker, login ini dulu diabaikan. Sekarang login itu dicoba lebih dulu; jika gagal, deployment lanjut dengan login yang sudah ada di worker, dan langkahnya berstatus `warning`. Login dari halaman Registries yang gagal langsung menggagalkan deployment.

**Test:** `TestRegistriesAPI`, `TestRemotePullUsesPullLoginOnly`, `TestRemotePullWithProjectLogin`, `TestNormalizeRegistryHost`, `TestImageHost`
