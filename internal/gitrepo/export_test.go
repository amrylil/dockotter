package gitrepo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExport(t *testing.T) {
	origin := filepath.Join(t.TempDir(), "origin")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", origin, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	commit := func(file, content string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(origin, file), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", ".")
		git("commit", "-m", content)
		return git("rev-parse", "HEAD")
	}
	if err := os.MkdirAll(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	git("init", "-b", "main")
	v1 := commit("VERSION", "v1")
	v2 := commit("VERSION", "v2")
	git("checkout", "-b", "staging")
	staging := commit("ONLY_STAGING", "s1")

	work := filepath.Join(t.TempDir(), "builds", "project-1")
	export := func(branch, commit, wantHash, wantVersion string) {
		t.Helper()
		res, err := Export(context.Background(), SyncSpec{WorkDir: work, RepoURL: origin, Branch: branch}, commit, nil)
		if err != nil {
			t.Fatalf("Export(%s, %q): %v", branch, commit, err)
		}
		raw, _ := os.ReadFile(filepath.Join(work, "VERSION"))
		if res.CommitHash != wantHash || string(raw) != wantVersion {
			t.Fatalf("Export(%s, %q) = %+v with VERSION %q, want %s %s", branch, commit, res, raw, wantHash, wantVersion)
		}
	}
	missing := func(name string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(work, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was left behind (stat err %v)", name, err)
		}
	}

	export("staging", "", staging, "v2")
	if err := os.WriteFile(filepath.Join(work, "leftover"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "VERSION"), []byte("edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	export("main", "", v2, "v2")
	missing("leftover")
	missing("ONLY_STAGING")
	export("main", v1, v1, "v1")

	// The branch was rewritten: a normal pull would refuse, a build must follow it.
	git("checkout", "main")
	git("reset", "--hard", v1)
	v3 := commit("VERSION", "v3")
	export("main", "", v3, "v3")

	for _, bad := range []string{"--orphan", strings.Repeat("a", 40)} {
		if _, err := Export(context.Background(), SyncSpec{WorkDir: work, RepoURL: origin, Branch: "main"}, bad, nil); err == nil {
			t.Errorf("Export of commit %q succeeded", bad)
		}
	}
}
