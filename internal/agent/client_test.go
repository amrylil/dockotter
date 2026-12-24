package agent

import (
	"errors"
	"testing"
)

func TestBuildWebSocketURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://panel.example.com":       "wss://panel.example.com/ws/agent",
		"HTTPS://panel.example.com/":      "wss://panel.example.com/ws/agent",
		"wss://panel.example.com/custom":  "wss://panel.example.com/custom",
		"panel.example.com":               "wss://panel.example.com/ws/agent",
		"panel.example.com:8443":          "wss://panel.example.com:8443/ws/agent",
		"http://localhost:8080":           "ws://localhost:8080/ws/agent",
		"localhost:8080":                  "ws://localhost:8080/ws/agent",
		"http://127.0.0.1:8080":           "ws://127.0.0.1:8080/ws/agent",
		"http://[::1]:8080":               "ws://[::1]:8080/ws/agent",
		"http://panel.example.com":        "",
		"HTTP://panel.example.com":        "",
		"ws://panel.example.com/ws/agent": "",
		"http://10.0.0.5:8080":            "",
		"http://localhost.evil.com":       "",
		"http://127.0.0.1.evil.com":       "",
		"http://localhost@evil.com":       "",
	} {
		got, err := BuildWebSocketURL(raw)
		if got != want || (want == "") != errors.Is(err, ErrInsecureServerURL) {
			t.Errorf("BuildWebSocketURL(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := BuildWebSocketURL("ftp://panel.example.com"); err == nil {
		t.Error("expected ftp to be refused")
	}
}
