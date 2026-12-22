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
- [ ] `docker-compose.yml`: tiga tempat (`image`, `VERSION`, komentar)
- [ ] `.env.example`: `PANEL_VERSION`
- [ ] `README.md`: status saat ini, judul bagian endpoint, contoh image agent
- [ ] `docs/prd/00-overview.md`: riwayat versi

Versi di dalam binary berasal dari `-ldflags`: `git describe` untuk `make build`, dan `PANEL_VERSION` untuk Docker. `PANEL_VERSION` di `.env` server mengalahkan default Compose, jadi nilai lama di sana membuat versi yang tampil salah.

## 3. Verifikasi

```bash
make lint
make test
make build               # termasuk svelte-check
./bin/panel version
docker compose config -q
docker compose build
git status --short       # tidak ada .env, data/, atau file asing
```

- [ ] Migrasi baru sudah dicoba pada **salinan** database versi sebelumnya, bukan hanya database kosong.

## 4. Commit dan tag

```bash
git commit -m "feat: <ringkasan> (vX.Y.Z)"
git tag vX.Y.Z
```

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
docker compose up -d --build                    # panel saja
docker compose --profile tunnel up -d --build   # dengan cloudflared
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
2. Set `PANEL_VERSION` ke versi sebelumnya, lalu jalankan `docker compose up -d --no-build` selama image lamanya masih ada.
3. Jika versi baru sempat menjalankan migrasi, hentikan panel dan pulihkan database dari backup.
4. Catat penyebabnya di [lessons-learned.md](../memory/lessons-learned.md).
