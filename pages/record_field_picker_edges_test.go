package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// comboIn digs the Bind-field ComboBox out of whatever wrapper the section
// returned.
func comboIn(t *testing.T, w core.Widget) *inputs.ComboBox {
	t.Helper()
	if cmb, ok := w.(*inputs.ComboBox); ok {
		return cmb
	}
	cmb, _ := core.FindByID(w, "ed_recordField").(*inputs.ComboBox)
	if cmb == nil {
		t.Fatalf("Bind field control is %T, not a ComboBox", w)
	}
	return cmb
}

// The field picker walks a foreign key into another table's columns. The shapes
// that break a naive walk — a table pointing at itself, a key pointing at a
// table the schema doesn't have, a key pointing at a table of nothing but keys —
// all occur in real schemas, and the picker is rebuilt on every selection
// change, so a crash here is a crash on clicking a widget.

// A self-referencing foreign key (a ticket's parent ticket) is the classic
// place a relation walk loops forever. It resolves one level and stops, because
// relationPathFields drops the far side's own keys — the same rule that keeps
// the picker to one join also breaks the cycle.
func TestFieldPicker_SelfReferencingForeignKeyResolvesOneLevel(t *testing.T) {
	schema := map[string][]schemaColumn{
		"tickets": {
			{Name: "id", Base: "uuid"},
			{Name: "title", Base: "text"},
			{Name: "parentId", Base: "uuid", IsFK: true, FKTable: "tickets"},
		},
	}
	columnsFor := func(table string) []schemaColumn { return schema[table] }

	local, related := recordFieldOptions(schema["tickets"], columnsFor,
		catalog.BindInput{Field: "value", Type: "string"})

	if indexOfString(local, "title") < 0 {
		t.Errorf("local = %v, want the table's own title", local)
	}
	if len(related) != 1 || related[0].name != "parent" {
		t.Fatalf("related = %+v, want one \"parent\" relationship", related)
	}
	if indexOfString(related[0].paths, "parent.title") < 0 {
		t.Errorf("paths = %v, want parent.title", related[0].paths)
	}
	// One level only: no parent.parent.* anywhere.
	for _, p := range related[0].paths {
		if p == "parent.parentId" || p == "parent.parent.title" {
			t.Errorf("the walk recursed into the self-reference: %q", p)
		}
	}
}

// A foreign key into a table the schema map doesn't carry — a table added to
// the server since the schema was cached, or a partial load — contributes no
// options rather than an empty group. A subheader over nothing is a row the
// user can't click and can't explain.
func TestFieldPicker_ForeignKeyToAnUnknownTableIsOmitted(t *testing.T) {
	cols := []schemaColumn{
		{Name: "title", Base: "text"},
		{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users"},
	}
	columnsFor := func(string) []schemaColumn { return nil } // the far side is unknown

	local, related := recordFieldOptions(cols, columnsFor, catalog.BindInput{Field: "value", Type: "string"})
	if indexOfString(local, "title") < 0 {
		t.Errorf("local = %v, want the table's own columns regardless", local)
	}
	if len(related) != 0 {
		t.Errorf("related = %+v, want none — the far side's columns are unknown", related)
	}
}

// A relationship whose far side offers nothing this widget can show is left out
// for the same reason.
func TestFieldPicker_RelationshipWithNothingShowableIsOmitted(t *testing.T) {
	schema := map[string][]schemaColumn{
		"tickets": {
			{Name: "count", Base: "int"},
			{Name: "ownerId", Base: "uuid", IsFK: true, FKTable: "users"},
		},
		"users": {
			{Name: "id", Base: "uuid"},
			{Name: "name", Base: "text"}, // a Slider can't show text
		},
	}
	columnsFor := func(table string) []schemaColumn { return schema[table] }

	_, related := recordFieldOptions(schema["tickets"], columnsFor,
		catalog.BindInput{Field: "value", Type: "float64"})
	if len(related) != 0 {
		t.Errorf("related = %+v, want none — a numeric sink can show none of the owner's fields", related)
	}
}

// The picker has to survive a scope whose table resolved to no columns at all —
// the schema being unavailable is a normal state, and this control is rebuilt
// every time the user clicks a widget. It offers "(none)" plus whatever is
// already bound, so an existing binding is visible and can be cleared, rather
// than disappearing along with the schema.
func TestFieldPicker_WithNoColumnsStillShowsWhatIsBound(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "SynthText", ID: "title"})
	setRecordSource(doc, "detail-card", "tickets")
	setFieldBinding(doc, "detail-card", "title", "title")

	scope := recordForTarget(doc, "detail-card")
	w := buildFieldBindSection(doc, doc.FindByID("title"), reg, scope, nil, nil, func() {})
	if w == nil {
		t.Fatal("the Bind field control vanished with the schema, taking the visible binding with it")
	}
	cmb := comboIn(t, w)
	if indexOfString(cmb.Options(), "title") < 0 {
		t.Errorf("options = %v, want the existing binding kept visible", cmb.Options())
	}
	if cmb.GroupBy != nil {
		t.Error("a flat list of one stale option should not group")
	}
}

// A widget with no bindable input gets no control at all — a "Bind field" combo
// on an Image would be a dead affordance, and picking a column in it could do
// nothing.
func TestFieldPicker_AWidgetThatCannotShowAValueGetsNoControl(t *testing.T) {
	reg := recordReg()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "detail-card"})
	doc.AddChild("detail-card", models.NodeJSON{Type: "Container", ID: "inner"})
	setRecordSource(doc, "detail-card", "tickets")

	scope := recordForTarget(doc, "detail-card")
	if w := buildFieldBindSection(doc, doc.FindByID("inner"), reg, scope, ticketColumns, nil, func() {}); w != nil {
		t.Error("a Container was offered a Bind field control")
	}
	if w := buildFieldBindSection(doc, nil, reg, scope, ticketColumns, nil, func() {}); w != nil {
		t.Error("a nil node was offered a Bind field control")
	}
	if w := buildFieldBindSection(doc, doc.FindByID("inner"), reg, nil, ticketColumns, nil, func() {}); w != nil {
		t.Error("a widget outside every scope was offered a Bind field control")
	}
}

// The controls a detail form is actually built from have to be bindable, or the
// "Bind field" combo silently isn't rendered for them — which reads as the
// record feature not working on that widget rather than as a missing catalog
// registration. Pinning the set turns a lost registration into a test failure.
func TestValueSinks_TheControlsADetailFormIsBuiltFromAreBindable(t *testing.T) {
	reg := recordReg()
	want := map[string]string{
		"Label":       "string",
		"TextInput":   "string",
		"ComboBox":    "string",
		"ButtonGroup": "bool",
		"Slider":      "float64",
	}
	for typ, wantType := range want {
		in, ok := valueSinkInput(reg, typ)
		if !ok {
			t.Errorf("%s declares no bindable input — its fields cannot be bound to a column", typ)
			continue
		}
		if in.Type != wantType {
			t.Errorf("%s input type = %q, want %q", typ, in.Type, wantType)
		}
		if in.Setter == "" {
			t.Errorf("%s declares an input with no setter — the emitted Apply would not compile", typ)
		}
	}
}
