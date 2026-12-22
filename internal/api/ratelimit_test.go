package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testProxyAddr  = "172.18.0.2:40000"
	testLoginLimit = 10
)

func newProxiedTestServer(t *testing.T) *Server {
	t.Helper()
	env := setupTestEnv(t)
	cfg := *env.cfg
	cfg.TrustedProxies = []string{"172.16.0.0/12"}
	return NewServer(env.db, &cfg, env.srv.exec, env.runner, env.srv.logger)
}

func attemptBadLogin(srv *Server, remoteAddr string, headers map[string]string) int {
	// An empty password is rejected after rate limiting but before bcrypt, keeping the test fast.
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":""}`))
	req.RemoteAddr = remoteAddr
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	return rec.Code
}

func TestLoginRateLimitResistsSpoofedClientIP(t *testing.T) {
	cases := []struct {
		name    string
		remote  string
		headers func(i int) map[string]string
	}{
		{
			name:   "direct client rotating forwarding headers",
			remote: "203.0.113.9:5000",
			headers: func(i int) map[string]string {
				ip := fmt.Sprintf("198.51.100.%d", i+1)
				return map[string]string{"X-Real-IP": ip, "True-Client-IP": ip, "X-Forwarded-For": ip}
			},
		},
		{
			name:   "client behind trusted proxy prepending fake hops",
			remote: testProxyAddr,
			headers: func(i int) map[string]string {
				fake := fmt.Sprintf("198.51.100.%d", i+1)
				return map[string]string{"X-Real-IP": fake, "True-Client-IP": fake, "X-Forwarded-For": fake + ", 203.0.113.9"}
			},
		},
		{
			name:   "client rotating addresses within one IPv6 /64",
			remote: testProxyAddr,
			headers: func(i int) map[string]string {
				return map[string]string{"X-Forwarded-For": fmt.Sprintf("2001:db8:1:1::%x", i+1)}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newProxiedTestServer(t)
			for i := 0; i < testLoginLimit; i++ {
				if code := attemptBadLogin(srv, tc.remote, tc.headers(i)); code != http.StatusBadRequest {
					t.Fatalf("attempt %d: expected 400, got %d", i+1, code)
				}
			}
			if code := attemptBadLogin(srv, tc.remote, tc.headers(testLoginLimit)); code != http.StatusTooManyRequests {
				t.Fatalf("attempt %d: expected 429, got %d", testLoginLimit+1, code)
			}
		})
	}
}

func TestLoginRateLimitSeparatesClientsBehindTrustedProxy(t *testing.T) {
	srv := newProxiedTestServer(t)
	from := func(ip string) map[string]string { return map[string]string{"X-Forwarded-For": ip} }

	for i := 0; i < testLoginLimit; i++ {
		attemptBadLogin(srv, testProxyAddr, from("203.0.113.9"))
	}
	if code := attemptBadLogin(srv, testProxyAddr, from("203.0.113.9")); code != http.StatusTooManyRequests {
		t.Fatalf("expected noisy client to be limited, got %d", code)
	}
	for _, other := range []string{"203.0.113.10", "2001:db8:1:2::1"} {
		if code := attemptBadLogin(srv, testProxyAddr, from(other)); code != http.StatusBadRequest {
			t.Fatalf("client %s must not share another client's limit, got %d", other, code)
		}
	}
}
