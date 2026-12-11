package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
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
	_, _, kids := v.conditionCells(fill, "sf:RowFill", theme.ColorValue{}, nameLabel("n", "Row fill"), valueLabel("v", ""), true)
	if kids {
		t.Fatal("a field without conditions does not expand")
	}
	showFilter, _ := catalog.FieldSpecFor("Tree", "ShowFilter")
	name, _, _ := v.conditionCells(showFilter, "f:ShowFilter", false, nameLabel("n2", "Show filter"), valueLabel("v2", ""), true)
	if name.Base().ID() != "n2" {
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
	_, _, kids = v.conditionCells(fill, "sf:RowFill", theme.ColorValue{}, nameLabel("n3", "Row fill"), valueLabel("v3", ""), true)
	if !kids {
		t.Error("a field with conditions expands")
	}
	children := v.conditionKids("sf:RowFill")
	if len(children) != 3 || len(children[0].Cells) != 3 {
		t.Fatalf("children = %d (cells %d), want when / use / otherwise padded to three columns", len(children), len(children[0].Cells))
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
	name, _, _ := v.conditionCells(fill, "sf:RowFill", theme.ColorValue{}, nameLabel("plain", "Row fill"), valueLabel("v", ""), false)
	if name.Base().ID() != "plain" {
		t.Error("a read-only variant must not offer conditions")
	}
}
