package api

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/amrylil/dockpilot/internal/modules/auth"
	"github.com/amrylil/dockpilot/internal/modules/backup"
	"github.com/amrylil/dockpilot/internal/modules/deployments"
	"github.com/amrylil/dockpilot/internal/modules/domains"
	"github.com/amrylil/dockpilot/internal/modules/envvars"
	"github.com/amrylil/dockpilot/internal/modules/files"
	"github.com/amrylil/dockpilot/internal/modules/logs"
	"github.com/amrylil/dockpilot/internal/modules/nodes"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/registries"
	"github.com/amrylil/dockpilot/internal/modules/targets"
	"github.com/amrylil/dockpilot/internal/modules/uploads"
	"github.com/amrylil/dockpilot/internal/modules/webhooks"
)

func (s *Server) routes() {
	s.router.Use(middleware.RequestID)
	s.router.Use(clientIPMiddleware(s.cfg.TrustedProxies))
	s.router.Use(middleware.Logger)
	s.router.Use(middleware.Recoverer)
	s.router.Use(securityHeaders)

	sessions := auth.NewHandler(auth.NewService(s.db, s.cfg), s.logger)
	servers := nodes.NewHandler(s.nodes, s.logger)
	hooks := webhooks.NewHandler(webhooks.NewService(s.db, s.runner), s.logger)

	// All that is served at the public address, if there is one.
	public := chi.NewRouter()
	servers.PublicRoutes(public)
	hooks.PublicRoutes(public)
	public.NotFound(notPublic)
	public.MethodNotAllowed(notPublic)
	s.router.Use(onlyAtPublicURL(s.cfg.PublicURL, public))

	// These work without a session. Webhooks and agents are verified by their handlers.
	s.router.Get("/api/health", s.handleHealth)
	sessions.PublicRoutes(s.router)
	servers.PublicRoutes(s.router)
	hooks.PublicRoutes(s.router)

	s.router.Group(func(r chi.Router) {
		r.Use(sessions.RequireSession)
		r.Get("/api/settings", s.handleSettings)
		sessions.Routes(r)
		servers.Routes(r)
		backup.NewHandler(backup.NewService(s.db, s.cfg, s.runner, s.nodes, s.logger), sessions, s.logger).Routes(r)
		files.NewHandler(files.NewService(s.cfg), s.logger).Routes(r)
		registries.NewHandler(registries.NewService(s.db, s.cfg, s.exec), s.logger).Routes(r)
		projects.NewHandler(s.projects, s.logger).Routes(r)
		targets.NewHandler(s.targets, s.projects, s.logger).Routes(r)
		envvars.NewHandler(envvars.NewService(s.db, s.cfg), s.projects, s.targets, s.logger).Routes(r)
		domains.NewHandler(domains.NewService(s.db, s.domains, s.logger), s.logger).Routes(r)
		deployments.NewHandler(deployments.NewService(s.db, s.runner), s.projects, s.targets, s.logger).Routes(r)
		uploads.NewHandler(uploads.NewService(s.cfg, s.runner), s.projects, s.logger).Routes(r)
		logs.NewHandler(logs.NewService(s.db, s.cfg, s.exec, s.runner), s.projects, s.logger).Routes(r)
	})

	s.router.NotFound(newSPAHandler().ServeHTTP)
}
