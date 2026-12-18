package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/runner"
	"github.com/amrylil/dockpilot/internal/version"
)

func TestHandleHealth(t *testing.T) {
	tmp := t.TempDir()
	database, err := db.Open(filepath.Join(tmp, "health.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() { _ = database.Close() }()

	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatalf("migrate db: %v", err)
	}

	cfg := &config.Config{
		Port:           "8080",
		DBPath:         filepath.Join(tmp, "health.db"),
		DataDir:        tmp,
		MasterKey:      make([]byte, 32),
		AllowedBaseDir: tmp,
		SessionTTL:     24 * time.Hour,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	exec := executor.NewLocalExecutor(nil, metrics.NewCollector(tmp, time.Second))
	runnerMgr := runner.NewManager(database, cfg, exec, logger)
	defer func() { _ = runnerMgr.Shutdown(context.Background()) }()

	srv := NewServer(database, cfg, exec, runnerMgr, logger)

	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d (%s)", rec.Code, rec.Body.String())
	}

	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected security header nosniff, got %q", got)
	}

	var body healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if body.Status != "ok" || body.Database != "ok" {
		t.Fatalf("unexpected health body: %+v", body)
	}
	if body.Version != version.Version {
		t.Fatalf("expected version %q, got %q", version.Version, body.Version)
	}

	// Unknown /api/* routes must always return 404 JSON instead of SPA index.html.
	api404Req := httptest.NewRequest(http.MethodGet, "/api/nonexistent", nil)
	api404Rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(api404Rec, api404Req)
	if api404Rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown /api route, got %d", api404Rec.Code)
	}
	if ct := api404Rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("expected application/json 404 for unknown /api route, got %q", ct)
	}

	// SPA root should serve index.html when web/dist is built.
	rootReq := httptest.NewRequest(http.MethodGet, "/", nil)
	rootRec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rootRec, rootReq)
	if rootRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for SPA /, got %d (%s)", rootRec.Code, rootRec.Body.String())
	}
	if ct := rootRec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("expected text/html for SPA /, got %q", ct)
	}
}
