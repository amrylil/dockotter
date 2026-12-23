package deployments

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
	"github.com/amrylil/dockpilot/internal/runner"
)

func TestParsePage(t *testing.T) {
	for query, want := range map[string]Page{
		"":                    {Limit: 20},
		"limit=5&offset=10":   {Limit: 5, Offset: 10},
		"limit=1000&offset=0": {Limit: 100},
	} {
		q, _ := url.ParseQuery(query)
		if got, err := parsePage(q); err != nil || got != want {
			t.Errorf("parsePage(%q) = %+v, %v", query, got, err)
		}
	}
	for _, query := range []string{"limit=0", "limit=x", "offset=-1", "offset=x"} {
		q, _ := url.ParseQuery(query)
		if _, err := parsePage(q); err == nil {
			t.Errorf("parsePage(%q) accepted the query", query)
		}
	}
}

func TestCheckRollback(t *testing.T) {
	if err := checkRollback(&db.Deployment{ProjectID: 1, Status: "success"}, 1); err != nil {
		t.Fatal(err)
	}
	if checkRollback(&db.Deployment{ProjectID: 2, Status: "success"}, 1) == nil {
		t.Error("accepted the deployment of another project")
	}
	if checkRollback(&db.Deployment{ProjectID: 1, Status: "failed"}, 1) == nil {
		t.Error("accepted a failed deployment")
	}
}

func TestStartError(t *testing.T) {
	if StartError(nil) != nil {
		t.Fatal("no error became one")
	}
	for _, tc := range []struct {
		err  error
		kind apperr.Kind
	}{
		{db.ErrNotFound, apperr.KindNotFound},
		{fmt.Errorf("%w: no tag", runner.ErrInvalidDeployRequest), apperr.KindInvalid},
		{runner.ErrNothingToRetry, apperr.KindConflict},
	} {
		var got *apperr.Error
		if !errors.As(StartError(tc.err), &got) || got.Kind != tc.kind {
			t.Errorf("StartError(%v) = %v", tc.err, got)
		}
	}
}
