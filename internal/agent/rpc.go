package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
	"github.com/amrylil/dockpilot/internal/logtail"
)

// rpcCall is what a method can use besides its parameters.
type rpcCall struct {
	exec     executor.Executor
	upload   <-chan UploadChunkPayload // only for MethodLoadImage
	line     func(string)
	logEvent func(logtail.LogEvent)
}

// rpcMethod runs one executor method for the panel.
type rpcMethod struct {
	reply string // frame type of the result
	run   func(ctx context.Context, call rpcCall, params json.RawMessage) (any, error)
}

// unary is a method that sends its result as a single response.
func unary[P any](run func(context.Context, rpcCall, P) (any, error)) rpcMethod {
	return rpcMethod{reply: FrameTypeRPCResp, run: withParams(run)}
}

// streaming is a method that can send lines or log events before its result.
func streaming[P any](run func(context.Context, rpcCall, P) (any, error)) rpcMethod {
	return rpcMethod{reply: FrameTypeStreamEnd, run: withParams(run)}
}

func withParams[P any](run func(context.Context, rpcCall, P) (any, error)) func(context.Context, rpcCall, json.RawMessage) (any, error) {
	return func(ctx context.Context, call rpcCall, raw json.RawMessage) (any, error) {
		var params P
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &params); err != nil {
				return nil, fmt.Errorf("decode params: %w", err)
			}
		}
		return run(ctx, call, params)
	}
}

type noParams struct{}

// rpcMethods are the methods that the panel can call. Released panels depend on their names, their
// parameters, and the way they reply.
var rpcMethods = map[string]rpcMethod{
	MethodListContainers: unary(func(ctx context.Context, call rpcCall, p ListContainersParams) (any, error) {
		return call.exec.ListContainers(ctx, p.ProjectSlug)
	}),
	MethodListActive: unary(func(ctx context.Context, call rpcCall, _ noParams) (any, error) {
		return call.exec.ListActiveContainers(ctx)
	}),
	MethodHostMetrics: unary(func(ctx context.Context, call rpcCall, _ noParams) (any, error) {
		return call.exec.HostMetrics(ctx)
	}),
	MethodWriteEnvFile: unary(func(ctx context.Context, call rpcCall, p WriteEnvFileParams) (any, error) {
		path, err := call.exec.WriteEnvFile(ctx, p.WorkDir, p.Vars)
		return WriteEnvFileResult{Path: path}, err
	}),
	MethodStageComposeFile: unary(func(ctx context.Context, call rpcCall, p StageComposeFileParams) (any, error) {
		name, err := call.exec.StageComposeFile(ctx, p.WorkDir, p.ComposeFile, p.Content)
		return StageComposeFileResult{ComposeFile: name}, err
	}),
	MethodApplyComposeFile: unary(func(ctx context.Context, call rpcCall, p ApplyComposeFileParams) (any, error) {
		backup, err := call.exec.ApplyComposeFile(ctx, p.WorkDir, p.ComposeFile)
		return ApplyComposeFileResult{Backup: backup}, err
	}),
	MethodRegistryLogin: unary(func(ctx context.Context, call rpcCall, p docker.RegistryAuth) (any, error) {
		return nil, call.exec.RegistryLogin(ctx, p)
	}),
	MethodListComposeImages: unary(func(ctx context.Context, call rpcCall, p ListComposeImagesParams) (any, error) {
		return call.exec.ListComposeImages(ctx, &db.Project{Slug: p.ProjectSlug, WorkDir: p.WorkDir, ComposeFile: p.ComposeFile})
	}),
	MethodImageExists: unary(func(ctx context.Context, call rpcCall, p ImageExistsParams) (any, error) {
		exists, err := call.exec.ImageExists(ctx, p.Ref)
		return ImageExistsResult{Exists: exists}, err
	}),
	MethodTagImage: unary(func(ctx context.Context, call rpcCall, p TagImageParams) (any, error) {
		return nil, call.exec.TagImage(ctx, p.SourceRef, p.TargetRef)
	}),

	MethodProjectAction: streaming(func(ctx context.Context, call rpcCall, p ProjectActionParams) (any, error) {
		if p.Project == nil {
			return nil, errNoProject
		}
		return nil, call.exec.ProjectAction(ctx, p.Project, p.Action, call.line)
	}),
	MethodComposeBuild: streaming(func(ctx context.Context, call rpcCall, p ComposeBuildParams) (any, error) {
		if p.Project == nil {
			return nil, errNoProject
		}
		return nil, call.exec.ComposeBuild(ctx, p.Project, p.ExtraEnv, call.line)
	}),
	MethodComposePull: streaming(func(ctx context.Context, call rpcCall, p ComposePullParams) (any, error) {
		if p.Project == nil {
			return nil, errNoProject
		}
		return nil, call.exec.ComposePull(ctx, p.Project, p.Auth, p.ExtraEnv, call.line)
	}),
	MethodComposeUp: streaming(func(ctx context.Context, call rpcCall, p ComposeUpParams) (any, error) {
		if p.Project == nil {
			return nil, errNoProject
		}
		return nil, call.exec.ComposeUp(ctx, p.Project, p.NoBuild, p.ExtraEnv, call.line)
	}),
	MethodComposeMigrate: streaming(func(ctx context.Context, call rpcCall, p ComposeMigrateParams) (any, error) {
		if p.Project == nil {
			return nil, errNoProject
		}
		return nil, call.exec.ComposeMigrate(ctx, p.Project, p.Service, p.Command, p.ExtraEnv, call.line)
	}),
	MethodPullImage: streaming(func(ctx context.Context, call rpcCall, p PullImageParams) (any, error) {
		return nil, call.exec.PullImage(ctx, p.Ref, p.Auth, call.line)
	}),
	MethodLoadImage: streaming(loadImage),
	MethodGitSync: streaming(func(ctx context.Context, call rpcCall, p gitrepo.SyncSpec) (any, error) {
		return call.exec.GitSync(ctx, p, call.line)
	}),
	MethodGitCheckout: streaming(func(ctx context.Context, call rpcCall, p GitCheckoutParams) (any, error) {
		return nil, call.exec.GitCheckout(ctx, p.WorkDir, p.Commit, call.line)
	}),
	MethodStreamContainerLogs: streaming(func(ctx context.Context, call rpcCall, p StreamContainerLogsParams) (any, error) {
		return nil, call.exec.StreamContainerLogs(ctx, p.ProjectSlug, p.ContainerID, p.Options, call.logEvent)
	}),
	MethodStreamFileLogs: streaming(func(ctx context.Context, call rpcCall, p StreamFileLogsParams) (any, error) {
		return nil, call.exec.StreamFileLogs(ctx, p.FilePath, p.ParserType, p.Options, call.logEvent)
	}),
}

var errNoProject = errors.New("project payload is required")

// handleRPC runs the method that req asks for and sends its output and result to the panel.
func handleRPC(ctx context.Context, exec executor.Executor, req Frame, upload <-chan UploadChunkPayload, send func(Frame) error) {
	method, known := rpcMethods[req.Method]
	if !known {
		_ = send(Frame{Type: FrameTypeRPCResp, ID: req.ID, Error: fmt.Sprintf(unknownMethodPrefix+" %q", req.Method)})
		return
	}
	sendChunk := func(channel string, payload any) {
		raw, _ := json.Marshal(payload)
		_ = send(Frame{Type: FrameTypeStreamChunk, ID: req.ID, Channel: channel, Data: raw})
	}
	result, err := method.run(ctx, rpcCall{
		exec:     exec,
		upload:   upload,
		line:     func(line string) { sendChunk(ChannelLine, LinePayload{Line: line}) },
		logEvent: func(ev logtail.LogEvent) { sendChunk(ChannelLogEvent, ev) },
	}, req.Params)

	resp := Frame{Type: method.reply, ID: req.ID}
	if err == nil && result != nil {
		resp.Result, err = json.Marshal(result)
	}
	if err != nil {
		resp.Error = err.Error()
	}
	_ = send(resp)
}

// loadImage stages the tarball that the panel sends in chunks, then loads it into Docker.
func loadImage(ctx context.Context, call rpcCall, p LoadImageParams) (any, error) {
	name := strings.ToLower(p.Filename)
	suffix := ".tar"
	if strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz") {
		suffix = ".tar.gz"
	}
	file, err := os.CreateTemp("", "dockpilot-agent-upload-*"+suffix)
	if err != nil {
		return nil, fmt.Errorf("create temp upload file: %w", err)
	}
	defer func() { _ = os.Remove(file.Name()) }()

	err = receiveUpload(ctx, file, call.upload)
	if closeErr := file.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("close staged tarball: %w", closeErr)
	}
	if err != nil {
		return nil, err
	}
	return call.exec.LoadImage(ctx, file.Name(), call.line)
}

func receiveUpload(ctx context.Context, file *os.File, chunks <-chan UploadChunkPayload) error {
	for {
		var chunk UploadChunkPayload
		select {
		case <-ctx.Done():
			return ctx.Err()
		case chunk = <-chunks:
		}
		data, err := base64.StdEncoding.DecodeString(chunk.Data)
		if err != nil {
			return fmt.Errorf("decode upload chunk: %w", err)
		}
		if _, err := file.Write(data); err != nil {
			return fmt.Errorf("write upload chunk: %w", err)
		}
		if chunk.EOF {
			return nil
		}
	}
}
