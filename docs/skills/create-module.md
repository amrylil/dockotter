# SOP: Menambah Modul atau Fitur

Contoh acuan backend: `internal/modules/projects`. Contoh acuan UI: `web/src/pages/Domains.svelte`.

## Sebelum mulai

- [ ] Baca PRD fitur terkait. Untuk fitur baru, tulis dulu `docs/prd/features/<fitur>.md`.
- [ ] Tentukan apakah fitur menyentuh host atau Docker. Jika ya, ia harus lewat `Executor` (langkah 3).

## Backend

**1. Database** (jika perlu)
- [ ] Buat `internal/db/migrations/NNN_<nama>.sql` sesuai [aturan migrasi](../architecture/database-schema.md#aturan-migrasi).
- [ ] Buat `internal/db/<nama>.go`: struct, konstanta kolom, fungsi `scan*`, dan query.
- [ ] Kembalikan `ErrNotFound` untuk `sql.ErrNoRows` atau nol baris terdampak, dan `ErrConflict` untuk pelanggaran UNIQUE.

**2. Logika bisnis**
- [ ] Buat `internal/modules/<nama>/service.go` untuk alurnya dan `rules.go` untuk validasi. Keduanya tidak mengenal HTTP; error yang boleh dilihat pengguna memakai `internal/apperr`.
- [ ] Tulis unit test untuk `rules.go`.
- [ ] Enkripsi secret dengan `crypto.Encrypt(value, cfg.MasterKey)`.

**3. Operasi host** (jika perlu)
- [ ] Tambah method di interface `Executor` (`internal/executor/executor.go`).
- [ ] Implementasikan di `LocalExecutor` dan `Resolver`.
- [ ] Tambah konstanta method dan struct params di `internal/agent/protocol.go`.
- [ ] Implementasikan di `RemoteExecutor`, dan tambahkan ke tabel `rpcMethods` di `internal/agent/rpc.go`.
- [ ] Perbarui executor tiruan di test.

**4. HTTP**
- [ ] Buat `internal/modules/<nama>/handler.go` dengan struct response dan method `Routes`.
- [ ] Urutan handler: baca ID → baca JSON → panggil service → `httpx.Fail` atau `httpx.WriteJSON`.
- [ ] Panggil `Routes` di dalam grup `RequireSession` pada `internal/api/routes.go`. `TestOnlyKnownRoutesArePublic` gagal jika rute baru bisa dibuka tanpa login.
- [ ] Dependensi baru untuk `Server` diinisialisasi di `NewServer`.

```go
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "widget")
	if !ok {
		return
	}
	widget, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load widget")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"widget": toResponse(widget)})
}
```

**5. Test:** ikuti [write-e2e-test.md](write-e2e-test.md).

## Frontend

- [ ] Tambah tipe di `web/src/lib/types.ts`, sama persis dengan JSON backend.
- [ ] Tambah fungsi di objek `api` pada `web/src/lib/api.ts`.
- [ ] Buat `web/src/pages/<Nama>.svelte` dengan status loading, error, dan kosong.
- [ ] Daftarkan rute di `App.svelte`, serta menu, breadcrumb, dan pencarian cepat di `AdminShell.svelte`.
- [ ] Cek tampilan di mode gelap, terang, dan layar kecil.

## Selesai jika

- [ ] `make lint`, `make test`, dan `cd web && npm run check` lulus.
- [ ] Tidak ada secret di response maupun log.
- [ ] Perilaku di node remote sudah ditangani, atau batasannya ditulis di PRD.
- [ ] PRD, dokumen arsitektur, `CHANGELOG.md`, dan `active-state.md` diperbarui.
