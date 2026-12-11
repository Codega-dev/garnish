// Edit this file visually:
//
//	GARNISH_OPEN=cards/page_design.glimmer.go go run ./cmd/garnish
package cards

import (
	"strconv"
	"strings"

	"example.com/garnish/app/pagedesign"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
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
}

// regionRowTemplate is the brief regions host's item template: one stamped
// instance per region, with its section boxes nested inside exactly as the
// brief card always built them. Ids carry the region key (fixed at
// construction from the source's page-order queue). Instances rebuild on
// every reseed; update is a no-op.
func (v *PageDesignView) regionRowTemplate() inputs.ItemTemplate {
	return func() (core.Widget, func(data.Row)) {
		key := "region-orphan"
		if v.regionsSrc != nil {
			key = v.regionsSrc.popName(key)
		}
		region, ri := v.regionsSrc.lookup(key)
		return v.stampedRegionBox(key, region, ri), func(data.Row) {}
	}
}

// stampedRegionBox builds one stamped region box: its name, one removable
// chip per item in a wrapping row, its section boxes, and the add-item
// entry. Sections build through the same shape without further nesting.
func (v *PageDesignView) stampedRegionBox(key string, region pagedesign.BriefRegion, ri int) *inputs.Container {
	sp := theme.Active().Tokens.Space(theme.GapUnitTight)
	box := inputs.NewContainer(v.ID() + "-region-" + key)
	box.SetLayout(layout.NewVerticalLayout(sp))
	name := strings.TrimSpace(region.Name)
	if name == "" {
		name = strings.TrimSpace(region.Role)
	}
	box.AddChild(inputs.NewLabel(v.ID()+"-region-name-"+key, name))
	chips := inputs.NewContainer(v.ID() + "-chips-" + key)
	chips.SetLayout(layout.NewWrapLayout(sp, sp))
	it := region.Items
	add := func(kind itemKind, idx int, label string) {
		chip := inputs.NewChip(v.ID()+"-item-"+key+"-"+string(kind)+"-"+strconv.Itoa(idx), label)
		chip.Deletable = true
		chip.SubscribeDeleted(func() { v.removeItemAt(ri, -1, kind, idx) })
		chips.AddChild(chip)
	}
	for i, h := range it.Headings {
		add(itemHeading, i, h)
	}
	for i, f := range it.Fields {
		add(itemField, i, strings.TrimSpace(f.Caption)+" · "+strings.TrimSpace(f.Type))
	}
	for i, a := range it.Actions {
		add(itemAction, i, a)
	}
	for i, l := range it.Lists {
		add(itemList, i, listChipLabel(l))
	}
	if n := it.Media.Images; n > 0 {
		add(itemImages, 0, countOf(n, "image"))
	}
	if n := it.Media.Charts; n > 0 {
		add(itemCharts, 0, countOf(n, "chart"))
	}
	if len(chips.Children()) > 0 {
		box.AddChild(chips)
	}
	for si, sec := range region.Sections {
		secKey := key + "-s" + strconv.Itoa(si)
		secBox := v.stampedSectionBox(secKey, sec, ri, si)
		box.AddChild(secBox)
	}
	itemRow := inputs.NewContainer(v.ID() + "-itemrow-" + key)
	itemRow.SetLayout(layout.NewHorizontalLayout(sp))
	entry := inputs.NewTextInput(v.ID() + "-itementry-" + key)
	itemRow.AddChild(entry)
	addBtn := inputs.NewButton(v.ID()+"-itemadd-"+key, "Add")
	catalog.ApplyVariant(addBtn, "Button", "Text")
	addBtn.SubscribeClicked(func() { v.addItemAt(ri, -1, strings.TrimSpace(entry.Text())) })
	itemRow.AddChild(addBtn)
	box.AddChild(itemRow)
	return box
}

// stampedSectionBox builds one stamped section box inside its region.
func (v *PageDesignView) stampedSectionBox(key string, sec pagedesign.BriefRegion, ri, si int) *inputs.Container {
	sp := theme.Active().Tokens.Space(theme.GapUnitTight)
	box := inputs.NewContainer(v.ID() + "-region-" + key)
	box.SetLayout(layout.NewVerticalLayout(sp))
	box.SetStyle(&render.Style{Padding: render.Box{Left: theme.Active().Tokens.Space(theme.InsetUnitMd)}})
	name := strings.TrimSpace(sec.Name)
	if name == "" {
		name = strings.TrimSpace(sec.Role)
	}
	box.AddChild(inputs.NewLabel(v.ID()+"-region-name-"+key, name))
	chips := inputs.NewContainer(v.ID() + "-chips-" + key)
	chips.SetLayout(layout.NewWrapLayout(sp, sp))
	it := sec.Items
	add := func(kind itemKind, idx int, label string) {
		chip := inputs.NewChip(v.ID()+"-item-"+key+"-"+string(kind)+"-"+strconv.Itoa(idx), label)
		chip.Deletable = true
		chip.SubscribeDeleted(func() { v.removeItemAt(ri, si, kind, idx) })
		chips.AddChild(chip)
	}
	for i, h := range it.Headings {
		add(itemHeading, i, h)
	}
	for i, f := range it.Fields {
		add(itemField, i, strings.TrimSpace(f.Caption)+" · "+strings.TrimSpace(f.Type))
	}
	for i, a := range it.Actions {
		add(itemAction, i, a)
	}
	for i, l := range it.Lists {
		add(itemList, i, listChipLabel(l))
	}
	if n := it.Media.Images; n > 0 {
		add(itemImages, 0, countOf(n, "image"))
	}
	if n := it.Media.Charts; n > 0 {
		add(itemCharts, 0, countOf(n, "chart"))
	}
	if len(chips.Children()) > 0 {
		box.AddChild(chips)
	}
	itemRow := inputs.NewContainer(v.ID() + "-itemrow-" + key)
	itemRow.SetLayout(layout.NewHorizontalLayout(sp))
	entry := inputs.NewTextInput(v.ID() + "-itementry-" + key)
	itemRow.AddChild(entry)
	addBtn := inputs.NewButton(v.ID()+"-itemadd-"+key, "Add")
	catalog.ApplyVariant(addBtn, "Button", "Text")
	addBtn.SubscribeClicked(func() { v.addItemAt(ri, si, strings.TrimSpace(entry.Text())) })
	itemRow.AddChild(addBtn)
	box.AddChild(itemRow)
	return box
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

// buildQuestionRows rebuilds the questions host's flat label plus
// single-select rows. A question is one label with its radio as siblings
// (no per-question wrapper — the host's own gaps set the rhythm), and a
// question with no options builds nothing. It lives here beside Build
// because the designer cannot lift the flat alternating pattern into a
// single-widget stamped row.
func (v *PageDesignView) buildQuestionRows(questions []pagedesign.Question) {
	if v.questBox == nil {
		return
	}
	for _, kid := range append([]core.Widget(nil), v.questBox.Children()...) {
		v.questBox.RemoveChild(kid)
	}
	v.quests = map[string]*inputs.RadioButton{}
	for _, q := range questions {
		q := q
		opts := make([]string, 0, len(q.Options))
		for _, o := range q.Options {
			label := strings.TrimSpace(o.Label)
			if label == "" {
				label = strings.TrimSpace(o.Value)
			}
			opts = append(opts, label)
		}
		if len(opts) == 0 {
			continue
		}
		v.questBox.AddChild(inputs.NewLabel(v.ID()+"-q-"+q.ID, strings.TrimSpace(q.Text)))
		radio := inputs.NewRadioButton(v.ID()+"-qa-"+q.ID, opts)
		for i, o := range q.Options {
			if o.Value == v.answers[q.ID] {
				radio.SelectedIndex = i
			}
		}
		radio.SubscribeChanged(func(ev inputs.RadioChangeEvent) {
			v.mu.Lock()
			defer v.mu.Unlock()
			if ev.Index >= 0 && ev.Index < len(q.Options) {
				if v.answers == nil {
					v.answers = map[string]string{}
				}
				v.answers[q.ID] = q.Options[ev.Index].Value
			}
		})
		v.quests[q.ID] = radio
		v.questBox.AddChild(radio)
	}
}
