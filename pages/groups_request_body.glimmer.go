// Edit this file visually:
//
//	GARNISH_OPEN=pages/groups_request_body.glimmer.go go run ./cmd/garnish
package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

// Build lays out this widget's initial child tree. Garnish reads and
// rewrites this method in place — anything else in the file (the struct
// definition, helpers, comments, imports you've added) is preserved.
func (groupsRequestBody *GroupsRequestBody) Build() {
	groupsRequestBody.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(theme.GapUnitDefault)))
	groups_request_roles := inputs.NewTree("groups-request-roles")
	groups_request_roles.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Role"}, inputs.TreeColumn{Title: "Template"}, inputs.TreeColumn{Title: "Warning"}})
	groups_request_roles.SetVisible(false)
	groups_request_roles.SuppressHierarchy = true
	groupsRequestBody.AddChild(groups_request_roles)
	groups_request_branch := inputs.NewLabel("groups-request-branch", "None of these fit? Name the access you need:")
	groupsRequestBody.AddChild(groups_request_branch)
	groups_request_resource := inputs.NewTextInput("groups-request-resource")
	groups_request_resource.SetLabel("Resource")
	groupsRequestBody.AddChild(groups_request_resource)
	groups_request_action := inputs.NewTextInput("groups-request-action")
	groups_request_action.SetLabel("Action")
	groupsRequestBody.AddChild(groups_request_action)
	groups_request_status := inputs.NewLabel("groups-request-status", "")
	groups_request_status.Typography = theme.UITextStyleCaption
	groupsRequestBody.AddChild(groups_request_status)

	// Wires
	groups_request_roles.SubscribeRowClicked(func(v inputs.RowActivated) { groupsRequestBody.pickRole(v) })
}
