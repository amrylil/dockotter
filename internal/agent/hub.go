package agent

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/db"
)

const (
	defaultPingInterval = 25 * time.Second
	defaultPongTimeout  = 75 * time.Second
	uploadChunkBytes    = 256 * 1024
)

// ErrAgentOffline indicates no active WebSocket agent session is connected for the target node.
var ErrAgentOffline = errors.New("remote node agent is offline")

type callOutcome struct {
	result json.RawMessage
	err    error
}

type pendingCall struct {
	onChunk func(channel string, data json.RawMessage)
	done    chan callOutcome
}

// AgentSession represents one live outbound WebSocket connection from a worker agent.
type AgentSession struct {
	nodeID       int64
	nodeName     string
	agentVersion string
	connectedAt  time.Time

	conn *websocket.Conn

	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[string]*pendingCall

	lastSeenMu sync.RWMutex
	lastSeenAt time.Time

	nextID    atomic.Uint64
	closeCh   chan struct{}
	closeOnce sync.Once
}

func newAgentSession(nodeID int64, nodeName, agentVersion string, conn *websocket.Conn) *AgentSession {
	now := time.Now().UTC()
	return &AgentSession{
		nodeID:       nodeID,
		nodeName:     nodeName,
		agentVersion: agentVersion,
		connectedAt:  now,
		lastSeenAt:   now,
		conn:         conn,
		pending:      make(map[string]*pendingCall),
		closeCh:      make(chan struct{}),
	}
}

func (s *AgentSession) sendFrame(frame Frame) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	_ = s.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	return s.conn.WriteJSON(frame)
}

func (s *AgentSession) touchLastSeen(t time.Time) {
	s.lastSeenMu.Lock()
	s.lastSeenAt = t
	s.lastSeenMu.Unlock()
}

func (s *AgentSession) lastSeen() time.Time {
	s.lastSeenMu.RLock()
	defer s.lastSeenMu.RUnlock()
	return s.lastSeenAt
}

func (s *AgentSession) registerPending(id string, onChunk func(channel string, data json.RawMessage)) *pendingCall {
	pc := &pendingCall{
		onChunk: onChunk,
		done:    make(chan callOutcome, 1),
	}
	s.pendingMu.Lock()
	s.pending[id] = pc
	s.pendingMu.Unlock()
	return pc
}

func (s *AgentSession) unregisterPending(id string) {
	s.pendingMu.Lock()
	delete(s.pending, id)
	s.pendingMu.Unlock()
}

func (s *AgentSession) getPending(id string) *pendingCall {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	return s.pending[id]
}

func (s *AgentSession) resolvePending(id string, outcome callOutcome) {
	s.pendingMu.Lock()
	pc, ok := s.pending[id]
	if ok {
		delete(s.pending, id)
	}
	s.pendingMu.Unlock()

	if ok {
		select {
		case pc.done <- outcome:
		default:
		}
	}
}

func (s *AgentSession) close() {
	s.closeOnce.Do(func() {
		close(s.closeCh)

		s.writeMu.Lock()
		_ = s.conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "session closed"),
			time.Now().Add(2*time.Second),
		)
		s.writeMu.Unlock()
		_ = s.conn.Close()

		s.pendingMu.Lock()
		for id, pc := range s.pending {
			delete(s.pending, id)
			select {
			case pc.done <- callOutcome{err: ErrAgentOffline}:
			default:
			}
		}
		s.pendingMu.Unlock()
	})
}

// Hub manages connected remote worker agents and multiplexes RPC requests to them.
type Hub struct {
	db           *sql.DB
	logger       *slog.Logger
	pingInterval time.Duration
	pongTimeout  time.Duration

	mu       sync.RWMutex
	sessions map[int64]*AgentSession
}

// NewHub constructs an Agent Hub backed by database for node status updates.
func NewHub(database *sql.DB, logger *slog.Logger) *Hub {
	return &Hub{
		db:           database,
		logger:       logger,
		pingInterval: defaultPingInterval,
		pongTimeout:  defaultPongTimeout,
		sessions:     make(map[int64]*AgentSession),
	}
}

// SetHeartbeatTimings overrides heartbeat intervals (primarily for deterministic unit tests).
func (h *Hub) SetHeartbeatTimings(pingInterval, pongTimeout time.Duration) {
	if pingInterval > 0 {
		h.pingInterval = pingInterval
	}
	if pongTimeout > 0 {
		h.pongTimeout = pongTimeout
	}
}

// Register binds a connected WebSocket session to nodeID, closing any superseded session.
func (h *Hub) Register(nodeID int64, nodeName, agentVersion string, conn *websocket.Conn) *AgentSession {
	sess := newAgentSession(nodeID, nodeName, agentVersion, conn)

	h.mu.Lock()
	old := h.sessions[nodeID]
	h.sessions[nodeID] = sess
	h.mu.Unlock()

	if old != nil {
		old.close()
	}

	if h.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = db.UpdateNodeStatus(ctx, h.db, nodeID, "online", sess.connectedAt)
		cancel()
	}
	if h.logger != nil {
		h.logger.Info("remote agent connected", "node_id", nodeID, "node_name", nodeName, "agent_version", agentVersion)
	}
	return sess
}

func (h *Hub) unregister(nodeID int64, sess *AgentSession) {
	h.mu.Lock()
	current := h.sessions[nodeID]
	isCurrent := current == sess
	if isCurrent {
		delete(h.sessions, nodeID)
	}
	h.mu.Unlock()

	sess.close()

	if isCurrent {
		if h.db != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = db.UpdateNodeStatus(ctx, h.db, nodeID, "offline", time.Now().UTC())
			cancel()
		}
		if h.logger != nil {
			h.logger.Info("remote agent disconnected", "node_id", nodeID, "node_name", sess.nodeName)
		}
	}
}

// ServeSession runs the read and heartbeat loops for a registered AgentSession until closed or ctx canceled.
func (h *Hub) ServeSession(ctx context.Context, sess *AgentSession) {
	defer h.unregister(sess.nodeID, sess)

	_ = sess.conn.SetReadDeadline(time.Now().Add(h.pongTimeout))
	sess.conn.SetPongHandler(func(string) error {
		now := time.Now().UTC()
		sess.touchLastSeen(now)
		return sess.conn.SetReadDeadline(time.Now().Add(h.pongTimeout))
	})

	hbCtx, hbCancel := context.WithCancel(ctx)
	defer hbCancel()

	go func() {
		ticker := time.NewTicker(h.pingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-sess.closeCh:
				return
			case <-ticker.C:
				if err := sess.sendFrame(Frame{
					Type: FrameTypePing,
					TS:   time.Now().UTC().UnixMilli(),
				}); err != nil {
					sess.close()
					return
				}
			}
		}
	}()

	go func() {
		select {
		case <-ctx.Done():
			sess.close()
		case <-sess.closeCh:
		}
	}()

	for {
		var frame Frame
		if err := sess.conn.ReadJSON(&frame); err != nil {
			return
		}
		_ = sess.conn.SetReadDeadline(time.Now().Add(h.pongTimeout))
		now := time.Now().UTC()
		sess.touchLastSeen(now)

		switch frame.Type {
		case FrameTypePing:
			_ = sess.sendFrame(Frame{Type: FrameTypePong, TS: frame.TS})
		case FrameTypePong:
			if h.db != nil {
				dbCtx, dbCancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = db.UpdateNodeStatus(dbCtx, h.db, sess.nodeID, "online", now)
				dbCancel()
			}
		case FrameTypeStreamChunk:
			if pc := sess.getPending(frame.ID); pc != nil && pc.onChunk != nil {
				pc.onChunk(frame.Channel, frame.Data)
			}
		case FrameTypeRPCResp, FrameTypeStreamEnd:
			var err error
			if frame.Error != "" {
				err = errors.New(frame.Error)
			}
			sess.resolvePending(frame.ID, callOutcome{
				result: frame.Result,
				err:    err,
			})
		}
	}
}

// CloseAll closes all active agent WebSocket sessions during server shutdown.
func (h *Hub) CloseAll() {
	h.mu.Lock()
	list := make([]*AgentSession, 0, len(h.sessions))
	for _, s := range h.sessions {
		list = append(list, s)
	}
	h.mu.Unlock()

	for _, s := range list {
		s.close()
	}
}

// Disconnect closes the active WebSocket session for nodeID, if any.
func (h *Hub) Disconnect(nodeID int64) {
	h.mu.RLock()
	sess, ok := h.sessions[nodeID]
	h.mu.RUnlock()
	if ok && sess != nil {
		sess.close()
	}
}

// IsOnline reports whether nodeID currently has an active agent session.
func (h *Hub) IsOnline(nodeID int64) bool {
	h.mu.RLock()
	_, ok := h.sessions[nodeID]
	h.mu.RUnlock()
	return ok
}

// NodeRuntimeInfo exposes live in-memory metadata for a connected node.
type NodeRuntimeInfo struct {
	Online       bool
	AgentVersion string
	LastSeenAt   time.Time
}

// RuntimeInfo returns live connection status, reported agent version, and last heartbeat timestamp for nodeID.
func (h *Hub) RuntimeInfo(nodeID int64) NodeRuntimeInfo {
	h.mu.RLock()
	sess, ok := h.sessions[nodeID]
	h.mu.RUnlock()
	if !ok {
		return NodeRuntimeInfo{}
	}
	return NodeRuntimeInfo{
		Online:       true,
		AgentVersion: sess.agentVersion,
		LastSeenAt:   sess.lastSeen(),
	}
}

func (h *Hub) getSession(nodeID int64) (*AgentSession, error) {
	h.mu.RLock()
	sess, ok := h.sessions[nodeID]
	h.mu.RUnlock()
	if !ok || sess == nil {
		return nil, ErrAgentOffline
	}
	return sess, nil
}

// Call executes a unary RPC on the target node's active agent session.
func (h *Hub) Call(ctx context.Context, nodeID int64, method string, params any, resultDst any) error {
	return h.CallStream(ctx, nodeID, method, params, nil, resultDst)
}

// CallStream executes a streaming or unary RPC and invokes onChunk for every incoming stream chunk.
func (h *Hub) CallStream(
	ctx context.Context,
	nodeID int64,
	method string,
	params any,
	onChunk func(channel string, data json.RawMessage),
	resultDst any,
) error {
	sess, err := h.getSession(nodeID)
	if err != nil {
		return err
	}

	var rawParams json.RawMessage
	if params != nil {
		rawParams, err = json.Marshal(params)
		if err != nil {
			return fmt.Errorf("marshal rpc params for %s: %w", method, err)
		}
	}

	id := fmt.Sprintf("rpc-%d", sess.nextID.Add(1))
	pc := sess.registerPending(id, onChunk)

	if err := sess.sendFrame(Frame{
		Type:   FrameTypeRPCReq,
		ID:     id,
		Method: method,
		Params: rawParams,
	}); err != nil {
		sess.unregisterPending(id)
		return fmt.Errorf("%w: send request %s: %v", ErrAgentOffline, method, err)
	}

	return awaitCallOutcome(ctx, sess, id, pc, resultDst)
}

// CallUpload streams a local tarball file to the remote agent for docker load, while receiving output lines.
func (h *Hub) CallUpload(
	ctx context.Context,
	nodeID int64,
	params LoadImageParams,
	tarPath string,
	onChunk func(channel string, data json.RawMessage),
	resultDst any,
) error {
	sess, err := h.getSession(nodeID)
	if err != nil {
		return err
	}

	rawParams, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("marshal upload params: %w", err)
	}

	file, err := os.Open(tarPath)
	if err != nil {
		return fmt.Errorf("open tarball for remote upload: %w", err)
	}
	defer func() { _ = file.Close() }()

	id := fmt.Sprintf("rpc-%d", sess.nextID.Add(1))
	pc := sess.registerPending(id, onChunk)

	if err := sess.sendFrame(Frame{
		Type:   FrameTypeRPCReq,
		ID:     id,
		Method: MethodLoadImage,
		Params: rawParams,
	}); err != nil {
		sess.unregisterPending(id)
		return fmt.Errorf("%w: send LoadImage request: %v", ErrAgentOffline, err)
	}

	buf := make([]byte, uploadChunkBytes)
	for {
		if ctx.Err() != nil {
			_ = sess.sendFrame(Frame{Type: FrameTypeCancel, ID: id})
			sess.unregisterPending(id)
			return ctx.Err()
		}
		n, readErr := file.Read(buf)
		if n > 0 {
			encoded := base64.StdEncoding.EncodeToString(buf[:n])
			payloadRaw, _ := json.Marshal(UploadChunkPayload{Data: encoded})
			if sendErr := sess.sendFrame(Frame{
				Type:    FrameTypeStreamChunk,
				ID:      id,
				Channel: ChannelUploadChunk,
				Data:    payloadRaw,
			}); sendErr != nil {
				sess.unregisterPending(id)
				return fmt.Errorf("%w: stream tarball chunk: %v", ErrAgentOffline, sendErr)
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			_ = sess.sendFrame(Frame{Type: FrameTypeCancel, ID: id})
			sess.unregisterPending(id)
			return fmt.Errorf("read tarball for upload: %w", readErr)
		}
	}

	eofRaw, _ := json.Marshal(UploadChunkPayload{EOF: true})
	if err := sess.sendFrame(Frame{
		Type:    FrameTypeStreamChunk,
		ID:      id,
		Channel: ChannelUploadChunk,
		Data:    eofRaw,
	}); err != nil {
		sess.unregisterPending(id)
		return fmt.Errorf("%w: finish tarball stream: %v", ErrAgentOffline, err)
	}

	return awaitCallOutcome(ctx, sess, id, pc, resultDst)
}

func awaitCallOutcome(ctx context.Context, sess *AgentSession, id string, pc *pendingCall, resultDst any) error {
	select {
	case outcome := <-pc.done:
		if outcome.err != nil {
			return outcome.err
		}
		if resultDst != nil && len(outcome.result) > 0 && string(outcome.result) != "null" {
			if err := json.Unmarshal(outcome.result, resultDst); err != nil {
				return fmt.Errorf("decode rpc result: %w", err)
			}
		}
		return nil
	case <-sess.closeCh:
		sess.unregisterPending(id)
		return ErrAgentOffline
	case <-ctx.Done():
		_ = sess.sendFrame(Frame{Type: FrameTypeCancel, ID: id})
		sess.unregisterPending(id)
		return ctx.Err()
	}
}
