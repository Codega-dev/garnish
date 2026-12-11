package gqlsource

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// A Mutator is an inputs.FieldUpdater, so a column that declares a Field
// commits by name; an unset closure is a no-op.
func TestMutatorImplementsFieldUpdater(t *testing.T) {
	var got []string
	var m inputs.RowMutator = Mutator{UpdateByField: func(_ *inputs.TreeNode, field, text string) {
		got = append(got, field+"="+text)
	}}
	fu, ok := m.(inputs.FieldUpdater)
	if !ok {
		t.Fatal("Mutator does not implement inputs.FieldUpdater")
	}
	fu.UpdateField(&inputs.TreeNode{}, "role", "ops")
	if len(got) != 1 || got[0] != "role=ops" {
		t.Errorf("UpdateField calls = %v", got)
	}
	Mutator{}.UpdateField(&inputs.TreeNode{}, "role", "x") // nil closure: no panic
}

// Staging stages by field name whatever column shows it, and UpdateCell still
// stages by index.
func TestStagingUpdateFieldStagesByName(t *testing.T) {
	var _ inputs.FieldUpdater = (*Staging)(nil)
	be := newFakeBackend()
	s := NewStaging(testDeps(be))
	n := testNode("r1", []string{"r1", "dev"}, map[string]any{"name": "r1", "role": "dev"})
	s.UpdateField(n, "role", "ops")
	if n.Record["role"] != "ops" || n.Texts[1] != "ops" || !s.FieldDirty("r1", "role") {
		t.Errorf("by-field edit not staged: record=%v texts=%v", n.Record, n.Texts)
	}
	s.UpdateField(n, "nope", "x")
	if s.FieldDirty("r1", "nope") {
		t.Error("an unmapped field was staged")
	}
	s.UpdateCell(n, 0, "r1x")
	if !s.FieldDirty("r1", "name") || n.Record["name"] != "r1x" {
		t.Errorf("UpdateCell no longer stages by index: %v", n.Record)
	}
}
