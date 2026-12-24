package executor

import (
	"context"
	"errors"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/gitrepo"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
)

var (
	// ErrNotImplemented indicates an executor capability scheduled for a later milestone.
	ErrNotImplemented = errors.New("not implemented")
	// ErrDockerUnavailable indicates the local Docker client is not initialized or unreachable.
	ErrDockerUnavailable = errors.New("docker client unavailable")
)

// ImageBuilder builds release images and publishes them. It is not part of Executor because only the
// panel's own host does this: workers receive neither the source code nor the push login.
type ImageBuilder interface {
	// GitExport makes spec.WorkDir hold exactly the files of commit, or of the branch tip if commit is empty.
	GitExport(ctx context.Context, spec gitrepo.SyncSpec, commit string, onLine func(line string)) (*gitrepo.SyncResult, error)
	BuildImage(ctx context.Context, spec docker.BuildSpec, onLine func(line string)) error
	// PushImage uploads ref and returns the digest the registry stored it under.
	PushImage(ctx context.Context, ref string, auth docker.RegistryAuth, onLine func(line string)) (string, error)
}

// Executor abstracts host/Docker execution so local and remote agent runners share one contract.
type Executor interface {
	ListContainers(ctx context.Context, projectSlug string) ([]docker.ContainerInfo, error)
	// ListActiveContainers returns every container that is up on the node, including those outside Dockotter.
	ListActiveContainers(ctx context.Context) ([]docker.ContainerInfo, error)
	ProjectAction(ctx context.Context, project *db.Project, action string, onLine func(line string)) error
	WriteEnvFile(ctx context.Context, workDir string, vars []docker.EnvPair) (string, error)
	// StageComposeFile writes content next to composeFile without replacing it, and returns the name of
	// the new file relative to workDir. A missing workDir is created.
	StageComposeFile(ctx context.Context, workDir, composeFile, content string) (string, error)
	// ApplyComposeFile replaces composeFile with the staged one. If that would lose a file written on the
	// server, it is copied first and the name of the copy is returned.
	ApplyComposeFile(ctx context.Context, workDir, composeFile string) (backup string, err error)
	ComposeBuild(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error
	// RegistryLogin checks that the node can reach the registry and that it accepts auth. Nothing is stored.
	RegistryLogin(ctx context.Context, auth docker.RegistryAuth) error
	// ComposePull uses auth for this pull only. With nil, the node's own Docker logins apply.
	ComposePull(ctx context.Context, project *db.Project, auth *docker.RegistryAuth, extraEnv []string, onLine func(line string)) error
	// PullImage downloads ref, using auth for this pull only. With nil, the node's own Docker logins apply.
	PullImage(ctx context.Context, ref string, auth *docker.RegistryAuth, onLine func(line string)) error
	ComposeUp(ctx context.Context, project *db.Project, noBuild bool, extraEnv []string, onLine func(line string)) error
	// ComposeMigrate runs command once in a new container of service, next to the running stack.
	// Canceling ctx does not stop a migration that has started.
	ComposeMigrate(ctx context.Context, project *db.Project, service string, command, extraEnv []string, onLine func(line string)) error
	LoadImage(ctx context.Context, tarPath string, onLine func(line string)) ([]string, error)
	// GitSync clones or fast-forwards the project workspace on the node.
	GitSync(ctx context.Context, spec gitrepo.SyncSpec, onLine func(line string)) (*gitrepo.SyncResult, error)
	// GitCheckout switches the existing workspace clone on the node to commit.
	GitCheckout(ctx context.Context, workDir, commit string, onLine func(line string)) error
	ListComposeImages(ctx context.Context, project *db.Project) ([]string, error)
	// ImageExists returns an error, not false, when the node cannot be asked.
	ImageExists(ctx context.Context, ref string) (bool, error)
	TagImage(ctx context.Context, sourceRef, targetRef string) error
	StreamContainerLogs(ctx context.Context, projectSlug, containerID string, opts logtail.Options, onEvent func(logtail.LogEvent)) error
	StreamFileLogs(ctx context.Context, filePath, parserType string, opts logtail.Options, onEvent func(logtail.LogEvent)) error
	HostMetrics(ctx context.Context) (*metrics.Snapshot, error)
}
