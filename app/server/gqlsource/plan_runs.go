package gqlsource

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// PlanRunsAvailable reports whether the live schema carries the PlanRuns
// table: the plan-run history exists only once the server's vocabulary has
// converged it. Any failure reads as absent, so the page hides its Runs
// section instead of surfacing a query error against a table that is not
// there yet — the same gate the chat header uses for Tickets.description.
func PlanRunsAvailable(endpoint, apiKey string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	data, err := doGraphQL(ctx, &http.Client{Timeout: defaultTimeout}, endpoint, apiKey,
		`{ __type(name: "PlanRuns") { name } }`, nil)
	if err != nil {
		return false
	}
	var resp struct {
		Type *struct {
			Name string `json:"name"`
		} `json:"__type"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return false
	}
	return resp.Type != nil && resp.Type.Name != ""
}
