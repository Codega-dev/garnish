package pages

import (
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dnd"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// splitterFlowStage builds the designer as the user sees it for this flow: a
// real palette Tree beside the canvas, so a palette drop travels the same
// DragController path the app uses — press, threshold, OnDragEnter on the
// canvas, OnDragOver per frame, OnDrop — rather than the three synthetic calls
// a headless helper makes.
func splitterFlowStage(t *testing.T) (*widgets.Canvas, *inputs.Container, *inputs.Tree) {
	t.Helper()
	reg := catalog.New()
	// The page root as the real app registers it: a hand-written page type that
	// projectwidgets.RegisterAll also publishes as an embeddable atom, so its
	// entry says AcceptsChildren=false.
	reg.RegisterRootType("Tickets", "example.com/proj/pages", "").AcceptsChildren = false

	cols := []interface{}{}
	for _, title := range []string{"Name", "Assignee", "Owner", "State"} {
		cols = append(cols, map[string]interface{}{"Title": title, "Sortable": true})
	}
	stretch := map[string]interface{}{"stretchH": 1, "stretchV": 1}
	doc := models.New()
	doc.Root.Type = "Tickets"
	doc.Root.Props["layout"] = "Horizontal"
	doc.Root.Children = []models.NodeJSON{
		{Type: "Tree", ID: "Tree1", Props: map[string]interface{}{"Columns": cols, "hints": stretch}},
		// The detail pane's content FILLS it, the way a real form does. That is
		// not decoration: it decides which node a press in the middle of the
		// pane lands on, and so which node a drag from there picks up.
		{Type: "Container", ID: "Container1",
			Props:    map[string]interface{}{"layout": "Vertical", "hints": stretch},
			Children: []models.NodeJSON{{Type: "Container", ID: "detail", Props: map[string]interface{}{"hints": stretch}}}},
	}
	c := widgets.NewCanvas(reg, doc, func(string) {}, func() {})
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.Reset(doc)
	c.SetStretch(1, 1)

	// The palette as the designer binds it: a Tree over one expanded section
	// whose Splitter row drags PaletteMime with the widget type.
	chrome := cards.NewPalette()
	rows := &paletteRows{sections: []PaletteSection{
		{Title: "Layout", Entries: []PaletteEntry{{Type: "Splitter", Label: "Splitter"}}},
	}}
	tree := chrome.Tree()
	tree.SetSource(rows)
	tree.ExpandKey("sec:Layout")
	tree.RowPayload = func(nodes []*inputs.TreeNode) *dnd.Payload {
		typ, _ := nodes[0].Record["type"].(string)
		if typ == "" {
			return nil
		}
		return &dnd.Payload{Type: PaletteMime, Data: typ}
	}
	root := inputs.NewContainer("stage")
	root.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(0)))
	root.AddChild(chrome)
	root.AddChild(c)
	return c, root, tree
}

// splitterRowPoint is the centre of the palette Tree's second visible row
// (the Splitter row under the expanded Layout section).
func splitterRowPoint(tree *inputs.Tree) render.Point {
	b := tree.Bounds()
	h := tree.RowHeightPx()
	return render.Point{X: b.X + b.W/2, Y: b.Y + h + h/2}
}

// dragTo scripts press → travel → hold → release, recomputing the destination
// after the drag is under way. Both halves matter: the layout reflows once the
// drag starts (drag frames inflate, a moved widget leaves its slot), so the
// point the user ends up aiming at is read from the mid-drag layout; and the
// cursor STOPS there for a few frames, which is where a preview that moves the
// drop target out from under the cursor shows itself.
func dragTo(t *testing.T, g *gestureHarness, from render.Point, dest func() render.Point) {
	t.Helper()
	g.si.MoveTo(from.X, from.Y)
	g.frame()
	g.si.SetButton(core.MouseButtonLeft, true)
	g.frame()
	// Two coarse steps to cross the drag threshold and let the target apply its
	// drag frames, then re-read the destination against that layout.
	mid := dest()
	for i := 1; i <= 3; i++ {
		g.si.MoveTo(from.X+(mid.X-from.X)*i/3, from.Y+(mid.Y-from.Y)*i/3)
		g.frame()
	}
	to := dest()
	for i := 1; i <= 3; i++ {
		g.si.MoveTo(mid.X+(to.X-mid.X)*i/3, mid.Y+(to.Y-mid.Y)*i/3)
		g.frame()
	}
	for hold := 0; hold < 3; hold++ {
		g.frame()
	}
	g.si.SetButton(core.MouseButtonLeft, false)
	g.frame()
}

// TestCanvasGesture_SplitterOntoAFullRowThenBothWidgetsIntoItsPanes is the
// user's flow end to end, with a real mouse and a real palette: a Horizontal
// page already covered by two widgets, a Splitter dragged in from the palette
// beside them, then the left widget into the splitter's left pane and the right
// widget into its right pane.
//
// It is deliberately staged, not simplified. Every element below was the thing
// that broke one of the three steps, and a fixture missing it passes against a
// designer the user cannot complete this flow in:
//
//   - the page root is registered the way projectwidgets registers it, as an
//     opaque atom — a root that "accepts children" got a drag frame for free,
//     so there was always somewhere to drop the Splitter;
//   - the Tree carries real columns, so its pane's content width dwarfs a drop
//     placeholder's and an auto split re-derived against the preview;
//   - the detail pane's content FILLS it, so a press in its middle lands on the
//     content and the drag has to decide which of the two it means;
//   - the cursor STOPS on the target for a few frames, as a hand does — a
//     preview that moves the pane out from under a travelling cursor can still
//     be caught on the right side of the boundary by luck.
func TestCanvasGesture_SplitterOntoAFullRowThenBothWidgetsIntoItsPanes(t *testing.T) {
	c, root, tree := splitterFlowStage(t)
	g := newGestureHarness(t, root, 1200, 900)
	g.frame()

	// Step 1 — the Splitter lands beside the two widgets, in the page's
	// trailing drag frame (inside the page, past the last child).
	dragTo(t, g, splitterRowPoint(tree), func() render.Point {
		rb := c.FindCanvasNode(c.Doc().Root.ID).Bounds()
		last := c.FindCanvasNode("Container1").Bounds()
		return render.Point{X: (last.Right() + rb.Right()) / 2, Y: rb.Y + rb.H/2}
	})
	kids := c.Doc().Root.Children
	if len(kids) != 3 || kids[2].Type != "Splitter" {
		t.Fatalf("step 1: the page holds %v, want a third Splitter", nodeSummary(kids))
	}
	splitID := kids[2].ID

	// Step 2 — the left widget into the left pane.
	dragTo(t, g, centerOf(t, c, "Tree1"), func() render.Point { return paneCenter(t, c, splitID, 0) })
	if got := paneIDs(t, c, splitID); len(got) != 1 || got[0] != "Tree1" {
		t.Fatalf("step 2: the panes hold %v, want [Tree1]", got)
	}

	// Step 3 — the right widget into the right pane. Its content covers it, so
	// the first click selects the content and a second walks up to the pane
	// itself; the ring then says which level the drag will move.
	ctr := centerOf(t, c, "Container1")
	for i := 0; i < 4 && c.Selected() != "Container1"; i++ {
		g.click(ctr)
	}
	if c.Selected() != "Container1" {
		t.Fatalf("step 3: clicking the detail pane never reached it — selection stuck at %q", c.Selected())
	}
	dragTo(t, g, ctr, func() render.Point { return paneCenter(t, c, splitID, 1) })
	got := paneIDs(t, c, splitID)
	if len(got) != 2 || got[0] != "Tree1" || got[1] != "Container1" {
		t.Fatalf("step 3: the panes hold %v, want [Tree1 Container1]", got)
	}
	if kids := c.Doc().Root.Children; len(kids) != 1 || kids[0].ID != splitID {
		t.Errorf("the page still holds %v, want only the Splitter", nodeSummary(kids))
	}
}

func nodeSummary(kids []models.NodeJSON) []string {
	out := []string{}
	for _, k := range kids {
		out = append(out, k.Type+"/"+k.ID)
	}
	return out
}
