package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (stepperStepsPanel *StepperStepsPanel) Build() {
	catalog.ApplyVariant(stepperStepsPanel, "Container", "Plain")
	stepperStepsPanel.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	StepsPrompt := inputs.NewLabel("StepsPrompt", "Which states become steps?")
	StepsPrompt.Typography = theme.UITextStyleTitle
	stepperStepsPanel.AddChild(StepsPrompt)
	StepsPreview := inputs.NewLabel("StepsPreview", "")
	StepsPreview.Typography = theme.UITextStyleCaption
	StepsPreview.Wrap = true
	stepperStepsPanel.AddChild(StepsPreview)
	StepsWorkflow := inputs.NewComboBox("StepsWorkflow", []string{})
	StepsWorkflow.SetVisible(false)
	StepsWorkflow.Clearable = true
	StepsWorkflow.SetLabel("Workflow")
	StepsWorkflow.SetPlaceholder("Select a workflow")
	stepperStepsPanel.AddChild(StepsWorkflow)
	StepsNote := inputs.NewLabel("StepsNote", "")
	StepsNote.Typography = theme.UITextStyleCaption
	StepsNote.Wrap = true
	stepperStepsPanel.AddChild(StepsNote)
}
