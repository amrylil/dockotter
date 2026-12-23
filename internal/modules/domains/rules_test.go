package domains

import (
	"testing"

	"github.com/amrylil/dockpilot/internal/db"
)

func ptr[T any](v T) *T { return &v }

func TestBuildDefaults(t *testing.T) {
	d, err := build(Input{Hostname: "App.Example.com.", Provider: " Nginx ", TargetURL: "http://127.0.0.1:3000/", ProjectID: ptr(int64(0)), TargetID: -1})
	if err != nil {
		t.Fatal(err)
	}
	want := db.Domain{
		Hostname: "app.example.com", Provider: "nginx", TargetURL: "http://127.0.0.1:3000", TLSMode: "auto",
		WebSocketEnabled: true, SSEEnabled: true,
	}
	if *d != want {
		t.Fatalf("got  %+v\nwant %+v", *d, want)
	}
}

func TestBuildRefuses(t *testing.T) {
	good := Input{Hostname: "a.example.com", Provider: "caddy", TargetURL: "http://127.0.0.1:1"}
	for message, change := range map[string]func(*Input){
		"hostname must be a valid domain name (e.g. app.example.com)":                   func(in *Input) { in.Hostname = "a;b.example.com" },
		"provider must be one of: cloudflare, caddy, nginx":                             func(in *Input) { in.Provider = "apache" },
		"target_url must be a valid http:// or https:// URL without control characters": func(in *Input) { in.TargetURL = "http://a { evil }" },
		"tls_mode must be one of: auto, off, custom":                                    func(in *Input) { in.TLSMode = "on" },
	} {
		in := good
		change(&in)
		if _, err := build(in); err == nil || err.Error() != message {
			t.Errorf("got %v, want %q", err, message)
		}
	}
}
