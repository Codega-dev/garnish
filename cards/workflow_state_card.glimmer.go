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
func (workflowStateCard *WorkflowStateCard) Build() {
	workflowStateCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	workflowStateCard.SetStretch(1, 0)
	state_card := inputs.NewCard("state-card")
	state_header := inputs.NewContainer("state-header")
	state_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	state_header.SetStretch(1, 0)
	state_title := inputs.NewLabel("state-title", "")
	state_title.SetStretch(1, 0)
	state_header.AddChild(state_title)
	state_card.AddChild(state_header)
	state_handler_row := core.NewBaseWidget("state-handler-row")
	state_handler_row.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	state_handler_row.SetVisible(false)
	state_handler_row.SetStretch(1, 0)
	state_handler_label := inputs.NewLabel("state-handler-label", "onEnter(string)")
	state_handler_label.Typography = theme.UITextStyleCaption
	state_handler_row.AddChild(state_handler_label)
	state_handler_combo := inputs.NewComboBox("state-handler-combo", []string{})
	state_handler_row.AddChild(state_handler_combo)
	state_card.AddChild(state_handler_row)
	state_executor_row := core.NewBaseWidget("state-executor-row")
	state_executor_row.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	state_executor_row.SetVisible(false)
	state_executor_row.SetStretch(1, 0)
	state_executor_label := inputs.NewLabel("state-executor-label", "executor")
	state_executor_label.Typography = theme.UITextStyleCaption
	state_executor_row.AddChild(state_executor_label)
	state_executor_combo := inputs.NewComboBox("state-executor-combo", []string{})
	state_executor_row.AddChild(state_executor_combo)
	state_card.AddChild(state_executor_row)
	state_model_row := core.NewBaseWidget("state-model-row")
	state_model_row.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	state_model_row.SetVisible(false)
	state_model_row.SetStretch(1, 0)
	state_model_label := inputs.NewLabel("state-model-label", "model")
	state_model_label.Typography = theme.UITextStyleCaption
	state_model_row.AddChild(state_model_label)
	state_model_combo := inputs.NewComboBox("state-model-combo", []string{})
	state_model_row.AddChild(state_model_combo)
	state_card.AddChild(state_model_row)
	state_level_row := core.NewBaseWidget("state-level-row")
	state_level_row.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	state_level_row.SetVisible(false)
	state_level_row.SetStretch(1, 0)
	state_level_label := inputs.NewLabel("state-level-label", "Level")
	state_level_label.Typography = theme.UITextStyleCaption
	state_level_row.AddChild(state_level_label)
	state_level_combo := inputs.NewComboBox("state-level-combo", []string{"Ticket's own level", "1 — one file", "2 — several files in one repository", "3 — across repositories, or judging", "4 — planning"})
	state_level_combo.SortOptions = false
	state_level_row.AddChild(state_level_combo)
	state_card.AddChild(state_level_row)
	workflowStateCard.AddChild(state_card)

	// Wires
	state_level_combo.SubscribeChanged(func(_ inputs.ComboChangeEvent) { workflowStateCard.levelChanged() })
}
