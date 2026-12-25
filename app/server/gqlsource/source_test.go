package gqlsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestSource_CreateAndDelete proves the generic write path the inline draft row
// and the ✕ use end to end: Create builds create<T>(input: <T>CreateInput!) from
// the list query field and returns the new id; Delete builds delete<T>(id).
func TestSource_CreateAndDelete(t *testing.T) {
	var createQuery, deleteQuery, updateQuery string
	var createVars, updateVars map[string]any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		switch {
		case strings.Contains(req.Query, "createPersons"):
			createQuery, createVars = req.Query, req.Variables
			return `{"data":{"createPersons":{"id":"p-9"}}}`, 200
		case strings.Contains(req.Query, "updatePersons"):
			updateQuery, updateVars = req.Query, req.Variables
			return `{"data":{"updatePersons":{"id":"p-9"}}}`, 200
		case strings.Contains(req.Query, "deletePersons"):
			deleteQuery = req.Query
			return `{"data":{"deletePersons":true}}`, 200
		}
		return `{"data":{}}`, 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "persons"})

	id, err := s.Create(context.Background(), map[string]any{"name": "Ada", "email": "ada@x.io"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if id != "p-9" {
		t.Errorf("Create returned id %q, want p-9", id)
	}
	if !strings.Contains(createQuery, "createPersons(input: $input)") || !strings.Contains(createQuery, "PersonsCreateInput!") {
		t.Errorf("create mutation shape wrong: %q", createQuery)
	}
	if in, _ := createVars["input"].(map[string]any); in["name"] != "Ada" || in["email"] != "ada@x.io" {
		t.Errorf("create input = %v, want name/email", createVars["input"])
	}

	if err := s.Update(context.Background(), "p-9", map[string]any{"email": "ada@new.io"}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !strings.Contains(updateQuery, "updatePersons(id: $id, input: $input)") || !strings.Contains(updateQuery, "PersonsUpdateInput!") {
		t.Errorf("update mutation shape wrong: %q", updateQuery)
	}
	if updateVars["id"] != "p-9" {
		t.Errorf("update id = %v, want p-9", updateVars["id"])
	}
	if in, _ := updateVars["input"].(map[string]any); in["email"] != "ada@new.io" {
		t.Errorf("update input = %v, want email", updateVars["input"])
	}

	if err := s.Delete(context.Background(), "p-9"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if !strings.Contains(deleteQuery, "deletePersons(id: $id)") {
		t.Errorf("delete mutation shape wrong: %q", deleteQuery)
	}
}

// TestFieldsFromColumns confirms the zip pairs each live column with its
// per-column field binding (Display[i]), carries the column through, and
// leaves a column with no binding (short Display) reading no field.
func TestFieldsFromColumns(t *testing.T) {
	cols := []inputs.TreeColumn{{Title: "A", Sizing: inputs.ColumnFixed, Width: 100}, {Title: "B"}, {Title: "C"}}
	got := FieldsFromColumns(cols, []string{"name", "email"})
	if len(got) != 3 {
		t.Fatalf("got %d fields, want one per column (3)", len(got))
	}
	if got[0].Name != "name" || got[0].Column.Title != "A" || got[0].Column.Width != 100 {
		t.Errorf("field 0 = %+v, want name bound to column A (width carried)", got[0])
	}
	if got[1].Name != "email" || got[1].Column.Title != "B" {
		t.Errorf("field 1 = %+v, want email bound to column B", got[1])
	}
	if got[2].Name != "" || got[2].Column.Title != "C" {
		t.Errorf("field 2 = %+v, want unbound column C kept with empty field", got[2])
	}
}

// gqlServer starts a test GraphQL server. respond receives the raw request
// and the decoded GraphQL body, and returns the JSON response body and the
// HTTP status to send.
func gqlServer(t *testing.T, respond func(*http.Request, gqlRequest) (string, int)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req gqlRequest
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &req)
		respBody, status := respond(r, req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(respBody))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// listJSON builds a GraphQL data response for one list page.
func listJSON(queryField, rows string) string {
	return fmt.Sprintf(`{"data":{"%s":[%s]}}`, queryField, rows)
}

// TestParseRetryAfter covers the Retry-After shapes doGraphQL honors:
// delta-seconds, HTTP dates, and the fallbacks (missing/unparseable/past
// all yield 0 so the caller uses its own backoff).
func TestParseRetryAfter(t *testing.T) {
	h := func(v string) http.Header {
		h := http.Header{}
		if v != "" {
			h.Set("Retry-After", v)
		}
		return h
	}
	if got := parseRetryAfter(h("5")); got != 5*time.Second {
		t.Errorf("seconds: got %v, want 5s", got)
	}
	future := time.Now().Add(30 * time.Second).UTC().Format(http.TimeFormat)
	if got := parseRetryAfter(h(future)); got <= 0 || got > 30*time.Second {
		t.Errorf("http-date: got %v, want ~30s", got)
	}
	for _, v := range []string{"", "soon", "-3"} {
		if got := parseRetryAfter(h(v)); got != 0 {
			t.Errorf("parseRetryAfter(%q) = %v, want 0", v, got)
		}
	}
}

// TestPage_RateLimitedParksFetches: a 429 parks the source — the first
// page surfaces a typed RateLimitedError, and pages while parked answer
// from memory without touching the network again.
func TestPage_RateLimitedParksFetches(t *testing.T) {
	hits := 0
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "__type") {
			return `{"data":{"__type":{"fields":[]}}}`, 200
		}
		hits++
		return `rate limit exceeded`, 429
	})
	s := New(Config{Endpoint: srv.URL, Query: "persons", Eager: true})

	var rl RateLimitedError
	if _, err := fetch(t, s, "", 0, 0); !errors.As(err, &rl) {
		t.Fatalf("first page err = %v, want RateLimitedError", err)
	}
	if hits != 1 {
		t.Fatalf("hits = %d, want exactly 1 network fetch", hits)
	}
	if _, err := fetch(t, s, "", 0, 0); !errors.As(err, &rl) {
		t.Fatalf("parked page err = %v, want RateLimitedError", err)
	}
	if hits != 1 {
		t.Fatalf("parked page hit the network: hits = %d, want 1", hits)
	}
}

// TestDoGraphQL_RateLimitedHonorsRetryAfter: a 429 with a Retry-After
// header surfaces as a typed error carrying the wait (the query limiter
// sends one; the fallback backoff covers servers that don't).
func TestDoGraphQL_RateLimitedHonorsRetryAfter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`rate limit exceeded`))
	}))
	t.Cleanup(srv.Close)
	_, err := doGraphQL(context.Background(), http.DefaultClient, srv.URL, "", `query { x }`, nil)
	var rl RateLimitedError
	if !errors.As(err, &rl) {
		t.Fatalf("err = %v, want RateLimitedError", err)
	}
	if rl.RetryAfter != 7*time.Second {
		t.Errorf("retryAfter = %v, want 7s", rl.RetryAfter)
	}
}

// fetch runs Page and waits for its asynchronous done callback. Source
// queues results for Poll (the UI-thread drain), so the helper Polls in
// a tight loop until the channel is satisfied or times out.
func fetch(t *testing.T, s *Source, parent inputs.RowKey, offset, limit int) (inputs.Page, error) {
	t.Helper()
	type result struct {
		page inputs.Page
		err  error
	}
	ch := make(chan result, 1)
	s.Page(parent, offset, limit, func(p inputs.Page, e error) { ch <- result{p, e} })
	deadline := time.After(5 * time.Second)
	tick := time.NewTicker(2 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case r := <-ch:
			return r.page, r.err
		case <-tick.C:
			s.Poll()
		case <-deadline:
			t.Fatal("Page did not invoke done within 5s")
			return inputs.Page{}, nil
		}
	}
}

func TestColumns(t *testing.T) {
	s := New(Config{Query: "users", Fields: []Field{
		{Name: "email", Column: inputs.TreeColumn{Title: "Email"}},
		{Name: "kind", Column: inputs.TreeColumn{Title: "Kind"}},
	}})
	cols := s.Columns()
	if len(cols) != 2 || cols[0].Title != "Email" || cols[1].Title != "Kind" {
		t.Fatalf("Columns = %+v", cols)
	}
}

// Columns advertised to a Tree carry the field binding: an empty binding
// takes the field's name (so funnel refs, row conditions and field reads
// are field-keyed on a bound tree), a hand-set one wins, and unbound
// columns stay unbound.
func TestColumnsBindsFields(t *testing.T) {
	s := New(Config{Query: "users", Fields: []Field{
		{Name: "email", Column: inputs.TreeColumn{Title: "Email"}},
		{Name: "kind", Column: inputs.TreeColumn{Title: "Kind", Field: "kind"}},
		{Name: "", Column: inputs.TreeColumn{Title: "Action"}},
	}})
	cols := s.Columns()
	if cols[0].Field != "email" {
		t.Errorf("email binding = %q, want the field name", cols[0].Field)
	}
	if cols[0].Title != "Email" {
		t.Errorf("email title = %q, want display chrome preserved", cols[0].Title)
	}
	if cols[1].Field != "kind" {
		t.Errorf("hand-set binding = %q, want it kept", cols[1].Field)
	}
	if cols[2].Field != "" {
		t.Errorf("unbound binding = %q, want empty", cols[2].Field)
	}
}

func TestChildrenFirstPage(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		rows := `{"id":"u1","email":"a@x.com"},` +
			`{"id":"u2","email":"b@x.com"}`
		return listJSON("users", rows), 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "users", Eager: true, Fields: []Field{
		{Name: "email", Column: inputs.TreeColumn{Title: "Email"}},
	}})
	page, err := fetch(t, s, "", 0, 0)
	if err != nil {
		t.Fatalf("Children: %v", err)
	}
	if page.Total != streamingTotal {
		t.Errorf("Total = %d, want %d", page.Total, streamingTotal)
	}
	if len(page.Items) != 2 {
		t.Fatalf("got %d rows, want 2", len(page.Items))
	}
	if page.Items[0].Key != "u1" {
		t.Errorf("row 0 key = %q", page.Items[0].Key)
	}
	if page.Items[0].Label != "a@x.com" {
		t.Errorf("row 0 label = %q", page.Items[0].Label)
	}
	if len(page.Items[0].Cells) != 1 {
		t.Errorf("row 0 has %d cells, want 1", len(page.Items[0].Cells))
	}
}

func TestChildrenPagingAdvancesOffset(t *testing.T) {
	var offsets []any
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "__type") {
			return `{"data":{"__type":{"fields":[]}}}`, 200
		}
		offsets = append(offsets, req.Variables["offset"])
		// First page returns a full page (PageSize=1 → 1 row) so the source
		// does not flag exhaustion; the second returns one final row.
		return listJSON("users", `{"id":"u1"}`), 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "users", Eager: true, PageSize: 1})

	p1, err := fetch(t, s, "", 0, 0)
	if err != nil || len(p1.Items) != 1 {
		t.Fatalf("page 1: err=%v rows=%d", err, len(p1.Items))
	}
	p2, err := fetch(t, s, "", 1, 0)
	if err != nil || len(p2.Items) != 1 {
		t.Fatalf("page 2: err=%v rows=%d", err, len(p2.Items))
	}
	if len(offsets) != 2 || asInt(offsets[0]) != 0 || asInt(offsets[1]) != 1 {
		t.Errorf("offsets = %v, want [0 1]", offsets)
	}
}

func TestChildrenExhaustedSkipsFetch(t *testing.T) {
	calls := 0
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "__type") {
			return `{"data":{"__type":{"fields":[]}}}`, 200
		}
		calls++
		// Page returns fewer rows than requested → source marks exhausted.
		return listJSON("users", `{"id":"u1"}`), 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "users", Eager: true, PageSize: 5})

	if _, err := fetch(t, s, "", 0, 0); err != nil {
		t.Fatalf("first page: %v", err)
	}
	page, err := fetch(t, s, "", 1, 0)
	if err != nil {
		t.Fatalf("exhausted page: %v", err)
	}
	if len(page.Items) != 0 {
		t.Errorf("exhausted page returned %d rows", len(page.Items))
	}
	if calls != 1 {
		t.Errorf("server hit %d times, want 1 (an exhausted stream skips the fetch)", calls)
	}
}

func TestChildrenRestartsOnOffsetZero(t *testing.T) {
	calls := 0
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "__type") {
			return `{"data":{"__type":{"fields":[]}}}`, 200
		}
		calls++
		return listJSON("users", `{"id":"u1"}`), 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "users", Eager: true, PageSize: 5})

	if _, err := fetch(t, s, "", 0, 0); err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	// offset 0 again must restart — the exhausted flag is cleared.
	page, err := fetch(t, s, "", 0, 0)
	if err != nil {
		t.Fatalf("restart fetch: %v", err)
	}
	if len(page.Items) != 1 {
		t.Errorf("restart returned %d rows, want 1", len(page.Items))
	}
	if calls != 2 {
		t.Errorf("server hit %d times, want 2", calls)
	}
}

func TestChildrenGraphQLError(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return `{"errors":[{"message":"permission denied"}]}`, 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "users", Eager: true})
	_, err := fetch(t, s, "", 0, 0)
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("err = %v, want one carrying the server message", err)
	}
}

func TestChildrenServerError(t *testing.T) {
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return "boom", 500
	})
	s := New(Config{Endpoint: srv.URL, Query: "users", Eager: true})
	if _, err := fetch(t, s, "", 0, 0); err == nil {
		t.Fatal("expected an error for HTTP 500 with a non-JSON body")
	}
}

func TestChildrenNonRootParentIsEmpty(t *testing.T) {
	s := New(Config{Endpoint: "http://unused.invalid", Query: "users"})
	page, err := fetch(t, s, "some-parent", 0, 0)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(page.Items) != 0 {
		t.Errorf("a non-root parent returned %d rows", len(page.Items))
	}
}

func TestChildrenSendsAuthHeader(t *testing.T) {
	var auth string
	srv := gqlServer(t, func(r *http.Request, _ gqlRequest) (string, int) {
		auth = r.Header.Get("Authorization")
		return listJSON("users", ""), 200
	})
	s := New(Config{Endpoint: srv.URL, APIKey: "secret", Query: "users", Eager: true})
	if _, err := fetch(t, s, "", 0, 0); err != nil {
		t.Fatalf("Children: %v", err)
	}
	if auth != "Bearer secret" {
		t.Errorf("Authorization = %q", auth)
	}
}

func TestChangesIsSubscribable(t *testing.T) {
	s := New(Config{Query: "users", Eager: true})
	pub := s.Changes()
	if pub == nil {
		t.Fatal("Changes() returned nil")
	}
	got := 0
	pub.Subscribe(func(inputs.Change) { got++ })
	s.Reload()
	s.Poll()
	if got != 1 {
		t.Errorf("subscriber fired %d times after Reload, want 1", got)
	}
}

func TestBuildQuery(t *testing.T) {
	q := buildQuery("users", []string{"email", "kind"}, nil, nil, nil)
	for _, want := range []string{"users(", "limit: $limit", "offset: $offset", "id", "email", "kind"} {
		if !strings.Contains(q, want) {
			t.Errorf("query missing %q\nquery: %s", want, q)
		}
	}
	// ExtraFields (an in-cell dropdown's machine value, shown by no column) are
	// selected too, and selectionSet dedups a field a column already selects.
	withExtra := buildQuery("tickets", []string{"state.name"}, []string{"stateId", "state.name"}, nil, nil)
	for _, want := range []string{"stateId", "state {", "name"} {
		if !strings.Contains(withExtra, want) {
			t.Errorf("extra-fields query missing %q\nquery: %s", want, withExtra)
		}
	}
	if strings.Count(withExtra, "state {") != 1 {
		t.Errorf("duplicate relationship block not deduped\nquery: %s", withExtra)
	}
	// The new shape must NOT carry Relay-connection scaffolding.
	for _, banned := range []string{"edges", "node {", "pageInfo", "endCursor", "first:"} {
		if strings.Contains(q, banned) {
			t.Errorf("query unexpectedly contains %q\nquery: %s", banned, q)
		}
	}
	// A filter map injects an inline GraphQL object literal in the
	// filter: argument. Keys must appear in their camelCase form (the
	// engine's FilterInput shape).
	withFilter := buildQuery("tickets", []string{"title"}, nil, map[string]any{
		"groupId":  "abc-123",
		"archived": false,
	}, nil)
	for _, want := range []string{`filter: {`, `archived: false`, `groupId: "abc-123"`, "tickets("} {
		if !strings.Contains(withFilter, want) {
			t.Errorf("filtered query missing %q\nquery: %s", want, withFilter)
		}
	}
	// orderBy clauses render as inline `[{field: name, direction: DIR}]` lists.
	withOrder := buildQuery("tickets", []string{"title"}, nil, nil, []OrderClause{
		{Field: "path", Direction: "ASC"},
		{Field: "createdAt"},
	})
	for _, want := range []string{"orderBy: [", "field: PATH", "direction: ASC", "field: CREATED_AT"} {
		if !strings.Contains(withOrder, want) {
			t.Errorf("orderBy query missing %q\nquery: %s", want, withOrder)
		}
	}
}

func TestFormatValue(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{"hello", "hello"},
		{true, "true"},
		{false, "false"},
		{float64(42), "42"},
		{float64(3.5), "3.5"},
	}
	for _, c := range cases {
		if got := formatValue(c.in); got != c.want {
			t.Errorf("formatValue(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNewFromDatasetMatchesInlineConfig(t *testing.T) {
	// NewFromDataset must produce a Source whose generated query text and
	// column layout are identical to the equivalent hand-written Config.
	fields := []Field{
		{Name: "name", Column: inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnFixed, Width: 200}},
		{Name: "email", Column: inputs.TreeColumn{Title: "Email", Sizing: inputs.ColumnFixed, Width: 260}},
	}
	ds := models.Dataset{
		Name:    "people",
		Op:      ops.TableQuery{Field: "persons"},
		Refresh: models.RefreshOnEvent("personsEvents"),
	}
	fromDataset := NewFromDataset("http://srv", "key", ds, fields)
	inline := New(Config{
		Endpoint: "http://srv",
		APIKey:   "key",
		Query:    "persons",
		Fields:   fields,
	})

	if fromDataset.queryText != inline.queryText {
		t.Errorf("queryText mismatch\ngot:  %s\nwant: %s", fromDataset.queryText, inline.queryText)
	}
	dsCols := fromDataset.Columns()
	inCols := inline.Columns()
	if len(dsCols) != len(inCols) {
		t.Fatalf("column count: got %d, want %d", len(dsCols), len(inCols))
	}
	for i, c := range dsCols {
		if c.Title != inCols[i].Title || c.Width != inCols[i].Width {
			t.Errorf("col[%d]: got {%q %d}, want {%q %d}",
				i, c.Title, c.Width, inCols[i].Title, inCols[i].Width)
		}
	}
}

func TestNewFromDatasetConstantFilterResolved(t *testing.T) {
	// A RefKindConstant filter must appear in the generated query text.
	fields := []Field{{Name: "name", Column: inputs.TreeColumn{Title: "Name"}}}
	ds := models.Dataset{
		Name: "groups",
		Op:   ops.TableQuery{Field: "groups"},
		Filter: map[string]models.Ref{
			"groupId": models.RefConstant("g-123"),
		},
	}
	src := NewFromDataset("http://srv", "", ds, fields)
	if !strings.Contains(src.queryText, `"g-123"`) {
		t.Errorf("constant filter not resolved in query text: %s", src.queryText)
	}
}

func TestNewFromDatasetWidgetRefSkipped(t *testing.T) {
	// Widget refs must be skipped (no filter emitted) — they need the
	// Phase 4 binding runtime to resolve.
	fields := []Field{{Name: "name", Column: inputs.TreeColumn{Title: "Name"}}}
	ds := models.Dataset{
		Name: "groups",
		Op:   ops.TableQuery{Field: "groups"},
		Filter: map[string]models.Ref{
			"groupId": models.RefWidget("groups-filter", "value"),
		},
	}
	src := NewFromDataset("http://srv", "", ds, fields)
	// A widget ref has no constant value to inject — the query must not
	// contain any filter clause at all.
	if strings.Contains(src.queryText, "filter:") {
		t.Errorf("widget ref should be skipped, but filter appeared in query: %s", src.queryText)
	}
}

func TestBuildQueryNestedOperator(t *testing.T) {
	// A nested operator object renders as the engine's `{col: {_op: val}}`
	// filter shape, not a flat `{col: val}`.
	q := buildQuery("persons", []string{"name"}, nil, map[string]any{
		"name": map[string]any{"_eq": "Ada"},
	}, nil)
	if !strings.Contains(q, `name: {_eq: "Ada"}`) {
		t.Errorf("nested operator filter not rendered: %s", q)
	}
}

func TestNewFromDatasetConstantNestsOperator(t *testing.T) {
	fields := []Field{{Name: "name", Column: inputs.TreeColumn{Title: "Name"}}}
	ds := models.Dataset{
		Name: "people",
		Op:   ops.TableQuery{Field: "persons"},
		Filter: map[string]models.Ref{
			"name": models.RefConstant("Ada"), // default op → _eq
		},
	}
	src := NewFromDataset("http://srv", "", ds, fields)
	if !strings.Contains(src.queryText, `name: {_eq: "Ada"}`) {
		t.Errorf("constant ref should nest under _eq: %s", src.queryText)
	}
}

// TestSetFilterSliceOperandEqualIsNoOp is the regression test for the bugs
// page panic (`comparing uncomparable type []string`): the hide-done /
// hide-waiting binding rebuilds `{stateId: {_nin: [...]}}` on every Poll,
// and the old operandEqual compared the inner []string with ==, panicking
// on the UI goroutine. An equal list operand must be a no-op, not a crash.
func TestSetFilterSliceOperandEqualIsNoOp(t *testing.T) {
	s := New(Config{Endpoint: "http://srv", Query: "bugs", Eager: true})
	reloads := 0
	s.Changes().Subscribe(func(inputs.Change) { reloads++ })
	s.SetFilter(map[string]any{"stateId": map[string]any{"_nin": []string{"s-done", "s-plugin"}}})
	s.Poll()
	before := s.queryText
	// A fresh slice with the same contents (what the binding's Read closure
	// builds each time) must compare equal — no panic, no extra reload.
	s.SetFilter(map[string]any{"stateId": map[string]any{"_nin": []string{"s-done", "s-plugin"}}})
	s.Poll()
	if reloads != 1 {
		t.Errorf("equal slice-operand SetFilter fired %d reloads, want 1", reloads)
	}
	if s.queryText != before {
		t.Errorf("equal slice-operand SetFilter rebuilt the query")
	}
}

// TestSetFilterSliceOperandChangeReloads proves a genuinely changed list
// still refetches: equality must not collapse distinct id sets into one.
func TestSetFilterSliceOperandChangeReloads(t *testing.T) {
	s := New(Config{Endpoint: "http://srv", Query: "bugs", Eager: true})
	reloads := 0
	s.Changes().Subscribe(func(inputs.Change) { reloads++ })
	s.SetFilter(map[string]any{"stateId": map[string]any{"_nin": []string{"s-done"}}})
	s.Poll()
	s.SetFilter(map[string]any{"stateId": map[string]any{"_nin": []string{"s-done", "s-plugin"}}})
	s.Poll()
	if reloads != 2 {
		t.Errorf("changed slice operand fired %d reloads, want 2", reloads)
	}
	if !strings.Contains(s.queryText, "s-plugin") {
		t.Errorf("query text did not pick up the new id: %s", s.queryText)
	}
}

func TestSetFilterNestedEqualIsNoOp(t *testing.T) {
	s := New(Config{Endpoint: "http://srv", Query: "persons", Eager: true})
	reloads := 0
	s.Changes().Subscribe(func(inputs.Change) { reloads++ })
	s.SetFilter(map[string]any{"name": map[string]any{"_eq": "Ada"}})
	s.Poll()
	before := s.queryText
	// An equal nested filter (different inner map instance) is a no-op — no
	// panic from comparing maps, no extra reload.
	s.SetFilter(map[string]any{"name": map[string]any{"_eq": "Ada"}})
	s.Poll()
	if reloads != 1 {
		t.Errorf("equal nested SetFilter fired %d reloads, want 1", reloads)
	}
	if s.queryText != before {
		t.Errorf("equal nested SetFilter rebuilt the query")
	}
}

func TestSetFilterChangesQueryAndReloads(t *testing.T) {
	s := New(Config{Endpoint: "http://srv", Query: "tickets", Eager: true, Fields: []Field{
		{Name: "title", Column: inputs.TreeColumn{Title: "Title"}},
	}})
	if strings.Contains(s.queryText, "filter:") {
		t.Fatalf("fresh source already carries a filter clause: %s", s.queryText)
	}
	reloads := 0
	s.Changes().Subscribe(func(inputs.Change) { reloads++ })

	s.SetFilter(map[string]any{"groupId": "g-1"})
	s.Poll()
	if !strings.Contains(s.queryText, `groupId: "g-1"`) {
		t.Errorf("query text did not pick up the new filter: %s", s.queryText)
	}
	if reloads != 1 {
		t.Errorf("SetFilter fired %d reloads, want 1", reloads)
	}
}

func TestSetFilterEqualIsNoOp(t *testing.T) {
	s := New(Config{Endpoint: "http://srv", Query: "tickets", Eager: true})
	reloads := 0
	s.Changes().Subscribe(func(inputs.Change) { reloads++ })

	s.SetFilter(map[string]any{"groupId": "g-1", "archived": false})
	s.Poll()
	before := s.queryText
	// A byte-for-byte equal filter (different map instance, same entries)
	// must not rebuild the query or fire a reload.
	s.SetFilter(map[string]any{"archived": false, "groupId": "g-1"})
	s.Poll()
	if reloads != 1 {
		t.Errorf("equal SetFilter fired extra reloads: got %d, want 1", reloads)
	}
	if s.queryText != before {
		t.Errorf("equal SetFilter rebuilt query:\nbefore: %s\nafter:  %s", before, s.queryText)
	}
}

func TestSetFilterClearedRemovesClause(t *testing.T) {
	s := New(Config{Endpoint: "http://srv", Query: "tickets"})
	s.SetFilter(map[string]any{"groupId": "g-1"})
	if !strings.Contains(s.queryText, "filter:") {
		t.Fatalf("expected a filter clause after SetFilter: %s", s.queryText)
	}
	s.SetFilter(nil)
	if strings.Contains(s.queryText, "filter:") {
		t.Errorf("clearing the filter should drop the clause: %s", s.queryText)
	}
}

func TestSetFilterRePagesFromOffsetZero(t *testing.T) {
	var filters []string
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		filters = append(filters, req.Query)
		return listJSON("tickets", `{"id":"t1"}`), 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "tickets", Eager: true, PageSize: 5})

	// Exhaust the stream so nextOff/exhausted are set, then change the filter.
	if _, err := fetch(t, s, "", 0, 0); err != nil {
		t.Fatalf("first fetch: %v", err)
	}
	s.SetFilter(map[string]any{"groupId": "g-2"})
	// After SetFilter the bound widget re-pages from offset 0; the fetch
	// must hit the server (exhausted was cleared) and carry the new filter.
	page, err := fetch(t, s, "", 0, 0)
	if err != nil {
		t.Fatalf("post-filter fetch: %v", err)
	}
	if len(page.Items) != 1 {
		t.Errorf("re-page returned %d rows, want 1", len(page.Items))
	}
	if len(filters) < 2 || !strings.Contains(filters[len(filters)-1], `groupId: "g-2"`) {
		t.Errorf("last query did not carry the new filter: %v", filters)
	}
}

func TestSetSuspendedYieldsEmptyAndReloads(t *testing.T) {
	calls := 0
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "__type") {
			return `{"data":{"__type":{"fields":[]}}}`, 200
		}
		calls++
		return listJSON("tickets", `{"id":"t1"}`), 200
	})
	s := New(Config{Endpoint: srv.URL, Query: "tickets", Eager: true, PageSize: 5})

	reloads := 0
	s.Changes().Subscribe(func(inputs.Change) { reloads++ })

	s.SetSuspended(true)
	s.Poll()
	if reloads != 1 {
		t.Errorf("SetSuspended(true) fired %d reloads, want 1", reloads)
	}
	page, err := fetch(t, s, "", 0, 0)
	if err != nil {
		t.Fatalf("suspended page: %v", err)
	}
	if len(page.Items) != 0 {
		t.Errorf("suspended source returned %d rows, want 0", len(page.Items))
	}
	if calls != 0 {
		t.Errorf("suspended source hit the server %d times, want 0", calls)
	}

	// Idempotent: a second suspend is a no-op (no extra reload).
	s.SetSuspended(true)
	s.Poll()
	if reloads != 1 {
		t.Errorf("redundant SetSuspended(true) fired extra reloads: %d", reloads)
	}

	// Resuming re-pages from the server.
	s.SetSuspended(false)
	s.Poll()
	if reloads != 2 {
		t.Errorf("SetSuspended(false) fired %d total reloads, want 2", reloads)
	}
	page, err = fetch(t, s, "", 0, 0)
	if err != nil {
		t.Fatalf("resumed page: %v", err)
	}
	if len(page.Items) != 1 || calls != 1 {
		t.Errorf("resumed source: rows=%d calls=%d, want 1/1", len(page.Items), calls)
	}
}

// asInt coerces an `any` (a JSON-decoded number is float64) into an int for
// assertions on request variables.
func asInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case float64:
		return int(x)
	}
	return -1
}
