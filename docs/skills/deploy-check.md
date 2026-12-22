# SOP: Rilis & Deploy

Commit, tag, push, dan deploy hanya dilakukan jika diminta.

## 1. Tentukan versi

| Perubahan | Naikkan |
| --- | --- |
| Tidak kompatibel (API, protokol agent, config) | MAJOR — semua agent harus ikut diperbarui |
| Fitur baru | MINOR |
| Perbaikan bug | PATCH |

## 2. Perbarui nomor versi

- [ ] `CHANGELOG.md`: entri baru dengan tanggal
- [ ] Hanya jika MAJOR naik: tag default `v2` di `docker-compose.yml`, `.env.example`, dan README
- [ ] `README.md`: status saat ini, judul bagian endpoint, contoh image agent
- [ ] `docs/prd/00-overview.md`: riwayat versi

Versi di dalam binary berasal dari `-ldflags`: `git describe` untuk `make build`, dan nama tag git untuk image Docker Hub. `PANEL_VERSION` di `.env` server memilih tag image yang ditarik; nilai lama di sana menahan panel di versi itu.

## 3. Verifikasi

```bash
make lint
make test
make build               # termasuk svelte-check
./bin/panel version
docker compose config -q
docker compose -f docker-compose.yml -f docker-compose.build.yml build
git status --short       # tidak ada .env, data/, atau file asing
```

- [ ] Migrasi baru sudah dicoba pada **salinan** database versi sebelumnya, bukan hanya database kosong.

## 4. Commit dan tag

```bash
git commit -m "feat: <ringkasan> (vX.Y.Z)"
git tag vX.Y.Z
git push origin main vX.Y.Z
```

Push tag menjalankan `.github/workflows/release.yml`: test, lalu build dan push `ulilamry/dockotter` untuk `amd64` dan `arm64`. Tag `vX.Y`, `vX`, dan `latest` hanya diperbarui untuk rilis stabil, bukan pra-rilis seperti `v2.3.0-rc1`.

- [ ] Secret repo `DOCKERHUB_USERNAME` dan `DOCKERHUB_TOKEN` (Read & Write) sudah ada.
- [ ] Workflow selesai, dan `docker manifest inspect ulilamry/dockotter:vX.Y.Z` memuat kedua arsitektur.

## 5. Sebelum deploy ke server

- [ ] Backup database ([caranya](../architecture/database-schema.md#backup)). Migrasi tidak punya jalur turun, jadi backup adalah satu-satunya cara kembali.
- [ ] `PANEL_MASTER_KEY` sama dengan sebelumnya dan tersimpan di tempat lain.
- [ ] Tidak ada deployment yang berjalan. Restart akan menandainya `failed`.

Khusus instalasi baru:

- [ ] `PANEL_MASTER_KEY` dibuat dengan `openssl rand -hex 32`, bukan contoh dari `.env.example`.
- [ ] `PANEL_ADMIN_PASS` sudah diganti. Default Compose adalah `change-me-please`.
- [ ] `PANEL_COOKIE_SECURE=true` jika diakses lewat HTTPS.
- [ ] `PANEL_TRUSTED_PROXIES` mencakup alamat reverse proxy, jika proxy di mesin lain atau jaringan Docker di luar `172.16.0.0/12`.
- [ ] Port tetap terikat ke `127.0.0.1`; akses publik lewat tunnel atau reverse proxy.

## 6. Deploy

```bash
docker compose pull
docker compose up -d                    # panel saja
docker compose --profile tunnel up -d   # dengan cloudflared
```

## 7. Setelah deploy

```bash
curl -s http://127.0.0.1:8080/api/health
docker compose logs --tail=100 panel
```

- [ ] `status` dan `database` bernilai `ok`, dan `version` sesuai.
- [ ] Login berhasil, daftar project dan container tampil.
- [ ] Log live mengalir tanpa tertahan proxy.
- [ ] Semua node kembali online. Jika MAJOR naik, agent lama ditolak dengan 426.

## Jika gagal

1. Simpan log: `docker compose logs panel > panel-gagal.log`.
2. Set `PANEL_VERSION` ke versi sebelumnya, lalu jalankan `docker compose up -d`. Image di Docker Hub baru tersedia mulai rilis setelah v2.2.0.
3. Jika versi baru sempat menjalankan migrasi, hentikan panel dan pulihkan database dari backup.
4. Catat penyebabnya di [lessons-learned.md](../memory/lessons-learned.md).
