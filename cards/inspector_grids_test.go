package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
)

// propRowByKey finds the row keyed key.
func propRowByKey(rows []inputs.PropertyRow, key string) (inputs.PropertyRow, bool) {
	for _, r := range rows {
		if string(r.Key) == key {
			return r, true
		}
	}
	return inputs.PropertyRow{}, false
}

// laidOutAnchor is a widget with real bounds for a popover to anchor on.
func laidOutAnchor() core.Widget {
	a := core.NewBaseWidget("t-anchor")
	a.Layout(render.Rect{X: 10, Y: 10, W: 80, H: 20})
	return a
}

// layOutInspector measures and lays the inspector out at w×h.
func layOutInspector(in *Inspector, w, h int) {
	in.Measure(render.Constraints{MaxW: w, MaxH: h})
	in.Layout(render.Rect{W: w, H: h})
}

var _ = testing.T{}
