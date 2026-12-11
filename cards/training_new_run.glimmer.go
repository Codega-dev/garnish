package cards

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (trainingNewRun *TrainingNewRun) Build() {
	trainingNewRun.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	new_run_dialog := dialogs.NewDialog("new-run-dialog")
	new_run_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(4)))
	new_run_dialog.Title = "New run"
	new_error := inputs.NewNotificationList("new-error")
	catalog.ApplyVariant(new_error, "NotificationList", "Stack")
	new_error.MaxVisible = 1
	new_error.Open = false
	new_run_dialog.AddChild(new_error)
	new_dataset := inputs.NewComboBox("new-dataset", []string{})
	catalog.ApplyVariant(new_dataset, "ComboBox", "Outlined")
	new_dataset.SetLabel("Dataset file")
	new_run_dialog.AddChild(new_dataset)
	new_base := inputs.NewTextInput("new-base")
	catalog.ApplyVariant(new_base, "TextInput", "Outlined")
	new_base.SetLabel("Base model")
	new_run_dialog.AddChild(new_base)
	new_outdir := inputs.NewTextInput("new-outdir")
	catalog.ApplyVariant(new_outdir, "TextInput", "Outlined")
	new_outdir.SetLabel("Out dir")
	new_run_dialog.AddChild(new_outdir)
	new_floor := inputs.NewNumberInput("new-floor")
	catalog.ApplyVariant(new_floor, "NumberInput", "Outlined")
	new_floor.SetLabel("Adopt floor")
	new_run_dialog.AddChild(new_floor)
	file_run := inputs.NewButton("file-run", "File run")
	catalog.ApplyVariant(file_run, "Button", "Filled")
	new_run_dialog.AddChild(file_run)
	cancel_new := inputs.NewButton("cancel-new", "Cancel")
	catalog.ApplyVariant(cancel_new, "Button", "Text")
	new_run_dialog.AddChild(cancel_new)
	trainingNewRun.AddChild(new_run_dialog)
}
