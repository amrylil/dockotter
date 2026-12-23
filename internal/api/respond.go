package api

import (
	"net/http"

	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/httpx"
)

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error, fallback string, cases ...httpx.Case) {
	httpx.Fail(s.logger, w, r, err, fallback, cases...)
}

// loadProject loads the project of the {id} parameter, writing the error response itself when it
// fails.
func (s *Server) loadProject(w http.ResponseWriter, r *http.Request) (*db.Project, bool) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return nil, false
	}
	project, err := s.projects.Get(r.Context(), id)
	if err != nil {
		s.fail(w, r, err, "failed to load project")
		return nil, false
	}
	return project, true
}

// requireProject resolves the {id} parameter to a project that exists, writing the error response
// itself when it fails.
func (s *Server) requireProject(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := httpx.ReadID(w, r, "project")
	if !ok {
		return 0, false
	}
	if err := s.projects.Exists(r.Context(), id); err != nil {
		s.fail(w, r, err, "failed to verify project")
		return 0, false
	}
	return id, true
}
