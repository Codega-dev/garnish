package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (conditionNameCell *ConditionNameCell) Build() {
	conditionNameCell.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	conditionNameCell.SetLayoutCrossAlign(core.AlignCenter)
	conditionNameCell.SetStretch(1, 0)
	label := inputs.NewLabel(conditionNameCell.ID()+"-label", "")
	label.Typography = theme.UITextStyleBody
	label.SetStretch(1, 0)
	conditionNameCell.AddChild(label)
	add := inputs.NewButton(conditionNameCell.ID()+"-add", "")
	catalog.ApplyVariant(add, "Button", "Icon")
	add.SetIconName("add")
	add.SetTooltip("Add condition")
	conditionNameCell.AddChild(add)
}
