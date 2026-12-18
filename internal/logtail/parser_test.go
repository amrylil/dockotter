package logtail

import (
	"strings"
	"testing"
)

func TestIsErrorLineAndMatchesFilter(t *testing.T) {
	if !IsErrorLine("2026-12-19 FATAL: database down") {
		t.Fatal("expected FATAL to be detected as error")
	}
	if !IsErrorLine("HTTP 500 Internal Server Error") {
		t.Fatal("expected 500 to be detected as error")
	}
	if IsErrorLine("processed 5000 rows cleanly") {
		t.Fatal("5000 should not match word-boundary 500")
	}
	if IsErrorLine("GET /health 200 OK") {
		t.Fatal("normal 200 line should not be detected as error")
	}

	evInfo := LogEvent{Level: "INFO", Message: "User logged in", IsError: false}
	evErr := LogEvent{Level: "ERROR", Message: "SQLSTATE[HY000] connection refused", Stacktrace: "#0 /var/www/app/db.php", IsError: true}

	if !MatchesFilter(evInfo, Options{Filter: "all"}) {
		t.Fatal("filter=all should include INFO")
	}
	if MatchesFilter(evInfo, Options{Filter: "error"}) {
		t.Fatal("filter=error should exclude INFO")
	}
	if !MatchesFilter(evErr, Options{Filter: "error", Query: "db.php"}) {
		t.Fatal("filter=error with query matching stacktrace should pass")
	}
	if MatchesFilter(evErr, Options{Filter: "error", Query: "nonexistent"}) {
		t.Fatal("non-matching query should exclude event")
	}
}

func TestParsePlainAndJSONLine(t *testing.T) {
	plain := ParsePlainLine("2026-12-19T00:10:00.123Z Panic in worker goroutine", "stderr")
	if plain.Timestamp != "2026-12-19T00:10:00.123Z" || plain.Stream != "stderr" || !plain.IsError {
		t.Fatalf("unexpected plain parse result: %+v", plain)
	}
	if plain.Message != "Panic in worker goroutine" {
		t.Fatalf("unexpected plain message: %q", plain.Message)
	}

	jsonEv := ParseJSONLine(`{"time":"2026-12-19T00:10:00Z","level":"warn","msg":"cache miss"}`)
	if jsonEv.Level != "WARN" || jsonEv.Message != "cache miss" || jsonEv.IsError {
		t.Fatalf("unexpected json parse result: %+v", jsonEv)
	}

	jsonErr := ParseJSONLine(`{"timestamp":"2026-12-19T00:10:01Z","level":"error","message":"boom","stacktrace":"at main.go:10"}`)
	if !jsonErr.IsError || jsonErr.Stacktrace != "at main.go:10" {
		t.Fatalf("unexpected json error parse result: %+v", jsonErr)
	}

	fallback := ParseJSONLine(`{broken json ERROR happened`)
	if !fallback.IsError || !strings.Contains(fallback.Message, "broken json") {
		t.Fatalf("expected fallback to plain line on invalid JSON, got %+v", fallback)
	}
}

func TestLaravelParserMultiLine(t *testing.T) {
	var p LaravelParser

	// Orphan line before first header is emitted immediately.
	orphan := p.Feed("orphan startup line")
	if orphan == nil || orphan.Message != "orphan startup line" {
		t.Fatalf("expected immediate orphan event, got %+v", orphan)
	}

	// Single-line INFO entry followed by multi-line ERROR entry.
	if ev := p.Feed("[2026-12-19 00:15:00] production.INFO: User signed in"); ev != nil {
		t.Fatalf("expected nil while buffering entry, got %+v", ev)
	}

	ev1 := p.Feed(`[2026-12-19 00:15:05] production.ERROR: Call to undefined method App\Http\Controller::index()`)
	if ev1 == nil {
		t.Fatal("expected first Laravel entry to flush when second header arrives")
	}
	if ev1.Timestamp != "2026-12-19 00:15:00" || ev1.Env != "production" || ev1.Level != "INFO" || ev1.IsError {
		t.Fatalf("unexpected first Laravel event: %+v", ev1)
	}

	// Stack trace lines belong to the active ERROR entry.
	for _, traceLine := range []string{
		`[stacktrace]`,
		`#0 /var/www/app/routes/web.php(14): Illuminate\Routing\Router->dispatch()`,
		`#1 /var/www/app/public/index.php(52): Kernel->handle()`,
	} {
		if mid := p.Feed(traceLine); mid != nil {
			t.Fatalf("did not expect flush on stack trace line, got %+v", mid)
		}
	}

	ev2 := p.Flush()
	if ev2 == nil {
		t.Fatal("expected Flush to return buffered ERROR entry")
	}
	if ev2.Level != "ERROR" || !ev2.IsError {
		t.Fatalf("expected ERROR level and IsError=true, got %+v", ev2)
	}
	if !strings.Contains(ev2.Stacktrace, "#0 /var/www/app/routes/web.php(14)") || !strings.Contains(ev2.Stacktrace, "#1 /var/www/app/public/index.php(52)") {
		t.Fatalf("expected full multi-line stacktrace, got %q", ev2.Stacktrace)
	}
	if p.Flush() != nil {
		t.Fatal("expected nil on second Flush")
	}
}
