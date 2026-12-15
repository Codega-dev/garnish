package widgets

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// ColorRampSwatch is one stop in a ColorRamp: the swatch box with its
// caption, the seed's "Base" badge, the edit button and the usage tooltip,
// declared in colorramp_swatch.glimmer.go. The ramp stamps one swatch per
// stop through its stops host and binds the stop's colours, text and
// handlers onto it; the swatch's own layout places the caption, badge and
// button inside the box.
type ColorRampSwatch struct {
	*core.BaseWidget
}

// NewColorRampSwatch builds one swatch with the tree Build declares, then
// attaches its tooltip to the swatch itself so hovering the stop shows the
// usage note the ramp binds.
func NewColorRampSwatch(id string) *ColorRampSwatch {
	s := &ColorRampSwatch{BaseWidget: core.NewBaseWidget(id)}
	s.SetSelf(s)
	s.Build()
	s.Tip().AttachTo(s)
	return s
}

// Caption is the stop's role name, drawn over the fill.
func (s *ColorRampSwatch) Caption() *inputs.Label {
	return core.FindByID(s, s.ID()+"-label").(*inputs.Label)
}

// Badge is the seed stop's "Base" chip.
func (s *ColorRampSwatch) Badge() *inputs.Label {
	return core.FindByID(s, s.ID()+"-seedbadge").(*inputs.Label)
}

// Edit is the stop's edit-affordance button (shown only for editable stops).
func (s *ColorRampSwatch) Edit() *inputs.Button {
	return core.FindByID(s, s.ID()+"-edit").(*inputs.Button)
}

// Tip is the stop's usage tooltip.
func (s *ColorRampSwatch) Tip() *inputs.ToolTip {
	return core.FindByID(s, s.ID()+"-tip").(*inputs.ToolTip)
}
