package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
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

func (m *mockAgentExec) ListActiveContainers(context.Context) ([]docker.ContainerInfo, error) {
	return []docker.ContainerInfo{{ID: "cid-2", Name: "postgres", State: "running"}}, nil
}

func (m *mockAgentExec) ProjectAction(_ context.Context, project *db.Project, action string, onLine func(string)) error {
	onLine(fmt.Sprintf("running %s on %s", action, project.Slug))
	onLine("done")
	return nil
}

func (m *mockAgentExec) WriteEnvFile(_ context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	return filepath.Join(workDir, fmt.Sprintf(".env-%d", len(vars))), nil
}

func (m *mockAgentExec) StageComposeFile(_ context.Context, workDir, composeFile, content string) (string, error) {
	return workDir + "|" + composeFile + "|" + content, nil
}

func (m *mockAgentExec) ApplyComposeFile(_ context.Context, workDir, composeFile string) (string, error) {
	return workDir + "|" + composeFile + ".bak", nil
}

func (m *mockAgentExec) ComposeBuild(_ context.Context, _ *db.Project, _ []string, onLine func(string)) error {
	onLine("build step 1")
	return nil
}

func (m *mockAgentExec) RegistryLogin(_ context.Context, auth docker.RegistryAuth) error {
	return fmt.Errorf("login %s@%s with %s", auth.Username, auth.Host, auth.Password)
}

func (m *mockAgentExec) ComposePull(_ context.Context, _ *db.Project, auth *docker.RegistryAuth, _ []string, onLine func(string)) error {
	if auth != nil {
		onLine("pull as " + auth.Username + ":" + auth.Password)
	}
	onLine("pull complete")
	return nil
}

func (m *mockAgentExec) PullImage(_ context.Context, ref string, auth *docker.RegistryAuth, onLine func(string)) error {
	onLine("pulled " + ref + " as " + auth.Username)
	return nil
}

func (m *mockAgentExec) ComposeUp(_ context.Context, _ *db.Project, noBuild bool, _ []string, onLine func(string)) error {
	onLine(fmt.Sprintf("compose up noBuild=%v", noBuild))
	return nil
}

func (m *mockAgentExec) ComposeMigrate(_ context.Context, p *db.Project, service string, command, _ []string, onLine func(string)) error {
	onLine(fmt.Sprintf("migrate %s %s %q", p.Slug, service, command))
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

func (m *mockAgentExec) GitSync(_ context.Context, spec gitrepo.SyncSpec, onLine func(string)) (*gitrepo.SyncResult, error) {
	onLine("syncing " + spec.WorkDir)
	return &gitrepo.SyncResult{CommitHash: spec.RepoURL + "@" + spec.Branch, CommitMessage: spec.Token}, nil
}

func (m *mockAgentExec) GitCheckout(_ context.Context, workDir, commit string, onLine func(string)) error {
	onLine(workDir + "@" + commit)
	return nil
}

func (m *mockAgentExec) ListComposeImages(_ context.Context, p *db.Project) ([]string, error) {
	return []string{p.Slug, p.WorkDir, p.ComposeFile}, nil
}

func (m *mockAgentExec) ImageExists(_ context.Context, ref string) (bool, error) {
	return ref == "app:present", nil
}

func (m *mockAgentExec) TagImage(_ context.Context, src, dst string) error {
	return fmt.Errorf("tag %s -> %s", src, dst)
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
	active, err := remote.ListActiveContainers(ctx)
	if err != nil || len(active) != 1 || active[0].Name != "postgres" {
		t.Fatalf("ListActiveContainers failed: containers=%+v err=%v", active, err)
	}
	envPath, err := remote.WriteEnvFile(ctx, "/stacks/demo", []docker.EnvPair{{Key: "APP_ENV", Value: "prod"}})
	if err != nil || envPath != "/stacks/demo/.env-1" {
		t.Fatalf("WriteEnvFile failed: path=%q err=%v", envPath, err)
	}

	if name, err := remote.StageComposeFile(ctx, "/stacks/demo", "compose.yml", "services: {}\n"); err != nil || name != "/stacks/demo|compose.yml|services: {}\n" {
		t.Fatalf("StageComposeFile failed: name=%q err=%v", name, err)
	}
	if backup, err := remote.ApplyComposeFile(ctx, "/stacks/demo", "compose.yml"); err != nil || backup != "/stacks/demo|compose.yml.bak" {
		t.Fatalf("ApplyComposeFile failed: backup=%q err=%v", backup, err)
	}

	// 2. Streaming RPCs (Action + ComposeUp + Logs)
	var actionLines []string
	err = remote.ProjectAction(ctx, &db.Project{Slug: "demo", WorkDir: "/stacks/demo"}, "restart", func(line string) {
		actionLines = append(actionLines, line)
	})
	if err != nil || len(actionLines) != 2 || actionLines[0] != "running restart on demo" {
		t.Fatalf("ProjectAction failed: lines=%v err=%v", actionLines, err)
	}

	var imageLines []string
	err = remote.PullImage(ctx, "ghcr.io/org/app:v1", &docker.RegistryAuth{Username: "reader"}, func(line string) {
		imageLines = append(imageLines, line)
	})
	if err != nil || len(imageLines) != 1 || imageLines[0] != "pulled ghcr.io/org/app:v1 as reader" {
		t.Fatalf("PullImage failed: lines=%v err=%v", imageLines, err)
	}

	var migrateLines []string
	err = remote.ComposeMigrate(ctx, &db.Project{Slug: "demo"}, "web", []string{"sh", "-c", "a b"}, nil, func(line string) {
		migrateLines = append(migrateLines, line)
	})
	if err != nil || len(migrateLines) != 1 || migrateLines[0] != `migrate demo web ["sh" "-c" "a b"]` {
		t.Fatalf("ComposeMigrate failed: lines=%v err=%v", migrateLines, err)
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

	// Git and image RPCs used by build deploys and rollbacks
	var gitLines []string
	onGitLine := func(line string) { gitLines = append(gitLines, line) }
	synced, err := remote.GitSync(ctx, gitrepo.SyncSpec{WorkDir: "/stacks/demo", RepoURL: "repo", Branch: "main", Token: "tok"}, onGitLine)
	if err != nil || synced.CommitHash != "repo@main" || synced.CommitMessage != "tok" {
		t.Fatalf("GitSync failed: res=%+v err=%v", synced, err)
	}
	if err := remote.GitCheckout(ctx, "/stacks/demo", "abc", onGitLine); err != nil {
		t.Fatalf("GitCheckout failed: %v", err)
	}
	if len(gitLines) != 2 || gitLines[0] != "syncing /stacks/demo" || gitLines[1] != "/stacks/demo@abc" {
		t.Fatalf("unexpected git output: %v", gitLines)
	}
	images, err := remote.ListComposeImages(ctx, &db.Project{Slug: "demo", WorkDir: "/stacks/demo", ComposeFile: "c.yml"})
	if err != nil || fmt.Sprint(images) != "[demo /stacks/demo c.yml]" {
		t.Fatalf("ListComposeImages failed: images=%v err=%v", images, err)
	}
	for ref, want := range map[string]bool{"app:present": true, "app:missing": false} {
		if got, err := remote.ImageExists(ctx, ref); err != nil || got != want {
			t.Fatalf("ImageExists(%s) = %v, %v; want %v", ref, got, err, want)
		}
	}
	if err := remote.TagImage(ctx, "a:1", "b:2"); err == nil || err.Error() != "tag a:1 -> b:2" {
		t.Fatalf("TagImage error not propagated: %v", err)
	}
	auth := docker.RegistryAuth{Host: "ghcr.io", Username: "me", Password: "pw"}
	if err := remote.RegistryLogin(ctx, auth); err == nil || err.Error() != "login me@ghcr.io with pw" {
		t.Fatalf("RegistryLogin did not reach the agent: %v", err)
	}
	var pullLines []string
	if err := remote.ComposePull(ctx, &db.Project{Slug: "demo"}, &auth, nil, func(line string) { pullLines = append(pullLines, line) }); err != nil {
		t.Fatalf("ComposePull: %v", err)
	}
	if fmt.Sprint(pullLines) != "[pull as me:pw pull complete]" {
		t.Fatalf("ComposePull did not receive the login: %v", pullLines)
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

// A worker may belong to someone else, so nothing secret about the project may reach it.
func TestStackSentToAgentHoldsNoSecrets(t *testing.T) {
	raw, err := json.Marshal(stackOf(&db.Project{
		ID: 7, Slug: "app", NodeID: 2, WorkDir: "/srv/app", ComposeFile: "c.yml",
		WebhookSecret: "leak", GitTokenEnc: "leak", RegistryPassEnc: "leak", GitRepoURL: "https://leak",
	}))
	if err != nil || strings.Contains(string(raw), "leak") {
		t.Fatalf("project sent to agent = %s, err %v", raw, err)
	}
}
