package agent

import (
	"encoding/json"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/logtail"
)

// WebSocket frame types exchanged between the control-plane Hub and worker Agents.
const (
	FrameTypeRPCReq      = "rpc_req"
	FrameTypeRPCResp     = "rpc_resp"
	FrameTypeStreamChunk = "stream_chunk"
	FrameTypeStreamEnd   = "stream_end"
	FrameTypeCancel      = "cancel"
	FrameTypePing        = "ping"
	FrameTypePong        = "pong"
)

// Stream chunk channel identifiers.
const (
	ChannelLine        = "line"
	ChannelLogEvent    = "log_event"
	ChannelUploadChunk = "upload_chunk"
)

// Executor RPC method names.
const (
	MethodListContainers      = "ListContainers"
	MethodListActive          = "ListActiveContainers"
	MethodProjectAction       = "ProjectAction"
	MethodWriteEnvFile        = "WriteEnvFile"
	MethodStageComposeFile    = "StageComposeFile"
	MethodApplyComposeFile    = "ApplyComposeFile"
	MethodComposeBuild        = "ComposeBuild"
	MethodRegistryLogin       = "RegistryLogin"
	MethodComposePull         = "ComposePull"
	MethodPullImage           = "PullImage"
	MethodComposeUp           = "ComposeUp"
	MethodComposeMigrate      = "ComposeMigrate"
	MethodLoadImage           = "LoadImage"
	MethodGitSync             = "GitSync"
	MethodGitCheckout         = "GitCheckout"
	MethodListComposeImages   = "ListComposeImages"
	MethodImageExists         = "ImageExists"
	MethodTagImage            = "TagImage"
	MethodStreamContainerLogs = "StreamContainerLogs"
	MethodStreamFileLogs      = "StreamFileLogs"
	MethodHostMetrics         = "HostMetrics"
)

// unknownMethodPrefix starts the error an agent returns for an RPC its version does not implement.
// Released agents already send this text, so it must not change.
const unknownMethodPrefix = "unknown rpc method"

// Frame is the multiplexed JSON envelope transported over a single server<->agent WebSocket connection.
type Frame struct {
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   string          `json:"error,omitempty"`
	Channel string          `json:"channel,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	TS      int64           `json:"ts,omitempty"`
}

// ListContainersParams carries arguments for MethodListContainers.
type ListContainersParams struct {
	ProjectSlug string `json:"project_slug"`
}

// ProjectActionParams carries arguments for MethodProjectAction.
type ProjectActionParams struct {
	Project *db.Project `json:"project"`
	Action  string      `json:"action"`
}

// WriteEnvFileParams carries arguments for MethodWriteEnvFile.
type WriteEnvFileParams struct {
	WorkDir string           `json:"work_dir"`
	Vars    []docker.EnvPair `json:"vars"`
}

// WriteEnvFileResult carries the written .env path from MethodWriteEnvFile.
type WriteEnvFileResult struct {
	Path string `json:"path"`
}

// StageComposeFileParams carries arguments for MethodStageComposeFile.
type StageComposeFileParams struct {
	WorkDir     string `json:"work_dir"`
	ComposeFile string `json:"compose_file"`
	Content     string `json:"content"`
}

// StageComposeFileResult names the file written by MethodStageComposeFile, relative to the work directory.
type StageComposeFileResult struct {
	ComposeFile string `json:"compose_file"`
}

// ApplyComposeFileParams carries arguments for MethodApplyComposeFile.
type ApplyComposeFileParams struct {
	WorkDir     string `json:"work_dir"`
	ComposeFile string `json:"compose_file"`
}

// ApplyComposeFileResult names the copy of a file that MethodApplyComposeFile replaced, if it made one.
type ApplyComposeFileResult struct {
	Backup string `json:"backup,omitempty"`
}

// ComposeBuildParams carries arguments for MethodComposeBuild.
type ComposeBuildParams struct {
	Project  *db.Project `json:"project"`
	ExtraEnv []string    `json:"extra_env,omitempty"`
}

// ComposePullParams carries arguments for MethodComposePull.
type ComposePullParams struct {
	Project *db.Project `json:"project"`
	// Auth is ignored by agents without MethodRegistryLogin, so callers log in first.
	Auth     *docker.RegistryAuth `json:"auth,omitempty"`
	ExtraEnv []string             `json:"extra_env,omitempty"`
}

// PullImageParams carries arguments for MethodPullImage.
type PullImageParams struct {
	Ref  string               `json:"ref"`
	Auth *docker.RegistryAuth `json:"auth,omitempty"`
}

// ComposeUpParams carries arguments for MethodComposeUp.
type ComposeUpParams struct {
	Project  *db.Project `json:"project"`
	NoBuild  bool        `json:"no_build"`
	ExtraEnv []string    `json:"extra_env,omitempty"`
}

// ComposeMigrateParams carries arguments for MethodComposeMigrate.
type ComposeMigrateParams struct {
	Project  *db.Project `json:"project"`
	Service  string      `json:"service"`
	Command  []string    `json:"command"`
	ExtraEnv []string    `json:"extra_env,omitempty"`
}

// LoadImageParams initiates a streamed tarball upload + docker load RPC.
type LoadImageParams struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
}

// UploadChunkPayload carries a base64-encoded tarball chunk from server to agent.
type UploadChunkPayload struct {
	Data string `json:"data,omitempty"`
	EOF  bool   `json:"eof,omitempty"`
}

// GitCheckoutParams carries arguments for MethodGitCheckout.
type GitCheckoutParams struct {
	WorkDir string `json:"work_dir"`
	Commit  string `json:"commit"`
}

// ListComposeImagesParams carries arguments for MethodListComposeImages.
type ListComposeImagesParams struct {
	ProjectSlug string `json:"project_slug"`
	WorkDir     string `json:"work_dir"`
	ComposeFile string `json:"compose_file"`
}

// ImageExistsParams carries arguments for MethodImageExists.
type ImageExistsParams struct {
	Ref string `json:"ref"`
}

// ImageExistsResult carries the answer from MethodImageExists.
type ImageExistsResult struct {
	Exists bool `json:"exists"`
}

// TagImageParams carries arguments for MethodTagImage.
type TagImageParams struct {
	SourceRef string `json:"source_ref"`
	TargetRef string `json:"target_ref"`
}

// StreamContainerLogsParams carries arguments for MethodStreamContainerLogs.
type StreamContainerLogsParams struct {
	ProjectSlug string          `json:"project_slug"`
	ContainerID string          `json:"container_id"`
	Options     logtail.Options `json:"options"`
}

// StreamFileLogsParams carries arguments for MethodStreamFileLogs.
type StreamFileLogsParams struct {
	FilePath   string          `json:"file_path"`
	ParserType string          `json:"parser_type"`
	Options    logtail.Options `json:"options"`
}

// LinePayload carries a single streamed stdout/stderr line.
type LinePayload struct {
	Line string `json:"line"`
}
