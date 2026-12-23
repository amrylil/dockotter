package docker

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	dockerclient "github.com/docker/docker/client"
)

// Client wraps the Docker Engine Go SDK client for container inspection and management.
type Client struct {
	cli *dockerclient.Client
}

// NewClient creates a Docker Engine client using environment configuration and API version negotiation.
func NewClient() (*Client, error) {
	cli, err := dockerclient.NewClientWithOpts(
		dockerclient.FromEnv,
		dockerclient.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, fmt.Errorf("create docker client: %w", err)
	}
	return &Client{cli: cli}, nil
}

// Close closes the underlying Docker client transport.
func (c *Client) Close() error {
	if c == nil || c.cli == nil {
		return nil
	}
	return c.cli.Close()
}

// Ping verifies connectivity to the Docker daemon.
func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.cli == nil {
		return fmt.Errorf("docker client is nil")
	}
	_, err := c.cli.Ping(ctx)
	return err
}

// Raw exposes the underlying Docker SDK client for advanced operations (such as streaming logs).
func (c *Client) Raw() *dockerclient.Client {
	if c == nil {
		return nil
	}
	return c.cli
}

// ListProjectContainers returns all containers belonging to the given Compose project slug.
func (c *Client) ListProjectContainers(ctx context.Context, slug string) ([]ContainerInfo, error) {
	if c == nil || c.cli == nil {
		return nil, fmt.Errorf("docker client is nil")
	}

	f := filters.NewArgs(filters.Arg("label", "com.docker.compose.project="+slug))
	items, err := c.cli.ContainerList(ctx, container.ListOptions{
		All:     true,
		Filters: f,
	})
	if err != nil {
		return nil, fmt.Errorf("list containers for %q: %w", slug, err)
	}
	return containerInfos(items), nil
}

// ListActiveContainers returns every container that is up on the host, like `docker ps`, whether or
// not Dockotter started it.
func (c *Client) ListActiveContainers(ctx context.Context) ([]ContainerInfo, error) {
	if c == nil || c.cli == nil {
		return nil, fmt.Errorf("docker client is nil")
	}
	items, err := c.cli.ContainerList(ctx, container.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list active containers: %w", err)
	}
	return containerInfos(items), nil
}

// containerInfos converts Docker's list, sorted by Compose project, service, and name.
func containerInfos(items []container.Summary) []ContainerInfo {
	result := make([]ContainerInfo, 0, len(items))
	for _, item := range items {
		name := ""
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		shortID := item.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		service := item.Labels["com.docker.compose.service"]

		ports := make([]PortBinding, 0, len(item.Ports))
		for _, p := range item.Ports {
			ports = append(ports, PortBinding{
				IP:          p.IP,
				PrivatePort: p.PrivatePort,
				PublicPort:  p.PublicPort,
				Type:        p.Type,
			})
		}

		result = append(result, ContainerInfo{
			ID:             item.ID,
			ShortID:        shortID,
			Name:           name,
			ComposeProject: item.Labels["com.docker.compose.project"],
			Service:        service,
			Image:          item.Image,
			State:          item.State,
			Status:         item.Status,
			Ports:          ports,
			CreatedAt:      time.Unix(item.Created, 0).UTC(),
		})
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].ComposeProject != result[j].ComposeProject {
			return result[i].ComposeProject < result[j].ComposeProject
		}
		if result[i].Service != result[j].Service {
			return result[i].Service < result[j].Service
		}
		return result[i].Name < result[j].Name
	})

	return result
}
