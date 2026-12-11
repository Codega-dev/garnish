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
func (trainingSpec *TrainingSpec) Build() {
	trainingSpec.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingSpec.SetStretch(1, 1)
	stage_spec := inputs.NewCard("stage-spec")
	catalog.ApplyVariant(stage_spec, "Card", "Outlined")
	stage_spec.SetStretch(1, 1)
	spec_unreached := inputs.NewLabel("spec-unreached", "Not reached.")
	spec_unreached.SetSelectable(true)
	stage_spec.AddChild(spec_unreached)
	spec_grid := inputs.NewTree("spec-grid")
	catalog.ApplyVariant(spec_grid, "Tree", "Table")
	spec_grid.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true}, inputs.TreeColumn{Title: "Train", Resizable: true}, inputs.TreeColumn{Title: "Holdout", Resizable: true}, inputs.TreeColumn{Title: "Base", Resizable: true}, inputs.TreeColumn{Title: "Tuned", Resizable: true}, inputs.TreeColumn{Title: "Change", Resizable: true}, inputs.TreeColumn{Title: "Macro", Resizable: true}})
	spec_grid.SetVisible(false)
	spec_grid.OverflowY = inputs.OverflowAuto
	spec_grid.SetStretch(1, 1)
	stage_spec.AddChild(spec_grid)
	spec_note := inputs.NewNotificationList("spec-note")
	catalog.ApplyVariant(spec_note, "NotificationList", "Stack")
	spec_note.SetVisible(false)
	spec_note.MaxVisible = 1
	stage_spec.AddChild(spec_note)
	accept_spec := inputs.NewButton("accept-spec", "Accept spec")
	catalog.ApplyVariant(accept_spec, "Button", "Filled")
	accept_spec.SetVisible(false)
	withdraw_spec := inputs.NewButton("withdraw-spec", "Withdraw")
	catalog.ApplyVariant(withdraw_spec, "Button", "Text")
	withdraw_spec.SetVisible(false)
	stage_spec.SetActions(accept_spec, withdraw_spec)
	trainingSpec.AddChild(stage_spec)
}
