package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

// A new route must either require a session or be added here on purpose.
func TestOnlyKnownRoutesArePublic(t *testing.T) {
	public := map[string]bool{
		"GET /api/health":                         true,
		"POST /api/auth/login":                    true,
		"POST /api/auth/logout":                   true,
		"POST /api/webhooks/github/{slug}":        true,
		"POST /api/webhooks/gitlab/{slug}":        true,
		"POST /api/webhooks/github/{slug}/status": true,
		"POST /api/webhooks/gitlab/{slug}/status": true,
		"GET /ws/agent":                           true,
	}
	env := setupTestEnv(t)
	params := strings.NewReplacer("{id}", "1", "{provider}", "nginx", "{action}", "start", "{uploadId}", "x", "{index}", "0", "{containerId}", "x")

	private := 0
	err := chi.Walk(env.srv.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if public[method+" "+route] {
			delete(public, method+" "+route)
			return nil
		}
		private++
		rec := httptest.NewRecorder()
		env.srv.Router().ServeHTTP(rec, httptest.NewRequest(method, params.Replace(route), nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: status %d", method, route, rec.Code)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if private == 0 || len(public) > 0 {
		t.Fatalf("checked %d private routes; public routes not found: %v", private, public)
	}
}
