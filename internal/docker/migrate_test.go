package docker

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSplitCommand(t *testing.T) {
	for line, want := range map[string][]string{
		"php artisan migrate --force":  {"php", "artisan", "migrate", "--force"},
		"  a\tb\n c ":                  {"a", "b", "c"},
		`sh -c "a && echo \"$X\" \n"`:  {"sh", "-c", `a && echo "$X" \n`},
		`sh -c 'it\s "raw" $X'`:        {"sh", "-c", `it\s "raw" $X`},
		`a\ b --x="1 2"'3' "" c`:       {"a b", "--x=1 23", "", "c"},
		"":                             nil,
		`migrate --path=database/ätud`: {"migrate", "--path=database/ätud"},
	} {
		if got, err := SplitCommand(line); err != nil || !slices.Equal(got, want) {
			t.Errorf("SplitCommand(%q) = %q, %v; want %q", line, got, err, want)
		}
	}
	for _, line := range []string{`sh -c "a`, `it's`, `a \`} {
		if got, err := SplitCommand(line); err == nil {
			t.Errorf("SplitCommand(%q) = %q, want an error", line, got)
		}
	}
}

func TestComposeMigrateWithDocker(t *testing.T) {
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
	image, ok := pickCachedTestImage(ctx, cli)
	if !ok {
		t.Skip("no cached lightweight test image found locally")
	}

	dir := t.TempDir()
	compose := fmt.Sprintf(`services:
  app:
    image: %s
    container_name: ${NAME}
    env_file: .env
    entrypoint: ["env"]
    command: ["sleep", "300"]
    init: true
`, image)
	slug := fmt.Sprintf("dockpilot-mig-%d", time.Now().UnixNano())
	for name, body := range map[string]string{"docker-compose.yml": compose, ".env": "NAME=" + slug + "\nREGION=pemda a\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	spec := ComposeSpec{ProjectSlug: slug, WorkDir: dir}
	name := "dockpilot-migrate-" + slug
	t.Cleanup(func() {
		clean, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = exec.CommandContext(clean, "docker", "rm", "-f", name).Run()
		_ = ComposeDown(clean, spec, true, nil)
	})
	if err := ComposeUp(ctx, spec, true, nil); err != nil {
		t.Fatalf("ComposeUp: %v", err)
	}

	run := func(ctx context.Context, script string, onLine func(string)) error {
		return ComposeMigrate(ctx, spec, "app", []string{"sh", "-c", script}, onLine)
	}
	var lines []string
	collect := func(line string) { lines = append(lines, line) }
	if err := run(ctx, `echo "region is $REGION"`, collect); err != nil || !slices.Contains(lines, "region is pemda a") {
		t.Fatalf("migration next to the running stack: %v, output %q", err, lines)
	}
	if err := run(ctx, "echo no such table >&2; exit 3", nil); err == nil || err.Error() != "exit status 3: no such table" {
		t.Fatalf("failing migration = %v", err)
	}

	// Losing the panel or agent must not cut a migration off, and nothing else may start meanwhile.
	runCtx, interrupt := context.WithCancel(ctx)
	defer interrupt()
	err = run(runCtx, "echo started; sleep 5; exit 0", func(line string) {
		if line == "started" {
			interrupt()
		}
	})
	if err == nil {
		t.Fatal("interrupted migration reported success")
	}
	if err := run(ctx, "true", nil); err == nil || !strings.Contains(err.Error(), "still running in container "+name) {
		t.Fatalf("second migration = %v, want it refused while the first runs", err)
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		if exec.CommandContext(ctx, "docker", "container", "inspect", name).Run() != nil {
			break // finished and removed itself
		}
		if time.Now().After(deadline) {
			t.Fatal("the interrupted migration never finished")
		}
	}

	// A container left behind before it started does not block later migrations.
	if out, err := exec.CommandContext(ctx, "docker", "create", "--name", name, image).CombinedOutput(); err != nil {
		t.Fatalf("docker create: %v %s", err, out)
	}
	if err := run(ctx, "true", nil); err != nil {
		t.Fatalf("migration after a leftover container: %v", err)
	}
}
