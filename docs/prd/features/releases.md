# Rilis ke Banyak Target

**Tujuan:** satu push memperbarui semua server yang mengikuti branch itu, dengan image yang sama persis.
**Kode:** `internal/runner/release.go`, `compose.go`, `queue.go`, `manager.go`, `internal/db/releases.go`, `internal/docker/build.go`, `internal/modules/deployments/`, `internal/modules/webhooks/`, `web/src/components/DeploymentMatrix.svelte`

## Endpoint

| Method | Path | Fungsi |
| --- | --- | --- |
| POST | `/api/projects/{id}/deploy` | Body opsional: `branch` atau `target_ids`, dan `image_tag`. Tanpa keduanya: semua target di branch target utama |
| GET | `/api/projects/{id}/releases` | Riwayat per rilis (`limit` maks 100, `offset`), lengkap dengan deployment dan langkahnya |
| POST | `/api/releases/{id}/retry` | Ulangi target yang gagal |
| POST | `/api/releases/{id}/rollback` | Kembalikan semua target yang sukses di rilis itu |

Semua pemicu deploy membalas `deployments` (semua yang dimulai) dan `deployment` (yang pertama). `retry_count` dan `rollback_count` pada daftar rilis menyebut jumlah target yang akan terkena.

## Cara image sampai ke target

| Kondisi project | Yang terjadi |
| --- | --- |
| `build` dengan registry | Panel build sekali, push, lalu semua target pull |
| `build` tanpa registry | Build di server target itu sendiri, seperti sebelumnya. Hanya bisa satu target per rilis; lebih dari itu ditolak |
| `pull` | Setiap target menjalankan `compose pull` |
| `upload` | Hanya target utama |

## Build di panel

- Syaratnya: registry punya push login, `image_ref` terisi, dan `git_repo_url` terisi.
- Source diambil ke `<PANEL_DATA_DIR>/builds/project-<id>`. Isi folder ini selalu disamakan dengan commit yang di-build, dan file lain di dalamnya dihapus.
- Push lewat webhook mem-build **commit dari payload**. Deploy manual mem-build ujung branch.
- Yang di-build adalah satu service: yang `image:`-nya sama dengan `image_ref`, atau satu-satunya service yang punya `build:`.
- Tag image adalah 8 karakter pertama commit. Target menarik image berdasarkan **digest**, jadi semua target menerima image identik walaupun tag-nya kemudian ditimpa.
- Build hanya memakai env bersama milik project, lewat file di luar folder source, sehingga `COPY . .` tidak membawanya ke dalam image. Jika repo tidak punya `.env`, file `.env` kosong dibuat karena Compose menolak `env_file` yang hilang.
- Langkahnya tercatat sebagai deployment dengan `kind = build`, tanpa target: `registry_login` → `git_sync` → `build` → `push`.

## File Compose dari repo

Opsi per project (`compose_from_git`, bawaannya mati), hanya untuk `build` dengan registry. Tanpa opsi ini, admin menaruh file Compose sendiri di setiap server.

- Panel membaca `compose_file` milik project dari commit yang di-build, lalu menyimpannya terenkripsi bersama rilis. Jika file tidak ada di commit itu, lebih dari 1 MiB, atau berupa link ke luar repo, build gagal dan tidak ada server yang disentuh.
- Semua target menerima file yang sama, ditulis sebagai `compose_file` milik target itu. Yang berbeda per server, misalnya port, diisi lewat env target. Folder target dibuat jika belum ada.
- Pada langkah `compose`, file ditulis dulu di samping yang lama (`.dockpilot-next.<nama>`). Langkah `pull` dan `migrate` memakai file baru itu, dan file lama baru diganti tepat sebelum `up`. Jadi deployment yang gagal sebelum `up`, atau koneksi agent yang putus, tidak mengubah file yang sedang dipakai.
- File yang ditulis atau diubah orang di server disalin dulu menjadi `<nama>.bak-<waktu>`. Perubahan dikenali dari checksum di baris pertama file.
- **Ulangi yang gagal** dan rollback memakai file dari rilis itu. Rilis dari sebelum opsi ini aktif tidak punya file, jadi rollback ke sana memakai file yang ada di server, dengan peringatan di langkah `compose`.
- **Hanya satu file yang dikirim.** File Compose tidak boleh bergantung pada file lain dari repo, misalnya `./nginx.conf`, `include`, atau `env_file` selain `.env`.
- Agent harus mengenal RPC ini. Agent lama gagal di langkah `compose` dengan pesan untuk memperbaruinya, sebelum aplikasi disentuh.

## Deploy di target

- Langkahnya: `registry_login` → `compose` (jika [dari repo](#file-compose-dari-repo)) → `env` → `pull` → `up` → `verify`, dengan `migrate` sebelum `up` pada target yang [bermigrasi otomatis](migrations.md). Server target tidak menerima source code, push login, token Git, atau webhook secret.
- File Compose di target harus memakai image dari `image_ref`, misalnya `image: ghcr.io/org/app:latest`. Panel mengarahkan tag itu ke versi yang di-deploy. Jika tidak ada service yang memakainya, deployment gagal sebelum `up`.
- `IMAGE_TAG` juga ditulis ke `.env`, untuk file Compose yang memakai `image: ghcr.io/org/app:${IMAGE_TAG:-latest}`. **Pakai bentuk ini jika satu server punya beberapa target dari project yang sama.** Dengan tag tetap, deployment tetap benar, tetapi container yang dibuat ulang di luar Dockotter memakai versi yang terakhir di-deploy di server itu.
- Jangan pakai `pull_policy: always` dengan tag tetap, karena Compose akan mengambil tag itu dari registry.

## Urutan dan paralel

- Target dalam satu rilis berjalan paralel. Kegagalan satu target tidak menghentikan yang lain.
- Satu target menjalankan satu deployment pada satu waktu, sesuai urutan permintaan. Build juga antre per project.
- Batas 4 job serentak berlaku untuk pekerjaan yang membebani panel. Target di worker yang hanya menarik image tidak ikut dihitung.
- Di satu node, mengarahkan tag lalu menjalankan `up` dilakukan bergantian, supaya dua target yang memakai nama image sama tidak saling tertukar versinya.
- Jika build gagal, semua target ditandai gagal tanpa disentuh.
- Status project hanya mengikuti target utama.

## Ulangi yang gagal

- Hanya target yang gagal yang dijalankan, dalam rilis yang sama, dengan image yang sama. Build diulang hanya jika image belum sampai ke registry, dari commit yang sama.
- Target yang sudah menerima deployment lebih baru dilewati, supaya tidak mundur ke versi lama.
- Berlaku untuk rilis dengan registry dan untuk mode `pull`. Selain itu, mulai deployment baru.

## Rollback

- Per target lewat `POST /api/projects/{id}/rollback` dengan `deployment_id`, atau seluruh rilis. Image tidak di-build ulang.
- Image versi lama harus masih ada di registry.
- Pada mode `pull`, target yang deployment-nya tidak mencatat `image_tag` tidak dihitung di `rollback_count` dan tidak diubah.

**Test:** `internal/runner/release_test.go`, `internal/runner/compose_test.go`, `TestComposeFileFromGit`, `TestComposeFromGitSetting`, `TestReleasesAPI`, `TestExport`, `TestBuildImageKeepsValuesOutOfImage`, `TestPickBuildService`, `TestStackSentToAgentHoldsNoSecrets`
