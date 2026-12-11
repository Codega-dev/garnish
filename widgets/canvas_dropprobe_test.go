package widgets

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// TestProbeDrop_MatchesOnDragOver guards the ProbeDrop invariant: the read-only
// probe must resolve the same (parent, index, escalated) that the live
// OnDragOver path commits. The heatmap tool trusts ProbeDrop as a stand-in for
// the real decision, so any drift between the two is a silent lie in the docs.
//
// It samples a nested doc (a Horizontal row inside the Vertical root) at points
// chosen to exercise every branch: deep interior, the row's top/bottom edge
// rims (escape), and the root whitespace. Between samples it primes OnDragOver,
// records the committed drop state, then OnDragLeave + relayout to restore the
// pre-insert layout so the next probe sees original bounds.
func TestProbeDrop_MatchesOnDragOver(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{{
		Type:  "Container",
		ID:    "row",
		Props: map[string]interface{}{"layout": "Horizontal", "spacing": 8},
		Children: []models.NodeJSON{
			{Type: "TextInput", ID: "a"},
			{Type: "TextInput", ID: "b"},
			{Type: "TextInput", ID: "c"},
		},
	}}
	c.Reset(c.doc)
	relayout := func() { c.Layout(render.Rect{X: 0, Y: 0, W: 600, H: 300}) }
	relayout()

	row := c.FindCanvasNode("row").Bounds()
	points := []render.Point{
		{X: row.X + row.W/2, Y: row.Y + row.H/2},    // deep interior of the row
		{X: row.X + row.W/2, Y: row.Y + 2},          // near the row's top edge
		{X: row.X + row.W/2, Y: row.Y + row.H - 2},  // near the row's bottom edge
		{X: row.X + 4, Y: row.Y + row.H/2},          // left interior (before first)
		{X: row.X + row.W - 4, Y: row.Y + row.H/2},  // right interior (after last)
		{X: row.X + row.W/2, Y: row.Y + row.H + 40}, // root whitespace below the row
	}

	for _, p := range points {
		// Live path: prime OnDragOver, capture what it committed, then restore.
		ev := &core.DragEvent{Pos: p, PayloadType: PaletteMime, Payload: "NotificationList"}
		c.OnDragEnter(ev)
		c.OnDragOver(ev)
		wantTarget, wantIdx := c.dropTarget, c.dropIndex
		c.OnDragLeave(ev)
		relayout()

		gotTarget, gotIdx, _ := c.ProbeDrop(p, "NotificationList")
		if gotTarget != wantTarget || gotIdx != wantIdx {
			t.Errorf("ProbeDrop%v = (%q, %d), OnDragOver committed (%q, %d)",
				p, gotTarget, gotIdx, wantTarget, wantIdx)
		}
	}
}

// TestComputeDropIndex_Midpoint locks the slot boundary at each sibling's
// midpoint (not a fixed-px trailing band): the leading half inserts before the
// sibling, the trailing half after. A pixel band doesn't scale to small
// widgets, so the rule is proportional.
func TestComputeDropIndex_Midpoint(t *testing.T) {
	c := newTestCanvas(t)
	c.Base().SetLayout(layout.NewVerticalLayout(0))
	c.doc.Root.Children = []models.NodeJSON{
		{Type: "Button", ID: "a"},
		{Type: "Button", ID: "b"},
	}
	c.Reset(c.doc)
	c.Layout(render.Rect{X: 0, Y: 0, W: 400, H: 400})

	a := c.FindCanvasNode("a").Bounds()
	x := a.X + a.W/2
	cases := []struct {
		name string
		y    int
		want int
	}{
		{"above a midpoint → before a", a.Y + a.H/2 - 3, 0},
		{"below a midpoint → after a", a.Y + a.H/2 + 3, 1},
	}
	for _, tc := range cases {
		if got := c.computeDropIndex(c.doc.Root.ID, render.Point{X: x, Y: tc.y}, ""); got != tc.want {
			t.Errorf("%s: computeDropIndex = %d, want %d", tc.name, got, tc.want)
		}
	}
}
