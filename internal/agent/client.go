package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/gitrepo"
	"github.com/amrylil/dockpilot/internal/logtail"
	"github.com/amrylil/dockpilot/internal/version"
)

// ClientConfig configures the outbound WebSocket worker agent runner.
type ClientConfig struct {
	ServerURL    string
	Token        string
	Name         string
	Version      string
	Exec         executor.Executor
	Logger       *slog.Logger
	ReconnectMin time.Duration
	ReconnectMax time.Duration
}

// Client connects outbound from a worker host to the DockPilot central panel over WebSocket
// and executes dispatched Docker, Compose, upload, log tail, and host metric RPCs locally.
type Client struct {
	cfg ClientConfig
}

// NewClient creates a worker agent client using cfg.
func NewClient(cfg ClientConfig) (*Client, error) {
	if strings.TrimSpace(cfg.ServerURL) == "" {
		return nil, errors.New("server URL is required")
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, errors.New("agent token is required")
	}
	if cfg.Exec == nil {
		return nil, errors.New("executor is required")
	}
	if strings.TrimSpace(cfg.Name) == "" {
		if host, err := os.Hostname(); err == nil && host != "" {
			cfg.Name = host
		} else {
			cfg.Name = "agent"
		}
	}
	if strings.TrimSpace(cfg.Version) == "" {
		cfg.Version = version.Version
	}
	if cfg.ReconnectMin <= 0 {
		cfg.ReconnectMin = time.Second
	}
	if cfg.ReconnectMax < cfg.ReconnectMin {
		cfg.ReconnectMax = 30 * time.Second
	}
	return &Client{cfg: cfg}, nil
}

// BuildWebSocketURL normalizes an HTTP/HTTPS/WS/WSS server address to its /ws/agent WebSocket endpoint.
func BuildWebSocketURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !strings.Contains(trimmed, "://") {
		trimmed = "ws://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("parse server url: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return "", fmt.Errorf("unsupported server url scheme %q", u.Scheme)
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/ws/agent"
	}
	return u.String(), nil
}

// Run maintains a persistent outbound WebSocket connection with exponential backoff until ctx is canceled.
func (c *Client) Run(ctx context.Context) error {
	wsURL, err := BuildWebSocketURL(c.cfg.ServerURL)
	if err != nil {
		return err
	}

	backoff := c.cfg.ReconnectMin
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		connectedAt := time.Now()
		err := c.runOnce(ctx, wsURL)
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if time.Since(connectedAt) >= 5*time.Second {
			backoff = c.cfg.ReconnectMin
		}

		if c.cfg.Logger != nil {
			c.cfg.Logger.Warn("agent disconnected; scheduling reconnect", "error", err, "retry_in", backoff.String())
		}

		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}

		backoff *= 2
		if backoff > c.cfg.ReconnectMax {
			backoff = c.cfg.ReconnectMax
		}
	}
}

func (c *Client) runOnce(ctx context.Context, wsURL string) error {
	headers := http.Header{}
	headers.Set("Authorization", "Bearer "+c.cfg.Token)
	headers.Set("X-Dockpilot-Version", c.cfg.Version)
	headers.Set("X-Dockpilot-Agent-Name", c.cfg.Name)

	dialCtx, dialCancel := context.WithTimeout(ctx, 15*time.Second)
	conn, resp, err := websocket.DefaultDialer.DialContext(dialCtx, wsURL, headers)
	dialCancel()
	if err != nil {
		if resp != nil {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusUpgradeRequired {
				return fmt.Errorf("agent rejected by server (HTTP 426 version mismatch): %s", strings.TrimSpace(string(body)))
			}
			return fmt.Errorf("dial %s (HTTP %d): %w (%s)", wsURL, resp.StatusCode, err, strings.TrimSpace(string(body)))
		}
		return fmt.Errorf("dial %s: %w", wsURL, err)
	}
	defer func() { _ = conn.Close() }()

	if c.cfg.Logger != nil {
		c.cfg.Logger.Info("connected to dockpilot panel", "server", wsURL, "name", c.cfg.Name, "version", c.cfg.Version)
	}

	var writeMu sync.Mutex
	sendFrame := func(frame Frame) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		return conn.WriteJSON(frame)
	}

	sessCtx, sessCancel := context.WithCancel(ctx)
	defer sessCancel()

	go func() {
		<-sessCtx.Done()
		writeMu.Lock()
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "agent stopping"),
			time.Now().Add(time.Second),
		)
		writeMu.Unlock()
		_ = conn.Close()
	}()

	var inFlightMu sync.Mutex
	inFlight := make(map[string]context.CancelFunc)
	uploads := make(map[string]chan UploadChunkPayload)

	var wg sync.WaitGroup
	defer wg.Wait()

	_ = conn.SetReadDeadline(time.Now().Add(defaultPongTimeout))
	for {
		var frame Frame
		if err := conn.ReadJSON(&frame); err != nil {
			sessCancel()
			return err
		}
		_ = conn.SetReadDeadline(time.Now().Add(defaultPongTimeout))

		switch frame.Type {
		case FrameTypePing:
			_ = sendFrame(Frame{Type: FrameTypePong, TS: frame.TS})
		case FrameTypePong:
			// Heartbeat acknowledgement.
		case FrameTypeCancel:
			inFlightMu.Lock()
			cancelFn, ok := inFlight[frame.ID]
			inFlightMu.Unlock()
			if ok && cancelFn != nil {
				cancelFn()
			}
		case FrameTypeStreamChunk:
			if frame.Channel == ChannelUploadChunk {
				var chunk UploadChunkPayload
				if err := json.Unmarshal(frame.Data, &chunk); err == nil {
					inFlightMu.Lock()
					ch := uploads[frame.ID]
					inFlightMu.Unlock()
					if ch != nil {
						select {
						case ch <- chunk:
						case <-sessCtx.Done():
						}
					}
				}
			}
		case FrameTypeRPCReq:
			reqFrame := frame
			rpcCtx, rpcCancel := context.WithCancel(sessCtx)

			var uploadCh chan UploadChunkPayload
			if reqFrame.Method == MethodLoadImage {
				uploadCh = make(chan UploadChunkPayload, 8)
			}

			inFlightMu.Lock()
			inFlight[reqFrame.ID] = rpcCancel
			if uploadCh != nil {
				uploads[reqFrame.ID] = uploadCh
			}
			inFlightMu.Unlock()

			wg.Add(1)
			go func(f Frame, rCtx context.Context, rCancel context.CancelFunc, upCh chan UploadChunkPayload) {
				defer wg.Done()
				defer rCancel()
				defer func() {
					inFlightMu.Lock()
					delete(inFlight, f.ID)
					delete(uploads, f.ID)
					inFlightMu.Unlock()
				}()
				c.handleRPC(rCtx, f, upCh, sendFrame)
			}(reqFrame, rpcCtx, rpcCancel, uploadCh)
		}
	}
}

func (c *Client) handleRPC(
	ctx context.Context,
	req Frame,
	uploadCh <-chan UploadChunkPayload,
	sendFrame func(Frame) error,
) {
	sendLine := func(line string) {
		raw, _ := json.Marshal(LinePayload{Line: line})
		_ = sendFrame(Frame{
			Type:    FrameTypeStreamChunk,
			ID:      req.ID,
			Channel: ChannelLine,
			Data:    raw,
		})
	}
	sendLogEvent := func(ev logtail.LogEvent) {
		raw, _ := json.Marshal(ev)
		_ = sendFrame(Frame{
			Type:    FrameTypeStreamChunk,
			ID:      req.ID,
			Channel: ChannelLogEvent,
			Data:    raw,
		})
	}
	replyUnary := func(result any, err error) {
		resp := Frame{Type: FrameTypeRPCResp, ID: req.ID}
		if err != nil {
			resp.Error = err.Error()
		} else if result != nil {
			raw, mErr := json.Marshal(result)
			if mErr != nil {
				resp.Error = mErr.Error()
			} else {
				resp.Result = raw
			}
		}
		_ = sendFrame(resp)
	}
	replyStreamEnd := func(result any, err error) {
		resp := Frame{Type: FrameTypeStreamEnd, ID: req.ID}
		if err != nil {
			resp.Error = err.Error()
		} else if result != nil {
			raw, mErr := json.Marshal(result)
			if mErr != nil {
				resp.Error = mErr.Error()
			} else {
				resp.Result = raw
			}
		}
		_ = sendFrame(resp)
	}

	switch req.Method {
	case MethodListContainers:
		var p ListContainersParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyUnary(nil, err)
			return
		}
		containers, err := c.cfg.Exec.ListContainers(ctx, p.ProjectSlug)
		replyUnary(containers, err)

	case MethodListActive:
		containers, err := c.cfg.Exec.ListActiveContainers(ctx)
		replyUnary(containers, err)

	case MethodWriteEnvFile:
		var p WriteEnvFileParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyUnary(nil, err)
			return
		}
		destPath, err := c.cfg.Exec.WriteEnvFile(ctx, p.WorkDir, p.Vars)
		replyUnary(WriteEnvFileResult{Path: destPath}, err)

	case MethodRegistryLogin:
		var p docker.RegistryAuth
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyUnary(nil, err)
			return
		}
		replyUnary(nil, c.cfg.Exec.RegistryLogin(ctx, p))

	case MethodHostMetrics:
		snap, err := c.cfg.Exec.HostMetrics(ctx)
		replyUnary(snap, err)

	case MethodProjectAction:
		var p ProjectActionParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		if p.Project == nil {
			replyStreamEnd(nil, errors.New("project payload is required"))
			return
		}
		err := c.cfg.Exec.ProjectAction(ctx, p.Project, p.Action, sendLine)
		replyStreamEnd(nil, err)

	case MethodComposeBuild:
		var p ComposeBuildParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		if p.Project == nil {
			replyStreamEnd(nil, errors.New("project payload is required"))
			return
		}
		err := c.cfg.Exec.ComposeBuild(ctx, p.Project, p.ExtraEnv, sendLine)
		replyStreamEnd(nil, err)

	case MethodComposePull:
		var p ComposePullParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		if p.Project == nil {
			replyStreamEnd(nil, errors.New("project payload is required"))
			return
		}
		err := c.cfg.Exec.ComposePull(ctx, p.Project, p.Auth, p.ExtraEnv, sendLine)
		replyStreamEnd(nil, err)

	case MethodPullImage:
		var p PullImageParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		replyStreamEnd(nil, c.cfg.Exec.PullImage(ctx, p.Ref, p.Auth, sendLine))

	case MethodComposeUp:
		var p ComposeUpParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		if p.Project == nil {
			replyStreamEnd(nil, errors.New("project payload is required"))
			return
		}
		err := c.cfg.Exec.ComposeUp(ctx, p.Project, p.NoBuild, p.ExtraEnv, sendLine)
		replyStreamEnd(nil, err)

	case MethodComposeMigrate:
		var p ComposeMigrateParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		if p.Project == nil {
			replyStreamEnd(nil, errors.New("project payload is required"))
			return
		}
		replyStreamEnd(nil, c.cfg.Exec.ComposeMigrate(ctx, p.Project, p.Service, p.Command, p.ExtraEnv, sendLine))

	case MethodLoadImage:
		var p LoadImageParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		loaded, err := c.handleLoadImage(ctx, p, uploadCh, sendLine)
		replyStreamEnd(loaded, err)

	case MethodGitSync:
		var p gitrepo.SyncSpec
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		res, err := c.cfg.Exec.GitSync(ctx, p, sendLine)
		replyStreamEnd(res, err)

	case MethodGitCheckout:
		var p GitCheckoutParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		replyStreamEnd(nil, c.cfg.Exec.GitCheckout(ctx, p.WorkDir, p.Commit, sendLine))

	case MethodListComposeImages:
		var p ListComposeImagesParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyUnary(nil, err)
			return
		}
		images, err := c.cfg.Exec.ListComposeImages(ctx, &db.Project{
			Slug:        p.ProjectSlug,
			WorkDir:     p.WorkDir,
			ComposeFile: p.ComposeFile,
		})
		replyUnary(images, err)

	case MethodImageExists:
		var p ImageExistsParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyUnary(nil, err)
			return
		}
		exists, err := c.cfg.Exec.ImageExists(ctx, p.Ref)
		replyUnary(ImageExistsResult{Exists: exists}, err)

	case MethodTagImage:
		var p TagImageParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyUnary(nil, err)
			return
		}
		replyUnary(nil, c.cfg.Exec.TagImage(ctx, p.SourceRef, p.TargetRef))

	case MethodStreamContainerLogs:
		var p StreamContainerLogsParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		err := c.cfg.Exec.StreamContainerLogs(ctx, p.ProjectSlug, p.ContainerID, p.Options, sendLogEvent)
		replyStreamEnd(nil, err)

	case MethodStreamFileLogs:
		var p StreamFileLogsParams
		if err := unmarshalParams(req.Params, &p); err != nil {
			replyStreamEnd(nil, err)
			return
		}
		err := c.cfg.Exec.StreamFileLogs(ctx, p.FilePath, p.ParserType, p.Options, sendLogEvent)
		replyStreamEnd(nil, err)

	default:
		replyUnary(nil, fmt.Errorf(unknownMethodPrefix+" %q", req.Method))
	}
}

func (c *Client) handleLoadImage(
	ctx context.Context,
	params LoadImageParams,
	uploadCh <-chan UploadChunkPayload,
	sendLine func(string),
) ([]string, error) {
	suffix := ".tar"
	if strings.HasSuffix(strings.ToLower(params.Filename), ".tar.gz") || strings.HasSuffix(strings.ToLower(params.Filename), ".tgz") {
		suffix = ".tar.gz"
	}
	tmpFile, err := os.CreateTemp("", "dockpilot-agent-upload-*"+suffix)
	if err != nil {
		return nil, fmt.Errorf("create temp upload file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	for {
		var chunk UploadChunkPayload
		select {
		case <-ctx.Done():
			_ = tmpFile.Close()
			return nil, ctx.Err()
		case chunk = <-uploadCh:
		}

		if chunk.Data != "" {
			decoded, decErr := base64.StdEncoding.DecodeString(chunk.Data)
			if decErr != nil {
				_ = tmpFile.Close()
				return nil, fmt.Errorf("decode upload chunk: %w", decErr)
			}
			if _, wErr := tmpFile.Write(decoded); wErr != nil {
				_ = tmpFile.Close()
				return nil, fmt.Errorf("write upload chunk: %w", wErr)
			}
		}
		if chunk.EOF {
			break
		}
	}

	if err := tmpFile.Close(); err != nil {
		return nil, fmt.Errorf("close staged tarball: %w", err)
	}
	return c.cfg.Exec.LoadImage(ctx, tmpPath, sendLine)
}

func unmarshalParams(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode params: %w", err)
	}
	return nil
}

var _ = ([]docker.EnvPair)(nil)
