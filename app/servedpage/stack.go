package servedpage

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
)

// A page may name containers that have their parts side by side, and in a page as narrow as
// a phone's one below the other (Bindings.Stack): a list and what it is about, or a
// heading and its buttons.

// stacked is how a container and its parts are while the page is wide.
type stacked struct {
	in     core.Widget
	engine core.Layout
	hints  []core.SizeHints
}

// stack brings the containers that Bindings.Stack names to the width of the page, those in
// cards too.
func (v *View) stack(width int) {
	narrow := float64(width) < float64(core.BreakpointSm)*render.UIScale()
	if width <= 0 || narrow == v.narrow {
		return
	}
	v.narrow = narrow
	v.all.stack()
}

// stack brings the containers of the scope and of the cards in it to View.narrow.
func (s *scope) stack() {
	for _, c := range s.cards {
		c.stack()
	}
	if !s.narrow {
		for _, was := range s.wide {
			was.in.Base().SetLayout(was.engine)
			for i, c := range was.in.Children() {
				if i < len(was.hints) {
					c.Base().Hints = was.hints[i]
				}
			}
		}
		s.wide = nil
		return
	}
	for _, id := range s.bindings.Stack {
		if s.page.cards[id] != s.card {
			continue
		}
		in := s.find(id)
		if in == nil {
			continue // a gap already
		}
		row, ok := in.Base().LayoutEngine().(*layout.HorizontalLayout)
		if !ok {
			continue
		}
		was := stacked{in: in, engine: row}
		for _, c := range in.Children() {
			h := &c.Base().Hints
			was.hints = append(was.hints, *h)
			if fixed := h.Min.W == h.Max.W && h.Max.W > 0; fixed { // a column, which has the whole width now
				h.Min.W, h.Max.W, h.Preferred.W, h.StretchH = 0, 0, 0, 1
			}
		}
		s.wide = append(s.wide, was)
		in.Base().SetLayout(layout.NewVerticalLayout(row.Spacing))
	}
}

// Layout implements core.Widget.
func (v *View) Layout(r render.Rect) {
	v.stack(r.W)
	v.BaseWidget.Layout(r)
}
