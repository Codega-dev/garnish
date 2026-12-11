package cards

import (
	"github.com/ricochet2200/glimmer/canvas"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// pageHostDefaultW is the width a page host reports before it has been laid
// out once.
const pageHostDefaultW = 960

// pageHost hosts a materialised page for the draw overlay: its natural size
// is the page measured at the host's width with unbounded height, so the
// overlay's fit-contain keeps a 1:1 scale and no Label is ever squeezed.
//
// **invariant:** the page is laid out at the host's width and at the height
// it measures for that width, never the height the host was handed (a page
// that measures no height at all takes the handed rect).
// **invariant:** Measure with no width constraint reports the width of the
// last Layout (pageHostDefaultW before the first).
type pageHost struct {
	*core.BaseWidget
	page    core.Widget
	width   int
	changed bool
}

func newPageHost(id string, page core.Widget) *pageHost {
	h := &pageHost{BaseWidget: core.NewBaseWidget(id), page: page}
	h.SetSelf(h)
	// The page rides as a hosted child without a child-list mutation: the
	// host parents it, reports it through Children and draws it directly,
	// so Build never needs to declare the materialised tree.
	if page != nil {
		page.SetParent(h)
	}
	return h
}

// Children reports the hosted page so tree walkers (hit-testing, unmount)
// see through the host.
func (h *pageHost) Children() []core.Widget {
	if h.page == nil {
		return nil
	}
	return []core.Widget{h.page}
}

// Draw paints the hosted page. BaseWidget.Draw would only paint the child
// slice (which stays empty without AddChild), so the host paints its page
// directly.
func (h *pageHost) Draw(s canvas.Surface) {
	core.DrawChildrenClipped(s, h.Bounds(), h.Children())
}

// Measure reports the page at the host's width and its own natural height.
func (h *pageHost) Measure(c render.Constraints) render.Size {
	w := c.MaxW
	if w <= 0 {
		w = h.width
	}
	if w <= 0 {
		w = pageHostDefaultW
	}
	sz := h.page.Measure(render.Constraints{MaxW: w, MaxH: 0 /* unbounded: the page's own height */})
	return render.Size{W: w, H: sz.H}
}

// Layout lays the page out at the rect's width and its natural height.
func (h *pageHost) Layout(r render.Rect) {
	h.SetBounds(r)
	h.changed = r.W != h.width
	h.width = r.W
	sz := h.page.Measure(render.Constraints{MaxW: r.W, MaxH: 0 /* unbounded: the page's own height */})
	if sz.H <= 0 {
		// A root with no layout of its own measures nothing; it takes
		// the rect it was given.
		sz.H = r.H
	}
	h.page.Layout(render.Rect{X: r.X, Y: r.Y, W: r.W, H: sz.H})
}

// Width reports the width the host was last laid out at.
func (h *pageHost) Width() int { return h.width }

// Layout lays the view out and, when the live host settled at a width other
// than the one the overlay measured it at, lays out once more so the overlay
// contains the page at a true 1:1 scale.
func (v *PageDesignView) Layout(r render.Rect) {
	v.BaseWidget.Layout(r)
	for i := 0; i < 3 && v.pageHost != nil && v.pageHost.changed; i++ {
		v.BaseWidget.Layout(r)
	}
}

// Measure primes the live host with the width it is about to get.
func (v *PageDesignView) Measure(c render.Constraints) render.Size {
	if v.pageHost != nil && c.MaxW > 0 {
		v.pageHost.width = c.MaxW
	}
	return v.BaseWidget.Measure(c)
}
