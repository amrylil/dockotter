package logtail

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStreamFileLogsLaravelFollowTruncateAndRotate(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "laravel.log")

	initial := strings.Join([]string{
		"[2026-12-19 00:00:01] local.INFO: App booted",
		"[2026-12-19 00:00:02] local.ERROR: First failure",
		"#0 /var/www/a.php(10)",
		"",
	}, "\n")
	if err := os.WriteFile(logPath, []byte(initial), 0o644); err != nil {
		t.Fatalf("write initial log: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var events []LogEvent
	doneCh := make(chan error, 1)

	go func() {
		doneCh <- StreamFileLogs(ctx, logPath, "laravel", Options{
			Filter: "all",
			Tail:   10,
			Follow: true,
		}, func(ev LogEvent) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		})
	}()

	waitForCount := func(min int) []LogEvent {
		t.Helper()
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			n := len(events)
			var copyEv []LogEvent
			if n >= min {
				copyEv = append([]LogEvent(nil), events...)
			}
			mu.Unlock()
			if copyEv != nil {
				return copyEv
			}
			time.Sleep(30 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		t.Fatalf("timed out waiting for %d events (got %d: %+v)", min, len(events), events)
		return nil
	}

	gotInit := waitForCount(2)
	if gotInit[0].Level != "INFO" || gotInit[1].Level != "ERROR" || !strings.Contains(gotInit[1].Stacktrace, "#0 /var/www/a.php(10)") {
		t.Fatalf("unexpected initial events: %+v", gotInit)
	}

	// Append a live multi-line stack trace (flushed by 200ms idle timer).
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open for append: %v", err)
	}
	_, _ = f.WriteString("[2026-12-19 00:01:00] local.ERROR: Live runtime crash\n[stacktrace]\n#0 /var/www/live.php(99)\n")
	_ = f.Close()

	gotLive := waitForCount(3)
	if gotLive[2].Message != "Live runtime crash" || !strings.Contains(gotLive[2].Stacktrace, "#0 /var/www/live.php(99)") {
		t.Fatalf("unexpected live appended event: %+v", gotLive[2])
	}

	// Simulate truncate + new write.
	if err := os.WriteFile(logPath, []byte("[2026-12-19 00:02:00] local.WARNING: After truncate\n"), 0o644); err != nil {
		t.Fatalf("truncate write: %v", err)
	}
	gotTrunc := waitForCount(4)
	if gotTrunc[3].Message != "After truncate" || gotTrunc[3].Level != "WARNING" {
		t.Fatalf("unexpected post-truncate event: %+v", gotTrunc[3])
	}

	// Simulate logrotate (rename old file and create a new inode).
	if err := os.Rename(logPath, logPath+".1"); err != nil {
		t.Fatalf("rename for rotate: %v", err)
	}
	if err := os.WriteFile(logPath, []byte("[2026-12-19 00:03:00] local.ERROR: After rotate\n#0 /var/www/rotated.php(1)\n"), 0o644); err != nil {
		t.Fatalf("write rotated file: %v", err)
	}
	gotRotate := waitForCount(5)
	if gotRotate[4].Message != "After rotate" || !strings.Contains(gotRotate[4].Stacktrace, "rotated.php") {
		t.Fatalf("unexpected post-rotate event: %+v", gotRotate[4])
	}

	cancel()
	if err := <-doneCh; err != nil {
		t.Fatalf("StreamFileLogs returned error on cancel: %v", err)
	}
}
