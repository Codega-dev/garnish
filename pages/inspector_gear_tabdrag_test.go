package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/popup"
	"github.com/ricochet2200/glimmer/render"
)

// TestInspectorGearPopover_TabRowDragDrop_RealLoop is the regression for
// "dragging Inspector above Widgets did not drop it": the full live path —
// a real Designer, gear click through real frames opening the option-list
// popover, then a real press / move / release drag of a popover row.
//
// It failed at drop time with "no drop target — drag dies": the drag
// controller resolved drop targets by hit-testing the main tree only, so a
// cursor over a popover never found the popup's drop targets (only the
// main-tree widgets underneath, which don't accept the payload). Drop
// resolution now checks the popup layer first, mirroring click routing.
func TestInspectorGearPopover_TabRowDragDrop_RealLoop(t *testing.T) {
	h := newGearHarness(t)

	doc := h.d.canvas.Doc()
	doc.AddChild("root", models.NodeJSON{
		Type: "TabView",
		ID:   "tabs",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Widgets", "Inspector", "Connect", "Variants", "Chat"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "c0"},
			{Type: "Container", ID: "c1"},
			{Type: "Container", ID: "c2"},
			{Type: "Container", ID: "c3"},
			{Type: "Container", ID: "c4"},
		},
	})
	h.d.canvas.Reset(doc)
	h.frame()
	h.d.canvas.SelectNode("tabs")
	h.frame()
	h.frame()

	// Click the gear through real frames (popover opens).
	gear := h.gear()
	if !gear.Base().IsVisible() {
		t.Fatal("gear hidden for a TabView selection")
	}
	gb := gear.Bounds()
	gpt := render.Point{X: gb.X + gb.W/2, Y: gb.Y + gb.H/2}
	h.g.si.MoveTo(gpt.X, gpt.Y)
	h.frame()
	h.g.si.SetButton(core.MouseButtonLeft, true)
	h.frame()
	h.g.si.SetButton(core.MouseButtonLeft, false)
	h.frame()
	h.frame()

	// Locate the popover's option tree. Popovers register on the popup
	// layer, not in the widget tree, so walk popup.Widgets().
	var tree *inputs.Tree
	for _, pw := range popup.Widgets() {
		if pc, ok := pw.(interface{ Content() core.Widget }); ok {
			if w := core.FindByID(pc.Content(), "options-tree"); w != nil {
				tree, _ = w.(*inputs.Tree)
				break
			}
		}
		if w := core.FindByID(pw, "options-tree"); w != nil {
			tree, _ = w.(*inputs.Tree)
			break
		}
	}
	if tree == nil {
		t.Fatal("options-tree not found after gear click")
	}
	t.Logf("options-tree bounds=%+v rows=%d", tree.Bounds(), len(tree.VisibleNodes()))
	for i, n := range tree.VisibleNodes() {
		y, _ := tree.RowCenterY(i)
		t.Logf("row %d label=%q centerY=%d", i, n.Label, y)
	}
	if got := tree.RowIndexByLabel("Inspector"); got != 1 {
		t.Fatalf("Inspector row = %d, want 1", got)
	}

	// Drag the Inspector row body to the upper half of the Widgets row.
	// The popup layer lays out in screen space: tree Bounds and RowCenterY
	// are already screen coordinates, so only the tree's X offset applies.
	yInsp, _ := tree.RowCenterY(1)
	yWid, _ := tree.RowCenterY(0)
	tb := tree.Bounds()
	toScreen := func(x, y int) render.Point {
		return render.Point{X: tb.X + x, Y: y}
	}
	from := toScreen(80, yInsp)
	to := toScreen(80, yWid-6)
	t.Logf("drag from=%+v to=%+v", from, to)
	h.g.drag(from, to, 8)

	labels := tabLabelsOf(doc.FindByID("tabs"))
	t.Logf("after drop: labels=%q", labels)
	if len(labels) != 5 || labels[0] != "Inspector" || labels[1] != "Widgets" {
		t.Fatalf("after drag Inspector above Widgets: labels = %q, want [Inspector Widgets ...]", labels)
	}
}

func tabLabelsOf(n *models.NodeJSON) []string {
	if n == nil {
		return nil
	}
	switch v := n.Props["tabLabels"].(type) {
	case []string:
		return v
	case []interface{}:
		var out []string
		for _, e := range v {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
