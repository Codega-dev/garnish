package cards

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// TestMaterialize_ToolbarSectionPolicyApplies is the live proof of the
// fold-policy props: a Toolbar materialized from section nodes carrying
// toolbarPriority/toolbarCollapse degrades by policy on a squeeze — the
// pinned head stays whole while the toggle rail compacts behind one icon
// dropdown. Props arrive as float64 (the JSON shape), proving the
// coercion alongside the behavior.
func TestMaterialize_ToolbarSectionPolicyApplies(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Toolbar", ID: "tb", Children: []models.NodeJSON{
		{Type: "ButtonGroup", ID: "tb-head", Props: map[string]interface{}{
			"members": []interface{}{
				map[string]interface{}{"Label": "Undo"},
				map[string]interface{}{"Label": "Redo"},
			},
			"toolbarPriority": float64(-1),
		}},
		{Type: "Separator", ID: "tb-sep"},
		{Type: "ButtonGroup", ID: "tb-rail", Props: map[string]interface{}{
			"members": []interface{}{
				map[string]interface{}{"Label": "Bold"},
				map[string]interface{}{"Label": "Italic"},
			},
			"toolbarPriority": float64(0),
			"toolbarCollapse": "compact",
		}},
	}})

	w := Materialize(catalog.New(), doc)
	tb, ok := findWidget(t, w, "tb").(*inputs.Toolbar)
	if tb == nil || !ok {
		t.Fatalf("materialized %T, want *inputs.Toolbar tb", findWidget(t, w, "tb"))
	}
	nat := tb.Measure(render.Constraints{})
	tb.Layout(render.Rect{X: 0, Y: 0, W: nat.W, H: nat.H})
	if tb.IsOverflowing() {
		t.Fatal("a roomy materialized bar must not overflow")
	}
	// Squeeze past the tail: the head stays whole, the rail compacts.
	tb.Layout(render.Rect{X: 0, Y: 0, W: 120, H: nat.H})
	headKept := 0
	for _, ch := range tb.Children() {
		if g, ok := ch.(*inputs.ButtonGroup); ok && g.ID() == "tb-head" {
			for i := 0; i < g.Len(); i++ {
				if b := g.Button(i); b != nil && b.Base().IsVisible() {
					headKept++
				}
			}
		}
	}
	if headKept != 2 {
		t.Errorf("pinned head shows %d buttons after a squeeze, want both", headKept)
	}
	compacted := false
	for _, ch := range tb.Children() {
		if _, ok := ch.(*inputs.IconDropdown); ok {
			compacted = true
		}
	}
	if !compacted {
		t.Error("the toggle rail must compact behind an IconDropdown on a squeeze")
	}
}
