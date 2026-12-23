package domains

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/domains"
	"github.com/amrylil/dockpilot/internal/httpx"
)

// Handler serves the HTTP API of domains.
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
	r.Get("/api/domains/providers", h.listProviders)
	r.Put("/api/domains/providers/{provider}", h.saveProvider)
	r.Post("/api/domains/providers/{provider}/test", h.testProvider)

	r.Get("/api/domains", h.list)
	r.Post("/api/domains", h.create)
	r.Put("/api/domains/{id}", h.update)
	r.Post("/api/domains/{id}/sync", h.sync)
	r.Get("/api/domains/{id}/preview", h.preview)
	r.Delete("/api/domains/{id}", h.delete)
}

// Response is a domain as the API shows it.
type Response struct {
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

func toResponse(d *db.Domain) Response {
	label := "DockPilot Panel"
	if d.ProjectID != nil && *d.ProjectID > 0 {
		label = d.ProjectName
		if label == "" {
			label = "Project #" + strconv.FormatInt(*d.ProjectID, 10)
		}
	}
	return Response{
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

func (h *Handler) listProviders(w http.ResponseWriter, r *http.Request) {
	providers, err := h.svc.Providers(r.Context())
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load domain providers")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

func (h *Handler) saveProvider(w http.ResponseWriter, r *http.Request) {
	provider, ok := h.readProvider(w, r)
	if !ok {
		return
	}
	var in domains.SaveProviderInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid provider configuration payload")
		return
	}
	summary, err := h.svc.SaveProvider(r.Context(), provider, in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to save domain provider")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"provider": summary})
}

func (h *Handler) testProvider(w http.ResponseWriter, r *http.Request) {
	provider, ok := h.readProvider(w, r)
	if !ok {
		return
	}
	message, err := h.svc.TestProvider(r.Context(), provider)
	if err != nil {
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "message": err.Error()})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true, "message": message})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	var projectID *int64
	if raw := strings.TrimSpace(r.URL.Query().Get("project_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid project_id")
			return
		}
		projectID = &id
	}
	found, err := h.svc.List(r.Context(), projectID)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to list domains")
		return
	}
	resp := make([]Response, 0, len(found))
	for _, d := range found {
		resp = append(resp, toResponse(d))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"domains": resp})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in Input
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	synced, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to create domain")
		return
	}
	writeSynced(w, http.StatusCreated, synced)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	existing, ok := h.load(w, r)
	if !ok {
		return
	}
	var in Input
	if !httpx.ReadJSON(w, r, &in) {
		return
	}
	synced, err := h.svc.Update(r.Context(), existing, in)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to update domain")
		return
	}
	writeSynced(w, http.StatusOK, synced)
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	d, ok := h.load(w, r)
	if !ok {
		return
	}
	writeSynced(w, http.StatusOK, h.svc.Sync(r.Context(), d))
}

// writeSynced reports a failed sync next to the domain, because the domain itself was saved.
func writeSynced(w http.ResponseWriter, status int, s *Synced) {
	payload := map[string]any{"domain": toResponse(s.Domain)}
	if s.SyncErr != nil {
		payload["sync_error"] = s.SyncErr.Error()
	}
	httpx.WriteJSON(w, status, payload)
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	d, ok := h.load(w, r)
	if !ok {
		return
	}
	preview, err := h.svc.Preview(r.Context(), d)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to preview domain")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, preview)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	d, ok := h.load(w, r)
	if !ok {
		return
	}
	force := r.URL.Query().Get("force")
	if err := h.svc.Delete(r.Context(), d, strings.EqualFold(force, "true") || force == "1"); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to delete domain")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// readProvider reads the {provider} parameter, writing the error response itself when it fails.
func (h *Handler) readProvider(w http.ResponseWriter, r *http.Request) (string, bool) {
	provider, err := cleanProvider(chi.URLParam(r, "provider"))
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to read provider")
		return "", false
	}
	return provider, true
}

// load returns the domain of the {id} parameter, writing the error response itself when it fails.
func (h *Handler) load(w http.ResponseWriter, r *http.Request) (*db.Domain, bool) {
	id, ok := httpx.ReadID(w, r, "domain")
	if !ok {
		return nil, false
	}
	d, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to load domain")
		return nil, false
	}
	return d, true
}
