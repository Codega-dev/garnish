package gqlsource

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Enum columns serve their options synchronously, without Prefetch or a server.
func TestColumnOptions_EnumNoFetch(t *testing.T) {
	o := NewColumnOptions("", "", nil, map[int]ColumnOptionSpec{
		2: {Kind: OptionsEnum, EnumValues: []string{"human", "plugin"}},
	})
	got := o.For(2)
	want := []Option{{Value: "human", Label: "human"}, {Value: "plugin", Label: "plugin"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("For(2) = %+v, want %+v", got, want)
	}
	if o.For(0) != nil {
		t.Error("absent spec should be free text (nil)")
	}
}

// Prefetch loads a relationship column from FetchValues (value=id, label=name)
// and a distinct column from FetchDistinct (value==label); For serves both.
func TestColumnOptions_PrefetchRelationAndDistinct(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "GroupedBy") {
			return `{"data":{"usersGroupedBy":[{"key":{"status":"open"}},{"key":{"status":"closed"}}]}}`, 200
		}
		return `{"data":{"groupRoles":[{"id":"r1","name":"admin"}]}}`, 200
	})
	o := NewColumnOptions(srv.URL, "", nil, map[int]ColumnOptionSpec{
		0: {Kind: OptionsRelation, Table: "groupRoles", Field: "name"},
		1: {Kind: OptionsDistinct, Table: "users", Field: "status"},
	})
	o.Prefetch(context.Background())

	if rel := o.For(0); len(rel) != 1 || rel[0] != (Option{Value: "r1", Label: "admin"}) {
		t.Errorf("relation For(0) = %+v, want [{r1 admin}]", rel)
	}
	dist := o.For(1)
	if len(dist) != 2 || dist[0] != (Option{Value: "open", Label: "open"}) || dist[1] != (Option{Value: "closed", Label: "closed"}) {
		t.Errorf("distinct For(1) = %+v, want [{open open} {closed closed}]", dist)
	}
}

// A label-keyed relation (FKTable/FKField) offers each label the table
// references once — every ticket kind owns its own "done" state, so the raw
// rows list "done" many times — and a label resolves to every id carrying
// it, referenced or not. For keeps the id-valued rows for the in-cell editors.
func TestColumnOptions_LabelKeyedRelation(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, req gqlRequest) (string, int) {
		if strings.Contains(req.Query, "ticketsGroupedBy") {
			// Tickets reference the second done (the first is unused) and
			// triage; nothing references dismissed.
			return `{"data":{"ticketsGroupedBy":[{"key":{"stateId":"s-done-b"}},{"key":{"stateId":"s-triage"}}]}}`, 200
		}
		return `{"data":{"workflowStates":[` +
			`{"id":"s-done-a","name":"done"},{"id":"s-triage","name":"triage"},` +
			`{"id":"s-done-b","name":"done"},{"id":"s-dismissed","name":"dismissed"},` +
			`{"id":"s-done-c","name":"Done"}]}}`, 200
	})
	o := NewColumnOptions(srv.URL, "", nil, map[int]ColumnOptionSpec{
		4: {Kind: OptionsRelation, Table: "workflowStates", Field: "name", FKTable: "tickets", FKField: "stateId"},
	})
	if !o.KeysByLabel("stateId") || o.KeysByLabel("assigneeId") {
		t.Fatal("KeysByLabel must follow the specs, before any load")
	}
	if _, ok := o.RelationIDs("stateId", "done"); ok {
		t.Fatal("RelationIDs must refuse before Prefetch")
	}
	o.Prefetch(context.Background())

	got := o.FilterOptions(4)
	want := []Option{{Value: "done", Label: "done"}, {Value: "triage", Label: "triage"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("FilterOptions = %+v, want %+v (one per referenced label)", got, want)
	}
	ids, ok := o.RelationIDs("stateId", "done")
	if !ok || strings.Join(ids, ",") != "s-done-a,s-done-b,s-done-c" {
		t.Errorf("RelationIDs(done) = %v %v, want every done id", ids, ok)
	}
	if _, ok := o.RelationIDs("stateId", "nope"); ok {
		t.Error("an unknown label must not resolve")
	}
	if rel := o.For(4); len(rel) != 5 || rel[0] != (Option{Value: "s-done-a", Label: "done"}) {
		t.Errorf("For must keep the id-valued rows, got %+v", rel)
	}
}

// A column whose fetch fails is left as free text rather than erroring the load.
func TestColumnOptions_FetchErrorFallsBackToFreeText(t *testing.T) {
	srv := gqlServer(t, func(_ *http.Request, _ gqlRequest) (string, int) {
		return `{"errors":[{"message":"boom"}]}`, 200
	})
	o := NewColumnOptions(srv.URL, "", nil, map[int]ColumnOptionSpec{
		0: {Kind: OptionsDistinct, Table: "users", Field: "status"},
	})
	o.Prefetch(context.Background())
	if o.For(0) != nil {
		t.Errorf("failed fetch should leave the column empty, got %+v", o.For(0))
	}
}

func TestCapOptions(t *testing.T) {
	opts := []Option{{Value: "a"}, {Value: "b"}, {Value: "c"}}
	if got, over := capOptions(opts, 5); over || len(got) != 3 {
		t.Errorf("under cap: got len %d overflow %v, want 3 false", len(got), over)
	}
	if got, over := capOptions(opts, 2); !over || len(got) != 2 {
		t.Errorf("over cap: got len %d overflow %v, want 2 true", len(got), over)
	}
}
