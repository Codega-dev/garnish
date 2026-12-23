package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/graphs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
	"github.com/ricochet2200/glimmer/uml"
)

// "The diagram has 33 nodes" is still a claim about the model behind the
// canvas. The user's report was about the canvas: a dotted empty grid under a
// status line reading "Auto-arranged 33 table(s)." Every node can exist, be
// positioned, and be reported, and still be somewhere the camera is not — the
// Graph draws only frames that overlap its viewport.
//
// So assert what the screenshot would show: node frames inside the visible
// rect, and ink in that rect beyond the background and the grid dots.

// nodeScreenRect is the rect Graph.Draw tests against its viewport: the node's
// world position mapped to screen, sized by its explicit W/H or — the usual
// case for a table card — by what its widget measures to.
func nodeScreenRect(gr *graphs.Graph, n *graphs.GraphNode) render.Rect {
	w, h := n.W, n.H
	if (w <= 0 || h <= 0) && n.Widget != nil {
		sz := n.Widget.Measure(render.Constraints{MaxW: 1024, MaxH: 1024})
		if w <= 0 {
			w = sz.W
		}
		if h <= 0 {
			h = sz.H
		}
	}
	z := gr.Zoom
	if z <= 0 {
		z = 1
	}
	tl := gr.WorldToScreen(render.Point{X: n.X, Y: n.Y})
	return render.Rect{X: tl.X, Y: tl.Y, W: int(float64(w) * z), H: int(float64(h) * z)}
}

// visibleNodeCount returns how many of the graph's nodes have a screen rect
// overlapping the graph's own bounds — i.e. how many Graph.Draw would paint.
func visibleNodeCount(g *uml.Diagram) (visible, total int) {
	gr := g.Graph()
	vp := gr.Bounds()
	for _, n := range gr.Nodes() {
		total++
		if nodeScreenRect(gr, n).Overlaps(vp) {
			visible++
		}
	}
	return visible, total
}

func TestPageOpen_UmlDiagramIsVisibleOnScreen(t *testing.T) {
	theme.SetTheme(themes.Light())
	f := newFakeOmni(t, smokeDSL)
	useFakeOmni(t, f)

	// The schema arrives asynchronously; wait for the load to settle.
	shell, page, viewport := openPageUntil(t, "uml", func(p core.Widget) bool {
		u, ok := p.(*Uml)
		return !ok || len(u.doc.Tables) > 0 || umlStatus(u) != "Loading schema…"
	})
	u, ok := page.(*Uml)
	if !ok {
		t.Fatalf("UML tab holds %T, want *Uml", page)
	}
	d, _ := core.FindByID(u, "uml-canvas").(*uml.Diagram)
	if d == nil {
		t.Fatal("no uml-canvas diagram")
	}
	if len(u.doc.Tables) == 0 {
		t.Fatalf("no tables imported (status: %q)", umlStatus(u))
	}

	// The first-open default starts closed (the fake server's fragment
	// listing fails), so show every group explicitly: this test pins
	// that shown cards reach the screen, not the default.
	for _, g := range u.groups {
		u.shownGroups[g.id] = true
	}
	u.applyShownSets(true)
	if u.saveTimer != nil {
		u.saveTimer.Stop()
	}

	gr := d.Graph()
	if gr.Bounds().IsEmpty() {
		t.Fatalf("the diagram canvas has no bounds — nothing can paint into it (status: %q)", umlStatus(u))
	}

	visible, total := visibleNodeCount(d)
	if total == 0 {
		t.Fatalf("the diagram holds no nodes for %d table(s) (status: %q)", len(u.doc.Tables), umlStatus(u))
	}
	if visible == 0 {
		t.Errorf("all %d node(s) are outside the visible canvas %+v — the status says %q over an empty grid; zoom=%.3f pan=(%.1f,%.1f)",
			total, gr.Bounds(), umlStatus(u), gr.Zoom, gr.PanX, gr.PanY)
	}

	// And the pixels agree: a blank dotted canvas is the surface colour plus
	// the grid dot colour and their antialiased blend. Cards bring borders,
	// header fill, and text.
	got := distinctColorsIn(shell, viewport, gr.Bounds())
	if got < 8 {
		t.Errorf("the diagram rect paints only %d distinct colour(s) — that is an empty grid, not %d table card(s)",
			got, total)
	}
}
