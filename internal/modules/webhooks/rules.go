package webhooks

import (
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
)

// pushedBranch returns the branch of a push, or why the push does not lead to a deployment.
func pushedBranch(ref, commit string) (branch, ignored string) {
	branch = strings.TrimPrefix(strings.TrimSpace(ref), "refs/heads/")
	switch {
	case branch == "" || strings.HasPrefix(branch, "refs/"):
		return "", "branch mismatch"
	case len(commit) >= 40 && strings.Trim(commit, "0") == "":
		return "", "branch deleted"
	default:
		return branch, ""
	}
}

// ReleaseStatus is what a CI job learns about the release it started.
type ReleaseStatus struct {
	Status  string         `json:"status"` // "running", "success", or "failed"
	Targets []TargetStatus `json:"targets"`
}

// TargetStatus is the state of one part of a release. CI logs may be public, so it leaves out error
// messages and server paths.
type TargetStatus struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	FailedStep string `json:"failed_step,omitempty"`
}

// summarize describes a release by the latest attempt on each target.
func summarize(latest []*db.Deployment) ReleaseStatus {
	sum := ReleaseStatus{Status: "success", Targets: make([]TargetStatus, 0, len(latest))}
	if len(latest) == 0 { // Every target was deleted, so nothing is running this release.
		sum.Status = "failed"
	}
	for _, d := range latest {
		t := TargetStatus{Name: d.TargetName, Status: d.Status}
		if d.Kind == db.KindBuild {
			t.Name = "build"
		}
		for _, step := range d.Steps {
			if step.Status == db.StepFailed {
				t.FailedStep = step.Name
			}
		}
		switch {
		case d.Status == "pending" || d.Status == "running":
			sum.Status = "running" // Even if another target failed: the outcome is not final yet.
		case d.Status != "success" && sum.Status != "running":
			sum.Status = "failed"
		}
		sum.Targets = append(sum.Targets, t)
	}
	return sum
}

// latestAttempts returns the newest deployment of each target, and the newest build, in the order they
// were first started. Deployments of deleted targets are left out.
func latestAttempts(deployments []db.Deployment) []*db.Deployment {
	var latest []*db.Deployment
	index := make(map[int64]int) // by target ID, with 0 for the build
	for i := range deployments {
		d := &deployments[i]
		if d.Kind != db.KindBuild && (d.Kind != db.KindDeploy || d.TargetID == 0) {
			continue
		}
		if at, seen := index[d.TargetID]; seen {
			latest[at] = d
			continue
		}
		index[d.TargetID] = len(latest)
		latest = append(latest, d)
	}
	return latest
}
