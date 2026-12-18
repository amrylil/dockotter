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

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/executor"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// Server wires HTTP routes, middleware, and dependencies for the control panel API.
type Server struct {
	router       chi.Router
	db           *sql.DB
	cfg          *config.Config
	exec         executor.Executor
	logger       *slog.Logger
	loginLimiter *ipRateLimiter
}

// NewServer constructs a configured HTTP router with security headers, auth, and API endpoints.
func NewServer(database *sql.DB, cfg *config.Config, exec executor.Executor, logger *slog.Logger) *Server {
	s := &Server{
		router:       chi.NewRouter(),
		db:           database,
		cfg:          cfg,
		exec:         exec,
		logger:       logger,
		loginLimiter: newIPRateLimiter(10, time.Minute),
	}

	s.router.Use(middleware.RequestID)
	s.router.Use(middleware.RealIP)
	s.router.Use(middleware.Logger)
	s.router.Use(middleware.Recoverer)
	s.router.Use(securityHeaders)

	// Public routes
	s.router.Get("/api/health", s.handleHealth)
	s.router.Post("/api/auth/login", s.handleLogin)
	s.router.Post("/api/auth/logout", s.handleLogout)

	// Authenticated routes
	s.router.Group(func(r chi.Router) {
		r.Use(s.requireAuth)

		r.Get("/api/auth/me", s.handleMe)
		r.Get("/api/host/metrics", s.handleHostMetrics)

		r.Get("/api/projects", s.handleListProjects)
		r.Post("/api/projects", s.handleCreateProject)
		r.Get("/api/projects/{id}", s.handleGetProject)
		r.Put("/api/projects/{id}", s.handleUpdateProject)
		r.Delete("/api/projects/{id}", s.handleDeleteProject)

		r.Post("/api/projects/{id}/actions/{action}", s.handleProjectAction)

		r.Get("/api/projects/{id}/env", s.handleGetProjectEnv)
		r.Put("/api/projects/{id}/env", s.handlePutProjectEnv)
	})

	return s
}

// Router returns the underlying http.Handler.
func (s *Server) Router() http.Handler {
	return s.router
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
