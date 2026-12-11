package widgets

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// The frame paints behind everything; the family header items and the
// disabled-preview switch start hidden (SetFamily / SetStops show them as
// the stops require); the stops host carries no layout of its own — the
// ramp lays out each stamped swatch itself. Swatches stamp through the
// host's SetSource over the stop indices (see SetStops).
func (colorRamp *ColorRamp) Build() {
	ramp_frame := inputs.NewContainer(colorRamp.ID() + ".frame")
	catalog.ApplyVariant(ramp_frame, "Container", "Outlined")
	colorRamp.AddChild(ramp_frame)
	ramp_family := inputs.NewLabel(colorRamp.ID()+"-family", "")
	ramp_family.Typography = theme.UITextStyleSubtitle
	ramp_family.Inert = true
	ramp_family.SetVisible(false)
	colorRamp.AddChild(ramp_family)
	ramp_familykind := inputs.NewLabel(colorRamp.ID()+"-familykind", "")
	ramp_familykind.Typography = theme.UITextStyleOverline
	ramp_familykind.Inert = true
	ramp_familykind.Align = inputs.TextAlignRight
	ramp_familykind.SetVisible(false)
	colorRamp.AddChild(ramp_familykind)
	ramp_dispreview := inputs.NewSwitchGroup(colorRamp.ID()+"-dispreview", "Off", "On")
	ramp_dispreview.SetVisible(false)
	colorRamp.AddChild(ramp_dispreview)
	ramp_stops := inputs.NewContainer(colorRamp.ID() + "-stops")
	colorRamp.AddChild(ramp_stops)
	ramp_dispreview_tip := inputs.NewToolTip(colorRamp.ID()+"-dispreview-tip", "Preview the disabled state")
	colorRamp.AddChild(ramp_dispreview_tip)
}
