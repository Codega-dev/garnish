package gql_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"example.com/garnish/app/server/gql"
)

// fetchPathOp is a test BatchedOp matching FetchTicketPath in shape.
// The unbatched response is { "things": [{"id":"...", "path":"..."}] }.
type fetchPathOp struct{ ID string }

func (o fetchPathOp) GraphQL() string {
	return `query($id:ID!){ things(filter:{id:$id}, limit:1){ id path } }`
}
func (o fetchPathOp) Vars() map[string]any { return map[string]any{"id": o.ID} }
func (o fetchPathOp) BatchKey() any        { return o.ID }
func (o fetchPathOp) BatchedGraphQL(keys []any) (string, map[string]any) {
	ids := make([]string, len(keys))
	for i, k := range keys {
		ids[i], _ = k.(string)
	}
	return `query($ids:[ID!]!){ things(filter:{id:{_in:$ids}}){ id path } }`,
		map[string]any{"ids": ids}
}
func (o fetchPathOp) ProjectInto(raw json.RawMessage, key any) (json.RawMessage, error) {
	return gql.ProjectByField(raw, "things", "id", key)
}

type pathRow struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}
type pathResult struct {
	Things []pathRow `json:"things"`
}

// batchSrv returns one row per requested id from a fixed dataset.
// Tracks the number of POSTs received so tests can assert coalescing.
func batchSrv(t *testing.T, dataset map[string]string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(body, &req)
		// Accept either {id:$id} (un-batched) or {id:{_in:$ids}} (batched).
		var ids []string
		if v, ok := req.Variables["ids"].([]any); ok {
			for _, x := range v {
				if s, ok := x.(string); ok {
					ids = append(ids, s)
				}
			}
		} else if s, ok := req.Variables["id"].(string); ok {
			ids = []string{s}
		}
		var rows []map[string]string
		for _, id := range ids {
			if path, ok := dataset[id]; ok {
				rows = append(rows, map[string]string{"id": id, "path": path})
			}
		}
		body, _ = json.Marshal(map[string]any{
			"data": map[string]any{"things": rows},
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv, &count
}

// TestLoaderCoalesces verifies N concurrent calls fold into one HTTP POST.
func TestLoaderCoalesces(t *testing.T) {
	dataset := map[string]string{
		"a": "root.a", "b": "root.b", "c": "root.c", "d": "root.d", "e": "root.e",
	}
	srv, count := batchSrv(t, dataset)
	c := gql.New(srv.URL, "")
	// Stretch the window so the test goroutines all enqueue before flush.
	c.Loader.SetWindow(20 * time.Millisecond)

	var wg sync.WaitGroup
	results := make(map[string]string, len(dataset))
	var mu sync.Mutex
	for id := range dataset {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := gql.Run[pathResult](context.Background(), c, fetchPathOp{ID: id})
			if err != nil {
				t.Errorf("Run(%s) failed: %v", id, err)
				return
			}
			if len(res.Things) != 1 {
				t.Errorf("Run(%s): expected 1 row, got %d", id, len(res.Things))
				return
			}
			mu.Lock()
			results[res.Things[0].ID] = res.Things[0].Path
			mu.Unlock()
		}()
	}
	wg.Wait()

	if got := count.Load(); got != 1 {
		t.Fatalf("expected 1 HTTP POST, got %d", got)
	}
	for id, want := range dataset {
		if got := results[id]; got != want {
			t.Errorf("result for %s = %q, want %q", id, got, want)
		}
	}
}

// TestLoaderDedupes verifies duplicate keys in one window go on the wire once
// but every caller still receives an independent result.
func TestLoaderDedupes(t *testing.T) {
	dataset := map[string]string{"a": "root.a"}
	srv, count := batchSrv(t, dataset)
	c := gql.New(srv.URL, "")
	c.Loader.SetWindow(20 * time.Millisecond)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := gql.Run[pathResult](context.Background(), c, fetchPathOp{ID: "a"})
			if err != nil {
				t.Errorf("Run failed: %v", err)
				return
			}
			if len(res.Things) != 1 || res.Things[0].Path != "root.a" {
				t.Errorf("unexpected result: %#v", res)
			}
		}()
	}
	wg.Wait()

	if got := count.Load(); got != 1 {
		t.Fatalf("expected 1 HTTP POST, got %d", got)
	}
}

// TestLoaderBypassForNonBatched verifies non-BatchedOp calls bypass the loader
// and remain one-per-call.
func TestLoaderBypassForNonBatched(t *testing.T) {
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"ok":true}}`)
	}))
	t.Cleanup(srv.Close)

	c := gql.New(srv.URL, "")
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = gql.Run[struct {
				OK bool `json:"ok"`
			}](
				context.Background(), c, fixedOp{`{ok}`})
		}()
	}
	wg.Wait()
	if got := count.Load(); got != 3 {
		t.Fatalf("expected 3 POSTs (no batching), got %d", got)
	}
}

// TestLoaderMissingKeyReturnsEmpty verifies that when the batched response
// doesn't carry a row for a requester's key, the projected result is empty
// (not an error). Same shape as the unbatched op handing back limit:1 with
// no match.
func TestLoaderMissingKeyReturnsEmpty(t *testing.T) {
	dataset := map[string]string{"a": "root.a"} // no "missing"
	srv, _ := batchSrv(t, dataset)
	c := gql.New(srv.URL, "")
	c.Loader.SetWindow(5 * time.Millisecond)

	res, err := gql.Run[pathResult](context.Background(), c, fetchPathOp{ID: "missing"})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(res.Things) != 0 {
		t.Fatalf("expected empty result, got %#v", res)
	}
}

// TestProjectByFieldMatchesScalarKey verifies ProjectByField filters by id.
func TestProjectByFieldMatchesScalarKey(t *testing.T) {
	raw := json.RawMessage(`{"things":[{"id":"a","x":1},{"id":"b","x":2},{"id":"c","x":3}]}`)
	got, err := gql.ProjectByField(raw, "things", "id", "b")
	if err != nil {
		t.Fatalf("project failed: %v", err)
	}
	want := `{"things":[{"id":"b","x":2}]}`
	if string(got) != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

// TestProjectByFieldMultipleMatches verifies multiple rows with the same key
// (e.g. denormalised join output) all come through.
func TestProjectByFieldMultipleMatches(t *testing.T) {
	raw := json.RawMessage(`{"rows":[{"k":1,"v":"x"},{"k":1,"v":"y"},{"k":2,"v":"z"}]}`)
	got, err := gql.ProjectByField(raw, "rows", "k", 1)
	if err != nil {
		t.Fatalf("project failed: %v", err)
	}
	// Decoded back to confirm the shape (avoid whitespace dependence).
	var out struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(got, &out); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if len(out.Rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(out.Rows))
	}
}

// Ensure compile-time that fetchPathOp satisfies BatchedOp.
var _ gql.BatchedOp = fetchPathOp{}
var _ = fmt.Sprintf
