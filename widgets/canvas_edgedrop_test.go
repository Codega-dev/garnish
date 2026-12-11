package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func init() { theme.SetTheme(themes.Light()) }

// childTypesOf returns the Type of each direct child of parentID in doc order.
func childTypesOf(c *Canvas, parentID string) []string {
	n := c.doc.FindByID(parentID)
	if n == nil {
		return nil
	}
	out := make([]string, len(n.Children))
	for i := range n.Children {
		out[i] = n.Children[i].Type
	}
	return out
}

// paletteDrop fires the full drag-over → drop sequence a palette drag uses,
// so the edge-escalation state computed during OnDragOver is what OnDrop acts
// on (OnDrop trusts the escalated index instead of recomputing it).
func paletteDrop(c *Canvas, typ string, at render.Point) {
	c.OnDragEnter(&core.DragEvent{})
	c.OnDragOver(&core.DragEvent{PayloadType: PaletteMime, Payload: typ, Pos: at})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: typ, Pos: at})
}

// frameDrop drives a palette drop of typ, applying the drag frames first (as a
// real drag does on OnDragEnter) so at() can aim relative to the inflated,
// mid-drag layout the user actually sees — the point is read after the
// containers have padded out their drop frames.
func frameDrop(c *Canvas, typ string, at func() render.Point) {
	c.OnDragEnter(&core.DragEvent{})
	p := at()
	c.OnDragOver(&core.DragEvent{PayloadType: PaletteMime, Payload: typ, Pos: p})
	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: typ, Pos: p})
}

// TestCanvas_MoveOntoBottomInteriorNestsAsLastChild verifies that dragging a
// container onto the lower interior of a populated container nests it inside as
// the last child and shows an inline ghost there. With the frame model there is
// no edge escape: the cursor is inside the panel, so the drop resolves into the
// panel and the slot lands after the existing button (the midpoint scan).
func TestCanvas_MoveOntoBottomInteriorNestsAsLastChild(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Container", ID: "panel", Props: map[string]interface{}{"layout": "Vertical"},
			Children: []models.NodeJSON{{Type: "Button", ID: "btn"}}},
		{Type: "Container", ID: "mover", Props: map[string]interface{}{"layout": "Vertical"}},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
	pb := c.FindCanvasNode("panel").Bounds()

	// Aim at the very bottom interior of the populated panel — the spot that
	// previously escaped to a no-op and showed no cue.
	c.activateMoveDrag("mover")
	c.moveDragOver("mover", render.Point{X: pb.X + pb.W/2, Y: pb.Y + pb.H - 3})

	if c.dropMoveID != "mover" {
		t.Fatalf("no active drop computed (dropMoveID=%q) — the bottom-edge drop produced no ghost", c.dropMoveID)
	}
	if c.dropTarget != "panel" {
		t.Errorf("dropTarget = %q, want panel (the node should nest inside, not escape to root)", c.dropTarget)
	}
	if c.dragGhostParentID != "panel" {
		t.Errorf("ghost host = %q, want panel (a visible inline ghost inside the container)", c.dragGhostParentID)
	}
	if c.dropTarget == "panel" && c.dropIndex != 1 {
		t.Errorf("dropIndex = %d, want 1 (after the existing Button — i.e. the last child)", c.dropIndex)
	}
}

// TestCanvas_FrameDropBesideContainer is the regression for the user-reported
// "I can't add a widget to the side of a layout that already has a widget — the
// drop keeps nesting inside the existing one." In the frame model the parent
// (row) pads out a drop frame around its child (panel) for the duration of the
// drag, so a drop in that frame lands a sibling beside the panel, while a drop
// in the panel's interior nests inside it.
func TestCanvas_FrameDropBesideContainer(t *testing.T) {
	build := func(t *testing.T) *Canvas {
		c := newTestCanvas(t)
		c.Base().SetLayout(layout.NewVerticalLayout(0))
		c.doc.Root.Children = []models.NodeJSON{{
			Type:  "Container",
			ID:    "row",
			Props: map[string]interface{}{"layout": "Horizontal"},
			Children: []models.NodeJSON{
				{Type: "Container", ID: "panel", Props: map[string]interface{}{"layout": "Vertical"},
					Children: []models.NodeJSON{{Type: "Button", ID: "btn"}}},
			},
		}}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})
		return c
	}

	t.Run("right frame inserts after panel in the row", func(t *testing.T) {
		c := build(t)
		frameDrop(c, "NotificationList", func() render.Point {
			rb := c.FindCanvasNode("row").Bounds()
			return render.Point{X: rb.X + rb.W - 6, Y: rb.Y + rb.H/2} // row's right frame
		})
		if got := childTypesOf(c, "row"); len(got) != 2 || got[0] != "Container" || got[1] != "NotificationList" {
			t.Fatalf("row children = %v, want [Container NotificationList] (NotificationList beside panel, after it)", got)
		}
		if got := len(c.doc.FindByID("panel").Children); got != 1 {
			t.Errorf("panel gained a child (%d); the NotificationList should be a sibling, not nested", got)
		}
	})

	t.Run("left frame inserts before panel in the row", func(t *testing.T) {
		c := build(t)
		frameDrop(c, "NotificationList", func() render.Point {
			rb := c.FindCanvasNode("row").Bounds()
			return render.Point{X: rb.X + 6, Y: rb.Y + rb.H/2} // row's left frame
		})
		if got := childTypesOf(c, "row"); len(got) != 2 || got[0] != "NotificationList" || got[1] != "Container" {
			t.Fatalf("row children = %v, want [NotificationList Container] (NotificationList before panel)", got)
		}
	})

	t.Run("panel interior nests inside the panel", func(t *testing.T) {
		c := build(t)
		frameDrop(c, "NotificationList", func() render.Point {
			pb := c.FindCanvasNode("panel").Bounds()
			return render.Point{X: pb.X + pb.W/2, Y: pb.Y + pb.H/2}
		})
		if got := childTypesOf(c, "row"); len(got) != 1 {
			t.Fatalf("row children = %v, want the panel only (drop nested inside it)", got)
		}
		if got := childTypesOf(c, "panel"); len(got) != 2 {
			t.Errorf("panel children = %v, want 2 (Button + the centered NotificationList nested inside)", got)
		}
	})
}

// TestCanvas_FrameDropBesideFillContainer covers a container that fills its
// parent (the file-browser shape): the root's drop frame above it is still
// reachable, so a drop there lands a sibling above the container, while the
// container's interior fills it. This is the case the old 6px empty-rim made
// near-impossible.
func TestCanvas_FrameDropBesideFillContainer(t *testing.T) {
	build := func(t *testing.T) *Canvas {
		c := newTestCanvas(t)
		c.Base().SetLayout(layout.NewVerticalLayout(0))
		c.doc.Root.Children = []models.NodeJSON{
			{Type: "Container", ID: "box", Props: map[string]interface{}{
				"layout": "Vertical",
				"hints":  map[string]interface{}{"stretchV": 1, "stretchH": 1},
			}},
		}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})
		return c
	}

	t.Run("root top frame drops a sibling above the box", func(t *testing.T) {
		c := build(t)
		frameDrop(c, "NotificationList", func() render.Point {
			rb := c.FindCanvasNode(c.doc.Root.ID).Bounds()
			return render.Point{X: rb.X + rb.W/2, Y: rb.Y + 6} // root's top frame
		})
		got := childTypesOf(c, c.doc.Root.ID)
		if len(got) != 2 || got[0] != "NotificationList" || got[1] != "Container" {
			t.Fatalf("root children = %v, want [NotificationList Container] (sibling above the box)", got)
		}
		if n := len(c.doc.FindByID("box").Children); n != 0 {
			t.Errorf("box gained a child (%d); a frame drop should be a sibling, not nested", n)
		}
	})

	t.Run("box interior fills the empty box", func(t *testing.T) {
		c := build(t)
		frameDrop(c, "NotificationList", func() render.Point {
			bb := c.FindCanvasNode("box").Bounds()
			return render.Point{X: bb.X + bb.W/2, Y: bb.Y + bb.H/2}
		})
		if got := childTypesOf(c, "box"); len(got) != 1 || got[0] != "NotificationList" {
			t.Fatalf("box children = %v, want [NotificationList] (interior drop fills the empty box)", got)
		}
	})
}

// TestCanvas_DragOverEmptyCanvasShowsCue is the regression for "dragging a
// widget to the side shows no visual cue." When the cursor is over empty
// canvas outside any container the inline preview has no live host to sit in,
// so the drop must fall back to a slot outline (dropGhost) rather than leaving
// the user with no feedback while the drop still lands in the root.
func TestCanvas_DragOverEmptyCanvasShowsCue(t *testing.T) {
	c := newTestCanvas(t)
	// No canvas layout override → the root packs to its content and leaves
	// empty canvas around it, reproducing the real designer surface.
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "btn"},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 400})

	// Far corner: outside the packed root content, so target resolves to "".
	c.OnDragEnter(&core.DragEvent{})
	ev := &core.DragEvent{PayloadType: PaletteMime, Payload: "NotificationList", Pos: render.Point{X: 560, Y: 360}}
	c.OnDragOver(ev)

	hasInlinePreview := c.dragGhostParentID != ""
	hasSlotOutline := !c.dropGhost.IsEmpty()
	if !hasInlinePreview && !hasSlotOutline {
		t.Fatalf("dragging over empty canvas produced no landing cue: dragGhostParentID=%q dropGhost=%+v previewPainted=%v",
			c.dragGhostParentID, c.dropGhost, ev.PreviewPainted)
	}
}

// TestCanvas_FrameDropNestedRow guards the nested-row behaviour under the frame
// model: a drop in the root's top frame (above the row) lands a sibling above
// the row in the vertical root, while a drop in the row's interior stays inside
// the row. The row's frame must not swallow its interior.
func TestCanvas_FrameDropNestedRow(t *testing.T) {
	build := func(t *testing.T) *Canvas {
		c := newTestCanvas(t)
		c.Base().SetLayout(layout.NewVerticalLayout(0))
		row := models.NodeJSON{Type: "Container", ID: "row",
			Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8}}
		for _, label := range []string{"A", "B", "C"} {
			row.Children = append(row.Children, models.NodeJSON{
				Type: "TextInput", ID: "input_" + label, Props: map[string]interface{}{"label": label}})
		}
		c.doc.Root.Children = []models.NodeJSON{row}
		c.Reset(c.doc)
		c.Layout(render.Rect{X: 0, Y: 0, W: 720, H: 200})
		return c
	}

	t.Run("root top frame drops a sibling above the row", func(t *testing.T) {
		c := build(t)
		frameDrop(c, "NotificationList", func() render.Point {
			rb := c.FindCanvasNode(c.doc.Root.ID).Bounds()
			return render.Point{X: rb.X + rb.W/2, Y: rb.Y + 6} // root's top frame, above the row
		})
		root := c.doc.Root.ID
		if got := childTypesOf(c, root); len(got) != 2 || got[0] != "NotificationList" || got[1] != "Container" {
			t.Fatalf("root children = %v, want [NotificationList Container] (NotificationList above the row)", got)
		}
		if got := len(c.doc.FindByID("row").Children); got != 3 {
			t.Errorf("row child count changed to %d; NotificationList should not nest in the row", got)
		}
	})

	t.Run("row interior stays inside the row", func(t *testing.T) {
		c := build(t)
		frameDrop(c, "NotificationList", func() render.Point {
			rb := c.FindCanvasNode("row").Bounds()
			return render.Point{X: rb.X + rb.W/2, Y: rb.Y + rb.H/2}
		})
		if got := len(c.doc.Root.Children); got != 1 {
			t.Fatalf("root children = %d, want 1 (NotificationList dropped inside the row, not beside)", got)
		}
		if got := len(c.doc.FindByID("row").Children); got != 4 {
			t.Errorf("row children = %d, want 4 (NotificationList inserted among the inputs)", got)
		}
	})
}
