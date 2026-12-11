package gqlsource

import (
	"net/http"
	"strings"
	"testing"
)

// The Runs section keys off the PlanRuns type being present: a type means
// the history table exists, null means mci has not converged it yet.
func TestPlanRunsAvailable_ReadsTheIntrospectedType(t *testing.T) {
	var gotQuery string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		gotQuery = req.Query
		return `{"data":{"__type":{"name":"PlanRuns"}}}`, 200
	})
	if !PlanRunsAvailable(srv.URL, "") {
		t.Error("PlanRunsAvailable = false, want true when the type exists")
	}
	if !strings.Contains(gotQuery, `__type(name: "PlanRuns")`) {
		t.Errorf("query = %q, want an introspection of PlanRuns", gotQuery)
	}
}

func TestPlanRunsAvailable_MissingTypeOrFailureReadsAbsent(t *testing.T) {
	absent := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return `{"data":{"__type":null}}`, 200
	})
	if PlanRunsAvailable(absent.URL, "") {
		t.Error("PlanRunsAvailable = true for a null type, want false")
	}
	broken := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return `boom`, 500
	})
	if PlanRunsAvailable(broken.URL, "") {
		t.Error("PlanRunsAvailable = true on a server error, want false")
	}
}
