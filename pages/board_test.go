package pages

import (
	"bytes"
	"encoding/json"
	"example.com/garnish/internal/testwait"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/garnish/app/appsettings"
	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// boardFake is an httptest GraphQL server answering the Board page's
// queries: the workflowStates vocabulary, tickets rows, transitions,
// option values, saved filters and layouts, and ticket updates. Route by
// query text; the tickets list always returns the full row set —
// narrowing is asserted on the recorded request documents.
type boardFake struct {
	*httptest.Server

	mu sync.Mutex
	// ticketsQueries records every tickets list request document.
	ticketsQueries []string
	// updates records every updateTickets input.
	updates []map[string]any
	// assignees holds the accepted assignee changes by ticket id, which the
	// by-id query answers with.
	assignees map[string]string
	// extrasQueries records every board extras request (tiers and
	// children, ticketboard.Extras).
	extrasQueries []boardRequest
	// statesGate, when non-nil, holds the workflowStates answer until
	// closed, so a test can apply the saved layout before the states
	// arrive.
	statesGate chan struct{}
	// ticketsGate, when non-nil, holds the tickets list answer until
	// closed, so a test can watch the board while its first load is in
	// flight.
	ticketsGate chan struct{}
	// unscopedRow, when set, makes a tickets request with no lane scope
	// (no stateId clause, as the page sends before the states arrive)
	// also return t9, a ticket no lane collects — the extra rows a real
	// server sends for an unscoped request.
	unscopedRow bool
	// refuseMoves makes updateTickets answer a GraphQL error.
	refuseMoves bool
	// refuseErr is the refusal message.
	refuseErr string
	// savedLayout is served as the person's board arrangement ("" = none).
	savedLayout string
	// savedFilterQuery is served as the person's saved filter ("" = none).
	savedFilterQuery string
	// now is the fixture's fixed clock: every row's updatedAt is written
	// relative to it (see boardRows), and each page built by
	// newBoardWithFake has it pinned as its scope and adapter clock, so no
	// test depends on the wall clock. Zero reads as boardNow. Guarded by
	// mu: the server handler and the page read it on different goroutines.
	now time.Time
}

// boardNow is the fixture's fixed clock (see boardFake.now). Done tickets
// are a day old here; the Done lane's 14-day cap keeps them served while a
// wall-clock run would eventually age them out.
var boardNow = time.Date(2026, time.November, 27, 15, 4, 0, 0, time.UTC)

// boardT1Changed is t1's updatedAt: twelve minutes before boardNow.
var boardT1Changed = boardNow.Add(-12 * time.Minute).Format(time.RFC3339)

// currentNow reports the fixture's clock, defaulting to boardNow.
func (f *boardFake) currentNow() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.now.IsZero() {
		return boardNow
	}
	return f.now
}

// setNow moves the fixture's clock; the page re-runs its lane scope when
// the hour changes.
func (f *boardFake) setNow(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = t
}

type boardRequest struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

// boardStates is the workflow vocabulary the fake serves: epic and epic
// task states sorting into Queued, Working, Needs me and Done, plus one
// archived state no lane collects.
func boardStates() []map[string]any {
	row := func(id, name, kind, cat, typ, turn string) map[string]any {
		return map[string]any{"id": id, "category": cat, "stateType": typ, "turn": turn, "name": name, "ticketKind": kind}
	}
	return []map[string]any{
		row("st-queued", "queued", "plans", "open", "todo", "computer"),
		row("st-working", "working", "plans", "open", "in_progress", "computer"),
		row("st-needs", "needs_person", "epictasks", "open", "in_progress", "human"),
		row("st-review", "in_review", "epictasks", "open", "in_progress", "human"),
		row("st-done-plan", "done", "plans", "done", "done", "human"),
		row("st-done-task", "done", "epictasks", "done", "done", "human"),
		row("st-archived", "archived", "plans", "archived", "done", "system"),
	}
}

// boardRows is a dozen tickets across the epic and epic task states.
// The done tickets carry updatedAt a day before now — inside the Done
// lane's 14-day cap, relative to the fixture's fixed clock — so the
// lane's age rule keeps serving them; every other row carries no age and
// is served regardless.
func boardRows(now time.Time) []map[string]any {
	recent := now.Add(-24 * time.Hour).Format(time.RFC3339)
	// Each row's state relation carries its state's category, state type
	// and turn, read from the vocabulary's row with the same id.
	stateRows := map[string]map[string]any{}
	for _, st := range boardStates() {
		stateRows[st["id"].(string)] = st
	}
	row := func(id, kind, title, state, stateID, assignee, assigneeID, updatedAt string) map[string]any {
		assigneeObj := map[string]any{"name": assignee}
		st := stateRows[stateID]
		return map[string]any{
			"id": id, "kind": kind, "title": title,
			"state":      map[string]any{"name": state, "category": st["category"], "stateType": st["stateType"], "turn": st["turn"]},
			"stateId":    stateID,
			"assignee":   assigneeObj,
			"assigneeId": assigneeID,
			"parentId":   nil,
			"createdAt":  "2026-11-01T00:00:00Z",
			"updatedAt":  updatedAt,
		}
	}
	plain := func(id, kind, title, state, stateID, assignee, assigneeID string) map[string]any {
		return row(id, kind, title, state, stateID, assignee, assigneeID, "")
	}
	// t1 last changed twelve minutes before the fixture's fixed clock —
	// fixed text, not relative to now, so moving the clock without a
	// fetch moves its Changed field — and t4 has a parent.
	t1 := row("t1", "plans", "Epic 441 — migrate", "queued", "st-queued", "Rick", "u1", boardT1Changed)
	t4 := plain("t4", "epictasks", "Epic 445.2 — review", "needs_person", "st-needs", "Rick", "u1")
	t4["parentId"] = "t5"
	t4["parent"] = map[string]any{"title": "Epic 447 — docs"}
	return []map[string]any{
		t1,
		plain("t2", "epictasks", "Epic 449.3 — write board", "working", "st-working", "Rick", "u1"),
		plain("t3", "epictasks", "Epic 449.4 — wire moves", "working", "st-working", "", "u2"),
		t4,
		plain("t5", "plans", "Epic 447 — docs", "in_review", "st-review", "", "u2"),
		row("t6", "plans", "Epic 439 — done", "done", "st-done-plan", "Rick", "u1", recent),
		row("t7", "epictasks", "Epic 438.1 — done", "done", "st-done-task", "Rick", "u1", recent),
		plain("t8", "epictasks", "Epic 437.9 — archived", "archived", "st-archived", "Rick", "u1"),
	}
}

func newBoardFake(t *testing.T) *boardFake {
	t.Helper()
	f := &boardFake{refuseErr: "needs a human"}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var req boardRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(f.answer(req))
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Server.Close)
	return f
}

func (f *boardFake) answer(req boardRequest) any {
	q := req.Query
	switch {
	case strings.Contains(q, "query BoardExtras"):
		return f.extras(req)
	case strings.Contains(q, "ticketsByID"):
		return map[string]any{"data": map[string]any{"ticketsByID": f.ticketByID(req)}}
	case strings.Contains(q, "__schema"):
		return json.RawMessage(boardSchemaRoot())
	case strings.Contains(q, "__type"):
		if strings.Contains(q, "fields { name }") {
			return json.RawMessage(`{"data":{"__type":{"fields":[{"name":"id"},{"name":"_access"}]}}}`)
		}
		return json.RawMessage(boardSchemaTypes())
	case strings.Contains(q, "workflowTransitions"):
		return f.transitions(req)
	case strings.Contains(q, "Values("):
		return f.values(q)
	case strings.Contains(q, "users(filter"):
		return map[string]any{"data": map[string]any{"users": []any{}}}
	case strings.Contains(q, "workflowStates"):
		return f.states()
	case strings.Contains(q, "ticketsGroupedBy"):
		return f.groupedBy(q)
	case strings.Contains(q, "savedTreeFilter"):
		return f.savedFilters()
	case strings.Contains(q, "savedBoardLayouts"):
		return f.layouts()
	case strings.Contains(q, "updateTickets"):
		return f.update(req)
	case strings.Contains(q, "query Page("):
		if f.ticketsGate != nil {
			<-f.ticketsGate
		}
		f.mu.Lock()
		f.ticketsQueries = append(f.ticketsQueries, q)
		unscoped := f.unscopedRow && !strings.Contains(q, "stateId:")
		f.mu.Unlock()
		rows := boardRows(f.currentNow())
		if unscoped {
			rows = append(rows, map[string]any{
				"id": "t9", "kind": "epictasks", "title": "Epic 430.1 — long gone",
				"state":     map[string]any{"name": "archived", "category": "archived", "stateType": "done", "turn": "system"},
				"stateId":   "st-archived",
				"createdAt": "2026-10-01T00:00:00Z",
			})
		}
		return map[string]any{"data": map[string]any{"tickets": rows}}
	default:
		return map[string]any{"data": map[string]any{}}
	}
}

// extras records the board extras request and answers it: epic task t2
// is tier mid (every other typed row has none), and t5 has seven
// children, three of them done, plus a dropped one that is not counted.
func (f *boardFake) extras(req boardRequest) any {
	f.mu.Lock()
	f.extrasQueries = append(f.extrasQueries, req)
	f.mu.Unlock()
	tiers := map[string]string{"t2": "mid"}
	out := map[string]any{}
	for _, field := range []string{"tasks", "epicTasks"} {
		ids, ok := req.Variables[field].([]any)
		if !ok {
			continue
		}
		rows := []any{}
		for _, id := range ids {
			var tier any
			if t := tiers[id.(string)]; t != "" {
				tier = t
			}
			rows = append(rows, map[string]any{"id": id, "execTier": tier})
		}
		out[field] = rows
	}
	children := []any{}
	for _, cat := range []string{"done", "done", "done", "open", "open", "in_progress", "open", "dropped"} {
		children = append(children, map[string]any{"parentId": "t5", "state": map[string]any{"category": cat}})
	}
	out["children"] = children
	return map[string]any{"data": out}
}

// boardExtrasQueries snapshots the fake's recorded extras requests.
func boardExtrasQueries(fake *boardFake) []boardRequest {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return append([]boardRequest(nil), fake.extrasQueries...)
}

// ticketByID answers the header record's by-id query for the board's held
// rows, carrying the anchor the header renders (title, state, people) and
// the `_access` the record source probes for. Returns nil for an id the
// board does not hold.
func (f *boardFake) ticketByID(req boardRequest) any {
	id, _ := req.Variables["id"].(string)
	for _, r := range boardRows(f.currentNow()) {
		if r["id"] != id {
			continue
		}
		stateID, _ := r["stateId"].(string)
		state, _ := r["state"].(map[string]any)
		assigneeID, _ := r["assigneeId"].(string)
		assignee, _ := r["assignee"].(map[string]any)
		ownerID := assigneeID
		f.mu.Lock()
		if to, ok := f.assignees[id]; ok {
			assigneeID = to
		}
		f.mu.Unlock()
		owner := assignee
		if assignee == nil {
			owner = map[string]any{"name": "", "email": ""}
		}
		if assignee == nil {
			assignee = map[string]any{"name": "", "email": ""}
		}
		return map[string]any{
			"id": id, "kind": r["kind"], "title": r["title"],
			"stateId": stateID,
			"state": map[string]any{
				"name": state["name"], "description": boardStateDescription(stateID),
			},
			"assigneeId":  assigneeID,
			"assignee":    map[string]any{"name": assignee["name"], "email": ""},
			"ownerUserId": ownerID,
			"ownerUser":   map[string]any{"name": owner["name"], "email": ""},
			"_access": map[string]any{
				"writable": []any{"assigneeId", "ownerUserId", "stateId"},
				"delete":   false,
				"moves":    []any{"st-working", "st-done-task"},
			},
		}
	}
	return nil
}

func boardStateDescription(stateID string) string {
	for _, st := range boardStates() {
		if st["id"] == stateID {
			if d, ok := st["description"].(string); ok {
				return d
			}
		}
	}
	return ""
}

// boardSchemaRoot declares the tickets list query with a filter and an
// orderBy argument, the shape introspection starts from.
func boardSchemaRoot() string {
	return `{"data":{"__schema":{"queryType":{"fields":[{"name":"tickets","args":[` +
		`{"name":"filter","type":{"name":"TicketsFilter","kind":"INPUT_OBJECT","ofType":null}},` +
		`{"name":"orderBy","type":{"name":null,"kind":"LIST","ofType":{"name":null,"kind":"NON_NULL","ofType":{"name":"TicketsOrderClause","kind":"INPUT_OBJECT"}}}}]}]}}}}`
}

// boardSchemaTypes declares the filter columns the board rules on: kind
// and title as text, stateId, assigneeId and parentId as UUIDs, createdAt
// and updatedAt as timestamps. The order enum stays empty; the board
// never sorts.
func boardSchemaTypes() string {
	op := func(name, typ, kind string) string {
		return fmt.Sprintf(`{"name":%q,"type":{"name":%q,"kind":%q}}`, name, typ, kind)
	}
	textOps := strings.Join([]string{op("_eq", "String", "SCALAR"), op("_neq", "String", "SCALAR"), op("_in", "", "LIST"), op("_ilike", "String", "SCALAR"), op("_is_null", "Boolean", "SCALAR")}, ",")
	uuidOps := strings.Join([]string{op("_eq", "UUID", "SCALAR"), op("_in", "", "LIST"), op("_ilike", "String", "SCALAR"), op("_is_null", "Boolean", "SCALAR")}, ",")
	timeOps := strings.Join([]string{op("_eq", "Timestamptz", "SCALAR"), op("_gt", "Timestamptz", "SCALAR"), op("_gte", "Timestamptz", "SCALAR"), op("_lt", "Timestamptz", "SCALAR"), op("_is_null", "Boolean", "SCALAR")}, ",")
	col := func(name, filterType, ops string) string {
		return fmt.Sprintf(`{"name":%q,"type":{"name":%q,"kind":"INPUT_OBJECT","inputFields":[%s]}}`, name, filterType, ops)
	}
	return fmt.Sprintf(`{"data":{"f":{"inputFields":[%s,%s,%s,%s,%s,%s,%s]},"o":{"inputFields":[]}}}`,
		col("kind", "TextFilter", textOps), col("title", "TextFilter", textOps),
		col("stateId", "UUIDFilter", uuidOps), col("assigneeId", "UUIDFilter", uuidOps),
		col("parentId", "UUIDFilter", uuidOps), col("createdAt", "TimestamptzFilter", timeOps),
		col("updatedAt", "TimestamptzFilter", timeOps))
}

// transitions serves the human edges out of each requested state: the
// needs_person card may Resume to working or Finish to done. One request
// may ask for several states; each row names the state it leaves.
func (f *boardFake) transitions(req boardRequest) any {
	out := []any{}
	asked, _ := req.Variables["s"].([]any)
	for _, a := range asked {
		from, _ := a.(string)
		edge := func(toID, verb, toName, toDesc string, human bool) map[string]any {
			roles := []any{"kind:human"}
			if !human {
				roles = []any{"kind:plugin"}
			}
			return map[string]any{
				"fromStateId": from, "toStateId": toID, "name": verb, "roles": roles, "guard": "",
				"toState":   map[string]any{"name": toName, "description": toDesc},
				"fromState": map[string]any{"name": "needs_person", "description": ""},
			}
		}
		switch from {
		case "st-needs":
			out = append(out,
				edge("st-working", "Resume", "working", "being worked", true),
				edge("st-done-task", "Finish", "done", "finished", true))
		case "st-queued":
			out = append(out, edge("st-working", "Claim", "working", "being worked", true))
		}
	}
	return map[string]any{"data": map[string]any{"workflowTransitions": out}}
}

// values serves the relation option lists: users for the assignee picker
// (one null display name, exercising the email fallback) and
// workflowStates for the state picker.
func (f *boardFake) values(q string) any {
	if strings.Contains(q, "users(") {
		return map[string]any{"data": map[string]any{"users": []any{
			map[string]any{"id": "u1", "name": "Rick", "email": nil},
			map[string]any{"id": "u2", "name": nil, "email": "bot@example.com"},
		}}}
	}
	rows := []any{}
	for _, st := range boardStates() {
		rows = append(rows, map[string]any{"id": st["id"], "name": st["name"]})
	}
	return map[string]any{"data": map[string]any{"workflowStates": rows}}
}

// states serves the workflow vocabulary, held behind statesGate when a
// test needs the saved layout to land first.
func (f *boardFake) states() any {
	if f.statesGate != nil {
		<-f.statesGate
	}
	return map[string]any{"data": map[string]any{"workflowStates": boardStates()}}
}

// groupedBy serves distinct values: kinds for the kind picker, referenced
// state ids for the label-keyed state column, and referenced assignee ids
// for the label-keyed assignee column.
func (f *boardFake) groupedBy(q string) any {
	if strings.Contains(q, "STATE_ID") {
		groups := []any{}
		for _, r := range boardRows(f.currentNow()) {
			groups = append(groups, map[string]any{"key": map[string]any{"stateId": r["stateId"]}})
		}
		return map[string]any{"data": map[string]any{"ticketsGroupedBy": groups}}
	}
	if strings.Contains(q, "ASSIGNEE_ID") {
		groups := []any{}
		for _, r := range boardRows(f.currentNow()) {
			groups = append(groups, map[string]any{"key": map[string]any{"assigneeId": r["assigneeId"]}})
		}
		return map[string]any{"data": map[string]any{"ticketsGroupedBy": groups}}
	}
	return map[string]any{"data": map[string]any{"ticketsGroupedBy": []any{
		map[string]any{"key": map[string]any{"kind": "plans"}},
		map[string]any{"key": map[string]any{"kind": "epictasks"}},
	}}}
}

// savedFilters serves the viewer's listing: no groups, and the served
// filter when the test set one.
func (f *boardFake) savedFilters() any {
	f.mu.Lock()
	defer f.mu.Unlock()
	filters := []any{}
	if f.savedFilterQuery != "" {
		filters = append(filters, map[string]any{
			"id": "f1", "name": "epic tasks", "query": f.savedFilterQuery,
			"ownerUserId": "u-viewer", "sharedGroupId": nil,
		})
	}
	return map[string]any{"data": map[string]any{
		"viewer":                  map[string]any{"id": "u-viewer"},
		"savedTreeFilterAccess":   map[string]any{"groups": []any{}},
		"savedTreeFilters":        filters,
		"savedTreeFilterDefaults": []any{},
	}}
}

// layouts serves the person's board arrangement (or none).
func (f *boardFake) layouts() any {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := []any{}
	if f.savedLayout != "" {
		rows = append(rows, map[string]any{"id": "l1", "layout": f.savedLayout})
	}
	return map[string]any{"data": map[string]any{"savedBoardLayouts": rows}}
}

// update records the write and answers it, or refuses it when the test
// staged a refusal.
func (f *boardFake) update(req boardRequest) any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var input map[string]any
	if in, _ := req.Variables["input"].(map[string]any); in != nil {
		input = in
	}
	f.updates = append(f.updates, input)
	if f.refuseMoves {
		if in, ok := req.Variables["input"].(map[string]any); ok {
			if _, isAssignee := in["assigneeId"]; isAssignee {
				return map[string]any{"errors": []any{map[string]any{"message": "assigneeId is not writable for this ticket"}}}
			}
		}
		return map[string]any{"errors": []any{map[string]any{"message": f.refuseErr}}}
	}
	if to, ok := input["assigneeId"].(string); ok {
		if f.assignees == nil {
			f.assignees = map[string]string{}
		}
		id, _ := req.Variables["id"].(string)
		f.assignees[id] = to
	}
	return map[string]any{"data": map[string]any{"updateTickets": map[string]any{"id": "t4"}}}
}

// newBoardWithFake seeds the endpoint and builds the page the way the
// shell does, firing Appear so the dormant sources activate. The fixture's
// fixed clock is pinned as the page's scope clock and the adapter's age
// clock, so the cutoff and the in-memory age rule agree and never follow
// the wall clock.
func newBoardWithFake(t *testing.T, fake *boardFake) *Board {
	t.Helper()
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	seedTestSettings(t, appsettings.Settings{ServerURL: fake.URL + "/query", APIKey: "test-token"})
	board := unmountAtEnd(t, NewBoard())
	board.clock = func() time.Time { return fake.currentNow() }
	board.adapter.Now = func() time.Time { return fake.currentNow() }
	core.FireAppear(board)
	return board
}

// pumpBoard runs frames until cond holds or the deadline passes. Both
// the page's pump and the board's own Update run each frame, the way the
// window's UpdateRoot walks the whole tree in production (BaseWidget
// Update does not propagate to children on its own).
func pumpBoard(t *testing.T, board *Board, what string, cond func() bool) {
	t.Helper()
	kb := boardKanban(t, board)
	testwait.UntilDo(t, 10*time.Second, "the board to "+what, func() {
		kb.Update()
		board.Update()
	}, cond)
}

func boardKanban(t *testing.T, board *Board) *inputs.Kanban {
	t.Helper()
	kb, _ := core.FindByID(board, "Board1").(*inputs.Kanban)
	if kb == nil {
		t.Fatal("Board page has no Board1")
	}
	return kb
}

// boardScopeQueries snapshots the fake's recorded tickets queries.
func boardScopeQueries(fake *boardFake) []string {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return append([]string(nil), fake.ticketsQueries...)
}

// TestBoard_FirstRunNarrowsCappedLanesByAge: on first run the tickets
// request joins the uncapped states' plain _in clause with one _and per
// distinct cap — a capped lane's states only where updatedAt is on or
// after the on-the-hour cutoff — under _or.
func TestBoard_FirstRunNarrowsCappedLanesByAge(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "show default lanes", func() bool {
		return len(kb.Columns()) == 4
	})
	// The fixture's clock reads 15:04 UTC; the Done lane's 14-day cap
	// cuts off on the hour at 2026-11-13T15:00:00Z.
	const want = `{_or: [{stateId: {_in: ["st-needs", "st-queued", "st-review", "st-working"]}}, {_and: [{stateId: {_in: ["st-done-plan", "st-done-task"]}}, {updatedAt: {_gte: "2026-11-13T15:00:00Z"}}]}]}`
	pumpBoard(t, board, "narrow the tickets request by age", func() bool {
		for _, q := range boardScopeQueries(fake) {
			if strings.Contains(q, want) {
				return true
			}
		}
		return false
	})
	// The Done lane's cap reaches the adapter too: the done tickets (a day
	// old) are served, and the lane carries the 14-day default.
	pumpBoard(t, board, "serve recent done cards", func() bool {
		return len(kb.ColumnCards("done")) == 2
	})
	for _, col := range kb.Columns() {
		if string(col.Key) == "done" && col.MaxAgeDays != 14 {
			t.Errorf("Done MaxAgeDays = %d, want the 14-day default", col.MaxAgeDays)
		}
	}
}

// TestBoard_SavedLayoutWithoutCapsSendsPlainScope: a saved arrangement
// from before caps existed sends the filter the page always sent — one
// plain stateId _in clause, with no age rule on the server.
func TestBoard_SavedLayoutWithoutCapsSendsPlainScope(t *testing.T) {
	fake := newBoardFake(t)
	fake.statesGate = make(chan struct{})
	fake.savedLayout = inputs.EncodeKanbanLayout(inputs.KanbanLayout{Lanes: []inputs.KanbanColumn{
		{Key: "queued", Title: "Queued", Values: []data.Key{"queued"}},
		{Key: "done", Title: "Done", Values: []data.Key{"done"}},
	}})
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "apply the saved layout", func() bool {
		return len(kb.Columns()) == 2
	})
	close(fake.statesGate)
	pumpBoard(t, board, "narrow the tickets request to laned states", func() bool {
		for _, q := range boardScopeQueries(fake) {
			if strings.Contains(q, "stateId:") && strings.Contains(q, "st-queued") {
				return true
			}
		}
		return false
	})
	const want = `{stateId: {_in: ["st-done-plan", "st-done-task", "st-queued"]}}`
	found := false
	for _, q := range boardScopeQueries(fake) {
		if strings.Contains(q, want) {
			found = true
		}
		if strings.Contains(q, "updatedAt:") {
			t.Errorf("uncapped request narrows by age: %s", q)
		}
	}
	if !found {
		t.Errorf("no tickets request carried the plain scope %s", want)
	}
}

// TestBoard_LaneEditorDaysChangeRenarrows: editing the Done lane's Days
// shown on Board settings' Lanes tab applies at once on the board and
// re-runs the lane scope, so the tickets request carries the new cutoff.
func TestBoard_LaneEditorDaysChangeRenarrows(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "show default lanes", func() bool {
		return len(kb.Columns()) == 4
	})
	// Board settings is a popover: it registers on the popup layer, not in the
	// board's tree, so install a headless layer and walk popup.Widgets().
	withComboLayers(t)
	kb.OpenSettingsTab("Lanes")
	var age *inputs.NumberInput
	for _, pw := range popup.Widgets() {
		if w, ok := core.FindByID(pw, "Board1.settings.lanes.lane.done.age").(*inputs.NumberInput); ok {
			age = w
			break
		}
	}
	if age == nil {
		t.Fatal("Done lane has no Days shown field with an age-scoped source")
	}
	age.Input().SetText("7")
	for _, col := range kb.Columns() {
		if string(col.Key) == "done" && col.MaxAgeDays != 7 {
			t.Fatalf("Done MaxAgeDays = %d after the lane-editor edit, want 7", col.MaxAgeDays)
		}
	}
	pumpBoard(t, board, "re-run the lane scope with the new cutoff", func() bool {
		for _, q := range boardScopeQueries(fake) {
			if strings.Contains(q, `updatedAt: {_gte: "2026-11-20T15:00:00Z"}`) {
				return true
			}
		}
		return false
	})
}

// TestBoard_ScopeHourChangeRenarrows: a board left open re-runs its lane
// scope when the hour changes — the cutoff in the tickets request moves
// with the hour.
func TestBoard_ScopeHourChangeRenarrows(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "show default lanes", func() bool {
		return len(kb.Columns()) == 4
	})
	pumpBoard(t, board, "narrow the tickets request by age", func() bool {
		for _, q := range boardScopeQueries(fake) {
			if strings.Contains(q, "2026-11-13T15:00:00Z") {
				return true
			}
		}
		return false
	})
	before := len(boardScopeQueries(fake))
	fake.setNow(boardNow.Add(2 * time.Hour))
	pumpBoard(t, board, "re-run the lane scope on the new hour", func() bool {
		for _, q := range boardScopeQueries(fake)[before:] {
			if strings.Contains(q, "2026-11-13T17:00:00Z") {
				return true
			}
		}
		return false
	})
}

// boardCardsByLane lists served card keys per shown lane.
func boardCardsByLane(kb *inputs.Kanban) map[string][]string {
	out := map[string][]string{}
	for _, col := range kb.Columns() {
		var keys []string
		for _, c := range kb.ColumnCards(col.Key) {
			keys = append(keys, string(c.Key))
		}
		out[string(col.Key)] = keys
	}
	return out
}

// TestBoard_Build: the page holds the hidden alert and one Kanban with
// LaneLimit 20 filling the page; the filter fields exist with their refs.
// Nothing composes outside the glimmer file.
func TestBoard_Build(t *testing.T) {
	board := newBoardWithFake(t, newBoardFake(t))
	kb := boardKanban(t, board)

	if kb.LaneLimit != 20 {
		t.Errorf("LaneLimit = %d, want 20", kb.LaneLimit)
	}
	if h, v := kb.Hints.StretchH, kb.Hints.StretchV; h != 1 || v != 1 {
		t.Errorf("Board1 stretch = (%d, %d), want (1, 1)", h, v)
	}
	alert, _ := core.FindByID(board, "board-alert").(*inputs.NotificationList)
	if alert == nil {
		t.Fatal("Board page has no board-alert")
	}
	if alert.IsVisible() {
		t.Error("board-alert is visible at build; it shows only on a refused move")
	}
	wantRefs := []string{"kind", "title", "state.name", "assignee.name", "createdAt"}
	fields := kb.FilterFields()
	if len(fields) != len(wantRefs) {
		t.Fatalf("filter fields = %d, want %d", len(fields), len(wantRefs))
	}
	for i, ref := range wantRefs {
		if fields[i].Ref != ref {
			t.Errorf("filter field %d ref = %q, want %q", i, fields[i].Ref, ref)
		}
	}
	if kb.Source() == nil {
		t.Error("Board1 has no source after NewBoard")
	}
	if !kb.HasSavedFilterStore() {
		t.Error("Board1 has no saved-filter store with a token configured")
	}
}

// TestBoard_DesignerTreeHoldsNoWiring: the designer owns Build()'s tree
// and runs none of wireBoard — a tree built without it binds no source,
// store or move source. The glimmer file carries no Wires or Data either.
func TestBoard_DesignerTreeHoldsNoWiring(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })
	board := unmountAtEnd(t, &Board{BaseWidget: core.NewBaseWidget("board")})
	board.Build()
	kb, _ := core.FindByID(board, "Board1").(*inputs.Kanban)
	if kb == nil {
		t.Fatal("Board tree has no Board1")
	}
	if kb.Source() != nil {
		t.Error("designer tree has a source; wiring belongs in wireBoard, not Build")
	}
	if kb.HasSavedFilterStore() {
		t.Error("designer tree has a saved-filter store; wiring belongs in wireBoard, not Build")
	}
}

// TestBoard_LanesLoadUntilTicketsAnswer: with the tickets reply held,
// once the lanes exist and the board has appeared, no lane shows a
// "No cards" label and every lane's body holds the two loading
// placeholders; after the reply is released and the page pumped, no
// lane has a loading placeholder and the reply's ticket is in the lane
// that collects its state.
func TestBoard_LanesLoadUntilTicketsAnswer(t *testing.T) {
	fake := newBoardFake(t)
	fake.ticketsGate = make(chan struct{})
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "show default lanes", func() bool {
		return len(kb.Columns()) == 4
	})
	// newBoardWithFake fired Appear, so the board is in flight on its
	// first load: the held tickets reply has not answered yet.
	pumpBoard(t, board, "show loading lanes", func() bool {
		for _, col := range kb.Columns() {
			lane := "Board1.col." + string(col.Key)
			if core.FindByID(board, lane+".colempty") != nil {
				return false
			}
			body, _ := core.FindByID(board, lane+".colbody").(core.Widget)
			if body == nil {
				return false
			}
			for i := 0; i < 2; i++ {
				if core.FindByID(body, lane+".colload."+strconv.Itoa(i)) == nil {
					return false
				}
			}
		}
		return true
	})
	if len(kb.Cards()) != 0 {
		t.Fatalf("cards = %d while the tickets reply is held, want none", len(kb.Cards()))
	}

	close(fake.ticketsGate)
	pumpBoard(t, board, "serve the reply's cards", func() bool {
		for _, col := range kb.Columns() {
			if core.FindByID(board, "Board1.col."+string(col.Key)+".colload.0") != nil {
				return false
			}
		}
		return len(kb.ColumnCards("working")) == 2
	})
	// t2 is a working ticket: its tile is in the Working lane.
	if core.FindByID(board, "Board1.card.working.t2") == nil {
		t.Error("tile for t2 not in the working lane after the reply")
	}
}

// TestBoard_FirstRunDefaultLanes: with no saved layout, the states'
// arrival publishes the vocabulary and the four default lanes, and the
// board serves every ticket a lane collects — but not the archived one,
// which no lane collects.
func TestBoard_FirstRunDefaultLanes(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "show default lanes", func() bool {
		return len(kb.Columns()) == 4
	})
	var titles []string
	for _, col := range kb.Columns() {
		titles = append(titles, col.Title)
	}
	for i, want := range []string{"Queued", "Working", "Needs me", "Done"} {
		if titles[i] != want {
			t.Fatalf("lanes = %q, want Queued/Working/Needs me/Done", titles)
		}
	}
	// The vocabulary covers every served state name, archived included.
	names := map[string]bool{}
	for _, v := range kb.Values() {
		names[string(v.Key)] = true
	}
	for _, want := range []string{"queued", "working", "needs_person", "in_review", "done", "archived"} {
		if !names[want] {
			t.Errorf("vocabulary misses %q", want)
		}
	}
	// Served cards follow the lanes; the archived ticket is in no lane.
	pumpBoard(t, board, "serve laned cards", func() bool {
		byLane := boardCardsByLane(kb)
		n := 0
		for _, keys := range byLane {
			n += len(keys)
		}
		return n == 7
	})
	byLane := boardCardsByLane(kb)
	var served []string
	for _, keys := range byLane {
		served = append(served, keys...)
	}
	for _, s := range served {
		if s == "t8" {
			t.Error("archived ticket t8 is served, though no lane collects archived")
		}
	}
	if len(byLane["queued"]) != 1 || byLane["queued"][0] != "t1" {
		t.Errorf("queued lane = %q, want [t1]", byLane["queued"])
	}
	// A server event (the source's reload) updates the board.
	pumpBoard(t, board, "record tickets request", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.ticketsQueries) > 0
	})
	// The request asks only for the states the lanes collect: the laned
	// ids are in the stateId filter and the archived id never is.
	pumpBoard(t, board, "narrow the tickets request to laned states", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		for _, q := range fake.ticketsQueries {
			if strings.Contains(q, "stateId:") && strings.Contains(q, "st-queued") {
				return true
			}
		}
		return false
	})
	fake.mu.Lock()
	defer fake.mu.Unlock()
	narrowed := 0
	for _, q := range fake.ticketsQueries {
		if !strings.Contains(q, "stateId:") {
			continue
		}
		narrowed++
		if strings.Contains(q, "st-archived") {
			t.Errorf("narrowed tickets request asks for archived: %s", q)
		}
		for _, want := range []string{"st-queued", "st-working", "st-needs", "st-review", "st-done-plan", "st-done-task"} {
			if !strings.Contains(q, want) {
				t.Errorf("narrowed tickets request misses %s: %s", want, q)
			}
		}
	}
	if narrowed == 0 {
		t.Error("no tickets request carried the lane scope")
	}
}

// TestBoard_CardsReadLikeTickets: an epic task row shows its kind's icon
// and label, its title, its state's label and its assignee.
func TestBoard_CardsReadLikeTickets(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "serve the needs_person card", func() bool {
		for _, c := range kb.ColumnCards("needs-me") {
			if string(c.Key) == "t4" {
				return true
			}
		}
		return false
	})
	var card *inputs.KanbanCard
	for _, c := range kb.ColumnCards("needs-me") {
		if string(c.Key) == "t4" {
			c := c
			card = &c
		}
	}
	if card == nil {
		t.Fatal("t4 not served in the Needs me lane")
	}
	if card.IconLabel != "Epic task" || card.Icon != "check_box" {
		t.Errorf("card icon label/icon = %q/%q, want Epic task/check_box", card.IconLabel, card.Icon)
	}
	if card.Title != "Epic 445.2 — review" {
		t.Errorf("card title = %q", card.Title)
	}
	if card.Badge != "Needs Person" {
		t.Errorf("card badge = %q, want the state's label", card.Badge)
	}
	if len(card.Assignees) != 1 || card.Assignees[0] != "Rick" {
		t.Errorf("card assignees = %q, want [Rick]", card.Assignees)
	}
}

// TestBoard_CardBadgeToneFollowsState: the tickets request selects the
// state's category, state type and turn, and each card's badge tone is
// the tone of its state row's three fields — the computer's todo
// neutral, the computer's in progress Info, a person's open turn
// Warning, done Success.
func TestBoard_CardBadgeToneFollowsState(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	want := map[string]inputs.Tone{
		"t1": inputs.ToneNeutral, // computer, todo
		"t2": inputs.ToneInfo,    // computer, in progress
		"t4": inputs.ToneWarning, // human, open
		"t5": inputs.ToneWarning, // human, open
		"t6": inputs.ToneSuccess, // done
	}
	served := func() map[string]inputs.KanbanCard {
		out := map[string]inputs.KanbanCard{}
		for _, c := range kb.Cards() {
			out[string(c.Key)] = c
		}
		return out
	}
	pumpBoard(t, board, "serve the toned cards", func() bool {
		got := served()
		for key := range want {
			if _, ok := got[key]; !ok {
				return false
			}
		}
		return true
	})
	got := served()
	for key, tone := range want {
		if got[key].BadgeTone != tone {
			t.Errorf("card %s badge tone = %v, want %v (badge %q)", key, got[key].BadgeTone, tone, got[key].Badge)
		}
	}

	queries := boardScopeQueries(fake)
	if len(queries) == 0 {
		t.Fatal("no tickets request was made")
	}
	q := queries[len(queries)-1]
	open := strings.Index(q, "state {")
	if open < 0 {
		t.Fatalf("tickets request selects no state relation: %s", q)
	}
	sel := q[open:]
	if end := strings.Index(sel, "}"); end >= 0 {
		sel = sel[:end]
	}
	for _, field := range []string{"name", "category", "stateType", "turn"} {
		if !strings.Contains(sel, field) {
			t.Errorf("tickets request's state selection %q misses %s", sel, field)
		}
	}
}

// TestBoard_ChipBarRuleReachesServer: a rule set on the Kind field is
// pushed to the tickets request.
func TestBoard_ChipBarRuleReachesServer(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "record tickets request", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.ticketsQueries) > 0
	})
	fake.mu.Lock()
	before := len(fake.ticketsQueries)
	fake.mu.Unlock()
	kb.SetColumnRule(boardFieldKind, predicate.Node{
		Op: predicate.OpIn, Ref: "kind", Val: []any{"plans", "epictasks"},
	})
	pumpBoard(t, board, "push the kind rule", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		for _, q := range fake.ticketsQueries[before:] {
			// Text lowers case-insensitively: kind IN (plans, epictasks)
			// reads as an _or of _ilike leaves.
			if strings.Contains(q, "kind:") && strings.Contains(q, "plans") && strings.Contains(q, "epictasks") {
				return true
			}
		}
		return false
	})
}

// TestBoard_SavedFilterReachesServer: a saved filter applied through the
// picker (ApplySavedFilter) reaches the tickets request the same way.
func TestBoard_SavedFilterReachesServer(t *testing.T) {
	fake := newBoardFake(t)
	fake.savedFilterQuery = inputs.EncodeTreeQuery(inputs.TreeQuery{
		Where: predicate.Node{Op: predicate.OpEq, Ref: "kind", Val: "epictasks"},
	})
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "list the saved filter", func() bool {
		return len(kb.SavedFilters()) == 1
	})
	filters := kb.SavedFilters()
	fake.mu.Lock()
	before := len(fake.ticketsQueries)
	fake.mu.Unlock()
	if err := kb.ApplySavedFilter(filters[0].ID); err != nil {
		t.Fatalf("ApplySavedFilter: %v", err)
	}
	pumpBoard(t, board, "push the saved filter", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		for _, q := range fake.ticketsQueries[before:] {
			if strings.Contains(q, "kind:") && strings.Contains(q, "epictasks") {
				return true
			}
		}
		return false
	})
	if active, ok := kb.ActiveSavedFilter(); !ok || active.Name != "epic tasks" {
		t.Errorf("active filter = %+v, want the applied one", active)
	}
}

// TestBoard_MoveSendsStateId: dragging a needs_person card stages one
// target per legal edge with verb-and-state labels, in the lanes
// collecting those states; dropping sends updateTickets with that
// state's id.
func TestBoard_MoveSendsStateId(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "serve the needs_person card", func() bool {
		return len(kb.ColumnCards("needs-me")) > 0
	})
	// The moves guide needs the transitions; pump until the staged drag
	// shows both edges.
	pumpBoard(t, board, "stage both move targets", func() bool {
		kb.StageCardDrag("t4", -1)
		defer kb.EndStagedDrag()
		labels, _ := boardDropZones(kb)
		return len(labels) == 2
	})
	kb.StageCardDrag("t4", -1)
	labels, lanes := boardDropZones(kb)
	kb.EndStagedDrag()
	if len(labels) != 2 || labels[0] != "Resume → Working" || labels[1] != "Finish → Done" {
		t.Fatalf("drop targets = %q, want [Resume → Working, Finish → Done]", labels)
	}
	if len(lanes) != 2 || lanes[0] != "working" || lanes[1] != "done" {
		t.Fatalf("drop lanes = %q, want [working done]", lanes)
	}
	// A legal move into a state no lane collects (archived) has no
	// target: the guide's edges all land in lanes here, so assert the
	// filter directly — a target for archived would be dropped.
	targets := board.moves.MoveTargets("t4")
	if len(targets) != 2 {
		t.Fatalf("move targets = %d, want 2", len(targets))
	}
	// Dropping on Finish writes the done state id.
	done := make(chan bool, 1)
	board.moves.MoveCard("t4", targets[1], 0, func(ok bool) { done <- ok })
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("MoveCard reported failure on an accepted write")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("MoveCard never called done")
	}
	pumpBoard(t, board, "record the update", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.updates) > 0
	})
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.updates) != 1 || fake.updates[0]["stateId"] != "st-done-task" {
		t.Errorf("updates = %v, want one write of stateId st-done-task", fake.updates)
	}
}

// TestBoard_RefusedMoveShowsAlert: a refused write shows "title: error"
// in the alert and the card stays.
func TestBoard_RefusedMoveShowsAlert(t *testing.T) {
	fake := newBoardFake(t)
	fake.refuseMoves = true
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "serve the needs_person card", func() bool {
		return len(kb.ColumnCards("needs-me")) > 0
	})
	pumpBoard(t, board, "learn the move targets", func() bool {
		return len(board.moves.MoveTargets("t4")) == 2
	})
	targets := board.moves.MoveTargets("t4")
	done := make(chan bool, 1)
	board.moves.MoveCard("t4", targets[0], 0, func(ok bool) { done <- ok })
	select {
	case ok := <-done:
		if ok {
			t.Fatal("MoveCard reported success on a refused write")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("MoveCard never called done")
	}
	pumpBoard(t, board, "show the refusal", func() bool {
		alert, _ := core.FindByID(board, "board-alert").(*inputs.NotificationList)
		return alert != nil && alert.Open
	})
	alert, _ := core.FindByID(board, "board-alert").(*inputs.NotificationList)
	if alert == nil {
		t.Fatal("Board page has no board-alert")
	}
	if !strings.Contains(alert.BodyText(), "Epic 445.2 — review") || !strings.Contains(alert.BodyText(), "needs a human") {
		t.Errorf("alert body = %q, want the title and the refusal", alert.BodyText())
	}
	// The card stays where it was.
	stayed := false
	for _, c := range kb.ColumnCards("needs-me") {
		if string(c.Key) == "t4" {
			stayed = true
		}
	}
	if !stayed {
		t.Error("t4 left its lane after a refused move")
	}
}

// boardClickRig serves the fake board in a window and answers a click helper
// and the centre of the in-progress ticket t2's tile.
func boardClickRig(t *testing.T) (board *Board, click func(render.ScreenPoint, time.Time), card render.ScreenPoint) {
	t.Helper()
	prevAuto := ticketChatAutoConnect
	ticketChatAutoConnect = false
	t.Cleanup(func() { ticketChatAutoConnect = prevAuto })
	board = newBoardWithFake(t, newBoardFake(t))
	kb := boardKanban(t, board)
	pumpBoard(t, board, "serve the in-progress card", func() bool {
		return len(kb.ColumnCards("working")) > 0
	})
	mw := newTestWindow(t, board)
	prev := dispatch.SetActiveDispatcher(mw.Dispatcher())
	t.Cleanup(func() {
		if board.ticket != nil {
			board.ticket.dlg.Close()
		}
		dispatch.SetActiveDispatcher(prev)
	})
	mw.MeasureAndLayout(1400, 860)
	// The tiles reconcile in on data arrival; lay out again so their
	// bounds are where they draw.
	board.Update()
	mw.MeasureAndLayout(1400, 860)
	tile, _ := core.FindByID(board, "Board1.card.working.t2").(*inputs.Card)
	if tile == nil {
		t.Fatal("t2 tile not found in the working lane")
	}
	b := tile.Bounds()
	click = func(pt render.ScreenPoint, when time.Time) {
		mw.Dispatcher().SimulateClick(board, core.MouseButtonLeft, pt, 0, when)
		board.Update()
	}
	return board, click, render.ScreenPoint{X: b.X + b.W/2, Y: b.Y + b.H/2}
}

// TestBoard_ClickOpensTicketDialog: one click on a card opens its ticket in
// a dialog over the board, inside the screen, and a click outside the dialog
// closes it and lets the ticket go. The same card opens again.
func TestBoard_ClickOpensTicketDialog(t *testing.T) {
	board, click, card := boardClickRig(t)
	left := 0
	board.OnOpen = func(string, string) { left++ }
	now := time.Now()
	for round := range 2 {
		click(card, now)
		tk := board.ticket
		if tk == nil || !tk.dlg.IsOpen() {
			t.Fatalf("round %d: a click on the card opened no dialog", round)
		}
		if tk.currentID != "t2" || tk.ticketChat.TicketID() != "t2" {
			t.Fatalf("round %d: dialog shows %q, thread %q, want t2", round, tk.currentID, tk.ticketChat.TicketID())
		}
		if st, _ := core.FindByID(tk.host, "ticket-detail-state").(*inputs.ComboBox); st == nil || st.RenderValue == nil || st.RenderValue(nil) != "Working" {
			t.Errorf("round %d: dialog state picker does not show Working", round)
		}
		b := tk.dlg.Bounds()
		if b.X <= 0 || b.Y <= 0 || b.X+b.W >= 1400 || b.Y+b.H >= 860 {
			t.Errorf("round %d: dialog %v leaves no backdrop to click on 1400x860", round, b)
		}
		now = now.Add(5 * time.Second)
		click(render.ScreenPoint{X: b.X + b.W/2, Y: b.Y + 4}, now)
		if !tk.dlg.IsOpen() {
			t.Fatalf("round %d: a click inside the dialog closed it", round)
		}
		now = now.Add(5 * time.Second)
		click(render.ScreenPoint{X: 4, Y: 4}, now)
		if tk.dlg.IsOpen() {
			t.Fatalf("round %d: a click outside left the dialog open", round)
		}
		if tk.currentID != "" || tk.ticketChat.TicketID() != "" {
			t.Errorf("round %d: the closed dialog still holds %q", round, tk.currentID)
		}
		now = now.Add(5 * time.Second)
	}
	if left != 0 {
		t.Errorf("opening a card went to the Tickets page %d times, want 0", left)
	}
}

// TestBoard_DoubleClickKeepsDialogOpen: the second press of a double-click
// lands on the backdrop of the dialog the first one opened; it must not
// close it.
func TestBoard_DoubleClickKeepsDialogOpen(t *testing.T) {
	board, click, _ := boardClickRig(t)
	board.openTicket("t2")
	outside := render.ScreenPoint{X: 4, Y: 4}
	click(outside, board.ticket.openedAt.Add(100*time.Millisecond))
	if !board.ticket.dlg.IsOpen() {
		t.Fatal("the second click of a double-click closed the dialog")
	}
	click(outside, board.ticket.openedAt.Add(2*time.Second))
	if board.ticket.dlg.IsOpen() {
		t.Fatal("a later click outside left the dialog open")
	}
}

// TestBoard_DialogOpensInTickets: the dialog's Open in Tickets closes it and
// hands OnOpen the ticket id and kind, for an in-progress ticket the Tickets
// queue does not list.
func TestBoard_DialogOpensInTickets(t *testing.T) {
	board, click, card := boardClickRig(t)
	var opened [][2]string
	board.OnOpen = func(id, kind string) { opened = append(opened, [2]string{id, kind}) }
	now := time.Now()
	click(card, now)
	btn, _ := core.FindByID(board.ticket.dlg, "board-ticket-open").(*inputs.Button)
	if btn == nil {
		t.Fatal("no Open in Tickets button in the dialog")
	}
	b := btn.Bounds()
	click(render.ScreenPoint{X: b.X + b.W/2, Y: b.Y + b.H/2}, now.Add(5*time.Second))
	if board.ticket.dlg.IsOpen() {
		t.Error("the dialog stayed open over the Tickets page")
	}
	if len(opened) != 1 || opened[0] != [2]string{"t2", "epictasks"} {
		t.Fatalf("opened = %v, want [[t2 epictasks]]", opened)
	}
}

// boardDropZones walks the board in layout order collecting the staged
// drop target rows: each row's label text and the lane holding it. Drop
// rows read Board1.drop.<lane>.<i> with the text in <id>.label.
func boardDropZones(kb *inputs.Kanban) (labels, lanes []string) {
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if w == nil {
			return
		}
		if lbl, ok := w.(*inputs.Label); ok {
			id := lbl.ID()
			if strings.HasPrefix(id, "Board1.drop.") && strings.HasSuffix(id, ".label") {
				parts := strings.Split(id, ".")
				if len(parts) == 5 {
					labels = append(labels, lbl.Text)
					lanes = append(lanes, parts[2])
				}
				return
			}
		}
		for _, ch := range w.Children() {
			walk(ch)
		}
	}
	walk(kb)
	return labels, lanes
}

// TestBoard_SavedLayoutWins: a saved arrangement replaces the default
// lanes and survives the states arriving later.
func TestBoard_SavedLayoutWins(t *testing.T) {
	fake := newBoardFake(t)
	fake.statesGate = make(chan struct{})
	fake.savedLayout = inputs.EncodeKanbanLayout(inputs.KanbanLayout{Lanes: []inputs.KanbanColumn{
		{Key: "queued", Title: "Queued", Values: []data.Key{"queued"}},
		{Key: "done", Title: "Done", Values: []data.Key{"done"}},
	}})
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	// The saved layout lands before the states are allowed through.
	pumpBoard(t, board, "apply the saved layout", func() bool {
		cols := kb.Columns()
		return len(cols) == 2 && cols[0].Title == "Queued" && cols[1].Title == "Done"
	})
	close(fake.statesGate)
	pumpBoard(t, board, "publish the vocabulary", func() bool {
		return len(kb.Values()) == 6
	})
	cols := kb.Columns()
	if len(cols) != 2 || cols[0].Title != "Queued" || cols[1].Title != "Done" {
		t.Fatalf("lanes after states arrived = %+v, want the saved Queued/Done", cols)
	}
	// The Done lane serves done tickets; Queued serves t1. The cards
	// arrive on the adapter's poll after the lane scope narrows, a frame
	// or two after the vocabulary publishes, so wait for them the same
	// way every other board test waits for its cards.
	pumpBoard(t, board, "serve the saved lanes", func() bool {
		for _, want := range []string{"t1", "t6", "t7"} {
			found := false
			for _, col := range kb.Columns() {
				for _, c := range kb.ColumnCards(col.Key) {
					if string(c.Key) == want {
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	})
	cols = kb.Columns()
	served := map[string]bool{}
	for _, col := range cols {
		for _, c := range kb.ColumnCards(col.Key) {
			served[string(c.Key)] = true
		}
	}
	for _, want := range []string{"t1", "t6", "t7"} {
		if !served[want] {
			t.Errorf("saved lanes do not serve %q", want)
		}
	}
}

// TestBoard_ReloadKeepsTiles: a source reload updates the board, and a
// card that did not change keeps its tile.
func TestBoard_ReloadKeepsTiles(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "serve cards", func() bool {
		return len(kb.ColumnCards("queued")) == 1
	})
	before, _ := core.FindByID(board, "Board1.card.queued.t1").(*inputs.Card)
	if before == nil {
		t.Fatal("t1 tile not found before reload")
	}
	board.src.Reload()
	pumpBoard(t, board, "re-serve cards after reload", func() bool {
		return len(kb.ColumnCards("queued")) == 1
	})
	after, _ := core.FindByID(board, "Board1.card.queued.t1").(*inputs.Card)
	if after == nil {
		t.Fatal("t1 tile not found after reload")
	}
	if after != before {
		t.Error("t1 tile was rebuilt across a reload that changed nothing; reconcile must keep it")
	}
}

// TestBoard_SteadyStateLayoutDirtiesNothing: a settled Board page stays
// clean across further identical passes — the host re-runs Layout on the
// whole tree every frame, so a Layout that repaints bubbles to the root
// and re-rasterises the window at the frame rate.
func TestBoard_SteadyStateLayoutDirtiesNothing(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)
	pumpBoard(t, board, "serve cards", func() bool {
		n := 0
		for _, col := range kb.Columns() {
			n += len(kb.ColumnCards(col.Key))
		}
		return n > 0
	})
	// Serving the first cards is not settled: the workflow states, the
	// filter options and the extras request can still land and rebuild
	// or restyle tiles. Pump until every pending fetch has been applied,
	// judged by the state the page exposes: the vocabulary and lanes
	// published, each filter field's options set, the extras answers
	// re-projected onto the cards (t2's tier caption, t5's progress
	// text), and no fetch still waiting for the page to ask after it.
	// The layout passes below then run against a board that has nothing
	// left to apply. A quiet stretch with no new tickets or extras
	// request then covers a fetch still in flight when the captions
	// landed, whose answer re-projects the cards on drain.
	pumpBoard(t, board, "settle the board", func() bool {
		text, _ := core.FindByID(board, "Board1.progresstext.t5.progress").(*inputs.Label)
		return len(kb.Values()) > 0 && len(kb.Columns()) == 4 &&
			board.kindOptsSet && board.assigneeOptsSet && board.stateOptsSet &&
			boardCaption(board, "t2") == "mid" && text != nil && text.Text == "3 of 7" &&
			board.scopeOwn == 0 && !board.extrasStale &&
			board.extrasFetches == board.adapter.Fetches()
	})
	settleBoard(t, board, fake)

	host := inputs.NewContainer("tab-host")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.AddChild(board)
	board.SetStretch(1, 1)
	vp := render.Rect{W: 1200, H: 700}
	pass := func() {
		host.Measure(render.Constraints{MaxW: vp.W, MaxH: vp.H})
		host.Layout(vp)
	}
	pass()
	pass()
	core.ClearSubtreeRepaint(host)
	pass()
	var dirty []string
	dirtyWidgets(host, &dirty)
	if len(dirty) > 0 {
		t.Errorf("a steady-state Layout of the Board page dirtied %d widget(s), first %v — layout must be side-effect free", len(dirty), dirty[:min(len(dirty), 8)])
	}
}

// TestBoard_GlimmerFileRoundTrips: the board's glimmer file parses and
// re-emits byte-identically, so the designer opens what ships. The file
// holds the tree and the two wires that open a card; no datasets.
func TestBoard_GlimmerFileRoundTrips(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("board.glimmer.go", reg)
	if err != nil {
		t.Fatalf("goread board.glimmer.go: %v", err)
	}
	if doc.Root.Type != "Board" {
		t.Fatalf("root type = %q, want Board", doc.Root.Type)
	}
	var signals []string
	for _, w := range doc.Wires {
		signals = append(signals, w.SenderID+"."+w.SignalName+" -> "+w.Method)
	}
	want := []string{"Board1.CardClicked -> openTicket", "Board1.CardActivated -> openTicket"}
	if !slices.Equal(signals, want) {
		t.Errorf("board.glimmer.go wires = %q, want %q; data binding lives in board.go", signals, want)
	}
	out, err := gowrite.Build("board.glimmer.go", doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	original, err := os.ReadFile("board.glimmer.go")
	if err != nil {
		t.Fatalf("read original: %v", err)
	}
	norm := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
	if string(norm(out)) != string(norm(original)) {
		t.Errorf("board.glimmer.go no-op save produced a diff:\n--- want ---\n%s\n--- got ---\n%s", original, out)
	}
}

// boardCaption is a served tile's field caption (Board1.fields.<key>), or
// "" when the tile shows none.
func boardCaption(board *Board, key string) string {
	lbl, _ := core.FindByID(board, "Board1.fields."+key).(*inputs.Label)
	if lbl == nil {
		return ""
	}
	return lbl.Text
}

// TestBoard_CardFields: the page declares the ticket board's card-field
// vocabulary with Changed, Tier and Progress shown; the tickets request selects the
// parent's title; a card carries its field values, and its caption shows
// the Changed text.
func TestBoard_CardFields(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	var keys []string
	for _, f := range kb.CardFields() {
		keys = append(keys, f.Key)
	}
	if got := strings.Join(keys, ","); got != "kind,state,assignee,parent,changed,tier,progress,created" {
		t.Errorf("card fields = %s, want kind,state,assignee,parent,changed,tier,progress,created", got)
	}
	if got := strings.Join(kb.ShownCardFields(), ","); got != "changed,tier,progress" {
		t.Errorf("shown card fields = %v, want [changed tier progress]", got)
	}

	pumpBoard(t, board, "serve t1 and t4", func() bool {
		return boardCaption(board, "t1") != "" && len(kb.ColumnCards("needs-me")) > 0
	})
	if got := boardCaption(board, "t1"); got != "12m" {
		t.Errorf("t1 caption = %q, want the Changed text 12m", got)
	}
	var t4 inputs.KanbanCard
	for _, c := range kb.Cards() {
		if c.Key == "t4" {
			t4 = c
		}
	}
	vals := map[string]inputs.KanbanCardValue{}
	for _, v := range t4.Values {
		vals[v.Key] = v
	}
	if vals["parent"].Text != "Epic 447 — docs" {
		t.Errorf("t4 parent value = %q, want the parent's title", vals["parent"].Text)
	}
	if vals["state"].Text != "Needs Person" || vals["state"].Tone != inputs.ToneWarning {
		t.Errorf("t4 state value = %+v, want Needs Person in Warning", vals["state"])
	}
	if vals["kind"].Text != "Epic task" || vals["assignee"].Text != "Rick" || vals["created"].Text != "3w" {
		t.Errorf("t4 values = %+v, want kind Epic task, assignee Rick, created 3w", t4.Values)
	}

	queries := boardScopeQueries(fake)
	if len(queries) == 0 {
		t.Fatal("no tickets request was made")
	}
	q := queries[len(queries)-1]
	open := strings.Index(q, "parent {")
	if open < 0 {
		t.Fatalf("tickets request selects no parent relation: %s", q)
	}
	sel := q[open:]
	if end := strings.Index(sel, "}"); end >= 0 {
		sel = sel[:end]
	}
	if !strings.Contains(sel, "title") {
		t.Errorf("tickets request's parent selection %q misses title", sel)
	}
}

// TestBoard_CardChangedFollowsTheMinute: advancing the test clock a
// minute re-projects the held rows — t1's caption reads 13m — with no
// tickets request, and keeps the same tile.
func TestBoard_CardChangedFollowsTheMinute(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "show t1's Changed caption", func() bool {
		return boardCaption(board, "t1") == "12m" && len(kb.Columns()) == 4
	})
	// Let the first fetches settle, so the count below is steady.
	settled := len(boardScopeQueries(fake))
	testwait.Quiet(t, 100*time.Millisecond, "the first fetches to settle", func() {
		kb.Update()
		board.Update()
	}, func() bool {
		n := len(boardScopeQueries(fake))
		if n == settled {
			return false
		}
		settled = n
		return true
	})
	tile, _ := core.FindByID(board, "Board1.card.queued.t1").(*inputs.Card)
	if tile == nil {
		t.Fatal("t1 tile not found")
	}
	fake.setNow(boardNow.Add(time.Minute))
	pumpBoard(t, board, "move t1's Changed caption on", func() bool {
		return boardCaption(board, "t1") == "13m"
	})
	testwait.StaysDo(t, 50*time.Millisecond, "the minute's turn not to request tickets", func() {
		kb.Update()
		board.Update()
	}, func() bool {
		return len(boardScopeQueries(fake)) == settled
	})
	if n := len(boardScopeQueries(fake)); n != settled {
		t.Errorf("the minute's turn made %d tickets request(s), want none", n-settled)
	}
	if after, _ := core.FindByID(board, "Board1.card.queued.t1").(*inputs.Card); after != tile {
		t.Error("t1 tile was rebuilt across the minute's turn; reconcile must keep it")
	}
}

// settleBoard runs frames until neither the tickets nor the extras
// request count has moved for a stretch, so a count read after it is
// steady.
func settleBoard(t *testing.T, board *Board, fake *boardFake) {
	t.Helper()
	kb := boardKanban(t, board)
	tq, eq := len(boardScopeQueries(fake)), len(boardExtrasQueries(fake))
	testwait.Quiet(t, 150*time.Millisecond, "board queries to settle", func() {
		kb.Update()
		board.Update()
	}, func() bool {
		n, m := len(boardScopeQueries(fake)), len(boardExtrasQueries(fake))
		if n == tq && m == eq {
			return false
		}
		tq, eq = n, m
		return true
	})
}

// TestBoard_ExtrasOneRequestPerLoad: loading the page makes exactly one
// extras request, naming the held epic tasks and every held ticket as a
// parent; the card shows the tier in its caption and a progress bar row
// counting children by category. A reload with the same tickets makes
// one more only because the tickets source changed, and the minute's
// turn makes none.
func TestBoard_ExtrasOneRequestPerLoad(t *testing.T) {
	fake := newBoardFake(t)
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "show t2's tier and t5's progress", func() bool {
		_, bar := core.FindByID(board, "Board1.bar.t5.progress").(*inputs.Container)
		return boardCaption(board, "t2") == "mid" && bar && len(kb.Columns()) == 4
	})
	settleBoard(t, board, fake)
	reqs := boardExtrasQueries(fake)
	if len(reqs) != 1 {
		t.Fatalf("loading the page made %d extras requests, want exactly 1", len(reqs))
	}
	q := reqs[0].Query
	if !strings.Contains(q, "epicTasks: epicTasks(") || !strings.Contains(q, "children: tickets(filter: {parentId: {_in: $parents}})") {
		t.Errorf("extras document = %s, want the epicTasks and children aliases", q)
	}
	if strings.Contains(q, "tasks: tasks(") {
		t.Errorf("extras document asks after tasks with no task on the board: %s", q)
	}
	ids := func(name string) string {
		raw, _ := reqs[0].Variables[name].([]any)
		var out []string
		for _, v := range raw {
			out = append(out, v.(string))
		}
		sort.Strings(out)
		return strings.Join(out, ",")
	}
	if got := ids("epicTasks"); got != "t2,t3,t4,t7,t8" {
		t.Errorf("epicTasks ids = %s, want the held epic tasks t2,t3,t4,t7,t8", got)
	}
	if got := ids("parents"); got != "t1,t2,t3,t4,t5,t6,t7,t8" {
		t.Errorf("parent ids = %s, want every held ticket", got)
	}

	if got := boardCaption(board, "t1"); got != "12m" {
		t.Errorf("t1 (an epic, no tier) caption = %q, want 12m alone", got)
	}
	text, _ := core.FindByID(board, "Board1.progresstext.t5.progress").(*inputs.Label)
	if text == nil || text.Text != "3 of 7" {
		t.Errorf("t5's progress text = %v, want 3 of 7 (the dropped child not counted)", text)
	}
	for _, c := range kb.Cards() {
		if c.Key != "t5" {
			continue
		}
		for _, v := range c.Values {
			if v.Key == "progress" && (v.Tone != inputs.ToneInfo || math.Abs(v.Progress-3.0/7.0) > 1e-9) {
				t.Errorf("t5 progress = %+v, want 3/7 in Info", v)
			}
		}
	}
	if _, bar := core.FindByID(board, "Board1.bar.t1.progress").(*inputs.Container); bar {
		t.Error("t1 has a progress row with no children")
	}

	// A reload with the same tickets: one more, because the source changed.
	board.src.Reload()
	pumpBoard(t, board, "ask the extras again after the reload", func() bool {
		return len(boardExtrasQueries(fake)) >= 2
	})
	settleBoard(t, board, fake)
	if n := len(boardExtrasQueries(fake)); n != 2 {
		t.Errorf("a reload with the same tickets made %d extras requests, want 1", n-1)
	}

	// The minute's turn re-projects the cards without asking again.
	fake.setNow(boardNow.Add(time.Minute))
	pumpBoard(t, board, "move t1's Changed caption on", func() bool {
		return boardCaption(board, "t1") == "13m"
	})
	settleBoard(t, board, fake)
	if n := len(boardExtrasQueries(fake)); n != 2 {
		t.Errorf("the minute's turn made %d extras request(s), want none", n-2)
	}
	if got := boardCaption(board, "t2"); got != "mid" {
		t.Errorf("t2 caption after the minute = %q, want mid kept", got)
	}
}

// TestBoard_ExtrasWaitForTheLaneScope: when the tickets land before the
// workflow states — the first walk unscoped, holding a ticket no lane
// collects — the page asks nothing about them; once the states arrive
// and the lane scope reaches the source, the scoped rows are asked after
// in exactly one extras request, which does not name that ticket.
func TestBoard_ExtrasWaitForTheLaneScope(t *testing.T) {
	fake := newBoardFake(t)
	gate := make(chan struct{})
	var opened sync.Once
	open := func() { opened.Do(func() { close(gate) }) }
	// Runs before the server's Close, which waits on the held answer.
	t.Cleanup(open)
	fake.statesGate = gate
	fake.unscopedRow = true
	board := newBoardWithFake(t, fake)

	pumpBoard(t, board, "hold the unscoped tickets", func() bool {
		_, held := board.adapter.Record("t9")
		return held && board.adapter.Fetches() > 0
	})
	settleBoard(t, board, fake)
	if n := len(boardExtrasQueries(fake)); n != 0 {
		t.Fatalf("the page made %d extras request(s) before the lanes were known, want none", n)
	}

	open()
	pumpBoard(t, board, "show t2's tier once the lanes scope the tickets", func() bool {
		return boardCaption(board, "t2") == "mid"
	})
	settleBoard(t, board, fake)
	reqs := boardExtrasQueries(fake)
	if len(reqs) != 1 {
		t.Fatalf("one page load made %d extras requests, want exactly 1", len(reqs))
	}
	parents, _ := reqs[0].Variables["parents"].([]any)
	for _, id := range parents {
		if id == "t9" {
			t.Errorf("the extras request names t9, which only the unscoped walk held: %v", parents)
		}
	}
	if _, held := board.adapter.Record("t9"); held {
		t.Error("the scoped walk still holds t9")
	}
}

// TestBoard_CompactLayoutKeepsProgressText: a stored layout with Compact on
// and the assignee and progress fields chosen still draws the progress
// text ("3 of 7") on the epic's card at Compact density.
func TestBoard_CompactLayoutKeepsProgressText(t *testing.T) {
	fake := newBoardFake(t)
	fake.savedLayout = inputs.EncodeKanbanLayout(inputs.KanbanLayout{
		Lanes: []inputs.KanbanColumn{
			{Key: "needs-me", Title: "Needs me", Values: []data.Key{"needs_person", "in_review"}},
		},
		Card: inputs.KanbanCardLayout{Fields: []string{"assignee", "progress"}, Compact: true},
	})
	board := newBoardWithFake(t, fake)
	kb := boardKanban(t, board)

	pumpBoard(t, board, "serve t5's progress at compact", func() bool {
		lbl, _ := core.FindByID(board, "Board1.progresstext.t5.progress").(*inputs.Label)
		return lbl != nil && lbl.Text == "3 of 7"
	})
	if got := strings.Join(kb.ShownCardFields(), ","); got != "assignee,progress" {
		t.Errorf("shown card fields = %s, want assignee,progress", got)
	}
	lbl, _ := core.FindByID(board, "Board1.progresstext.t5.progress").(*inputs.Label)
	if lbl == nil || lbl.Text != "3 of 7" {
		t.Fatalf("t5 progress text = %v, want 3 of 7", lbl)
	}
}
