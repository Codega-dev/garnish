package pages

import (
	"strings"

	"example.com/garnish/app/accessrequests"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// GroupsRequestBody is the per-open body of the request-access dialog: a
// role table (hidden when the group has no roles), a "none of these fit"
// branch, resource/action inputs and a status line.
//
// **invariant:** Picked is the id of the last clicked role row, "" until one is.
type GroupsRequestBody struct {
	*core.BaseWidget

	roles    *inputs.Tree
	resource *inputs.TextInput
	action   *inputs.TextInput
	status   *inputs.Label

	picked string
}

// NewGroupsRequestBody builds the body: Build installs the declared tree,
// then the parts are resolved and the role table is populated.
func NewGroupsRequestBody(id string, roles []accessrequests.Role) *GroupsRequestBody {
	b := &GroupsRequestBody{BaseWidget: core.NewBaseWidget(id)}
	b.Build()
	b.roles, _ = core.FindByID(b, "groups-request-roles").(*inputs.Tree)
	b.resource, _ = core.FindByID(b, "groups-request-resource").(*inputs.TextInput)
	b.action, _ = core.FindByID(b, "groups-request-action").(*inputs.TextInput)
	b.status, _ = core.FindByID(b, "groups-request-status").(*inputs.Label)
	b.setRoles(roles)
	return b
}

// setRoles populates the role table: one row per role with its template
// origin and deny warning, and hides the table when there are no roles.
func (b *GroupsRequestBody) setRoles(roles []accessrequests.Role) {
	if b.roles == nil {
		return
	}
	if len(roles) > 0 {
		root := &inputs.TreeNode{Expanded: true}
		for _, r := range roles {
			warning := ""
			if r.HasDeny {
				warning = "carries deny rules: " + strings.Join(r.Denies, ", ")
			}
			root.Children = append(root.Children, &inputs.TreeNode{
				Label: r.Name,
				Texts: []string{r.Template, warning},
				Record: map[string]any{
					"id": r.ID, "name": r.Name,
				},
			})
		}
		b.roles.SetRoot(root)
	} else {
		// conformance:ignore wire-config -- an empty root is the only tree content here, and it has no designer-declared id to configure
		b.roles.SetRoot(&inputs.TreeNode{Expanded: true})
	}
	b.roles.SetVisible(len(roles) > 0)
}

// pickRole records the id of the clicked role row.
func (b *GroupsRequestBody) pickRole(v inputs.RowActivated) {
	b.picked = ""
	if v.Node != nil && v.Node.Record != nil {
		b.picked, _ = v.Node.Record["id"].(string)
	}
}

// Picked reports the id of the last clicked role row, or "" until one is.
func (b *GroupsRequestBody) Picked() string { return b.picked }

// Resource returns the trimmed resource input text.
func (b *GroupsRequestBody) Resource() string {
	if b.resource == nil {
		return ""
	}
	return strings.TrimSpace(b.resource.Text())
}

// Action returns the trimmed action input text.
func (b *GroupsRequestBody) Action() string {
	if b.action == nil {
		return ""
	}
	return strings.TrimSpace(b.action.Text())
}

// Status returns the body's status label.
func (b *GroupsRequestBody) Status() *inputs.Label { return b.status }
