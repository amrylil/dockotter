package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
)

const maxChunkSizeBytes = 95 << 20 // 95 MiB (stays safely below Cloudflare's 100 MB limit)

type chunkUploadSession struct {
	UploadID    string
	ProjectID   int64
	Filename    string
	Ext         string
	TotalSize   int64
	TotalChunks int
	Dir         string
	Received    map[int]bool
	CreatedAt   time.Time
	mu          sync.Mutex
}

type chunkUploadStore struct {
	mu       sync.Mutex
	sessions map[string]*chunkUploadSession
}

func newChunkUploadStore() *chunkUploadStore {
	return &chunkUploadStore{
		sessions: make(map[string]*chunkUploadSession),
	}
}

func (st *chunkUploadStore) put(sess *chunkUploadSession) {
	st.mu.Lock()
	st.sessions[sess.UploadID] = sess
	st.mu.Unlock()
}

func (st *chunkUploadStore) get(uploadID string) (*chunkUploadSession, bool) {
	st.mu.Lock()
	sess, ok := st.sessions[uploadID]
	st.mu.Unlock()
	return sess, ok
}

func (st *chunkUploadStore) delete(uploadID string) {
	st.mu.Lock()
	delete(st.sessions, uploadID)
	st.mu.Unlock()
}

type initChunkUploadRequest struct {
	Filename    string `json:"filename"`
	TotalSize   int64  `json:"total_size"`
	TotalChunks int    `json:"total_chunks"`
}

func (s *Server) handleUploadImage(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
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
	if project.DeployMode != "upload" {
		writeError(w, http.StatusBadRequest, "upload-image requires project deploy_mode=upload")
		return
	}

	uploadsDir := filepath.Join(s.cfg.DataDir, "uploads")
	if err := os.MkdirAll(uploadsDir, 0o750); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare uploads directory")
		return
	}

	randID, err := generateRandomHex(12)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate upload identifier")
		return
	}

	var tarPath string
	var bytesWritten int64
	contentType := strings.ToLower(r.Header.Get("Content-Type"))

	if strings.HasPrefix(contentType, "multipart/form-data") {
		mr, err := r.MultipartReader()
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid multipart upload stream")
			return
		}
		var found bool
		for {
			part, partErr := mr.NextPart()
			if errors.Is(partErr, io.EOF) {
				break
			}
			if partErr != nil {
				writeError(w, http.StatusBadRequest, "failed reading multipart stream")
				return
			}
			if part.FormName() == "file" || part.FileName() != "" {
				ext, ok := tarExtension(part.FileName())
				if !ok {
					_ = part.Close()
					writeError(w, http.StatusBadRequest, "uploaded file must have .tar or .tar.gz extension")
					return
				}
				tarPath = filepath.Join(uploadsDir, fmt.Sprintf("upload-%d-%s%s", project.ID, randID, ext))
				n, copyErr := streamReaderToFile(part, tarPath)
				_ = part.Close()
				if copyErr != nil {
					_ = os.Remove(tarPath)
					writeError(w, http.StatusInternalServerError, "failed writing uploaded tarball")
					return
				}
				bytesWritten = n
				found = true
				break
			}
			_ = part.Close()
		}
		if !found {
			writeError(w, http.StatusBadRequest, "multipart field 'file' is required")
			return
		}
	} else {
		filename := r.URL.Query().Get("filename")
		if filename == "" {
			filename = r.Header.Get("X-Filename")
		}
		ext := ".tar"
		if filename != "" {
			parsedExt, ok := tarExtension(filename)
			if !ok {
				writeError(w, http.StatusBadRequest, "uploaded file must have .tar or .tar.gz extension")
				return
			}
			ext = parsedExt
		}
		tarPath = filepath.Join(uploadsDir, fmt.Sprintf("upload-%d-%s%s", project.ID, randID, ext))
		n, copyErr := streamReaderToFile(r.Body, tarPath)
		if copyErr != nil {
			_ = os.Remove(tarPath)
			writeError(w, http.StatusInternalServerError, "failed writing uploaded tarball")
			return
		}
		bytesWritten = n
	}

	if bytesWritten == 0 {
		_ = os.Remove(tarPath)
		writeError(w, http.StatusBadRequest, "uploaded file is empty")
		return
	}

	dep, err := s.runner.Enqueue(r.Context(), runner.DeployRequest{
		ProjectID:   project.ID,
		TriggerType: "upload",
		TarPath:     tarPath,
	})
	if err != nil {
		_ = os.Remove(tarPath)
		writeError(w, http.StatusInternalServerError, "failed to enqueue upload deployment")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"deployment": dep,
	})
}

func (s *Server) handleUploadImageInit(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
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
	if project.DeployMode != "upload" {
		writeError(w, http.StatusBadRequest, "chunked upload requires project deploy_mode=upload")
		return
	}

	var req initChunkUploadRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request payload")
		return
	}

	ext, ok := tarExtension(req.Filename)
	if !ok {
		writeError(w, http.StatusBadRequest, "filename must end with .tar or .tar.gz")
		return
	}
	if req.TotalChunks < 1 || req.TotalChunks > 1000 {
		writeError(w, http.StatusBadRequest, "total_chunks must be between 1 and 1000")
		return
	}
	if req.TotalSize < 0 {
		writeError(w, http.StatusBadRequest, "total_size cannot be negative")
		return
	}

	uploadID, err := generateRandomHex(16)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate upload_id")
		return
	}

	chunkDir := filepath.Join(s.cfg.DataDir, "uploads", "chunks", uploadID)
	if err := os.MkdirAll(chunkDir, 0o750); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create chunk staging directory")
		return
	}

	sess := &chunkUploadSession{
		UploadID:    uploadID,
		ProjectID:   project.ID,
		Filename:    filepath.Base(req.Filename),
		Ext:         ext,
		TotalSize:   req.TotalSize,
		TotalChunks: req.TotalChunks,
		Dir:         chunkDir,
		Received:    make(map[int]bool, req.TotalChunks),
		CreatedAt:   time.Now().UTC(),
	}
	s.uploads.put(sess)

	writeJSON(w, http.StatusCreated, map[string]any{
		"upload_id":    uploadID,
		"total_chunks": req.TotalChunks,
	})
}

func (s *Server) handleUploadImageChunk(w http.ResponseWriter, r *http.Request) {
	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	uploadID := chi.URLParam(r, "uploadId")
	sess, ok := s.uploads.get(uploadID)
	if !ok || sess.ProjectID != projectID {
		writeError(w, http.StatusNotFound, "upload session not found")
		return
	}

	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil || index < 0 || index >= sess.TotalChunks {
		writeError(w, http.StatusBadRequest, "invalid chunk index")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxChunkSizeBytes)
	chunkPath := filepath.Join(sess.Dir, fmt.Sprintf("chunk-%06d.part", index))
	n, err := streamReaderToFile(r.Body, chunkPath)
	if err != nil {
		_ = os.Remove(chunkPath)
		writeError(w, http.StatusBadRequest, "failed to read chunk: "+err.Error())
		return
	}
	if n == 0 {
		_ = os.Remove(chunkPath)
		writeError(w, http.StatusBadRequest, "chunk body cannot be empty")
		return
	}

	sess.mu.Lock()
	sess.Received[index] = true
	receivedCount := len(sess.Received)
	sess.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"upload_id":       uploadID,
		"index":           index,
		"received_chunks": receivedCount,
		"total_chunks":    sess.TotalChunks,
	})
}

func (s *Server) handleUploadImageComplete(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		writeError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, err := parseIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid project id")
		return
	}

	uploadID := chi.URLParam(r, "uploadId")
	sess, ok := s.uploads.get(uploadID)
	if !ok || sess.ProjectID != projectID {
		writeError(w, http.StatusNotFound, "upload session not found")
		return
	}

	sess.mu.Lock()
	var missing []int
	for i := 0; i < sess.TotalChunks; i++ {
		if !sess.Received[i] {
			missing = append(missing, i)
		}
	}
	sess.mu.Unlock()

	if len(missing) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":          "missing chunks",
			"missing_chunks": missing,
		})
		return
	}

	tarPath := filepath.Join(s.cfg.DataDir, "uploads", fmt.Sprintf("upload-%d-%s%s", projectID, uploadID, sess.Ext))
	outFile, err := os.OpenFile(tarPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create assembled tarball")
		return
	}

	buf := make([]byte, 1024*1024)
	var assembledSize int64
	assembleErr := func() error {
		defer func() { _ = outFile.Close() }()
		for i := 0; i < sess.TotalChunks; i++ {
			chunkPath := filepath.Join(sess.Dir, fmt.Sprintf("chunk-%06d.part", i))
			cf, openErr := os.Open(chunkPath)
			if openErr != nil {
				return openErr
			}
			n, copyErr := io.CopyBuffer(outFile, cf, buf)
			_ = cf.Close()
			if copyErr != nil {
				return copyErr
			}
			assembledSize += n
		}
		return outFile.Sync()
	}()
	if assembleErr != nil {
		_ = os.Remove(tarPath)
		writeError(w, http.StatusInternalServerError, "failed to assemble chunks: "+assembleErr.Error())
		return
	}

	if sess.TotalSize > 0 && assembledSize != sess.TotalSize {
		_ = os.Remove(tarPath)
		writeError(w, http.StatusBadRequest, fmt.Sprintf("assembled size %d does not match expected total_size %d", assembledSize, sess.TotalSize))
		return
	}

	s.uploads.delete(uploadID)
	_ = os.RemoveAll(sess.Dir)

	dep, err := s.runner.Enqueue(r.Context(), runner.DeployRequest{
		ProjectID:   projectID,
		TriggerType: "upload",
		TarPath:     tarPath,
	})
	if err != nil {
		_ = os.Remove(tarPath)
		writeError(w, http.StatusInternalServerError, "failed to enqueue chunked upload deployment")
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]any{
		"deployment": dep,
	})
}

func tarExtension(filename string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(filename))
	switch {
	case strings.HasSuffix(lower, ".tar.gz"):
		return ".tar.gz", true
	case strings.HasSuffix(lower, ".tgz"):
		return ".tar.gz", true
	case strings.HasSuffix(lower, ".tar"):
		return ".tar", true
	default:
		return "", false
	}
}

func streamReaderToFile(r io.Reader, destPath string) (int64, error) {
	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()

	buf := make([]byte, 512*1024)
	n, err := io.CopyBuffer(f, r, buf)
	if err != nil {
		return n, err
	}
	if err := f.Sync(); err != nil {
		return n, err
	}
	return n, nil
}
