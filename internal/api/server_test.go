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
}
