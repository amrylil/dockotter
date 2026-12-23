package docker

import "testing"

func TestNormalizeRegistryHost(t *testing.T) {
	for raw, want := range map[string]string{
		"ghcr.io":                     "ghcr.io",
		" https://GHCR.io/ ":          "ghcr.io",
		"registry.example.com:5000":   "registry.example.com:5000",
		"localhost":                   "localhost",
		"https://index.docker.io/v1/": "docker.io",
		"http://registry.example.com": "",
		"ghcr.io/org":                 "",
		"--config=/x.y":               "",
		"registry":                    "",
		"":                            "",
	} {
		got, err := NormalizeRegistryHost(raw)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("NormalizeRegistryHost(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestImageHost(t *testing.T) {
	for ref, want := range map[string]string{
		"ghcr.io/org/app:v1":     "ghcr.io",
		"localhost:5000/app":     "localhost:5000",
		"org/app":                "docker.io",
		"app:v1.2":               "docker.io",
		"index.docker.io/org/ap": "docker.io",
	} {
		if got := ImageHost(ref); got != want {
			t.Errorf("ImageHost(%q) = %q, want %q", ref, got, want)
		}
	}
}
