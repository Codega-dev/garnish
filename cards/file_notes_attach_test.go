package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// What is stored behind a stroke comes back, and a stroke without it, or with something
// else, is about no node and still a stroke.
func TestAttachment_Stored(t *testing.T) {
	at := attachment{ID: "needs-notice", X: 0.25, Y: 0.5, W: 0.5, H: 0.125}
	in := anchorInput("g", "c", map[string]any{
		"mark": 3, "scope": map[string]any{"kind": "preview"},
		"stroke": map[string]any{"tool": "box", "points": [][]float64{{0.1, 0.2}, {0.3, 0.4}}, "at": at},
	})
	stroke, _ := in["stroke"].(string)
	if stroke != "box:3;M 0.1 0.2 L 0.3 0.4;0.25000 0.50000 0.50000 0.12500 needs-notice" {
		t.Fatalf("stored %q", stroke)
	}
	for text, want := range map[string]attachment{
		stroke:                                at,
		"box:3;M 0.1 0.2 L 0.3 0.4":           {},
		"box:3;M 0.1 0.2 L 0.3 0.4;what":      {},
		"box:3;M 0.1 0.2 L 0.3 0.4;0 0 0 1 x": {},
	} {
		tool, mark, pts := decodeStroke(text)
		if tool != inputs.ToolBox || mark != 3 || len(pts) != 2 || pts[1] != (inputs.Point{X: 0.3, Y: 0.4}) {
			t.Errorf("%q reads as %v %d %v", text, tool, mark, pts)
		}
		_, rest, _ := cutStroke(text)
		if got := parseAttachment(rest); got != want {
			t.Errorf("%q is about %+v, want %+v", text, got, want)
		}
	}
}

// A box is about what it goes round, an arrow and a dot about what they point at, and
// nothing that does not show.
func TestAttach(t *testing.T) {
	cr := render.Rect{X: 10, Y: 20, W: 1000, H: 1000}
	places := []NodePlace{
		{ID: "page", Rect: cr, Shown: true},
		{ID: "card", Rect: render.Rect{X: 110, Y: 120, W: 500, H: 400}, Shown: true},
		{ID: "title", Rect: render.Rect{X: 130, Y: 140, W: 200, H: 40}, Shown: true},
		{ID: "dialog", Rect: render.Rect{X: 110, Y: 120, W: 500, H: 400}},
	}
	p := func(x, y float64) inputs.Point { return inputs.Point{X: x, Y: y} }
	for want, s := range map[string]inputs.Stroke{
		"card":  {Tool: inputs.ToolBox, Points: []inputs.Point{p(0.09, 0.09), p(0.61, 0.52)}},
		"title": {Tool: inputs.ToolArrow, Points: []inputs.Point{p(0.9, 0.9), p(0.2, 0.14)}},
		"page":  {Tool: inputs.ToolPen, Points: []inputs.Point{p(0.9, 0.9)}},
	} {
		if got := attach(s, cr, places); got.ID != want {
			t.Errorf("%v is about %q, want %q", s, got.ID, want)
		}
	}
}
