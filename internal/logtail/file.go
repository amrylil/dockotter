package logtail

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	maxInitialReadBytes = 2 << 20 // 2 MiB tail window on initial connect
	laravelFlushDelay   = 200 * time.Millisecond
	filePollInterval    = 200 * time.Millisecond
)

// StreamFileLogs tails filePath in real time, parsing lines according to parserType ("plain", "json", "laravel"),
// filtering by opts, and resisting log truncation and inode rotation.
func StreamFileLogs(ctx context.Context, filePath, parserType string, opts Options, onEvent func(LogEvent)) error {
	tailCount := opts.Tail
	if tailCount <= 0 {
		tailCount = 100
	}
	if parserType == "" {
		parserType = "plain"
	}

	emit := func(ev LogEvent) {
		if MatchesFilter(ev, opts) && onEvent != nil {
			onEvent(ev)
		}
	}

	var watcher *fsnotify.Watcher
	if w, err := fsnotify.NewWatcher(); err == nil {
		_ = w.Add(filepath.Dir(filePath))
		watcher = w
		defer func() { _ = watcher.Close() }()
	}

	var watchEvents <-chan fsnotify.Event
	if watcher != nil {
		watchEvents = watcher.Events
	}

	info, err := os.Stat(filePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("stat log file %q: %w", filePath, err)
		}
		emit(LogEvent{
			Timestamp: time.Now().UTC().Format(time.RFC3339),
			Stream:    "file",
			Level:     "INFO",
			Message:   "Waiting for log file to be created: " + filePath,
			IsError:   false,
		})
		if !opts.Follow {
			return nil
		}
		info, err = waitForFile(ctx, filePath, watchEvents)
		if err != nil || info == nil {
			return err
		}
	}

	f, prevInfo, offset, initialEvents, err := readInitialTail(filePath, parserType, tailCount)
	if err != nil {
		return err
	}
	defer func() {
		if f != nil {
			_ = f.Close()
		}
	}()

	for _, ev := range initialEvents {
		emit(ev)
	}

	if !opts.Follow {
		return nil
	}

	var (
		laravel     LaravelParser
		partialLine bytes.Buffer
	)

	pollTicker := time.NewTicker(filePollInterval)
	defer pollTicker.Stop()

	flushTimer := time.NewTimer(laravelFlushDelay)
	if !flushTimer.Stop() {
		select {
		case <-flushTimer.C:
		default:
		}
	}
	defer flushTimer.Stop()

	armFlushTimer := func() {
		if !flushTimer.Stop() {
			select {
			case <-flushTimer.C:
			default:
			}
		}
		flushTimer.Reset(laravelFlushDelay)
	}

	processLine := func(line string) {
		switch parserType {
		case "laravel":
			if completed := laravel.Feed(line); completed != nil {
				emit(*completed)
			}
			if laravel.HasPending() {
				armFlushTimer()
			}
		case "json":
			emit(ParseJSONLine(line))
		default:
			emit(ParsePlainLine(line, "file"))
		}
	}

	flushPending := func() {
		if parserType == "laravel" {
			if completed := laravel.Flush(); completed != nil {
				emit(*completed)
			}
		}
	}

	drainAppended := func() {
		curInfo, statErr := os.Stat(filePath)
		if statErr != nil {
			if os.IsNotExist(statErr) && f != nil {
				flushPending()
				_ = f.Close()
				f = nil
				prevInfo = nil
				offset = 0
				partialLine.Reset()
			}
			return
		}

		if f == nil || prevInfo == nil || !os.SameFile(prevInfo, curInfo) || curInfo.Size() < offset {
			// File recreated, rotated, or truncated.
			flushPending()
			if f != nil {
				_ = f.Close()
			}
			reopened, openErr := os.Open(filePath)
			if openErr != nil {
				f = nil
				return
			}
			f = reopened
			prevInfo = curInfo
			offset = 0
			partialLine.Reset()
		}

		if curInfo.Size() == offset {
			return
		}

		if _, seekErr := f.Seek(offset, io.SeekStart); seekErr != nil {
			return
		}
		chunk, readErr := io.ReadAll(f)
		if readErr != nil || len(chunk) == 0 {
			return
		}
		offset += int64(len(chunk))
		partialLine.Write(chunk)

		data := partialLine.Bytes()
		start := 0
		for {
			idx := bytes.IndexByte(data[start:], '\n')
			if idx < 0 {
				break
			}
			line := strings.TrimSuffix(string(data[start:start+idx]), "\r")
			processLine(line)
			start += idx + 1
		}
		if start > 0 {
			remaining := append([]byte(nil), data[start:]...)
			partialLine.Reset()
			partialLine.Write(remaining)
		}
	}

	for {
		select {
		case <-ctx.Done():
			flushPending()
			return nil

		case ev, ok := <-watchEvents:
			if !ok {
				watchEvents = nil
				continue
			}
			if filepath.Clean(ev.Name) == filepath.Clean(filePath) || ev.Has(fsnotify.Create) || ev.Has(fsnotify.Rename) || ev.Has(fsnotify.Remove) {
				drainAppended()
			}

		case <-pollTicker.C:
			drainAppended()

		case <-flushTimer.C:
			flushPending()
		}
	}
}

func waitForFile(ctx context.Context, filePath string, watchEvents <-chan fsnotify.Event) (os.FileInfo, error) {
	ticker := time.NewTicker(filePollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, nil
		case <-watchEvents:
			if info, err := os.Stat(filePath); err == nil {
				return info, nil
			}
		case <-ticker.C:
			if info, err := os.Stat(filePath); err == nil {
				return info, nil
			}
		}
	}
}

func readInitialTail(filePath, parserType string, tailCount int) (*os.File, os.FileInfo, int64, []LogEvent, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, nil, 0, nil, fmt.Errorf("open log file %q: %w", filePath, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, 0, nil, fmt.Errorf("stat log file %q: %w", filePath, err)
	}

	startOffset := int64(0)
	if info.Size() > maxInitialReadBytes {
		startOffset = info.Size() - maxInitialReadBytes
	}
	if _, err := f.Seek(startOffset, io.SeekStart); err != nil {
		_ = f.Close()
		return nil, nil, 0, nil, fmt.Errorf("seek log file %q: %w", filePath, err)
	}

	raw, err := io.ReadAll(f)
	if err != nil {
		_ = f.Close()
		return nil, nil, 0, nil, fmt.Errorf("read initial log file %q: %w", filePath, err)
	}
	offset := startOffset + int64(len(raw))

	if startOffset > 0 {
		// Discard incomplete leading line when seeking into the middle of the file.
		if idx := bytes.IndexByte(raw, '\n'); idx >= 0 {
			raw = raw[idx+1:]
		} else {
			raw = nil
		}
	}

	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	var events []LogEvent
	switch parserType {
	case "laravel":
		var lp LaravelParser
		for _, line := range lines {
			if ev := lp.Feed(line); ev != nil {
				events = append(events, *ev)
			}
		}
		if ev := lp.Flush(); ev != nil {
			events = append(events, *ev)
		}
	case "json":
		for _, line := range lines {
			events = append(events, ParseJSONLine(line))
		}
	default:
		for _, line := range lines {
			events = append(events, ParsePlainLine(line, "file"))
		}
	}

	if len(events) > tailCount {
		events = events[len(events)-tailCount:]
	}
	return f, info, offset, events, nil
}
