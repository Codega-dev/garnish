// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_role_editor.glimmer.go go run ./cmd/garnish
package pages

import (
	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessRoleEditor *AccessRoleEditor) Build() {
	accessRoleEditor.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessRoleEditor.SetStretch(1, 1)
	editor_header := inputs.NewContainer("editor-header")
	catalog.ApplyVariant(editor_header, "Container", "Plain")
	editor_header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_header.SetLayoutCrossAlign(core.AlignCenter)
	editor_back := inputs.NewButton("editor-back", "Back to roles")
	catalog.ApplyVariant(editor_back, "Button", "Text")
	editor_header.AddChild(editor_back)
	editor_title := inputs.NewLabel("editor-title", "")
	editor_title.Typography = theme.UITextStyleTitle
	editor_title.SetStretch(1, 0)
	editor_header.AddChild(editor_title)
	editor_chips := inputs.NewContainer("editor-chips")
	catalog.ApplyVariant(editor_chips, "Container", "Plain")
	editor_chips.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_chips.SetVisible(false)
	editor_chip_group := inputs.NewChip("editor-chip-group", "")
	editor_chip_group.SetChipVariant(inputs.ChipSoft)
	editor_chip_group.SetChipSize(inputs.ChipSizeSmall)
	editor_chip_group.Color = inputs.WidgetColorDefault
	editor_chips.AddChild(editor_chip_group)
	editor_chip_held := inputs.NewChip("editor-chip-held", "")
	editor_chip_held.SetChipVariant(inputs.ChipSoft)
	editor_chip_held.SetChipSize(inputs.ChipSizeSmall)
	editor_chip_held.Color = inputs.WidgetColorDefault
	editor_chips.AddChild(editor_chip_held)
	editor_chip_template := inputs.NewChip("editor-chip-template", "")
	editor_chip_template.SetVisible(false)
	editor_chip_template.SetChipVariant(inputs.ChipSoft)
	editor_chip_template.SetChipSize(inputs.ChipSizeSmall)
	editor_chip_template.Color = inputs.WidgetColorDefault
	editor_chips.AddChild(editor_chip_template)
	editor_header.AddChild(editor_chips)
	accessRoleEditor.AddChild(editor_header)
	editor_template := inputs.NewLabel("editor-template", "")
	editor_template.SetVisible(false)
	editor_template.Wrap = true
	accessRoleEditor.AddChild(editor_template)
	editor_readonly := inputs.NewLabel("editor-readonly", "")
	editor_readonly.SetVisible(false)
	editor_readonly.Wrap = true
	accessRoleEditor.AddChild(editor_readonly)
	editor_body := inputs.NewContainer("editor-body")
	catalog.ApplyVariant(editor_body, "Container", "Plain")
	editor_body.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_body.SetStretch(1, 1)
	editor_grid := inputs.NewContainer("editor-grid")
	catalog.ApplyVariant(editor_grid, "Container", "Plain")
	editor_grid.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_grid.SetVisible(false)
	editor_grid.OverflowY = inputs.OverflowAuto
	editor_grid.SetStretch(1, 1)
	editor_data := inputs.NewTree("editor-data")
	editor_data.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Data", Sizing: inputs.ColumnStretch, MinWidth: 160, Resizable: true}, inputs.TreeColumn{Title: "View", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}, inputs.TreeColumn{Title: "Edit", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}, inputs.TreeColumn{Title: "Delete", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}, inputs.TreeColumn{Title: "Live updates", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}, inputs.TreeColumn{Title: "Move", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}, inputs.TreeColumn{Title: "Assign", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}, inputs.TreeColumn{Title: "Owner", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}})
	editor_data.SuppressHierarchy = true
	editor_data.WrapHeader = true
	editor_data.HideRoot = true
	editor_data.SetFrozenCols(1)
	editor_data.OverflowX = inputs.OverflowAuto
	editor_grid.AddChild(editor_data)
	editor_handlers := inputs.NewTree("editor-handlers")
	editor_handlers.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Handlers", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Run", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}})
	editor_handlers.SuppressHierarchy = true
	editor_handlers.HideRoot = true
	editor_grid.AddChild(editor_handlers)
	editor_channels := inputs.NewTree("editor-channels")
	editor_channels.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Channels", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Publish", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}, inputs.TreeColumn{Title: "Listen", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}})
	editor_channels.SuppressHierarchy = true
	editor_channels.HideRoot = true
	editor_grid.AddChild(editor_channels)
	editor_special := inputs.NewTree("editor-special")
	editor_special.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Special", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Allow", Sizing: inputs.ColumnFixed, Width: 84, Resizable: true, Align: inputs.ColumnAlignCenter}})
	editor_special.SuppressHierarchy = true
	editor_special.HideRoot = true
	editor_grid.AddChild(editor_special)
	editor_other_note := inputs.NewLabel("editor-other-note", "Rules about things not listed above. They are kept as they are.")
	editor_other_note.SetVisible(false)
	editor_other_note.Wrap = true
	editor_grid.AddChild(editor_other_note)
	editor_other := inputs.NewTree("editor-other")
	editor_other.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Other rules", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Action", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Title: "Effect", Sizing: inputs.ColumnContent, Resizable: true}})
	editor_other.SetVisible(false)
	editor_other.SuppressHierarchy = true
	editor_other.HideRoot = true
	editor_grid.AddChild(editor_other)
	editor_body.AddChild(editor_grid)
	editor_side := inputs.NewContainer("editor-side")
	catalog.ApplyVariant(editor_side, "Container", "Plain")
	editor_side.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_side.OverflowY = inputs.OverflowAuto
	editor_side.SetStretch(0, 1)
	editor_side.SetFixedSize(theme.Active().Tokens.Space(110), 0)
	editor_detail := inputs.NewLabel("editor-detail", "Select a cell to change it.")
	editor_detail.Typography = theme.UITextStyleTitle
	editor_detail.Wrap = true
	editor_side.AddChild(editor_detail)
	editor_switch := inputs.NewButtonGroup("editor-switch", 0)
	catalog.ApplyVariant(editor_switch, "ButtonGroup", "Segmented")
	editor_switch.AddButton("editor_switch_btn_0", "No rule")
	editor_switch.AddButton("editor_switch_btn_1", "Allow")
	editor_switch.AddButton("editor_switch_btn_2", "Deny")
	editor_side.AddChild(editor_switch)
	editor_conditional := inputs.NewLabel("editor-conditional", "This rule has a condition. It is kept as it is.")
	editor_conditional.SetVisible(false)
	editor_conditional.Wrap = true
	editor_side.AddChild(editor_conditional)
	editor_condition := inputs.NewContainer("editor-condition")
	catalog.ApplyVariant(editor_condition, "Container", "Plain")
	editor_condition.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_condition.SetVisible(false)
	editor_condition_label := inputs.NewLabel("editor-condition-label", "Only when")
	editor_condition.AddChild(editor_condition_label)
	editor_rule_editor := inputs.NewRuleEditor("editor-rule-editor", nil, predicate.Node{})
	catalog.ApplyVariant(editor_rule_editor, "RuleEditor", "Panel")
	editor_condition.AddChild(editor_rule_editor)
	editor_condition_always := inputs.NewLabel("editor-condition-always", "")
	editor_condition_always.SetVisible(false)
	editor_condition.AddChild(editor_condition_always)
	editor_condition_add := inputs.NewButton("editor-condition-add", "Add a condition")
	catalog.ApplyVariant(editor_condition_add, "Button", "Text")
	editor_condition.AddChild(editor_condition_add)
	editor_side.AddChild(editor_condition)
	editor_condition_blocked := inputs.NewLabel("editor-condition-blocked", "")
	editor_condition_blocked.SetVisible(false)
	editor_condition_blocked.Wrap = true
	editor_side.AddChild(editor_condition_blocked)
	editor_summary_title := inputs.NewLabel("editor-summary-title", "What this role can do")
	editor_summary_title.Typography = theme.UITextStyleTitle
	editor_side.AddChild(editor_summary_title)
	editor_summary := inputs.NewLabel("editor-summary", "")
	editor_summary.SetVisible(false)
	editor_summary.Wrap = true
	editor_side.AddChild(editor_summary)
	editor_body.AddChild(editor_side)
	accessRoleEditor.AddChild(editor_body)
	editor_footer := inputs.NewContainer("editor-footer")
	catalog.ApplyVariant(editor_footer, "Container", "Plain")
	editor_footer.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_status := inputs.NewLabel("editor-status", "")
	editor_status.Wrap = true
	editor_status.SetStretch(1, 0)
	editor_footer.AddChild(editor_status)
	editor_error := inputs.NewLabel("editor-error", "")
	editor_error.Wrap = true
	editor_footer.AddChild(editor_error)
	editor_discard := inputs.NewButton("editor-discard", "Discard")
	catalog.ApplyVariant(editor_discard, "Button", "Text")
	editor_footer.AddChild(editor_discard)
	editor_save := inputs.NewButton("editor-save", "Save")
	catalog.ApplyVariant(editor_save, "Button", "Filled")
	editor_footer.AddChild(editor_save)
	accessRoleEditor.AddChild(editor_footer)

	// Wires
	editor_rule_editor.SubscribeChanged(func(v predicate.Node) { accessRoleEditor.onConditionChanged(v) })
	editor_back.SubscribeClicked(func() { accessRoleEditor.goBack() })
	editor_switch.SubscribeChanged(func(v int) { accessRoleEditor.onSwitch(v) })
	editor_condition_add.SubscribeClicked(func() { accessRoleEditor.startCondition() })
	editor_discard.SubscribeClicked(func() { accessRoleEditor.discard() })
	editor_save.SubscribeClicked(func() { accessRoleEditor.save() })
}

// cellFor builds the cells of a section table. It lives in the designed
// file so the cell button's click wire belongs to the page's own build,
// never a hand-wiring site in the sibling file.
func (e *AccessRoleEditor) cellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil || node.IsSubheader {
		return nil
	}
	if other, ok := node.Record["other"].(access.Rule); ok {
		switch col {
		case 0:
			return inputs.NewLabel("editor-other-res-"+other.ID, other.Resource)
		case 1:
			return inputs.NewLabel("editor-other-act-"+other.ID, other.Action)
		case 2:
			return inputs.NewLabel("editor-other-eff-"+other.ID, other.Effect)
		}
		return nil
	}
	r, ok := node.Record["row"].(access.Row)
	if !ok {
		return nil
	}
	if col == 0 {
		return inputs.NewLabel("editor-label-"+r.Resource, r.Label)
	}
	section, _ := node.Record["section"].(string)
	actions := sectionActions(sectionByName(e.catalog, section))
	if col-1 < 0 || col-1 >= len(actions) {
		return nil
	}
	return e.cellButton(r, actions[col-1], section)
}

// cellStyleFor fills deny cells with the theme's error container colour
// and the selected cell with a state-layer fill over the surface.
func (e *AccessRoleEditor) cellStyleFor(node *inputs.TreeNode, col int) inputs.TreeCellStyle {
	if node == nil || node.IsSubheader || col <= 0 {
		return inputs.TreeCellStyle{}
	}
	r, ok := node.Record["row"].(access.Row)
	if !ok {
		return inputs.TreeCellStyle{}
	}
	section, _ := node.Record["section"].(string)
	actions := sectionActions(sectionByName(e.catalog, section))
	if col-1 < 0 || col-1 >= len(actions) {
		return inputs.TreeCellStyle{}
	}
	action := actions[col-1]
	if !rowOffers(r, action) {
		return inputs.TreeCellStyle{}
	}
	if e.selected != nil && e.selected.Resource == r.Resource && e.selectedAct == action {
		tok := theme.Active().Tokens
		return inputs.TreeCellStyle{Fill: render.ApplyStateLayer(tok.Surface, tok.Primary, render.StateSelectedOpacity)}
	}
	cell, _ := e.edited.CellFor(r.Resource, action)
	if cell.State != access.CellDeny {
		return inputs.TreeCellStyle{}
	}
	return inputs.TreeCellStyle{Fill: render.WithOpacity(theme.Active().Tokens.ErrorContainer, 0x60)}
}

func rowOffers(r access.Row, action string) bool {
	for _, a := range r.Actions {
		if a == action {
			return true
		}
	}
	return false
}

func sectionByName(cat access.Catalog, name string) access.Section {
	for _, s := range cat.Sections {
		if s.Name == name {
			return s
		}
	}
	return access.Section{}
}

func (e *AccessRoleEditor) cellButton(r access.Row, action, section string) core.Widget {
	if !rowOffers(r, action) {
		return nil
	}
	cell, _ := e.edited.CellFor(r.Resource, action)
	b := inputs.NewButton("editor-cell-"+r.Resource+"-"+action, "")
	b.SetVariant(theme.ButtonIcon)
	b.Checkable = true
	icon := theme.IconHorizontalRule
	tooltip := "No rule"
	switch cell.State {
	case access.CellAllow:
		icon = theme.IconCheck
		tooltip = "Allowed"
	case access.CellDeny:
		icon = theme.IconClose
		tooltip = "Denied"
	}
	if cell.Multi {
		tooltip = "Several rules"
	} else if cell.Conditional && cell.Condition != nil {
		if t, ok := e.conditionTable(r.Resource); ok {
			summary := access.SummarizeCondition(cell.Condition, t)
			if cell.State == access.CellDeny {
				tooltip = "Denied only when " + summary + "."
			} else {
				tooltip = "Allowed only when " + summary + "."
			}
		}
	}
	b.SetIconName(icon)
	b.SetTooltip(tooltip)
	if e.selected != nil && e.selected.Resource == r.Resource && e.selectedAct == action {
		b.SetChecked(true)
	}
	b.SubscribeClicked(func() {
		e.selectCell(r, action, section)
		b.SetChecked(true)
	})
	if cell.Multi {
		caption := inputs.NewLabel("editor-cell-"+r.Resource+"-"+action+"-several", "several")
		caption.Typography = theme.UITextStyleCaption
		return newCellBox("editor-cellbox-"+r.Resource+"-"+action,
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)), b, caption)
	}
	if cell.Conditional {
		caption := inputs.NewLabel("editor-cell-"+r.Resource+"-"+action+"-if", "if")
		caption.Typography = theme.UITextStyleCaption
		return newCellBox("editor-cellbox-"+r.Resource+"-"+action,
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)), b, caption)
	}
	return b
}
