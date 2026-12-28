// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_roles.glimmer.go go run ./cmd/garnish
package pages

import (
	"fmt"

	"example.com/garnish/app/access"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/dialogs"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (accessRoles *AccessRoles) Build() {
	accessRoles.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessRoles.SetStretch(1, 1)
	roles_tree := inputs.NewTree("roles-tree")
	roles_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Name", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "From", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Title: "Held by", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Sizing: inputs.ColumnContent, HideTitle: true, CellType: "action", Align: inputs.ColumnAlignCenter}})
	roles_tree.SuppressHierarchy = true
	roles_tree.HideRoot = true
	roles_tree.OverflowY = inputs.OverflowAuto
	roles_tree.StickyHeader = true
	roles_tree.SetStretch(1, 1)
	accessRoles.AddChild(roles_tree)
	roles_new := inputs.NewButton("roles-new", "New role")
	catalog.ApplyVariant(roles_new, "Button", "Filled")
	accessRoles.AddChild(roles_new)
	roles_new_dialog := dialogs.NewDialog("roles-new-dialog")
	roles_new_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	roles_new_dialog.Title = "New role"
	roles_new_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	roles_new_input := inputs.NewTextInput("roles-new-input")
	roles_new_input.SetLabel("Role name")
	roles_new_dialog.AddChild(roles_new_input)
	roles_new_error := inputs.NewLabel("roles-new-error", "")
	roles_new_error.Wrap = true
	roles_new_dialog.AddChild(roles_new_error)
	roles_new_actions := inputs.NewContainer("roles-new-actions")
	roles_new_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	roles_new_actions.SetLayoutCrossAlign(core.AlignEnd)
	roles_new_spacer := inputs.NewSpacer("roles-new-spacer")
	roles_new_actions.AddChild(roles_new_spacer)
	roles_new_cancel := inputs.NewButton("roles-new-cancel", "Cancel")
	catalog.ApplyVariant(roles_new_cancel, "Button", "Text")
	roles_new_actions.AddChild(roles_new_cancel)
	roles_new_ok := inputs.NewButton("roles-new-ok", "Create role")
	catalog.ApplyVariant(roles_new_ok, "Button", "Filled")
	roles_new_actions.AddChild(roles_new_ok)
	roles_new_dialog.AddChild(roles_new_actions)
	accessRoles.AddChild(roles_new_dialog)
	roles_delete_confirm := dialogs.NewDialog("roles-delete-confirm")
	roles_delete_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	roles_delete_confirm.Title = "Delete role"
	roles_delete_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	roles_delete_msg := inputs.NewLabel("roles-delete-msg", "")
	roles_delete_msg.Wrap = true
	roles_delete_confirm.AddChild(roles_delete_msg)
	roles_delete_actions := inputs.NewContainer("roles-delete-actions")
	roles_delete_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	roles_delete_actions.SetLayoutCrossAlign(core.AlignEnd)
	roles_delete_spacer := inputs.NewSpacer("roles-delete-spacer")
	roles_delete_actions.AddChild(roles_delete_spacer)
	roles_delete_cancel := inputs.NewButton("roles-delete-cancel", "Cancel")
	catalog.ApplyVariant(roles_delete_cancel, "Button", "Text")
	roles_delete_actions.AddChild(roles_delete_cancel)
	roles_delete_ok := inputs.NewButton("roles-delete-ok", "Delete")
	catalog.ApplyVariant(roles_delete_ok, "Button", "Filled")
	roles_delete_actions.AddChild(roles_delete_ok)
	roles_delete_confirm.AddChild(roles_delete_actions)
	accessRoles.AddChild(roles_delete_confirm)

	// Wires
	roles_new.SubscribeClicked(func() { accessRoles.openNew() })
	roles_new_cancel.SubscribeClicked(func() { accessRoles.cancelNew() })
	roles_new_ok.SubscribeClicked(func() { accessRoles.confirmNew() })
	roles_delete_cancel.SubscribeClicked(func() { accessRoles.cancelDelete() })
	roles_delete_ok.SubscribeClicked(func() { accessRoles.confirmDelete() })
}

func (p *AccessRoles) cellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil || node.IsSubheader {
		return nil
	}
	r, ok := node.Record["role"].(access.RoleSummary)
	if !ok {
		return nil
	}
	switch col {
	case 0:
		return inputs.NewLabel("roles-"+r.ID+"-name", r.Name)
	case 1:
		if r.Template == "" {
			return nil
		}
		return inputs.NewStatusChip("roles-"+r.ID+"-template", "Template "+r.Template, "", inputs.ToneNeutral)
	case 2:
		return inputs.NewLabel("roles-"+r.ID+"-held", fmt.Sprintf("%d", r.MemberCount))
	case 3:
		if !r.HasDeny {
			return nil
		}
		return inputs.NewStatusChip("roles-"+r.ID+"-deny", "Has deny rules", "", inputs.ToneWarning)
	case 4:
		open := inputs.NewButton("roles-"+r.ID+"-open", "Open")
		open.SetVariant(theme.ButtonText)
		open.SubscribeClicked(func() { p.openRole(r) })
		if r.MemberCount > 0 || r.Managed() {
			return open
		}
		del := inputs.NewButton("roles-"+r.ID+"-delete", "Delete")
		del.SetVariant(theme.ButtonText)
		del.SubscribeClicked(func() { p.askDelete(r) })
		return newCellBox("roles-"+r.ID+"-actions",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)), open, del)
	}
	return nil
}
