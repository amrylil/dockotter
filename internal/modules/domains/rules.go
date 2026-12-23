package domains

import (
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/domains"
)

// Input holds the settings of a domain as a client sends them.
type Input struct {
	ProjectID        *int64 `json:"project_id"` // omitted or 0 for the panel itself
	TargetID         int64  `json:"target_id"`
	Hostname         string `json:"hostname"`
	Provider         string `json:"provider"`
	TargetURL        string `json:"target_url"`
	TLSMode          string `json:"tls_mode"`
	WebSocketEnabled *bool  `json:"websocket_enabled"` // omitted is on
	SSEEnabled       *bool  `json:"sse_enabled"`       // omitted is on
}

// cleanProvider returns the name of a supported provider.
func cleanProvider(name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if !domains.ValidProvider(name) {
		return "", apperr.Invalid("provider must be one of: cloudflare, caddy, nginx")
	}
	return name, nil
}

// build validates in and returns the domain it describes. Whether its project and target exist is
// not checked here.
func build(in Input) (*db.Domain, error) {
	hostname, err := domains.NormalizeAndValidateHostname(in.Hostname)
	if err != nil {
		return nil, apperr.Invalid(err.Error())
	}
	provider, err := cleanProvider(in.Provider)
	if err != nil {
		return nil, err
	}
	targetURL, err := domains.ValidateTargetURL(in.TargetURL)
	if err != nil {
		return nil, apperr.Invalid(err.Error())
	}
	tlsMode := strings.ToLower(strings.TrimSpace(in.TLSMode))
	if tlsMode == "" {
		tlsMode = domains.TLSModeAuto
	}
	if !domains.ValidTLSMode(tlsMode) {
		return nil, apperr.Invalid("tls_mode must be one of: auto, off, custom")
	}

	d := &db.Domain{
		TargetID:         max(in.TargetID, 0),
		Hostname:         hostname,
		Provider:         provider,
		TargetURL:        targetURL,
		TLSMode:          tlsMode,
		WebSocketEnabled: in.WebSocketEnabled == nil || *in.WebSocketEnabled,
		SSEEnabled:       in.SSEEnabled == nil || *in.SSEEnabled,
	}
	if in.ProjectID != nil && *in.ProjectID > 0 {
		d.ProjectID = in.ProjectID
	}
	return d, nil
}
