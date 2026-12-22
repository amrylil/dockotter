# SOP: Menambah Modul atau Fitur

Contoh acuan yang lengkap dari database sampai UI: fitur **domains**.

## Sebelum mulai

- [ ] Baca PRD fitur terkait. Untuk fitur baru, tulis dulu `docs/prd/features/<fitur>.md`.
- [ ] Tentukan apakah fitur menyentuh host atau Docker. Jika ya, ia harus lewat `Executor` (langkah 3).

## Backend

**1. Database** (jika perlu)
- [ ] Buat `internal/db/migrations/NNN_<nama>.sql` sesuai [aturan migrasi](../architecture/database-schema.md#aturan-migrasi).
- [ ] Buat `internal/db/<nama>.go`: struct, konstanta kolom, fungsi `scan*`, dan query.
- [ ] Kembalikan `ErrNotFound` untuk `sql.ErrNoRows` atau nol baris terdampak, dan `ErrConflict` untuk pelanggaran UNIQUE.

**2. Logika bisnis**
- [ ] Logika yang lebih dari sekadar CRUD masuk paket sendiri di `internal/<nama>/`.
- [ ] Enkripsi secret dengan `crypto.Encrypt(value, cfg.MasterKey)`.

**3. Operasi host** (jika perlu)
- [ ] Tambah method di interface `Executor` (`internal/executor/executor.go`).
- [ ] Implementasikan di `LocalExecutor` dan `Resolver`.
- [ ] Tambah konstanta method dan struct params di `internal/agent/protocol.go`.
- [ ] Implementasikan di `RemoteExecutor`, dan tangani di `handleRPC` pada `internal/agent/client.go`.
- [ ] Perbarui executor tiruan di test.

**4. HTTP**
- [ ] Buat `internal/api/<nama>.go` dengan struct payload, struct response, dan fungsi `toXxxResponse`.
- [ ] Urutan handler: baca ID → decode JSON → validasi → panggil db/service → petakan error → `writeJSON`.
- [ ] Daftarkan rute di dalam grup `requireAuth` pada `server.go`.
- [ ] Dependensi baru untuk `Server` diinisialisasi di `NewServer`.

```go
func (s *Server) handleGetWidget(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid widget id")
		return
	}
	item, err := db.GetWidgetByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "widget not found")
			return
		}
		if s.logger != nil {
			s.logger.Error("get widget failed", "widget_id", id, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to load widget")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"widget": toWidgetResponse(item)})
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
