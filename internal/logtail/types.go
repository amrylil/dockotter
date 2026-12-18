package logtail

import (
	"regexp"
	"strings"
)

// LogEvent represents a single normalized log record emitted over SSE.
type LogEvent struct {
	Timestamp  string `json:"timestamp,omitempty"`
	Stream     string `json:"stream,omitempty"`
	Env        string `json:"env,omitempty"`
	Level      string `json:"level,omitempty"`
	Message    string `json:"message"`
	Stacktrace string `json:"stacktrace,omitempty"`
	IsError    bool   `json:"is_error"`
}

// Options configures log tailing and filtering behavior.
type Options struct {
	Filter string // "all" | "error"
	Query  string
	Tail   int
	Follow bool
}

var (
	errorWordRegexp = regexp.MustCompile(`(?i)\b(error|fatal|panic|exception|traceback|critical|alert|emergency)\b`)
	status500Regexp = regexp.MustCompile(`\b500\b`)
)

// IsErrorLine reports whether a plain log line contains default error indicators.
func IsErrorLine(text string) bool {
	if text == "" {
		return false
	}
	return errorWordRegexp.MatchString(text) || status500Regexp.MatchString(text)
}

// IsErrorLevel reports whether a structured log level represents an error or severe state.
func IsErrorLevel(level string) bool {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "ERROR", "ERR", "FATAL", "PANIC", "CRITICAL", "ALERT", "EMERGENCY":
		return true
	default:
		return false
	}
}

// MatchesFilter evaluates whether ev satisfies the filter ("all" vs "error") and optional search query.
func MatchesFilter(ev LogEvent, opts Options) bool {
	if strings.EqualFold(strings.TrimSpace(opts.Filter), "error") && !ev.IsError {
		return false
	}

	q := strings.TrimSpace(opts.Query)
	if q == "" {
		return true
	}
	lq := strings.ToLower(q)

	return strings.Contains(strings.ToLower(ev.Message), lq) ||
		strings.Contains(strings.ToLower(ev.Stacktrace), lq) ||
		strings.Contains(strings.ToLower(ev.Level), lq) ||
		strings.Contains(strings.ToLower(ev.Env), lq)
}
