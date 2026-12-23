package docker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// RegistryAuth is one login to an image registry.
type RegistryAuth struct {
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// DockerHubHost is the registry of image references that name no host.
const DockerHubHost = "docker.io"

var registryHostRegexp = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)

// NormalizeRegistryHost reduces user input such as "https://ghcr.io/" to the host used in image references.
func NormalizeRegistryHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(host, "http://") {
		return "", errors.New("registry must be reachable over https")
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "https://"), "/")
	switch host {
	case "index.docker.io", "index.docker.io/v1", "registry-1.docker.io", "hub.docker.com":
		return DockerHubHost, nil
	}
	if !registryHostRegexp.MatchString(host) || !isRegistryHost(host) {
		return "", errors.New("host must be a registry address without a path, for example ghcr.io or registry.example.com:5000")
	}
	return host, nil
}

// isRegistryHost applies Docker's rule for telling a host from the first part of a repository name.
func isRegistryHost(s string) bool {
	return s == "localhost" || strings.ContainsAny(s, ".:")
}

// ImageHost returns the registry host an image reference points to.
func ImageHost(ref string) string {
	first, _, found := strings.Cut(strings.TrimSpace(ref), "/")
	if !found || !isRegistryHost(first) {
		return DockerHubHost
	}
	if first == "index.docker.io" {
		return DockerHubHost
	}
	return strings.ToLower(first)
}

// WithRegistryLogin logs in using a temporary Docker config, runs fn with its directory, and deletes it.
// The host's own Docker logins are neither used nor changed.
func WithRegistryLogin(ctx context.Context, auth RegistryAuth, fn func(dockerConfigDir string) error) error {
	dir, err := os.MkdirTemp("", "dockpilot-docker-cfg-*")
	if err != nil {
		return fmt.Errorf("create temp DOCKER_CONFIG: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	if err := DockerLogin(ctx, dir, auth.Host, auth.Username, auth.Password); err != nil {
		return err
	}
	return fn(dir)
}
