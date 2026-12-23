package auth

import (
	"context"
	"net/http"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
)

type contextKey struct{}

// RequireSession refuses requests without a valid session.
func (h *Handler) RequireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(CookieName)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		user, err := h.svc.User(r.Context(), cookie.Value)
		if err != nil {
			httpx.Fail(h.logger, w, r, err, "internal server error")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, user)))
	})
}

func userFromContext(ctx context.Context) (*db.User, bool) {
	u, ok := ctx.Value(contextKey{}).(*db.User)
	return u, ok && u != nil
}
