// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_role_editor.glimmer.go go run ./cmd/garnish
package pages

import (
	"fmt"
	"strings"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/predicate"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessRoleEditor *AccessRoleEditor) Build() {
	accessRoleEditor.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessRoleEditor.SetStretch(1, 1)
	editor_back := inputs.NewButton("editor-back", "Back to roles")
	catalog.ApplyVariant(editor_back, "Button", "Text")
	accessRoleEditor.AddChild(editor_back)
	editor_header := inputs.NewContainer("editor-header")
	editor_header.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_title := inputs.NewLabel("editor-title", "")
	editor_title.Typography = theme.UITextStyleTitle
	editor_header.AddChild(editor_title)
	editor_chips := inputs.NewContainer("editor-chips")
	editor_chips.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_chips.SetVisible(false)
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
	editor_grid := inputs.NewContainer("editor-grid")
	editor_grid.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_grid.SetVisible(false)
	editor_grid.SetStretch(1, 1)
	accessRoleEditor.AddChild(editor_grid)
	editor_detail := inputs.NewLabel("editor-detail", "")
	editor_detail.Wrap = true
	accessRoleEditor.AddChild(editor_detail)
	editor_switch := inputs.NewButtonGroup("editor-switch", 0)
	catalog.ApplyVariant(editor_switch, "ButtonGroup", "Segmented")
	editor_switch.AddButton("editor_switch_btn_0", "No rule")
	editor_switch.AddButton("editor_switch_btn_1", "Allow")
	editor_switch.AddButton("editor_switch_btn_2", "Deny")
	accessRoleEditor.AddChild(editor_switch)
	editor_conditional := inputs.NewLabel("editor-conditional", "This rule has a condition. It is kept as it is.")
	editor_conditional.SetVisible(false)
	editor_conditional.Wrap = true
	accessRoleEditor.AddChild(editor_conditional)
	editor_condition := inputs.NewContainer("editor-condition")
	editor_condition.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_condition.SetVisible(false)
	editor_condition_label := inputs.NewLabel("editor-condition-label", "Only when")
	editor_condition.AddChild(editor_condition_label)
	editor_rule_editor := inputs.NewRuleEditor("editor-rule-editor", nil, predicate.Node{})
	catalog.ApplyVariant(editor_rule_editor, "RuleEditor", "Panel")
	editor_rule_editor.SetAllowMsg(false)
	editor_condition.AddChild(editor_rule_editor)
	editor_condition_always := inputs.NewLabel("editor-condition-always", "")
	editor_condition_always.SetVisible(false)
	editor_condition.AddChild(editor_condition_always)
	editor_condition_add := inputs.NewButton("editor-condition-add", "Add a condition")
	catalog.ApplyVariant(editor_condition_add, "Button", "Text")
	editor_condition.AddChild(editor_condition_add)
	accessRoleEditor.AddChild(editor_condition)
	editor_condition_blocked := inputs.NewLabel("editor-condition-blocked", "")
	editor_condition_blocked.SetVisible(false)
	editor_condition_blocked.Wrap = true
	accessRoleEditor.AddChild(editor_condition_blocked)
	editor_summary := inputs.NewContainer("editor-summary")
	editor_summary.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
	editor_summary.SetVisible(false)
	accessRoleEditor.AddChild(editor_summary)
	editor_status := inputs.NewLabel("editor-status", "")
	editor_status.Wrap = true
	accessRoleEditor.AddChild(editor_status)
	editor_error := inputs.NewLabel("editor-error", "")
	editor_error.Wrap = true
	accessRoleEditor.AddChild(editor_error)
	editor_actions := inputs.NewContainer("editor-actions")
	editor_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	editor_actions.SetLayoutCrossAlign(core.AlignEnd)
	editor_actions_spacer := inputs.NewSpacer("editor-actions-spacer")
	editor_actions.AddChild(editor_actions_spacer)
	editor_discard := inputs.NewButton("editor-discard", "Discard")
	catalog.ApplyVariant(editor_discard, "Button", "Text")
	editor_actions.AddChild(editor_discard)
	editor_save := inputs.NewButton("editor-save", "Save")
	catalog.ApplyVariant(editor_save, "Button", "Filled")
	editor_actions.AddChild(editor_save)
	accessRoleEditor.AddChild(editor_actions)

	// Wires
	editor_rule_editor.SubscribeChanged(func(v predicate.Node) { accessRoleEditor.onConditionChanged(v) })
	editor_back.SubscribeClicked(func() { accessRoleEditor.goBack() })
	editor_switch.SubscribeChanged(func(v int) { accessRoleEditor.onSwitch(v) })
	editor_condition_add.SubscribeClicked(func() { accessRoleEditor.startCondition() })
	editor_discard.SubscribeClicked(func() { accessRoleEditor.discard() })
	editor_save.SubscribeClicked(func() { accessRoleEditor.save() })
}

func (e *AccessRoleEditor) cellButton(r access.Row, action, section string) core.Widget {
	has := false
	for _, a := range r.Actions {
		if a == action {
			has = true
		}
	}
	if !has {
		return inputs.NewLabel("editor-empty-"+r.Resource+"-"+action, "")
	}
	cell, _ := e.edited.CellFor(r.Resource, action)
	b := inputs.NewButton("editor-cell-"+r.Resource+"-"+action, "")
	b.SetVariant(theme.ButtonText)
	switch cell.State {
	case access.CellAllow:
		b.SetIconName(theme.IconCheck)
	case access.CellDeny:
		b.SetIconName(theme.IconClose)
		b.SetTooltip("deny")
	}
	if cell.Conditional {
		b.SetTooltip("if")
	}
	b.SubscribeClicked(func() { e.selectCell(r, action, section) })
	return b
}

func (e *AccessRoleEditor) render() {
	if e.title != nil {
		e.title.SetText(e.detail_.Name)
	}
	if e.chips != nil {
		kids := []core.Widget{
			inputs.NewStatusChip("editor-chip-group", "Role in "+e.groupPath, "", inputs.ToneNeutral),
			inputs.NewStatusChip("editor-chip-held", fmt.Sprintf("Held by %d people", e.detail_.MemberCount), "", inputs.ToneNeutral),
		}
		if e.detail_.Template != "" {
			kids = append(kids, inputs.NewStatusChip("editor-chip-template", "From template "+e.detail_.Template, "", inputs.ToneNeutral))
		}
		// hand-compose: dynamic role grid stamped from server data at run time 2026-12-25
		e.chips.SetChildren(kids)
		e.chips.SetVisible(true)
	}
	if e.templateMsg != nil {
		if e.detail_.Template != "" {
			e.templateMsg.SetText("This role comes from a module template. Enabling the module again resets its rules to the template.")
			e.templateMsg.SetVisible(true)
		} else {
			e.templateMsg.SetVisible(false)
		}
	}
	ro := e.readOnlyReason()
	if e.readonlyMsg != nil {
		if ro != "" {
			e.readonlyMsg.SetText(ro)
			e.readonlyMsg.SetVisible(true)
		} else {
			e.readonlyMsg.SetVisible(false)
		}
	}
	if e.discardBtn != nil {
		e.discardBtn.SetVisible(ro == "")
	}
	if e.saveBtn != nil {
		e.saveBtn.SetVisible(ro == "")
	}
	if e.switchGroup != nil {
		e.switchGroup.SetVisible(ro == "" && e.selected != nil)
	}
	e.renderGrid()
	e.renderDetail()
	e.renderSummary()
	e.renderStatus()
}

func (e *AccessRoleEditor) renderGrid() {
	if e.grid == nil {
		return
	}
	kids := make([]core.Widget, 0, len(e.catalog.Sections)*2)
	for _, s := range e.catalog.Sections {
		kids = append(kids, inputs.NewLabel("editor-section-"+strings.ToLower(s.Name), s.Name))
		actions := sectionActions(s)
		headerKids := []core.Widget{inputs.NewLabel("editor-hdr-res-"+strings.ToLower(s.Name), "Resource")}
		for _, a := range actions {
			headerKids = append(headerKids, inputs.NewLabel("editor-hdr-"+a+"-"+strings.ToLower(s.Name), access.ColumnTitle(s.Name, a)))
		}
		header := inputs.NewContainer("editor-hdr-" + strings.ToLower(s.Name))
		header.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
		// hand-compose: dynamic role grid stamped from server data at run time 2026-12-25
		header.SetChildren(headerKids)
		kids = append(kids, header)
		for _, r := range s.Rows {
			rowKids := []core.Widget{inputs.NewLabel("editor-label-"+r.Resource, r.Label)}
			for _, a := range actions {
				rowKids = append(rowKids, e.cellButton(r, a, s.Name))
			}
			row := inputs.NewContainer("editor-row-" + r.Resource)
			row.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)))
			// hand-compose: dynamic role grid stamped from server data at run time 2026-12-25
			row.SetChildren(rowKids)
			kids = append(kids, row)
		}
	}
	if len(e.edited.Other) > 0 {
		kids = append(kids, inputs.NewLabel("editor-section-other", "Other rules"))
		for _, ru := range e.edited.Other {
			kids = append(kids, inputs.NewLabel("editor-other-"+ru.ID, ru.Resource+" "+ru.Action+" "+ru.Effect))
		}
	}
	// hand-compose: dynamic role grid stamped from server data at run time 2026-12-25
	e.grid.SetChildren(kids)
	e.grid.SetVisible(true)
}

func (e *AccessRoleEditor) renderSummary() {
	if e.summary == nil {
		return
	}
	kids := make([]core.Widget, 0, len(access.Summary(e.edited)))
	for _, s := range access.Summary(e.edited) {
		kids = append(kids, inputs.NewLabel("editor-summary-line", s))
	}
	// hand-compose: dynamic role grid stamped from server data at run time 2026-12-25
	e.summary.SetChildren(kids)
	e.summary.SetVisible(true)
}
