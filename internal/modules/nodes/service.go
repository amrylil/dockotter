// Package nodes manages the servers that run projects: the panel itself and the workers whose agent
// connects to it.
package nodes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/metrics"
	"github.com/amrylil/dockpilot/internal/validate"
	"github.com/amrylil/dockpilot/internal/version"
)

// Service carries out changes to nodes and reads their state.
type Service struct {
	db     *sql.DB
	cfg    *config.Config
	exec   executor.Executor // nil without Docker
	hub    *agent.Hub        // nil until SetHub
	logger *slog.Logger
}

// NewService returns a Service. exec can be nil, which disables metrics and containers.
func NewService(database *sql.DB, cfg *config.Config, exec executor.Executor, logger *slog.Logger) *Service {
	return &Service{db: database, cfg: cfg, exec: exec, logger: logger}
}

// SetHub attaches the hub that agents connect to. Call it before serving requests.
func (s *Service) SetHub(hub *agent.Hub) { s.hub = hub }

// Node is a stored node with its live connection status.
type Node struct {
	db.Node
	AgentVersion string
}

// List returns all nodes.
func (s *Service) List(ctx context.Context) ([]Node, error) {
	stored, err := db.ListNodes(ctx, s.db)
	if err != nil {
		return nil, err
	}
	nodes := make([]Node, 0, len(stored))
	for _, n := range stored {
		nodes = append(nodes, s.live(n))
	}
	return nodes, nil
}

// Access is a node with a new agent token. The token cannot be read again later.
type Access struct {
	Node  Node
	Token string
}

// Create adds a worker. baseDir is the folder for its apps, or empty for the one of the panel.
func (s *Service) Create(ctx context.Context, name, baseDir string) (*Access, error) {
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	if baseDir, err = cleanBaseDir(baseDir); err != nil {
		return nil, err
	}
	token, err := crypto.RandomHex(32)
	if err != nil {
		return nil, apperr.Internal("failed to generate agent token", err)
	}
	node, err := db.CreateNode(ctx, s.db, name, crypto.HashToken(token), baseDir)
	if errors.Is(err, db.ErrConflict) {
		return nil, apperr.Conflict("node with the same name already exists")
	}
	if err != nil {
		return nil, err
	}
	return &Access{Node: s.live(node), Token: token}, nil
}

// RotateToken replaces the agent token of a worker and disconnects the agent that uses the old one.
func (s *Service) RotateToken(ctx context.Context, id int64) (*Access, error) {
	token, err := crypto.RandomHex(32)
	if err != nil {
		return nil, apperr.Internal("failed to generate agent token", err)
	}
	err = db.RotateNodeTokenHash(ctx, s.db, id, crypto.HashToken(token))
	switch {
	case errors.Is(err, db.ErrNotFound):
		return nil, apperr.NotFound("node not found")
	case errors.Is(err, db.ErrLocalNodeProtected):
		return nil, apperr.Invalid("local node does not use an agent token")
	case err != nil:
		return nil, err
	}
	return s.reissue(ctx, id, token)
}

// MoveBaseDir changes the folder for the apps of a worker. Its agent is disconnected and needs the
// new token, so that it cannot keep running without the new folder mounted: it would write files
// inside its own container.
func (s *Service) MoveBaseDir(ctx context.Context, id int64, baseDir string) (*Access, error) {
	baseDir, err := cleanBaseDir(baseDir)
	if err != nil {
		return nil, err
	}
	node, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	node.BaseDir = baseDir
	appsDir := node.AppsDir(s.cfg.AllowedBaseDir)
	paths, err := db.ListNodePaths(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	for _, used := range paths {
		if _, err := validate.AllowedPath(appsDir, used); err != nil {
			return nil, apperr.Conflict(fmt.Sprintf("a project on this node still uses %s, which is outside %s; change its folder first", used, appsDir))
		}
	}

	token, err := crypto.RandomHex(32)
	if err != nil {
		return nil, apperr.Internal("failed to generate agent token", err)
	}
	err = db.MoveNodeBaseDir(ctx, s.db, id, baseDir, crypto.HashToken(token))
	switch {
	case errors.Is(err, db.ErrNotFound):
		return nil, apperr.NotFound("node not found")
	case errors.Is(err, db.ErrLocalNodeProtected):
		return nil, apperr.Invalid("the folder of the local node is set with PANEL_ALLOWED_BASE_DIR")
	case err != nil:
		return nil, err
	}
	return s.reissue(ctx, id, token)
}

// reissue disconnects the agent that uses the previous token and returns the node with the new one.
func (s *Service) reissue(ctx context.Context, id int64, token string) (*Access, error) {
	s.disconnect(id)
	node, err := db.GetNodeByID(ctx, s.db, id)
	if err != nil {
		return nil, apperr.Internal("failed to reload node", err)
	}
	return &Access{Node: s.live(node), Token: token}, nil
}

// Delete removes a worker that nothing is assigned to.
func (s *Service) Delete(ctx context.Context, id int64) error {
	err := db.DeleteNode(ctx, s.db, id)
	switch {
	case errors.Is(err, db.ErrNotFound):
		return apperr.NotFound("node not found")
	case errors.Is(err, db.ErrLocalNodeProtected):
		return apperr.Invalid("local node cannot be deleted")
	case errors.Is(err, db.ErrNodeInUse):
		return apperr.Conflict("node still has assigned projects or targets; reassign or delete them first")
	case err != nil:
		return err
	}
	s.disconnect(id)
	return nil
}

// Authenticate returns the node that an agent token belongs to.
func (s *Service) Authenticate(ctx context.Context, token string) (*db.Node, error) {
	node, err := db.GetNodeByTokenHash(ctx, s.db, crypto.HashToken(token))
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.Unauthorized("invalid agent token")
	}
	return node, err
}

// PanelMetrics reads the load of the server that runs the panel.
func (s *Service) PanelMetrics(ctx context.Context) (*metrics.Snapshot, error) {
	if err := s.requireExecutor(); err != nil {
		return nil, err
	}
	return s.exec.HostMetrics(ctx)
}

// Metrics reads the load of a node.
func (s *Service) Metrics(ctx context.Context, id int64) (*metrics.Snapshot, error) {
	if s.exec == nil {
		return nil, apperr.Unavailable("metrics collector unavailable")
	}
	node, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !node.IsLocal && node.ID > 1 && (s.hub == nil || !s.hub.IsOnline(node.ID)) {
		return nil, errOffline
	}
	snapshot, err := executor.ForNode(s.exec, node.ID).HostMetrics(ctx)
	if errors.Is(err, agent.ErrAgentOffline) {
		return nil, errOffline
	}
	return snapshot, err
}

// Container is a running container.
type Container struct {
	docker.ContainerInfo
	// Project is the Dockotter project that runs the container, or nil for any other container.
	Project *db.StackOwner `json:"project"`
}

const listContainersTimeout = 5 * time.Second

// Containers returns every container that is up on a node, not only those of projects.
func (s *Service) Containers(ctx context.Context, id int64) ([]Container, error) {
	if err := s.requireExecutor(); err != nil {
		return nil, err
	}
	if _, err := s.get(ctx, id); err != nil {
		return nil, err
	}

	listCtx, cancel := context.WithTimeout(ctx, listContainersTimeout)
	defer cancel()
	running, err := executor.ForNode(s.exec, id).ListActiveContainers(listCtx)
	switch {
	case errors.Is(err, agent.ErrAgentOffline):
		return nil, errOffline
	case errors.Is(err, agent.ErrAgentOutdated):
		return nil, apperr.Unavailable(agent.ErrAgentOutdated.Error())
	case err != nil:
		if !errors.Is(err, executor.ErrDockerUnavailable) {
			s.logger.Warn("list active containers failed", "node_id", id, "error", err)
		}
		return nil, apperr.Unavailable("docker is not available on this node")
	}

	owners, err := db.StackOwners(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	containers := make([]Container, 0, len(running))
	for _, info := range running {
		c := Container{ContainerInfo: info}
		if owner, ok := owners[info.ComposeProject]; ok {
			c.Project = &owner
		}
		containers = append(containers, c)
	}
	return containers, nil
}

var errOffline = apperr.Unavailable("remote node agent is offline")

func (s *Service) requireExecutor() error {
	if s.exec == nil {
		return apperr.Unavailable("executor unavailable")
	}
	return nil
}

func (s *Service) get(ctx context.Context, id int64) (*db.Node, error) {
	node, err := db.GetNodeByID(ctx, s.db, id)
	if errors.Is(err, db.ErrNotFound) {
		return nil, apperr.NotFound("node not found")
	}
	if err != nil {
		return nil, apperr.Internal("failed to lookup node", err)
	}
	return node, nil
}

func (s *Service) disconnect(id int64) {
	if s.hub != nil {
		s.hub.Disconnect(id)
	}
}

// DisconnectAll ends the connections of all agents, which then connect again by themselves.
func (s *Service) DisconnectAll() {
	if s.hub != nil {
		s.hub.CloseAll()
	}
}

// live adds the connection status to a stored node. The panel's own node is always online.
func (s *Service) live(stored *db.Node) Node {
	n := Node{Node: *stored}
	if n.IsLocal || n.ID == 1 {
		n.Status = "online"
		n.AgentVersion = version.Version
		if n.LastSeenAt == nil {
			now := time.Now().UTC()
			n.LastSeenAt = &now
		}
		return n
	}
	if s.hub == nil {
		return n
	}
	info := s.hub.RuntimeInfo(n.ID)
	if info.Online {
		n.Status = "online"
		n.AgentVersion = info.AgentVersion
		if !info.LastSeenAt.IsZero() {
			n.LastSeenAt = &info.LastSeenAt
		}
	} else if n.Status == "online" {
		n.Status = "offline"
	}
	return n
}
