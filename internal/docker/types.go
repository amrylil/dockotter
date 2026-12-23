package docker

import "time"

// PortBinding describes an exposed or published port on a Docker container.
type PortBinding struct {
	IP          string `json:"ip,omitempty"`
	PrivatePort uint16 `json:"private_port"`
	PublicPort  uint16 `json:"public_port,omitempty"`
	Type        string `json:"type"`
}

// ContainerInfo represents live Docker container metadata for a Compose project.
type ContainerInfo struct {
	ID      string `json:"id"`
	ShortID string `json:"short_id"`
	Name    string `json:"name"`
	// ComposeProject is empty for a container that was not started by Compose.
	ComposeProject string        `json:"compose_project,omitempty"`
	Service        string        `json:"service"`
	Image          string        `json:"image"`
	State          string        `json:"state"`
	Status         string        `json:"status"`
	Ports          []PortBinding `json:"ports"`
	CreatedAt      time.Time     `json:"created_at"`
}

// ContainerSummary provides an aggregated count and overall state for a project's containers.
type ContainerSummary struct {
	Total   int    `json:"total"`
	Running int    `json:"running"`
	Stopped int    `json:"stopped"`
	State   string `json:"state"`
}

// EnvPair represents a key-value environment entry to be rendered into a .env file.
type EnvPair struct {
	Key   string
	Value string
}

// SummarizeContainers computes aggregate counts and overall state from a slice of containers.
func SummarizeContainers(containers []ContainerInfo) ContainerSummary {
	total := len(containers)
	if total == 0 {
		return ContainerSummary{State: "none"}
	}

	running := 0
	for _, c := range containers {
		if c.State == "running" {
			running++
		}
	}
	stopped := total - running

	state := "stopped"
	switch {
	case running == total:
		state = "running"
	case running > 0:
		state = "partial"
	}

	return ContainerSummary{
		Total:   total,
		Running: running,
		Stopped: stopped,
		State:   state,
	}
}

// DeriveProjectStatus maps a project's live container states to a project status string.
func DeriveProjectStatus(containers []ContainerInfo) string {
	for _, c := range containers {
		if c.State == "running" {
			return "running"
		}
	}
	return "idle"
}
