// Edit this file visually:
//
//	GARNISH_OPEN=cards/design_board_view.glimmer.go go run ./cmd/garnish
package cards

import (
	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// The Brief tab and the boards are tabs fed through SetSource (the empty
// db-tabs host below owns no pages of its own); the brief area (db-brief)
// shows while Brief is open and the board area while a board is. The
// notes cards under the brief editor are four declared cards, hidden
// until the bundle has lines for them; each card's lines are a stamped
// host fed through the Data section below, so data rebuilds never
// hand-compose. The
// annotation subtree (tools, live host with the overlay, revise/approve
// bar) is the shared annotator, declared here inline with db- ids the
// way PageDesignView declares it with pd- ids; a note is written in the
// note box on its mark (AnnotationNote, its own card), so there is no
// annotations panel.
func (designBoardView *DesignBoardView) Build() {
	designBoardView.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	designBoardView.SetStretch(1, 1)
	db_head := inputs.NewContainer("db-head")
	db_head.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	db_head.SetLayoutCrossAlign(core.AlignCenter)
	db_head.SetStretch(1, 0)
	db_title := inputs.NewLabel("db-title", "Design")
	db_title.Typography = theme.UITextStyleTitle
	db_head.AddChild(db_title)
	db_subhead := inputs.NewLabel("db-subhead", "")
	db_head.AddChild(db_subhead)
	db_head_spacer := inputs.NewSpacer("db-head-spacer")
	db_head.AddChild(db_head_spacer)
	db_open_canvas := inputs.NewButton("db-open-canvas", "Open canvas")
	catalog.ApplyVariant(db_open_canvas, "Button", "Text")
	db_open_canvas.SetVisible(false)
	db_head.AddChild(db_open_canvas)
	designBoardView.AddChild(db_head)
	db_progress := inputs.NewLabel("db-progress", "Round running…")
	db_progress.SetVisible(false)
	designBoardView.AddChild(db_progress)
	db_tabs := inputs.NewTabView("db-tabs")
	db_tabs.SetStretch(1, 0)
	designBoardView.AddChild(db_tabs)
	db_tools_row := inputs.NewContainer("db-tools-row")
	catalog.ApplyVariant(db_tools_row, "Container", "Plain")
	db_tools_row.SetLayout(layout.NewHorizontalLayout(0))
	db_tools_row.SetVisible(false)
	db_tools := inputs.NewButtonGroup("db-tools", theme.ButtonOutlined)
	catalog.ApplyVariant(db_tools, "ButtonGroup", "Segmented")
	db_tools.AddButton("db_tools_btn_0", "Pen")
	db_tools.AddButton("db_tools_btn_1", "Arrow")
	db_tools.AddButton("db_tools_btn_2", "Box")
	db_tools.AddButton("db_tools_btn_3", "Erase")
	db_tools.SetActive(0)
	db_tools_row.AddChild(db_tools)
	designBoardView.AddChild(db_tools_row)
	db_live := inputs.NewContainer("db-live")
	db_live.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_overlay := inputs.NewDrawOverlay("db-overlay")
	db_live.AddChild(db_overlay)
	db_live_reason := inputs.NewLabel("db-live-reason", "")
	db_live_reason.SetVisible(false)
	db_live.AddChild(db_live_reason)
	db_live_note := inputs.NewLabel("db-live-note", "")
	db_live_note.SetVisible(false)
	db_live.AddChild(db_live_note)
	designBoardView.AddChild(db_live)
	db_brief := inputs.NewContainer("db-brief")
	db_brief.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_brief.SetVisible(false)
	db_brief.SetStretch(1, 0)
	db_brief_editor := editors.NewEditor("db-brief-editor", nil)
	catalog.ApplyVariant(db_brief_editor, "Editor", "Glimmer Doc")
	db_brief_editor.SetStretch(1, 0)
	db_brief.AddChild(db_brief_editor)
	db_brief_changed := inputs.NewLabel("db-brief-changed", "Edited since the last round. The next Revise sends it.")
	db_brief_changed.SetVisible(false)
	db_brief_changed.Typography = theme.UITextStyleCaption
	db_brief.AddChild(db_brief_changed)
	db_brief_save_row := inputs.NewContainer("db-brief-save-row")
	db_brief_save_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_brief_save_row.SetStretch(1, 0)
	db_brief_save_spacer := inputs.NewSpacer("db-brief-save-spacer")
	db_brief_save_row.AddChild(db_brief_save_spacer)
	db_brief_save := inputs.NewButton("db-brief-save", "Save brief")
	catalog.ApplyVariant(db_brief_save, "Button", "Filled")
	db_brief_save.SetVisible(false)
	db_brief_save_row.AddChild(db_brief_save)
	db_brief.AddChild(db_brief_save_row)
	db_notes := inputs.NewContainer("db-notes")
	db_notes.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_notes.SetVisible(false)
	db_change_card := inputs.NewCard("db-change-card")
	db_change_card.SetVisible(false)
	db_change_card.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_change_card_title := inputs.NewLabel("db-change-card-title", "Change request")
	db_change_card_title.Typography = theme.UITextStyleSubtitle
	db_change_card.AddChild(db_change_card_title)
	db_change_card_lines := inputs.NewContainer("db-change-card-lines")
	catalog.ApplyVariant(db_change_card_lines, "Container", "Plain")
	db_change_card_lines.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_change_card_line := inputs.NewLabel("db-change-card-line", "")
	db_change_card_line.Wrap = true
	db_change_card_lines.AddChild(db_change_card_line)
	db_change_card.AddChild(db_change_card_lines)
	db_notes.AddChild(db_change_card)
	db_questions := inputs.NewCard("db-questions")
	db_questions.SetVisible(false)
	db_questions.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_questions_title := inputs.NewLabel("db-questions-title", "Questions")
	db_questions_title.Typography = theme.UITextStyleSubtitle
	db_questions.AddChild(db_questions_title)
	db_questions_lines := inputs.NewContainer("db-questions-lines")
	catalog.ApplyVariant(db_questions_lines, "Container", "Plain")
	db_questions_lines.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_questions_line := inputs.NewLabel("db-questions-line", "")
	db_questions_line.Wrap = true
	db_questions_lines.AddChild(db_questions_line)
	db_questions.AddChild(db_questions_lines)
	db_notes.AddChild(db_questions)
	db_decisions := inputs.NewCard("db-decisions")
	db_decisions.SetVisible(false)
	db_decisions.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_decisions_title := inputs.NewLabel("db-decisions-title", "Decisions")
	db_decisions_title.Typography = theme.UITextStyleSubtitle
	db_decisions.AddChild(db_decisions_title)
	db_decisions_lines := inputs.NewContainer("db-decisions-lines")
	catalog.ApplyVariant(db_decisions_lines, "Container", "Plain")
	db_decisions_lines.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_decisions_line := inputs.NewLabel("db-decisions-line", "")
	db_decisions_line.Wrap = true
	db_decisions_lines.AddChild(db_decisions_line)
	db_decisions.AddChild(db_decisions_lines)
	db_notes.AddChild(db_decisions)
	db_gaps := inputs.NewCard("db-gaps")
	db_gaps.SetVisible(false)
	db_gaps.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_gaps_title := inputs.NewLabel("db-gaps-title", "Gaps")
	db_gaps_title.Typography = theme.UITextStyleSubtitle
	db_gaps.AddChild(db_gaps_title)
	db_gaps_lines := inputs.NewContainer("db-gaps-lines")
	catalog.ApplyVariant(db_gaps_lines, "Container", "Plain")
	db_gaps_lines.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_gaps_line := inputs.NewLabel("db-gaps-line", "")
	db_gaps_line.Wrap = true
	db_gaps_lines.AddChild(db_gaps_line)
	db_gaps.AddChild(db_gaps_lines)
	db_notes.AddChild(db_gaps)
	db_brief.AddChild(db_notes)
	designBoardView.AddChild(db_brief)
	db_revise_text := inputs.NewTextInput("db-revise-text")
	db_revise_text.SetVisible(false)
	designBoardView.AddChild(db_revise_text)
	db_actions := inputs.NewContainer("db-actions")
	db_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	db_actions.SetVisible(false)
	db_revise := inputs.NewButton("db-revise", "Revise")
	catalog.ApplyVariant(db_revise, "Button", "Outlined")
	db_revise.SetVisible(false)
	db_actions.AddChild(db_revise)
	db_approve := inputs.NewButton("db-approve", "Approve")
	catalog.ApplyVariant(db_approve, "Button", "Filled")
	db_approve.SetVisible(false)
	db_actions.AddChild(db_approve)
	designBoardView.AddChild(db_actions)
	db_status := inputs.NewNotificationList("db-status")
	db_status.SetVisible(false)
	designBoardView.AddChild(db_status)

	// Data
	designBoardView.bindData()
}

// Data bindings: the lines of each note card, one template label per line.
var DesignBoardViewChangeLinesDataset = models.Dataset{
	Name:         "changeLines",
	Target:       "db-change-card-lines",
	SourceFunc:   &models.FuncSource{Recv: "DesignBoardView", Name: "ChangeLinesSource"},
	ItemBindings: []models.RecordFieldBinding{{Target: "db-change-card-line", Column: "value", Field: "Text"}},
}

var DesignBoardViewQuestionLinesDataset = models.Dataset{
	Name:         "questionLines",
	Target:       "db-questions-lines",
	SourceFunc:   &models.FuncSource{Recv: "DesignBoardView", Name: "QuestionLinesSource"},
	ItemBindings: []models.RecordFieldBinding{{Target: "db-questions-line", Column: "value", Field: "Text"}},
}

var DesignBoardViewDecisionLinesDataset = models.Dataset{
	Name:         "decisionLines",
	Target:       "db-decisions-lines",
	SourceFunc:   &models.FuncSource{Recv: "DesignBoardView", Name: "DecisionLinesSource"},
	ItemBindings: []models.RecordFieldBinding{{Target: "db-decisions-line", Column: "value", Field: "Text"}},
}

var DesignBoardViewGapLinesDataset = models.Dataset{
	Name:         "gapLines",
	Target:       "db-gaps-lines",
	SourceFunc:   &models.FuncSource{Recv: "DesignBoardView", Name: "GapLinesSource"},
	ItemBindings: []models.RecordFieldBinding{{Target: "db-gaps-line", Column: "value", Field: "Text"}},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (designBoardView *DesignBoardView) bindData() {
	db_change_card_lines, _ := core.FindByID(designBoardView, "db-change-card-lines").(*inputs.Container)
	db_decisions_lines, _ := core.FindByID(designBoardView, "db-decisions-lines").(*inputs.Container)
	db_gaps_lines, _ := core.FindByID(designBoardView, "db-gaps-lines").(*inputs.Container)
	db_questions_lines, _ := core.FindByID(designBoardView, "db-questions-lines").(*inputs.Container)

	// db-change-card-lines ← DesignBoardViewChangeLinesDataset
	db_change_card_lines.SetSource(designBoardView.ChangeLinesSource(), func() (core.Widget, func(data.Row)) {
		db_change_card_line := inputs.NewLabel("db-change-card-line", "")
		db_change_card_line.Wrap = true
		return db_change_card_line, func(r data.Row) {
			databinding.SetWidgetField(db_change_card_line, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
	})

	// db-questions-lines ← DesignBoardViewQuestionLinesDataset
	db_questions_lines.SetSource(designBoardView.QuestionLinesSource(), func() (core.Widget, func(data.Row)) {
		db_questions_line := inputs.NewLabel("db-questions-line", "")
		db_questions_line.Wrap = true
		return db_questions_line, func(r data.Row) {
			databinding.SetWidgetField(db_questions_line, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
	})

	// db-decisions-lines ← DesignBoardViewDecisionLinesDataset
	db_decisions_lines.SetSource(designBoardView.DecisionLinesSource(), func() (core.Widget, func(data.Row)) {
		db_decisions_line := inputs.NewLabel("db-decisions-line", "")
		db_decisions_line.Wrap = true
		return db_decisions_line, func(r data.Row) {
			databinding.SetWidgetField(db_decisions_line, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
	})

	// db-gaps-lines ← DesignBoardViewGapLinesDataset
	db_gaps_lines.SetSource(designBoardView.GapLinesSource(), func() (core.Widget, func(data.Row)) {
		db_gaps_line := inputs.NewLabel("db-gaps-line", "")
		db_gaps_line.Wrap = true
		return db_gaps_line, func(r data.Row) {
			databinding.SetWidgetField(db_gaps_line, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "value")))
		}
	})
}
