package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// splitterDndCanvas builds the shape the user hits: a Vertical root holding two
// buttons and a Splitter dropped in beside them. kids pre-fills the splitter's
// panes in document order (First, then Second).
func splitterDndCanvas(t *testing.T, o string, kids ...models.NodeJSON) (*Canvas, *inputs.Splitter) {
	t.Helper()
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	props := map[string]interface{}{}
	if o != "" {
		props["Orientation"] = o
	}
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "a"},
		{Type: "Button", ID: "b"},
		{Type: "Splitter", ID: "split", Props: props, Children: kids},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 800, H: 600})
	sp, ok := c.FindCanvasNode("split").Widget.(*inputs.Splitter)
	if !ok {
		t.Fatalf("split node is %T, want *inputs.Splitter", c.FindCanvasNode("split").Widget)
	}
	return c, sp
}

// paneAim returns a point in the middle of the splitter's pane slot.
func paneAim(sp *inputs.Splitter, slot int) render.Point {
	first, second := sp.PaneRects()
	r := first
	if slot == 1 {
		r = second
	}
	return render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

// canvasRenders mirrors Canvas.Draw: the widget tree, plus the drag ghost when
// it is parked outside the tree at the drop slot (dragGhostParentID empty),
// which Draw paints as a floating preview.
func canvasRenders(c *Canvas, w core.Widget) bool {
	if widgetIsRendered(c, w) {
		return true
	}
	if c.dragGhost != nil && c.dragGhostParentID == "" && !c.dropGhost.IsEmpty() {
		return widgetIsRendered(c.dragGhost, w)
	}
	return false
}

// widgetIsRendered reports whether w is reached by the canvas's paint walk and
// has real bounds — a test's way of asking "can the user still see it?". A move
// drag pulls the dragged widget out of its parent and hands it to the drop
// ghost, which lays out and draws its preview directly rather than exposing it
// through Children(), so the walk follows that edge explicitly.
func widgetIsRendered(root core.Widget, w core.Widget) bool {
	if root == w {
		b := w.Bounds()
		return b.W > 0 && b.H > 0
	}
	if g, ok := root.(*dragGhostWidget); ok && g.preview != nil {
		if widgetIsRendered(g.preview, w) {
			return true
		}
	}
	for _, k := range root.Children() {
		if widgetIsRendered(k, w) {
			return true
		}
	}
	return false
}

// dragCue describes what a drag in flight is showing the user. Exactly one of
// the two must be present, or the drag is invisible.
type dragCue struct {
	inlineLive bool // the preview widget is in the layout and has bounds
	outline    bool // the dropGhost slot outline is painted instead
}

func (c dragCue) blank() bool { return !c.inlineLive && !c.outline }

func (cv *Canvas) cue() dragCue {
	live := false
	if cv.dragGhost != nil && cv.dragGhostParentID != "" {
		if host := cv.ghostHostWidget(cv.dragGhostParentID); host != nil {
			live = ghostIsLive(host, cv.dragGhost)
		}
	}
	return dragCue{inlineLive: live, outline: !cv.dropGhost.IsEmpty()}
}

// TestCanvas_SplitterPaletteDragShowsInlinePreview is the core regression. The
// ghost used to be pushed into the Splitter's embedded BaseWidget child list —
// a list Splitter.Children / Layout / Draw never read — so the preview rendered
// nowhere. Worse, dragGhostParentID was still set, which zeroed the fallback
// outline AND published PreviewPainted=true (suppressing the cursor ghost), so
// a drag over a splitter showed the user absolutely nothing.
func TestCanvas_SplitterPaletteDragShowsInlinePreview(t *testing.T) {
	c, sp := splitterDndCanvas(t, "")
	aim := paneAim(sp, 0)

	c.OnDragEnter(&core.DragEvent{})
	ev := &core.DragEvent{PayloadType: PaletteMime, Payload: "NotificationList", Pos: aim}
	c.OnDragOver(ev)

	if c.dropTarget != "split" {
		t.Fatalf("dropTarget = %q, want split", c.dropTarget)
	}
	if c.dragGhostParentID != "split" {
		t.Fatalf("ghost host = %q, want split — the preview must live inside the splitter", c.dragGhostParentID)
	}
	if !ghostIsLive(sp, c.dragGhost) {
		t.Errorf("preview is not rendered by the splitter: Children()=%d ghost bounds=%v", len(sp.Children()), c.dragGhost.Bounds())
	}
	if sp.First != core.Widget(c.dragGhost) {
		t.Errorf("First pane = %v, want the preview (the cursor was over the leading pane)", sp.First)
	}
	if !ev.PreviewPainted {
		t.Errorf("PreviewPainted = false with a live inline preview — the cursor ghost would double up")
	}
	if cue := c.cue(); cue.blank() {
		t.Errorf("drag over a splitter shows no cue at all: %+v", cue)
	}
}

// TestCanvas_SplitterMoveDragKeepsWidgetOnScreen guards the nastier half of the
// same bug: a canvas move hands the dragged widget to the ghost, so a ghost the
// host never renders makes the widget itself vanish mid-drag.
func TestCanvas_SplitterMoveDragKeepsWidgetOnScreen(t *testing.T) {
	c, sp := splitterDndCanvas(t, "")
	moved := c.FindCanvasNode("a").Widget

	c.movePressID, c.moveActive = "a", true
	c.activateMoveDrag("a")
	c.moveDragOver("a", paneAim(sp, 0))

	if !canvasRenders(c, moved) {
		t.Errorf("the dragged widget is not rendered anywhere — it disappears from the canvas while hovering the splitter")
	}
	if cue := c.cue(); cue.blank() {
		t.Errorf("move drag over a splitter shows no cue at all: %+v", cue)
	}
}

// TestCanvas_SplitterAimPicksPane is the drop-region rule adapted to a splitter:
// the cursor's side of the boundary picks the slot, exactly as the midpoint scan
// does in a flow container. The index used to be len(children) regardless of
// aim, so the widget always landed in the pane you weren't pointing at.
func TestCanvas_SplitterAimPicksPane(t *testing.T) {
	for _, tc := range []struct {
		name string
		slot int
		want []string // splitter children after the drop, in document order
	}{
		{"leading pane inserts before the sitting pane", 0, []string{"NotificationList", "TextInput"}},
		{"trailing pane appends", 1, []string{"TextInput", "NotificationList"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, sp := splitterDndCanvas(t, "", models.NodeJSON{Type: "TextInput", ID: "sitting"})
			paletteDrop(c, "NotificationList", paneAim(sp, tc.slot))
			if got := childTypesOf(c, "split"); !equalStrings(got, tc.want) {
				t.Errorf("splitter panes = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCanvas_SplitterAimPicksPaneHorizontal is the same rule on the other axis:
// a horizontal split scans by Y.
func TestCanvas_SplitterAimPicksPaneHorizontal(t *testing.T) {
	for slot, want := range map[int][]string{
		0: {"NotificationList", "TextInput"},
		1: {"TextInput", "NotificationList"},
	} {
		c, sp := splitterDndCanvas(t, "SplitterHorizontal", models.NodeJSON{Type: "TextInput", ID: "sitting"})
		if sp.Orientation != inputs.SplitterHorizontal {
			t.Fatalf("orientation prop did not apply: %v", sp.Orientation)
		}
		paletteDrop(c, "NotificationList", paneAim(sp, slot))
		if got := childTypesOf(c, "split"); !equalStrings(got, want) {
			t.Errorf("slot %d: splitter panes = %v, want %v", slot, got, want)
		}
	}
}

// TestCanvas_EmptySplitterAimClampsToFirst pins the one place the aim can't be
// honoured: the document addresses panes positionally, so a filled Second over
// an empty First is not expressible. Aiming at the empty trailing half of an
// empty splitter fills First — and the preview shows it landing there rather
// than promising a pane the drop can't deliver.
func TestCanvas_EmptySplitterAimClampsToFirst(t *testing.T) {
	c, sp := splitterDndCanvas(t, "")
	aim := paneAim(sp, 1)

	c.OnDragEnter(&core.DragEvent{})
	c.OnDragOver(&core.DragEvent{PayloadType: PaletteMime, Payload: "NotificationList", Pos: aim})
	if c.dropIndex != 0 {
		t.Errorf("dropIndex = %d, want 0 — an empty splitter has no addressable second slot", c.dropIndex)
	}
	if sp.First != core.Widget(c.dragGhost) {
		t.Errorf("preview sits in %v, want First — the preview must show where the drop really lands", sp.First)
	}

	c.OnDrop(&core.DropEvent{PayloadType: PaletteMime, Payload: "NotificationList", Pos: aim})
	if got := childTypesOf(c, "split"); !equalStrings(got, []string{"NotificationList"}) {
		t.Errorf("splitter panes = %v, want [NotificationList] in First", got)
	}
}

// TestCanvas_SplitterEdgeStripDoesNotArmEdgeAlign covers the collision between
// the two gestures: edge-align pins a node to its parent's left/right edge, and
// its 48 px band ran the full height of the page. A stretched Splitter reaches
// that edge, so the outer strip of its trailing pane silently became "wrap this
// node in a Horizontal container" instead of a drop into the pane.
func TestCanvas_SplitterEdgeStripDoesNotArmEdgeAlign(t *testing.T) {
	c, _ := splitterDndCanvas(t, "")
	c.movePressID, c.moveActive = "a", true
	c.activateMoveDrag("a")

	sb := c.FindCanvasNode("split").Bounds()
	aim := render.Point{X: sb.Right() - 5, Y: sb.Y + sb.H/2}
	if got := c.edgeZoneSide("a", aim); got != 0 {
		t.Fatalf("edgeZoneSide = %d at %v, want 0 — a point inside the splitter belongs to the splitter, not the edge band", got, aim)
	}

	c.moveDragOver("a", aim)
	if c.dropTarget != "split" {
		t.Errorf("dropTarget = %q, want split — the edge band swallowed a drop aimed inside the splitter", c.dropTarget)
	}
}

// TestCanvas_MoveTwoSiblingsIntoSplitterPanes is the end-to-end user scenario:
// a page with two widgets, a Splitter dropped in beside them, then both widgets
// dragged into its panes. Each step must show a cue and land where it was
// previewed.
func TestCanvas_MoveTwoSiblingsIntoSplitterPanes(t *testing.T) {
	c, sp := splitterDndCanvas(t, "")

	// First widget into the leading pane.
	c.movePressID, c.moveActive = "a", true
	c.activateMoveDrag("a")
	aim := paneAim(sp, 0)
	c.moveDragOver("a", aim)
	if cue := c.cue(); cue.blank() {
		t.Fatalf("step 1: no drag cue")
	}
	if c.dropTarget != "split" || c.dropIndex != 0 {
		t.Fatalf("step 1: drop resolves to %q slot %d, want split slot 0", c.dropTarget, c.dropIndex)
	}
	c.commitMoveDrag(aim)
	if got := childTypesOf(c, "split"); !equalStrings(got, []string{"Button"}) {
		t.Fatalf("step 1: splitter panes = %v, want [Button]", got)
	}

	// The splitter was rebuilt by Reset; re-read it and aim at the now-open
	// trailing pane. Before the fix that pane was zero-wide and unaimable.
	sp = c.FindCanvasNode("split").Widget.(*inputs.Splitter)
	_, second := sp.PaneRects()
	if second.W <= 0 {
		t.Fatalf("step 2: the empty trailing pane is %dpx wide — nothing to aim at", second.W)
	}
	c.movePressID, c.moveActive = "b", true
	c.activateMoveDrag("b")
	aim = paneAim(sp, 1)
	c.moveDragOver("b", aim)
	if cue := c.cue(); cue.blank() {
		t.Fatalf("step 2: no drag cue")
	}
	if c.dropTarget != "split" || c.dropIndex != 1 {
		t.Fatalf("step 2: drop resolves to %q slot %d, want split slot 1", c.dropTarget, c.dropIndex)
	}
	c.commitMoveDrag(aim)

	if got := childTypesOf(c, "split"); !equalStrings(got, []string{"Button", "Button"}) {
		t.Fatalf("step 2: splitter panes = %v, want two Buttons", got)
	}
	if got := c.doc.FindByID("split").Children; got[0].ID != "a" || got[1].ID != "b" {
		t.Errorf("pane order = [%s %s], want [a b] — each widget must land in the pane it was previewed in", got[0].ID, got[1].ID)
	}
	if got := len(c.doc.Root.Children); got != 1 {
		t.Errorf("root children = %d, want 1 (both buttons moved into the splitter)", got)
	}
}

// TestCanvas_SplitterDragCueNeverBlank sweeps the whole splitter: no matter
// where inside it the cursor sits, mid-drag, the user sees something.
func TestCanvas_SplitterDragCueNeverBlank(t *testing.T) {
	for _, kids := range [][]models.NodeJSON{
		nil,
		{{Type: "TextInput", ID: "sitting"}},
	} {
		c, _ := splitterDndCanvas(t, "", kids...)
		sb := c.FindCanvasNode("split").Bounds()
		c.OnDragEnter(&core.DragEvent{})
		for y := sb.Y + 4; y < sb.Bottom(); y += 40 {
			for x := sb.X + 4; x < sb.Right(); x += 40 {
				pos := render.Point{X: x, Y: y}
				c.OnDragOver(&core.DragEvent{PayloadType: PaletteMime, Payload: "NotificationList", Pos: pos})
				if cue := c.cue(); cue.blank() {
					t.Fatalf("%d pane(s) filled: no cue at %v (target=%q idx=%d)", len(kids), pos, c.dropTarget, c.dropIndex)
				}
			}
		}
	}
}

// TestCanvas_SplitterPaneBoundaryHoldsStillWhileAiming is the regression for
// "the first widget drops into the splitter fine, the second one won't go into
// the other side."
//
// A real drag hovers for many frames, and an auto splitter derives its split
// from its panes' preferred sizes — so the inline drop preview, which IS pane
// content, re-derived it. Dropping the placeholder into the empty pane beside a
// content-wide pane (a Tree) collapsed the pane being aimed at and slid the
// boundary across the cursor; the next frame resolved the cursor into the OTHER
// pane and swung it back. The preview flipped sides every frame and the widget
// landed in whichever pane the mouse-up happened to catch.
//
// Nothing about the FIRST drop triggers it: an empty pane's neighbour is nil, so
// the auto split is an even 50/50 with nothing to re-derive. That asymmetry is
// exactly what the user saw.
func TestCanvas_SplitterPaneBoundaryHoldsStillWhileAiming(t *testing.T) {
	c, _ := splitterDndCanvas(t, "", wideTreeNode("wide"))
	sp := c.FindCanvasNode("split").Widget.(*inputs.Splitter)

	c.movePressID, c.moveActive = "b", true
	c.activateMoveDrag("b")
	sp = c.FindCanvasNode("split").Widget.(*inputs.Splitter)
	aim := paneAim(sp, 1) // the cursor is parked; only the layout may move

	var want render.Rect
	for frame := 1; frame <= 6; frame++ {
		c.moveDragOver("b", aim)
		sp = c.FindCanvasNode("split").Widget.(*inputs.Splitter)
		_, second := sp.PaneRects()
		if frame == 1 {
			want = second
		}
		if second != want {
			t.Fatalf("frame %d: the trailing pane moved to %v (was %v) with the cursor still at %v — the preview is resizing the panes under the user",
				frame, second, want, aim)
		}
		if !second.ContainsPoint(aim) {
			t.Fatalf("frame %d: the cursor at %v is no longer inside the pane it is aiming at (%v)", frame, aim, second)
		}
		if c.dropTarget != "split" || c.dropIndex != 1 {
			t.Fatalf("frame %d: drop resolves to %q slot %d, want split slot 1 — the preview has flipped panes",
				frame, c.dropTarget, c.dropIndex)
		}
		if cue := c.cue(); cue.blank() {
			t.Fatalf("frame %d: no drag cue over the trailing pane", frame)
		}
	}

	c.commitMoveDrag(aim)
	got := c.doc.FindByID("split").Children
	if len(got) != 2 || got[0].ID != "wide" || got[1].ID != "b" {
		t.Errorf("panes = %v, want [wide b] — the drop must land in the pane it previewed in", kidIDsOf(got))
	}
}

// TestCanvas_SplitterRatioPinIsTransient pins the other half of the contract:
// the split the drag froze is a drag affordance, like the padding frames, so the
// authored Ratio comes back when the drag ends — whether it committed or was
// cancelled. Otherwise every drag past a splitter would quietly write an
// explicit split into a document the user never edited.
func TestCanvas_SplitterRatioPinIsTransient(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(c *Canvas, aim render.Point)
	}{
		{"cancelled", func(c *Canvas, _ render.Point) { c.clearMoveDrag() }},
		{"committed", func(c *Canvas, aim render.Point) { c.commitMoveDrag(aim) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, sp := splitterDndCanvas(t, "", wideTreeNode("wide"))
			if sp.Ratio != 0 {
				t.Fatalf("precondition: Ratio starts at %v, want 0 (auto)", sp.Ratio)
			}
			c.movePressID, c.moveActive = "b", true
			c.activateMoveDrag("b")
			sp = c.FindCanvasNode("split").Widget.(*inputs.Splitter)
			aim := paneAim(sp, 1)
			c.moveDragOver("b", aim)
			if sp.Ratio <= 0 {
				t.Errorf("mid-drag Ratio = %v, want the split pinned so the boundary can't drift", sp.Ratio)
			}
			tc.end(c, aim)
			if sp := c.FindCanvasNode("split").Widget.(*inputs.Splitter); sp.Ratio != 0 {
				t.Errorf("after the drag Ratio = %v, want 0 — the pin must not outlive the drag", sp.Ratio)
			}
		})
	}
}

// kidIDsOf names document children for a failure message.
func kidIDsOf(kids []models.NodeJSON) []string {
	out := make([]string, len(kids))
	for i, k := range kids {
		out[i] = k.ID
	}
	return out
}

// wideTreeNode is a pane occupant with a content width far past a drop
// placeholder's — the four-column Tree of a real detail page. The gap between
// the two preferred widths is what an auto split turns into a collapsed pane.
func wideTreeNode(id string) models.NodeJSON {
	cols := []interface{}{}
	for _, title := range []string{"Name", "Assignee", "Reporter", "State"} {
		cols = append(cols, map[string]interface{}{"Title": title, "Sortable": true})
	}
	return models.NodeJSON{Type: "Tree", ID: id, Props: map[string]interface{}{"Columns": cols}}
}
