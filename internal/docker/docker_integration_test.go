package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func pickCachedTestImage(ctx context.Context, cli *Client) (string, bool) {
	candidates := []string{"redis:7-alpine", "alpine:3.20", "busybox:latest"}
	for _, img := range candidates {
		if _, err := cli.Raw().ImageInspect(ctx, img); err == nil {
			return img, true
		}
	}
	return "", false
}

func TestDockerComposeLifecycleIntegration(t *testing.T) {
	cli, err := NewClient()
	if err != nil {
		t.Skipf("docker client init failed: %v", err)
	}
	defer func() { _ = cli.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if err := cli.Ping(ctx); err != nil {
		t.Skipf("docker daemon unavailable: %v", err)
	}

	imageRef, ok := pickCachedTestImage(ctx, cli)
	if !ok {
		t.Skip("no cached lightweight test image (redis:7-alpine / alpine:3.20 / busybox:latest) found locally")
	}

	workDir := t.TempDir()
	composeBody := fmt.Sprintf(`services:
  app:
    image: %s
    command: ["sh", "-c", "sleep 300"]
    environment:
      - TEST_VAR=${TEST_VAR}
`, imageRef)
	if err := os.WriteFile(filepath.Join(workDir, "docker-compose.yml"), []byte(composeBody), 0o644); err != nil {
		t.Fatalf("write docker-compose.yml: %v", err)
	}

	if _, err := WriteEnvFileAtomic(workDir, []EnvPair{
		{Key: "TEST_VAR", Value: "hello-dockpilot"},
	}); err != nil {
		t.Fatalf("WriteEnvFileAtomic: %v", err)
	}

	slug := fmt.Sprintf("dockpilot-test-%d", time.Now().UnixNano())
	spec := ComposeSpec{
		ProjectSlug: slug,
		WorkDir:     workDir,
		ComposeFile: "docker-compose.yml",
	}

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanCancel()
		_ = ComposeDown(cleanCtx, spec, true, nil)
	})

	if err := ComposeUp(ctx, spec, true, nil); err != nil {
		t.Fatalf("ComposeUp failed: %v", err)
	}

	containers, err := cli.ListProjectContainers(ctx, slug)
	if err != nil {
		t.Fatalf("ListProjectContainers failed: %v", err)
	}
	if len(containers) != 1 {
		t.Fatalf("expected 1 container, got %d", len(containers))
	}
	if containers[0].Service != "app" || containers[0].State != "running" {
		t.Fatalf("unexpected container state: %+v", containers[0])
	}

	isActive := func() bool {
		t.Helper()
		active, err := cli.ListActiveContainers(ctx)
		if err != nil {
			t.Fatalf("ListActiveContainers failed: %v", err)
		}
		return slices.ContainsFunc(active, func(c ContainerInfo) bool {
			return c.ID == containers[0].ID && c.ComposeProject == slug
		})
	}
	if !isActive() {
		t.Fatal("running container is not listed as active")
	}

	if err := RunProjectAction(ctx, spec, "stop", nil); err != nil {
		t.Fatalf("RunProjectAction(stop) failed: %v", err)
	}
	stopped, err := cli.ListProjectContainers(ctx, slug)
	if err != nil {
		t.Fatalf("ListProjectContainers after stop failed: %v", err)
	}
	if len(stopped) != 1 || stopped[0].State != "exited" {
		t.Fatalf("expected exited state after stop, got %+v", stopped)
	}
	if isActive() {
		t.Fatal("stopped container is still listed as active")
	}

	if err := RunProjectAction(ctx, spec, "start", nil); err != nil {
		t.Fatalf("RunProjectAction(start) failed: %v", err)
	}
	started, err := cli.ListProjectContainers(ctx, slug)
	if err != nil {
		t.Fatalf("ListProjectContainers after start failed: %v", err)
	}
	if len(started) != 1 || started[0].State != "running" {
		t.Fatalf("expected running state after start, got %+v", started)
	}

	if err := RunProjectAction(ctx, spec, "restart", nil); err != nil {
		t.Fatalf("RunProjectAction(restart) failed: %v", err)
	}
	restarted, err := cli.ListProjectContainers(ctx, slug)
	if err != nil {
		t.Fatalf("ListProjectContainers after restart failed: %v", err)
	}
	if len(restarted) != 1 || restarted[0].State != "running" {
		t.Fatalf("expected running state after restart, got %+v", restarted)
	}
}
