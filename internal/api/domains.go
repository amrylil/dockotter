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
	"github.com/amrylil/dockpilot/internal/httpx"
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

var hostnameTaken = httpx.On(db.ErrConflict, http.StatusConflict, "domain hostname already exists")

// loadDomain resolves the {id} parameter, writing the error response itself when it fails.
func (s *Server) loadDomain(w http.ResponseWriter, r *http.Request) (*db.Domain, bool) {
	id, ok := httpx.ReadID(w, r, "domain")
	if !ok {
		return nil, false
	}
	d, err := db.GetDomainByID(r.Context(), s.db, id)
	if err != nil {
		s.fail(w, r, err, "failed to load domain", httpx.NotFound("domain"))
		return nil, false
	}
	return d, true
}

func (s *Server) handleListDomainProviders(w http.ResponseWriter, r *http.Request) {
	list, err := s.domains.GetProvidersSummary(r.Context())
	if err != nil {
		s.fail(w, r, err, "failed to load domain providers")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"providers": list,
	})
}

func (s *Server) handleSaveDomainProvider(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	if !domains.ValidProvider(provider) {
		httpx.WriteError(w, http.StatusBadRequest, "provider must be one of: cloudflare, caddy, nginx")
		return
	}

	var input domains.SaveProviderInput
	if err := httpx.DecodeJSON(w, r, &input); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid provider configuration payload")
		return
	}

	summary, err := s.domains.SaveProvider(r.Context(), provider, input)
	if err != nil {
		if errors.Is(err, domains.ErrTunnelInUse) {
			httpx.WriteError(w, http.StatusConflict, err.Error())
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"provider": summary,
	})
}

func (s *Server) handleTestDomainProvider(w http.ResponseWriter, r *http.Request) {
	provider := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "provider")))
	if !domains.ValidProvider(provider) {
		httpx.WriteError(w, http.StatusBadRequest, "provider must be one of: cloudflare, caddy, nginx")
		return
	}

	msg, err := s.domains.TestProvider(r.Context(), provider)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{
			"ok":      false,
			"message": err.Error(),
		})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": msg,
	})
}

func (s *Server) handleListDomains(w http.ResponseWriter, r *http.Request) {
	var projectID *int64
	if raw := strings.TrimSpace(r.URL.Query().Get("project_id")); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid project_id")
			return
		}
		projectID = &parsed
	}

	list, err := db.ListDomains(r.Context(), s.db, projectID)
	if err != nil {
		s.fail(w, r, err, "failed to list domains")
		return
	}

	resp := make([]domainResponse, 0, len(list))
	for _, d := range list {
		resp = append(resp, toDomainResponse(d))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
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
	if !httpx.ReadJSON(w, r, &req) {
		return
	}

	model, errMsg := s.validateDomainPayload(r, &req)
	if errMsg != "" {
		httpx.WriteError(w, http.StatusBadRequest, errMsg)
		return
	}

	created, err := db.CreateDomain(r.Context(), s.db, model)
	if err != nil {
		s.fail(w, r, err, "failed to create domain", hostnameTaken)
		return
	}

	synced, syncErr := s.domains.ApplyDomain(r.Context(), created)
	payload := map[string]any{
		"domain": toDomainResponse(synced),
	}
	if syncErr != nil {
		payload["sync_error"] = syncErr.Error()
	}
	httpx.WriteJSON(w, http.StatusCreated, payload)
}

func (s *Server) handleUpdateDomain(w http.ResponseWriter, r *http.Request) {
	existing, ok := s.loadDomain(w, r)
	if !ok {
		return
	}

	var req domainPayload
	if !httpx.ReadJSON(w, r, &req) {
		return
	}

	model, errMsg := s.validateDomainPayload(r, &req)
	if errMsg != "" {
		httpx.WriteError(w, http.StatusBadRequest, errMsg)
		return
	}
	model.ID = existing.ID

	updated, err := db.UpdateDomain(r.Context(), s.db, model)
	if err != nil {
		s.fail(w, r, err, "failed to update domain", hostnameTaken)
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
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func (s *Server) handleSyncDomain(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadDomain(w, r)
	if !ok {
		return
	}

	synced, syncErr := s.domains.ApplyDomain(r.Context(), d)
	payload := map[string]any{
		"domain": toDomainResponse(synced),
	}
	if syncErr != nil {
		payload["sync_error"] = syncErr.Error()
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func (s *Server) handlePreviewDomain(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadDomain(w, r)
	if !ok {
		return
	}

	preview, err := s.domains.PreviewDomain(r.Context(), d)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, preview)
}

func (s *Server) handleDeleteDomain(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadDomain(w, r)
	if !ok {
		return
	}

	force := strings.EqualFold(r.URL.Query().Get("force"), "true") || r.URL.Query().Get("force") == "1"
	if rmErr := s.domains.RemoveDomain(r.Context(), d); rmErr != nil && !force {
		s.logger.Warn("remove external domain rule failed", "domain_id", d.ID, "hostname", d.Hostname, "error", rmErr)
		httpx.WriteError(w, http.StatusBadGateway, "failed to remove domain from "+d.Provider+": "+rmErr.Error()+" (retry with ?force=true to remove locally)")
		return
	}

	if err := db.DeleteDomain(r.Context(), s.db, d.ID); err != nil {
		s.fail(w, r, err, "failed to delete domain", httpx.NotFound("domain"))
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
