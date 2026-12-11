package widgets

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// Promoting a radio's literal options extracts them into a new shared static
// dataset, makes the widget its target, clears the widget's own Options, and
// rebinds the live widget to the shared list.
func TestCanvas_ShareWidgetListPromotesLiterals(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "RadioButton",
		ID:    "r1",
		Props: map[string]interface{}{"Options": []interface{}{"Bugs", "Features"}},
	})
	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})

	name := c.ShareWidgetList("r1")
	if name == "" {
		t.Fatal("ShareWidgetList should promote and return a dataset name")
	}
	ds := c.StaticDatasetForNode("r1")
	if ds == nil || len(ds.StaticItems) != 2 || ds.StaticItems[0] != "Bugs" {
		t.Fatalf("promotion did not extract the literals into a shared list: %+v", ds)
	}
	node := doc.FindByID("r1")
	if _, still := node.Props["Options"]; still {
		t.Errorf("widget's own Options must be cleared after promotion, got %v", node.Props["Options"])
	}
	// The live widget now takes its labels from the shared source.
	rb := c.FindCanvasNode("r1").Widget.(*inputs.RadioButton)
	if len(rb.Options) != 2 || rb.Options[1] != "Features" {
		t.Errorf("live widget not rebound to shared list: %v", rb.Options)
	}
	// Promoting again is a no-op (already shared).
	if c.ShareWidgetList("r1") != "" {
		t.Error("a widget already sharing a list must not promote again")
	}
}

// A second widget joins an existing shared list and thereby displays the same
// labels; SharedListNames surfaces the list for a picker.
func TestCanvas_JoinSharedList(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "RadioButton", ID: "r1",
		Props: map[string]interface{}{"Options": []interface{}{"A", "B", "C"}},
	})
	doc.AddChild("root", models.NodeJSON{
		Type: "Checkbox", ID: "c1",
		Props: map[string]interface{}{"Options": []interface{}{"stale"}},
	})
	c := NewCanvas(catalog.New(), doc, nil, nil)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})

	name := c.ShareWidgetList("r1")
	if names := c.SharedListNames(); len(names) != 1 || names[0] != name {
		t.Fatalf("SharedListNames = %v, want [%s]", names, name)
	}
	if !c.JoinSharedList("c1", name) {
		t.Fatal("c1 should join the existing shared list")
	}
	ds := c.StaticDatasetForNode("c1")
	if ds == nil || len(ds.Targets) != 2 {
		t.Fatalf("join did not add c1 as a target: %+v", ds)
	}
	if _, still := doc.FindByID("c1").Props["Options"]; still {
		t.Error("joined widget's own Options must be cleared")
	}
	if !c.JoinSharedList("c1", name) {
		t.Error("re-joining should be an idempotent success")
	}
	if got := len(c.StaticDatasetForNode("c1").Targets); got != 2 {
		t.Errorf("re-join must not duplicate the target, got %d", got)
	}
}
