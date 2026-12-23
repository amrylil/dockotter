package api

import (
	"context"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
)

const sessionCookieName = "dockpilot_session"

type contextKey string

const userContextKey contextKey = "auth_user"

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookieName)
		if err != nil || cookie.Value == "" {
			httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
			return
		}

		tokenHash := crypto.HashToken(cookie.Value)
		user, err := db.GetUserBySessionTokenHash(r.Context(), s.db, tokenHash, time.Now().UTC())
		if err != nil {
			s.fail(w, r, err, "internal server error",
				httpx.On(db.ErrNotFound, http.StatusUnauthorized, "invalid or expired session"))
			return
		}

		ctx := context.WithValue(r.Context(), userContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func userFromContext(ctx context.Context) (*db.User, bool) {
	u, ok := ctx.Value(userContextKey).(*db.User)
	return u, ok && u != nil
}

// clientIPMiddleware resolves the client IP from X-Forwarded-For only when the TCP peer is a trusted proxy.
// Any other peer is identified by its own address, so forwarding headers it sends are ignored.
func clientIPMiddleware(trustedProxies []string) func(http.Handler) http.Handler {
	if len(trustedProxies) == 0 {
		return middleware.ClientIPFromRemoteAddr
	}
	return middleware.ClientIPFromXFF(trustedProxies...)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}
