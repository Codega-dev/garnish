package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// dirtyWidgets lists every widget under w whose cached layer is flagged for
// re-rasterisation.
func dirtyWidgets(w core.Widget, out *[]string) {
	if w.Base().NeedsRepaint() {
		*out = append(*out, w.ID())
	}
	for _, ch := range w.Children() {
		dirtyWidgets(ch, out)
	}
}

// The host re-runs Layout on the whole tree every frame (ebiten's LayoutF), so
// a settled Tickets page must stay clean across further identical passes. The
// page's tree lays out a Checkbox per row (shown on hover); a Checkbox whose Layout repainted
// bubbled to the root and re-rasterised the whole window at the frame rate
// (the idle-GPU regression).
func TestTickets_SteadyStateLayoutDirtiesNothing(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	tree.SetSource(nil)
	root := &inputs.TreeNode{Expanded: true}
	for i := 0; i < 5; i++ {
		root.Children = append(root.Children, &inputs.TreeNode{Label: "finding"})
	}
	tree.SetRoot(root)
	tree.Refresh()

	host := inputs.NewContainer("tab-host")
	host.SetLayout(layout.NewVerticalLayout(0))
	host.AddChild(page)
	page.SetStretch(1, 1)
	vp := render.Rect{W: 1200, H: 700}
	pass := func() {
		host.Measure(render.Constraints{MaxW: vp.W, MaxH: vp.H})
		host.Layout(vp)
	}
	pass()
	pass()
	// What a frame does after baking the subtree: the next pass must then
	// leave every widget clean.
	core.ClearSubtreeRepaint(host)
	pass()
	var dirty []string
	dirtyWidgets(host, &dirty)
	if len(dirty) > 0 {
		t.Errorf("a steady-state Layout of the Tickets page dirtied %d widget(s), first %v — layout must be side-effect free", len(dirty), dirty[:min(len(dirty), 8)])
	}
}
