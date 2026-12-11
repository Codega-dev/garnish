package pagedesign

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

// fillProbeH is the height a leaf is re-measured at to find out whether it
// grows to fill whatever it is offered.
const fillProbeH = 1 << 14

// PinNaturalHeights caps every fill-height leaf of a materialised page at
// its natural height at width w. A chart (or any leaf that answers
// Measure(MaxH) with MaxH) inflates when the vertical layout offers it the
// whole column, the sum of the column then overshoots, and the layout
// shrinks every sibling — Labels included — to a sliver. Pinning the
// natural height first makes Measure(MaxH) equal Measure(), so a page laid
// out at its measured height keeps every widget at its own size.
//
// **invariant:** a leaf whose Measure does not depend on MaxH is untouched;
// an author-set Hints.Max.H is never loosened.
func PinNaturalHeights(root core.Widget, w int) {
	if root == nil {
		return
	}
	for _, c := range root.Children() {
		PinNaturalHeights(c, w)
	}
	if len(root.Children()) > 0 {
		return
	}
	natural := root.Measure(render.Constraints{MaxW: w})
	filled := root.Measure(render.Constraints{MaxW: w, MaxH: fillProbeH})
	if filled.H > natural.H && natural.H > 0 {
		if h := &root.Base().Hints; h.Max.H == 0 || h.Max.H > natural.H {
			h.Max.H = natural.H
		}
	}
}
