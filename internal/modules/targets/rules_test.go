package targets

import (
	"path/filepath"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

func ptr[T any](v T) *T { return &v }

const (
	tunnel = "6ff42ae2-765d-4adf-8112-31c55c1551ef"
	zone   = "0123456789abcdef0123456789abcdef"
)

func apply(in Input, base db.Target, dir string) (*db.Target, error) {
	placed, err := place(in, base)
	if err != nil {
		return nil, err
	}
	return configure(in, placed, dir)
}

func TestNewTargetFollowsTheProject(t *testing.T) {
	dir := t.TempDir()
	project := &db.Project{ID: 3, NodeID: 1, Slug: "app", WorkDir: filepath.Join(dir, "app"), ComposeFile: "compose.yml"}
	got, err := apply(Input{Name: " Pemda A ", NodeID: 2}, newTarget(project), dir)
	if err != nil {
		t.Fatal(err)
	}
	want := db.Target{
		ProjectID: 3, Name: "Pemda A", NodeID: 2, Branch: "main", WorkDir: project.WorkDir,
		ComposeFile: "compose.yml", ComposeName: "app", MigrateMode: db.MigrateOff,
	}
	if *got != want {
		t.Fatalf("got  %+v\nwant %+v", *got, want)
	}
}

func TestTunnelFollowsItsServer(t *testing.T) {
	dir := t.TempDir()
	base := db.Target{
		Name: "a", NodeID: 2, Branch: "main", ComposeFile: "compose.yml", ComposeName: "app",
		MigrateMode: db.MigrateOff, TunnelID: tunnel, ZoneID: zone,
	}
	for _, tc := range []struct {
		name       string
		in         Input
		tunnel, zo string
	}{
		{"omitted keeps both", Input{}, tunnel, zone},
		{"empty clears both", Input{TunnelID: ptr(""), ZoneID: ptr("")}, "", ""},
		{"another server drops the tunnel", Input{NodeID: 3}, "", zone},
		{"another server with its tunnel", Input{NodeID: 3, TunnelID: ptr(" 6FF42AE2-765d-4adf-8112-31c55c1551ef")}, tunnel, zone},
	} {
		got, err := apply(tc.in, base, dir)
		if err != nil || got.TunnelID != tc.tunnel || got.ZoneID != tc.zo {
			t.Errorf("%s: got %+v, %v", tc.name, got, err)
		}
	}
}

func TestRulesRefuse(t *testing.T) {
	dir := t.TempDir()
	base := db.Target{Name: "a", NodeID: 1, Branch: "main", ComposeFile: "compose.yml", ComposeName: "app", MigrateMode: db.MigrateOff}
	for name, in := range map[string]Input{
		"branch as an option": {Branch: "--upload-pack=x"},
		"branch with a space": {Branch: "a b"},
		"work_dir outside":    {WorkDir: "/etc"},
		"compose file path":   {ComposeFile: "../compose.yml"},
		"compose name":        {ComposeName: "Not OK"},
		"migrate mode":        {MigrateMode: "always"},
		"tunnel":              {TunnelID: ptr("x")},
		"zone":                {ZoneID: ptr("x")},
	} {
		if _, err := apply(in, base, dir); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	base.Name = ""
	if _, err := apply(Input{}, base, dir); err == nil {
		t.Error("no name: accepted")
	}
}

func TestCheckPrimary(t *testing.T) {
	existing := db.Target{Name: "Utama", NodeID: 1, Branch: "main", IsPrimary: true}
	changed := existing
	changed.Name, changed.MigrateMode, changed.TunnelID, changed.ZoneID = "Panel", db.MigrateAuto, tunnel, zone
	if err := checkPrimary(existing, changed); err != nil {
		t.Fatal(err)
	}
	changed.Branch = "staging"
	if checkPrimary(existing, changed) == nil {
		t.Fatal("the branch of a primary target must follow its project")
	}
}
