package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/amrylil/dockpilot/internal/modules/files"
)

func TestDirectoryBrowserAPI(t *testing.T) {
	env := setupTestEnv(t)

	// Unauthenticated request must fail.
	unauthRec := env.doRequest(t, http.MethodGet, "/api/fs/dirs", nil)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauthRec.Code)
	}

	cookie := env.loginAsAdmin(t)
	baseDir := env.cfg.AllowedBaseDir

	// Prepare directory fixtures.
	appA := filepath.Join(baseDir, "zeta-app")
	appB := filepath.Join(baseDir, "alpha-app")
	nested := filepath.Join(appB, "backend")
	hidden := filepath.Join(baseDir, ".hidden")
	for _, dir := range []string{appA, appB, nested, hidden} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(appA, "docker-compose.yml"), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatalf("write compose file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(nested, "compose.yaml"), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatalf("write nested compose file: %v", err)
	}
	// Regular file at baseDir must not appear in entries.
	if err := os.WriteFile(filepath.Join(baseDir, "README.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	// Symlink escaping baseDir must be hidden.
	outsideDir := t.TempDir()
	if err := os.Symlink(outsideDir, filepath.Join(baseDir, "escape-link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	// 1. Default list returns sorted visible subdirectories without README.txt or escape-link.
	rec := env.doRequest(t, http.MethodGet, "/api/fs/dirs", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/fs/dirs = %d (%s)", rec.Code, rec.Body.String())
	}
	var list files.Listing
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if !list.Exists || list.CurrentPath != baseDir || list.ParentPath != "" {
		t.Fatalf("unexpected root list metadata: %+v", list)
	}
	if len(list.Entries) != 2 {
		t.Fatalf("expected 2 entries (alpha-app, zeta-app), got %d: %+v", len(list.Entries), list.Entries)
	}
	if list.Entries[0].Name != "alpha-app" || list.Entries[0].HasCompose {
		t.Fatalf("unexpected first entry: %+v", list.Entries[0])
	}
	if list.Entries[1].Name != "zeta-app" || !list.Entries[1].HasCompose || list.Entries[1].ComposeFile != "docker-compose.yml" {
		t.Fatalf("unexpected second entry: %+v", list.Entries[1])
	}

	// 2. show_hidden=true reveals .hidden.
	hiddenRec := env.doRequest(t, http.MethodGet, "/api/fs/dirs?show_hidden=true", nil, cookie)
	if hiddenRec.Code != http.StatusOK {
		t.Fatalf("GET show_hidden = %d", hiddenRec.Code)
	}
	var hiddenList files.Listing
	if err := json.Unmarshal(hiddenRec.Body.Bytes(), &hiddenList); err != nil {
		t.Fatalf("decode hidden list: %v", err)
	}
	if len(hiddenList.Entries) != 3 || hiddenList.Entries[0].Name != ".hidden" {
		t.Fatalf("expected .hidden in entries, got %+v", hiddenList.Entries)
	}

	// 3. Nested directory returns parent_path and detects compose.yaml.
	nestedRec := env.doRequest(t, http.MethodGet, "/api/fs/dirs?path="+url.QueryEscape(nested), nil, cookie)
	if nestedRec.Code != http.StatusOK {
		t.Fatalf("GET nested = %d (%s)", nestedRec.Code, nestedRec.Body.String())
	}
	var nestedList files.Listing
	if err := json.Unmarshal(nestedRec.Body.Bytes(), &nestedList); err != nil {
		t.Fatalf("decode nested list: %v", err)
	}
	if nestedList.ParentPath != appB || nestedList.ComposeFile != "compose.yaml" {
		t.Fatalf("unexpected nested list: %+v", nestedList)
	}

	// 4. Reject traversal & outside paths.
	for _, bad := range []string{outsideDir, filepath.Join(baseDir, "..", "etc"), "relative/path"} {
		badRec := env.doRequest(t, http.MethodGet, "/api/fs/dirs?path="+url.QueryEscape(bad), nil, cookie)
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %q, got %d (%s)", bad, badRec.Code, badRec.Body.String())
		}
	}

	// 5. Reject symlink pointing outside directly as path.
	linkRec := env.doRequest(t, http.MethodGet, "/api/fs/dirs?path="+url.QueryEscape(filepath.Join(baseDir, "escape-link")), nil, cookie)
	if linkRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for escaping symlink, got %d", linkRec.Code)
	}

	// 6. Create folder succeeds, duplicate conflicts, bad names rejected.
	createRec := env.doRequest(t, http.MethodPost, "/api/fs/dirs", map[string]any{
		"parent_path": baseDir,
		"name":        "new-service",
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/fs/dirs = %d (%s)", createRec.Code, createRec.Body.String())
	}
	var created files.Folder
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.Path != filepath.Join(baseDir, "new-service") {
		t.Fatalf("unexpected created path: %s", created.Path)
	}

	dupRec := env.doRequest(t, http.MethodPost, "/api/fs/dirs", map[string]any{
		"parent_path": baseDir,
		"name":        "new-service",
	}, cookie)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate, got %d (%s)", dupRec.Code, dupRec.Body.String())
	}

	for _, badName := range []string{"", ".", "..", "a/b", `a\b`} {
		badRec := env.doRequest(t, http.MethodPost, "/api/fs/dirs", map[string]any{
			"parent_path": baseDir,
			"name":        badName,
		}, cookie)
		if badRec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for folder name %q, got %d", badName, badRec.Code)
		}
	}

	// 7. Missing non-base directory returns 404; file path returns 400.
	missRec := env.doRequest(t, http.MethodGet, "/api/fs/dirs?path="+url.QueryEscape(filepath.Join(baseDir, "missing")), nil, cookie)
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 missing dir, got %d", missRec.Code)
	}
	fileRec := env.doRequest(t, http.MethodGet, "/api/fs/dirs?path="+url.QueryEscape(filepath.Join(baseDir, "README.txt")), nil, cookie)
	if fileRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for file path, got %d", fileRec.Code)
	}
}

func TestDirectoryBrowserMissingBaseDir(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)
	missingBase := filepath.Join(t.TempDir(), "not-created-yet")
	env.cfg.AllowedBaseDir = missingBase

	rec := env.doRequest(t, http.MethodGet, "/api/fs/dirs", nil, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for missing base dir, got %d (%s)", rec.Code, rec.Body.String())
	}
	var list files.Listing
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if list.Exists || list.CurrentPath != missingBase || len(list.Entries) != 0 {
		t.Fatalf("unexpected missing base response: %+v", list)
	}

	// Creating a subfolder initializes the missing base dir automatically.
	createRec := env.doRequest(t, http.MethodPost, "/api/fs/dirs", map[string]any{
		"parent_path": missingBase,
		"name":        "first-app",
	}, cookie)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating under missing base, got %d (%s)", createRec.Code, createRec.Body.String())
	}
}
