package cards

import (
	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (pluginPermissionsCard *PluginPermissionsCard) Build() {
	pluginPermissionsCard.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pluginPermissionsCard.SetStretch(1, 1)
	pp_count := inputs.NewLabel("pp-count", "No permissions declared")
	pluginPermissionsCard.AddChild(pp_count)
	pp_tree := inputs.NewTree("pp-tree")
	pp_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Resource", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Action", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Title: "State", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Sizing: inputs.ColumnContent, HideTitle: true, CellType: "action", Align: inputs.ColumnAlignRight}, inputs.TreeColumn{Sizing: inputs.ColumnContent, HideTitle: true, CellType: "action", Align: inputs.ColumnAlignRight}})
	pp_tree.SetVisible(false)
	pp_tree.SuppressHierarchy = true
	pp_tree.HideRoot = true
	pp_tree.OverflowY = inputs.OverflowAuto
	pp_tree.StickyHeader = true
	pp_tree.ShowFilter = true
	pp_tree.SetStretch(1, 0)
	pp_tree.SetMaxSize(0, theme.Active().Tokens.Space(100))
	pluginPermissionsCard.AddChild(pp_tree)
	pp_note := inputs.NewLabel("pp-note", "The plugin keeps running without a denied permission. What needs it is refused.")
	pp_note.SetVisible(false)
	pp_note.Typography = theme.UITextStyleCaption
	pp_note.Wrap = true
	pluginPermissionsCard.AddChild(pp_note)
	pp_error := inputs.NewNotice("pp-error", "")
	pp_error.SetVisible(false)
	pp_error.SetSeverity(inputs.NoticeError)
	pluginPermissionsCard.AddChild(pp_error)
	pp_actions := inputs.NewContainer("pp-actions")
	catalog.ApplyVariant(pp_actions, "Container", "Plain")
	pp_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	pp_approve_all := inputs.NewButton("pp-approve-all", "Approve all")
	catalog.ApplyVariant(pp_approve_all, "Button", "Filled")
	pp_approve_all.SetVisible(false)
	pp_actions.AddChild(pp_approve_all)
	pp_actions_lead := inputs.NewSpacer("pp-actions-lead")
	pp_actions.AddChild(pp_actions_lead)
	pp_close := inputs.NewButton("pp-close", "Close")
	catalog.ApplyVariant(pp_close, "Button", "Text")
	pp_actions.AddChild(pp_close)
	pluginPermissionsCard.AddChild(pp_actions)

	// Wires
	pp_tree.SubscribeQueryChanged(func(_ inputs.TreeQuery) { pluginPermissionsCard.filterChanged() })
	pp_approve_all.SubscribeClicked(func() { pluginPermissionsCard.approveAll() })
	pp_close.SubscribeClicked(func() { pluginPermissionsCard.close() })
}

// cellFor builds a row's cells from the permission stored on it. It lives in
// the designed file so the buttons' click wires belong to the card's own
// build. A granted row offers nothing, and neither does one whose decision
// is on its way.
func (pluginPermissionsCard *PluginPermissionsCard) cellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil {
		return nil
	}
	p, ok := node.Record["permission"].(accessrequests.Permission)
	if !ok {
		return nil
	}
	id := "pp-" + p.Action + "-" + p.Resource
	idle := pluginPermissionsCard.working[p.Grant] == ""
	switch col {
	case 0:
		return inputs.NewLabel(id+"-resource", p.Resource)
	case 1:
		return inputs.NewLabel(id+"-action", p.Action)
	case 2:
		tone := inputs.ToneInfo
		switch p.State {
		case accessrequests.Granted:
			tone = inputs.ToneSuccess
		case accessrequests.Denied:
			tone = inputs.ToneNeutral
		}
		return inputs.NewStatusChip(id+"-state", pluginPermissionsCard.stateText(p), "", tone)
	case 3:
		if p.State == accessrequests.Granted || !idle {
			return nil
		}
		approve := inputs.NewButton(id+"-approve", "Approve")
		catalog.ApplyVariant(approve, "Button", "Text")
		approve.SubscribeClicked(func() { pluginPermissionsCard.decide(true, []accessrequests.Grant{p.Grant}) })
		return approve
	case 4:
		if p.State != accessrequests.Waiting || !idle {
			return nil
		}
		deny := inputs.NewButton(id+"-deny", "Deny")
		catalog.ApplyVariant(deny, "Button", "Text")
		deny.SubscribeClicked(func() { pluginPermissionsCard.decide(false, []accessrequests.Grant{p.Grant}) })
		return deny
	}
	return nil
}
