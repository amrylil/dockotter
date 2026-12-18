package docker

import (
	"context"
	"fmt"
)

// ValidAction reports whether action is a supported stack lifecycle command.
func ValidAction(action string) bool {
	switch action {
	case "start", "stop", "restart":
		return true
	default:
		return false
	}
}

// RunProjectAction executes start, stop, or restart on a Compose project stack.
func RunProjectAction(ctx context.Context, spec ComposeSpec, action string, onLine func(line string)) error {
	if !ValidAction(action) {
		return fmt.Errorf("unsupported action %q: must be start, stop, or restart", action)
	}
	return RunCompose(ctx, spec, onLine, action)
}
