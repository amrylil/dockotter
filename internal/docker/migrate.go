package docker

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ComposeMigrate runs command once in a new container of service, next to the running stack.
//
// Canceling ctx does not stop a migration that has started, because cutting one off can leave the
// database half changed. The fixed container name keeps a second one from starting meanwhile.
func ComposeMigrate(ctx context.Context, spec ComposeSpec, service string, command []string, onLine func(line string)) error {
	if service == "" || strings.HasPrefix(service, "-") || len(command) == 0 {
		return errors.New("migration service and command are required")
	}
	name := "dockpilot-migrate-" + spec.ProjectSlug
	out, err := exec.CommandContext(ctx, "docker", "container", "inspect", "-f", "{{.State.Running}}", name).Output()
	if err == nil {
		if strings.TrimSpace(string(out)) == "true" {
			return fmt.Errorf("an earlier migration is still running in container %s; wait until it finishes", name)
		}
		// Created but never started. Without -f, this cannot remove one that just started.
		if out, err := exec.CommandContext(ctx, "docker", "container", "rm", name).CombinedOutput(); err != nil {
			return fmt.Errorf("remove old migration container %s: %w: %s", name, err, strings.TrimSpace(string(out)))
		}
	}
	spec.Quiet = true
	args := append([]string{"run", "--rm", "-T", "--name", name, service}, command...)
	return RunCompose(ctx, spec, onLine, args...)
}

// SplitCommand splits a command line into words the way a shell does, honoring quotes and backslashes.
// Variables and operators such as && are not interpreted, like in the command of a Compose file.
func SplitCommand(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	inWord, escaped := false, false
	var quote rune
	for _, r := range line {
		switch {
		case escaped:
			// Inside double quotes, a backslash only escapes these.
			if quote == '"' && r != '"' && r != '\\' && r != '$' && r != '`' {
				word.WriteRune('\\')
			}
			word.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			escaped, inWord = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New("unfinished quote or backslash")
	}
	if inWord {
		words = append(words, word.String())
	}
	return words, nil
}
