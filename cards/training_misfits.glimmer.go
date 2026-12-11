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
func (trainingMisfits *TrainingMisfits) Build() {
	trainingMisfits.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	trainingMisfits.SetStretch(1, 1)
	stage_misfits := inputs.NewCard("stage-misfits")
	catalog.ApplyVariant(stage_misfits, "Card", "Outlined")
	stage_misfits.SetStretch(1, 1)
	misfits_unreached := inputs.NewLabel("misfits-unreached", "Not reached.")
	misfits_unreached.SetSelectable(true)
	stage_misfits.AddChild(misfits_unreached)
	misfits_table := inputs.NewTree("misfits-table")
	catalog.ApplyVariant(misfits_table, "Tree", "Table")
	misfits_table.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Family", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Stratum", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Rows", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Relabelled", Resizable: true, Sortable: true}, inputs.TreeColumn{Title: "Carve-out", Resizable: true, Sortable: true}})
	misfits_table.SetVisible(false)
	misfits_table.OverflowY = inputs.OverflowAuto
	misfits_table.SetStretch(1, 1)
	stage_misfits.AddChild(misfits_table)
	misfits_rule := inputs.NewContainer("misfits-rule")
	catalog.ApplyVariant(misfits_rule, "Container", "Outlined")
	misfits_rule.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	misfits_rule.SetVisible(false)
	misfits_rule_text := inputs.NewLabel("misfits-rule-text", "Training rows only. prev_label is kept. A human decision outranks the model. Carve-out families go to Labels tickets.")
	misfits_rule_text.SetSelectable(true)
	misfits_rule_text.Wrap = true
	misfits_rule.AddChild(misfits_rule_text)
	stage_misfits.AddChild(misfits_rule)
	labels_queue_link := inputs.NewLink("labels-queue-link", "Open Labels queue")
	labels_queue_link.SetVisible(false)
	stage_misfits.AddChild(labels_queue_link)
	trainingMisfits.AddChild(stage_misfits)
}
