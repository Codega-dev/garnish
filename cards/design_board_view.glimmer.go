// Edit this file visually:
//
//	GARNISH_OPEN=cards/design_board_view.glimmer.go go run ./cmd/garnish
package cards

import (
	"fmt"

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
// notes cards under the brief editor are a stamped host (empty here):
// their rows arrive through SetSource with the template below, so data
// rebuilds never hand-compose. The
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
}

// boardSectionTemplate is the item template behind the notes host: one stamped read-only card per section — its title plus one
// wrapped label per line. Ids carry the section's card id (fixed at
// construction from the source's page-order queue), so sections keep the
// ids the hand-built cards always had. Instances rebuild on every reseed;
// update is a no-op.
func (v *DesignBoardView) boardSectionTemplate(src *boardSectionSource) inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		key := "db-section-orphan"
		if src != nil {
			key = src.popName(key)
		}
		sec := boardSection{}
		if src != nil {
			if found := src.lookup(key); found != nil {
				sec = *found
			}
		}
		cardID := sec.card
		if cardID == "" {
			cardID = "db-section-orphan"
		}
		card := inputs.NewCard(cardID)
		card.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		title := inputs.NewLabel(cardID+"-title", sec.title)
		title.Typography = theme.UITextStyleSubtitle
		card.AddChild(title)
		for i, l := range sec.lines {
			lbl := inputs.NewLabel(fmt.Sprintf("%s-%d", cardID, i), l)
			lbl.Wrap = true
			card.AddChild(lbl)
		}
		return card, func(data.Row) {}
	}
}
