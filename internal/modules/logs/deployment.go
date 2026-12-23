package logs

import (
	"bufio"
	"context"
	"os"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/logtail"
)

// followDeployment sends the log file of d, then the lines that the runner publishes until d finishes.
func (s *Service) followDeployment(ctx context.Context, d *db.Deployment, opts logtail.Options, send Send) {
	// Subscribe before reading the file, so no line is lost in between.
	var live <-chan string
	if d.Status == "pending" || d.Status == "running" {
		var unsubscribe func()
		live, unsubscribe = s.runner.Broker().Subscribe(d.ID)
		defer unsubscribe()
	}
	sendLine := func(line string) error {
		ev := parseBuildLine(line)
		if !logtail.MatchesFilter(ev, opts) {
			return nil
		}
		return send("log", ev)
	}
	done := func(status string) {
		_ = send("done", map[string]any{"deployment_id": d.ID, "status": status})
	}

	backlog, err := readLines(d.LogFilePath)
	if err != nil && !os.IsNotExist(err) {
		_ = send("error", map[string]string{"error": "failed to read deployment log file"})
		return
	}
	// Lines written after subscribing are in the file and arrive live as well.
	seen := make(map[string]int, len(backlog))
	for _, line := range backlog {
		seen[line]++
		if sendLine(line) != nil {
			return
		}
	}
	if live == nil || !opts.Follow {
		done(d.Status)
		return
	}

	// It may have finished before the subscription, which then never ends.
	if now, err := db.GetDeploymentByID(ctx, s.db, d.ID); err == nil && (now.Status == "success" || now.Status == "failed") {
		all, _ := readLines(d.LogFilePath)
		for _, line := range all[min(len(backlog), len(all)):] {
			if sendLine(line) != nil {
				return
			}
		}
		done(now.Status)
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case line, ok := <-live:
			if !ok {
				done(s.finalStatus(d))
				return
			}
			if seen[line] > 0 {
				seen[line]--
				continue
			}
			clear(seen) // past the overlap; a line that repeats from here on is a new one
			if sendLine(line) != nil {
				return
			}
		}
	}
}

// finalStatus reads the status of d again, even if the client left in the meantime.
func (s *Service) finalStatus(d *db.Deployment) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	now, err := db.GetDeploymentByID(ctx, s.db, d.ID)
	if err != nil {
		return d.Status
	}
	return now.Status
}

func readLines(path string) ([]string, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var lines []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines, scanner.Err()
}
