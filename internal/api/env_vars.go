package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
)

type envVarItem struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	IsSecret  bool      `json:"is_secret"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

type putEnvVarsRequest struct {
	EnvVars []envVarItem `json:"env_vars"`
}

// envItems decrypts stored variables for a response, masking secrets unless reveal is set.
func (s *Server) envItems(records []db.EnvVar, reveal bool) ([]envVarItem, error) {
	items := make([]envVarItem, 0, len(records))
	for _, rec := range records {
		val, err := crypto.Decrypt(rec.ValueEnc, s.cfg.MasterKey)
		if err != nil {
			return nil, fmt.Errorf("decrypt %q: %w", rec.Key, err)
		}
		if !reveal && rec.IsSecret {
			val = crypto.MaskSecret(val)
		}
		items = append(items, envVarItem{Key: rec.Key, Value: val, IsSecret: rec.IsSecret, UpdatedAt: rec.UpdatedAt})
	}
	return items, nil
}

// readEnvPayload validates and encrypts the variables in the request body.
// It writes the error response itself and reports whether the caller may continue.
func (s *Server) readEnvPayload(w http.ResponseWriter, r *http.Request) ([]db.EnvVar, bool) {
	var req putEnvVarsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return nil, false
	}

	seen := make(map[string]struct{}, len(req.EnvVars))
	records := make([]db.EnvVar, 0, len(req.EnvVars))
	for _, item := range req.EnvVars {
		key := strings.TrimSpace(item.Key)
		if !validEnvKey(key) {
			writeError(w, http.StatusBadRequest, "invalid environment variable key: "+item.Key)
			return nil, false
		}
		if _, dup := seen[key]; dup {
			writeError(w, http.StatusBadRequest, "duplicate environment variable key: "+key)
			return nil, false
		}
		seen[key] = struct{}{}

		encVal, err := crypto.Encrypt(item.Value, s.cfg.MasterKey)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to encrypt environment variable")
			return nil, false
		}
		records = append(records, db.EnvVar{Key: key, ValueEnc: encVal, IsSecret: item.IsSecret})
	}
	return records, true
}

// envOwner is what a set of variables belongs to: a project (shared) or one target (overrides).
type envOwner struct {
	kind    string
	id      int64
	list    func(context.Context, *sql.DB, int64) ([]db.EnvVar, error)
	replace func(context.Context, *sql.DB, int64, []db.EnvVar) error
}

func (s *Server) projectEnvOwner(w http.ResponseWriter, r *http.Request) (envOwner, bool) {
	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return envOwner{}, false
	}
	exists, err := db.ProjectExists(r.Context(), s.db, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to verify project")
		return envOwner{}, false
	}
	if !exists {
		writeError(w, http.StatusNotFound, "project not found")
		return envOwner{}, false
	}
	return envOwner{"project", projectID, db.ListEnvVars, db.ReplaceEnvVars}, true
}

func (s *Server) targetEnvOwner(w http.ResponseWriter, r *http.Request) (envOwner, bool) {
	target, ok := s.loadTarget(w, r)
	if !ok {
		return envOwner{}, false
	}
	return envOwner{"target", target.ID, db.ListTargetEnvVars, db.ReplaceTargetEnvVars}, true
}

func (s *Server) handleGetProjectEnv(w http.ResponseWriter, r *http.Request) {
	if owner, ok := s.projectEnvOwner(w, r); ok {
		s.getEnv(w, r, owner)
	}
}

func (s *Server) handlePutProjectEnv(w http.ResponseWriter, r *http.Request) {
	if owner, ok := s.projectEnvOwner(w, r); ok {
		s.putEnv(w, r, owner)
	}
}

func (s *Server) handleGetTargetEnv(w http.ResponseWriter, r *http.Request) {
	if owner, ok := s.targetEnvOwner(w, r); ok {
		s.getEnv(w, r, owner)
	}
}

func (s *Server) handlePutTargetEnv(w http.ResponseWriter, r *http.Request) {
	if owner, ok := s.targetEnvOwner(w, r); ok {
		s.putEnv(w, r, owner)
	}
}

func (s *Server) getEnv(w http.ResponseWriter, r *http.Request, owner envOwner) {
	records, err := owner.list(r.Context(), s.db, owner.id)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list env vars failed", "error", err, "owner", owner.kind, "id", owner.id)
		}
		writeError(w, http.StatusInternalServerError, "failed to list environment variables")
		return
	}
	items, err := s.envItems(records, r.URL.Query().Get("reveal") == "true")
	if err != nil {
		if s.logger != nil {
			s.logger.Error("read env vars failed", "error", err, "owner", owner.kind, "id", owner.id)
		}
		writeError(w, http.StatusInternalServerError, "failed to decrypt environment variables")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"env_vars": items})
}

func (s *Server) putEnv(w http.ResponseWriter, r *http.Request, owner envOwner) {
	records, ok := s.readEnvPayload(w, r)
	if !ok {
		return
	}
	if err := owner.replace(r.Context(), s.db, owner.id, records); err != nil {
		if s.logger != nil {
			s.logger.Error("replace env vars failed", "error", err, "owner", owner.kind, "id", owner.id)
		}
		writeError(w, http.StatusInternalServerError, "failed to save environment variables")
		return
	}

	saved, err := owner.list(r.Context(), s.db, owner.id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload environment variables")
		return
	}
	items, err := s.envItems(saved, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decrypt saved environment variables")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":    len(items),
		"env_vars": items,
	})
}
