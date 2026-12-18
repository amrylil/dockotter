package runner

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// LogBroker provides per-deployment in-memory pub/sub for live log lines.
type LogBroker struct {
	mu   sync.Mutex
	subs map[int64]map[chan string]struct{}
}

// NewLogBroker constructs an empty LogBroker.
func NewLogBroker() *LogBroker {
	return &LogBroker{
		subs: make(map[int64]map[chan string]struct{}),
	}
}

// Subscribe registers a buffered channel for deploymentID and returns an unsubscribe cleanup function.
func (b *LogBroker) Subscribe(deploymentID int64) (<-chan string, func()) {
	ch := make(chan string, 128)

	b.mu.Lock()
	if b.subs[deploymentID] == nil {
		b.subs[deploymentID] = make(map[chan string]struct{})
	}
	b.subs[deploymentID][ch] = struct{}{}
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			if set, ok := b.subs[deploymentID]; ok {
				if _, exists := set[ch]; exists {
					delete(set, ch)
					close(ch)
				}
				if len(set) == 0 {
					delete(b.subs, deploymentID)
				}
			}
			b.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

// Publish broadcasts a log line to all active subscribers for deploymentID without blocking.
func (b *LogBroker) Publish(deploymentID int64, line string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	set := b.subs[deploymentID]
	for ch := range set {
		select {
		case ch <- line:
		default:
			// Drop oldest consumer lag rather than blocking the deployment runner.
		}
	}
}

// Close closes and removes all subscriber channels for deploymentID.
func (b *LogBroker) Close(deploymentID int64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	set, ok := b.subs[deploymentID]
	if !ok {
		return
	}
	for ch := range set {
		close(ch)
	}
	delete(b.subs, deploymentID)
}

// DeploymentLogger writes deployment log lines to disk and broadcasts them via LogBroker.
type DeploymentLogger struct {
	deploymentID int64
	file         *os.File
	broker       *LogBroker
	mu           sync.Mutex
}

// NewDeploymentLogger opens logPath for append-only logging and attaches to broker.
func NewDeploymentLogger(deploymentID int64, logPath string, broker *LogBroker) (*DeploymentLogger, error) {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
	if err != nil {
		return nil, fmt.Errorf("open deployment log %q: %w", logPath, err)
	}
	return &DeploymentLogger{
		deploymentID: deploymentID,
		file:         f,
		broker:       broker,
	}, nil
}

// Log writes one line to the historical log file and publishes it to live subscribers.
func (l *DeploymentLogger) Log(line string) {
	ts := time.Now().UTC().Format(time.RFC3339)
	formatted := fmt.Sprintf("[%s] %s", ts, line)

	l.mu.Lock()
	if l.file != nil {
		_, _ = fmt.Fprintln(l.file, formatted)
	}
	l.mu.Unlock()

	if l.broker != nil {
		l.broker.Publish(l.deploymentID, formatted)
	}
}

// Logf formats and logs a line.
func (l *DeploymentLogger) Logf(format string, args ...any) {
	l.Log(fmt.Sprintf(format, args...))
}

// Close closes the underlying log file and broker channels for this deployment.
func (l *DeploymentLogger) Close() error {
	l.mu.Lock()
	var err error
	if l.file != nil {
		err = l.file.Close()
		l.file = nil
	}
	l.mu.Unlock()

	if l.broker != nil {
		l.broker.Close(l.deploymentID)
	}
	return err
}
