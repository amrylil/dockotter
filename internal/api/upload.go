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

	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/httpx"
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
		httpx.WriteError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	project, ok := s.loadProject(w, r)
	if !ok {
		return
	}
	if project.DeployMode != "upload" {
		httpx.WriteError(w, http.StatusBadRequest, "upload-image requires project deploy_mode=upload")
		return
	}

	uploadsDir := filepath.Join(s.cfg.DataDir, "uploads")
	if err := os.MkdirAll(uploadsDir, 0o750); err != nil {
		s.fail(w, r, err, "failed to prepare uploads directory")
		return
	}

	randID, err := crypto.RandomHex(12)
	if err != nil {
		s.fail(w, r, err, "failed to generate upload identifier")
		return
	}

	var tarPath string
	var bytesWritten int64
	contentType := strings.ToLower(r.Header.Get("Content-Type"))

	if strings.HasPrefix(contentType, "multipart/form-data") {
		mr, err := r.MultipartReader()
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid multipart upload stream")
			return
		}
		var found bool
		for {
			part, partErr := mr.NextPart()
			if errors.Is(partErr, io.EOF) {
				break
			}
			if partErr != nil {
				httpx.WriteError(w, http.StatusBadRequest, "failed reading multipart stream")
				return
			}
			if part.FormName() == "file" || part.FileName() != "" {
				ext, ok := tarExtension(part.FileName())
				if !ok {
					_ = part.Close()
					httpx.WriteError(w, http.StatusBadRequest, "uploaded file must have .tar or .tar.gz extension")
					return
				}
				tarPath = filepath.Join(uploadsDir, fmt.Sprintf("upload-%d-%s%s", project.ID, randID, ext))
				n, copyErr := streamReaderToFile(part, tarPath)
				_ = part.Close()
				if copyErr != nil {
					_ = os.Remove(tarPath)
					s.fail(w, r, copyErr, "failed writing uploaded tarball")
					return
				}
				bytesWritten = n
				found = true
				break
			}
			_ = part.Close()
		}
		if !found {
			httpx.WriteError(w, http.StatusBadRequest, "multipart field 'file' is required")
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
				httpx.WriteError(w, http.StatusBadRequest, "uploaded file must have .tar or .tar.gz extension")
				return
			}
			ext = parsedExt
		}
		tarPath = filepath.Join(uploadsDir, fmt.Sprintf("upload-%d-%s%s", project.ID, randID, ext))
		n, copyErr := streamReaderToFile(r.Body, tarPath)
		if copyErr != nil {
			_ = os.Remove(tarPath)
			s.fail(w, r, copyErr, "failed writing uploaded tarball")
			return
		}
		bytesWritten = n
	}

	if bytesWritten == 0 {
		_ = os.Remove(tarPath)
		httpx.WriteError(w, http.StatusBadRequest, "uploaded file is empty")
		return
	}

	dep, err := s.runner.Enqueue(r.Context(), runner.DeployRequest{
		ProjectID:   project.ID,
		TriggerType: "upload",
		TarPath:     tarPath,
	})
	if err != nil {
		_ = os.Remove(tarPath)
		s.fail(w, r, err, "failed to enqueue upload deployment")
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
		"deployment": dep,
	})
}

func (s *Server) handleUploadImageInit(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	project, ok := s.loadProject(w, r)
	if !ok {
		return
	}
	if project.DeployMode != "upload" {
		httpx.WriteError(w, http.StatusBadRequest, "chunked upload requires project deploy_mode=upload")
		return
	}

	var req initChunkUploadRequest
	if !httpx.ReadJSON(w, r, &req) {
		return
	}

	ext, ok := tarExtension(req.Filename)
	if !ok {
		httpx.WriteError(w, http.StatusBadRequest, "filename must end with .tar or .tar.gz")
		return
	}
	if req.TotalChunks < 1 || req.TotalChunks > 1000 {
		httpx.WriteError(w, http.StatusBadRequest, "total_chunks must be between 1 and 1000")
		return
	}
	if req.TotalSize < 0 {
		httpx.WriteError(w, http.StatusBadRequest, "total_size cannot be negative")
		return
	}

	uploadID, err := crypto.RandomHex(16)
	if err != nil {
		s.fail(w, r, err, "failed to generate upload_id")
		return
	}

	chunkDir := filepath.Join(s.cfg.DataDir, "uploads", "chunks", uploadID)
	if err := os.MkdirAll(chunkDir, 0o750); err != nil {
		s.fail(w, r, err, "failed to create chunk staging directory")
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

	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"upload_id":    uploadID,
		"total_chunks": req.TotalChunks,
	})
}

func (s *Server) handleUploadImageChunk(w http.ResponseWriter, r *http.Request) {
	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}

	uploadID := chi.URLParam(r, "uploadId")
	sess, ok := s.uploads.get(uploadID)
	if !ok || sess.ProjectID != projectID {
		httpx.WriteError(w, http.StatusNotFound, "upload session not found")
		return
	}

	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil || index < 0 || index >= sess.TotalChunks {
		httpx.WriteError(w, http.StatusBadRequest, "invalid chunk index")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxChunkSizeBytes)
	chunkPath := filepath.Join(sess.Dir, fmt.Sprintf("chunk-%06d.part", index))
	n, err := streamReaderToFile(r.Body, chunkPath)
	if err != nil {
		_ = os.Remove(chunkPath)
		httpx.WriteError(w, http.StatusBadRequest, "failed to read chunk: "+err.Error())
		return
	}
	if n == 0 {
		_ = os.Remove(chunkPath)
		httpx.WriteError(w, http.StatusBadRequest, "chunk body cannot be empty")
		return
	}

	sess.mu.Lock()
	sess.Received[index] = true
	receivedCount := len(sess.Received)
	sess.mu.Unlock()

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"upload_id":       uploadID,
		"index":           index,
		"received_chunks": receivedCount,
		"total_chunks":    sess.TotalChunks,
	})
}

func (s *Server) handleUploadImageComplete(w http.ResponseWriter, r *http.Request) {
	if s.runner == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "deployment runner unavailable")
		return
	}

	projectID, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return
	}

	uploadID := chi.URLParam(r, "uploadId")
	sess, ok := s.uploads.get(uploadID)
	if !ok || sess.ProjectID != projectID {
		httpx.WriteError(w, http.StatusNotFound, "upload session not found")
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
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{
			"error":          "missing chunks",
			"missing_chunks": missing,
		})
		return
	}

	tarPath := filepath.Join(s.cfg.DataDir, "uploads", fmt.Sprintf("upload-%d-%s%s", projectID, uploadID, sess.Ext))
	outFile, err := os.OpenFile(tarPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		s.fail(w, r, err, "failed to create assembled tarball")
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
		httpx.WriteError(w, http.StatusInternalServerError, "failed to assemble chunks: "+assembleErr.Error())
		return
	}

	if sess.TotalSize > 0 && assembledSize != sess.TotalSize {
		_ = os.Remove(tarPath)
		httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("assembled size %d does not match expected total_size %d", assembledSize, sess.TotalSize))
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
		s.fail(w, r, err, "failed to enqueue chunked upload deployment")
		return
	}

	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{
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
