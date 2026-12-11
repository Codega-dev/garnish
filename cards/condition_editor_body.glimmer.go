package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (conditionEditorBody *ConditionEditorBody) Build() {
	conditionEditorBody.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	norefs := inputs.NewLabel(conditionEditorBody.ID()+"-norefs", "Nothing to compare against here yet.")
	norefs.SetVisible(false)
	norefs.Typography = theme.UITextStyleCaption
	norefs.Wrap = true
	conditionEditorBody.AddChild(norefs)
	cond := inputs.NewCondition(conditionEditorBody.ID()+"-cond", nil, predicate.Node{})
	conditionEditorBody.AddChild(cond)
	actions := inputs.NewContainer(conditionEditorBody.ID() + "-actions")
	actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	actions.SetVisible(false)
	up := inputs.NewButton(conditionEditorBody.ID()+"-up", "Move up")
	catalog.ApplyVariant(up, "Button", "Text")
	up.SetVisible(false)
	actions.AddChild(up)
	down := inputs.NewButton(conditionEditorBody.ID()+"-down", "Move down")
	catalog.ApplyVariant(down, "Button", "Text")
	down.SetVisible(false)
	actions.AddChild(down)
	spacer := inputs.NewSpacer(conditionEditorBody.ID() + "-spacer")
	spacer.SetVisible(false)
	actions.AddChild(spacer)
	remove_host := inputs.NewContainer(conditionEditorBody.ID() + "-remove-host")
	catalog.ApplyVariant(remove_host, "Container", "Plain")
	remove_host.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	actions.AddChild(remove_host)
	conditionEditorBody.AddChild(actions)
}
