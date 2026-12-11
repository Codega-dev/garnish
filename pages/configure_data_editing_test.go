package pages

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/server/schemaadmin"
	"example.com/garnish/cards"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestColumnDisplayEditingWritesEditorProp: choosing Number and typing Min 1
// in the column popover writes the Columns prop's Editor, the saved file
// carries it as an inputs.CellEditor literal, and picking None deletes it.
func TestColumnDisplayEditingWritesEditorProp(t *testing.T) {
	ct, doc := openIconColumnPopover(t)
	card, _ := core.FindByID(ct.displayPopover, "column-editor-form").(*cards.ColumnEditorForm)
	if card == nil {
		t.Fatal("the column popover has no Editing card")
	}
	card.PickKind(int(inputs.EditNumber))
	min, _ := core.FindByID(card, "MinInput").(*inputs.TextInput)
	min.SetText("1")
	m, _ := colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	em, _ := m["Editor"].(map[string]interface{})
	if em == nil || em["Kind"] != "Number" || em["HasMin"] != true {
		t.Fatalf("Editor prop = %v", m["Editor"])
	}
	out, err := gowrite.Build("grid.glimmer.go", doc, catalog.New(), "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	want := "Editor: inputs.CellEditor{Kind: inputs.EditNumber, Min: 1, HasMin: true}"
	if !strings.Contains(string(out), want) {
		t.Errorf("saved file lacks %q:\n%s", want, out)
	}
	card.PickKind(0)
	m, _ = colMaps(doc.FindByID("grid"))[0].(map[string]interface{})
	if _, has := m["Editor"]; has {
		t.Errorf("None left an Editor key: %v", m["Editor"])
	}
}

// menuLabels is the labels of a canvas table's extra column menu items.
func menuLabels(d *Designer, nodeID string, col int) []string {
	cn := d.canvas.FindCanvasNode(nodeID)
	tt := treeOf(cn.Widget)
	if tt == nil || tt.Designer.ExtraColumnMenuItems == nil {
		return nil
	}
	var out []string
	for _, it := range tt.Designer.ExtraColumnMenuItems(col) {
		out = append(out, it.Label)
	}
	return out
}

// TestCanvasColumnMenuOffersEditing: a canvas table with declared columns has
// "Editing…" in its column menu, and a schema-bound one has it beside the
// schema items.
func TestCanvasColumnMenuOffersEditing(t *testing.T) {
	d := schemaTestDesigner(t, schemaTestDoc())
	if got := menuLabels(d, "grid", 0); len(got) != 1 || got[0] != "Editing…" {
		t.Errorf("plain canvas table menu = %v, want [Editing…]", got)
	}

	s := newSchemaTestServer(t, schemaTestFrags(), schemaadmin.Result{NoOp: true}, schemaadmin.Result{Reloaded: true})
	useSchemaTestServer(t, s)
	d = schemaTestDesigner(t, schemaTestDoc())
	d.ensureSchemaColumnHooks()
	got := menuLabels(d, "grid", 0)
	has := map[string]bool{}
	for _, l := range got {
		has[l] = true
	}
	if !has["Hide column"] || !has["Editing…"] {
		t.Errorf("schema-bound table menu = %v, want Hide column and Editing…", got)
	}
}
