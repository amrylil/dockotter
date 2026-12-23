// Package api puts the feature modules together into the HTTP server of the control panel.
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
	router  chi.Router
	db      *sql.DB
	cfg     *config.Config
	exec    executor.Executor
	runner  *runner.Manager
	domains *domains.Manager
	logger  *slog.Logger

	// Services that more than one module uses, or that are changed after the routes are set.
	projects *projects.Service
	targets  *targets.Service
	nodes    *nodes.Service
}

// NewServer returns the control panel API with all its routes. A nil logger discards all messages.
func NewServer(database *sql.DB, cfg *config.Config, exec executor.Executor, runnerMgr *runner.Manager, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	domainMgr := domains.NewManager(database, cfg, logger)
	s := &Server{
		router:   chi.NewRouter(),
		db:       database,
		cfg:      cfg,
		exec:     exec,
		runner:   runnerMgr,
		domains:  domainMgr,
		logger:   logger,
		projects: projects.NewService(database, cfg, exec, domainMgr, logger),
		targets:  targets.NewService(database, cfg, domainMgr),
		nodes:    nodes.NewService(database, cfg, exec, logger),
	}
	s.routes()
	return s
}

// SetAgentHub attaches the hub that remote agents connect to. Call it before serving requests.
func (s *Server) SetAgentHub(hub *agent.Hub) {
	s.nodes.SetHub(hub)
}

// Router returns the underlying http.Handler.
func (s *Server) Router() http.Handler {
	return s.router
}
