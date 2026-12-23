package webhooks

import (
	"reflect"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

func TestPushedBranch(t *testing.T) {
	commit := strings.Repeat("a", 40)
	for _, tc := range []struct{ ref, commit, branch, ignored string }{
		{"refs/heads/main", commit, "main", ""},
		{" refs/heads/fix/a ", "", "fix/a", ""},
		{"main", commit, "main", ""},
		{"refs/tags/v1", commit, "", "branch mismatch"},
		{"", commit, "", "branch mismatch"},
		{"refs/heads/main", strings.Repeat("0", 40), "", "branch deleted"},
	} {
		if branch, ignored := pushedBranch(tc.ref, tc.commit); branch != tc.branch || ignored != tc.ignored {
			t.Errorf("pushedBranch(%q, %q) = %q, %q", tc.ref, tc.commit, branch, ignored)
		}
	}
}

func TestReleaseStatusUsesTheLatestAttempts(t *testing.T) {
	build := db.Deployment{ID: 1, Kind: db.KindBuild, Status: "success"}
	failed := db.Deployment{ID: 2, Kind: db.KindDeploy, TargetID: 7, TargetName: "a", Status: "failed", Steps: []db.DeploymentStep{{Name: "pull", Status: db.StepFailed}}}
	retried := db.Deployment{ID: 4, Kind: db.KindDeploy, TargetID: 7, TargetName: "a", Status: "success"}
	running := db.Deployment{ID: 3, Kind: db.KindDeploy, TargetID: 8, TargetName: "b", Status: "running"}
	deleted := db.Deployment{ID: 5, Kind: db.KindDeploy, Status: "failed"}

	for _, tc := range []struct {
		name        string
		deployments []db.Deployment
		want        ReleaseStatus
	}{
		{"every target deleted", []db.Deployment{deleted}, ReleaseStatus{"failed", []TargetStatus{}}},
		{"failed", []db.Deployment{build, failed}, ReleaseStatus{"failed", []TargetStatus{{"build", "success", ""}, {"a", "failed", "pull"}}}},
		{"failed while another runs", []db.Deployment{running, failed}, ReleaseStatus{"running", []TargetStatus{{"b", "running", ""}, {"a", "failed", "pull"}}}},
		{"retried", []db.Deployment{build, failed, retried, deleted}, ReleaseStatus{"success", []TargetStatus{{"build", "success", ""}, {"a", "success", ""}}}},
	} {
		if got := summarize(latestAttempts(tc.deployments)); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
