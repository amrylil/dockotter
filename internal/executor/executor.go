package executor

import (
	"context"
	"errors"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/metrics"
)

var (
	// ErrNotImplemented indicates an executor capability scheduled for a later milestone.
	ErrNotImplemented = errors.New("not implemented")
	// ErrDockerUnavailable indicates the local Docker client is not initialized or unreachable.
	ErrDockerUnavailable = errors.New("docker client unavailable")
)

// LogStreamOptions configures container or file log streaming.
type LogStreamOptions struct {
	Filter string
	Query  string
	Tail   int
	Follow bool
}

// Executor abstracts host/Docker execution so local and remote agent runners share one contract.
type Executor interface {
	ListContainers(ctx context.Context, projectSlug string) ([]docker.ContainerInfo, error)
	ProjectAction(ctx context.Context, project *db.Project, action string, onLine func(line string)) error
	WriteEnvFile(ctx context.Context, workDir string, vars []docker.EnvPair) (string, error)
	ComposeBuild(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error
	ComposePull(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error
	ComposeUp(ctx context.Context, project *db.Project, noBuild bool, extraEnv []string, onLine func(line string)) error
	LoadImage(ctx context.Context, tarPath string, onLine func(line string)) ([]string, error)
	StreamContainerLogs(ctx context.Context, projectSlug, containerID string, opts LogStreamOptions, onLine func(line string)) error
	StreamFileLogs(ctx context.Context, filePath, parserType string, opts LogStreamOptions, onLine func(line string)) error
	HostMetrics(ctx context.Context) (*metrics.Snapshot, error)
}
