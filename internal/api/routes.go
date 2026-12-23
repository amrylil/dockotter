package api

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/amrylil/dockpilot/internal/modules/auth"
	"github.com/amrylil/dockpilot/internal/modules/envvars"
	"github.com/amrylil/dockpilot/internal/modules/files"
	"github.com/amrylil/dockpilot/internal/modules/nodes"
	"github.com/amrylil/dockpilot/internal/modules/projects"
	"github.com/amrylil/dockpilot/internal/modules/registries"
	"github.com/amrylil/dockpilot/internal/modules/targets"
)

func (s *Server) routes() {
	s.router.Use(middleware.RequestID)
	s.router.Use(clientIPMiddleware(s.cfg.TrustedProxies))
	s.router.Use(middleware.Logger)
	s.router.Use(middleware.Recoverer)
	s.router.Use(securityHeaders)

	sessions := auth.NewHandler(auth.NewService(s.db, s.cfg), s.logger)
	servers := nodes.NewHandler(s.nodes, s.logger)

	// These work without a session. Webhooks and agents are verified by their handlers.
	s.router.Get("/api/health", s.handleHealth)
	sessions.PublicRoutes(s.router)
	servers.PublicRoutes(s.router)
	s.webhookRoutes(s.router)

	s.router.Group(func(r chi.Router) {
		r.Use(sessions.RequireSession)
		sessions.Routes(r)
		servers.Routes(r)
		files.NewHandler(files.NewService(s.cfg), s.logger).Routes(r)
		registries.NewHandler(registries.NewService(s.db, s.cfg, s.exec), s.logger).Routes(r)
		projects.NewHandler(s.projects, s.logger).Routes(r)
		targets.NewHandler(s.targets, s.projects, s.logger).Routes(r)
		envvars.NewHandler(envvars.NewService(s.db, s.cfg), s.projects, s.targets, s.logger).Routes(r)
		s.domainRoutes(r)
		s.deploymentRoutes(r)
		s.logRoutes(r)
	})

	s.router.NotFound(newSPAHandler().ServeHTTP)
}

func (s *Server) webhookRoutes(r chi.Router) {
	r.Post("/api/webhooks/github/{slug}", s.handleGitHubWebhook)
	r.Post("/api/webhooks/gitlab/{slug}", s.handleGitLabWebhook)
	r.Post("/api/webhooks/github/{slug}/status", s.handleWebhookStatus(s.readGitHubWebhook))
	r.Post("/api/webhooks/gitlab/{slug}/status", s.handleWebhookStatus(s.readGitLabWebhook))
}

func (s *Server) domainRoutes(r chi.Router) {
	r.Get("/api/domains/providers", s.handleListDomainProviders)
	r.Put("/api/domains/providers/{provider}", s.handleSaveDomainProvider)
	r.Post("/api/domains/providers/{provider}/test", s.handleTestDomainProvider)

	r.Get("/api/domains", s.handleListDomains)
	r.Post("/api/domains", s.handleCreateDomain)
	r.Put("/api/domains/{id}", s.handleUpdateDomain)
	r.Post("/api/domains/{id}/sync", s.handleSyncDomain)
	r.Get("/api/domains/{id}/preview", s.handlePreviewDomain)
	r.Delete("/api/domains/{id}", s.handleDeleteDomain)
}

func (s *Server) deploymentRoutes(r chi.Router) {
	r.Post("/api/projects/{id}/deploy", s.handleTriggerDeploy)
	r.Post("/api/projects/{id}/rollback", s.handleRollback)
	r.Post("/api/projects/{id}/upload-image", s.handleUploadImage)
	r.Post("/api/projects/{id}/upload-image/init", s.handleUploadImageInit)
	r.Put("/api/projects/{id}/upload-image/{uploadId}/chunk/{index}", s.handleUploadImageChunk)
	r.Post("/api/projects/{id}/upload-image/{uploadId}/complete", s.handleUploadImageComplete)

	r.Get("/api/projects/{id}/deployments", s.handleListDeployments)
	r.Get("/api/deployments/{id}", s.handleGetDeployment)

	r.Get("/api/projects/{id}/releases", s.handleListReleases)
	r.Post("/api/releases/{id}/retry", s.handleRetryRelease)
	r.Post("/api/releases/{id}/rollback", s.handleRollbackRelease)
	r.Post("/api/targets/{id}/migrate", s.handleRunMigration)
}

func (s *Server) logRoutes(r chi.Router) {
	r.Get("/api/projects/{id}/containers/{containerId}/logs/stream", s.handleContainerLogStream)
	r.Get("/api/projects/{id}/applog/stream", s.handleAppLogStream)
	r.Get("/api/deployments/{id}/logs/stream", s.handleDeploymentLogStream)
}
