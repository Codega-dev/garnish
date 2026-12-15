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
func (inspectorBindIntCell *InspectorBindIntCell) Build() {
	inspectorBindIntCell.SetLayout(layout.NewVerticalLayout(0))
	intbind := core.NewBaseWidget(inspectorBindIntCell.ID() + "-intbind")
	intbind.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	intbind.SetLayoutCrossAlign(core.AlignCenter)
	intbind.SetFixedSize(valueColW, 0)
	static := inputs.NewTextInput(inspectorBindIntCell.ID() + "-static")
	static.SetFixedSize(52, 0)
	intbind.AddChild(static)
	bind := inputs.NewComboBox(inspectorBindIntCell.ID()+"-bind", []string{"stage"})
	bind.SetFixedSize(valueColW-60, 0)
	intbind.AddChild(bind)
	inspectorBindIntCell.AddChild(intbind)

	// Wires
	static.SubscribeChanged(func(v string) { inspectorBindIntCell.onStatic(v) })
	bind.SubscribeChanged(func(v inputs.ComboChangeEvent) { inspectorBindIntCell.onPick(v) })
}
