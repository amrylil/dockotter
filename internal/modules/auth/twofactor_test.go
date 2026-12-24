package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/db"
)

// The SHA-1 vectors of RFC 6238, appendix B, cut to 6 digits.
func TestTOTPMatchesRFC6238(t *testing.T) {
	key := []byte("12345678901234567890")
	for seconds, want := range map[int64]string{
		59: "287082", 1111111109: "081804", 1111111111: "050471",
		1234567890: "005924", 2000000000: "279037", 20000000000: "353130",
	} {
		if got := totpCode(key, seconds/totpPeriod); got != want {
			t.Errorf("code at %d = %s, want %s", seconds, got, want)
		}
	}

	secret := base32NoPad.EncodeToString(key)
	now := time.Unix(1234567890, 0)
	for offset, want := range map[int64]bool{-2: false, -1: true, 0: true, 1: true, 2: false} {
		step := now.Unix()/totpPeriod + offset
		got, ok, err := matchTOTP(secret, totpCode(key, step), now)
		if err != nil || ok != want || (ok && got != step) {
			t.Errorf("code %d steps away: %d, %v, %v", offset, got, ok, err)
		}
	}
}

const testPassword = "the-first-password"

type twoFactorEnv struct {
	t      *testing.T
	db     *sql.DB
	svc    *Service
	router http.Handler
	clock  time.Time
}

func newTwoFactorEnv(t *testing.T) *twoFactorEnv {
	t.Helper()
	database, err := db.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.Migrate(context.Background(), database); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := db.Seed(context.Background(), database, "admin", testPassword, logger); err != nil {
		t.Fatal(err)
	}
	e := &twoFactorEnv{t: t, db: database, clock: time.Unix(1_800_000_000, 0)}
	e.svc = NewService(database, &config.Config{MasterKey: bytes.Repeat([]byte{7}, 32), SessionTTL: time.Hour})
	e.svc.now = func() time.Time { return e.clock }
	h := NewHandler(e.svc, logger)
	h.limiter = newRateLimiter(1000, time.Minute)
	h.passwordLimiter = newRateLimiter(1000, time.Minute)
	r := chi.NewRouter()
	h.PublicRoutes(r)
	r.Group(func(r chi.Router) {
		r.Use(h.RequireSession)
		h.Routes(r)
	})
	e.router = r
	return e
}

func (e *twoFactorEnv) do(method, path string, body map[string]string, cookie *http.Cookie) (int, map[string]any, *http.Cookie) {
	e.t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	var data map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &data)
	var set *http.Cookie
	if cookies := rec.Result().Cookies(); len(cookies) > 0 {
		set = cookies[0]
	}
	return rec.Code, data, set
}

func (e *twoFactorEnv) login(password, code string) (int, map[string]any, *http.Cookie) {
	e.t.Helper()
	return e.do(http.MethodPost, "/api/auth/login", map[string]string{"username": "admin", "password": password, "code": code}, nil)
}

// code returns the code that the app shows now, after moving on to an unused one.
func (e *twoFactorEnv) code(secret string) string {
	e.t.Helper()
	e.clock = e.clock.Add(totpPeriod * time.Second)
	key, err := base32NoPad.DecodeString(secret)
	if err != nil {
		e.t.Fatal(err)
	}
	return totpCode(key, e.clock.Unix()/totpPeriod)
}

// enable turns on two-factor sign-in and returns the secret and recovery codes.
func (e *twoFactorEnv) enable(cookie *http.Cookie) (string, []string) {
	e.t.Helper()
	status, data, _ := e.do(http.MethodPost, "/api/auth/2fa/setup", map[string]string{"password": testPassword}, cookie)
	if status != http.StatusOK {
		e.t.Fatalf("setup: %d %v", status, data)
	}
	secret := data["setup"].(map[string]any)["secret"].(string)
	status, data, _ = e.do(http.MethodPost, "/api/auth/2fa/enable", map[string]string{"code": e.code(secret)}, cookie)
	if status != http.StatusOK {
		e.t.Fatalf("enable: %d %v", status, data)
	}
	var codes []string
	for _, c := range data["recovery_codes"].([]any) {
		codes = append(codes, c.(string))
	}
	return secret, codes
}

func TestTwoFactorSetup(t *testing.T) {
	e := newTwoFactorEnv(t)
	_, _, cookie := e.login(testPassword, "")
	_, _, other := e.login(testPassword, "")

	for _, path := range []string{"setup", "enable", "disable"} {
		if status, _, _ := e.do(http.MethodPost, "/api/auth/2fa/"+path, nil, nil); status != http.StatusUnauthorized {
			t.Errorf("%s without a session: %d", path, status)
		}
	}
	if status, _, _ := e.do(http.MethodPost, "/api/auth/2fa/enable", map[string]string{"code": "123456"}, cookie); status != http.StatusConflict {
		t.Errorf("enable before setup: %d", status)
	}
	if status, _, _ := e.do(http.MethodPost, "/api/auth/2fa/setup", map[string]string{"password": "wrong"}, cookie); status != http.StatusBadRequest {
		t.Errorf("setup with a wrong password: %d", status)
	}

	status, data, _ := e.do(http.MethodPost, "/api/auth/2fa/setup", map[string]string{"password": testPassword}, cookie)
	if status != http.StatusOK {
		t.Fatalf("setup: %d %v", status, data)
	}
	setup := data["setup"].(map[string]any)
	uri, err := url.Parse(setup["uri"].(string))
	if err != nil || uri.Scheme != "otpauth" || uri.Host != "totp" || uri.Path != "/Dockotter:admin@example.com" ||
		uri.Query().Get("secret") != setup["secret"] || uri.Query().Get("issuer") != "Dockotter" {
		t.Errorf("uri = %v, %v", uri, err)
	}
	var stored string
	if err := e.db.QueryRow(`SELECT totp_secret_enc FROM users`).Scan(&stored); err != nil || stored == "" || strings.Contains(stored, setup["secret"].(string)) {
		t.Errorf("secret must be stored encrypted, got %q, %v", stored, err)
	}

	// An unfinished setup changes nothing about signing in.
	if status, _, _ := e.login(testPassword, ""); status != http.StatusOK {
		t.Errorf("login during setup: %d", status)
	}
	if status, _, _ := e.do(http.MethodPost, "/api/auth/2fa/enable", map[string]string{"code": "000000"}, cookie); status != http.StatusBadRequest {
		t.Errorf("enable with a wrong code: %d", status)
	}

	_, codes := e.enable(cookie)
	if len(codes) != recoveryCodes {
		t.Fatalf("got %d recovery codes", len(codes))
	}
	if status, _, _ := e.do(http.MethodGet, "/api/auth/me", nil, cookie); status != http.StatusOK {
		t.Errorf("the current session must stay: %d", status)
	}
	if status, _, _ := e.do(http.MethodGet, "/api/auth/me", nil, other); status != http.StatusUnauthorized {
		t.Errorf("other sessions must end: %d", status)
	}
	if status, _, _ := e.do(http.MethodPost, "/api/auth/2fa/setup", map[string]string{"password": testPassword}, cookie); status != http.StatusConflict {
		t.Errorf("setup while enabled must not replace the secret: %d", status)
	}
}

func TestTwoFactorLogin(t *testing.T) {
	e := newTwoFactorEnv(t)
	_, _, cookie := e.login(testPassword, "")
	secret, recovery := e.enable(cookie)

	status, data, set := e.login(testPassword, "")
	if status != http.StatusUnauthorized || data["two_factor_required"] != true || set != nil {
		t.Errorf("login without a code: %d %v %v", status, data, set)
	}
	// Whether an account uses a code is only told to those who know the password.
	if status, data, _ := e.login("wrong", ""); status != http.StatusUnauthorized || data["two_factor_required"] != nil {
		t.Errorf("login with a wrong password: %d %v", status, data)
	}
	if status, _, _ := e.login(testPassword, "000000"); status != http.StatusUnauthorized {
		t.Errorf("login with a wrong code: %d", status)
	}

	code := e.code(secret)
	if status, data, _ := e.login("wrong", code); status != http.StatusUnauthorized || data["error"] != "invalid username or password" {
		t.Errorf("a code must not replace the password: %d %v", status, data)
	}
	if status, _, _ := e.login(testPassword, code[:3]+" "+code[3:]); status != http.StatusOK {
		t.Errorf("login with a code: %d", status)
	}
	if status, _, _ := e.login(testPassword, code); status != http.StatusUnauthorized {
		t.Errorf("a code must work only once: %d", status)
	}

	if status, _, _ := e.login(testPassword, strings.ToLower(recovery[0])); status != http.StatusOK {
		t.Errorf("login with a recovery code: %d", status)
	}
	if status, _, _ := e.login(testPassword, recovery[0]); status != http.StatusUnauthorized {
		t.Errorf("a recovery code must work only once: %d", status)
	}
	_, data, _ = e.do(http.MethodGet, "/api/auth/2fa", nil, cookie)
	if got := data["two_factor"].(map[string]any); got["enabled"] != true || got["recovery_codes_left"] != float64(recoveryCodes-1) {
		t.Errorf("status = %v", got)
	}
}

func TestTwoFactorCodesAreRateLimited(t *testing.T) {
	e := newTwoFactorEnv(t)
	_, _, cookie := e.login(testPassword, "")
	secret, _ := e.enable(cookie) // one attempt
	for i := 2; i <= codeLimit; i++ {
		if status, _, _ := e.login(testPassword, "000000"); status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, status)
		}
	}
	if status, _, _ := e.login(testPassword, e.code(secret)); status != http.StatusTooManyRequests {
		t.Errorf("a right code after too many attempts: %d", status)
	}
}

func TestDisableTwoFactor(t *testing.T) {
	e := newTwoFactorEnv(t)
	_, _, cookie := e.login(testPassword, "")
	secret, _ := e.enable(cookie)
	disable := func(password, code string) int {
		status, _, _ := e.do(http.MethodPost, "/api/auth/2fa/disable", map[string]string{"password": password, "code": code}, cookie)
		return status
	}
	if status := disable("wrong", e.code(secret)); status != http.StatusBadRequest {
		t.Errorf("disable with a wrong password: %d", status)
	}
	if status := disable(testPassword, ""); status != http.StatusBadRequest {
		t.Errorf("disable without a code: %d", status)
	}
	if status := disable(testPassword, e.code(secret)); status != http.StatusOK {
		t.Errorf("disable: %d", status)
	}
	if status, _, _ := e.login(testPassword, ""); status != http.StatusOK {
		t.Errorf("login after disabling: %d", status)
	}
	var secrets, codes int
	_ = e.db.QueryRow(`SELECT COUNT(*) FROM users WHERE totp_secret_enc <> ''`).Scan(&secrets)
	_ = e.db.QueryRow(`SELECT COUNT(*) FROM recovery_codes`).Scan(&codes)
	if secrets != 0 || codes != 0 {
		t.Errorf("left behind: %d secrets, %d recovery codes", secrets, codes)
	}
}

func TestResetPasswordWithTwoFactor(t *testing.T) {
	e := newTwoFactorEnv(t)
	_, _, cookie := e.login(testPassword, "")
	e.enable(cookie)

	res, err := ResetPassword(context.Background(), e.db, "", false)
	if err != nil || !res.TwoFactor {
		t.Fatalf("reset: %+v, %v", res, err)
	}
	if _, data, _ := e.login(res.Password, ""); data["two_factor_required"] != true {
		t.Errorf("a password reset must keep two-factor on, got %v", data)
	}
	if res, err = ResetPassword(context.Background(), e.db, "", true); err != nil || res.TwoFactor {
		t.Fatalf("reset with two-factor: %+v, %v", res, err)
	}
	if status, _, _ := e.login(res.Password, ""); status != http.StatusOK {
		t.Errorf("login after turning two-factor off: %d", status)
	}
}
