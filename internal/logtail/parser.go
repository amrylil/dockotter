package logtail

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var laravelHeaderRegexp = regexp.MustCompile(`^\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})\]\s+([a-zA-Z0-9_.-]+)\.([A-Z]+):\s*(.*)$`)

// ParsePlainLine parses a single raw log line, extracting an optional leading RFC3339 timestamp.
func ParsePlainLine(line, stream string) LogEvent {
	ts := ""
	msg := line

	if idx := strings.IndexByte(line, ' '); idx > 0 && idx <= 40 {
		candidate := line[:idx]
		if _, err := time.Parse(time.RFC3339Nano, candidate); err == nil {
			ts = candidate
			msg = line[idx+1:]
		}
	}

	return LogEvent{
		Timestamp: ts,
		Stream:    stream,
		Message:   msg,
		IsError:   IsErrorLine(msg),
	}
}

// ParseJSONLine parses a JSON-formatted log line, falling back to ParsePlainLine on invalid JSON.
func ParseJSONLine(line string) LogEvent {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || trimmed[0] != '{' {
		return ParsePlainLine(line, "file")
	}

	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return ParsePlainLine(line, "file")
	}

	ts := firstString(obj, "timestamp", "time", "ts", "@timestamp")
	level := strings.ToUpper(firstString(obj, "level", "severity", "lvl"))
	msg := firstString(obj, "message", "msg", "error")
	if msg == "" {
		msg = trimmed
	}
	stack := firstString(obj, "stacktrace", "stack", "trace")
	env := firstString(obj, "env", "environment")

	isErr := IsErrorLevel(level) || IsErrorLine(msg)
	return LogEvent{
		Timestamp:  ts,
		Stream:     "file",
		Env:        env,
		Level:      level,
		Message:    msg,
		Stacktrace: stack,
		IsError:    isErr,
	}
}

// LaravelParser groups multi-line Laravel log entries (message + stack trace) into structured events.
type LaravelParser struct {
	current    *LogEvent
	stackLines []string
}

// Feed ingests a single line. If a previous multi-line entry is completed by a new header,
// that completed entry is returned. Orphan lines without an active entry are returned immediately.
func (p *LaravelParser) Feed(line string) *LogEvent {
	if matches := laravelHeaderRegexp.FindStringSubmatch(line); matches != nil {
		var completed *LogEvent
		if p.current != nil {
			completed = p.finalize()
		}

		level := strings.ToUpper(matches[3])
		msg := matches[4]
		p.current = &LogEvent{
			Timestamp: matches[1],
			Stream:    "file",
			Env:       matches[2],
			Level:     level,
			Message:   msg,
			IsError:   IsErrorLevel(level) || IsErrorLine(msg),
		}
		p.stackLines = nil
		return completed
	}

	if p.current != nil {
		p.stackLines = append(p.stackLines, line)
		if !p.current.IsError && IsErrorLine(line) {
			p.current.IsError = true
		}
		return nil
	}

	ev := ParsePlainLine(line, "file")
	return &ev
}

// HasPending reports whether a Laravel log entry is currently buffered awaiting stack trace lines.
func (p *LaravelParser) HasPending() bool {
	return p.current != nil
}

// Flush finalizes and returns any buffered Laravel log entry.
func (p *LaravelParser) Flush() *LogEvent {
	if p.current == nil {
		return nil
	}
	return p.finalize()
}

func (p *LaravelParser) finalize() *LogEvent {
	ev := *p.current
	if len(p.stackLines) > 0 {
		ev.Stacktrace = strings.Join(p.stackLines, "\n")
	}
	p.current = nil
	p.stackLines = nil
	return &ev
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch val := v.(type) {
			case string:
				if val != "" {
					return val
				}
			default:
				s := strings.TrimSpace(fmt.Sprintf("%v", val))
				if s != "" && s != "<nil>" {
					return s
				}
			}
		}
	}
	return ""
}
