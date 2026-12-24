package auth

import (
	"errors"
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
	r.Get("/api/auth/2fa", h.twoFactor)
	r.Post("/api/auth/2fa/setup", h.setupTwoFactor)
	r.Post("/api/auth/2fa/enable", h.enableTwoFactor)
	r.Post("/api/auth/2fa/disable", h.disableTwoFactor)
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
		Code     string `json:"code"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	session, err := h.svc.Login(r.Context(), req.Username, req.Password, req.Code)
	if errors.Is(err, errCodeRequired) {
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]any{"error": err.Error(), "two_factor_required": true})
		return
	}
	if err != nil {
		h.fail(w, r, err, "internal server error")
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
	user, token, ok := currentSession(w, r)
	if !ok || !h.allowPassword(w, user) {
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	if err := h.svc.ChangePassword(r.Context(), user, token, req.CurrentPassword, req.NewPassword); err != nil {
		httpx.Fail(h.logger, w, r, err, "failed to change password")
		return
	}
	h.logger.Info("password changed", "username", user.Username)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) twoFactor(w http.ResponseWriter, r *http.Request) {
	user, _, ok := currentSession(w, r)
	if !ok {
		return
	}
	status, err := h.svc.TwoFactor(r.Context(), user)
	if err != nil {
		h.fail(w, r, err, "failed to load two-factor authentication")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"two_factor": status})
}

func (h *Handler) setupTwoFactor(w http.ResponseWriter, r *http.Request) {
	user, _, ok := currentSession(w, r)
	if !ok || !h.allowPassword(w, user) {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	setup, err := h.svc.SetupTwoFactor(r.Context(), user, req.Password, r.Host)
	if err != nil {
		h.fail(w, r, err, "failed to set up two-factor authentication")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"setup": setup})
}

func (h *Handler) enableTwoFactor(w http.ResponseWriter, r *http.Request) {
	user, token, ok := currentSession(w, r)
	if !ok {
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	codes, err := h.svc.EnableTwoFactor(r.Context(), user, token, req.Code)
	if err != nil {
		h.fail(w, r, err, "failed to turn on two-factor authentication")
		return
	}
	h.logger.Info("two-factor authentication enabled", "username", user.Username)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (h *Handler) disableTwoFactor(w http.ResponseWriter, r *http.Request) {
	user, _, ok := currentSession(w, r)
	if !ok || !h.allowPassword(w, user) {
		return
	}
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if !httpx.ReadJSON(w, r, &req) {
		return
	}
	if err := h.svc.DisableTwoFactor(r.Context(), user, req.Password, req.Code); err != nil {
		h.fail(w, r, err, "failed to turn off two-factor authentication")
		return
	}
	h.logger.Info("two-factor authentication disabled", "username", user.Username)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// currentSession returns the user and token of a request that passed RequireSession.
func currentSession(w http.ResponseWriter, r *http.Request) (*db.User, string, bool) {
	user, ok := userFromContext(r.Context())
	cookie, err := r.Cookie(CookieName)
	if !ok || err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return nil, "", false
	}
	return user, cookie.Value, true
}

// ConfirmPassword checks the password of the signed-in user before something sensitive, answering the
// request itself if it is wrong.
func (h *Handler) ConfirmPassword(w http.ResponseWriter, r *http.Request, password string) bool {
	user, _, ok := currentSession(w, r)
	if !ok || !h.allowPassword(w, user) {
		return false
	}
	if err := checkPassword(user, password); err != nil {
		h.fail(w, r, err, "failed to check password")
		return false
	}
	return true
}

// allowPassword limits how often a session can try a password, so that a stolen one cannot be used
// to guess it.
func (h *Handler) allowPassword(w http.ResponseWriter, user *db.User) bool {
	return allow(w, h.passwordLimiter, strconv.FormatInt(user.ID, 10), "too many password attempts, please try again later")
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error, fallback string) {
	var tooMany tooManyCodesError
	if errors.As(err, &tooMany) {
		tooManyRequests(w, tooMany.retryAfter, tooMany.Error())
		return
	}
	httpx.Fail(h.logger, w, r, err, fallback)
}

func tooManyRequests(w http.ResponseWriter, retryAfter time.Duration, message string) {
	w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
	httpx.WriteError(w, http.StatusTooManyRequests, message)
}

// allow counts an attempt of key, answering the request itself when there were too many.
func allow(w http.ResponseWriter, limiter *rateLimiter, key, message string) bool {
	allowed, retryAfter := limiter.Allow(key)
	if !allowed {
		tooManyRequests(w, retryAfter, message)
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
