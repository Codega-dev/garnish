package cards

import (
	"slices"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// TestVariantsPerRowFieldsTakeConditions: on an editable Tree variant, the
// per-row fields (Row fill, Row visible) carry the ⊕ and their conditions land
// in the variant's FieldConditionals; a widget-level field (Show filter) does
// not take conditions on a variant, since it reads page state a variant cannot
// know.
func TestVariantsPerRowFieldsTakeConditions(t *testing.T) {
	useLightTheme()
	if err := catalog.TryRegisterVariant(catalog.Variant{Base: "Tree", Name: "CondRows"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { catalog.UnregisterVariant("Tree", "CondRows") })
	v := NewVariants()
	v.SetBase("Tree")
	v.SetVariant("Tree", "CondRows")

	fill, _ := catalog.FieldSpecFor("Tree", "RowFill")
	row := v.conditionRow(inputs.PropertyRow{Key: "sf:RowFill", Field: fill, Value: theme.ColorValue{}}, fill, true)
	if row.HasKids {
		t.Fatal("a field without conditions does not expand")
	}
	showFilter, _ := catalog.FieldSpecFor("Tree", "ShowFilter")
	showRow := v.conditionRow(inputs.PropertyRow{Key: "f:ShowFilter", Field: showFilter}, showFilter, true)
	if slices.Contains(showRow.Actions, condActionAdd) {
		t.Error("a widget-level field must not take conditions on a variant")
	}

	fc := v.variantConds()
	fc.add("RowFill", "sf:RowFill", "")
	overdue := predicate.Node{Op: predicate.OpEq, Ref: "status", Val: "overdue"}.Canonical()
	fc.setWhen("RowFill", 0, overdue)
	fc.setValue("RowFill", 0, theme.TokenColor(theme.ColorErrorContainer).String())

	vr, _ := catalog.LookupVariant("Tree", "CondRows")
	rows := vr.FieldConditionals["RowFill"]
	if len(rows) != 1 || rows[0].When != overdue {
		t.Fatalf("variant RowFill conditions = %+v", rows)
	}
	row = v.conditionRow(inputs.PropertyRow{Key: "sf:RowFill", Field: fill, Value: theme.ColorValue{}}, fill, true)
	if !row.HasKids || row.Kind != inputs.PropertyNote {
		t.Errorf("a field with conditions expands as a note, got %+v", row)
	}
	children := v.conditionKids("sf:RowFill")
	if len(children) != 3 {
		t.Fatalf("children = %d, want when / use / otherwise", len(children))
	}
	for _, c := range children {
		if c.Toggle != inputs.ToggleNone {
			t.Errorf("condition child %q carries a toggle, want none", c.Key)
		}
	}

	fc.remove("RowFill", 0)
	vr, _ = catalog.LookupVariant("Tree", "CondRows")
	if vr.FieldConditionals != nil {
		t.Errorf("removing the last condition must leave no FieldConditionals, got %+v", vr.FieldConditionals)
	}
}

// TestVariantsBuiltInTakesNoConditions: a built-in variant is read-only, so its
// per-row fields carry no ⊕ (no dead control).
func TestVariantsBuiltInTakesNoConditions(t *testing.T) {
	useLightTheme()
	v := NewVariants()
	v.SetBase("Tree")
	fill, _ := catalog.FieldSpecFor("Tree", "RowFill")
	row := v.conditionRow(inputs.PropertyRow{Key: "sf:RowFill", Field: fill, Value: theme.ColorValue{}}, fill, false)
	if len(row.Actions) != 0 {
		t.Error("a read-only variant must not offer conditions")
	}
}
