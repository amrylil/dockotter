package nodes

import (
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/httpx"
)

// Handler serves the HTTP API of nodes and the WebSocket that agents connect to.
type Handler struct {
	svc    *Service
	logger *slog.Logger
}

// NewHandler returns a Handler for svc.
func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{svc: svc, logger: logger}
}

// Routes adds the routes to r, which must require a session.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/nodes", h.list)
	r.Post("/api/nodes", h.create)
	r.Post("/api/nodes/{id}/rotate-token", h.rotateToken)
	r.Put("/api/nodes/{id}/base-dir", h.moveBaseDir)
	r.Delete("/api/nodes/{id}", h.delete)
	r.Get("/api/nodes/{id}/metrics", h.metrics)

	r.Get("/api/host/metrics", h.hostMetrics)
	r.Get("/api/containers", h.containers)
}

// PublicRoutes adds the route of the agents, which checks their token itself.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Get("/ws/agent", h.connectAgent)
}

// Response is a node as the API shows it.
type Response struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	IsLocal      bool       `json:"is_local"`
	Status       string     `json:"status"`
	LastSeenAt   *time.Time `json:"last_seen_at,omitempty"`
	AgentVersion string     `json:"agent_version,omitempty"`
	BaseDir      string     `json:"base_dir"`
}

func (h *Handler) response(n Node) Response {
	return Response{
		ID:           n.ID,
		Name:         n.Name,
		IsLocal:      n.IsLocal,
		Status:       n.Status,
		LastSeenAt:   n.LastSeenAt,
		AgentVersion: n.AgentVersion,
		BaseDir:      n.AppsDir(h.svc.cfg.AllowedBaseDir),
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.svc.List(r.Context())
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list nodes")
		return
	}
	resp := make([]Response, 0, len(nodes))
	for _, n := range nodes {
		resp = append(resp, h.response(n))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"nodes": resp})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		BaseDir string `json:"base_dir"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	access, err := h.svc.Create(r.Context(), req.Name, req.BaseDir)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to create node")
		return
	}
	h.writeAccess(w, r, http.StatusCreated, access)
}

func (h *Handler) rotateToken(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "node")
	if !ok {
		return
	}
	access, err := h.svc.RotateToken(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to rotate agent token")
		return
	}
	h.writeAccess(w, r, http.StatusOK, access)
}

func (h *Handler) moveBaseDir(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "node")
	if !ok {
		return
	}
	var req struct {
		BaseDir string `json:"base_dir"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	access, err := h.svc.MoveBaseDir(r.Context(), id, req.BaseDir)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to change the folder of the node")
		return
	}
	h.writeAccess(w, r, http.StatusOK, access)
}

// writeAccess sends a node with its new agent token and the command that installs the agent.
func (h *Handler) writeAccess(w http.ResponseWriter, r *http.Request, status int, a *Access) {
	server := h.svc.cfg.PublicURL
	if server == "" {
		server = panelURL(r)
	}
	httpx.WriteJSON(w, status, map[string]any{
		"node":            h.response(a.Node),
		"agent_token":     a.Token,
		"install_command": installCommand(server, a.Node.AppsDir(h.svc.cfg.AllowedBaseDir), a.Node.Name, a.Token),
	})
}

// panelURL returns the address for the agent, based on how the client reached the panel. Agents
// refuse anything but https, except on the panel's own machine.
func panelURL(r *http.Request) string {
	host := r.Host
	if host == "" {
		host = "YOUR_PANEL_HOST"
	}
	name := (&url.URL{Host: host}).Hostname()
	if ip := net.ParseIP(name); strings.EqualFold(name, "localhost") || ip != nil && ip.IsLoopback() {
		return "http://" + host
	}
	return "https://" + host
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "node")
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to delete node")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	id, ok := httpx.ReadID(w, r, "node")
	if !ok {
		return
	}
	h.writeMetrics(w, r, id)
}

func (h *Handler) writeMetrics(w http.ResponseWriter, r *http.Request, id int64) {
	snapshot, err := h.svc.Metrics(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to collect host metrics")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snapshot)
}

// hostMetrics is metrics with the node in the query, which defaults to the panel's own server.
func (h *Handler) hostMetrics(w http.ResponseWriter, r *http.Request) {
	id, ok := h.queryNodeID(w, r)
	if !ok {
		return
	}
	if id > 1 {
		h.writeMetrics(w, r, id)
		return
	}
	snapshot, err := h.svc.PanelMetrics(r.Context())
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to collect host metrics")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, snapshot)
}

func (h *Handler) containers(w http.ResponseWriter, r *http.Request) {
	id, ok := h.queryNodeID(w, r)
	if !ok {
		return
	}
	containers, err := h.svc.Containers(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list containers")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"containers": containers})
}

// queryNodeID reads the optional node_id query parameter of a request that needs the executor,
// writing the error response itself when it fails.
func (h *Handler) queryNodeID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if err := h.svc.requireExecutor(); err != nil {
		httpx.Fail(h.logger, w, r, err, "executor unavailable")
		return 0, false
	}
	raw := strings.TrimSpace(r.URL.Query().Get("node_id"))
	if raw == "" {
		return 1, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid node_id")
		return 0, false
	}
	return id, true
}
