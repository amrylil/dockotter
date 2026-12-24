package executor

import (
	"context"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/gitrepo"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
)

// NodeResolver resolves the appropriate Executor for a target node ID (1 = local, >1 = remote agent).
type NodeResolver interface {
	ForNode(nodeID int64) Executor
}

// ForNode returns the executor of a node, or exec itself when exec knows only one host.
func ForNode(exec Executor, nodeID int64) Executor {
	if nodeID <= 1 {
		return exec
	}
	if resolver, ok := exec.(NodeResolver); ok {
		return resolver.ForNode(nodeID)
	}
	return exec
}

// Resolver routes node 1 to the local executor and remote node IDs via a pluggable factory.
// It also implements Executor directly by delegating to the local executor so existing callers keep working.
type Resolver struct {
	local       Executor
	remoteBuild func(nodeID int64) Executor
}

// NewResolver builds a multi-node Executor resolver backed by local and optional remoteBuild factory.
func NewResolver(local Executor, remoteBuild func(nodeID int64) Executor) *Resolver {
	return &Resolver{
		local:       local,
		remoteBuild: remoteBuild,
	}
}

// ForNode returns the local executor when nodeID <= 1, or a remote executor otherwise.
func (r *Resolver) ForNode(nodeID int64) Executor {
	if r == nil {
		return nil
	}
	if nodeID <= 1 || r.remoteBuild == nil {
		return r.local
	}
	return r.remoteBuild(nodeID)
}

func (r *Resolver) ListContainers(ctx context.Context, projectSlug string) ([]docker.ContainerInfo, error) {
	return r.local.ListContainers(ctx, projectSlug)
}

func (r *Resolver) ListActiveContainers(ctx context.Context) ([]docker.ContainerInfo, error) {
	return r.local.ListActiveContainers(ctx)
}

func (r *Resolver) ProjectAction(ctx context.Context, project *db.Project, action string, onLine func(line string)) error {
	return r.local.ProjectAction(ctx, project, action, onLine)
}

func (r *Resolver) WriteEnvFile(ctx context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	return r.local.WriteEnvFile(ctx, workDir, vars)
}

func (r *Resolver) StageComposeFile(ctx context.Context, workDir, composeFile, content string) (string, error) {
	return r.local.StageComposeFile(ctx, workDir, composeFile, content)
}

func (r *Resolver) ApplyComposeFile(ctx context.Context, workDir, composeFile string) (string, error) {
	return r.local.ApplyComposeFile(ctx, workDir, composeFile)
}

func (r *Resolver) ComposeBuild(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error {
	return r.local.ComposeBuild(ctx, project, extraEnv, onLine)
}

func (r *Resolver) RegistryLogin(ctx context.Context, auth docker.RegistryAuth) error {
	return r.local.RegistryLogin(ctx, auth)
}

func (r *Resolver) ComposePull(ctx context.Context, project *db.Project, auth *docker.RegistryAuth, extraEnv []string, onLine func(line string)) error {
	return r.local.ComposePull(ctx, project, auth, extraEnv, onLine)
}

func (r *Resolver) PullImage(ctx context.Context, ref string, auth *docker.RegistryAuth, onLine func(line string)) error {
	return r.local.PullImage(ctx, ref, auth, onLine)
}

func (r *Resolver) ComposeUp(ctx context.Context, project *db.Project, noBuild bool, extraEnv []string, onLine func(line string)) error {
	return r.local.ComposeUp(ctx, project, noBuild, extraEnv, onLine)
}

func (r *Resolver) ComposeMigrate(ctx context.Context, project *db.Project, service string, command, extraEnv []string, onLine func(line string)) error {
	return r.local.ComposeMigrate(ctx, project, service, command, extraEnv, onLine)
}

func (r *Resolver) LoadImage(ctx context.Context, tarPath string, onLine func(line string)) ([]string, error) {
	return r.local.LoadImage(ctx, tarPath, onLine)
}

func (r *Resolver) GitSync(ctx context.Context, spec gitrepo.SyncSpec, onLine func(line string)) (*gitrepo.SyncResult, error) {
	return r.local.GitSync(ctx, spec, onLine)
}

func (r *Resolver) GitCheckout(ctx context.Context, workDir, commit string, onLine func(line string)) error {
	return r.local.GitCheckout(ctx, workDir, commit, onLine)
}

func (r *Resolver) ListComposeImages(ctx context.Context, project *db.Project) ([]string, error) {
	return r.local.ListComposeImages(ctx, project)
}

func (r *Resolver) ImageExists(ctx context.Context, ref string) (bool, error) {
	return r.local.ImageExists(ctx, ref)
}

func (r *Resolver) TagImage(ctx context.Context, sourceRef, targetRef string) error {
	return r.local.TagImage(ctx, sourceRef, targetRef)
}

func (r *Resolver) StreamContainerLogs(ctx context.Context, projectSlug, containerID string, opts logtail.Options, onEvent func(logtail.LogEvent)) error {
	return r.local.StreamContainerLogs(ctx, projectSlug, containerID, opts, onEvent)
}

func (r *Resolver) StreamFileLogs(ctx context.Context, filePath, parserType string, opts logtail.Options, onEvent func(logtail.LogEvent)) error {
	return r.local.StreamFileLogs(ctx, filePath, parserType, opts, onEvent)
}

func (r *Resolver) HostMetrics(ctx context.Context) (*metrics.Snapshot, error) {
	return r.local.HostMetrics(ctx)
}

var (
	_ Executor     = (*Resolver)(nil)
	_ NodeResolver = (*Resolver)(nil)
)
