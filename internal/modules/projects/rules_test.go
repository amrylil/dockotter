package projects

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
)

func ptr[T any](v T) *T { return &v }

func TestBuildDefaults(t *testing.T) {
	base := t.TempDir()
	p, err := build(Input{Name: " Aplikasi Pajak ", DeployMode: "pull", WorkDir: filepath.Join(base, "app")}, db.Project{}, base)
	if err != nil {
		t.Fatal(err)
	}
	want := db.Project{
		Name: "Aplikasi Pajak", Slug: "aplikasi-pajak", DeployMode: "pull", WorkDir: filepath.Join(base, "app"),
		ComposeFile: "docker-compose.yml", GitBranch: "main", LogParserType: "plain", NodeID: 1,
	}
	if *p != want {
		t.Fatalf("got  %+v\nwant %+v", *p, want)
	}
}

func TestBuildKeepsWhatIsOmitted(t *testing.T) {
	base := t.TempDir()
	existing := db.Project{
		ID: 7, WebhookSecret: "hook", GitTokenEnc: "git", RegistryPassEnc: "reg", RegistryID: 3, NodeID: 2,
		MigrateService: "app", MigrateCommand: "php artisan migrate",
	}
	in := Input{Name: "App", DeployMode: "build", WorkDir: base}

	p, err := build(in, existing, base)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 7 || p.WebhookSecret != "hook" || p.GitTokenEnc != "git" || p.RegistryPassEnc != "reg" ||
		p.RegistryID != 3 || p.NodeID != 2 || p.MigrateService != "app" || p.MigrateCommand != "php artisan migrate" {
		t.Fatalf("lost a value: %+v", *p)
	}

	in.RegistryID, in.MigrateService, in.MigrateCommand, in.NodeID = ptr(int64(0)), ptr(""), ptr(""), 1
	if p, err = build(in, existing, base); err != nil {
		t.Fatal(err)
	}
	if p.RegistryID != 0 || p.NodeID != 1 || p.MigrateService != "" || p.MigrateCommand != "" {
		t.Fatalf("did not clear a value: %+v", *p)
	}
}

func TestBuildRefuses(t *testing.T) {
	base := t.TempDir()
	for message, change := range map[string]func(*Input){
		"name is required":                                                         func(in *Input) { in.Name = " " },
		"slug must match ^[a-z0-9][a-z0-9-]{0,62}$":                                func(in *Input) { in.Slug = "Not OK" },
		"deploy_mode must be one of: build, pull, upload":                          func(in *Input) { in.DeployMode = "" },
		"invalid work_dir: path must be absolute":                                  func(in *Input) { in.WorkDir = "app" },
		"invalid work_dir: path \"/etc\" must be inside \"" + base + "\"":          func(in *Input) { in.WorkDir = "/etc" },
		"compose_file cannot escape work_dir":                                      func(in *Input) { in.ComposeFile = "../x.yml" },
		"log_parser_type must be one of: plain, laravel, json":                     func(in *Input) { in.LogParserType = "xml" },
		"invalid custom_log_path: path \"/etc/x\" must be inside \"" + base + "\"": func(in *Input) { in.CustomLogPath = "/etc/x" },
		"migrate_service and migrate_command must be set together":                 func(in *Input) { in.MigrateService = ptr("app") },
		"migrate_service must be the name of a service in the Compose file": func(in *Input) {
			in.MigrateService, in.MigrateCommand = ptr("--rm"), ptr("migrate")
		},
	} {
		in := Input{Name: "App", DeployMode: "pull", WorkDir: base}
		change(&in)
		_, err := build(in, db.Project{}, base)
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid || appErr.Message != message {
			t.Errorf("want %q, got %v", message, err)
		}
	}
}

func TestCheckImage(t *testing.T) {
	for _, tc := range []struct {
		mode, image string
		ok          bool
	}{
		{"build", "ghcr.io/org/app", true},
		{"build", "", false},
		{"build", "docker.io/org/app", false},
		{"pull", "", true},
		{"pull", "org/app", false},
		{"upload", "app:latest", true},
	} {
		if err := checkImage(&db.Project{DeployMode: tc.mode, ImageRef: tc.image}, "ghcr.io"); (err == nil) != tc.ok {
			t.Errorf("%s %q: %v", tc.mode, tc.image, err)
		}
	}
}
