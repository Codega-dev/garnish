package pages

import (
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// inspectorFieldRows pages the chrome inspector's Fields source for node.
func inspectorFieldRows(t *testing.T, d *Designer, node *models.NodeJSON) []inputs.PropertyRow {
	t.Helper()
	chrome := d.inspectorChrome
	if chrome == nil {
		t.Fatal("populateInspector installed no inspector chrome")
	}
	chrome.SetSelection(node)
	var out []inputs.PropertyRow
	chrome.FieldsSource().Page(data.Key(""), 0, 0, func(p data.Page[inputs.PropertyRow], err error) {
		if err != nil {
			t.Fatalf("FieldsSource page: %v", err)
		}
		out = p.Items
	})
	return out
}

func rowByKey(rows []inputs.PropertyRow, key string) (inputs.PropertyRow, bool) {
	for _, r := range rows {
		if string(r.Key) == key {
			return r, true
		}
	}
	return inputs.PropertyRow{}, false
}

// TestDesignerInspector_FieldHooksResolveBindings drives the inspector host
// wiring end to end: a record scope on an Accordion, name bound to Title,
// renders a free-solo bind combo in the Fields tree seeded with the bound
// column — and the combo's commit route unbinds, after which the re-paged
// cell shows the static text.
func TestDesignerInspector_FieldHooksResolveBindings(t *testing.T) {
	d := newTestDesigner(t)
	if d.canvas == nil {
		t.Fatal("test designer has no canvas")
	}
	// The schema comes from the live omni server in production; stub the
	// cache so the chrome offers columns without a server behind it.
	d.schemaFieldsCache = map[string][]schemaColumn{
		"workflowStates": {{Name: "name", Base: "text"}, {Name: "kind", Base: "text"}},
	}
	d.schemaFieldsDir = "."
	d.schemaFieldsDone = true
	doc := d.canvas.Doc()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "scope"})
	doc.AddChild("scope", models.NodeJSON{Type: "Accordion", ID: "acc1"})
	setRecordSource(doc, "acc1", "workflowStates")
	setFieldBindingFor(doc, "acc1", "acc1", "Title", "name")

	slot := core.NewBaseWidget("slot")
	slot.AddChild(cards.NewInspector()) // the card designer.glimmer.go declares in its slot
	d.populateInspector(slot)
	node := doc.FindByID("acc1")

	rows := inspectorFieldRows(t, d, node)
	// A bound field is a command row reading its binding (a click opens the
	// bind editor). Assert it names the bound column.
	row, ok := rowByKey(rows, "f:Title")
	if !ok {
		t.Fatal("no Title row")
	}
	if row.Kind != inputs.PropertyCommand || row.Note != "name" {
		t.Fatalf("bound Title row = %v %q, want a command row reading the bound column name", row.Kind, row.Note)
	}

	// The combo commits through the host hook's route: clearing unbinds in
	// the document...
	scope := enclosingRecordScope(doc, "acc1")
	cols := d.schemaColumnsFor(scope.QueryField())
	if !commitPropertyValue(doc, scope, "acc1", "Title", "", cols, d.schemaColumnsFor) {
		t.Fatal("clearing the bound Title should change the document")
	}
	if _, _, bound := fieldBindingFor(recordForTarget(doc, "acc1"), "acc1", "Title", "Title"); bound {
		t.Error("unbind did not clear the document binding")
	}
	// ...and the re-paged row is a plain value row again, showing the static
	// text (the Accordion Title default) instead of the old column, with its
	// bind action.
	rows = inspectorFieldRows(t, d, node)
	row, ok = rowByKey(rows, "f:Title")
	if !ok {
		t.Fatal("no Title row after the unbind")
	}
	if row.Kind != inputs.PropertyValue {
		t.Fatalf("unbound Title kind = %v, want a value row", row.Kind)
	}
	if row.Value == "name" {
		t.Error("unbound Title still shows the old column")
	}
	if !slices.Contains(row.Actions, "bind") {
		t.Errorf("unbound Title actions = %v, want bind", row.Actions)
	}
}
