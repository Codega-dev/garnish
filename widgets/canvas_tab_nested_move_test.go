package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestCanvas_MoveContainerIntoSiblingInsideTabView reproduces the exact
// settings.glimmer.go structure the user reported "Container1 won't drop into
// Container3":
//
//	root → TabView1 → Container2 → [Container3 (populated), Container1]
//
// Container1 is dragged into Container3 (its immediate previous sibling), both
// nested two levels inside a TabView's StackedWidget. Drives the canvas-level
// move path (the sole node-move mechanism) and asserts the move commits.
func TestCanvas_MoveContainerIntoSiblingInsideTabView(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(8))
	c.doc.Root.Children = []models.NodeJSON{{
		Type: "TabView", ID: "TabView1",
		Props: map[string]interface{}{"tabLabels": []interface{}{"General Settings", "Users"}},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "Container2", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
				Children: []models.NodeJSON{
					{Type: "Container", ID: "Container3", Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
						Children: []models.NodeJSON{
							{Type: "Label", ID: "Label4", Props: map[string]interface{}{"Text": "Settings"}},
							{Type: "TextInput", ID: "settings-token"},
							{Type: "TextInput", ID: "settings-url"},
							{Type: "ButtonGroup", ID: "settings-allow-destructive"},
						}},
					{Type: "Container", ID: "Container1", Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
						Children: []models.NodeJSON{
							{Type: "Button", ID: "settings-plan", Props: map[string]interface{}{"Text": "Preview migration"}},
							{Type: "Spacer", ID: "Spacer2"},
							{Type: "Button", ID: "settings-apply", Props: map[string]interface{}{"Text": "Apply to server"}},
						}},
				}},
			{Type: "Container", ID: "Container5", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	}}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 980, H: 460})

	b3 := c.FindCanvasNode("Container3").Bounds()
	canvasLevelMove(t, c, "Container1", render.Point{X: b3.X + b3.W/2, Y: b3.Y + b3.H/2})

	if !childHas(c, "Container3", "Container1") {
		t.Errorf("Container1 did not nest inside Container3 — move lost. Container3 children=%v",
			childIDs(c.doc.FindByID("Container3")))
	}
	if childHas(c, "Container2", "Container1") {
		t.Errorf("Container1 still a child of Container2 — not removed from old parent")
	}
}
