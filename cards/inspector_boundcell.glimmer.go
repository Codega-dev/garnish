package cards

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (inspectorBoundCell *InspectorBoundCell) Build() {
	inspectorBoundCell.SetLayout(layout.NewVerticalLayout(0))
	bound := core.NewBaseWidget(inspectorBoundCell.ID() + "-bound")
	bound.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	bound.SetLayoutCrossAlign(core.AlignCenter)
	bound.SetFixedSize(valueColW, 0)
	mark := inputs.NewLabel(inspectorBoundCell.ID()+"-mark", "r")
	bound.AddChild(mark)
	val := inputs.NewLabel(inspectorBoundCell.ID()+"-val", "")
	val.SetStretch(1, 0)
	bound.AddChild(val)
	tip := newInspectorBoundTip(inspectorBoundCell.ID()+"-bound_tooltip", bound)
	bound.AddChild(tip)
	inspectorBoundCell.AddChild(bound)
}
