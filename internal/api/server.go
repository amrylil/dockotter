package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/domains"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/runner"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// Server wires HTTP routes, middleware, and dependencies for the control panel API.
type Server struct {
	router       chi.Router
	db           *sql.DB
	cfg          *config.Config
	exec         executor.Executor
	hub          *agent.Hub
	runner       *runner.Manager
	domains      *domains.Manager
	uploads      *chunkUploadStore
	logger       *slog.Logger
	loginLimiter *ipRateLimiter
}

// NewServer constructs a configured HTTP router with security headers, auth, webhooks, and API endpoints.
func NewServer(database *sql.DB, cfg *config.Config, exec executor.Executor, runnerMgr *runner.Manager, logger *slog.Logger) *Server {
	s := &Server{
		router:       chi.NewRouter(),
		db:           database,
		cfg:          cfg,
		exec:         exec,
		runner:       runnerMgr,
		domains:      domains.NewManager(database, cfg, logger),
		uploads:      newChunkUploadStore(),
		logger:       logger,
		loginLimiter: newIPRateLimiter(10, time.Minute),
	}

	s.router.Use(middleware.RequestID)
	s.router.Use(clientIPMiddleware(cfg.TrustedProxies))
	s.router.Use(middleware.Logger)
	s.router.Use(middleware.Recoverer)
	s.router.Use(securityHeaders)

	// Public routes
	s.router.Get("/api/health", s.handleHealth)
	s.router.Post("/api/auth/login", s.handleLogin)
	s.router.Post("/api/auth/logout", s.handleLogout)
	s.router.Post("/api/webhooks/github/{slug}", s.handleGitHubWebhook)
	s.router.Post("/api/webhooks/gitlab/{slug}", s.handleGitLabWebhook)
	s.router.Post("/api/webhooks/github/{slug}/status", s.handleWebhookStatus(s.readGitHubWebhook))
	s.router.Post("/api/webhooks/gitlab/{slug}/status", s.handleWebhookStatus(s.readGitLabWebhook))
	s.router.Get("/ws/agent", s.handleAgentWS)

	// Authenticated routes
	s.router.Group(func(r chi.Router) {
		r.Use(s.requireAuth)

		r.Get("/api/auth/me", s.handleMe)
		r.Get("/api/host/metrics", s.handleHostMetrics)
		r.Get("/api/containers", s.handleListContainers)
		r.Get("/api/fs/dirs", s.handleListDirs)
		r.Post("/api/fs/dirs", s.handleCreateDir)
		r.Get("/api/nodes", s.handleListNodes)
		r.Post("/api/nodes", s.handleCreateNode)
		r.Post("/api/nodes/{id}/rotate-token", s.handleRotateNodeToken)
		r.Delete("/api/nodes/{id}", s.handleDeleteNode)
		r.Get("/api/nodes/{id}/metrics", s.handleNodeMetrics)

		r.Get("/api/registries", s.handleListRegistries)
		r.Post("/api/registries", s.handleCreateRegistry)
		r.Put("/api/registries/{id}", s.handleUpdateRegistry)
		r.Delete("/api/registries/{id}", s.handleDeleteRegistry)
		r.Post("/api/registries/{id}/test", s.handleTestRegistry)

		r.Get("/api/domains/providers", s.handleListDomainProviders)
		r.Put("/api/domains/providers/{provider}", s.handleSaveDomainProvider)
		r.Post("/api/domains/providers/{provider}/test", s.handleTestDomainProvider)
		r.Get("/api/domains", s.handleListDomains)
		r.Post("/api/domains", s.handleCreateDomain)
		r.Put("/api/domains/{id}", s.handleUpdateDomain)
		r.Post("/api/domains/{id}/sync", s.handleSyncDomain)
		r.Get("/api/domains/{id}/preview", s.handlePreviewDomain)
		r.Delete("/api/domains/{id}", s.handleDeleteDomain)

		r.Get("/api/projects", s.handleListProjects)
		r.Post("/api/projects", s.handleCreateProject)
		r.Get("/api/projects/{id}", s.handleGetProject)
		r.Put("/api/projects/{id}", s.handleUpdateProject)
		r.Delete("/api/projects/{id}", s.handleDeleteProject)

		r.Post("/api/projects/{id}/actions/{action}", s.handleProjectAction)
		r.Post("/api/projects/{id}/deploy", s.handleTriggerDeploy)
		r.Post("/api/projects/{id}/rollback", s.handleRollback)
		r.Post("/api/projects/{id}/upload-image", s.handleUploadImage)
		r.Post("/api/projects/{id}/upload-image/init", s.handleUploadImageInit)
		r.Put("/api/projects/{id}/upload-image/{uploadId}/chunk/{index}", s.handleUploadImageChunk)
		r.Post("/api/projects/{id}/upload-image/{uploadId}/complete", s.handleUploadImageComplete)
		r.Get("/api/projects/{id}/deployments", s.handleListDeployments)
		r.Get("/api/projects/{id}/releases", s.handleListReleases)
		r.Post("/api/releases/{id}/retry", s.handleRetryRelease)
		r.Post("/api/releases/{id}/rollback", s.handleRollbackRelease)
		r.Get("/api/deployments/{id}", s.handleGetDeployment)
		r.Get("/api/deployments/{id}/logs/stream", s.handleDeploymentLogStream)
		r.Get("/api/projects/{id}/containers/{containerId}/logs/stream", s.handleContainerLogStream)
		r.Get("/api/projects/{id}/applog/stream", s.handleAppLogStream)

		r.Get("/api/projects/{id}/env", s.handleGetProjectEnv)
		r.Put("/api/projects/{id}/env", s.handlePutProjectEnv)

		r.Get("/api/projects/{id}/targets", s.handleListTargets)
		r.Post("/api/projects/{id}/targets", s.handleCreateTarget)
		r.Put("/api/targets/{id}", s.handleUpdateTarget)
		r.Delete("/api/targets/{id}", s.handleDeleteTarget)
		r.Post("/api/targets/{id}/migrate", s.handleRunMigration)
		r.Post("/api/targets/{id}/tunnel/test", s.handleTestTargetTunnel)
		r.Get("/api/targets/{id}/env", s.handleGetTargetEnv)
		r.Put("/api/targets/{id}/env", s.handlePutTargetEnv)
	})

	spa := newSPAHandler()
	s.router.NotFound(spa.ServeHTTP)

	return s
}

// SetAgentHub attaches the remote WebSocket agent hub used for /ws/agent and /api/nodes endpoints.
func (s *Server) SetAgentHub(hub *agent.Hub) {
	s.hub = hub
}

func (s *Server) execForNode(nodeID int64) executor.Executor {
	if nodeID <= 1 {
		return s.exec
	}
	if resolver, ok := s.exec.(executor.NodeResolver); ok {
		return resolver.ForNode(nodeID)
	}
	return s.exec
}

// Router returns the underlying http.Handler.
func (s *Server) Router() http.Handler {
	return s.router
}

// clientIPMiddleware resolves the client IP from X-Forwarded-For only when the TCP peer is a trusted proxy.
// Any other peer is identified by its own address, so forwarding headers it sends are ignored.
func clientIPMiddleware(trustedProxies []string) func(http.Handler) http.Handler {
	if len(trustedProxies) == 0 {
		return middleware.ClientIPFromRemoteAddr
	}
	return middleware.ClientIPFromXFF(trustedProxies...)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing data")
	}
	return nil
}

func parseIDParam(r *http.Request, name string) (int64, error) {
	raw := chi.URLParam(r, name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}
