package docker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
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

// SplitImageRef separates an image reference into its repository and its tag. A digest is dropped.
func SplitImageRef(ref string) (repository, tag string) {
	ref, _, _ = strings.Cut(strings.TrimSpace(ref), "@")
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		return ref[:i], ref[i+1:]
	}
	return ref, ""
}

// SameRepository reports whether two image references name the same repository, whatever their tags.
func SameRepository(a, b string) bool {
	return canonicalRepository(a) == canonicalRepository(b)
}

func canonicalRepository(ref string) string {
	repository, _ := SplitImageRef(ref)
	host := ImageHost(repository)
	path := repository
	if first, rest, found := strings.Cut(repository, "/"); found && isRegistryHost(first) {
		path = rest
	}
	if host == DockerHubHost {
		path = strings.TrimPrefix(path, "library/")
	}
	return host + "/" + path
}

// PullImage downloads ref. With a nil auth, the host's own Docker logins apply.
func PullImage(ctx context.Context, ref string, auth *RegistryAuth, onLine func(line string)) error {
	if err := checkImageArg(ref); err != nil {
		return err
	}
	pull := func(dockerConfigDir string) error {
		cmd := exec.CommandContext(ctx, "docker", "pull", ref)
		if dockerConfigDir != "" {
			cmd.Env = append(os.Environ(), "DOCKER_CONFIG="+dockerConfigDir)
		}
		return runStreamingCommand(cmd, onLine)
	}
	if auth == nil {
		return pull("")
	}
	return WithRegistryLogin(ctx, *auth, pull)
}

// pushedDigestPattern matches the last line of docker push, "<tag>: digest: sha256:... size: ...".
var pushedDigestPattern = regexp.MustCompile(`: digest: (sha256:[0-9a-f]{64}) size: `)

// PushImage uploads ref and returns the digest the registry stored it under.
func PushImage(ctx context.Context, ref string, auth RegistryAuth, onLine func(line string)) (string, error) {
	if err := checkImageArg(ref); err != nil {
		return "", err
	}
	digest := ""
	err := WithRegistryLogin(ctx, auth, func(dockerConfigDir string) error {
		cmd := exec.CommandContext(ctx, "docker", "push", ref)
		cmd.Env = append(os.Environ(), "DOCKER_CONFIG="+dockerConfigDir)
		return runStreamingCommand(cmd, func(line string) {
			if match := pushedDigestPattern.FindStringSubmatch(line); match != nil {
				digest = match[1]
			}
			if onLine != nil {
				onLine(line)
			}
		})
	})
	if err != nil {
		return "", err
	}
	if digest == "" {
		return "", fmt.Errorf("docker push %s reported no digest", ref)
	}
	return digest, nil
}

// checkImageArg stops a reference from being read as a command line option.
func checkImageArg(ref string) error {
	if ref == "" || strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, " \t\r\n") {
		return fmt.Errorf("invalid image reference %q", ref)
	}
	return nil
}
