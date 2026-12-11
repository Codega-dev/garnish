package pages

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// derivedStubStates resolves category values to fixed state ids for the
// match count: open → s1, in_progress → s2, nothing else.
type derivedStubStates struct{ byCategory map[string][]string }

func (s derivedStubStates) Matching(field, value string) []string {
	if field == "category" {
		return s.byCategory[value]
	}
	return nil
}

func (s derivedStubStates) States() []gqlsource.WorkflowState {
	return []gqlsource.WorkflowState{{}}
}

func (s derivedStubStates) Drain() bool { return false }

// TestConfigureData_DerivedCategoryEditable: an ungated category Derived
// clause on stateId mounts as the editable checkbox row — seeded checked
// from the clause, no read-only label beside it — and editing it persists
// through the pass-through map, resolves in the match count, and removes
// the clause when every box is unchecked.
func TestConfigureData_DerivedCategoryEditable(t *testing.T) {
	ct, doc := readonlyFilterFixture(t, map[string]models.Ref{
		"stateId": openCategoryDerived(),
		"title":   models.RefConstant("x"),
	})
	row, ok := core.FindByID(ct.clausesHost, "fl-dc-stateId").(*configureDataDerivedRow)
	if !ok {
		t.Fatal("fl-dc-stateId editable derived row missing from the clauses host")
	}
	if got, want := row.checked(), []string{"open"}; !reflect.DeepEqual(got, want) {
		t.Errorf("checked() = %v, want %v", got, want)
	}
	if w := core.FindByID(ct.clausesHost, "fl-ro-stateId"); w != nil {
		t.Errorf("read-only stateId row rendered beside the editable row: %v", w)
	}
	kids := ct.clausesHost.Children()
	if len(kids) != 2 {
		t.Fatalf("clauses host has %d children, want the title clause row and the derived row", len(kids))
	}
	if kids[0] != core.Widget(ct.clauses[0]) {
		t.Errorf("first child = %T, want the title clause row", kids[0])
	}
	if kids[1] != core.Widget(row) {
		t.Errorf("second child = %T, want the derived row", kids[1])
	}
	row.toggle(1)
	ds := datasetForTarget(doc, "grid")
	want := []models.StatePredicate{{Field: "category", Value: "open"}, {Field: "category", Value: "in_progress"}}
	if got := ds.Filter["stateId"].Derived; !reflect.DeepEqual(got, want) {
		t.Errorf("persisted Derived = %v, want %v", got, want)
	}
	states := &derivedStubStates{byCategory: map[string][]string{"open": {"s1"}, "in_progress": {"s2"}}}
	lit, _, _ := cards.DerivedCountFilter(ds.Filter, states)
	if got, want := lit["stateId"], map[string]any{"_in": []string{"s1", "s2"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("count lit[stateId] = %v, want %v", got, want)
	}
	row.toggle(0)
	row.toggle(1)
	if _, ok := ds.Filter["stateId"]; ok {
		t.Errorf("stateId clause survived unchecking every category: %+v", ds.Filter["stateId"])
	}
	if !row.note.IsVisible() {
		t.Error("note should be visible with nothing checked")
	}
	if got := row.note.Text; got != derivedRemovedNote {
		t.Errorf("note text = %q, want %q", got, derivedRemovedNote)
	}
}

// TestConfigureData_DerivedCategoryRestoreRow: a stateId dataset with no
// clause shows the unchecked restore row, and checking a category authors
// the clause.
func TestConfigureData_DerivedCategoryRestoreRow(t *testing.T) {
	ct, doc := readonlyFilterFixture(t, map[string]models.Ref{
		"title": models.RefConstant("x"),
	})
	row, ok := core.FindByID(ct.clausesHost, "fl-dc-stateId").(*configureDataDerivedRow)
	if !ok {
		t.Fatal("fl-dc-stateId restore row missing from the clauses host")
	}
	if got := row.checked(); len(got) != 0 {
		t.Errorf("checked() = %v, want empty", got)
	}
	if !row.note.IsVisible() {
		t.Error("note should be visible on the restore row")
	}
	if got := row.note.Text; got != derivedEmptyNote {
		t.Errorf("note text = %q, want %q", got, derivedEmptyNote)
	}
	row.toggle(0)
	ds := datasetForTarget(doc, "grid")
	want := models.Ref{
		Kind:    models.RefKindDerived,
		Op:      models.OpIn,
		OnEmpty: models.EmptyDropClause,
		Derived: []models.StatePredicate{{Field: "category", Value: "open"}},
	}
	if got := ds.Filter["stateId"]; !reflect.DeepEqual(got, want) {
		t.Errorf("authored stateId ref = %+v, want %+v", got, want)
	}
}

// TestConfigureData_DerivedNonCategoryStaysReadOnly: every shape outside
// the editable one — a non-category field, a gate, a Source operand, a
// record-scope operand, or another operator — stays a read-only label and
// never mounts an editable row.
func TestConfigureData_DerivedNonCategoryStaysReadOnly(t *testing.T) {
	tests := []struct {
		name string
		key  string
		ref  models.Ref
	}{
		{"non-category field", "stateId", models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, Derived: []models.StatePredicate{{Field: "kind", Value: "human"}}}},
		{"gated", "stateId", gatedCategoryDerived()},
		{"source operand", "stateId", models.Ref{Kind: models.RefKindDerived, Op: models.OpIn, Source: "picker", Derived: []models.StatePredicate{{Field: "category", Value: "open"}}}},
		{"record scope", "parentId", models.Ref{Kind: models.RefKindRecord, Source: "scope"}},
		{"not-in op", "stateId", models.Ref{Kind: models.RefKindDerived, Op: models.OpNin, Derived: []models.StatePredicate{{Field: "category", Value: "done"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ct, _ := readonlyFilterFixture(t, map[string]models.Ref{tt.key: tt.ref})
			if _, ok := core.FindByID(ct.clausesHost, "fl-ro-"+tt.key).(*inputs.Label); !ok {
				t.Errorf("fl-ro-%s read-only row missing from the clauses host", tt.key)
			}
			if w := core.FindByID(ct.clausesHost, "fl-dc-"+tt.key); w != nil {
				t.Errorf("fl-dc-%s editable row rendered for a non-editable clause: %v", tt.key, w)
			}
		})
	}
}

// TestConfigureData_DerivedRowSitsBeforeReadOnly: the editable derived row
// mounts after the clause rows and before the read-only labels.
func TestConfigureData_DerivedRowSitsBeforeReadOnly(t *testing.T) {
	ct, _ := readonlyFilterFixture(t, map[string]models.Ref{
		"title":    models.RefConstant("x"),
		"stateId":  openCategoryDerived(),
		"parentId": {Kind: models.RefKindRecord, Source: "scope"},
	})
	kids := ct.clausesHost.Children()
	if len(kids) != 3 {
		t.Fatalf("clauses host has %d children, want the title clause row, the derived row and the read-only row", len(kids))
	}
	if kids[0] != core.Widget(ct.clauses[0]) {
		t.Errorf("first child = %T, want the title clause row", kids[0])
	}
	dc, ok := core.FindByID(ct.clausesHost, "fl-dc-stateId").(*configureDataDerivedRow)
	if !ok {
		t.Fatal("fl-dc-stateId editable derived row missing from the clauses host")
	}
	if kids[1] != core.Widget(dc) {
		t.Errorf("second child = %T, want the derived row", kids[1])
	}
	ro, ok := core.FindByID(ct.clausesHost, "fl-ro-parentId").(*inputs.Label)
	if !ok {
		t.Fatal("fl-ro-parentId read-only row missing from the clauses host")
	}
	if kids[2] != core.Widget(ro) {
		t.Errorf("third child = %T, want the read-only row", kids[2])
	}
}
