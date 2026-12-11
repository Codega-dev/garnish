package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/predicate"
)

// strataTestInspector wires an Inspector to a Tree node pinned to the
// Strata variant, the way the designer wires a selected strata grid.
func strataTestInspector(t *testing.T) (*Inspector, *models.Document) {
	t.Helper()
	useLightTheme()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "grid", Props: map[string]interface{}{"VariantName": "Strata"}})
	in := NewInspector()
	in.SetConditionHost(
		doc.ConditionsFor,
		doc.SetConditions,
		func(nodeID, field string, perRow bool) predicate.Schema {
			return predicate.SliceSchema{{Ref: "statusPick.value", Label: "statusPick value", Kind: predicate.KindText}}
		},
	)
	in.SetSelection(doc.FindByID("grid"))
	return in, doc
}

// TestInspectorDescendantsShowsStrataCells pins the inspector read path
// for virtual children: a Tree on Strata lists its three cell fields
// under a cell section, with values from the variant's Descendants
// rules — the fields no Tree Style list carries anymore.
func TestInspectorDescendantsShowsStrataCells(t *testing.T) {
	in, _ := strataTestInspector(t)
	rows := in.descendantsRows()
	if len(rows) != 4 {
		t.Fatalf("descendantsRows = %d rows, want section + 3 fields", len(rows))
	}
	if rows[0].Label != "cell" {
		t.Errorf("first row = %q, want the cell role section", rows[0].Label)
	}
	want := map[string]bool{"CellBorder": false, "CellBorderColor": false, "CellGap": false}
	for _, r := range rows[1:] {
		name := strings.TrimPrefix(string(r.Key), "d:")
		if _, ok := want[name]; !ok {
			t.Errorf("unexpected descendant row %q", r.Key)
			continue
		}
		want[name] = true
		if len(r.Cells) != 2 {
			t.Errorf("row %q has %d cells, want 2", r.Label, len(r.Cells))
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("missing descendant row for %q", name)
		}
	}
}

// descRowByKey finds a row by key. Named apart from the conditions
// track's rowByKey so the two helpers never collide.
func descRowByKey(rows []data.Row, key string) (data.Row, bool) {
	for _, r := range rows {
		if string(r.Key) == key {
			return r, true
		}
	}
	return data.Row{}, false
}

// TestInspectorDescendantValuesReadVariant pins the value chain: the
// rows seed from the Strata Descendants rules (dashed border, Error
// ink, gap 1), and each value cell is a live typed editor.
func TestInspectorDescendantValuesReadVariant(t *testing.T) {
	in, _ := strataTestInspector(t)
	rows := in.descendantsRows()
	byKey := map[string]int{}
	for i, r := range rows {
		byKey[string(r.Key)] = i
	}
	border, ok := byKey["d:CellBorder"]
	if !ok {
		t.Fatal("no CellBorder row")
	}
	if _, ok := rows[border].Cells[1].(*inputs.ComboBox); !ok {
		t.Errorf("CellBorder value cell = %T, want an enum ComboBox", rows[border].Cells[1])
	}
	gap, ok := byKey["d:CellGap"]
	if !ok {
		t.Fatal("no CellGap row")
	}
	if _, ok := rows[gap].Cells[1].(*inputs.TextInput); !ok {
		t.Errorf("CellGap value cell = %T, want a numeric TextInput", rows[gap].Cells[1])
	}
	// The gap reads the variant's 1 until a prop overrides it.
	var gapField InspectorField
	for _, f := range VariantFields("Tree", "Strata", nil) {
		if f.Name == "CellGap" {
			gapField = f
		}
	}
	if gapField.Name == "" {
		t.Fatal("VariantFields has no CellGap entry")
	}
	if got := in.fieldCurrent(gapField); got != 1 {
		t.Errorf("CellGap current = %v, want the variant's 1", got)
	}
	in.setProp("CellGap", 3)
	if got := in.fieldCurrent(gapField); got != 3 {
		t.Errorf("CellGap current after setProp = %v, want the 3 prop", got)
	}
}

// TestInspectorDescendantTakesConditions pins conditions on a virtual
// child field end to end: ⊕ adds a seeded condition to the document
// store under the plain field name, and the row expands to its kids.
func TestInspectorDescendantTakesConditions(t *testing.T) {
	in, doc := strataTestInspector(t)
	row, ok := descRowByKey(in.descendantsRows(), "d:CellBorder")
	if !ok {
		t.Fatal("no CellBorder row")
	}
	if row.HasKids {
		t.Fatal("plain descendant field has no condition rows")
	}
	fc := in.fieldConds()
	fc.add("CellBorder", row.Key, "CellBorderSolid")
	rows := doc.ConditionsFor("grid", "CellBorder")
	if len(rows) != 1 || rows[0].Value != "CellBorderSolid" {
		t.Fatalf("added condition = %+v, want one seeded Solid", rows)
	}
	row, _ = descRowByKey(in.descendantsRows(), "d:CellBorder")
	if !row.HasKids {
		t.Fatal("a descendant field with a condition expands")
	}
	kids := in.conditionKids(row.Key)
	if len(kids) != 3 {
		t.Fatalf("children = %d, want when / use / otherwise", len(kids))
	}
}

// TestDescendantPropAppliesLive pins the Props→widget path for kind
// fields: sourcetrip.ApplyProps routes a plain CellBorder prop through
// the Tree schema onto a live Tree.
func TestDescendantPropAppliesLive(t *testing.T) {
	tt := inputs.NewTree("live")
	sourcetrip.ApplyProps(tt, map[string]interface{}{"CellBorder": "CellBorderDashed", "CellGap": 2})
	if tt.CellBorder != inputs.CellBorderDashed {
		t.Errorf("CellBorder = %v, want Dashed", tt.CellBorder)
	}
	if tt.CellGap != 2 {
		t.Errorf("CellGap = %d, want 2", tt.CellGap)
	}
}
