// Edit this file visually:
//
//	GARNISH_OPEN=cards/page_design.glimmer.go go run ./cmd/garnish
package cards

import (
	"strings"

	"example.com/garnish/app/databinding"
	"example.com/garnish/app/models"
	"example.com/garnish/app/server/gqlsource"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
//
// The alternatives strip is three declared cards, hidden when the round has
// fewer; the brief regions, the pin chips and the questions are stamped hosts
// (empty here): their rows arrive through SetSource with the templates below,
// so data rebuilds never hand-compose.
func (pageDesignView *PageDesignView) Build() {
	pageDesignView.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pageDesignView.SetStretch(1, 1)
	pd_title := inputs.NewLabel("pd-title", "Page design")
	pd_title.Typography = theme.UITextStyleTitle
	pageDesignView.AddChild(pd_title)
	pd_subhead := inputs.NewLabel("pd-subhead", "")
	pageDesignView.AddChild(pd_subhead)
	pd_progress := inputs.NewLabel("pd-progress", "Round running…")
	pd_progress.SetVisible(false)
	pageDesignView.AddChild(pd_progress)
	pd_alts_title := inputs.NewLabel("pd-alts-title", "Alternatives")
	pageDesignView.AddChild(pd_alts_title)
	pd_alts := inputs.NewContainer("pd-alts")
	pd_alts.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_alts.SetVisible(false)
	pd_alt_1 := inputs.NewContainer("pd-alt-1")
	pd_alt_1.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_alt_1.SetVisible(false)
	pd_alt_1_thumb := inputs.NewImage("pd-alt-1-thumb", nil)
	pd_alt_1_thumb.SetVisible(false)
	pd_alt_1.AddChild(pd_alt_1_thumb)
	pd_alt_1_info := inputs.NewLabel("pd-alt-1-info", "")
	pd_alt_1_info.Wrap = true
	pd_alt_1.AddChild(pd_alt_1_info)
	pd_alt_1_pickrow := inputs.NewContainer("pd-alt-1-pickrow")
	pd_alt_1_pickrow.SetLayout(layout.NewHorizontalLayout(0))
	pd_alt_1_pick := inputs.NewButton("pd-alt-1-pick", "Pick")
	catalog.ApplyVariant(pd_alt_1_pick, "Button", "Outlined")
	pd_alt_1_pickrow.AddChild(pd_alt_1_pick)
	pd_alt_1.AddChild(pd_alt_1_pickrow)
	pd_alts.AddChild(pd_alt_1)
	pd_alt_2 := inputs.NewContainer("pd-alt-2")
	pd_alt_2.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_alt_2.SetVisible(false)
	pd_alt_2_thumb := inputs.NewImage("pd-alt-2-thumb", nil)
	pd_alt_2_thumb.SetVisible(false)
	pd_alt_2.AddChild(pd_alt_2_thumb)
	pd_alt_2_info := inputs.NewLabel("pd-alt-2-info", "")
	pd_alt_2_info.Wrap = true
	pd_alt_2.AddChild(pd_alt_2_info)
	pd_alt_2_pickrow := inputs.NewContainer("pd-alt-2-pickrow")
	pd_alt_2_pickrow.SetLayout(layout.NewHorizontalLayout(0))
	pd_alt_2_pick := inputs.NewButton("pd-alt-2-pick", "Pick")
	catalog.ApplyVariant(pd_alt_2_pick, "Button", "Outlined")
	pd_alt_2_pickrow.AddChild(pd_alt_2_pick)
	pd_alt_2.AddChild(pd_alt_2_pickrow)
	pd_alts.AddChild(pd_alt_2)
	pd_alt_3 := inputs.NewContainer("pd-alt-3")
	pd_alt_3.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_alt_3.SetVisible(false)
	pd_alt_3_thumb := inputs.NewImage("pd-alt-3-thumb", nil)
	pd_alt_3_thumb.SetVisible(false)
	pd_alt_3.AddChild(pd_alt_3_thumb)
	pd_alt_3_info := inputs.NewLabel("pd-alt-3-info", "")
	pd_alt_3_info.Wrap = true
	pd_alt_3.AddChild(pd_alt_3_info)
	pd_alt_3_pickrow := inputs.NewContainer("pd-alt-3-pickrow")
	pd_alt_3_pickrow.SetLayout(layout.NewHorizontalLayout(0))
	pd_alt_3_pick := inputs.NewButton("pd-alt-3-pick", "Pick")
	catalog.ApplyVariant(pd_alt_3_pick, "Button", "Outlined")
	pd_alt_3_pickrow.AddChild(pd_alt_3_pick)
	pd_alt_3.AddChild(pd_alt_3_pickrow)
	pd_alts.AddChild(pd_alt_3)
	pageDesignView.AddChild(pd_alts)
	pd_live_title := inputs.NewLabel("pd-live-title", "Picked alternative")
	pageDesignView.AddChild(pd_live_title)
	pd_tools_row := inputs.NewContainer("pd-tools-row")
	catalog.ApplyVariant(pd_tools_row, "Container", "Plain")
	pd_tools_row.SetLayout(layout.NewHorizontalLayout(0))
	pd_tools_row.SetVisible(false)
	pd_tools := inputs.NewButtonGroup("pd-tools", theme.ButtonOutlined)
	catalog.ApplyVariant(pd_tools, "ButtonGroup", "Segmented")
	pd_tools.AddButton("pd_tools_btn_0", "Pen")
	pd_tools.AddButton("pd_tools_btn_1", "Arrow")
	pd_tools.AddButton("pd_tools_btn_2", "Box")
	pd_tools.AddButton("pd_tools_btn_3", "Erase")
	pd_tools.SetActive(0)
	pd_tools_row.AddChild(pd_tools)
	pageDesignView.AddChild(pd_tools_row)
	pd_live := inputs.NewContainer("pd-live")
	pd_live.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_overlay := inputs.NewDrawOverlay("pd-overlay")
	pd_live.AddChild(pd_overlay)
	pd_live_note := inputs.NewLabel("pd-live-note", "")
	pd_live_note.SetVisible(false)
	pd_live.AddChild(pd_live_note)
	pageDesignView.AddChild(pd_live)
	pd_summary := inputs.NewLabel("pd-summary", "")
	pd_summary.SetVisible(false)
	pageDesignView.AddChild(pd_summary)
	pd_kind := inputs.NewLabel("pd-kind", "")
	pd_kind.SetVisible(false)
	pageDesignView.AddChild(pd_kind)
	pd_placeholders := inputs.NewLabel("pd-placeholders", "")
	pd_placeholders.SetVisible(false)
	pageDesignView.AddChild(pd_placeholders)
	pd_brief_title := inputs.NewLabel("pd-brief-title", "Brief")
	pageDesignView.AddChild(pd_brief_title)
	pd_brief := inputs.NewContainer("pd-brief")
	pd_brief.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_kind_pick := inputs.NewComboBox("pd-kind-pick", []string{})
	pd_brief.AddChild(pd_kind_pick)
	pd_kind_seen := inputs.NewLabel("pd-kind-seen", "")
	pd_kind_seen.SetVisible(false)
	pd_brief.AddChild(pd_kind_seen)
	pd_regions := inputs.NewContainer("pd-regions")
	pd_regions.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_region := inputs.NewContainer("pd-region")
	catalog.ApplyVariant(pd_region, "Container", "Plain")
	pd_region.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_region_indent := inputs.NewLabel("pd-region-indent", "")
	pd_region.AddChild(pd_region_indent)
	pd_region_body := inputs.NewContainer("pd-region-body")
	pd_region_body.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_region_name := inputs.NewLabel("pd-region-name", "")
	pd_region_body.AddChild(pd_region_name)
	pd_region_items := inputs.NewChipInput("pd-region-items")
	pd_region_body.AddChild(pd_region_items)
	pd_region.AddChild(pd_region_body)
	pd_regions.AddChild(pd_region)
	pd_brief.AddChild(pd_regions)
	pd_add_item_row := inputs.NewContainer("pd-add-item-row")
	pd_add_item_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_add_item := inputs.NewTextInput("pd-add-item")
	pd_add_item_row.AddChild(pd_add_item)
	pd_add_item_btn := inputs.NewButton("pd-add-item-btn", "Add item")
	catalog.ApplyVariant(pd_add_item_btn, "Button", "Text")
	pd_add_item_row.AddChild(pd_add_item_btn)
	pd_brief.AddChild(pd_add_item_row)
	pageDesignView.AddChild(pd_brief)
	pd_pins_title := inputs.NewLabel("pd-pins-title", "Pins")
	pd_pins_title.SetVisible(false)
	pageDesignView.AddChild(pd_pins_title)
	pd_pins := inputs.NewContainer("pd-pins")
	pd_pins.SetLayout(layout.NewWrapLayout(theme.Active().Tokens.Space(theme.GapUnitTight), theme.Active().Tokens.Space(theme.GapUnitTight)))
	pageDesignView.AddChild(pd_pins)
	pd_selected := inputs.NewLabel("pd-selected", "")
	pd_selected.SetVisible(false)
	pageDesignView.AddChild(pd_selected)
	pd_pin_row := inputs.NewContainer("pd-pin-row")
	pd_pin_row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_pin_keep := inputs.NewButton("pd-pin-keep", "Keep")
	catalog.ApplyVariant(pd_pin_keep, "Button", "Text")
	pd_pin_row.AddChild(pd_pin_keep)
	pd_pin_remove := inputs.NewButton("pd-pin-remove", "")
	catalog.ApplyVariant(pd_pin_remove, "Button", "Close")
	pd_pin_remove.SetIconName("close")
	pd_pin_remove.SetTooltip("Remove")
	pd_pin_row.AddChild(pd_pin_remove)
	pd_pin_widget := inputs.NewComboBox("pd-pin-widget", []string{})
	pd_pin_row.AddChild(pd_pin_widget)
	pd_pin_change := inputs.NewButton("pd-pin-change", "Change")
	catalog.ApplyVariant(pd_pin_change, "Button", "Text")
	pd_pin_row.AddChild(pd_pin_change)
	pageDesignView.AddChild(pd_pin_row)
	pd_questions_title := inputs.NewLabel("pd-questions-title", "Questions")
	pd_questions_title.SetVisible(false)
	pageDesignView.AddChild(pd_questions_title)
	pd_questions := inputs.NewContainer("pd-questions")
	pd_questions.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_questions.SetVisible(false)
	pd_question := inputs.NewContainer("pd-question")
	pd_question.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_question_text := inputs.NewLabel("pd-question-text", "")
	pd_question.AddChild(pd_question_text)
	pd_question_answer := inputs.NewRadioButton("pd-question-answer", []string{})
	pd_question.AddChild(pd_question_answer)
	pd_questions.AddChild(pd_question)
	pageDesignView.AddChild(pd_questions)
	pd_revise_text := inputs.NewTextInput("pd-revise-text")
	pageDesignView.AddChild(pd_revise_text)
	pd_actions := inputs.NewContainer("pd-actions")
	pd_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	pd_actions.SetVisible(false)
	pd_revise := inputs.NewButton("pd-revise", "Revise")
	catalog.ApplyVariant(pd_revise, "Button", "Outlined")
	pd_revise.SetVisible(false)
	pd_actions.AddChild(pd_revise)
	pd_approve := inputs.NewButton("pd-approve", "Approve")
	catalog.ApplyVariant(pd_approve, "Button", "Filled")
	pd_approve.SetVisible(false)
	pd_actions.AddChild(pd_approve)
	pd_regen := inputs.NewButton("pd-regen", "Regenerate")
	catalog.ApplyVariant(pd_regen, "Button", "Text")
	pd_regen.SetVisible(false)
	pd_actions.AddChild(pd_regen)
	pd_open_canvas := inputs.NewButton("pd-open-canvas", "Open in canvas")
	catalog.ApplyVariant(pd_open_canvas, "Button", "Text")
	pd_open_canvas.SetVisible(false)
	pd_actions.AddChild(pd_open_canvas)
	pageDesignView.AddChild(pd_actions)
	pd_status := inputs.NewNotificationList("pd-status")
	pd_status.SetVisible(false)
	pageDesignView.AddChild(pd_status)

	// Wires
	pd_alt_1_pick.SubscribeClicked(func() { pageDesignView.pickAlt1() })
	pd_alt_2_pick.SubscribeClicked(func() { pageDesignView.pickAlt2() })
	pd_alt_3_pick.SubscribeClicked(func() { pageDesignView.pickAlt3() })

	// Data
	pageDesignView.bindData()
}

// pinRowTemplate is the pins host's item template: one stamped chip per
// pin. The id carries the pin id (fixed at construction from the source's
// page-order queue). Instances rebuild on every reseed; update is a no-op.
func (v *PageDesignView) pinRowTemplate() inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		key := v.ID() + "-pin-orphan"
		if v.pinsSrc != nil {
			key = v.pinsSrc.popName(key)
		}
		p := v.pinsSrc.lookup(key)
		label := p.Action + " " + p.ID
		if strings.TrimSpace(p.Widget) != "" {
			label += " → " + strings.TrimSpace(p.Widget)
		}
		chip := inputs.NewChip(v.ID()+"-pin-"+p.ID, label)
		chip.Deletable = true
		chip.SubscribeDeleted(func() { v.RemovePin(p.ID) })
		return chip, func(data.Row) {}
	}
}

// Data bindings — authored in the designer's Configure data wizard. Each Dataset binds a
// widget (its Target) to a query; the binding runtime reads these to wire it.
var PageDesignViewRegionsDataset = models.Dataset{
	Name:       "regions",
	Target:     "pd-regions",
	SourceFunc: &models.FuncSource{Recv: "PageDesignView", Name: "RegionsSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "pd-region-indent", Column: "section", Field: "Visible"},
		{Target: "pd-region-name", Column: "name", Field: "Text"},
		{Target: "pd-region-items", Column: "items", Field: "Values"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "pd-region-items", Signal: "Changed", Method: "setRegionItems", PassKey: true, PassPayload: true},
	},
}

var PageDesignViewQuestionsDataset = models.Dataset{
	Name:       "questions",
	Target:     "pd-questions",
	SourceFunc: &models.FuncSource{Recv: "PageDesignView", Name: "QuestionsSource"},
	ItemBindings: []models.RecordFieldBinding{
		{Target: "pd-question-text", Column: "text", Field: "Text"},
		{Target: "pd-question-answer", Column: "options", Field: "Options"},
		{Target: "pd-question-answer", Column: "answer", Field: "Value"},
	},
	ItemWires: []models.ItemWire{
		{Sender: "pd-question-answer", Signal: "Changed", Method: "answerQuestion", PassKey: true, PassPayload: true},
	},
}

// bindData wires this page's datasets to their widgets — generated from
// the Configure data wizard; re-generated on every save.
func (pageDesignView *PageDesignView) bindData() {
	pd_regions, _ := core.FindByID(pageDesignView, "pd-regions").(*inputs.Container)
	pd_questions, _ := core.FindByID(pageDesignView, "pd-questions").(*inputs.Container)

	// pd-regions ← PageDesignViewRegionsDataset
	pd_regions.SetSource(pageDesignView.RegionsSource(), func() (core.Widget, func(data.Row)) {
		pd_region := inputs.NewContainer("pd-region")
		catalog.ApplyVariant(pd_region, "Container", "Plain")
		pd_region.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		pd_region_indent := inputs.NewLabel("pd-region-indent", "")
		pd_region.AddChild(pd_region_indent)
		pd_region_body := inputs.NewContainer("pd-region-body")
		pd_region_body.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		pd_region_name := inputs.NewLabel("pd-region-name", "")
		pd_region_body.AddChild(pd_region_name)
		pd_region_items := inputs.NewChipInput("pd-region-items")
		pd_region_body.AddChild(pd_region_items)
		pd_region.AddChild(pd_region_body)
		var rowData data.Row
		pd_region_items.SubscribeChanged(func(v0 []string) { pageDesignView.setRegionItems(string(rowData.Key), v0) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(pd_region_indent, "Label", "Visible", databinding.AsBool(gqlsource.RecordValue(r.Record, "section")))
			databinding.SetWidgetField(pd_region_name, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "name")))
			databinding.SetWidgetField(pd_region_items, "ChipInput", "Values", databinding.AsStrings(gqlsource.RecordValue(r.Record, "items")))
		}
		return pd_region, func(r data.Row) { rowData = r; innerUpdate(r) }
	})

	// pd-questions ← PageDesignViewQuestionsDataset
	pd_questions.SetSource(pageDesignView.QuestionsSource(), func() (core.Widget, func(data.Row)) {
		pd_question := inputs.NewContainer("pd-question")
		pd_question.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		pd_question_text := inputs.NewLabel("pd-question-text", "")
		pd_question.AddChild(pd_question_text)
		pd_question_answer := inputs.NewRadioButton("pd-question-answer", []string{})
		pd_question.AddChild(pd_question_answer)
		var rowData data.Row
		pd_question_answer.SubscribeChanged(func(v0 RadioChangeEvent) { pageDesignView.answerQuestion(string(rowData.Key), v0) })
		innerUpdate := func(r data.Row) {
			databinding.SetWidgetField(pd_question_text, "Label", "Text", databinding.AsString(gqlsource.RecordValue(r.Record, "text")))
			databinding.SetWidgetField(pd_question_answer, "RadioButton", "Options", databinding.AsStrings(gqlsource.RecordValue(r.Record, "options")))
			databinding.SetWidgetField(pd_question_answer, "RadioButton", "Value", databinding.AsString(gqlsource.RecordValue(r.Record, "answer")))
		}
		return pd_question, func(r data.Row) { rowData = r; innerUpdate(r) }
	})
}
