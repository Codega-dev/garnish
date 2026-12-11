package widgets

import (
	"fmt"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// gridDnDCanvas builds a Vertical root holding a 3-column Grid of n Buttons —
// the shape of the theme page's accent grid (a Grid nested in a Vertical
// section). Returns the canvas laid out at w×h.
func gridDnDCanvas(t *testing.T, n, w, h int) *Canvas {
	t.Helper()
	doc := models.New() // root is Vertical
	doc.AddChild("root", models.NodeJSON{
		Type:  "Container",
		ID:    "grid",
		Props: map[string]interface{}{"layout": "Grid", "cols": 3},
	})
	for i := 0; i < n; i++ {
		doc.AddChild("grid", models.NodeJSON{Type: "Button", ID: fmt.Sprintf("t%d", i)})
	}
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: w, H: h})
	return c
}

// TestCanvas_GridDropIndexFollowsCell verifies the 2D grid drop logic: the slot
// follows the cell under the cursor — column chosen by X, row by Y — and a drop
// over a grid never escalates out to a sibling. Regression for the "feels
// random" grid DnD where the drop index was Y-only (the column was ignored) and
// the parent's edge band bounced drops out of the grid's first/last row.
func TestCanvas_GridDropIndexFollowsCell(t *testing.T) {
	c := gridDnDCanvas(t, 6, 700, 300) // 3 cols × 2 rows
	for i := 0; i < 6; i++ {
		b := c.FindCanvasNode(fmt.Sprintf("t%d", i)).Bounds()
		// The left edge of cell i (vertically centered) targets cell i's slot.
		pos := render.Point{X: b.X + 1, Y: b.Y + b.H/2}
		parent, got := c.resolveDrop(pos, "")
		if parent != "grid" {
			t.Errorf("cell %d: a drop over the grid should stay in the grid, got target %q", i, parent)
		}
		if got != i {
			t.Errorf("cell %d left edge: dropIndex=%d, want %d (the slot must follow the cursor's cell)", i, got, i)
		}
	}
}

// TestCanvas_ColumnDropSplitsStack verifies the horizontal-of-verticals layout
// the accent colors use: a drop between two tiles stacked in a column lands in
// THAT column, between them — the column-wise "split" a row-major Grid can't do.
// Each column is a plain VerticalLayout, so this rides the well-tested vertical
// drop path rather than the grid branch.
func TestCanvas_ColumnDropSplitsStack(t *testing.T) {
	doc := models.New() // root Vertical
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "content", Props: map[string]interface{}{"layout": "Horizontal"}})
	for _, col := range []string{"col0", "col1"} {
		doc.AddChild("content", models.NodeJSON{Type: "Container", ID: col, Props: map[string]interface{}{"layout": "Vertical"}})
		doc.AddChild(col, models.NodeJSON{Type: "Button", ID: col + "_top"})
		doc.AddChild(col, models.NodeJSON{Type: "Button", ID: col + "_bot"})
	}
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 700, H: 300})

	top := c.FindCanvasNode("col1_top").Bounds()
	bot := c.FindCanvasNode("col1_bot").Bounds()
	pos := render.Point{X: top.X + top.W/2, Y: (top.Y + top.H + bot.Y) / 2} // gap between the two tiles in column 1

	c.OnDragEnter(&core.DragEvent{PayloadType: PaletteMime, Payload: "Button"})
	ev := &core.DragEvent{PayloadType: PaletteMime, Payload: "Button", Pos: pos}
	c.OnDragOver(ev)
	if c.dropTarget != "col1" {
		t.Errorf("dropTarget=%q, want \"col1\" (the drop should land in the hovered column)", c.dropTarget)
	}
	if c.dropIndex != 1 {
		t.Errorf("dropIndex=%d, want 1 (between the two stacked tiles)", c.dropIndex)
	}
	if !ev.PreviewPainted {
		t.Error("no inline preview painted between the stacked tiles")
	}
}

// TestCanvas_StructuralNodeNotSelectable verifies the "_"-prefixed structural
// wrapper (the hidden accent columns): a click on one resolves to its nearest
// real ancestor, and click-cycling from a child skips it — so it never shows up
// in the inspector — while it stays a real container in the tree.
func TestCanvas_StructuralNodeNotSelectable(t *testing.T) {
	doc := models.New() // root Vertical
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "_col", Props: map[string]interface{}{"layout": "Vertical"}})
	doc.AddChild("_col", models.NodeJSON{Type: "Button", ID: "tile"})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})

	// Clicking the structural column selects its real ancestor (root), not it.
	clickNode(c, "_col")
	if c.selected != doc.Root.ID {
		t.Errorf("clicking a structural node selected %q, want root %q", c.selected, doc.Root.ID)
	}

	// A child selects itself; clicking it again cycles up PAST the structural
	// column straight to root.
	clickNode(c, "tile")
	if c.selected != "tile" {
		t.Fatalf("tile should select itself, got %q", c.selected)
	}
	clickNode(c, "tile")
	if c.selected != doc.Root.ID {
		t.Errorf("cycling from the tile selected %q, want root %q (structural column skipped)", c.selected, doc.Root.ID)
	}
}

// TestCanvas_EmptyStructuralColumnPruned verifies that dragging the last tile
// out of a structural column drops the now-empty wrapper — you can't be left
// with an empty, unselectable layout box (the user-reported "bad state").
func TestCanvas_EmptyStructuralColumnPruned(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "content", Props: map[string]interface{}{"layout": "Horizontal"}})
	doc.AddChild("content", models.NodeJSON{Type: "Container", ID: "_col0", Props: map[string]interface{}{"layout": "Vertical"}})
	doc.AddChild("_col0", models.NodeJSON{Type: "Button", ID: "tile_a"})
	doc.AddChild("content", models.NodeJSON{Type: "Container", ID: "_col1", Props: map[string]interface{}{"layout": "Vertical"}})
	doc.AddChild("_col1", models.NodeJSON{Type: "Button", ID: "tile_b"})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})

	if !c.moveNode("tile_a", "_col1", 1) { // _col0 is now empty
		t.Fatal("moveNode failed")
	}
	if c.doc.FindByID("_col0") != nil {
		t.Errorf("empty structural column _col0 should have been pruned")
	}
	if c.doc.FindByID("tile_a") == nil {
		t.Errorf("the moved tile_a should still exist (now in _col1)")
	}
}

// TestCanvas_DeleteLastTilePrunesStructuralColumn verifies the same for delete:
// removing a column's last tile drops the empty wrapper too.
func TestCanvas_DeleteLastTilePrunesStructuralColumn(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "content", Props: map[string]interface{}{"layout": "Horizontal"}})
	doc.AddChild("content", models.NodeJSON{Type: "Container", ID: "_col0", Props: map[string]interface{}{"layout": "Vertical"}})
	doc.AddChild("_col0", models.NodeJSON{Type: "Button", ID: "tile_a"})
	c := NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 300})

	if !c.Delete("tile_a") {
		t.Fatal("Delete failed")
	}
	if c.doc.FindByID("_col0") != nil {
		t.Errorf("empty structural column _col0 should have been pruned after deleting its last tile")
	}
}

// TestCanvas_GridLiveDragStaysInGrid drives a real palette drag across every
// cell and asserts the inline preview lands inside the grid on every hover. The
// pre-fix behavior escaped to a sibling slot for cells in the grid's edge bands
// (a third of hovers) and collapsed the rest onto one column, so the preview
// appeared to vanish or jump randomly.
func TestCanvas_GridLiveDragStaysInGrid(t *testing.T) {
	c := gridDnDCanvas(t, 6, 700, 300)
	var centers []render.Point
	for i := 0; i < 6; i++ {
		b := c.FindCanvasNode(fmt.Sprintf("t%d", i)).Bounds()
		centers = append(centers, render.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	}
	c.OnDragEnter(&core.DragEvent{PayloadType: PaletteMime, Payload: "Button"})
	for i, ctr := range centers {
		ev := &core.DragEvent{PayloadType: PaletteMime, Payload: "Button", Pos: ctr}
		c.OnDragOver(ev)
		if c.dropTarget != "grid" {
			t.Errorf("hover cell %d: dropTarget=%q, want \"grid\" (the preview escaped the grid)", i, c.dropTarget)
		}
		if !ev.PreviewPainted {
			t.Errorf("hover cell %d: no inline preview painted", i)
		}
	}
}
