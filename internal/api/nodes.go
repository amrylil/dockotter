package api

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/agent"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/version"
)

type nodeResponse struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	IsLocal      bool       `json:"is_local"`
	Status       string     `json:"status"`
	LastSeenAt   *time.Time `json:"last_seen_at,omitempty"`
	AgentVersion string     `json:"agent_version,omitempty"`
}

type createNodeRequest struct {
	Name string `json:"name"`
}

var agentWSUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 * 1024,
	WriteBufferSize: 32 * 1024,
	CheckOrigin: func(r *http.Request) bool {
		// Authentication relies on the Bearer agent token rather than browser cookies.
		return true
	},
}

func (s *Server) toNodeResponse(n *db.Node) nodeResponse {
	resp := nodeResponse{
		ID:         n.ID,
		Name:       n.Name,
		IsLocal:    n.IsLocal,
		Status:     n.Status,
		LastSeenAt: n.LastSeenAt,
	}

	if n.IsLocal || n.ID == 1 {
		now := time.Now().UTC()
		resp.Status = "online"
		resp.AgentVersion = version.Version
		if resp.LastSeenAt == nil {
			resp.LastSeenAt = &now
		}
		return resp
	}

	if s.hub != nil {
		rt := s.hub.RuntimeInfo(n.ID)
		if rt.Online {
			resp.Status = "online"
			resp.AgentVersion = rt.AgentVersion
			if !rt.LastSeenAt.IsZero() {
				seen := rt.LastSeenAt
				resp.LastSeenAt = &seen
			}
		} else if resp.Status == "online" {
			resp.Status = "offline"
		}
	}
	return resp
}

const agentImage = "ulilamry/dockotter"

// releaseVersionPattern matches published tags such as v2.3.0 and v2.3.0-rc1, but not `git describe` output.
var releaseVersionPattern = regexp.MustCompile(`^v\d+\.\d+\.\d+(-(alpha|beta|rc)[.\d]*)?$`)

// agentImageRef returns the published image matching this panel; unreleased builds use latest.
func agentImageRef(panelVersion string) string {
	if releaseVersionPattern.MatchString(panelVersion) {
		return agentImage + ":" + panelVersion
	}
	return agentImage + ":latest"
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// buildAgentInstallHint returns the docker run command that starts an agent on a worker.
// baseDir is mounted at the same path because Compose bind mounts resolve on the worker host.
func buildAgentInstallHint(r *http.Request, baseDir, name, token string) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	if host == "" {
		host = "YOUR_PANEL_HOST:8080"
	}
	return fmt.Sprintf(
		"docker run -d --name dockpilot-agent --restart unless-stopped -v /var/run/docker.sock:/var/run/docker.sock -v %s %s agent --server=%s --token=%s --name=%s",
		shellQuote(baseDir+":"+baseDir), agentImageRef(version.Version), shellQuote(scheme+"://"+host), token, shellQuote(name),
	)
}

func (s *Server) handleListNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := db.ListNodes(r.Context(), s.db)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list nodes failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list nodes")
		return
	}

	resp := make([]nodeResponse, 0, len(nodes))
	for _, n := range nodes {
		resp = append(resp, s.toNodeResponse(n))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"nodes": resp,
	})
}

func (s *Server) handleCreateNode(w http.ResponseWriter, r *http.Request) {
	var req createNodeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "node name is required")
		return
	}
	if len(name) > 64 {
		writeError(w, http.StatusBadRequest, "node name must be 64 characters or fewer")
		return
	}

	rawToken, err := generateRandomHex(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate agent token")
		return
	}
	tokenHash := hashToken(rawToken)

	node, err := db.CreateNode(r.Context(), s.db, name, tokenHash)
	if err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeError(w, http.StatusConflict, "node with the same name already exists")
			return
		}
		if s.logger != nil {
			s.logger.Error("create node failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to create node")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"node":            s.toNodeResponse(node),
		"agent_token":     rawToken,
		"install_command": buildAgentInstallHint(r, s.cfg.AllowedBaseDir, node.Name, rawToken),
	})
}

func (s *Server) handleRotateNodeToken(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid node id")
		return
	}

	rawToken, err := generateRandomHex(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate agent token")
		return
	}
	tokenHash := hashToken(rawToken)

	if err := db.RotateNodeTokenHash(r.Context(), s.db, id, tokenHash); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "node not found")
			return
		}
		if errors.Is(err, db.ErrLocalNodeProtected) {
			writeError(w, http.StatusBadRequest, "local node does not use an agent token")
			return
		}
		if s.logger != nil {
			s.logger.Error("rotate node token failed", "node_id", id, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to rotate agent token")
		return
	}

	if s.hub != nil {
		s.hub.Disconnect(id)
	}

	node, err := db.GetNodeByID(r.Context(), s.db, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload node")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"node":            s.toNodeResponse(node),
		"agent_token":     rawToken,
		"install_command": buildAgentInstallHint(r, s.cfg.AllowedBaseDir, node.Name, rawToken),
	})
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid node id")
		return
	}

	if err := db.DeleteNode(r.Context(), s.db, id); err != nil {
		switch {
		case errors.Is(err, db.ErrNotFound):
			writeError(w, http.StatusNotFound, "node not found")
		case errors.Is(err, db.ErrLocalNodeProtected):
			writeError(w, http.StatusBadRequest, "local node cannot be deleted")
		case errors.Is(err, db.ErrNodeInUse):
			writeError(w, http.StatusConflict, "node still has assigned projects or targets; reassign or delete them first")
		default:
			if s.logger != nil {
				s.logger.Error("delete node failed", "node_id", id, "error", err)
			}
			writeError(w, http.StatusInternalServerError, "failed to delete node")
		}
		return
	}

	if s.hub != nil {
		s.hub.Disconnect(id)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (s *Server) handleNodeMetrics(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid node id")
		return
	}
	s.respondNodeMetrics(w, r, id)
}

func (s *Server) respondNodeMetrics(w http.ResponseWriter, r *http.Request, nodeID int64) {
	if s.exec == nil {
		writeError(w, http.StatusServiceUnavailable, "metrics collector unavailable")
		return
	}

	node, err := db.GetNodeByID(r.Context(), s.db, nodeID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "node not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to lookup node")
		return
	}

	if !node.IsLocal && node.ID > 1 {
		if s.hub == nil || !s.hub.IsOnline(node.ID) {
			writeError(w, http.StatusServiceUnavailable, "remote node agent is offline")
			return
		}
	}

	snap, err := s.execForNode(node.ID).HostMetrics(r.Context())
	if err != nil {
		if errors.Is(err, agent.ErrAgentOffline) {
			writeError(w, http.StatusServiceUnavailable, "remote node agent is offline")
			return
		}
		if s.logger != nil {
			s.logger.Error("collect host metrics failed", "node_id", node.ID, "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to collect host metrics")
		return
	}

	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleAgentWS(w http.ResponseWriter, r *http.Request) {
	if s.hub == nil {
		writeError(w, http.StatusServiceUnavailable, "agent hub is disabled")
		return
	}

	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(authHeader, "Bearer ") {
		writeError(w, http.StatusUnauthorized, "missing bearer agent token")
		return
	}
	rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	if rawToken == "" {
		writeError(w, http.StatusUnauthorized, "empty agent token")
		return
	}

	node, err := db.GetNodeByTokenHash(r.Context(), s.db, hashToken(rawToken))
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "invalid agent token")
			return
		}
		if s.logger != nil {
			s.logger.Error("authenticate agent failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to authenticate agent")
		return
	}

	agentVer := strings.TrimSpace(r.Header.Get("X-Dockpilot-Version"))
	if !version.CompatibleMajor(version.Version, agentVer) {
		if s.logger != nil {
			s.logger.Warn("rejected agent due to incompatible SemVer major version",
				"node_id", node.ID,
				"node_name", node.Name,
				"server_version", version.Version,
				"agent_version", agentVer,
			)
		}
		writeError(w, http.StatusUpgradeRequired, fmt.Sprintf("incompatible agent version %q (server %q)", agentVer, version.Version))
		return
	}

	conn, err := agentWSUpgrader.Upgrade(w, r, nil)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("agent websocket upgrade failed", "node_id", node.ID, "error", err)
		}
		return
	}

	sess := s.hub.Register(node.ID, node.Name, agentVer, conn)
	s.hub.ServeSession(r.Context(), sess)
}

func parseOptionalNodeID(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("node_id"))
	if raw == "" {
		return 1, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid node_id")
	}
	return id, nil
}
