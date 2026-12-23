package deployments

import (
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
)

// Page selects a part of a list.
type Page struct {
	Limit, Offset int
}

// parsePage reads the limit and offset of a query.
func parsePage(q url.Values) (Page, error) {
	page := Page{Limit: defaultPageSize}
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit <= 0 {
			return Page{}, apperr.Invalid("invalid limit query parameter")
		}
		page.Limit = min(limit, maxPageSize)
	}
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		offset, err := strconv.Atoi(raw)
		if err != nil || offset < 0 {
			return Page{}, apperr.Invalid("invalid offset query parameter")
		}
		page.Offset = offset
	}
	return page, nil
}

// checkRollback refuses to roll a project back to a deployment that cannot be repeated.
func checkRollback(to *db.Deployment, projectID int64) error {
	if to.ProjectID != projectID {
		return apperr.Invalid("target deployment does not belong to this project")
	}
	if to.Status != "success" {
		return apperr.Invalid("can only rollback to a successful deployment")
	}
	return nil
}

// StartError explains why the runner did not start any deployment.
func StartError(err error) error {
	switch {
	case errors.Is(err, db.ErrNotFound):
		return apperr.NotFound("project, release, or deployment not found")
	case errors.Is(err, runner.ErrInvalidDeployRequest):
		return apperr.Invalid(err.Error())
	case errors.Is(err, runner.ErrNothingToRetry):
		return apperr.Conflict(err.Error())
	default:
		return err
	}
}
