package logs

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/logtail"
)

const maxTail = 5000

// parseOptions reads the filter, q, tail, and follow of a query.
func parseOptions(q url.Values, defaultTail int) (logtail.Options, error) {
	opts := logtail.Options{Filter: "all", Query: q.Get("q"), Tail: defaultTail, Follow: true}
	if filter := strings.ToLower(strings.TrimSpace(q.Get("filter"))); filter != "" {
		opts.Filter = filter
	}
	if opts.Filter != "all" && opts.Filter != "error" {
		return opts, apperr.Invalid("filter must be 'all' or 'error'")
	}
	if raw := strings.TrimSpace(q.Get("tail")); raw != "" {
		tail, err := strconv.Atoi(raw)
		if err != nil || tail <= 0 {
			return opts, apperr.Invalid("tail must be a positive integer")
		}
		opts.Tail = min(tail, maxTail)
	}
	if raw := strings.TrimSpace(q.Get("follow")); raw != "" {
		follow, err := strconv.ParseBool(raw)
		if err != nil {
			return opts, apperr.Invalid("follow must be true or false")
		}
		opts.Follow = follow
	}
	return opts, nil
}

// parseBuildLine splits the timestamp that the runner writes from the rest of a line.
func parseBuildLine(line string) logtail.LogEvent {
	ts, msg := "", line
	if strings.HasPrefix(line, "[") {
		if end := strings.Index(line, "] "); end > 1 && end <= 40 {
			if _, err := time.Parse(time.RFC3339Nano, line[1:end]); err == nil {
				ts, msg = line[1:end], line[end+2:]
			}
		}
	}
	return logtail.LogEvent{Timestamp: ts, Stream: "build", Message: msg, IsError: logtail.IsErrorLine(msg)}
}
