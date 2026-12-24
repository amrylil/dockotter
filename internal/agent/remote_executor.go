package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
)

// ErrAgentOutdated indicates the connected agent does not implement an RPC this panel needs.
var ErrAgentOutdated = errors.New("agent version is too old for this operation; update the agent on this node to the panel version")

// RemoteExecutor implements executor.Executor by dispatching RPCs over Hub to a connected node agent.
type RemoteExecutor struct {
	hub    *Hub
	nodeID int64
}

// NewRemoteExecutor creates an Executor bound to a specific remote nodeID.
func NewRemoteExecutor(hub *Hub, nodeID int64) *RemoteExecutor {
	return &RemoteExecutor{hub: hub, nodeID: nodeID}
}

// stackOf keeps only what an agent needs to run Compose. The rest of a project holds its webhook
// secret and encrypted tokens, which have no business on a worker.
func stackOf(p *db.Project) *db.Project {
	return &db.Project{ID: p.ID, Slug: p.Slug, NodeID: p.NodeID, WorkDir: p.WorkDir, ComposeFile: p.ComposeFile}
}

func (e *RemoteExecutor) ensureHub() error {
	if e == nil || e.hub == nil {
		return ErrAgentOffline
	}
	return nil
}

// ListContainers returns Docker containers for projectSlug running on the remote node.
func (e *RemoteExecutor) ListContainers(ctx context.Context, projectSlug string) ([]docker.ContainerInfo, error) {
	if err := e.ensureHub(); err != nil {
		return nil, err
	}
	var out []docker.ContainerInfo
	if err := e.hub.Call(ctx, e.nodeID, MethodListContainers, ListContainersParams{
		ProjectSlug: projectSlug,
	}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListActiveContainers returns every container that is up on the remote node.
func (e *RemoteExecutor) ListActiveContainers(ctx context.Context) ([]docker.ContainerInfo, error) {
	if err := e.ensureHub(); err != nil {
		return nil, err
	}
	var out []docker.ContainerInfo
	if err := e.hub.Call(ctx, e.nodeID, MethodListActive, nil, &out); err != nil {
		return nil, explainUnsupported(err)
	}
	return out, nil
}

// ProjectAction executes start/stop/restart/down on the remote node and streams output lines.
func (e *RemoteExecutor) ProjectAction(ctx context.Context, project *db.Project, action string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodProjectAction, ProjectActionParams{
		Project: stackOf(project),
		Action:  action,
	}, dispatchLine(onLine), nil)
}

// WriteEnvFile writes the project .env file inside workDir on the remote host.
func (e *RemoteExecutor) WriteEnvFile(ctx context.Context, workDir string, vars []docker.EnvPair) (string, error) {
	if err := e.ensureHub(); err != nil {
		return "", err
	}
	var res WriteEnvFileResult
	if err := e.hub.Call(ctx, e.nodeID, MethodWriteEnvFile, WriteEnvFileParams{
		WorkDir: workDir,
		Vars:    vars,
	}, &res); err != nil {
		return "", err
	}
	return res.Path, nil
}

// StageComposeFile writes a new Compose file next to the current one on the remote host.
func (e *RemoteExecutor) StageComposeFile(ctx context.Context, workDir, composeFile, content string) (string, error) {
	if err := e.ensureHub(); err != nil {
		return "", err
	}
	var res StageComposeFileResult
	if err := e.hub.Call(ctx, e.nodeID, MethodStageComposeFile, StageComposeFileParams{
		WorkDir: workDir, ComposeFile: composeFile, Content: content,
	}, &res); err != nil {
		return "", explainUnsupported(err)
	}
	return res.ComposeFile, nil
}

// ApplyComposeFile puts the staged Compose file into use on the remote host.
func (e *RemoteExecutor) ApplyComposeFile(ctx context.Context, workDir, composeFile string) (string, error) {
	if err := e.ensureHub(); err != nil {
		return "", err
	}
	var res ApplyComposeFileResult
	if err := e.hub.Call(ctx, e.nodeID, MethodApplyComposeFile, ApplyComposeFileParams{
		WorkDir: workDir, ComposeFile: composeFile,
	}, &res); err != nil {
		return "", explainUnsupported(err)
	}
	return res.Backup, nil
}

// ComposeBuild executes docker compose build on the remote node and streams output lines.
func (e *RemoteExecutor) ComposeBuild(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodComposeBuild, ComposeBuildParams{
		Project:  stackOf(project),
		ExtraEnv: extraEnv,
	}, dispatchLine(onLine), nil)
}

// RegistryLogin checks a registry login from the remote node.
func (e *RemoteExecutor) RegistryLogin(ctx context.Context, auth docker.RegistryAuth) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return explainUnsupported(e.hub.Call(ctx, e.nodeID, MethodRegistryLogin, auth, nil))
}

// ComposePull executes docker compose pull on the remote node and streams output lines.
func (e *RemoteExecutor) ComposePull(ctx context.Context, project *db.Project, auth *docker.RegistryAuth, extraEnv []string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodComposePull, ComposePullParams{
		Project:  stackOf(project),
		Auth:     auth,
		ExtraEnv: extraEnv,
	}, dispatchLine(onLine), nil)
}

// PullImage downloads ref on the remote node and streams output lines.
func (e *RemoteExecutor) PullImage(ctx context.Context, ref string, auth *docker.RegistryAuth, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return explainUnsupported(e.hub.CallStream(ctx, e.nodeID, MethodPullImage, PullImageParams{
		Ref:  ref,
		Auth: auth,
	}, dispatchLine(onLine), nil))
}

// ComposeUp executes docker compose up on the remote node and streams output lines.
func (e *RemoteExecutor) ComposeUp(ctx context.Context, project *db.Project, noBuild bool, extraEnv []string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodComposeUp, ComposeUpParams{
		Project:  stackOf(project),
		NoBuild:  noBuild,
		ExtraEnv: extraEnv,
	}, dispatchLine(onLine), nil)
}

// ComposeMigrate runs a one-off migration container on the remote node and streams output lines.
func (e *RemoteExecutor) ComposeMigrate(ctx context.Context, project *db.Project, service string, command, extraEnv []string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return explainUnsupported(e.hub.CallStream(ctx, e.nodeID, MethodComposeMigrate, ComposeMigrateParams{
		Project:  stackOf(project),
		Service:  service,
		Command:  command,
		ExtraEnv: extraEnv,
	}, dispatchLine(onLine), nil))
}

// LoadImage streams tarPath in chunks over WebSocket to the remote agent and loads it into Docker.
func (e *RemoteExecutor) LoadImage(ctx context.Context, tarPath string, onLine func(line string)) ([]string, error) {
	if err := e.ensureHub(); err != nil {
		return nil, err
	}
	info, err := os.Stat(tarPath)
	if err != nil {
		return nil, fmt.Errorf("stat tarball before remote upload: %w", err)
	}
	var loaded []string
	if err := e.hub.CallUpload(ctx, e.nodeID, LoadImageParams{
		Filename: filepath.Base(tarPath),
		Size:     info.Size(),
	}, tarPath, dispatchLine(onLine), &loaded); err != nil {
		return nil, err
	}
	return loaded, nil
}

// explainUnsupported turns the "unknown rpc method" reply of an older agent into ErrAgentOutdated.
func explainUnsupported(err error) error {
	if err != nil && strings.HasPrefix(err.Error(), unknownMethodPrefix) {
		return fmt.Errorf("%w (%v)", ErrAgentOutdated, err)
	}
	return err
}

// GitSync clones or fast-forwards the project workspace on the remote node and streams git output.
func (e *RemoteExecutor) GitSync(ctx context.Context, spec gitrepo.SyncSpec, onLine func(line string)) (*gitrepo.SyncResult, error) {
	if err := e.ensureHub(); err != nil {
		return nil, err
	}
	var res gitrepo.SyncResult
	if err := e.hub.CallStream(ctx, e.nodeID, MethodGitSync, spec, dispatchLine(onLine), &res); err != nil {
		return nil, explainUnsupported(err)
	}
	return &res, nil
}

// GitCheckout switches the workspace clone on the remote node to commit and streams git output.
func (e *RemoteExecutor) GitCheckout(ctx context.Context, workDir, commit string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return explainUnsupported(e.hub.CallStream(ctx, e.nodeID, MethodGitCheckout, GitCheckoutParams{
		WorkDir: workDir,
		Commit:  commit,
	}, dispatchLine(onLine), nil))
}

// ListComposeImages resolves the image references of the project's Compose file on the remote node.
func (e *RemoteExecutor) ListComposeImages(ctx context.Context, project *db.Project) ([]string, error) {
	if err := e.ensureHub(); err != nil {
		return nil, err
	}
	var images []string
	if err := e.hub.Call(ctx, e.nodeID, MethodListComposeImages, ListComposeImagesParams{
		ProjectSlug: project.Slug,
		WorkDir:     project.WorkDir,
		ComposeFile: project.ComposeFile,
	}, &images); err != nil {
		return nil, explainUnsupported(err)
	}
	return images, nil
}

// ImageExists reports whether the remote node's Docker daemon has image ref.
func (e *RemoteExecutor) ImageExists(ctx context.Context, ref string) (bool, error) {
	if err := e.ensureHub(); err != nil {
		return false, err
	}
	var res ImageExistsResult
	if err := e.hub.Call(ctx, e.nodeID, MethodImageExists, ImageExistsParams{Ref: ref}, &res); err != nil {
		return false, explainUnsupported(err)
	}
	return res.Exists, nil
}

// TagImage creates targetRef pointing to sourceRef on the remote node.
func (e *RemoteExecutor) TagImage(ctx context.Context, sourceRef, targetRef string) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return explainUnsupported(e.hub.Call(ctx, e.nodeID, MethodTagImage, TagImageParams{
		SourceRef: sourceRef,
		TargetRef: targetRef,
	}, nil))
}

// StreamContainerLogs tails container logs on the remote node and emits parsed log events.
func (e *RemoteExecutor) StreamContainerLogs(ctx context.Context, projectSlug, containerID string, opts logtail.Options, onEvent func(logtail.LogEvent)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodStreamContainerLogs, StreamContainerLogsParams{
		ProjectSlug: projectSlug,
		ContainerID: containerID,
		Options:     opts,
	}, dispatchLogEvent(onEvent), nil)
}

// StreamFileLogs tails a log file on the remote node and emits parsed log events.
func (e *RemoteExecutor) StreamFileLogs(ctx context.Context, filePath, parserType string, opts logtail.Options, onEvent func(logtail.LogEvent)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodStreamFileLogs, StreamFileLogsParams{
		FilePath:   filePath,
		ParserType: parserType,
		Options:    opts,
	}, dispatchLogEvent(onEvent), nil)
}

// HostMetrics collects host CPU, RAM, disk, and OS statistics from the remote node.
func (e *RemoteExecutor) HostMetrics(ctx context.Context) (*metrics.Snapshot, error) {
	if err := e.ensureHub(); err != nil {
		return nil, err
	}
	var snap metrics.Snapshot
	if err := e.hub.Call(ctx, e.nodeID, MethodHostMetrics, nil, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func dispatchLine(onLine func(string)) func(string, json.RawMessage) {
	return func(channel string, data json.RawMessage) {
		if onLine == nil || channel != ChannelLine {
			return
		}
		var payload LinePayload
		if err := json.Unmarshal(data, &payload); err == nil {
			onLine(payload.Line)
		}
	}
}

func dispatchLogEvent(onEvent func(logtail.LogEvent)) func(string, json.RawMessage) {
	return func(channel string, data json.RawMessage) {
		if onEvent == nil || channel != ChannelLogEvent {
			return
		}
		var ev logtail.LogEvent
		if err := json.Unmarshal(data, &ev); err == nil {
			onEvent(ev)
		}
	}
}

var _ executor.Executor = (*RemoteExecutor)(nil)
