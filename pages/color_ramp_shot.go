//go:build shots

package pages

import (
	"strconv"

	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// ColorRampShot stages the Theme page's colour ramps side by side — one
// widgets.ColorRamp per family, seeded through the same colorFamilies() /
// rampStops() path the live page uses, so the shot can't drift from what the
// designer actually renders.
//
// The seeded families (Primary, Surface) each own a column; the seedless
// families (Status, Utility) share one column, stacked with a flexible spacer
// between them. Every column stretches to the tallest so the three read as one
// aligned block — the ramps grow their rows to fill, and the spacer takes up the
// slack the shorter stacked column would otherwise leave.
func ColorRampShot() core.Widget {
	tk := theme.Active().Tokens
	row := inputs.NewContainer("ramp-shot")
	row.SetLayout(layout.NewHorizontalLayout(tk.Space(3)))
	// Plain: the shot should show the ramps, not the scaffolding holding them.
	row.SetVariant(theme.ContainerPlain)

	var seeded, peerRamps []*widgets.ColorRamp
	for _, f := range colorFamilies() {
		r := widgets.NewColorRamp("theme-ramp-" + f.key)
		r.SetFamily(f.label, f.baseGet != nil)
		r.SetStops(rampStops(f, tk))
		if f.badgeBg == nil {
			peerRamps = append(peerRamps, r)
		} else {
			seeded = append(seeded, r)
		}
	}

	for _, r := range seeded {
		r.SetStretch(0, 1) // fill the column height; the ramp grows its rows to match
		row.AddChild(r)
	}

	if len(peerRamps) > 0 {
		peers := inputs.NewContainer("ramp-shot-peers")
		peers.SetLayout(layout.NewVerticalLayout(tk.Space(3)))
		peers.SetVariant(theme.ContainerPlain)
		peers.SetStretch(0, 1)
		for i, r := range peerRamps {
			if i > 0 {
				// A flexible spacer between the stacked families forces the column to
				// the height of the seeded ramps rather than leaving it short.
				sp := inputs.NewSpacer("ramp-shot-spacer-" + strconv.Itoa(i))
				sp.SetStretch(0, 1)
				peers.AddChild(sp)
			}
			r.SetStretch(0, r.StopCount()) // each peer ramp grows in proportion to its rows
			peers.AddChild(r)
		}
		row.AddChild(peers)
	}
	return row
}
