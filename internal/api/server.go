package api

import (
	"database/sql"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/domains"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/modules/nodes"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/targets"
	"github.com/amrylil/dockpilot/internal/runner"
)

// Server holds the dependencies of the control panel API. Its routes are in routes.go.
type Server struct {
	router   chi.Router
	db       *sql.DB
	cfg      *config.Config
	exec     executor.Executor
	runner   *runner.Manager
	domains  *domains.Manager
	projects *projects.Service
	targets  *targets.Service
	nodes    *nodes.Service
	uploads  *chunkUploadStore
	logger   *slog.Logger
}

// NewServer returns the control panel API with all its routes. A nil logger discards all messages.
func NewServer(database *sql.DB, cfg *config.Config, exec executor.Executor, runnerMgr *runner.Manager, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &Server{
		router:  chi.NewRouter(),
		db:      database,
		cfg:     cfg,
		exec:    exec,
		runner:  runnerMgr,
		domains: domains.NewManager(database, cfg, logger),
		uploads: newChunkUploadStore(),
		logger:  logger,
	}

	s.projects = projects.NewService(database, cfg, exec, s.domains, logger)
	s.targets = targets.NewService(database, cfg, s.domains)
	s.nodes = nodes.NewService(database, cfg, exec, logger)

	s.routes()
	return s
}

// SetAgentHub attaches the remote WebSocket agent hub used for /ws/agent and /api/nodes endpoints.
func (s *Server) SetAgentHub(hub *agent.Hub) {
	s.nodes.SetHub(hub)
}

func (s *Server) execForNode(nodeID int64) executor.Executor {
	return executor.ForNode(s.exec, nodeID)
}

// Router returns the underlying http.Handler.
func (s *Server) Router() http.Handler {
	return s.router
}
