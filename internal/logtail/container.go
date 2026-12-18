package logtail

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"

	"github.com/docker/docker/api/types/container"
	dockerclient "github.com/docker/docker/client"
	"github.com/docker/docker/pkg/stdcopy"

	"github.com/amrylil/dockpilot/internal/docker"
)

var (
	// ErrContainerNotFound indicates the target container does not exist.
	ErrContainerNotFound = errors.New("container not found")
	// ErrContainerForbidden indicates the container does not belong to the requested project slug.
	ErrContainerForbidden = errors.New("container does not belong to project")
)

// StreamContainerLogs streams logs from a Docker container belonging to projectSlug.
func StreamContainerLogs(ctx context.Context, cli *docker.Client, projectSlug, containerID string, opts Options, onEvent func(LogEvent)) error {
	if cli == nil || cli.Raw() == nil {
		return errors.New("docker client unavailable")
	}

	rawCli := cli.Raw()
	inspect, err := rawCli.ContainerInspect(ctx, containerID)
	if err != nil {
		if dockerclient.IsErrNotFound(err) {
			return ErrContainerNotFound
		}
		return fmt.Errorf("inspect container %q: %w", containerID, err)
	}

	if inspect.Config == nil || inspect.Config.Labels["com.docker.compose.project"] != projectSlug {
		return ErrContainerForbidden
	}

	tail := opts.Tail
	if tail <= 0 {
		tail = 200
	}

	reader, err := rawCli.ContainerLogs(ctx, containerID, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
		Follow:     opts.Follow,
		Timestamps: true,
		Tail:       strconv.Itoa(tail),
	})
	if err != nil {
		return fmt.Errorf("open container logs for %q: %w", containerID, err)
	}

	var closeOnce sync.Once
	closeReader := func() {
		closeOnce.Do(func() {
			_ = reader.Close()
		})
	}
	defer closeReader()

	doneWatch := make(chan struct{})
	defer close(doneWatch)
	go func() {
		select {
		case <-ctx.Done():
			closeReader()
		case <-doneWatch:
		}
	}()

	var emitMu sync.Mutex
	emit := func(line, stream string) {
		ev := ParsePlainLine(line, stream)
		if MatchesFilter(ev, opts) && onEvent != nil {
			emitMu.Lock()
			onEvent(ev)
			emitMu.Unlock()
		}
	}

	if inspect.Config.Tty {
		scanLines(reader, func(line string) {
			emit(line, "stdout")
		})
		return nil
	}

	outR, outW := io.Pipe()
	errR, errW := io.Pipe()

	var wg sync.WaitGroup
	wg.Add(3)

	var copyErr error
	go func() {
		defer wg.Done()
		defer func() {
			_ = outW.Close()
			_ = errW.Close()
		}()
		_, copyErr = stdcopy.StdCopy(outW, errW, reader)
	}()

	go func() {
		defer wg.Done()
		defer func() { _ = outR.Close() }()
		scanLines(outR, func(line string) {
			emit(line, "stdout")
		})
	}()

	go func() {
		defer wg.Done()
		defer func() { _ = errR.Close() }()
		scanLines(errR, func(line string) {
			emit(line, "stderr")
		})
	}()

	wg.Wait()
	if ctx.Err() != nil {
		return nil
	}
	if copyErr != nil && !errors.Is(copyErr, io.EOF) {
		return copyErr
	}
	return nil
}

func scanLines(r io.Reader, handle func(line string)) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		handle(scanner.Text())
	}
}
