// Edit this file visually:
//
//	GARNISH_OPEN=pages/access_people.glimmer.go go run ./cmd/garnish
package pages

import (
	"strings"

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
func (accessPeople *AccessPeople) Build() {
	accessPeople.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	accessPeople.SetStretch(1, 1)
	people_tree := inputs.NewTree("people-tree")
	people_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Person", Sizing: inputs.ColumnStretch, Resizable: true}, inputs.TreeColumn{Title: "Role", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Title: "Source", Sizing: inputs.ColumnContent, Resizable: true}, inputs.TreeColumn{Sizing: inputs.ColumnContent, HideTitle: true, CellType: "action", Align: inputs.ColumnAlignCenter}})
	people_tree.SuppressHierarchy = true
	people_tree.HideRoot = true
	people_tree.OverflowY = inputs.OverflowAuto
	people_tree.StickyHeader = true
	people_tree.SetStretch(1, 1)
	accessPeople.AddChild(people_tree)
	people_add := inputs.NewButton("people-add", "Add people")
	catalog.ApplyVariant(people_add, "Button", "Filled")
	accessPeople.AddChild(people_add)
	people_remove_confirm := dialogs.NewDialog("people-remove-confirm")
	people_remove_confirm.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	people_remove_confirm.Title = "Remove access"
	people_remove_confirm.MaxWidthVariant = dialogs.DialogMaxWidthSM
	people_remove_confirm_msg := inputs.NewLabel("people-remove-confirm-msg", "")
	people_remove_confirm_msg.Wrap = true
	people_remove_confirm.AddChild(people_remove_confirm_msg)
	people_remove_actions := inputs.NewContainer("people-remove-actions")
	people_remove_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	people_remove_actions.SetLayoutCrossAlign(core.AlignEnd)
	people_remove_spacer := inputs.NewSpacer("people-remove-spacer")
	people_remove_actions.AddChild(people_remove_spacer)
	people_remove_cancel := inputs.NewButton("people-remove-cancel", "Cancel")
	catalog.ApplyVariant(people_remove_cancel, "Button", "Text")
	people_remove_actions.AddChild(people_remove_cancel)
	people_remove_ok := inputs.NewButton("people-remove-ok", "Remove")
	catalog.ApplyVariant(people_remove_ok, "Button", "Filled")
	people_remove_actions.AddChild(people_remove_ok)
	people_remove_confirm.AddChild(people_remove_actions)
	accessPeople.AddChild(people_remove_confirm)
	people_add_dialog := dialogs.NewDialog("people-add-dialog")
	people_add_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	people_add_dialog.Title = "Add people"
	people_add_dialog.MaxWidthVariant = dialogs.DialogMaxWidthSM
	access_add_people := NewAccessAddPeople()
	people_add_dialog.AddChild(access_add_people)
	people_add_actions := inputs.NewContainer("people-add-actions")
	people_add_actions.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	people_add_actions.SetLayoutCrossAlign(core.AlignEnd)
	people_add_spacer := inputs.NewSpacer("people-add-spacer")
	people_add_actions.AddChild(people_add_spacer)
	people_add_cancel := inputs.NewButton("people-add-cancel", "Cancel")
	catalog.ApplyVariant(people_add_cancel, "Button", "Text")
	people_add_actions.AddChild(people_add_cancel)
	people_add_ok := inputs.NewButton("people-add-ok", "Add people")
	catalog.ApplyVariant(people_add_ok, "Button", "Filled")
	people_add_actions.AddChild(people_add_ok)
	people_add_dialog.AddChild(people_add_actions)
	accessPeople.AddChild(people_add_dialog)
	people_person_dialog := dialogs.NewDialog("people-person-dialog")
	people_person_dialog.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	people_person_dialog.Title = "Person"
	people_person_dialog.MaxWidthVariant = dialogs.DialogMaxWidthMD
	access_person := NewAccessPerson()
	people_person_dialog.AddChild(access_person)
	accessPeople.AddChild(people_person_dialog)

	// Wires
	people_person_dialog.SubscribeDismissed(func() { accessPeople.personDismissed() })
	people_tree.SubscribeRowAction(func(v inputs.RowActionEvent) { accessPeople.onRowAction(v) })
	people_add.SubscribeClicked(func() { accessPeople.openAdd() })
	people_remove_cancel.SubscribeClicked(func() { accessPeople.cancelRemove() })
	people_remove_ok.SubscribeClicked(func() { accessPeople.confirmRemove() })
	people_add_cancel.SubscribeClicked(func() { accessPeople.cancelAdd() })
	people_add_ok.SubscribeClicked(func() { accessPeople.confirmAdd() })
}

// cellFor builds the four columns' cells from the member stored on the row.
// It lives in the designed file so the action button's click wire belongs
// to the page's own build, never a hand-wiring site in the sibling file.
func (accessPeople *AccessPeople) cellFor(node *inputs.TreeNode, col int) core.Widget {
	if node == nil || node.IsSubheader {
		return nil
	}
	m, ok := node.Record["member"].(access.Member)
	if !ok {
		if col != 0 || node.Label == "" {
			return nil
		}
		return inputs.NewLabel("people-placeholder", node.Label)
	}
	here, _ := node.Record["here"].(bool)
	switch col {
	case 0:
		name := displayName(m)
		primary := inputs.NewLabel("people-"+m.MembershipID+"-name", name)
		detail := memberDetail(m)
		var kids []core.Widget
		if detail != "" {
			secondary := inputs.NewLabel("people-"+m.MembershipID+"-detail", detail)
			secondary.Typography = theme.UITextStyleCaption
			kids = append(kids, primary, secondary)
		} else {
			kids = append(kids, primary)
		}
		if m.Disabled {
			chip := inputs.NewStatusChip("people-"+m.MembershipID+"-disabled", "Disabled", "", inputs.ToneNeutral)
			kids = append(kids, chip)
		}
		if len(kids) == 1 {
			return kids[0]
		}
		return newCellBox("people-"+m.MembershipID+"-person",
			layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)),
			kids...)
	case 1:
		tone := inputs.ToneNeutral
		if m.RoleException {
			tone = inputs.ToneWarning
		}
		role := inputs.NewStatusChip("people-"+m.MembershipID+"-role", m.RoleName, "", tone)
		if !m.RoleDenies {
			return role
		}
		deny := inputs.NewStatusChip("people-"+m.MembershipID+"-deny", "Has deny rules", "", inputs.ToneWarning)
		return newCellBox("people-"+m.MembershipID+"-roles",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)),
			role, deny)
	case 2:
		text := "Held at " + m.GroupName
		if here {
			text = access.SourceWords(m)
		}
		source := inputs.NewLabel("people-"+m.MembershipID+"-source", text)
		if !here || !access.Managed(m) {
			return source
		}
		lock := inputs.NewButton("people-"+m.MembershipID+"-lock", "")
		lock.SetVariant(theme.ButtonIcon)
		lock.SetIconName(theme.IconLock)
		lock.SetTooltip("Managed by the " + strings.TrimPrefix(m.Origin, "connection:") + " sync. Remove it in the identity provider.")
		return newCellBox("people-"+m.MembershipID+"-source-row",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)),
			source, lock)
	case 3:
		open := inputs.NewButton("people-"+m.MembershipID+"-open", "Open")
		open.SetVariant(theme.ButtonText)
		open.SubscribeClicked(func() { accessPeople.openPerson(m) })
		if !here || access.Managed(m) {
			return open
		}
		remove := inputs.NewButton("people-"+m.MembershipID+"-remove", "Remove")
		remove.SetVariant(theme.ButtonText)
		remove.SubscribeClicked(func() { accessPeople.askRemove(m) })
		return newCellBox("people-"+m.MembershipID+"-actions",
			layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitTight)),
			open, remove)
	}
	return nil
}
