package auth

import (
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
)

// CookieName is the cookie that holds the session token.
const CookieName = "dockpilot_session"

const (
	loginLimit  = 10 // also for password changes
	loginWindow = time.Minute
)

// Handler serves the HTTP API of sessions.
type Handler struct {
	svc             *Service
	limiter         *rateLimiter // by client IP
	passwordLimiter *rateLimiter // by user
	logger          *slog.Logger
}

// NewHandler returns a Handler for svc.
func NewHandler(svc *Service, logger *slog.Logger) *Handler {
	return &Handler{
		svc:             svc,
		limiter:         newRateLimiter(loginLimit, loginWindow),
		passwordLimiter: newRateLimiter(loginLimit, loginWindow),
		logger:          logger,
	}
}

// PublicRoutes adds the routes that work without a session.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Post("/api/auth/login", h.login)
	r.Post("/api/auth/logout", h.logout)
}

// Routes adds the routes to r, which must require a session.
func (h *Handler) Routes(r chi.Router) {
	r.Get("/api/auth/me", h.me)
	r.Put("/api/auth/password", h.changePassword)
}

type userResponse struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"created_at"`
}

func toUserResponse(u *db.User) userResponse {
	return userResponse{
		ID:        u.ID,
		Username:  u.Username,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	if !allow(w, h.limiter, rateLimitKey(r), "too many login attempts, please try again later") {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	session, err := h.svc.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		httpx.Fail(h.logger, w, r, err, "internal server error")
		return
	}
	h.setCookie(w, session.Token, session.ExpiresAt, int(h.svc.cfg.SessionTTL.Seconds()))
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": toUserResponse(session.User)})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(CookieName); err == nil && cookie.Value != "" {
		h.svc.Logout(r.Context(), cookie.Value)
	}
	h.setCookie(w, "", time.Unix(0, 0).UTC(), -1)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) setCookie(w http.ResponseWriter, token string, expires time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.svc.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": toUserResponse(user)})
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	user, ok := userFromContext(r.Context())
	cookie, err := r.Cookie(CookieName)
	if !ok || err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	// Someone with a stolen session must not be able to guess the password.
	if !allow(w, h.passwordLimiter, strconv.FormatInt(user.ID, 10), "too many password attempts, please try again later") {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	if err := h.svc.ChangePassword(r.Context(), user, cookie.Value, req.CurrentPassword, req.NewPassword); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to change password")
		return
	}
	h.logger.Info("password changed", "username", user.Username)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// allow counts an attempt of key, answering the request itself when there were too many.
func allow(w http.ResponseWriter, limiter *rateLimiter, key, message string) bool {
	allowed, retryAfter := limiter.Allow(key)
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
		httpx.WriteError(w, http.StatusTooManyRequests, message)
	}
	return allowed
}

// rateLimitKey identifies the client for login throttling. IPv6 clients are grouped by /64
// because a single host can usually pick any address inside its own /64.
func rateLimitKey(r *http.Request) string {
	ip := middleware.GetClientIPAddr(r.Context())
	if !ip.IsValid() {
		// No usable client IP (e.g. a trusted proxy without X-Forwarded-For): throttle by TCP peer.
		return remoteHost(r)
	}
	if ip.Is6() {
		if prefix, err := ip.WithZone("").Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return ip.String()
}

func remoteHost(r *http.Request) string {
	addr := strings.TrimSpace(r.RemoteAddr)
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
		return host
	}
	return addr
}
