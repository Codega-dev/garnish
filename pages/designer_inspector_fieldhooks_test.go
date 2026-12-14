package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)

// inspectorFieldRows pages the chrome inspector's Fields source for node.
func inspectorFieldRows(t *testing.T, d *Designer, node *models.NodeJSON) []data.Row {
	t.Helper()
	chrome := d.inspectorChrome
	if chrome == nil {
		t.Fatal("populateInspector installed no inspector chrome")
	}
	chrome.SetSelection(node)
	var out []data.Row
	chrome.FieldsSource().Page(data.Key(""), 0, 0, func(p data.Page[data.Row], err error) {
		if err != nil {
			t.Fatalf("FieldsSource page: %v", err)
		}
		out = p.Items
	})
	return out
}

func findRowCell(t *testing.T, rows []data.Row, key, cellID string) core.Widget {
	t.Helper()
	for _, r := range rows {
		if string(r.Key) != key {
			continue
		}
		for _, c := range r.Cells {
			if c != nil && c.Base().ID() == cellID {
				return c
			}
		}
	}
	return nil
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
	// A bound field renders the provenance row (column chip + value), not
	// the combo directly — clicking swaps it for the combo. Assert the
	// provenance names the bound column.
	cell := findRowCell(t, rows, "f:Title", "ip-f-bind-Title-bound")
	if cell == nil {
		t.Fatalf("bound Title row missing provenance cell")
	}
	val, _ := core.FindByID(cell, "ip-f-bind-Title-val").(*inputs.Label)
	if val == nil || val.Text != "name" {
		t.Fatalf("provenance shows %v, want the bound column name", val)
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
	// ...and the re-paged cell is the same combo, now showing the static
	// text (the Accordion Title default) instead of the old column.
	rows = inspectorFieldRows(t, d, node)
	cell = findRowCell(t, rows, "f:Title", "ip-f-bind-Title")
	cb, ok := cell.(*inputs.ComboBox)
	if !ok {
		t.Fatalf("unbound Title should stay a bind combo, got %T", cell)
	}
	if cb.Value() == "name" {
		t.Error("unbound Title combo still shows the old column")
	}
}
