package docker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestImageReferences(t *testing.T) {
	for ref, want := range map[string][2]string{
		"ghcr.io/org/app:v1":                 {"ghcr.io/org/app", "v1"},
		"ghcr.io/org/app":                    {"ghcr.io/org/app", ""},
		"localhost:5000/app":                 {"localhost:5000/app", ""},
		"localhost:5000/app:v1@sha256:abcde": {"localhost:5000/app", "v1"},
		"app@sha256:abcde":                   {"app", ""},
	} {
		if repo, tag := SplitImageRef(ref); repo != want[0] || tag != want[1] {
			t.Errorf("SplitImageRef(%q) = %q, %q, want %v", ref, repo, tag, want)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"ghcr.io/org/app:latest", "ghcr.io/org/app:abc", true},
		{"org/app", "docker.io/org/app:v1", true},
		{"nginx", "docker.io/library/nginx:1", true},
		{"ghcr.io/org/app", "org/app", false},
		{"ghcr.io/org/app", "ghcr.io/org/app-worker", false},
	} {
		if got := SameRepository(c.a, c.b); got != c.want {
			t.Errorf("SameRepository(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestPickBuildService(t *testing.T) {
	const ref = "ghcr.io/org/app:abc"
	for name, c := range map[string]struct {
		services, service, image, err string
	}{
		"matching image wins":  {`"a":{"build":{}},"web":{"build":{},"image":"ghcr.io/org/app:latest"},"db":{"image":"postgres"}`, "web", "ghcr.io/org/app:latest", ""},
		"only one build":       {`"web":{"build":{}},"db":{"image":"postgres"}`, "web", "build-app-web", ""},
		"only one, other name": {`"web":{"build":{},"image":"local/app"}`, "web", "local/app", ""},
		"ambiguous":            {`"a":{"build":{}},"b":{"build":{}}`, "", "", "a, b all have a build section"},
		"nothing to build":     {`"web":{"image":"ghcr.io/org/app"}`, "", "", "no service with a build section"},
	} {
		service, image, err := pickBuildService([]byte(`{"services":{`+c.services+`}}`), "build-app", ref)
		if service != c.service || image != c.image || (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: got %q, %q, %v", name, service, image, err)
		}
	}
}

func TestBuildImageKeepsValuesOutOfImage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	base := ""
	for _, candidate := range []string{"alpine:3.21", "alpine:latest", "busybox:latest"} {
		if ImageExists(ctx, candidate) {
			base = candidate
			break
		}
	}
	if base == "" {
		t.Skip("docker or a small local image is unavailable")
	}
	dir := t.TempDir()
	for name, content := range map[string]string{
		"Dockerfile":         "FROM " + base + "\nARG FLAVOR\nRUN echo \"$FLAVOR\" > /flavor\nCOPY . /src\n",
		"docker-compose.yml": "services:\n  web:\n    build:\n      context: .\n      args:\n        FLAVOR: ${FLAVOR}\n    env_file: .env\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const ref = "dockpilot-test/build-image:abc"
	t.Cleanup(func() {
		_ = RemoveImage(context.Background(), ref)
		_ = RemoveImage(context.Background(), "dockpilot-build-test-web")
	})
	if err := BuildImage(ctx, BuildSpec{
		Name: "dockpilot-build-test", WorkDir: dir, ComposeFile: "docker-compose.yml", Ref: ref,
		Env: []EnvPair{{Key: "FLAVOR", Value: "a $b"}, {Key: "DB_PASSWORD", Value: "hunter2"}},
	}, nil); err != nil {
		t.Fatalf("BuildImage: %v", err)
	}
	out, err := exec.CommandContext(ctx, "docker", "run", "--rm", ref, "sh", "-c", "cat /flavor; grep -r hunter2 /src || echo clean").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "a $b\nclean" {
		t.Fatalf("image content = %q, err %v", out, err)
	}
}
