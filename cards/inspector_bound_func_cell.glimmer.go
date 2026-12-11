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
func (inspectorBoundFuncCell *InspectorBoundFuncCell) Build() {
	inspectorBoundFuncCell.SetLayout(layout.NewVerticalLayout(0))
	bound := core.NewBaseWidget(inspectorBoundFuncCell.ID() + "-bound")
	bound.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	bound.SetLayoutCrossAlign(core.AlignCenter)
	bound.SetFixedSize(valueColW, 0)
	val := inputs.NewLabel(inspectorBoundFuncCell.ID()+"-val", "")
	val.SetStretch(1, 0)
	tip := newInspectorBoundTip(inspectorBoundFuncCell.ID()+"-val_tooltip", val)
	val.AddChild(tip)
	bound.AddChild(val)
	inspectorBoundFuncCell.AddChild(bound)
}
