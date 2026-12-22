# SOP: Menulis Test Integrasi & E2E

E2E di project ini berarti test HTTP di Go: router asli, SQLite asli di folder sementara, dan executor lokal atau tiruan. Belum ada suite test browser.

## Pilih jenis test

| Yang diuji | Jenis | Contoh |
| --- | --- | --- |
| Fungsi murni (parser, validator) | Unit, table-driven | `internal/webhook/webhook_test.go` |
| Endpoint, auth, validasi | HTTP integrasi | `internal/api/integration_test.go` |
| Runner dan antrean | Runner dengan executor tiruan | `internal/runner/runner_test.go` |
| Agent dan RPC | WebSocket lewat `httptest.Server` | `internal/agent/agent_test.go` |
| API pihak ketiga | Server tiruan `httptest` | `internal/api/domains_test.go` |
| Perilaku Docker sungguhan | Integrasi Docker, bisa di-skip | `internal/docker/docker_integration_test.go` |

## Pola test endpoint

Pakai helper yang sudah ada di `internal/api/integration_test.go`:

```go
func TestWidgetsCRUD(t *testing.T) {
	env := setupTestEnv(t)

	if rec := env.doRequest(t, http.MethodGet, "/api/widgets", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without session, got %d", rec.Code)
	}

	cookie := env.loginAsAdmin(t)
	rec := env.doRequest(t, http.MethodPost, "/api/widgets", map[string]any{"name": "demo"}, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create widget = %d (%s)", rec.Code, rec.Body.String())
	}
}
```

- `env.allowedBase` adalah base dir yang sah untuk `work_dir`.
- `env.db` untuk memeriksa isi database langsung.
- Client Docker di `setupTestEnv` bernilai `nil`. Jika butuh perilaku container, pakai executor tiruan.

## Yang harus diuji per endpoint

- [ ] Tanpa cookie → 401
- [ ] Input tidak valid → 400
- [ ] ID tidak ada → 404, dan duplikat → 409 jika relevan
- [ ] Jalur sukses beserta isi response
- [ ] Secret tidak muncul di response, dan terenkripsi di database
- [ ] Input path: traversal dan symlink yang keluar base dir ditolak

## Aturan

- Pakai `t.TempDir()` dan `t.Cleanup()`. Jangan menyentuh `./data` atau `/var/www`.
- Jangan memanggil layanan internet. Pakai `httptest.NewServer`.
- Untuk proses asinkron, tunggu kondisi dengan batas waktu seperti `waitForDeployment`, bukan `time.Sleep` tetap.
- Test Docker harus memanggil `t.Skip` jika daemon atau image lokal tidak ada, tidak mengunduh image, memakai slug unik, dan membersihkan dengan `ComposeDown`.
- Perbaikan bug disertai test yang gagal sebelum diperbaiki.

## Menjalankan

```bash
go test ./internal/api -run TestWidgetsCRUD -v   # satu test
go test ./internal/api ./internal/db             # paket terkait
make test                                        # semua, dengan -race
```

Paket `api`, `docker`, dan `runner` masing-masing bisa butuh 30–50 detik jika Docker aktif. Saat bekerja, jalankan paket terkait saja, lalu `make test` sebelum selesai. Tambahkan `-v` untuk memastikan test Docker benar-benar berjalan dan tidak di-skip.

## Pemeriksaan UI di browser

`.mcp.json` menyediakan Playwright MCP agar agent bisa membuka UI. Chromium perlu dipasang sekali di mesin developer (lihat [active-state.md](../memory/active-state.md)).

1. Jalankan panel dengan database dan base dir sementara, bukan data asli:
   ```bash
   T=$(mktemp -d) && mkdir -p "$T/www" && \
   PANEL_PORT=18080 PANEL_DB_PATH="$T/data/panel.db" PANEL_DATA_DIR="$T/data" \
   PANEL_ALLOWED_BASE_DIR="$T/www" PANEL_MASTER_KEY=$(openssl rand -hex 32) \
   PANEL_ADMIN_USER=admin PANEL_ADMIN_PASS=test-only-pass go run ./cmd/panel
   ```
2. UI yang tampil adalah hasil build terakhir di `web/dist`. Jalankan `make build-ui` dulu jika ada perubahan.
3. Buka `http://localhost:18080`, login, dan periksa alur yang diubah.

Pemeriksaan ini tidak menggantikan test otomatis. Panel tersebut tetap terhubung ke Docker lokal, jadi jangan menjalankan aksi pada slug milik stack yang sungguhan.
