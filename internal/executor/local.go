package executor

import (
	"context"
	"errors"
	"slices"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/gitrepo"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
)

// LocalExecutor implements Executor against the local host Docker daemon, filesystem, and OS metrics.
type LocalExecutor struct {
	docker  *docker.Client
	metrics *metrics.Collector
}

// NewLocalExecutor constructs a LocalExecutor backed by the provided Docker client and metrics collector.
func NewLocalExecutor(dockerClient *docker.Client, metricsCollector *metrics.Collector) *LocalExecutor {
	return &LocalExecutor{
		docker:  dockerClient,
		metrics: metricsCollector,
	}
}

func composeSpecFromProject(p *db.Project, extraEnv []string) docker.ComposeSpec {
	composeFile := p.ComposeFile
	if composeFile == "" {
		composeFile = "docker-compose.yml"
	}
	return docker.ComposeSpec{
		ProjectSlug: p.Slug,
		WorkDir:     p.WorkDir,
		ComposeFile: composeFile,
		ExtraEnv:    extraEnv,
	}
}

func (l *LocalExecutor) ListContainers(ctx context.Context, projectSlug string) ([]docker.ContainerInfo, error) {
	if l.docker == nil {
		return nil, ErrDockerUnavailable
	}
	return l.docker.ListProjectContainers(ctx, projectSlug)
}

func (l *LocalExecutor) ListActiveContainers(ctx context.Context) ([]docker.ContainerInfo, error) {
	if l.docker == nil {
		return nil, ErrDockerUnavailable
	}
	return l.docker.ListActiveContainers(ctx)
}

func (l *LocalExecutor) ProjectAction(ctx context.Context, project *db.Project, action string, onLine func(line string)) error {
	return docker.RunProjectAction(ctx, composeSpecFromProject(project, nil), action, onLine)
}

func (l *LocalExecutor) WriteEnvFile(_ context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	return docker.WriteEnvFileAtomic(workDir, vars)
}

func (l *LocalExecutor) StageComposeFile(_ context.Context, workDir, composeFile, content string) (string, error) {
	return docker.StageComposeFile(workDir, composeFile, content)
}

func (l *LocalExecutor) ApplyComposeFile(_ context.Context, workDir, composeFile string) (string, error) {
	return docker.ApplyComposeFile(workDir, composeFile)
}

func (l *LocalExecutor) ComposeBuild(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error {
	return docker.ComposeBuild(ctx, composeSpecFromProject(project, extraEnv), onLine)
}

func (l *LocalExecutor) RegistryLogin(ctx context.Context, auth docker.RegistryAuth) error {
	return docker.WithRegistryLogin(ctx, auth, func(string) error { return nil })
}

func (l *LocalExecutor) ComposePull(ctx context.Context, project *db.Project, auth *docker.RegistryAuth, extraEnv []string, onLine func(line string)) error {
	if auth == nil {
		return docker.ComposePull(ctx, composeSpecFromProject(project, extraEnv), onLine)
	}
	return docker.WithRegistryLogin(ctx, *auth, func(dockerConfigDir string) error {
		env := append(slices.Clone(extraEnv), "DOCKER_CONFIG="+dockerConfigDir)
		return docker.ComposePull(ctx, composeSpecFromProject(project, env), onLine)
	})
}

func (l *LocalExecutor) PullImage(ctx context.Context, ref string, auth *docker.RegistryAuth, onLine func(line string)) error {
	return docker.PullImage(ctx, ref, auth, onLine)
}

func (l *LocalExecutor) GitExport(ctx context.Context, spec gitrepo.SyncSpec, commit string, onLine func(line string)) (*gitrepo.SyncResult, error) {
	return gitrepo.Export(ctx, spec, commit, onLine)
}

func (l *LocalExecutor) BuildImage(ctx context.Context, spec docker.BuildSpec, onLine func(line string)) error {
	return docker.BuildImage(ctx, spec, onLine)
}

func (l *LocalExecutor) PushImage(ctx context.Context, ref string, auth docker.RegistryAuth, onLine func(line string)) (string, error) {
	return docker.PushImage(ctx, ref, auth, onLine)
}

var _ ImageBuilder = (*LocalExecutor)(nil)

func (l *LocalExecutor) ComposeUp(ctx context.Context, project *db.Project, noBuild bool, extraEnv []string, onLine func(line string)) error {
	return docker.ComposeUp(ctx, composeSpecFromProject(project, extraEnv), noBuild, onLine)
}

func (l *LocalExecutor) ComposeMigrate(ctx context.Context, project *db.Project, service string, command, extraEnv []string, onLine func(line string)) error {
	return docker.ComposeMigrate(ctx, composeSpecFromProject(project, extraEnv), service, command, onLine)
}

func (l *LocalExecutor) LoadImage(ctx context.Context, tarPath string, onLine func(line string)) ([]string, error) {
	return docker.LoadImage(ctx, tarPath, onLine)
}

func (l *LocalExecutor) GitSync(ctx context.Context, spec gitrepo.SyncSpec, onLine func(line string)) (*gitrepo.SyncResult, error) {
	return gitrepo.Sync(ctx, spec, onLine)
}

func (l *LocalExecutor) GitCheckout(ctx context.Context, workDir, commit string, onLine func(line string)) error {
	return gitrepo.Checkout(ctx, workDir, commit, onLine)
}

func (l *LocalExecutor) ListComposeImages(ctx context.Context, project *db.Project) ([]string, error) {
	return docker.ListComposeImages(ctx, composeSpecFromProject(project, nil))
}

func (l *LocalExecutor) ImageExists(ctx context.Context, ref string) (bool, error) {
	return docker.ImageExists(ctx, ref), nil
}

func (l *LocalExecutor) TagImage(ctx context.Context, sourceRef, targetRef string) error {
	return docker.TagImage(ctx, sourceRef, targetRef)
}

func (l *LocalExecutor) StreamContainerLogs(ctx context.Context, projectSlug, containerID string, opts logtail.Options, onEvent func(logtail.LogEvent)) error {
	if l.docker == nil {
		return ErrDockerUnavailable
	}
	return logtail.StreamContainerLogs(ctx, l.docker, projectSlug, containerID, opts, onEvent)
}

func (l *LocalExecutor) StreamFileLogs(ctx context.Context, filePath, parserType string, opts logtail.Options, onEvent func(logtail.LogEvent)) error {
	return logtail.StreamFileLogs(ctx, filePath, parserType, opts, onEvent)
}

func (l *LocalExecutor) HostMetrics(ctx context.Context) (*metrics.Snapshot, error) {
	if l.metrics == nil {
		return nil, errors.New("metrics collector unavailable")
	}
	return l.metrics.Collect(ctx)
}
