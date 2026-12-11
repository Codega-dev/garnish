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
func (trainingComparing *TrainingComparing) Build() {
	trainingComparing.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingComparing.SetStretch(1, 1)
	stage_comparing := inputs.NewCard("stage-comparing")
	catalog.ApplyVariant(stage_comparing, "Card", "Outlined")
	stage_comparing.SetStretch(1, 1)
	comparing_unreached := inputs.NewLabel("comparing-unreached", "Not reached.")
	comparing_unreached.SetSelectable(true)
	stage_comparing.AddChild(comparing_unreached)
	compare_chips := inputs.NewChip("compare-chips", "")
	catalog.ApplyVariant(compare_chips, "Chip", "Outlined")
	compare_chips.SetVisible(false)
	stage_comparing.AddChild(compare_chips)
	compare_table := inputs.NewTree("compare-table")
	catalog.ApplyVariant(compare_table, "Tree", "Table")
	compare_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Resizable: true}, inputs.TreeColumn{Title: "Train", Resizable: true}, inputs.TreeColumn{Title: "Holdout", Resizable: true}, inputs.TreeColumn{Title: "Base", Resizable: true}, inputs.TreeColumn{Title: "Tuned", Resizable: true}, inputs.TreeColumn{Title: "Change", Resizable: true}, inputs.TreeColumn{Title: "Macro", Resizable: true}})
	compare_table.SetVisible(false)
	compare_table.OverflowY = inputs.OverflowAuto
	compare_table.SetStretch(1, 1)
	stage_comparing.AddChild(compare_table)
	mcnemar_line := inputs.NewLabel("mcnemar-line", "")
	mcnemar_line.SetSelectable(true)
	mcnemar_line.SetVisible(false)
	stage_comparing.AddChild(mcnemar_line)
	weak_alert := inputs.NewNotificationList("weak-alert")
	catalog.ApplyVariant(weak_alert, "NotificationList", "Stack")
	weak_alert.MaxVisible = 1
	stage_comparing.AddChild(weak_alert)
	trainingComparing.AddChild(stage_comparing)
}
