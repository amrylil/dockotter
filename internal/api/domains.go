package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/domains"
)

type domainResponse struct {
	ID               int64     `json:"id"`
	ProjectID        *int64    `json:"project_id"`
	ProjectName      string    `json:"project_name,omitempty"`
	TargetID         int64     `json:"target_id"` // 0 is the panel's own tunnel or proxy
	TargetName       string    `json:"target_name,omitempty"`
	TargetLabel      string    `json:"target_label"`
	Hostname         string    `json:"hostname"`
	Provider         string    `json:"provider"`
	TargetURL        string    `json:"target_url"`
	TLSMode          string    `json:"tls_mode"`
	WebSocketEnabled bool      `json:"websocket_enabled"`
	SSEEnabled       bool      `json:"sse_enabled"`
	Status           string    `json:"status"`
	LastError        string    `json:"last_error,omitempty"`
	ProviderRecordID string    `json:"provider_record_id,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type domainPayload struct {
	ProjectID        *int64 `json:"project_id"`
	TargetID         int64  `json:"target_id"`
	Hostname         string `json:"hostname"`
	Provider         string `json:"provider"`
	TargetURL        string `json:"target_url"`
	TLSMode          string `json:"tls_mode"`
	WebSocketEnabled *bool  `json:"websocket_enabled"`
	SSEEnabled       *bool  `json:"sse_enabled"`
}

func toDomainResponse(d *db.Domain) domainResponse {
	label := "DockPilot Panel"
	if d.ProjectID != nil && *d.ProjectID > 0 {
		if d.ProjectName != "" {
			label = d.ProjectName
		} else {
			label = "Project #" + strconv.FormatInt(*d.ProjectID, 10)
		}
	}
	return domainResponse{
		ID:               d.ID,
		ProjectID:        d.ProjectID,
		ProjectName:      d.ProjectName,
		TargetID:         d.TargetID,
		TargetName:       d.TargetName,
		TargetLabel:      label,
		Hostname:         d.Hostname,
		Provider:         d.Provider,
		TargetURL:        d.TargetURL,
		TLSMode:          d.TLSMode,
		WebSocketEnabled: d.WebSocketEnabled,
		SSEEnabled:       d.SSEEnabled,
		Status:           d.Status,
		LastError:        d.LastError,
		ProviderRecordID: d.ProviderRecordID,
		CreatedAt:        d.CreatedAt,
		UpdatedAt:        d.UpdatedAt,
	}
}

func (s *Server) handleListDomainProviders(w http.ResponseWriter, r *http.Request) {
	list, err := s.domains.GetProvidersSummary(r.Context())
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list domain providers failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to load domain providers")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"providers": list,
	})
}

func (s *Server) handleSaveDomainProvider(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	if !domains.ValidProvider(provider) {
		writeError(w, http.StatusBadRequest, "provider must be one of: cloudflare, caddy, nginx")
		return
	}

	var input domains.SaveProviderInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid provider configuration payload")
		return
	}

	summary, err := s.domains.SaveProvider(r.Context(), provider, input)
	if err != nil {
		if errors.Is(err, domains.ErrUnsupportedProvider) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, domains.ErrTunnelInUse) {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"provider": summary,
	})
}

func (s *Server) handleTestDomainProvider(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	if !domains.ValidProvider(provider) {
		writeError(w, http.StatusBadRequest, "provider must be one of: cloudflare, caddy, nginx")
		return
	}

	msg, err := s.domains.TestProvider(r.Context(), provider)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"ok":      false,
			"message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": msg,
	})
}

func (s *Server) handleListDomains(w http.ResponseWriter, r *http.Request) {
	var projectID *int64
	if raw := strings.TrimSpace(r.URL.Query().Get("project_id")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid project_id")
			return
		}
		projectID = &parsed
	}

	list, err := db.ListDomains(r.Context(), s.db, projectID)
	if err != nil {
		if s.logger != nil {
			s.logger.Error("list domains failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to list domains")
		return
	}

	resp := make([]domainResponse, 0, len(list))
	for _, d := range list {
		resp = append(resp, toDomainResponse(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"domains": resp,
	})
}

func (s *Server) validateDomainPayload(r *http.Request, req *domainPayload) (*db.Domain, string) {
	hostname, err := domains.NormalizeAndValidateHostname(req.Hostname)
	if err != nil {
		return nil, err.Error()
	}

	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if !domains.ValidProvider(provider) {
		return nil, "provider must be one of: cloudflare, caddy, nginx"
	}

	targetURL, err := domains.ValidateTargetURL(req.TargetURL)
	if err != nil {
		return nil, err.Error()
	}

	tlsMode := strings.ToLower(strings.TrimSpace(req.TLSMode))
	if tlsMode == "" {
		tlsMode = domains.TLSModeAuto
	}
	if !domains.ValidTLSMode(tlsMode) {
		return nil, "tls_mode must be one of: auto, off, custom"
	}

	var projID *int64
	if req.ProjectID != nil && *req.ProjectID > 0 {
		if _, err := db.GetProjectByID(r.Context(), s.db, *req.ProjectID); err != nil {
			if errors.Is(err, db.ErrNotFound) {
				return nil, "selected project does not exist"
			}
			return nil, "failed to verify selected project"
		}
		idVal := *req.ProjectID
		projID = &idVal
	}

	if req.TargetID > 0 {
		if provider != domains.ProviderCloudflare {
			return nil, "target_id is only supported with the cloudflare provider"
		}
		target, err := db.GetTargetByID(r.Context(), s.db, req.TargetID)
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			return nil, "failed to verify selected target"
		}
		if err != nil || projID == nil || target.ProjectID != *projID {
			return nil, "selected target does not belong to the project"
		}
	}

	wsEnabled := true
	if req.WebSocketEnabled != nil {
		wsEnabled = *req.WebSocketEnabled
	}
	sseEnabled := true
	if req.SSEEnabled != nil {
		sseEnabled = *req.SSEEnabled
	}

	return &db.Domain{
		ProjectID:        projID,
		TargetID:         max(req.TargetID, 0),
		Hostname:         hostname,
		Provider:         provider,
		TargetURL:        targetURL,
		TLSMode:          tlsMode,
		WebSocketEnabled: wsEnabled,
		SSEEnabled:       sseEnabled,
	}, ""
}

func (s *Server) handleCreateDomain(w http.ResponseWriter, r *http.Request) {
	var req domainPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}

	model, errMsg := s.validateDomainPayload(r, &req)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}

	created, err := db.CreateDomain(r.Context(), s.db, model)
	if err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeError(w, http.StatusConflict, "domain hostname already exists")
			return
		}
		if s.logger != nil {
			s.logger.Error("create domain failed", "error", err)
		}
		writeError(w, http.StatusInternalServerError, "failed to create domain")
		return
	}

	synced, syncErr := s.domains.ApplyDomain(r.Context(), created)
	payload := map[string]any{
		"domain": toDomainResponse(synced),
	}
	if syncErr != nil {
		payload["sync_error"] = syncErr.Error()
	}
	writeJSON(w, http.StatusCreated, payload)
}

func (s *Server) handleUpdateDomain(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid domain id")
		return
	}

	existing, err := db.GetDomainByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "domain not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load domain")
		return
	}

	var req domainPayload
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}

	model, errMsg := s.validateDomainPayload(r, &req)
	if errMsg != "" {
		writeError(w, http.StatusBadRequest, errMsg)
		return
	}
	model.ID = existing.ID

	updated, err := db.UpdateDomain(r.Context(), s.db, model)
	if err != nil {
		if errors.Is(err, db.ErrConflict) {
			writeError(w, http.StatusConflict, "domain hostname already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update domain")
		return
	}

	// Clean up stale rule/vhost if hostname or provider changed.
	if existing.Hostname != updated.Hostname || existing.Provider != updated.Provider {
		_ = s.domains.RemoveDomain(r.Context(), existing)
		updated.ProviderRecordID, updated.AppliedTunnelID, updated.AppliedZoneID = "", "", ""
	}

	synced, syncErr := s.domains.ApplyDomain(r.Context(), updated)
	payload := map[string]any{
		"domain": toDomainResponse(synced),
	}
	if syncErr != nil {
		payload["sync_error"] = syncErr.Error()
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleSyncDomain(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid domain id")
		return
	}

	d, err := db.GetDomainByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "domain not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load domain")
		return
	}

	synced, syncErr := s.domains.ApplyDomain(r.Context(), d)
	payload := map[string]any{
		"domain": toDomainResponse(synced),
	}
	if syncErr != nil {
		payload["sync_error"] = syncErr.Error()
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handlePreviewDomain(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid domain id")
		return
	}

	d, err := db.GetDomainByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "domain not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load domain")
		return
	}

	preview, err := s.domains.PreviewDomain(r.Context(), d)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleDeleteDomain(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid domain id")
		return
	}

	d, err := db.GetDomainByID(r.Context(), s.db, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "domain not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load domain")
		return
	}

	force := strings.EqualFold(r.URL.Query().Get("force"), "true") || r.URL.Query().Get("force") == "1"
	if rmErr := s.domains.RemoveDomain(r.Context(), d); rmErr != nil && !force {
		if s.logger != nil {
			s.logger.Warn("remove external domain rule failed", "domain_id", d.ID, "hostname", d.Hostname, "error", rmErr)
		}
		writeError(w, http.StatusBadGateway, "failed to remove domain from "+d.Provider+": "+rmErr.Error()+" (retry with ?force=true to remove locally)")
		return
	}

	if err := db.DeleteDomain(r.Context(), s.db, id); err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "domain not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete domain")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
