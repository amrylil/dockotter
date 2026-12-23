// Package uploads receives image tarballs, whole or in chunks, and deploys them.
package uploads

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/config"
	"github.com/amrylil/dockpilot/internal/crypto"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
)

// Service stores uploaded images and starts their deployment, which deletes them again.
type Service struct {
	dir      string
	runner   *runner.Manager
	sessions *sessionStore
}

// NewService returns a Service.
func NewService(cfg *config.Config, run *runner.Manager) *Service {
	return &Service{dir: filepath.Join(cfg.DataDir, "uploads"), runner: run, sessions: newSessionStore()}
}

// Upload stores the image in body and deploys it.
func (s *Service) Upload(ctx context.Context, project *db.Project, filename string, body io.Reader) (*db.Deployment, error) {
	ext, ok := tarExtension(filename)
	if !ok {
		return nil, apperr.Invalid("uploaded file must have .tar or .tar.gz extension")
	}
	if err := os.MkdirAll(s.dir, 0o750); err != nil {
		return nil, apperr.Internal("failed to prepare uploads directory", err)
	}
	id, err := crypto.RandomHex(12)
	if err != nil {
		return nil, apperr.Internal("failed to generate upload identifier", err)
	}
	path := s.tarPath(project.ID, id, ext)
	size, err := writeFile(path, body)
	if err != nil {
		_ = os.Remove(path)
		return nil, apperr.Internal("failed writing uploaded tarball", err)
	}
	if size == 0 {
		_ = os.Remove(path)
		return nil, apperr.Invalid("uploaded file is empty")
	}
	return s.deploy(ctx, project.ID, path)
}

// InitInput announces a chunked upload.
type InitInput struct {
	Filename    string `json:"filename"`
	TotalSize   int64  `json:"total_size"`
	TotalChunks int    `json:"total_chunks"`
}

// Init starts a chunked upload and returns its ID.
func (s *Service) Init(project *db.Project, in InitInput) (string, error) {
	ext, err := checkInit(in)
	if err != nil {
		return "", err
	}
	id, err := crypto.RandomHex(16)
	if err != nil {
		return "", apperr.Internal("failed to generate upload_id", err)
	}
	dir := filepath.Join(s.dir, "chunks", id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", apperr.Internal("failed to create chunk staging directory", err)
	}
	s.sessions.put(id, &session{
		projectID:   project.ID,
		ext:         ext,
		totalSize:   in.TotalSize,
		totalChunks: in.TotalChunks,
		dir:         dir,
		received:    make(map[int]bool, in.TotalChunks),
	})
	return id, nil
}

// Progress tells how far a chunked upload is.
type Progress struct {
	Received, Total int
}

// Chunk stores one chunk. Sending it again replaces it.
func (s *Service) Chunk(projectID int64, uploadID string, index int, body io.Reader) (Progress, error) {
	sess, err := s.session(projectID, uploadID)
	if err != nil {
		return Progress{}, err
	}
	if index < 0 || index >= sess.totalChunks {
		return Progress{}, apperr.Invalid("invalid chunk index")
	}
	path := chunkPath(sess, index)
	size, err := writeFile(path, body)
	if err != nil {
		_ = os.Remove(path)
		return Progress{}, apperr.Invalid("failed to read chunk: " + err.Error())
	}
	if size == 0 {
		_ = os.Remove(path)
		return Progress{}, apperr.Invalid("chunk body cannot be empty")
	}
	return Progress{Received: sess.markReceived(index), Total: sess.totalChunks}, nil
}

// MissingChunksError refuses to complete an upload.
type MissingChunksError struct {
	Missing []int
}

func (e *MissingChunksError) Error() string { return "missing chunks" }

// Complete joins the chunks of an upload and deploys the image.
func (s *Service) Complete(ctx context.Context, projectID int64, uploadID string) (*db.Deployment, error) {
	sess, err := s.session(projectID, uploadID)
	if err != nil {
		return nil, err
	}
	if missing := sess.missing(); len(missing) > 0 {
		return nil, &MissingChunksError{Missing: missing}
	}

	path := s.tarPath(projectID, uploadID, sess.ext)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return nil, apperr.Internal("failed to create assembled tarball", err)
	}
	size, err := joinChunks(out, sess)
	if err != nil {
		_ = os.Remove(path)
		return nil, apperr.Internal("failed to assemble chunks: "+err.Error(), err)
	}
	if sess.totalSize > 0 && size != sess.totalSize {
		_ = os.Remove(path)
		return nil, apperr.Invalid(fmt.Sprintf("assembled size %d does not match expected total_size %d", size, sess.totalSize))
	}
	s.sessions.delete(uploadID)
	_ = os.RemoveAll(sess.dir)
	return s.deploy(ctx, projectID, path)
}

func (s *Service) session(projectID int64, uploadID string) (*session, error) {
	sess, ok := s.sessions.get(uploadID)
	if !ok || sess.projectID != projectID {
		return nil, apperr.NotFound("upload session not found")
	}
	return sess, nil
}

func (s *Service) tarPath(projectID int64, id, ext string) string {
	return filepath.Join(s.dir, fmt.Sprintf("upload-%d-%s%s", projectID, id, ext))
}

// deploy starts the deployment of the image at path, or deletes the image.
func (s *Service) deploy(ctx context.Context, projectID int64, path string) (*db.Deployment, error) {
	d, err := s.runner.Enqueue(ctx, runner.DeployRequest{ProjectID: projectID, TriggerType: "upload", TarPath: path})
	if err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return d, nil
}

func chunkPath(s *session, index int) string {
	return filepath.Join(s.dir, fmt.Sprintf("chunk-%06d.part", index))
}

// joinChunks writes all chunks of s to out, closes it, and returns its size.
func joinChunks(out *os.File, s *session) (int64, error) {
	defer func() { _ = out.Close() }()
	var size int64
	for i := range s.totalChunks {
		chunk, err := os.Open(chunkPath(s, i))
		if err != nil {
			return size, err
		}
		n, err := io.Copy(out, chunk)
		_ = chunk.Close()
		if err != nil {
			return size, err
		}
		size += n
	}
	return size, out.Sync()
}

func writeFile(path string, r io.Reader) (int64, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	n, err := io.CopyBuffer(f, r, make([]byte, 512*1024))
	if err != nil {
		return n, err
	}
	return n, f.Sync()
}
