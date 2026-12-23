package api

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/domains"
)

var (
	tunnelIDPattern = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	zoneIDPattern   = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

type targetPayload struct {
	Name        string `json:"name"`
	NodeID      int64  `json:"node_id"`
	Branch      string `json:"branch"`
	WorkDir     string `json:"work_dir"`
	ComposeFile string `json:"compose_file"`
	ComposeName string `json:"compose_name"`
	MigrateMode string `json:"migrate_mode"`
	// Omitted keeps the current value; empty uses the panel's own.
	TunnelID *string `json:"tunnel_id"`
	ZoneID   *string `json:"zone_id"`
}

type targetResponse struct {
	ID          int64     `json:"id"`
	ProjectID   int64     `json:"project_id"`
	Name        string    `json:"name"`
	NodeID      int64     `json:"node_id"`
	Branch      string    `json:"branch"`
	WorkDir     string    `json:"work_dir"`
	ComposeFile string    `json:"compose_file"`
	ComposeName string    `json:"compose_name"`
	MigrateMode string    `json:"migrate_mode"`
	TunnelID    string    `json:"tunnel_id"`
	ZoneID      string    `json:"zone_id"`
	IsPrimary   bool      `json:"is_primary"`
	EnvCount    int       `json:"env_count"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toTargetResponse(t *db.Target) targetResponse {
	return targetResponse{
		ID:          t.ID,
		ProjectID:   t.ProjectID,
		Name:        t.Name,
		NodeID:      t.NodeID,
		Branch:      t.Branch,
		WorkDir:     t.WorkDir,
		ComposeFile: t.ComposeFile,
		ComposeName: t.ComposeName,
		MigrateMode: t.MigrateMode,
		TunnelID:    t.TunnelID,
		ZoneID:      t.ZoneID,
		IsPrimary:   t.IsPrimary,
		EnvCount:    t.EnvCount,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}

// loadTarget resolves the {id} parameter, writing the error response itself when it fails.
func (s *Server) loadTarget(w http.ResponseWriter, r *http.Request) (*db.Target, bool) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid target id")
		return nil, false
	}
	target, err := db.GetTargetByID(r.Context(), s.db, id)
	if err != nil {
		s.writeTargetError(w, err, "failed to load target")
		return nil, false
	}
	return target, true
}

func (s *Server) writeTargetError(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, db.ErrNotFound):
		writeError(w, http.StatusNotFound, "target not found")
	case errors.Is(err, db.ErrConflict):
		writeError(w, http.StatusConflict, "target with the same name already exists in this project")
	case errors.Is(err, db.ErrComposeNameInUse), errors.Is(err, db.ErrWorkDirInUse), errors.Is(err, db.ErrPrimaryTargetProtected), errors.Is(err, db.ErrTargetHasDomains):
		writeError(w, http.StatusConflict, err.Error())
	default:
		if s.logger != nil {
			s.logger.Error(fallback, "error", err)
		}
		writeError(w, http.StatusInternalServerError, fallback)
	}
}

func (s *Server) handleListTargets(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	exists, err := db.ProjectExists(r.Context(), s.db, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify project")
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "project not found")
		return
	}
	targets, err := db.ListTargets(r.Context(), s.db, projectID)
	if err != nil {
		s.writeTargetError(w, err, "failed to list targets")
		return
	}
	resp := make([]targetResponse, 0, len(targets))
	for i := range targets {
		resp = append(resp, toTargetResponse(&targets[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"targets": resp})
}

func (s *Server) handleCreateTarget(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}
	project, err := db.GetProjectByID(r.Context(), s.db, projectID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load project")
		return
	}

	var req targetPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}
	// Omitted fields start from the project's settings.
	target, status, errMsg := s.applyTargetPayload(r.Context(), &req, db.Target{
		ProjectID:   project.ID,
		NodeID:      project.NodeID,
		Branch:      defaultStr(project.GitBranch, "main"),
		WorkDir:     project.WorkDir,
		ComposeFile: project.ComposeFile,
		ComposeName: project.Slug,
		MigrateMode: db.MigrateOff,
	})
	if errMsg != "" {
		writeError(w, status, errMsg)
		return
	}

	created, err := db.CreateTarget(r.Context(), s.db, target)
	if err != nil {
		s.writeTargetError(w, err, "failed to create target")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"target": toTargetResponse(created)})
}

func (s *Server) handleUpdateTarget(w http.ResponseWriter, r *http.Request) {
	existing, ok := s.loadTarget(w, r)
	if !ok {
		return
	}
	var req targetPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}
	target, status, errMsg := s.applyTargetPayload(r.Context(), &req, *existing)
	if errMsg != "" {
		writeError(w, status, errMsg)
		return
	}
	if existing.IsPrimary {
		allowed := *existing
		allowed.Name, allowed.MigrateMode = target.Name, target.MigrateMode
		allowed.TunnelID, allowed.ZoneID = target.TunnelID, target.ZoneID
		if *target != allowed {
			writeError(w, http.StatusBadRequest, "primary target follows the project settings; only its name, migrate_mode, tunnel_id, and zone_id can be changed here")
			return
		}
	}

	updated, err := db.UpdateTarget(r.Context(), s.db, target)
	if err != nil {
		s.writeTargetError(w, err, "failed to update target")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"target": toTargetResponse(updated)})
}

func (s *Server) handleDeleteTarget(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid target id")
		return
	}
	if err := db.DeleteTarget(r.Context(), s.db, id); err != nil {
		s.writeTargetError(w, err, "failed to delete target")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// applyTargetPayload validates req on top of base; omitted fields keep the value from base.
// On failure it returns the HTTP status and message to send.
func (s *Server) applyTargetPayload(ctx context.Context, req *targetPayload, base db.Target) (*db.Target, int, string) {
	t := base
	t.Name = defaultStr(strings.TrimSpace(req.Name), base.Name)
	if t.Name == "" {
		return nil, http.StatusBadRequest, "name is required"
	}

	if req.NodeID > 0 {
		t.NodeID = req.NodeID
	}
	if t.NodeID != base.NodeID {
		if _, err := db.GetNodeByID(ctx, s.db, t.NodeID); err != nil {
			if errors.Is(err, db.ErrNotFound) {
				return nil, http.StatusBadRequest, "selected node does not exist"
			}
			return nil, http.StatusInternalServerError, "failed to verify node"
		}
	}

	t.Branch = defaultStr(strings.TrimSpace(req.Branch), base.Branch)
	if strings.HasPrefix(t.Branch, "-") || strings.ContainsAny(t.Branch, " \t\r\n") {
		return nil, http.StatusBadRequest, "invalid branch name"
	}

	if strings.TrimSpace(req.WorkDir) != "" {
		workDir, err := validateAllowedPath(s.cfg.AllowedBaseDir, req.WorkDir)
		if err != nil {
			return nil, http.StatusBadRequest, "invalid work_dir: " + err.Error()
		}
		t.WorkDir = workDir
	}

	composeFile, err := validateComposeFile(defaultStr(strings.TrimSpace(req.ComposeFile), base.ComposeFile))
	if err != nil {
		return nil, http.StatusBadRequest, err.Error()
	}
	t.ComposeFile = composeFile

	t.ComposeName = defaultStr(strings.TrimSpace(req.ComposeName), base.ComposeName)
	if !validSlug(t.ComposeName) {
		return nil, http.StatusBadRequest, "compose_name must match ^[a-z0-9][a-z0-9-]{0,62}$"
	}

	t.MigrateMode = defaultStr(strings.TrimSpace(req.MigrateMode), base.MigrateMode)
	switch t.MigrateMode {
	case db.MigrateOff, db.MigrateManual, db.MigrateAuto:
	default:
		return nil, http.StatusBadRequest, "migrate_mode must be one of: off, manual, auto"
	}

	if t.NodeID != base.NodeID {
		t.TunnelID = "" // it runs on the previous server
	}
	if req.TunnelID != nil {
		t.TunnelID = strings.ToLower(strings.TrimSpace(*req.TunnelID))
	}
	if t.TunnelID != "" && !tunnelIDPattern.MatchString(t.TunnelID) {
		return nil, http.StatusBadRequest, "tunnel_id must be a UUID, such as 6ff42ae2-765d-4adf-8112-31c55c1551ef"
	}
	if req.ZoneID != nil {
		t.ZoneID = strings.ToLower(strings.TrimSpace(*req.ZoneID))
	}
	if t.ZoneID != "" && !zoneIDPattern.MatchString(t.ZoneID) {
		return nil, http.StatusBadRequest, "zone_id must have 32 hexadecimal characters"
	}
	if t.TunnelID != base.TunnelID || t.NodeID != base.NodeID {
		if err := s.domains.CheckTunnel(ctx, &t); errors.Is(err, domains.ErrTunnelInUse) {
			return nil, http.StatusConflict, err.Error()
		} else if err != nil {
			return nil, http.StatusInternalServerError, "failed to verify tunnel"
		}
	}
	return &t, 0, ""
}

// handleTestTargetTunnel reports a failed check in the body, because the request itself worked.
func (s *Server) handleTestTargetTunnel(w http.ResponseWriter, r *http.Request) {
	target, ok := s.loadTarget(w, r)
	if !ok {
		return
	}
	message, err := s.domains.TestTargetTunnel(r.Context(), target.ID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": message})
}

func defaultStr(val, fallback string) string {
	if val == "" {
		return fallback
	}
	return val
}
