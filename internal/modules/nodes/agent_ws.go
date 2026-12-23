package nodes

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gorilla/websocket"

	"github.com/amrylil/dockpilot/internal/httpx"
	"github.com/amrylil/dockpilot/internal/version"
)

var agentUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 * 1024,
	WriteBufferSize: 32 * 1024,
	CheckOrigin: func(*http.Request) bool {
		// Authentication relies on the Bearer agent token rather than browser cookies.
		return true
	},
}

// connectAgent checks the token and version of an agent, then serves it until it disconnects.
func (h *Handler) connectAgent(w http.ResponseWriter, r *http.Request) {
	hub := h.svc.hub
	if hub == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "agent hub is disabled")
		return
	}

	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if !strings.HasPrefix(header, "Bearer ") {
		httpx.WriteError(w, http.StatusUnauthorized, "missing bearer agent token")
		return
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if token == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "empty agent token")
		return
	}
	node, err := h.svc.Authenticate(r.Context(), token)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to authenticate agent")
		return
	}

	agentVersion := strings.TrimSpace(r.Header.Get("X-Dockpilot-Version"))
	if !version.CompatibleMajor(version.Version, agentVersion) {
		h.logger.Warn("rejected agent due to incompatible SemVer major version",
			"node_id", node.ID,
			"node_name", node.Name,
			"server_version", version.Version,
			"agent_version", agentVersion,
		)
		httpx.WriteError(w, http.StatusUpgradeRequired, fmt.Sprintf("incompatible agent version %q (server %q)", agentVersion, version.Version))
		return
	}

	conn, err := agentUpgrader.Upgrade(w, r, nil)
	if err != nil {
		h.logger.Warn("agent websocket upgrade failed", "node_id", node.ID, "error", err)
		return
	}
	hub.ServeSession(r.Context(), hub.Register(node.ID, node.Name, agentVersion, conn))
}
