package docker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposeFileFromGit(t *testing.T) {
	// Neither the work directory nor the folder in it exists yet.
	workDir := filepath.Join(t.TempDir(), "shop")
	const name = "deploy/compose.yml"
	path := filepath.Join(workDir, name)

	deploy := func(content string) (backup string) {
		t.Helper()
		before, _ := os.ReadFile(path)
		staged, err := StageComposeFile(workDir, name, content)
		if err != nil {
			t.Fatalf("StageComposeFile: %v", err)
		}
		if filepath.Dir(staged) != "deploy" {
			t.Fatalf("staged as %s, which changes what relative paths mean", staged)
		}
		if after, _ := os.ReadFile(path); string(after) != string(before) {
			t.Fatal("staging changed the file in use")
		}
		if backup, err = ApplyComposeFile(workDir, name); err != nil {
			t.Fatalf("ApplyComposeFile: %v", err)
		}
		got, err := os.ReadFile(path)
		if err != nil || !strings.HasPrefix(string(got), "# Written by Dockotter") || !strings.HasSuffix(string(got), "\n"+content) {
			t.Fatalf("Compose file = %q, %v", got, err)
		}
		if _, err := os.Stat(filepath.Join(workDir, staged)); !os.IsNotExist(err) {
			t.Fatalf("the staged file is still there: %v", err)
		}
		return backup
	}
	kept := func(backup, want string) {
		t.Helper()
		if got, err := os.ReadFile(filepath.Join(workDir, backup)); err != nil || string(got) != want {
			t.Fatalf("backup %q = %q, %v, want %q", backup, got, err, want)
		}
	}

	if backup := deploy("v1\n"); backup != "" {
		t.Fatalf("first deployment backed up %q", backup)
	}
	if backup := deploy("v2\n"); backup != "" {
		t.Fatalf("an unchanged file from Git was backed up as %q", backup)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v, want 0600", info.Mode(), err)
	}

	edited, _ := os.ReadFile(path)
	edited = append(edited, "# hotfix\n"...)
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	kept(deploy("v3\n"), string(edited))

	if err := os.WriteFile(path, []byte("services: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	kept(deploy(""), "services: {}\n")
}
