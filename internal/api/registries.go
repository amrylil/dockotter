package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/docker"
)

const registryTestTimeout = 45 * time.Second

type registryPayload struct {
	Name string `json:"name"`
	Host string `json:"host"`
	// An empty user removes that login; an empty token keeps the stored one.
	PushUser  string `json:"push_user"`
	PushToken string `json:"push_token"`
	PullUser  string `json:"pull_user"`
	PullToken string `json:"pull_token"`
}

type registryResponse struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Host         string    `json:"host"`
	PushUser     string    `json:"push_user"`
	HasPushToken bool      `json:"has_push_token"`
	PullUser     string    `json:"pull_user"`
	HasPullToken bool      `json:"has_pull_token"`
	ProjectCount int       `json:"project_count"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type registryTestRequest struct {
	NodeID int64 `json:"node_id"`
}

type registryTestResult struct {
	Login string `json:"login"` // "push" or "pull"
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func toRegistryResponse(r *db.Registry) registryResponse {
	return registryResponse{
		ID:           r.ID,
		Name:         r.Name,
		Host:         r.Host,
		PushUser:     r.PushUser,
		HasPushToken: r.PushTokenEnc != "",
		PullUser:     r.PullUser,
		HasPullToken: r.PullTokenEnc != "",
		ProjectCount: r.ProjectCount,
		CreatedAt:    r.CreatedAt,
		UpdatedAt:    r.UpdatedAt,
	}
}

func (s *Server) writeRegistryError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "registry not found")
	case errors.Is(err, db.ErrConflict):
		writeError(w, http.StatusConflict, "registry with the same name already exists")
	case errors.Is(err, db.ErrRegistryInUse):
		writeError(w, http.StatusConflict, "registry is still used by projects; choose another registry for them first")
	default:
		if s.logger != nil {
			s.logger.Error(fallback, "error", err)
		}
		writeError(w, http.StatusInternalServerError, fallback)
	}
}

// loadRegistry resolves the {id} parameter, writing the error response itself when it fails.
func (s *Server) loadRegistry(w http.ResponseWriter, r *http.Request) (*db.Registry, bool) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid registry id")
		return nil, false
	}
	reg, err := db.GetRegistryByID(r.Context(), s.db, id)
	if err != nil {
		s.writeRegistryError(w, err, "failed to load registry")
		return nil, false
	}
	return reg, true
}

func (s *Server) handleListRegistries(w http.ResponseWriter, r *http.Request) {
	registries, err := db.ListRegistries(r.Context(), s.db)
	if err != nil {
		s.writeRegistryError(w, err, "failed to list registries")
		return
	}
	resp := make([]registryResponse, 0, len(registries))
	for i := range registries {
		resp = append(resp, toRegistryResponse(&registries[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"registries": resp})
}

func (s *Server) handleCreateRegistry(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.readRegistryPayload(w, r, db.Registry{})
	if !ok {
		return
	}
	created, err := db.CreateRegistry(r.Context(), s.db, reg)
	if err != nil {
		s.writeRegistryError(w, err, "failed to create registry")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"registry": toRegistryResponse(created)})
}

func (s *Server) handleUpdateRegistry(w http.ResponseWriter, r *http.Request) {
	existing, ok := s.loadRegistry(w, r)
	if !ok {
		return
	}
	reg, ok := s.readRegistryPayload(w, r, *existing)
	if !ok {
		return
	}
	if reg.Host != existing.Host && existing.ProjectCount > 0 {
		writeError(w, http.StatusConflict, "host cannot be changed while projects use this registry; add a new registry instead")
		return
	}
	updated, err := db.UpdateRegistry(r.Context(), s.db, reg)
	if err != nil {
		s.writeRegistryError(w, err, "failed to update registry")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"registry": toRegistryResponse(updated)})
}

func (s *Server) handleDeleteRegistry(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid registry id")
		return
	}
	if err := db.DeleteRegistry(r.Context(), s.db, id); err != nil {
		s.writeRegistryError(w, err, "failed to delete registry")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// handleTestRegistry tries the stored logins. The pull login runs on the requested node;
// the push login only ever runs on the panel.
func (s *Server) handleTestRegistry(w http.ResponseWriter, r *http.Request) {
	reg, ok := s.loadRegistry(w, r)
	if !ok {
		return
	}
	var req registryTestRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}
	if req.NodeID <= 0 {
		req.NodeID = 1
	}
	if _, err := db.GetNodeByID(r.Context(), s.db, req.NodeID); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "selected node does not exist")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to verify node")
		return
	}
	if s.exec == nil {
		writeError(w, http.StatusServiceUnavailable, "docker is unavailable")
		return
	}
	if req.NodeID > 1 && reg.PullTokenEnc == "" {
		writeError(w, http.StatusBadRequest, "registry has no pull login to test on a worker")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), registryTestTimeout)
	defer cancel()

	results := make([]registryTestResult, 0, 2)
	try := func(login string, nodeID int64, user, tokenEnc string) {
		result := registryTestResult{Login: login}
		token, err := crypto.Decrypt(tokenEnc, s.cfg.MasterKey)
		if err == nil {
			err = s.execForNode(nodeID).RegistryLogin(ctx, docker.RegistryAuth{Host: reg.Host, Username: user, Password: token})
		}
		if err != nil {
			result.Error = err.Error()
		}
		result.OK = err == nil
		results = append(results, result)
	}
	if req.NodeID == 1 && reg.PushTokenEnc != "" {
		try("push", 1, reg.PushUser, reg.PushTokenEnc)
	}
	if reg.PullTokenEnc != "" {
		try("pull", req.NodeID, reg.PullUser, reg.PullTokenEnc)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// readRegistryPayload validates the request body on top of base, encrypting new tokens.
// It writes the error response itself and reports whether the caller may continue.
func (s *Server) readRegistryPayload(w http.ResponseWriter, r *http.Request, base db.Registry) (*db.Registry, bool) {
	fail := func(status int, msg string) (*db.Registry, bool) {
		writeError(w, status, msg)
		return nil, false
	}
	var req registryPayload
	if err := decodeJSON(w, r, &req); err != nil {
		return fail(http.StatusBadRequest, "invalid request payload")
	}

	reg := base
	reg.Name = strings.TrimSpace(req.Name)
	if reg.Name == "" {
		return fail(http.StatusBadRequest, "name is required")
	}
	host, err := docker.NormalizeRegistryHost(req.Host)
	if err != nil {
		return fail(http.StatusBadRequest, err.Error())
	}
	if base.Host != "" && host != base.Host {
		// Never offer stored tokens to a different host.
		reg.PushTokenEnc, reg.PullTokenEnc = "", ""
	}
	reg.Host = host

	for _, login := range []struct {
		label, user, token string
		dstUser, dstToken  *string
	}{
		{"push", req.PushUser, req.PushToken, &reg.PushUser, &reg.PushTokenEnc},
		{"pull", req.PullUser, req.PullToken, &reg.PullUser, &reg.PullTokenEnc},
	} {
		*login.dstUser = strings.TrimSpace(login.user)
		token := strings.TrimSpace(login.token)
		switch {
		case *login.dstUser == "" && token != "":
			return fail(http.StatusBadRequest, login.label+"_user is required with "+login.label+"_token")
		case *login.dstUser == "":
			*login.dstToken = ""
		case token != "":
			enc, err := crypto.Encrypt(token, s.cfg.MasterKey)
			if err != nil {
				return fail(http.StatusInternalServerError, "failed to encrypt registry token")
			}
			*login.dstToken = enc
		case *login.dstToken == "":
			return fail(http.StatusBadRequest, login.label+"_token is required")
		}
	}
	if reg.PushUser == "" && reg.PullUser == "" {
		return fail(http.StatusBadRequest, "a push or pull login is required")
	}
	return &reg, true
}

// checkProjectRegistry verifies the registry chosen for a project and that its image lives there.
// On failure it returns the HTTP status and message to send.
func (s *Server) checkProjectRegistry(ctx context.Context, p *db.Project) (int, string) {
	if p.RegistryID <= 0 {
		return 0, ""
	}
	reg, err := db.GetRegistryByID(ctx, s.db, p.RegistryID)
	if errors.Is(err, db.ErrNotFound) {
		return http.StatusBadRequest, "selected registry does not exist"
	}
	if err != nil {
		return http.StatusInternalServerError, "failed to verify registry"
	}
	if p.DeployMode == "build" && p.ImageRef == "" {
		return http.StatusBadRequest, "image_ref is required to push builds to the selected registry"
	}
	// In upload mode image_ref names a local image.
	if p.DeployMode != "upload" && p.ImageRef != "" && docker.ImageHost(p.ImageRef) != reg.Host {
		return http.StatusBadRequest, "image_ref must point to the selected registry (" + reg.Host + ")"
	}
	return 0, ""
}
