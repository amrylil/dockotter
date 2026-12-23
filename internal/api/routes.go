package api

import (
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/amrylil/dockpilot/internal/modules/projects"
)

func (s *Server) routes() {
	s.router.Use(middleware.RequestID)
	s.router.Use(clientIPMiddleware(s.cfg.TrustedProxies))
	s.router.Use(middleware.Logger)
	s.router.Use(middleware.Recoverer)
	s.router.Use(securityHeaders)

	s.publicRoutes(s.router)
	s.router.Group(func(r chi.Router) {
		r.Use(s.requireAuth)
		s.hostRoutes(r)
		s.nodeRoutes(r)
		s.registryRoutes(r)
		s.domainRoutes(r)
		projects.NewHandler(s.projects, s.logger).Routes(r)
		s.projectRoutes(r)
		s.deploymentRoutes(r)
		s.targetRoutes(r)
	})

	s.router.NotFound(newSPAHandler().ServeHTTP)
}

// publicRoutes work without a session. Webhooks and agents are verified by their handlers.
func (s *Server) publicRoutes(r chi.Router) {
	r.Get("/api/health", s.handleHealth)
	r.Post("/api/auth/login", s.handleLogin)
	r.Post("/api/auth/logout", s.handleLogout)

	r.Post("/api/webhooks/github/{slug}", s.handleGitHubWebhook)
	r.Post("/api/webhooks/gitlab/{slug}", s.handleGitLabWebhook)
	r.Post("/api/webhooks/github/{slug}/status", s.handleWebhookStatus(s.readGitHubWebhook))
	r.Post("/api/webhooks/gitlab/{slug}/status", s.handleWebhookStatus(s.readGitLabWebhook))

	r.Get("/ws/agent", s.handleAgentWS)
}

func (s *Server) hostRoutes(r chi.Router) {
	r.Get("/api/auth/me", s.handleMe)
	r.Get("/api/host/metrics", s.handleHostMetrics)
	r.Get("/api/containers", s.handleListContainers)
	r.Get("/api/fs/dirs", s.handleListDirs)
	r.Post("/api/fs/dirs", s.handleCreateDir)
}

func (s *Server) nodeRoutes(r chi.Router) {
	r.Get("/api/nodes", s.handleListNodes)
	r.Post("/api/nodes", s.handleCreateNode)
	r.Post("/api/nodes/{id}/rotate-token", s.handleRotateNodeToken)
	r.Delete("/api/nodes/{id}", s.handleDeleteNode)
	r.Get("/api/nodes/{id}/metrics", s.handleNodeMetrics)
}

func (s *Server) registryRoutes(r chi.Router) {
	r.Get("/api/registries", s.handleListRegistries)
	r.Post("/api/registries", s.handleCreateRegistry)
	r.Put("/api/registries/{id}", s.handleUpdateRegistry)
	r.Delete("/api/registries/{id}", s.handleDeleteRegistry)
	r.Post("/api/registries/{id}/test", s.handleTestRegistry)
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

func (s *Server) projectRoutes(r chi.Router) {
	r.Get("/api/projects/{id}/env", s.handleGetProjectEnv)
	r.Put("/api/projects/{id}/env", s.handlePutProjectEnv)
	r.Get("/api/projects/{id}/containers/{containerId}/logs/stream", s.handleContainerLogStream)
	r.Get("/api/projects/{id}/applog/stream", s.handleAppLogStream)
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
	r.Get("/api/deployments/{id}/logs/stream", s.handleDeploymentLogStream)

	r.Get("/api/projects/{id}/releases", s.handleListReleases)
	r.Post("/api/releases/{id}/retry", s.handleRetryRelease)
	r.Post("/api/releases/{id}/rollback", s.handleRollbackRelease)
}

func (s *Server) targetRoutes(r chi.Router) {
	r.Get("/api/projects/{id}/targets", s.handleListTargets)
	r.Post("/api/projects/{id}/targets", s.handleCreateTarget)
	r.Put("/api/targets/{id}", s.handleUpdateTarget)
	r.Delete("/api/targets/{id}", s.handleDeleteTarget)

	r.Post("/api/targets/{id}/migrate", s.handleRunMigration)
	r.Post("/api/targets/{id}/tunnel/test", s.handleTestTargetTunnel)
	r.Get("/api/targets/{id}/env", s.handleGetTargetEnv)
	r.Put("/api/targets/{id}/env", s.handlePutTargetEnv)
}
