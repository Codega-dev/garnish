package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// selectBoxChildren counts the Checkbox widgets the tree exposes as
// children: the row selection boxes and the header select-all box. A box
// the on-hover style hides is not a child.
func selectBoxChildren(tree *inputs.Tree) int {
	n := 0
	for _, ch := range tree.Children() {
		if _, ok := ch.(*inputs.Checkbox); ok {
			n++
		}
	}
	return n
}

// The ticket table uses SelectionCheckboxOnHover: at rest no row carries a
// selection box, and a real mouse move onto a row reveals that row's box
// alone. The slot stays reserved, so nothing in the row moves.
func TestTickets_SelectionBoxesShowOnHover(t *testing.T) {
	page := newTicketsForLayout(t)
	tree, _ := core.FindByID(page, "Tree1").(*inputs.Tree)
	if tree == nil {
		t.Fatal("no Tree1 on the page")
	}
	if tree.SelectionStyle != inputs.SelectionCheckboxOnHover {
		t.Fatalf("Tree1.SelectionStyle = %v, want SelectionCheckboxOnHover", tree.SelectionStyle)
	}
	tree.SetSource(nil)
	root := &inputs.TreeNode{Expanded: true}
	for _, id := range []string{"b-1", "b-2", "b-3"} {
		root.Children = append(root.Children, &inputs.TreeNode{Label: id,
			Record: map[string]any{"id": id, "kind": "bugs", "title": id}})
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

	if n := selectBoxChildren(tree); n != 0 {
		t.Fatalf("at rest the tree exposes %d selection box(es), want 0", n)
	}

	y, ok := tree.RowCenterY(1)
	if !ok {
		t.Fatal("row 1 has no laid-out position")
	}
	b := tree.Bounds()
	p := render.Point{X: b.X + b.W/2, Y: y}
	if got := tree.RowAt(p); got != 1 {
		t.Fatalf("RowAt(%v) = %d, want row 1", p, got)
	}
	tree.OnMouseMove(&core.MouseMoveEvent{Pos: p})
	pass()
	if n := selectBoxChildren(tree); n != 1 {
		t.Errorf("with the pointer on row 1 the tree exposes %d selection box(es), want exactly 1", n)
	}
}
