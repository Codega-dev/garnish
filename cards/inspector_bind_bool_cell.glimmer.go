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
func (inspectorBindBoolCell *InspectorBindBoolCell) Build() {
	inspectorBindBoolCell.SetLayout(layout.NewVerticalLayout(0))
	boolbind := core.NewBaseWidget(inspectorBindBoolCell.ID() + "-boolbind")
	boolbind.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	boolbind.SetLayoutCrossAlign(core.AlignCenter)
	boolbind.SetFixedSize(valueColW, 0)
	static := inputs.NewCheckbox(inspectorBindBoolCell.ID()+"-static", []string{""})
	static.SetFixedSize(28, 0)
	boolbind.AddChild(static)
	bind := inputs.NewComboBox(inspectorBindBoolCell.ID()+"-bind", []string{})
	bind.SetFixedSize(valueColW-32, 0)
	boolbind.AddChild(bind)
	inspectorBindBoolCell.AddChild(boolbind)
}
