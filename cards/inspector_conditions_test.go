package cards

import (
	"slices"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dispatch"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// condTestInspector wires an Inspector to an in-memory condition store over a
// Button, the way the designer wires it to the document.
func condTestInspector(t *testing.T) (*Inspector, *models.Document, *int) {
	t.Helper()
	useLightTheme()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "btn", Props: map[string]interface{}{"Text": "Save"}})
	doc.AddChild("root", models.NodeJSON{Type: "ComboBox", ID: "statusPick"})
	changes := 0
	in := NewInspector()
	in.SetOnChange(func() { changes++ })
	in.SetConditionHost(
		doc.ConditionsFor,
		doc.SetConditions,
		func(nodeID, field string, perRow bool) predicate.Schema {
			return predicate.SliceSchema{{Ref: "statusPick.value", Label: "statusPick value", Kind: predicate.KindText}}
		},
	)
	in.SetSelection(doc.FindByID("btn"))
	return in, doc, &changes
}

func rowByKey(rows []inputs.PropertyRow, key string) (inputs.PropertyRow, bool) {
	return propRowByKey(rows, key)
}

// unpickedNote reports whether a "when" row's note reads the unpicked
// prompt, allowing the value column's trailing "…" cut.
func unpickedNote(note string) bool {
	const want = "… pick a field"
	n := strings.TrimSuffix(note, "…")
	return note == want || (n != "" && strings.HasPrefix(want, n))
}

// TestInspectorFieldTakesConditionsLosslessly is the artboard's round trip: a
// plain field gains a condition that starts out choosing the field's current
// value (so nothing changes until it names a field), and removing the last
// condition returns the field to exactly the plain row — its own value never
// touched either way.
func TestInspectorFieldTakesConditionsLosslessly(t *testing.T) {
	in, doc, changes := condTestInspector(t)
	before := doc.FindByID("btn").Props["Enabled"]

	row, ok := rowByKey(in.featuresRows(), "fe:Enabled")
	if !ok {
		t.Fatal("no Enabled row")
	}
	if row.HasKids {
		t.Fatal("a plain field has no condition rows")
	}
	fc := in.fieldConds()
	fc.add("Enabled", row.Key, "true")
	rows := doc.ConditionsFor("btn", "Enabled")
	if len(rows) != 1 || rows[0].Value != "true" {
		t.Fatalf("added condition = %+v, want one seeded with the current value", rows)
	}
	if *changes == 0 {
		t.Error("adding a condition must commit")
	}
	row, _ = rowByKey(in.featuresRows(), "fe:Enabled")
	if !row.HasKids {
		t.Fatal("a field with a condition expands")
	}
	kids := in.conditionKids(row.Key)
	if len(kids) != 3 || kids[0].Kind != inputs.PropertyCommand || kids[0].Label != "when" || !unpickedNote(kids[0].Note) ||
		kids[1].Label != "use" || kids[2].Label != "otherwise" {
		t.Fatalf("children = %+v, want when (… pick a field) / use / otherwise", kids)
	}

	fc.remove("Enabled", 0)
	if len(doc.ConditionsFor("btn", "Enabled")) != 0 || len(doc.Conditions) != 0 {
		t.Fatal("removing the last condition must return the field to plain")
	}
	if got := doc.FindByID("btn").Props["Enabled"]; got != before {
		t.Errorf("the plain value changed from %v to %v", before, got)
	}
	if row, _ := rowByKey(in.featuresRows(), "fe:Enabled"); row.HasKids {
		t.Error("a field with no conditions is the plain row again")
	}
}

// TestInspectorConditionEditsWriteThrough: the condition, its value, and the
// order all write to the store; order is first-match priority.
func TestInspectorConditionEditsWriteThrough(t *testing.T) {
	in, doc, _ := condTestInspector(t)
	fc := in.fieldConds()
	fc.add("Enabled", "fe:Enabled", "true")
	fc.add("Enabled", "fe:Enabled", "true")
	locked := predicate.Node{Op: predicate.OpEq, Ref: "statusPick.value", Val: "locked"}.Canonical()
	fc.setWhen("Enabled", 0, locked)
	fc.setValue("Enabled", 0, "false")
	rows := doc.ConditionsFor("btn", "Enabled")
	if rows[0].When != locked || rows[0].Value != "false" {
		t.Fatalf("first condition = %+v", rows[0])
	}
	fc.move("Enabled", 0, 1)
	if doc.ConditionsFor("btn", "Enabled")[1].When != locked {
		t.Error("move down must swap the condition with its neighbour")
	}
	kids := in.conditionKids("fe:Enabled")
	const reading = "statusPick value is locked"
	if n := strings.TrimSuffix(kids[2].Note, "…"); kids[2].Label != "when" || n == "" || !strings.HasPrefix(reading, n) {
		t.Errorf("summary = %q %q, want when + the schema-labelled reading", kids[2].Label, kids[2].Note)
	}
	if !unpickedNote(kids[0].Note) {
		t.Errorf("an unpicked condition reads %q", kids[0].Note)
	}
}

// TestInspectorVisibleRowOnEveryWidgetButTheRoot: Visible is the common field
// every widget carries; it can take conditions, and the page itself has none.
func TestInspectorVisibleRowOnEveryWidgetButTheRoot(t *testing.T) {
	in, _, _ := condTestInspector(t)
	row, ok := rowByKey(in.featuresRows(), "fe:Visible")
	if !ok {
		t.Fatal("a widget offers Visible")
	}
	if row.Kind != inputs.PropertyValue || row.Field.Type != catalog.FieldBool {
		t.Fatalf("Visible row = %v %v, want a bool value row", row.Kind, row.Field.Type)
	}
	in.SetRootSelected(true)
	if _, ok := rowByKey(in.featuresRows(), "fe:Visible"); ok {
		t.Error("the page root does not offer Visible")
	}
}

// TestInspectorNoHostNoAddButton: without a condition host there is no ⊕ (no
// dead controls) — the row is exactly today's.
func TestInspectorNoHostNoAddButton(t *testing.T) {
	useLightTheme()
	in := NewInspector()
	in.SetSelection(&models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{}})
	row, _ := rowByKey(in.featuresRows(), "fe:Enabled")
	if slices.Contains(row.Actions, condActionAdd) {
		t.Error("without a host the row must not carry the ⊕")
	}
}

// TestConditionValueEncodingRoundTrip: the editors' prop form (enum option
// name, colour string) maps to the stored encoding and back.
func TestConditionValueEncodingRoundTrip(t *testing.T) {
	useLightTheme()
	spec, _ := catalog.FieldSpecFor("Button", "Size")
	sf := widgetschemaFieldsFor("Button")["Size"]
	if len(sf.EnumOptions) < 2 {
		t.Skip("Button.Size has no enum vocabulary in the schema")
	}
	name := sf.EnumOptions[1].Name
	enc := encodeConditionValue(spec, sf, name)
	if enumIndexOf(sf, decodeConditionValue(spec, enc)) != 1 {
		t.Errorf("enum %q → %q did not decode back to option 1", name, enc)
	}
	fill, _ := catalog.FieldSpecFor("Button", "Fill")
	red := theme.TokenColor(theme.ColorError).String()
	if got := encodeConditionValue(fill, widgetschemaFieldsFor("Button")["Fill"], red); got != red {
		t.Errorf("colour %q encoded as %q", red, got)
	}
}

// findComboIn returns the first ComboBox under w (depth first).
func findComboIn(w core.Widget) *inputs.ComboBox {
	if cb, ok := w.(*inputs.ComboBox); ok {
		return cb
	}
	for _, c := range w.Children() {
		if cb := findComboIn(c); cb != nil {
			return cb
		}
	}
	return nil
}

func findIDIn(w core.Widget, id string) core.Widget {
	if w.Base().ID() == id {
		return w
	}
	for _, c := range w.Children() {
		if f := findIDIn(c, id); f != nil {
			return f
		}
	}
	return nil
}

// TestConditionEditorRemovesByClearing: there is no Remove button — clearing
// the field segment's ✕ removes the condition, and closing the editor on a
// condition still unpicked drops it too. Only a one-field schema, which hides
// the field picker, keeps a Remove button.
func TestConditionEditorRemovesByClearing(t *testing.T) {
	// Dismiss reaches the hook only through a live layer, which lives on the
	// active dispatcher.
	pd := dispatch.SetActiveDispatcher(dispatch.NewDispatcher())
	t.Cleanup(func() { dispatch.SetActiveDispatcher(pd) })
	dispatch.ActiveDispatcher().AttachPopupLayer(popup.NewLayer())
	in, doc, _ := condTestInspector(t)
	fc := in.fieldConds()
	two := predicate.SliceSchema{
		{Ref: "statusPick.value", Label: "statusPick value", Kind: predicate.KindText},
		{Ref: "other.value", Label: "other value", Kind: predicate.KindText},
	}
	anchor := core.NewBaseWidget("anchor")
	anchor.SetBounds(render.Rect{W: 100, H: 20})
	locked := predicate.Node{Op: predicate.OpEq, Ref: "statusPick.value", Val: "locked"}.Canonical()

	fc.add("Enabled", "fe:Enabled", "true")
	fc.setWhen("Enabled", 0, locked)
	fc.openEditor(anchor, "Enabled", 0, two)
	if findIDIn(fc.open, fc.prefix+"-cond-remove") != nil {
		t.Error("with a field picker there is no Remove button")
	}
	cb := findComboIn(fc.open)
	if cb == nil || !cb.Clearable {
		t.Fatal("the picked field segment should be a clearable combo")
	}
	cb.ClearSelection()
	if n := len(doc.ConditionsFor("btn", "Enabled")); n != 0 || fc.open != nil {
		t.Fatalf("clearing the field should remove the condition and close the editor (left %d)", n)
	}

	fc.add("Enabled", "fe:Enabled", "true")
	fc.openEditor(anchor, "Enabled", 0, two)
	fc.open.Dismiss()
	if n := len(doc.ConditionsFor("btn", "Enabled")); n != 0 {
		t.Fatalf("closing an unpicked condition should drop it (left %d)", n)
	}

	fc.add("Enabled", "fe:Enabled", "true")
	fc.setWhen("Enabled", 0, locked)
	fc.openEditor(anchor, "Enabled", 0, predicate.SliceSchema{two[0]})
	defer fc.open.Dismiss()
	if findIDIn(fc.open, fc.prefix+"-cond-remove") == nil {
		t.Error("a one-field schema hides the picker, so Remove must be offered")
	}
}
