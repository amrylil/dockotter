package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/metrics"
)

// RemoteExecutor implements executor.Executor by dispatching RPCs over Hub to a connected node agent.
type RemoteExecutor struct {
	hub    *Hub
	nodeID int64
}

// NewRemoteExecutor creates an Executor bound to a specific remote nodeID.
func NewRemoteExecutor(hub *Hub, nodeID int64) *RemoteExecutor {
	return &RemoteExecutor{hub: hub, nodeID: nodeID}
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

// ProjectAction executes start/stop/restart/down on the remote node and streams output lines.
func (e *RemoteExecutor) ProjectAction(ctx context.Context, project *db.Project, action string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodProjectAction, ProjectActionParams{
		Project: project,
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

// ComposeBuild executes docker compose build on the remote node and streams output lines.
func (e *RemoteExecutor) ComposeBuild(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodComposeBuild, ComposeBuildParams{
		Project:  project,
		ExtraEnv: extraEnv,
	}, dispatchLine(onLine), nil)
}

// ComposePull executes docker compose pull on the remote node and streams output lines.
func (e *RemoteExecutor) ComposePull(ctx context.Context, project *db.Project, extraEnv []string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodComposePull, ComposePullParams{
		Project:  project,
		ExtraEnv: extraEnv,
	}, dispatchLine(onLine), nil)
}

// ComposeUp executes docker compose up on the remote node and streams output lines.
func (e *RemoteExecutor) ComposeUp(ctx context.Context, project *db.Project, noBuild bool, extraEnv []string, onLine func(line string)) error {
	if err := e.ensureHub(); err != nil {
		return err
	}
	return e.hub.CallStream(ctx, e.nodeID, MethodComposeUp, ComposeUpParams{
		Project:  project,
		NoBuild:  noBuild,
		ExtraEnv: extraEnv,
	}, dispatchLine(onLine), nil)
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
