package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/executor"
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
	if _, err := BuildWebSocketURL(cfg.ServerURL); err != nil {
		return nil, err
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

// ErrInsecureServerURL refuses a connection that others on the network could read.
var ErrInsecureServerURL = errors.New("the panel address must start with https://, because the agent token, env values, and registry logins travel over this connection; http:// is only accepted for localhost")

// BuildWebSocketURL turns the address of the panel into its /ws/agent WebSocket endpoint. Without a
// scheme it means https. Only a panel on the same machine may be reached without TLS.
func BuildWebSocketURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	hasScheme := strings.Contains(trimmed, "://")
	if !hasScheme {
		trimmed = "https://" + trimmed
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("parse server url: %w", err)
	}
	if !hasScheme && isLoopback(u.Hostname()) {
		u.Scheme = "ws"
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
	u.Scheme = strings.ToLower(u.Scheme)
	if u.Scheme == "ws" && !isLoopback(u.Hostname()) {
		return "", ErrInsecureServerURL
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/ws/agent"
	}
	return u.String(), nil
}

func isLoopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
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
				handleRPC(rCtx, c.cfg.Exec, f, upCh, sendFrame)
			}(reqFrame, rpcCtx, rpcCancel, uploadCh)
		}
	}
}
