package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
)

type mockAgentExec struct {
	mu             sync.Mutex
	uploadedBytes  []byte
	streamCanceled chan struct{}
	streamStarted  chan struct{}
}

func (m *mockAgentExec) ListContainers(_ context.Context, projectSlug string) ([]docker.ContainerInfo, error) {
	return []docker.ContainerInfo{
		{
			ID:      "cid-1",
			ShortID: "cid-1",
			Name:    projectSlug + "-web-1",
			Service: "web",
			Image:   "nginx:alpine",
			State:   "running",
			Status:  "Up 1 minute",
		},
	}, nil
}

func (m *mockAgentExec) ProjectAction(_ context.Context, project *db.Project, action string, onLine func(string)) error {
	onLine(fmt.Sprintf("running %s on %s", action, project.Slug))
	onLine("done")
	return nil
}

func (m *mockAgentExec) WriteEnvFile(_ context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	return filepath.Join(workDir, fmt.Sprintf(".env-%d", len(vars))), nil
}

func (m *mockAgentExec) ComposeBuild(_ context.Context, _ *db.Project, _ []string, onLine func(string)) error {
	onLine("build step 1")
	return nil
}

func (m *mockAgentExec) ComposePull(_ context.Context, _ *db.Project, _ []string, onLine func(string)) error {
	onLine("pull complete")
	return nil
}

func (m *mockAgentExec) ComposeUp(_ context.Context, _ *db.Project, noBuild bool, _ []string, onLine func(string)) error {
	onLine(fmt.Sprintf("compose up noBuild=%v", noBuild))
	return nil
}

func (m *mockAgentExec) LoadImage(_ context.Context, tarPath string, onLine func(string)) ([]string, error) {
	raw, err := os.ReadFile(tarPath)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.uploadedBytes = raw
	m.mu.Unlock()
	onLine("Loaded image: app:test-remote")
	return []string{"app:test-remote"}, nil
}

func (m *mockAgentExec) StreamContainerLogs(ctx context.Context, _ string, containerID string, opts logtail.Options, onEvent func(logtail.LogEvent)) error {
	if containerID == "block-until-cancel" {
		if m.streamStarted != nil {
			close(m.streamStarted)
		}
		<-ctx.Done()
		if m.streamCanceled != nil {
			close(m.streamCanceled)
		}
		return ctx.Err()
	}
	onEvent(logtail.LogEvent{Message: fmt.Sprintf("container %s tail=%d", containerID, opts.Tail), Level: "INFO"})
	return nil
}

func (m *mockAgentExec) StreamFileLogs(_ context.Context, filePath, parserType string, _ logtail.Options, onEvent func(logtail.LogEvent)) error {
	onEvent(logtail.LogEvent{Message: fmt.Sprintf("%s:%s", parserType, filePath), Level: "ERROR", IsError: true})
	return nil
}

func (m *mockAgentExec) HostMetrics(_ context.Context) (*metrics.Snapshot, error) {
	return &metrics.Snapshot{
		CPUPercent: 12.5,
		CPUCores:   4,
		Hostname:   "worker-mock-host",
		OS:         "linux",
		Arch:       "amd64",
	}, nil
}

var _ executor.Executor = (*mockAgentExec)(nil)

func TestHubAndClientRPCStreamingAndReconnect(t *testing.T) {
	hub := NewHub(nil, nil)
	hub.SetHeartbeatTimings(80*time.Millisecond, 2*time.Second)
	defer hub.CloseAll()

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		sess := hub.Register(2, "worker-2", r.Header.Get("X-Dockpilot-Version"), conn)
		hub.ServeSession(r.Context(), sess)
	}))
	defer srv.Close()

	mockExec := &mockAgentExec{
		streamStarted:  make(chan struct{}),
		streamCanceled: make(chan struct{}),
	}
	client, err := NewClient(ClientConfig{
		ServerURL:    srv.URL,
		Token:        "test-token",
		Name:         "worker-2",
		Version:      "v2.0.0",
		Exec:         mockExec,
		ReconnectMin: 50 * time.Millisecond,
		ReconnectMax: 150 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	agentCtx, agentCancel := context.WithCancel(context.Background())
	defer agentCancel()
	go func() {
		_ = client.Run(agentCtx)
	}()

	waitOnline := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if hub.IsOnline(2) {
				return
			}
			time.Sleep(15 * time.Millisecond)
		}
		t.Fatal("timed out waiting for agent node #2 to connect")
	}
	waitOnline()

	remote := NewRemoteExecutor(hub, 2)
	ctx := context.Background()

	// 1. Unary RPCs
	snap, err := remote.HostMetrics(ctx)
	if err != nil || snap.Hostname != "worker-mock-host" {
		t.Fatalf("HostMetrics failed: snap=%+v err=%v", snap, err)
	}
	containers, err := remote.ListContainers(ctx, "demo")
	if err != nil || len(containers) != 1 || containers[0].Name != "demo-web-1" {
		t.Fatalf("ListContainers failed: containers=%+v err=%v", containers, err)
	}
	envPath, err := remote.WriteEnvFile(ctx, "/stacks/demo", []docker.EnvPair{{Key: "APP_ENV", Value: "prod"}})
	if err != nil || envPath != "/stacks/demo/.env-1" {
		t.Fatalf("WriteEnvFile failed: path=%q err=%v", envPath, err)
	}

	// 2. Streaming RPCs (Action + ComposeUp + Logs)
	var actionLines []string
	err = remote.ProjectAction(ctx, &db.Project{Slug: "demo", WorkDir: "/stacks/demo"}, "restart", func(line string) {
		actionLines = append(actionLines, line)
	})
	if err != nil || len(actionLines) != 2 || actionLines[0] != "running restart on demo" {
		t.Fatalf("ProjectAction failed: lines=%v err=%v", actionLines, err)
	}

	var fileEvents []logtail.LogEvent
	err = remote.StreamFileLogs(ctx, "/var/log/laravel.log", "laravel", logtail.Options{Tail: 50}, func(ev logtail.LogEvent) {
		fileEvents = append(fileEvents, ev)
	})
	if err != nil || len(fileEvents) != 1 || !fileEvents[0].IsError {
		t.Fatalf("StreamFileLogs failed: events=%+v err=%v", fileEvents, err)
	}

	// 3. Multi-chunk tarball upload RPC (>256 KiB)
	payload := bytes.Repeat([]byte("dockpilot-tar-payload-"), 15000) // ~330 KiB
	wantSum := sha256.Sum256(payload)
	tarPath := filepath.Join(t.TempDir(), "app-image.tar")
	if err := os.WriteFile(tarPath, payload, 0o600); err != nil {
		t.Fatalf("write tarPath: %v", err)
	}
	var uploadLines []string
	loaded, err := remote.LoadImage(ctx, tarPath, func(line string) {
		uploadLines = append(uploadLines, line)
	})
	if err != nil || len(loaded) != 1 || loaded[0] != "app:test-remote" || len(uploadLines) != 1 {
		t.Fatalf("LoadImage failed: loaded=%v lines=%v err=%v", loaded, uploadLines, err)
	}
	mockExec.mu.Lock()
	gotSum := sha256.Sum256(mockExec.uploadedBytes)
	mockExec.mu.Unlock()
	if gotSum != wantSum {
		t.Fatalf("uploaded tarball checksum mismatch")
	}

	// 4. Context cancel propagation over WebSocket
	cancelCtx, cancelStream := context.WithCancel(ctx)
	streamErrCh := make(chan error, 1)
	go func() {
		streamErrCh <- remote.StreamContainerLogs(cancelCtx, "demo", "block-until-cancel", logtail.Options{Follow: true}, nil)
	}()
	select {
	case <-mockExec.streamStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("agent did not start blocking log stream")
	}
	cancelStream()
	select {
	case <-mockExec.streamCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("agent did not receive FrameTypeCancel")
	}
	if err := <-streamErrCh; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	// 5. Offline node returns ErrAgentOffline
	if _, err := NewRemoteExecutor(hub, 999).HostMetrics(ctx); !errors.Is(err, ErrAgentOffline) {
		t.Fatalf("expected ErrAgentOffline for missing node, got %v", err)
	}

	// 6. Auto-reconnect after forced server-side disconnect
	hub.Disconnect(2)
	time.Sleep(30 * time.Millisecond)
	waitOnline()

	snap2, err := remote.HostMetrics(ctx)
	if err != nil || snap2.Hostname != "worker-mock-host" {
		t.Fatalf("RPC after auto-reconnect failed: snap=%+v err=%v", snap2, err)
	}
}
