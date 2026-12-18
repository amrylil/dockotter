package api

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/executor"
	"github.com/amrylil/dockpilot/internal/logtail"
)

func parseLogOptions(r *http.Request, defaultTail int) (logtail.Options, error) {
	q := r.URL.Query()
	filter := strings.ToLower(strings.TrimSpace(q.Get("filter")))
	if filter == "" {
		filter = "all"
	}
	if filter != "all" && filter != "error" {
		return logtail.Options{}, errors.New("filter must be 'all' or 'error'")
	}

	tail := defaultTail
	if rawTail := strings.TrimSpace(q.Get("tail")); rawTail != "" {
		parsed, err := strconv.Atoi(rawTail)
		if err != nil || parsed <= 0 {
			return logtail.Options{}, errors.New("tail must be a positive integer")
		}
		if parsed > 5000 {
			parsed = 5000
		}
		tail = parsed
	}

	follow := true
	if rawFollow := strings.TrimSpace(q.Get("follow")); rawFollow != "" {
		parsed, err := strconv.ParseBool(rawFollow)
		if err != nil {
			return logtail.Options{}, errors.New("follow must be true or false")
		}
		follow = parsed
	}

	return logtail.Options{
		Filter: filter,
		Query:  q.Get("q"),
		Tail:   tail,
		Follow: follow,
	}, nil
}

func (s *Server) handleDeploymentLogStream(w http.ResponseWriter, r *http.Request) {
	depID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid deployment id")
		return
	}

	opts, err := parseLogOptions(r, 5000)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	dep, err := db.GetDeploymentByID(r.Context(), s.db, depID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "deployment not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load deployment")
		return
	}

	// Subscribe before reading backlog if deployment may still be active so no lines are dropped.
	var (
		subCh <-chan string
		unsub func()
	)
	if dep.Status == "pending" || dep.Status == "running" {
		if s.runner == nil {
			writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
			return
		}
		subCh, unsub = s.runner.Broker().Subscribe(dep.ID)
		defer unsub()
	}

	sw, err := newSSEWriter(w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	stopPing := sw.StartHeartbeat(r.Context(), defaultSSEHeartbeat)
	defer stopPing()

	backlogLines, readErr := readLogLinesFromFile(dep.LogFilePath)
	if readErr != nil && !os.IsNotExist(readErr) {
		_ = sw.SendEvent("error", map[string]string{"error": "failed to read deployment log file"})
		return
	}

	seenFromFile := make(map[string]int, len(backlogLines))
	for _, line := range backlogLines {
		seenFromFile[line]++
		ev := parseBuildLogLine(line)
		if logtail.MatchesFilter(ev, opts) {
			if sendErr := sw.SendEvent("log", ev); sendErr != nil {
				return
			}
		}
	}

	// Re-check deployment status in case it finished while reading the file.
	if dep.Status == "success" || dep.Status == "failed" || subCh == nil || !opts.Follow {
		_ = sw.SendEvent("done", map[string]any{
			"deployment_id": dep.ID,
			"status":        dep.Status,
		})
		return
	}

	if curDep, checkErr := db.GetDeploymentByID(r.Context(), s.db, dep.ID); checkErr == nil {
		if curDep.Status == "success" || curDep.Status == "failed" {
			extraLines, _ := readLogLinesFromFile(dep.LogFilePath)
			for i := len(backlogLines); i < len(extraLines); i++ {
				ev := parseBuildLogLine(extraLines[i])
				if logtail.MatchesFilter(ev, opts) {
					if sendErr := sw.SendEvent("log", ev); sendErr != nil {
						return
					}
				}
			}
			_ = sw.SendEvent("done", map[string]any{
				"deployment_id": curDep.ID,
				"status":        curDep.Status,
			})
			return
		}
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case line, ok := <-subCh:
			if !ok {
				finalStatus := dep.Status
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				if curDep, getErr := db.GetDeploymentByID(ctx, s.db, dep.ID); getErr == nil {
					finalStatus = curDep.Status
				}
				cancel()
				_ = sw.SendEvent("done", map[string]any{
					"deployment_id": dep.ID,
					"status":        finalStatus,
				})
				return
			}

			if cnt := seenFromFile[line]; cnt > 0 {
				if cnt == 1 {
					delete(seenFromFile, line)
				} else {
					seenFromFile[line] = cnt - 1
				}
				continue
			}
			if len(seenFromFile) > 0 {
				clear(seenFromFile)
			}

			ev := parseBuildLogLine(line)
			if logtail.MatchesFilter(ev, opts) {
				if sendErr := sw.SendEvent("log", ev); sendErr != nil {
					return
				}
			}
		}
	}
}

func (s *Server) handleContainerLogStream(w http.ResponseWriter, r *http.Request) {
	if s.exec == nil {
		writeError(w, http.StatusServiceUnavailable, "executor unavailable")
		return
	}

	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	containerID := strings.TrimSpace(chi.URLParam(r, "containerId"))
	if containerID == "" {
		writeError(w, http.StatusBadRequest, "containerId is required")
		return
	}

	opts, err := parseLogOptions(r, 200)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	project, err := db.GetProjectByID(r.Context(), s.db, projectID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load project")
		return
	}

	exec := s.execForNode(project.NodeID)
	containers, err := exec.ListContainers(r.Context(), project.Slug)
	if err != nil {
		if errors.Is(err, executor.ErrDockerUnavailable) {
			writeError(w, http.StatusServiceUnavailable, "docker engine unavailable")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to list project containers")
		return
	}

	resolvedID := ""
	for _, c := range containers {
		if c.ID == containerID || c.ShortID == containerID || c.Name == containerID {
			resolvedID = c.ID
			break
		}
	}
	if resolvedID == "" {
		writeError(w, http.StatusNotFound, "container not found for this project")
		return
	}

	sw, err := newSSEWriter(w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	stopPing := sw.StartHeartbeat(r.Context(), defaultSSEHeartbeat)
	defer stopPing()

	streamErr := exec.StreamContainerLogs(r.Context(), project.Slug, resolvedID, opts, func(ev logtail.LogEvent) {
		_ = sw.SendEvent("log", ev)
	})
	if streamErr != nil && r.Context().Err() == nil {
		_ = sw.SendEvent("error", map[string]string{"error": streamErr.Error()})
		return
	}
	if r.Context().Err() == nil {
		_ = sw.SendEvent("done", map[string]string{"status": "eof"})
	}
}

func (s *Server) handleAppLogStream(w http.ResponseWriter, r *http.Request) {
	if s.exec == nil {
		writeError(w, http.StatusServiceUnavailable, "executor unavailable")
		return
	}

	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	opts, err := parseLogOptions(r, 100)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	project, err := db.GetProjectByID(r.Context(), s.db, projectID)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "project not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load project")
		return
	}

	if strings.TrimSpace(project.CustomLogPath) == "" {
		writeError(w, http.StatusBadRequest, "custom_log_path is not configured for this project")
		return
	}

	validLogPath, err := validateAllowedPath(s.cfg.AllowedBaseDir, project.CustomLogPath)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid custom_log_path: "+err.Error())
		return
	}

	sw, err := newSSEWriter(w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	stopPing := sw.StartHeartbeat(r.Context(), defaultSSEHeartbeat)
	defer stopPing()

	streamErr := s.execForNode(project.NodeID).StreamFileLogs(r.Context(), validLogPath, project.LogParserType, opts, func(ev logtail.LogEvent) {
		_ = sw.SendEvent("log", ev)
	})
	if streamErr != nil && r.Context().Err() == nil {
		_ = sw.SendEvent("error", map[string]string{"error": streamErr.Error()})
		return
	}
	if r.Context().Err() == nil {
		_ = sw.SendEvent("done", map[string]string{"status": "eof"})
	}
}

func readLogLinesFromFile(path string) ([]string, error) {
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

func parseBuildLogLine(line string) logtail.LogEvent {
	ts := ""
	msg := line
	if strings.HasPrefix(line, "[") {
		if endIdx := strings.Index(line, "] "); endIdx > 1 && endIdx <= 40 {
			candidate := line[1:endIdx]
			if _, err := time.Parse(time.RFC3339Nano, candidate); err == nil {
				ts = candidate
				msg = line[endIdx+2:]
			}
		}
	}
	return logtail.LogEvent{
		Timestamp: ts,
		Stream:    "build",
		Message:   msg,
		IsError:   logtail.IsErrorLine(msg),
	}
}
