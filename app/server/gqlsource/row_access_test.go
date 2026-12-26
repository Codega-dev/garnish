package gqlsource

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// accessSchemaServer answers the introspection the first page consults:
// the row type carries `_access` when withAccess, and a tickets table
// with no filter/order shape otherwise. Every other request is a page
// answered by page.
func accessSchemaServer(t *testing.T, withAccess bool, page func(req gqlRequest) string) (srvURL string, queries func() []string) {
	t.Helper()
	var seen []string
	fields := `{"name":"id"},{"name":"title"},{"name":"stateId"}`
	if withAccess {
		fields += `,{"name":"_access"}`
	}
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		switch {
		case strings.Contains(req.Query, "__schema"):
			return `{"data":{"__schema":{"queryType":{"fields":[]}}}}`, 200
		case strings.Contains(req.Query, "__type"):
			// Omni's row type is the capitalised table name, plural: a
			// probe for any other name finds no type.
			if req.Variables["f"] != "Tickets" {
				return `{"data":{"__type":null}}`, 200
			}
			return `{"data":{"__type":{"fields":[` + fields + `]}}}`, 200
		}
		seen = append(seen, req.Query)
		return page(req), 200
	})
	return srv.URL, func() []string {
		return append([]string(nil), seen...)
	}
}

func accessRow() string {
	return `{"id":"t1","title":"Fix login","stateId":"s-open","_access":{"writable":["title","stateId"],"delete":false,"moves":["s-review"]}}`
}

// TestSource_AsksForRowAccess: with `_access` on the row type the first
// fetch selects `_access { writable delete moves }` and the row carries
// the answer; without it the query is byte for byte the one sent before
// this change and every row is writable.
func TestSource_AsksForRowAccess(t *testing.T) {
	url, queries := accessSchemaServer(t, true, func(gqlRequest) string {
		return listJSON("tickets", accessRow())
	})
	s := New(Config{Endpoint: url, Query: "tickets", Eager: true, Fields: []Field{
		{Name: "title", Column: inputs.TreeColumn{Title: "Title"}},
		{Name: "stateId", Column: inputs.TreeColumn{Title: "State"}},
	}})
	// No priming: the first page must learn `_access` itself.
	page, err := fetch(t, s, "", 0, 0)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	qs := queries()
	if len(qs) == 0 || !strings.Contains(qs[0], "_access { writable delete moves }") {
		t.Fatalf("first query = %v, want _access selection", qs)
	}
	if len(page.Items) != 1 {
		t.Fatalf("rows = %d, want 1", len(page.Items))
	}
	if page.Items[0].Access != core.AccessWrite || page.Items[0].FieldAccess["title"] != core.AccessWrite {
		t.Errorf("row access = %+v, want writable title", page.Items[0])
	}
	if !page.Items[0].NoDelete {
		t.Error("delete:false did not set NoDelete")
	}
	acc, ok := AccessOf(page.Items[0].Record)
	if !ok || len(acc.Moves) != 1 || acc.Moves[0] != "s-review" {
		t.Errorf("AccessOf = %+v, %v, want moves [s-review]", acc, ok)
	}

	url2, queries2 := accessSchemaServer(t, false, func(gqlRequest) string {
		return listJSON("tickets", `{"id":"t1","title":"Fix login","stateId":"s-open"}`)
	})
	s2 := New(Config{Endpoint: url2, Query: "tickets", Eager: true, Fields: []Field{
		{Name: "title", Column: inputs.TreeColumn{Title: "Title"}},
		{Name: "stateId", Column: inputs.TreeColumn{Title: "State"}},
	}})
	page2, err := fetch(t, s2, "", 0, 0)
	if err != nil {
		t.Fatalf("fetch without _access: %v", err)
	}
	want := `query Page($limit: Int!, $offset: Int) { tickets(limit: $limit, offset: $offset) { id title stateId } }`
	if qs2 := queries2(); len(qs2) != 1 || qs2[0] != want {
		t.Fatalf("query without _access = %v, want %q", qs2, want)
	}
	if len(page2.Items) != 1 || page2.Items[0].Access != core.AccessWrite || page2.Items[0].FieldAccess != nil || page2.Items[0].NoDelete {
		t.Errorf("row without _access = %+v, want untouched", page2.Items[0])
	}
}

// TestRowAccess_Mapping: the step 3 mapping — a relation column whose
// foreign key is in `writable` is write, one whose key is not is read, a
// computed column (no write field) is read, an empty `writable` makes the
// row read, and `delete` false sets NoDelete.
func TestRowAccess_Mapping(t *testing.T) {
	s := &Source{
		fields: []Field{
			{Name: "title"},
			{Name: "assignee.name"},
			{Name: "ownerUser.name"},
			{Name: "total"}, // computed column: no write field
		},
		writeFields: []string{"title", "assigneeId", "ownerUserId", ""},
	}
	row := s.fillRowAccess(inputs.Row{Record: map[string]any{
		"_access": map[string]any{
			"writable": []any{"title", "assigneeId"},
			"delete":   false,
			"moves":    []any{},
		},
	}})
	if row.FieldAccess["title"] != core.AccessWrite {
		t.Errorf("title access = %v, want write", row.FieldAccess["title"])
	}
	if row.FieldAccess["assignee.name"] != core.AccessWrite {
		t.Errorf("assignee.name access = %v, want write (assigneeId in writable)", row.FieldAccess["assignee.name"])
	}
	if row.FieldAccess["ownerUser.name"] != core.AccessRead {
		t.Errorf("ownerUser.name access = %v, want read (ownerUserId not in writable)", row.FieldAccess["ownerUser.name"])
	}
	if got, ok := row.FieldAccess["total"]; !ok || got != core.AccessRead {
		t.Errorf("computed column access = %v (present %v), want read", got, ok)
	}
	if row.Access != core.AccessWrite {
		t.Errorf("row access = %v, want write (writable non-empty)", row.Access)
	}
	if !row.NoDelete {
		t.Error("delete:false did not set NoDelete")
	}

	empty := s.fillRowAccess(inputs.Row{Record: map[string]any{
		"_access": map[string]any{"writable": []any{}, "delete": true, "moves": []any{}},
	}})
	if empty.Access != core.AccessRead {
		t.Errorf("empty writable row access = %v, want read", empty.Access)
	}
	if empty.NoDelete {
		t.Error("delete:true set NoDelete")
	}
	// A record with no `_access` is left as built.
	plain := s.fillRowAccess(inputs.Row{Record: map[string]any{"title": "x"}})
	if plain.FieldAccess != nil || plain.Access != core.AccessWrite || plain.NoDelete {
		t.Errorf("record without _access was modified: %+v", plain)
	}
}

// TestAllowedMoves: with an answer only the moves in `moves` are kept; a
// record with no `_access` returns the options unchanged.
func TestAllowedMoves(t *testing.T) {
	opts := []Option{
		{Value: "s-done", Label: "Done"},
		{Value: "s-review", Label: "Review"},
		{Value: "s-auto", Label: "Auto"},
	}
	rec := map[string]any{"_access": map[string]any{"writable": []any{"stateId"}, "delete": true, "moves": []any{"s-review"}}}
	got := AllowedMoves(rec, opts)
	if len(got) != 1 || got[0].Value != "s-review" {
		t.Fatalf("AllowedMoves = %+v, want only s-review", got)
	}
	if got := AllowedMoves(map[string]any{"stateId": "s-open"}, opts); len(got) != 3 {
		t.Fatalf("AllowedMoves without _access = %+v, want opts unchanged", got)
	}
	if got := AllowedMoves(rec, nil); got != nil {
		t.Fatalf("AllowedMoves(rec, nil) = %#v, want nil (still loading)", got)
	}
	none := map[string]any{"_access": map[string]any{"writable": []any{"stateId"}, "delete": true, "moves": []any{}}}
	if got := AllowedMoves(none, opts); got != nil {
		t.Fatalf("AllowedMoves with empty moves = %#v, want nil", got)
	}
	if _, ok := AccessOf(map[string]any{}); ok {
		t.Error("AccessOf without _access returned true")
	}
}

// TestKanbanTransitionMoves_RowAccess: a board card is offered only the
// moves in its record's `moves`, and its row access follows step 3.
func TestKanbanTransitionMoves_RowAccess(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		return outOfEach(req, movesJSON), 200
	})
	tr := NewTransitionOptions(srv.URL, "", srv.Client())
	fake := newKanbanFakeSource([]data.Row{
		{Key: "c1", Record: map[string]any{
			"id": "c1", "title": "One", "state": "open", "stateId": "s-open", "kind": "bugs",
			"_access": map[string]any{"writable": []any{"title"}, "delete": true, "moves": []any{"s-review"}},
		}},
		{Key: "c2", Record: map[string]any{
			"id": "c2", "title": "Two", "state": "open", "stateId": "s-open", "kind": "tasks",
			"_access": map[string]any{"writable": []any{}, "delete": false, "moves": []any{}},
		}},
	})
	a := NewKanbanAdapter(fake, boardMapping())
	t.Cleanup(a.Close)
	pumpAdapter(t, a, func() bool { return len(adapterCards(t, a)) == 2 })
	m := NewKanbanTransitionMoves(a, tr, func(context.Context, string, map[string]any) error { return nil })
	pumpAdapter(t, a, func() bool { return len(m.MoveTargets("c1")) == 1 })
	targets := m.MoveTargets("c1")
	if len(targets) != 1 || targets[0].ID != "s-review" {
		t.Fatalf("c1 targets = %+v, want only s-review", targets)
	}
	if got := m.MoveTargets("c2"); got != nil {
		t.Errorf("c2 targets = %+v, want nil (empty moves)", got)
	}
	cards := adapterCards(t, a)
	byKey := map[string]inputs.KanbanCard{}
	for _, c := range cards {
		byKey[string(c.Key)] = c
	}
	if byKey["c1"].Access != core.AccessWrite {
		t.Errorf("c1 card access = %v, want write", byKey["c1"].Access)
	}
	if byKey["c2"].Access != core.AccessRead {
		t.Errorf("c2 card access = %v, want read (empty writable)", byKey["c2"].Access)
	}
}
