package uploads

import (
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

func TestCheckInit(t *testing.T) {
	for name, want := range map[string]string{"app.tar": ".tar", "App.TAR.GZ": ".tar.gz", "app.tgz ": ".tar.gz"} {
		if ext, err := checkInit(InitInput{Filename: name, TotalChunks: 1}); err != nil || ext != want {
			t.Errorf("checkInit(%q) = %q, %v", name, ext, err)
		}
	}
	for name, in := range map[string]InitInput{
		"not a tarball":   {Filename: "app.zip", TotalChunks: 1},
		"no chunks":       {Filename: "app.tar"},
		"too many chunks": {Filename: "app.tar", TotalChunks: 1001},
		"negative size":   {Filename: "app.tar", TotalChunks: 1, TotalSize: -1},
	} {
		if _, err := checkInit(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCheckMode(t *testing.T) {
	if err := checkMode(&db.Project{DeployMode: "upload"}, "upload-image"); err != nil {
		t.Fatal(err)
	}
	if checkMode(&db.Project{DeployMode: "pull"}, "upload-image") == nil {
		t.Fatal("accepted a project that pulls its image")
	}
}
