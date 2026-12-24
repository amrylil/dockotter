package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/modules/auth"
)

func (e *testEnv) loginStatus(t *testing.T, password string) int {
	t.Helper()
	return e.doRequest(t, http.MethodPost, "/api/auth/login", map[string]string{
		"username": e.cfg.AdminUser,
		"password": password,
	}).Code
}

func TestChangePassword(t *testing.T) {
	env := setupTestEnv(t)
	const next = "a-much-better-password"
	change := func(current, next string, cookies ...*http.Cookie) (int, string) {
		rec := env.doRequest(t, http.MethodPut, "/api/auth/password", map[string]string{
			"current_password": current,
			"new_password":     next,
		}, cookies...)
		return rec.Code, rec.Body.String()
	}

	if code, _ := change(env.cfg.AdminPass, next); code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without a session, got %d", code)
	}

	mine, other := env.loginAsAdmin(t), env.loginAsAdmin(t)
	for _, tc := range []struct{ name, current, next, want string }{
		{"wrong current password", "not-the-password", next, "current password is incorrect"},
		{"missing current password", "", next, "current and new password are required"},
		{"too short", env.cfg.AdminPass, "elevenchars", "at least 12 characters"},
		{"too long for bcrypt", env.cfg.AdminPass, strings.Repeat("x", 73), "longer than 72 bytes"},
		{"unchanged", env.cfg.AdminPass, env.cfg.AdminPass, "must differ"},
	} {
		// Not 401, which would sign the user out in the web UI.
		if code, body := change(tc.current, tc.next, mine); code != http.StatusBadRequest || !strings.Contains(body, tc.want) {
			t.Errorf("%s: got %d %s", tc.name, code, body)
		}
	}
	if code := env.doRequest(t, http.MethodGet, "/api/auth/me", nil, other).Code; code != http.StatusOK {
		t.Fatalf("a refused change must not end other sessions, got %d", code)
	}

	if code, body := change(env.cfg.AdminPass, next, mine); code != http.StatusOK {
		t.Fatalf("change password: %d %s", code, body)
	}
	if code := env.doRequest(t, http.MethodGet, "/api/auth/me", nil, mine).Code; code != http.StatusOK {
		t.Errorf("expected the current session to stay, got %d", code)
	}
	if code := env.doRequest(t, http.MethodGet, "/api/auth/me", nil, other).Code; code != http.StatusUnauthorized {
		t.Errorf("expected the other session to end, got %d", code)
	}
	if code := env.loginStatus(t, env.cfg.AdminPass); code != http.StatusUnauthorized {
		t.Errorf("expected the old password to be refused, got %d", code)
	}
	if code := env.loginStatus(t, next); code != http.StatusOK {
		t.Errorf("expected the new password to work, got %d", code)
	}
}

func TestChangePasswordIsRateLimited(t *testing.T) {
	env := setupTestEnv(t)
	cookie := env.loginAsAdmin(t)
	for i := 1; i <= testLoginLimit+1; i++ {
		// An empty password is refused after rate limiting but before bcrypt, keeping the test fast.
		rec := env.doRequest(t, http.MethodPut, "/api/auth/password", map[string]string{}, cookie)
		want := http.StatusBadRequest
		if i > testLoginLimit {
			want = http.StatusTooManyRequests
		}
		if rec.Code != want {
			t.Fatalf("attempt %d: expected %d, got %d", i, want, rec.Code)
		}
	}
}

func TestResetPassword(t *testing.T) {
	env := setupTestEnv(t)
	ctx := context.Background()
	cookie := env.loginAsAdmin(t)

	if _, err := auth.ResetPassword(ctx, env.db, "nobody", false); err == nil {
		t.Fatal("expected an error for an unknown user")
	}
	res, err := auth.ResetPassword(ctx, env.db, "", false)
	if err != nil || res.Username != env.cfg.AdminUser {
		t.Fatalf("reset password: %+v, %v", res, err)
	}
	if code := env.doRequest(t, http.MethodGet, "/api/auth/me", nil, cookie).Code; code != http.StatusUnauthorized {
		t.Errorf("expected all sessions to end, got %d", code)
	}
	if code := env.loginStatus(t, env.cfg.AdminPass); code != http.StatusUnauthorized {
		t.Errorf("expected the old password to be refused, got %d", code)
	}
	if code := env.loginStatus(t, res.Password); code != http.StatusOK {
		t.Errorf("expected the new password to work, got %d", code)
	}

	if _, err := env.db.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('second', 'x', 'admin')`); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ResetPassword(ctx, env.db, "", false); err == nil || !strings.Contains(err.Error(), "admin, second") {
		t.Errorf("expected to be asked for a user, got %v", err)
	}
}
