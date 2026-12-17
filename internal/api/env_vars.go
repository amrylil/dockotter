package api

import (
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

func (s *Server) handleGetProjectEnv(w http.ResponseWriter, r *http.Request) {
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

	reveal := r.URL.Query().Get("reveal") == "true"

	records, err := db.ListEnvVars(r.Context(), s.db, projectID)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list env vars failed", "error", err, "project_id", projectID)
		}
		writeError(w, http.StatusInternalServerError, "failed to list environment variables")
		return
	}

	items := make([]envVarItem, 0, len(records))
	for _, rec := range records {
		plain, err := crypto.Decrypt(rec.ValueEnc, s.cfg.MasterKey)
		if err != nil {
			if s.logger != nil {
				s.logger.Error("decrypt env var failed", "error", err, "project_id", projectID, "key", rec.Key)
			}
			writeError(w, http.StatusInternalServerError, "failed to decrypt environment variables")
			return
		}

		val := plain
		if !reveal && rec.IsSecret {
			val = crypto.MaskSecret(plain)
		}

		items = append(items, envVarItem{
			Key:       rec.Key,
			Value:     val,
			IsSecret:  rec.IsSecret,
			UpdatedAt: rec.UpdatedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"env_vars": items,
	})
}

func (s *Server) handlePutProjectEnv(w http.ResponseWriter, r *http.Request) {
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

	var req putEnvVarsRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}

	seen := make(map[string]struct{}, len(req.EnvVars))
	toStore := make([]db.EnvVar, 0, len(req.EnvVars))
	for _, item := range req.EnvVars {
		key := strings.TrimSpace(item.Key)
		if !validEnvKey(key) {
			writeError(w, http.StatusBadRequest, "invalid environment variable key: "+item.Key)
			return
		}
		if _, dup := seen[key]; dup {
			writeError(w, http.StatusBadRequest, "duplicate environment variable key: "+key)
			return
		}
		seen[key] = struct{}{}

		encVal, err := crypto.Encrypt(item.Value, s.cfg.MasterKey)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to encrypt environment variable")
			return
		}

		toStore = append(toStore, db.EnvVar{
			ProjectID: projectID,
			Key:       key,
			ValueEnc:  encVal,
			IsSecret:  item.IsSecret,
		})
	}

	if err := db.ReplaceEnvVars(r.Context(), s.db, projectID, toStore); err != nil {
		if s.logger != nil {
			s.logger.Error("replace env vars failed", "error", err, "project_id", projectID)
		}
		writeError(w, http.StatusInternalServerError, "failed to save environment variables")
		return
	}

	saved, err := db.ListEnvVars(r.Context(), s.db, projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload environment variables")
		return
	}

	respItems := make([]envVarItem, 0, len(saved))
	for _, rec := range saved {
		plain, err := crypto.Decrypt(rec.ValueEnc, s.cfg.MasterKey)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to decrypt saved environment variables")
			return
		}
		val := plain
		if rec.IsSecret {
			val = crypto.MaskSecret(plain)
		}
		respItems = append(respItems, envVarItem{
			Key:       rec.Key,
			Value:     val,
			IsSecret:  rec.IsSecret,
			UpdatedAt: rec.UpdatedAt,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"count":    len(respItems),
		"env_vars": respItems,
	})
}
