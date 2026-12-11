package gqlsource

import (
	"net/http"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/inputs"
)

// TestStringAdapterFeedsComboBox is the end-to-end integration test the
// data-layer plan calls for: a gqlsource.Source served by a fake GraphQL
// server is wrapped with a StringAdapter and bound to a ComboBox. The
// test asserts the combobox's options populate from the live source.
func TestStringAdapterFeedsComboBox(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		rows := `{"id":"u1","email":"alice@example.com"},` +
			`{"id":"u2","email":"bob@example.com"},` +
			`{"id":"u3","email":"carol@example.com"}`
		return listJSON("users", rows), 200
	})
	src := New(Config{Endpoint: srv.URL, Query: "users", Eager: true, Fields: []Field{
		{Name: "email", Column: inputs.TreeColumn{Title: "Email"}},
	}})
	adapter := NewStringAdapter(src)
	defer adapter.Close()

	cb := inputs.NewComboBox("cb-users", nil)
	cb.SetSource(adapter)

	// The Source fetches asynchronously and queues the result for Poll.
	// Poll on the adapter (which delegates to the Source) until options
	// arrive or we hit a timeout.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		adapter.Poll()
		if len(cb.Options()) == 3 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	got := cb.Options()
	if len(got) != 3 {
		t.Fatalf("expected 3 options, got %d: %v", len(got), got)
	}
	want := []string{"alice@example.com", "bob@example.com", "carol@example.com"}
	for i, w := range want {
		if got[i] != w {
			t.Errorf("options[%d] = %q, want %q", i, got[i], w)
		}
	}
}
