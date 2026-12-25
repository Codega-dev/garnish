//go:build integration

package ticketsource

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/server/gql"
)

// TestTicketSourceLive loads one existing ticket's comments from a running
// dev omni (OMNI_URL, default http://localhost:8080/query) with OMNI_API_KEY or the stored
// garnish API key. Run: go test -tags integration -run TestTicketSourceLive -v ./app/discussion/ticketsource/
func TestTicketSourceLive(t *testing.T) {
	url := os.Getenv("OMNI_URL")
	if url == "" {
		url = "http://localhost:8080/query"
	}
	key := os.Getenv("OMNI_API_KEY")
	if key == "" {
		key = appsettings.Load().DataToken()
	}
	c := gql.New(url, key)
	raw, err := c.Execute(context.Background(), `{ ticketComments(limit:1) { ticketId } }`, nil)
	if err != nil {
		t.Skipf("dev omni unreachable or unauthenticated: %v", err)
	}
	var out struct {
		Rows []struct {
			TicketID string `json:"ticketId"`
		} `json:"ticketComments"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Rows) == 0 {
		t.Skip("no ticket with comments on the dev server")
	}
	src := NewTicketSource(Config{Endpoint: url, APIKey: key, TicketID: out.Rows[0].TicketID})
	got := pageAll(t, src)
	t.Logf("ticket %s: %d comments loaded", out.Rows[0].TicketID, len(got))
	if len(got) == 0 {
		t.Fatal("no comments loaded")
	}
}
