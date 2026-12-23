package registries

import (
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

func TestBuild(t *testing.T) {
	stored := db.Registry{ID: 4, Name: "GHCR", Host: "ghcr.io", PushUser: "bot", PushTokenEnc: "push", PullUser: "read", PullTokenEnc: "pull"}

	kept, err := build(Input{Name: " Images ", Host: "ghcr.io", PushUser: "bot2", PullUser: "read"}, stored)
	if err != nil {
		t.Fatal(err)
	}
	want := stored
	want.Name, want.PushUser = "Images", "bot2"
	if *kept != want {
		t.Fatalf("got  %+v\nwant %+v", *kept, want)
	}

	// Without a user the login is removed, together with its token.
	removed, err := build(Input{Name: "GHCR", Host: "ghcr.io", PushUser: "bot"}, stored)
	if err != nil {
		t.Fatal(err)
	}
	if removed.PullUser != "" || removed.PullTokenEnc != "" || removed.PushTokenEnc != "push" {
		t.Fatalf("unexpected logins: %+v", *removed)
	}
}

func TestBuildRefuses(t *testing.T) {
	stored := db.Registry{Name: "GHCR", Host: "ghcr.io", PushUser: "bot", PushTokenEnc: "push"}
	for _, tc := range []struct {
		name, message string
		in            Input
		base          db.Registry
	}{
		{"no name", "name is required", Input{Host: "ghcr.io"}, db.Registry{}},
		{"no login", "a push or pull login is required", Input{Name: "a", Host: "ghcr.io"}, db.Registry{}},
		{"token without user", "pull_user is required with pull_token", Input{Name: "a", Host: "ghcr.io", PullToken: "x"}, db.Registry{}},
		{"user without token", "push_token is required", Input{Name: "a", Host: "ghcr.io", PushUser: "bot"}, db.Registry{}},
		// Otherwise the stored token would be sent to the new host.
		{"new host without token", "push_token is required", Input{Name: "a", Host: "evil.example", PushUser: "bot"}, stored},
	} {
		if _, err := build(tc.in, tc.base); err == nil || err.Error() != tc.message {
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.message)
		}
	}
}
