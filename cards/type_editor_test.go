package cards

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func findFieldNode(t *testing.T, tc *TableCard, label string) *inputs.TreeNode {
	t.Helper()
	grid, ok := core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("uml_T_fields is not a *inputs.Tree")
	}
	for _, n := range grid.VisibleNodes() {
		if n.Label == label {
			return n
		}
	}
	t.Fatalf("no visible node labelled %q", label)
	return nil
}

// Committing enum values through the Values column makes the field an
// enum: the published FieldChange carries FieldChangeType with the parsed
// values, and the Values cell reads them back.
func TestTableCard_ValuesCellMakesEnum(t *testing.T) {
	tc := NewTableCard(models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{{Name: "kind", Type: "string"}},
	})
	layoutTableCard(tc)

	var got []FieldChange
	tc.SubscribeFieldChanged(func(c FieldChange) { got = append(got, c) })

	grid, ok := core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("uml_T_fields is not a *inputs.Tree")
	}
	kind := findFieldNode(t, tc, "kind")
	fu, ok := grid.Mutator.(inputs.FieldUpdater)
	if !ok {
		t.Fatal("grid Mutator does not implement inputs.FieldUpdater")
	}
	fu.UpdateField(kind, "enumValues", "human, plugin")

	if len(got) != 1 {
		t.Fatalf("published %d changes, want 1", len(got))
	}
	if got[0].What != FieldChangeType {
		t.Errorf("What = %v, want FieldChangeType", got[0].What)
	}
	if want := []string{"human", "plugin"}; !reflect.DeepEqual(got[0].Field.EnumValues, want) {
		t.Errorf("EnumValues = %v, want %v", got[0].Field.EnumValues, want)
	}
	layoutTableCard(tc)
	kind = findFieldNode(t, tc, "kind")
	if raw := grid.CellRawValue(kind, 2); raw != "human, plugin" {
		t.Errorf("Values cell = %v, want %q", raw, "human, plugin")
	}
}

// Picking a Go type through the Type column clears the enum values.
func TestTableCard_PickTypeClearsEnum(t *testing.T) {
	tc := NewTableCard(models.Table{
		NodeID: "T",
		Name:   "Teacher",
		Fields: []models.TableField{{Name: "kind", Type: "string", EnumValues: []string{"human", "plugin"}}},
	})
	layoutTableCard(tc)

	var got []FieldChange
	tc.SubscribeFieldChanged(func(c FieldChange) { got = append(got, c) })

	grid, ok := core.FindByID(tc, "uml_T_fields").(*inputs.Tree)
	if !ok {
		t.Fatal("uml_T_fields is not a *inputs.Tree")
	}
	kind := findFieldNode(t, tc, "kind")
	fu, ok := grid.Mutator.(inputs.FieldUpdater)
	if !ok {
		t.Fatal("grid Mutator does not implement inputs.FieldUpdater")
	}
	fu.UpdateField(kind, "type", "int")

	if len(got) != 1 {
		t.Fatalf("published %d changes, want 1", len(got))
	}
	if got[0].Field.Type != "int" {
		t.Errorf("Type = %q, want int", got[0].Field.Type)
	}
	if len(got[0].Field.EnumValues) != 0 {
		t.Errorf("EnumValues = %v, want empty", got[0].Field.EnumValues)
	}
	layoutTableCard(tc)
	kind = findFieldNode(t, tc, "kind")
	if raw := grid.CellRawValue(kind, 2); raw != "" {
		t.Errorf("Values cell = %v, want empty", raw)
	}
}
