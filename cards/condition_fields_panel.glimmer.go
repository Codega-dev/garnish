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
func (conditionFieldsPanel *ConditionFieldsPanel) Build() {
	catalog.ApplyVariant(conditionFieldsPanel, "Container", "Plain")
	conditionFieldsPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	FieldsPrompt := inputs.NewLabel("FieldsPrompt", "Which fields may be compared?")
	FieldsPrompt.Typography = theme.UITextStyleTitle
	conditionFieldsPanel.AddChild(FieldsPrompt)
	ConditionFields := inputs.NewCheckbox("ConditionFields", []string{})
	conditionFieldsPanel.AddChild(ConditionFields)
	FieldsHint := inputs.NewLabel("FieldsHint", "")
	FieldsHint.Typography = theme.UITextStyleCaption
	FieldsHint.Wrap = true
	conditionFieldsPanel.AddChild(FieldsHint)
	PreviewPrompt := inputs.NewLabel("PreviewPrompt", "Preview")
	PreviewPrompt.Typography = theme.UITextStyleTitle
	conditionFieldsPanel.AddChild(PreviewPrompt)
	ConditionPreview := inputs.NewCondition("ConditionPreview", nil, predicate.Node{})
	conditionFieldsPanel.AddChild(ConditionPreview)
}
