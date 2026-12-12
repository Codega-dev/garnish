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
// The frame paints behind everything; frame and stops host start hidden
// (the constructor shows the frame, SetStops shows the host — both are
// empty chrome/host containers in Build, the declared-hidden form the
// empty-container page rule asks for); the family header items and the
// disabled-preview switch start hidden (SetFamily / SetStops show them as
// the stops require); the stops host carries no layout of its own — the
// ramp lays out each stamped swatch itself. Swatches stamp through the
// host's SetSource over the stop indices (see SetStops). The switch's
// Off/On options are added by the constructor: the designer reader cannot
// model NewSwitchGroup or AddButton on a receiver-derived group id (the
// shell nav groups declare the same way).
func (colorRamp *ColorRamp) Build() {
	_frame := inputs.NewContainer(colorRamp.ID() + ".frame")
	catalog.ApplyVariant(_frame, "Container", "Outlined")
	_frame.SetVisible(false)
	colorRamp.AddChild(_frame)
	family := inputs.NewLabel(colorRamp.ID()+"-family", "")
	family.SetVisible(false)
	family.Inert = true
	family.Typography = theme.UITextStyleSubtitle
	colorRamp.AddChild(family)
	familykind := inputs.NewLabel(colorRamp.ID()+"-familykind", "")
	familykind.SetVisible(false)
	familykind.Inert = true
	familykind.Typography = theme.UITextStyleOverline
	familykind.Align = inputs.TextAlignRight
	colorRamp.AddChild(familykind)
	dispreview := inputs.NewButtonGroup(colorRamp.ID()+"-dispreview", 0)
	catalog.ApplyVariant(dispreview, "ButtonGroup", "Switch")
	dispreview.SetVisible(false)
	colorRamp.AddChild(dispreview)
	stops := inputs.NewContainer(colorRamp.ID() + "-stops")
	stops.SetVisible(false)
	colorRamp.AddChild(stops)
	dispreview_tip := inputs.NewToolTip(colorRamp.ID()+"-dispreview-tip", "")
	dispreview_tip.Text = "Preview the disabled state"
	colorRamp.AddChild(dispreview_tip)
}
