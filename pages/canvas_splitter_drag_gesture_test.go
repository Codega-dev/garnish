package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// splitterPageCanvas stages the tickets.glimmer.go shape: a Horizontal page whose
// two stretch children cover it, plus a Splitter dropped in beside them. The
// Tree carries real columns because its content width is what the bug turns
// on — an auto splitter derives its split from its panes' preferred sizes, so a
// pane holding a four-column Tree dwarfs one holding a drop placeholder.
func splitterPageCanvas(t *testing.T) *widgets.Canvas {
	t.Helper()
	cols := []interface{}{}
	for _, title := range []string{"Name", "Assignee", "Owner", "State"} {
		cols = append(cols, map[string]interface{}{"Title": title, "Sortable": true})
	}
	stretch := map[string]interface{}{"stretchH": 1, "stretchV": 1}
	doc := models.New()
	doc.Root.Props["layout"] = "Horizontal"
	doc.Root.Children = []models.NodeJSON{
		{Type: "Tree", ID: "Tree1", Props: map[string]interface{}{"Columns": cols, "hints": stretch}},
		{Type: "Container", ID: "Container1",
			Props:    map[string]interface{}{"layout": "Vertical", "hints": stretch},
			Children: []models.NodeJSON{{Type: "Label", ID: "detail"}}},
		{Type: "Splitter", ID: "Splitter1"},
	}
	c := widgets.NewCanvas(catalog.New(), doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	return c
}

// paneCenter aims at a splitter pane slot, as a user aims at the empty half.
func paneCenter(t *testing.T, c *widgets.Canvas, id string, slot int) render.Point {
	t.Helper()
	sp, ok := c.FindCanvasNode(id).Widget.(*inputs.Splitter)
	if !ok {
		t.Fatalf("%s is %T, want *inputs.Splitter", id, c.FindCanvasNode(id).Widget)
	}
	first, second := sp.PaneRects()
	r := first
	if slot == 1 {
		r = second
	}
	if r.W <= 0 || r.H <= 0 {
		t.Fatalf("%s pane %d is %v — nothing to aim at", id, slot, r)
	}
	return render.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func paneIDs(t *testing.T, c *widgets.Canvas, id string) []string {
	t.Helper()
	n := c.Doc().FindByID(id)
	if n == nil {
		t.Fatalf("no document node %q", id)
	}
	out := []string{}
	for _, k := range n.Children {
		out = append(out, k.ID)
	}
	return out
}

// TestCanvasGesture_BothSiblingsIntoSplitterPanes is the user's whole flow with
// a real mouse: two widgets on a page, a Splitter beside them, then each widget
// dragged into the pane it is aimed at.
//
// The SECOND drag is the one that broke. A drag hovers for many frames, and the
// inline preview is pane content, so an auto splitter re-derived its split from
// the placeholder: the pane being aimed at collapsed, the boundary slid across
// the cursor, and the next frame resolved the cursor into the other pane. The
// preview flipped sides frame after frame and the widget landed wherever the
// release caught it — while the first drag, whose empty pane has a nil
// neighbour and an even 50/50 split, worked every time.
func TestCanvasGesture_BothSiblingsIntoSplitterPanes(t *testing.T) {
	c := splitterPageCanvas(t)
	g := newGestureHarness(t, c, 1019, 948)
	g.frame()

	g.drag(centerOf(t, c, "Tree1"), paneCenter(t, c, "Splitter1", 0), 8)
	if got := paneIDs(t, c, "Splitter1"); len(got) != 1 || got[0] != "Tree1" {
		t.Fatalf("after drag 1 the panes hold %v, want [Tree1]", got)
	}

	// Drag 2 by hand rather than through g.drag, because the bug needs the
	// cursor to STOP over the empty pane: a moving cursor crosses the swinging
	// boundary and can be caught on the right side of it by luck.
	from, to := centerOf(t, c, "Container1"), paneCenter(t, c, "Splitter1", 1)
	g.si.MoveTo(from.X, from.Y)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, true)
	g.frame()
	for i := 1; i <= 8; i++ {
		g.si.MoveTo(from.X+(to.X-from.X)*i/8, from.Y+(to.Y-from.Y)*i/8)
		g.frame()
	}
	for hold := 1; hold <= 4; hold++ {
		g.frame()
		sp := c.FindCanvasNode("Splitter1").Widget.(*inputs.Splitter)
		_, second := sp.PaneRects()
		if !second.ContainsPoint(to) {
			t.Fatalf("hold frame %d: the cursor has not moved from %v, but the trailing pane is now %v — the preview moved the pane out from under it",
				hold, to, second)
		}
		// The widget already sitting in the leading pane must stay there. When
		// the preview lands in the wrong pane it shoves the Tree across, and the
		// splitter shows the user the opposite of what the drop will do.
		if sp.First != core.Widget(c.FindCanvasNode("Tree1")) {
			t.Fatalf("hold frame %d: aiming at the trailing pane put the preview in the LEADING one and pushed Tree1 across — the splitter is previewing the wrong half", hold)
		}
	}
	g.si.SetButton(core.MouseButtonLeft, false)
	g.frame()

	got := paneIDs(t, c, "Splitter1")
	if len(got) != 2 || got[0] != "Tree1" || got[1] != "Container1" {
		t.Fatalf("after drag 2 the panes hold %v, want [Tree1 Container1] — the second widget must land in the half it was aimed at", got)
	}
	if kids := c.Doc().Root.Children; len(kids) != 1 || kids[0].ID != "Splitter1" {
		t.Errorf("the page still holds %d children, want only the Splitter", len(kids))
	}
}
