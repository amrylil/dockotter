package httpx

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
)

func TestFail(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	cases := []Case{NotFound("project"), {db.ErrWorkDirInUse, http.StatusConflict, ""}}

	for _, tc := range []struct {
		err     error
		status  int
		message string
		logged  bool
	}{
		{fmt.Errorf("get: %w", db.ErrNotFound), http.StatusNotFound, "project not found", false},
		{db.ErrWorkDirInUse, http.StatusConflict, db.ErrWorkDirInUse.Error(), false},
		{fmt.Errorf("save: %w", apperr.Conflict("name is taken")), http.StatusConflict, "name is taken", false},
		{apperr.Invalid("name is required"), http.StatusBadRequest, "name is required", false},
		{apperr.Unavailable("docker is off"), http.StatusServiceUnavailable, "docker is off", false},
		{apperr.Internal("failed to verify node", errors.New("disk is full")), http.StatusInternalServerError, "failed to verify node", true},
		{errors.New("disk is full"), http.StatusInternalServerError, "failed to load project", true},
	} {
		logs.Reset()
		rec := httptest.NewRecorder()
		Fail(logger, rec, httptest.NewRequest(http.MethodGet, "/api/projects/7?reveal=true", nil), tc.err, "failed to load project", cases...)
		if want := fmt.Sprintf("{\"error\":%q}\n", tc.message); rec.Code != tc.status || rec.Body.String() != want {
			t.Errorf("%v: got %d %s, want %d %s", tc.err, rec.Code, rec.Body, tc.status, want)
		}
		if got := strings.Contains(logs.String(), "disk is full") && strings.Contains(logs.String(), "path=/api/projects/7 "); got != tc.logged {
			t.Errorf("%v: logged=%v, want %v: %s", tc.err, got, tc.logged, logs.String())
		}
	}
}
