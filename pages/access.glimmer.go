// Edit this file visually:
//
//	GARNISH_OPEN=pages/access.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (access *Access) Build() {
	access.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access.SetStretch(1, 1)
	access_alert := inputs.NewNotificationList("access-alert")
	catalog.ApplyVariant(access_alert, "NotificationList", "Stack")
	access_alert.SetVisible(false)
	access_alert.MaxVisible = 1
	access_alert.Open = false
	access.AddChild(access_alert)
	access_split := inputs.NewContainer("access-split")
	access_split.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(theme.GapUnitLoose)))
	access_split.SetStretch(1, 1)
	access_tree := inputs.NewTree("access-tree")
	access_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Group", Sizing: inputs.ColumnStretch, Resizable: true}})
	access_tree.HideRoot = true
	access_tree.StickyHeader = true
	access_tree.OverflowY = inputs.OverflowAuto
	access_tree.ShowFilter = true
	access_tree.SetFixedSize(320, 0)
	access_tree.SetStretch(0, 1)
	access_split.AddChild(access_tree)
	access_detail := inputs.NewContainer("access-detail")
	access_detail.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	access_detail.SetStretch(1, 1)
	access_title := inputs.NewLabel("access-title", "")
	access_title.Typography = theme.UITextStyleTitle
	access_detail.AddChild(access_title)
	access_reach := inputs.NewLabel("access-reach", "")
	access_reach.Wrap = true
	access_detail.AddChild(access_reach)
	access_tabs := inputs.NewTabView("access-tabs")
	access_tabs.SetStretch(1, 1)
	access_people := NewAccessPeople()
	access_tabs.AddTab("People", access_people)
	access_roles := NewAccessRoles()
	access_tabs.AddTab("Roles", access_roles)
	access_detail.AddChild(access_tabs)
	access_role_editor := NewAccessRoleEditor()
	access_role_editor.SetVisible(false)
	access_detail.AddChild(access_role_editor)
	access_split.AddChild(access_detail)
	access.AddChild(access_split)

	// Wires
	access_tree.SubscribeSelectionChanged(func(v *inputs.TreeNode) { access.selectGroup(v) })
}
