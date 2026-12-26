package access

import (
	"encoding/json"
	"testing"

	"github.com/ricochet2200/glimmer/predicate"
)

func TestConditionsAllowedTable(t *testing.T) {
	for _, a := range []string{"write", "delete", "transition", "assign", "change_owner"} {
		if !ConditionsAllowed("Data", a) {
			t.Errorf("ConditionsAllowed(Data, %s) = false, want true", a)
		}
	}
	for _, a := range []string{"read", "subscribe", "invoke"} {
		if ConditionsAllowed("Data", a) {
			t.Errorf("ConditionsAllowed(Data, %s) = true, want false", a)
		}
	}
	for _, s := range []string{"Handlers", "Channels", "Special"} {
		for _, a := range []string{"write", "delete", "transition", "assign", "change_owner", "read", "subscribe", "invoke"} {
			if ConditionsAllowed(s, a) {
				t.Errorf("ConditionsAllowed(%s, %s) = true, want false", s, a)
			}
		}
	}
}

func TestConditionSchema(t *testing.T) {
	s := ConditionSchema(ConditionTable{Name: "Invoices", Columns: []TableColumn{
		{Name: "amount", Type: "int"},
		{Name: "status", Type: "enum", EnumValues: []string{"open", "paid"}},
		{Name: "owner_user_id", Type: "uuid"},
	}})
	f, ok := s.Field("row.amount")
	if !ok || f.Kind != predicate.KindNumber || f.Ref != "row.amount" {
		t.Fatalf("row.amount = %+v ok=%v, want number", f, ok)
	}
	f, ok = s.Field("row.status")
	if !ok || f.Kind != predicate.KindChoice {
		t.Fatalf("row.status = %+v ok=%v, want choice", f, ok)
	}
	if len(f.Options) != 2 || f.Options[0].Value != "open" || f.Options[1].Value != "paid" {
		t.Fatalf("row.status options = %+v", f.Options)
	}
	f, ok = s.Field("actor.id")
	if !ok || f.Label != "the person doing it" || f.Kind != predicate.KindText || !f.AsValue {
		t.Fatalf("actor.id = %+v ok=%v, want the person doing it text AsValue", f, ok)
	}
	if f, ok = s.Field("actor.kind"); !ok || f.Label != "their kind of account" {
		t.Fatalf("actor.kind = %+v ok=%v, want their kind of account", f, ok)
	}
	f, ok = s.Field("actor.kind")
	if !ok || f.Kind != predicate.KindChoice || len(f.Options) != 3 ||
		f.Options[0].Value != "human" || f.Options[1].Value != "plugin" || f.Options[2].Value != "service" {
		t.Fatalf("actor.kind = %+v ok=%v", f, ok)
	}
}

func condNode(t *testing.T, js string) *predicate.Node {
	t.Helper()
	var n predicate.Node
	if err := json.Unmarshal([]byte(js), &n); err != nil {
		t.Fatal(err)
	}
	return &n
}

func TestSummaryWithConditions(t *testing.T) {
	cat := BuildCatalog(CatalogInput{
		Tables: []SchemaTable{{Name: "Invoices", Fragment: "core"}},
		ConditionTables: map[string]ConditionTable{"invoices": {
			Name: "Invoices",
			Columns: []TableColumn{
				{Name: "amount", Type: "int"},
				{Name: "status", Type: "enum", EnumValues: []string{"open", "paid"}},
				{Name: "owner_user_id", Type: "uuid"},
			},
		}},
	})
	got := Summary(GridFromRules(cat, []Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow",
			Condition: condNode(t, `{"op":"and","args":[{"op":"lte","ref":"row.amount","val":"50000"},{"op":"eq","ref":"row.owner_user_id","val":{"ref":"actor.id"}}]}`)},
	}))
	if want := "Can edit invoices when amount is at most 50000 and owner user id is the person doing it."; len(got) != 1 || got[0] != want {
		t.Fatalf("allow summary = %v, want %q", got, want)
	}
	got = Summary(GridFromRules(cat, []Rule{
		{ID: "1", Resource: "invoices", Action: "delete", Effect: "deny",
			Condition: condNode(t, `{"op":"eq","ref":"row.status","val":"paid"}`)},
	}))
	if want := "Can never delete invoices when status is paid, whatever other roles say."; len(got) != 1 || got[0] != want {
		t.Fatalf("deny summary = %v, want %q", got, want)
	}
}

func TestDiffRulesConditionOnlyAndClearing(t *testing.T) {
	cat := testCatalog()
	before := GridFromRules(cat, []Rule{
		{ID: "1", Resource: "invoices", Action: "write", Effect: "allow",
			Condition: condNode(t, `{"op":"eq","ref":"row.status","val":"open"}`)},
	})
	after := cloneTestGrid(before)
	after.Resolved[CellKeyFor("invoices", "write")] = Cell{
		State: CellAllow, Conditional: true,
		Condition: condNode(t, `{"op":"eq","ref":"row.status","val":"paid"}`),
	}
	changes := DiffRules(before, after)
	if len(changes) != 1 || changes[0].Kind != ChangeUpdate || changes[0].RuleID != "1" || !changes[0].HasCondition {
		t.Fatalf("condition-only change = %+v, want one update with condition", changes)
	}
	if b, _ := json.Marshal(changes[0].Condition); string(b) != `{"op":"eq","ref":"row.status","val":"paid"}` {
		t.Fatalf("update condition = %s", b)
	}
	after = cloneTestGrid(before)
	after.Resolved[CellKeyFor("invoices", "write")] = Cell{State: CellAllow}
	changes = DiffRules(before, after)
	if len(changes) != 1 || changes[0].Kind != ChangeUpdate || changes[0].HasCondition || changes[0].Condition != nil {
		t.Fatalf("clearing change = %+v, want one update storing null", changes)
	}
}
