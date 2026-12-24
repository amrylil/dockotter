package runner

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
)

const (
	// defaultVerifyWindow is how long containers are watched after compose up.
	defaultVerifyWindow = 10 * time.Second
	// maxVerifyListErrors is how many failed container listings in a row end the check.
	maxVerifyListErrors = 3
)

var (
	exitedStatusPattern = regexp.MustCompile(`^Exited \((\d+)\)`)
	// recentStatusPattern matches containers that changed state less than a minute ago.
	recentStatusPattern = regexp.MustCompile(`(Less than a second|\d+ seconds?) ago$`)
	uptimePattern       = regexp.MustCompile(`^Up (?:Less than a second|(\d+) seconds?)`)
)

// SetVerifyWindow overrides how long containers are watched after compose up (primarily for tests).
func (m *Manager) SetVerifyWindow(d time.Duration) {
	if d > 0 {
		m.verifyWindow = d
	}
}

// upAndVerify starts the project's containers and checks that they stay up.
func (m *Manager) upAndVerify(ctx context.Context, exec executor.Executor, project *db.Project, noBuild bool, extraEnv []string, steps *stepTracker, log *DeploymentLogger) error {
	before, err := m.up(ctx, exec, project, noBuild, extraEnv, steps, log)
	if err != nil {
		return err
	}
	return m.verify(ctx, exec, project, before, steps, log)
}

// up migrates if the target does so automatically, then starts the project's containers. It returns the
// ones that existed before.
func (m *Manager) up(ctx context.Context, exec executor.Executor, project *db.Project, noBuild bool, extraEnv []string, steps *stepTracker, log *DeploymentLogger) ([]docker.ContainerInfo, error) {
	if err := m.migrateBeforeUp(ctx, exec, project, extraEnv, steps, log); err != nil {
		return nil, err
	}
	return m.composeUp(ctx, exec, project, noBuild, extraEnv, steps, log)
}

// migrateBeforeUp runs the migration of a target that migrates automatically. It comes before the new
// version starts, so a failed migration leaves the previous version running.
func (m *Manager) migrateBeforeUp(ctx context.Context, exec executor.Executor, project *db.Project, extraEnv []string, steps *stepTracker, log *DeploymentLogger) error {
	if project.MigrateCommand == "" {
		return nil
	}
	if err := m.migrate(ctx, exec, project, extraEnv, steps, log); err != nil {
		log.Log("The new version was not started")
		return err
	}
	return nil
}

// composeUp starts the project's containers and returns the ones that existed before.
func (m *Manager) composeUp(ctx context.Context, exec executor.Executor, project *db.Project, noBuild bool, extraEnv []string, steps *stepTracker, log *DeploymentLogger) ([]docker.ContainerInfo, error) {
	steps.begin(stepUp)
	// Best effort: without it, a container that failed long ago may be blamed on this deployment.
	before, _ := exec.ListContainers(ctx, project.Slug)

	log.Log("Running docker compose up -d")
	if err := exec.ComposeUp(ctx, project, noBuild, extraEnv, log.Log); err != nil {
		return nil, fmt.Errorf("docker compose up: %w", err)
	}
	return before, nil
}

// verify checks that the project's containers stay up. before holds the containers from before up.
func (m *Manager) verify(ctx context.Context, exec executor.Executor, project *db.Project, before []docker.ContainerInfo, steps *stepTracker, log *DeploymentLogger) error {
	steps.begin(stepVerify)
	log.Logf("Watching containers for %s", m.verifyWindow)
	warning, err := watchContainers(ctx, func(ctx context.Context) ([]docker.ContainerInfo, error) {
		return exec.ListContainers(ctx, project.Slug)
	}, before, m.verifyWindow)
	if err != nil {
		return fmt.Errorf("verify containers: %w", err)
	}
	if warning != "" {
		log.Logf("Warning: %s", warning)
		steps.warn(warning)
		return nil
	}
	log.Log("All containers are up")
	return nil
}

// watchContainers samples the project's containers and returns an error if they do not stay up.
//
// A container may crash and recover, for example while its database is still starting, so a problem
// only fails the check when it is final or still recurring. After window, the check passes once
// nothing was wrong for half a window; after twice the window it fails.
func watchContainers(ctx context.Context, list func(context.Context) ([]docker.ContainerInfo, error), before []docker.ContainerInfo, window time.Duration) (warning string, err error) {
	exitedBefore := make(map[string]bool)
	for _, c := range before {
		if c.State == "exited" || c.State == "created" || c.State == "dead" {
			exitedBefore[c.ID] = true
		}
	}

	start := time.Now()
	lastProblemAt := time.Time{}
	lastProblem := ""
	exitedID := "" // container seen exited with an error in the previous sample
	listErrors := 0
	uptimes := make(map[string]int)

	ticker := time.NewTicker(window / 10)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
		}

		containers, listErr := list(ctx)
		if listErr != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if listErrors++; listErrors >= maxVerifyListErrors {
				return fmt.Sprintf("could not check the containers: %v", listErr), nil
			}
			continue
		}
		listErrors = 0
		now := time.Now()

		problem, failedID, starting := "", "", ""
		if len(containers) == 0 {
			problem = "no containers are running for this project"
		}
		for _, c := range containers {
			if exitedBefore[c.ID] && c.State != "running" && !recentStatusPattern.MatchString(c.Status) {
				continue // left over from before this deployment, such as an old one-off run
			}
			p, exited := containerProblem(c)
			if p == "" && restartedSince(uptimes, c) {
				p = fmt.Sprintf("container %s keeps restarting", c.Name)
			}
			if p != "" {
				problem = p
				if exited {
					failedID = c.ID
					break
				}
			} else if strings.Contains(c.Status, "(health: starting)") {
				starting = c.Name
			}
		}

		// Docker reports "restarting" for containers it will retry, so "exited" is final.
		// A second sample confirms it was not caught in between.
		if failedID != "" && failedID == exitedID {
			return "", errors.New(problem)
		}
		exitedID = failedID

		if problem != "" {
			lastProblem, lastProblemAt = problem, now
		}
		elapsed := now.Sub(start)
		if elapsed < window {
			continue
		}
		if lastProblemAt.IsZero() || now.Sub(lastProblemAt) >= window/2 {
			if starting != "" {
				return fmt.Sprintf("health check of container %s has not passed yet", starting), nil
			}
			return "", nil
		}
		if elapsed >= 2*window {
			return "", errors.New(lastProblem)
		}
	}
}

// restartedSince reports whether c's uptime went backwards since the previous sample. It catches
// containers that restart between two samples and are "running" in both.
func restartedSince(uptimes map[string]int, c docker.ContainerInfo) bool {
	match := uptimePattern.FindStringSubmatch(c.Status)
	if match == nil {
		return false
	}
	seconds, _ := strconv.Atoi(match[1]) // empty for "Less than a second", which counts as 0
	previous, seen := uptimes[c.ID]
	uptimes[c.ID] = seconds
	return seen && seconds < previous
}

// containerProblem describes why c is not up, or returns "" if it is fine.
// A container that exited with code 0 is a finished job, such as a migration.
func containerProblem(c docker.ContainerInfo) (problem string, exited bool) {
	switch c.State {
	case "running", "paused":
		if strings.Contains(c.Status, "(unhealthy)") {
			return fmt.Sprintf("container %s is unhealthy", c.Name), false
		}
		return "", false
	case "exited":
		match := exitedStatusPattern.FindStringSubmatch(c.Status)
		if match == nil {
			return fmt.Sprintf("container %s exited", c.Name), true
		}
		if match[1] == "0" {
			return "", false
		}
		return fmt.Sprintf("container %s exited with code %s", c.Name, match[1]), true
	case "restarting":
		return fmt.Sprintf("container %s keeps restarting", c.Name), false
	default:
		return fmt.Sprintf("container %s is %s", c.Name, c.State), false
	}
}
