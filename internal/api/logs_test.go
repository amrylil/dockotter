package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/runner"
)

type sseFrame struct {
	Event string
	Data  string
}

func readSSEFrames(t *testing.T, resp *http.Response, maxFrames int, stopOnDone bool) []sseFrame {
	t.Helper()
	var frames []sseFrame
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var curEvent string
	var curData []string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if len(curData) > 0 || curEvent != "" {
				frame := sseFrame{
					Event: curEvent,
					Data:  strings.Join(curData, "\n"),
				}
				frames = append(frames, frame)
				curEvent = ""
				curData = nil
				if (stopOnDone && frame.Event == "done") || (maxFrames > 0 && len(frames) >= maxFrames) {
					return frames
				}
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if val, ok := strings.CutPrefix(line, "event: "); ok {
			curEvent = strings.TrimSpace(val)
		} else if val, ok := strings.CutPrefix(line, "data: "); ok {
			curData = append(curData, val)
		}
	}
	return frames
}

func loginOverHTTP(t *testing.T, baseURL, user, pass string) []*http.Cookie {
	t.Helper()
	payload := fmt.Sprintf(`{"username":%q,"password":%q}`, user, pass)
	resp, err := http.Post(baseURL+"/api/auth/login", "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("HTTP login failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTP login status %d", resp.StatusCode)
	}
	return resp.Cookies()
}

func TestDeploymentLogStreamReplayAndLive(t *testing.T) {
	env := setupTestEnv(t)
	mockExec := &mockRunnerExecutor{
		LocalExecutor: *executor.NewLocalExecutor(nil, metrics.NewCollector(env.cfg.DataDir, time.Second)),
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runnerMgr := runner.NewManager(env.db, env.cfg, mockExec, logger)
	runnerMgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = runnerMgr.Shutdown(context.Background()) })
	env.srv = NewServer(env.db, env.cfg, mockExec, runnerMgr, logger)

	ts := httptest.NewServer(env.srv.Router())
	defer ts.Close()
	cookies := loginOverHTTP(t, ts.URL, env.cfg.AdminUser, env.cfg.AdminPass)

	proj, err := db.CreateProject(context.Background(), env.db, &db.Project{
		Name:          "SSE Build App",
		Slug:          "sse-build-app",
		DeployMode:    "pull",
		WorkDir:       filepath.Join(env.allowedBase, "sse-build-app"),
		WebhookSecret: "secret",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	// 1. Finished deployment replay.
	finishedLogPath := filepath.Join(env.cfg.DataDir, "logs", "finished.log")
	_ = os.WriteFile(finishedLogPath, []byte("[2026-12-19T00:00:00Z] step 1 ok\n[2026-12-19T00:00:01Z] ERROR: step 2 failed\n"), 0o640)
	finDep, err := db.CreateDeployment(context.Background(), env.db, &db.Deployment{
		ProjectID:   proj.ID,
		TriggerType: "manual",
		DeployMode:  "pull",
		Status:      "failed",
		LogFilePath: finishedLogPath,
	})
	if err != nil {
		t.Fatalf("CreateDeployment finished: %v", err)
	}

	ctx1, cancel1 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel1()
	req1, _ := http.NewRequestWithContext(ctx1, http.MethodGet, fmt.Sprintf("%s/api/deployments/%d/logs/stream", ts.URL, finDep.ID), nil)
	for _, c := range cookies {
		req1.AddCookie(c)
	}
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("SSE replay request failed: %v", err)
	}
	defer func() { _ = resp1.Body.Close() }()

	if ct := resp1.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}
	if buf := resp1.Header.Get("X-Accel-Buffering"); buf != "no" {
		t.Fatalf("expected X-Accel-Buffering=no, got %q", buf)
	}

	frames1 := readSSEFrames(t, resp1, 10, true)
	if len(frames1) != 3 || frames1[0].Event != "log" || frames1[1].Event != "log" || frames1[2].Event != "done" {
		t.Fatalf("unexpected replay frames: %+v", frames1)
	}

	// 2. Active deployment backlog + live streaming without duplication.
	activeLogPath := filepath.Join(env.cfg.DataDir, "logs", "active.log")
	activeDep, err := db.CreateDeployment(context.Background(), env.db, &db.Deployment{
		ProjectID:   proj.ID,
		TriggerType: "manual",
		DeployMode:  "pull",
		Status:      "running",
		LogFilePath: activeLogPath,
	})
	if err != nil {
		t.Fatalf("CreateDeployment active: %v", err)
	}
	depLogger, err := runner.NewDeploymentLogger(activeDep.ID, activeLogPath, runnerMgr.Broker())
	if err != nil {
		t.Fatalf("NewDeploymentLogger: %v", err)
	}
	depLogger.Log("backlog line 1")

	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	req2, _ := http.NewRequestWithContext(ctx2, http.MethodGet, fmt.Sprintf("%s/api/deployments/%d/logs/stream", ts.URL, activeDep.ID), nil)
	for _, c := range cookies {
		req2.AddCookie(c)
	}
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("SSE active request failed: %v", err)
	}
	defer func() { _ = resp2.Body.Close() }()

	go func() {
		time.Sleep(100 * time.Millisecond)
		depLogger.Log("live line 2")
		_ = db.UpdateDeploymentStatus(context.Background(), env.db, activeDep.ID, "success", true)
		_ = depLogger.Close()
	}()

	frames2 := readSSEFrames(t, resp2, 10, true)
	if len(frames2) != 3 || frames2[2].Event != "done" {
		t.Fatalf("expected 2 log frames + 1 done frame, got %+v", frames2)
	}
	if !strings.Contains(frames2[0].Data, "backlog line 1") || !strings.Contains(frames2[1].Data, "live line 2") {
		t.Fatalf("unexpected active stream frames: %+v", frames2)
	}
}

func TestAppLogStreamLaravelSSE(t *testing.T) {
	env := setupTestEnv(t)
	ts := httptest.NewServer(env.srv.Router())
	defer ts.Close()
	cookies := loginOverHTTP(t, ts.URL, env.cfg.AdminUser, env.cfg.AdminPass)

	workDir := filepath.Join(env.allowedBase, "laravel-sse")
	logDir := filepath.Join(workDir, "storage", "logs")
	_ = os.MkdirAll(logDir, 0o750)
	logFile := filepath.Join(logDir, "laravel.log")
	content := strings.Join([]string{
		"[2026-12-19 00:05:00] production.INFO: Healthcheck ok",
		"[2026-12-19 00:05:01] production.ERROR: Unhandled exception",
		"#0 /var/www/app/Handler.php(42): render()",
		"#1 /var/www/app/Kernel.php(12): handle()",
		"",
	}, "\n")
	if err := os.WriteFile(logFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write laravel.log: %v", err)
	}

	proj, err := db.CreateProject(context.Background(), env.db, &db.Project{
		Name:          "Laravel SSE",
		Slug:          "laravel-sse",
		DeployMode:    "build",
		WorkDir:       workDir,
		WebhookSecret: "sec",
		CustomLogPath: logFile,
		LogParserType: "laravel",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/projects/%d/applog/stream?filter=error&follow=false", ts.URL, proj.ID), nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE applog request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	frames := readSSEFrames(t, resp, 5, true)
	if len(frames) != 2 || frames[0].Event != "log" || frames[1].Event != "done" {
		t.Fatalf("expected 1 error event + 1 done event, got %+v", frames)
	}

	var ev logtail.LogEvent
	if err := json.Unmarshal([]byte(frames[0].Data), &ev); err != nil {
		t.Fatalf("decode log event: %v", err)
	}
	if ev.Level != "ERROR" || !ev.IsError || !strings.Contains(ev.Stacktrace, "#1 /var/www/app/Kernel.php(12)") {
		t.Fatalf("unexpected structured Laravel SSE event: %+v", ev)
	}
}

func TestContainerLogStreamWithDockerSSE(t *testing.T) {
	cli, err := docker.NewClient()
	if err != nil {
		t.Skipf("docker client init failed: %v", err)
	}
	defer func() { _ = cli.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := cli.Ping(ctx); err != nil {
		t.Skipf("docker daemon unavailable: %v", err)
	}

	var imageRef string
	for _, candidate := range []string{"redis:7-alpine", "alpine:3.20", "busybox:latest"} {
		if _, inspectErr := cli.Raw().ImageInspect(ctx, candidate); inspectErr == nil {
			imageRef = candidate
			break
		}
	}
	if imageRef == "" {
		t.Skip("no cached lightweight test image found locally")
	}

	env := setupTestEnv(t)
	collector := metrics.NewCollector(env.cfg.DataDir, time.Second)
	localExec := executor.NewLocalExecutor(cli, collector)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	runnerMgr := runner.NewManager(env.db, env.cfg, localExec, logger)
	runnerMgr.SetVerifyWindow(200 * time.Millisecond)
	t.Cleanup(func() { _ = runnerMgr.Shutdown(context.Background()) })
	env.srv = NewServer(env.db, env.cfg, localExec, runnerMgr, logger)

	slug := fmt.Sprintf("dockpilot-test-logs-%d", time.Now().UnixNano())
	workDir := filepath.Join(env.allowedBase, slug)
	_ = os.MkdirAll(workDir, 0o750)
	composeBody := fmt.Sprintf(`services:
  app:
    image: %s
    command: ["sh", "-c", "echo 'INFO boot ok'; echo 'ERROR db timeout' >&2; sleep 30"]
`, imageRef)
	_ = os.WriteFile(filepath.Join(workDir, "docker-compose.yml"), []byte(composeBody), 0o644)

	spec := docker.ComposeSpec{ProjectSlug: slug, WorkDir: workDir, ComposeFile: "docker-compose.yml"}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		_ = docker.ComposeDown(cleanCtx, spec, true, nil)
	})

	proj, err := db.CreateProject(ctx, env.db, &db.Project{
		Name:          "Container Log SSE",
		Slug:          slug,
		DeployMode:    "pull",
		WorkDir:       workDir,
		WebhookSecret: "sec",
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	if err := docker.ComposeUp(ctx, spec, true, nil); err != nil {
		t.Fatalf("ComposeUp failed: %v", err)
	}

	containers, err := cli.ListProjectContainers(ctx, slug)
	if err != nil || len(containers) != 1 {
		t.Fatalf("expected 1 running container, got %+v (err=%v)", containers, err)
	}
	cid := containers[0].ShortID

	ts := httptest.NewServer(env.srv.Router())
	defer ts.Close()
	cookies := loginOverHTTP(t, ts.URL, env.cfg.AdminUser, env.cfg.AdminPass)

	// Container belonging to another project (or unknown ID) must be rejected with 404.
	reqBad, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/api/projects/%d/containers/nonexistent-id/logs/stream", ts.URL, proj.ID), nil)
	for _, c := range cookies {
		reqBad.AddCookie(c)
	}
	respBad, err := http.DefaultClient.Do(reqBad)
	if err != nil {
		t.Fatalf("bad container request failed: %v", err)
	}
	_ = respBad.Body.Close()
	if respBad.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for foreign/unknown container, got %d", respBad.StatusCode)
	}

	// Stream with filter=error and follow=false (non-TTY stdcopy demux check).
	reqCtx, reqCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer reqCancel()
	req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, fmt.Sprintf("%s/api/projects/%d/containers/%s/logs/stream?filter=error&follow=false", ts.URL, proj.ID, cid), nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE container log request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()

	frames := readSSEFrames(t, resp, 10, true)
	if len(frames) < 2 || frames[0].Event != "log" || frames[len(frames)-1].Event != "done" {
		t.Fatalf("unexpected container SSE frames: %+v", frames)
	}
	var ev logtail.LogEvent
	if err := json.Unmarshal([]byte(frames[0].Data), &ev); err != nil {
		t.Fatalf("decode container log event: %v", err)
	}
	if ev.Stream != "stderr" || !strings.Contains(ev.Message, "ERROR db timeout") || !ev.IsError {
		t.Fatalf("unexpected demuxed stderr event: %+v", ev)
	}
}
