package api

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/amrylil/dockpilot/internal/httpx"
)

// onlyAtPublicURL sends requests for the address publicURL to public instead of the whole panel, so
// that the sign-in page and the API cannot be reached from the internet.
func onlyAtPublicURL(publicURL string, public http.Handler) func(http.Handler) http.Handler {
	u, err := url.Parse(publicURL)
	if publicURL == "" || err != nil {
		return func(next http.Handler) http.Handler { return next }
	}
	want := normalHost(u.Host)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// A proxy that replaces the Host header usually sends the original one here.
			hosts := append(strings.Split(strings.Join(r.Header.Values("X-Forwarded-Host"), ","), ","), r.Host)
			for _, host := range hosts {
				if normalHost(host) == want {
					public.ServeHTTP(w, r)
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// normalHost returns a host without its port, in the form that all spellings of it share.
func normalHost(host string) string {
	name := (&url.URL{Host: strings.TrimSpace(host)}).Hostname()
	return strings.TrimSuffix(strings.ToLower(name), ".")
}

func notPublic(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteError(w, http.StatusNotFound, "only webhooks and agents are served at this address")
}

// handleSettings returns what the web UI needs to know about the configuration.
func (s *Server) handleSettings(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"settings": map[string]string{"public_url": s.cfg.PublicURL}})
}
